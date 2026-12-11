package bootstrap

import (
	"log/slog"
	stdhttp "net/http"

	"github.com/Craun718/yudao4go/errs"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

// NewHTTPServer assembles the common HTTP server and registers the service routes.
func NewHTTPServer(c HTTP, logger *slog.Logger, registerRoutes func(*khttp.Server)) *khttp.Server {
	if logger == nil {
		logger = slog.Default()
	}
	opts := append(errs.NewEncoder(errs.WithLogger(logger)).ServerOptions(),
		khttp.Middleware(recovery.Recovery(recovery.WithLogger(logger))),
		khttp.Timeout(c.TimeoutDuration()),
	)
	if c.Addr != "" {
		opts = append(opts, khttp.Address(c.Addr))
	}

	srv := khttp.NewServer(opts...)
	route := srv.Route("/")
	route.GET("/healthz", func(ctx khttp.Context) error {
		return ctx.JSON(stdhttp.StatusOK, map[string]string{"status": "UP"})
	})
	if registerRoutes != nil {
		registerRoutes(srv)
	}
	return srv
}
