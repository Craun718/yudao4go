package bootstrap

import (
	"log/slog"
	stdhttp "net/http"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/errs"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

// NewHTTPServer assembles the common HTTP server and registers the service routes.
func NewHTTPServer(c HTTP, logger *slog.Logger, registerRoutes func(*khttp.Server)) *khttp.Server {
	srv := newHTTPServer(c, logger, nil, nil)
	if registerRoutes != nil {
		registerRoutes(srv)
	}
	return srv
}

func newHTTPServer(c HTTP, logger *slog.Logger, middlewares []middleware.Middleware, encodeError khttp.EncodeErrorFunc) *khttp.Server {
	if logger == nil {
		logger = slog.Default()
	}
	encoder := errs.NewEncoder(errs.WithLogger(logger))
	chain := append([]middleware.Middleware{recovery.Recovery(recovery.WithLogger(logger))}, middlewares...)
	opts := append(encoder.ServerOptions(),
		khttp.Middleware(chain...),
		khttp.Timeout(c.TimeoutDuration()),
	)
	if encodeError != nil {
		opts = append(opts,
			khttp.ErrorEncoder(encodeError),
			khttp.NotFoundHandler(httpErrorHandler(encodeError, contract.NotFound)),
			khttp.MethodNotAllowedHandler(httpErrorHandler(encodeError, contract.MethodNotAllowed)),
		)
	}
	if c.Addr != "" {
		opts = append(opts, khttp.Address(c.Addr))
	}

	srv := khttp.NewServer(opts...)
	route := srv.Route("/")
	route.GET("/healthz", func(ctx khttp.Context) error {
		return ctx.JSON(stdhttp.StatusOK, map[string]string{"status": "UP"})
	})
	return srv
}

func httpErrorHandler(encode khttp.EncodeErrorFunc, code contract.ErrorCode) stdhttp.Handler {
	return stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		encode(w, r, contract.NewServiceError(code))
	})
}
