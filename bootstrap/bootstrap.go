// Package bootstrap assembles and runs a Kratos HTTP service with optional Nacos integration.
package bootstrap

import (
	"fmt"
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/middleware"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/Craun718/yudao4go/nacos"
)

// Options configures service startup.
type Options struct {
	ConfigPath     string
	DefaultName    string
	DefaultVersion string
	Logger         *slog.Logger
	RegisterRoutes func(*khttp.Server)
	// HTTPMiddleware runs after recovery, before route-specific middleware.
	HTTPMiddleware []middleware.Middleware
	// ErrorEncoder overrides the CommonResult encoder for HTTP errors.
	ErrorEncoder khttp.EncodeErrorFunc
	// Setup initializes business dependencies and can register routes. It runs
	// before RegisterRoutes and before the service starts. scan decodes the
	// merged startup configuration using JSON field tags.
	Setup func(srv *khttp.Server, scan func(any) error) error
}

// Run loads configuration, starts the service and waits for it to shut down.
func Run(opts Options) error {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	cfg, err := loadLocal(opts.ConfigPath)
	if err != nil {
		return fmt.Errorf("load bootstrap %q: %w", opts.ConfigPath, err)
	}

	appOpts := []kratos.Option{kratos.Logger(logger)}
	if cfg.Nacos.Enabled {
		settings := cfg.Nacos.Options()
		naming, err := nacos.NewNamingClient(settings)
		if err != nil {
			return fmt.Errorf("create Nacos naming client: %w", err)
		}
		defer naming.CloseClient()
		appOpts = append(appOpts, kratos.Registrar(nacos.NewRegistryWithClient(naming, settings)))

		if id := cfg.Nacos.DataID; id != "" {
			client, err := nacos.NewConfigClient(settings)
			if err != nil {
				logger.Warn("using local configuration", "dataId", id, "error", err)
			} else {
				defer client.CloseClient()
				source := nacos.NewConfigSourceWithClient(client, settings.Group, id, nacos.WithOptional(true))
				cfg = loadRemote(opts.ConfigPath, cfg, source, logger)
			}
		}
	}

	if cfg.App.Name == "" {
		cfg.App.Name = opts.DefaultName
	}
	if cfg.App.Version == "" {
		cfg.App.Version = opts.DefaultVersion
	}

	srv := newHTTPServer(cfg.Server.HTTP, logger, opts.HTTPMiddleware, opts.ErrorEncoder)
	if opts.Setup != nil {
		if err := opts.Setup(srv, cfg.scan); err != nil {
			return fmt.Errorf("set up service: %w", err)
		}
	}
	if opts.RegisterRoutes != nil {
		opts.RegisterRoutes(srv)
	}
	appOpts = append(appOpts,
		kratos.Name(cfg.App.Name),
		kratos.Version(cfg.App.Version),
		kratos.Metadata(nacos.InstanceMetadata(cfg.App.Version, "")),
		kratos.Server(srv),
	)
	return kratos.New(appOpts...).Run()
}
