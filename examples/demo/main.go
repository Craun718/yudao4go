package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/registry"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	yconfig "github.com/Craun718/yudao4go/config"
	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/errs"
	"github.com/Craun718/yudao4go/gray"
	"github.com/Craun718/yudao4go/middleware/loginuser"
	"github.com/Craun718/yudao4go/middleware/permission"
	ymiddleware "github.com/Craun718/yudao4go/middleware/tenant"
	"github.com/Craun718/yudao4go/nacos"
	"github.com/Craun718/yudao4go/rpc"
	"github.com/Craun718/yudao4go/rpc/system"
	tenant "github.com/Craun718/yudao4go/tenant"
)

const (
	serviceName = "demo-server"
	profile     = "local"
)

type serverConfig struct {
	Addr    string `yaml:"addr"`
	Version string `yaml:"version"`
	Tag     string `yaml:"tag"`
}

type systemConfig struct {
	Endpoint string `yaml:"endpoint"`
}

type appConfig struct {
	Server serverConfig `yaml:"server"`
	System systemConfig `yaml:"system"`
	Nacos  nacos.Config `yaml:"nacos"`
}

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("demo server stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if cfg.Server.Addr == "" {
		cfg.Server.Addr = ":8080"
	}
	if cfg.Server.Version == "" {
		cfg.Server.Version = "1.0.0"
	}
	if cfg.System.Endpoint == "" {
		cfg.System.Endpoint = "http://127.0.0.1:48081"
	}

	var registrar registry.Registrar
	var discovery registry.Discovery
	nacosEnabled := cfg.Nacos.Addr != ""
	if nacosEnabled {
		reg, err := nacos.NewRegistry(cfg.Nacos)
		if err != nil {
			return fmt.Errorf("create nacos registry: %w", err)
		}
		registrar = reg
		discovery = reg
	}

	rpcClient, err := rpc.NewClient(ctx, rpcOptions(cfg, discovery)...)
	if err != nil {
		return fmt.Errorf("create system rpc client: %w", err)
	}
	sysClient := system.NewClient(rpcClient)
	tenantValidator := tenant.NewCachedValidator(sysClient)
	permissionChecker := permission.NewCachedChecker(sysClient)

	srv := newHTTPServer(cfg, tenantValidator, permissionChecker)

	opts := []kratos.Option{
		kratos.Name(serviceName),
		kratos.Version(cfg.Server.Version),
		kratos.Metadata(nacos.InstanceMetadata(cfg.Server.Version, cfg.Server.Tag)),
		kratos.Server(srv),
	}
	if registrar != nil {
		opts = append(opts, kratos.Registrar(registrar))
	}
	app := kratos.New(opts...)
	return app.Run()
}

func loadConfig() (appConfig, error) {
	var out appConfig
	opts := yconfig.Options{Profile: profile, Dir: "."}

	if addr := os.Getenv("NACOS_ADDR"); addr != "" {
		nacosCfg := nacos.Config{Addr: addr}
		src, err := nacos.NewConfigSource(
			nacosCfg,
			nacos.DefaultDataID(serviceName, profile),
			nacos.WithOptional(true),
		)
		if err != nil {
			return out, fmt.Errorf("create nacos config source: %w", err)
		}
		opts.ExtraSources = append(opts.ExtraSources, src)
	}

	loaded, err := yconfig.New(opts)
	if err != nil {
		return out, fmt.Errorf("load config: %w", err)
	}
	defer loaded.Close()
	if err := loaded.Scan(&out); err != nil {
		return out, fmt.Errorf("scan config: %w", err)
	}
	if os.Getenv("NACOS_ADDR") != "" {
		out.Nacos.Addr = os.Getenv("NACOS_ADDR")
	}
	return out, nil
}

func rpcOptions(cfg appConfig, discovery registry.Discovery) []rpc.Option {
	opts := []rpc.Option{
		rpc.WithHeaderInjector(tenant.HeaderInjector()),
	}
	if discovery != nil {
		opts = append(opts,
			rpc.WithService(system.ServiceName),
			rpc.WithDiscovery(discovery),
		)
	} else {
		opts = append(opts, rpc.WithEndpoint(cfg.System.Endpoint))
	}
	return opts
}

func newHTTPServer(cfg appConfig, tenantValidator tenant.Validator, permissionChecker permission.Checker) *khttp.Server {
	encoder := errs.NewEncoder()
	options := append(encoder.ServerOptions(),
		khttp.Address(cfg.Server.Addr),
		khttp.Middleware(
			recovery.Recovery(),
			gray.ServerMiddleware(),
			loginuser.Server(),
			ymiddleware.Server(
				ymiddleware.WithValidator(tenantValidator),
				ymiddleware.WithVisitPermissionChecker(permissionChecker),
				ymiddleware.WithIgnoreURLs("/rpc-api/**", "/health"),
			),
		),
	)
	srv := khttp.NewServer(options...)
	srv.Use("/admin-api/*", loginuser.RequireLogin())
	permissionOptions(srv, permissionChecker)
	route(srv)
	return srv
}

func permissionOptions(srv *khttp.Server, checker permission.Checker) {
	srv.Use("/admin-api/demo/permission", permission.RequirePermissions(checker, "demo:profile"))
}

func route(srv *khttp.Server) {
	r := srv.Route("/")
	r.GET("/health", func(ctx khttp.Context) error {
		return handle(ctx, func(c context.Context) (any, error) {
			return contract.Ok("ok"), nil
		})
	})

	r.GET("/rpc-api/demo/ping", func(ctx khttp.Context) error {
		return handle(ctx, func(c context.Context) (any, error) {
			tenantID, _ := tenant.TenantID(c)
			user, hasUser := loginuser.FromContext(c)
			data := map[string]any{
				"name":     ctx.Query().Get("name"),
				"tenantId": tenantID,
				"logged":   hasUser,
			}
			if hasUser {
				data["userId"] = int64(user.ID)
			} else {
				data["userId"] = 0
			}
			return contract.Ok(data), nil
		})
	})

	r.GET("/admin-api/demo/profile", func(ctx khttp.Context) error {
		return handle(ctx, func(c context.Context) (any, error) {
			user, _ := loginuser.FromContext(c)
			tenantID, _ := tenant.TenantID(c)
			return contract.Ok(map[string]any{
				"userId":   int64(user.ID),
				"nickname": user.Nickname(),
				"tenantId": tenantID,
			}), nil
		})
	})

	r.GET("/admin-api/demo/permission", func(ctx khttp.Context) error {
		return handle(ctx, func(c context.Context) (any, error) {
			user, _ := loginuser.FromContext(c)
			tenantID, _ := tenant.TenantID(c)
			return contract.Ok(map[string]any{
				"userId":        int64(user.ID),
				"tenantId":      tenantID,
				"hasPermission": true,
			}), nil
		})
	})
}

func handle(ctx khttp.Context, handler func(context.Context) (any, error)) error {
	h := ctx.Middleware(func(c context.Context, _ any) (any, error) {
		return handler(c)
	})
	res, err := h(ctx, nil)
	return ctx.Returns(res, err)
}
