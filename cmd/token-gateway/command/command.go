package command

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/MicahParks/keyfunc/v3"

	"github.com/pixil98/token-gateway/internal/gateway"
)

const (
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 10 * time.Second

	logKeyAPI    = "api"
	logKeyKeys   = "keys"
	logKeyTarget = "target"
)

// Run reads the settings with lookupEnv, which works like os.LookupEnv, and
// serves until ctx ends or a server fails. Then it shuts both servers down
// and returns.
func Run(ctx context.Context, lookupEnv func(string) (string, bool)) error {
	cfg, err := configFromEnv(lookupEnv)
	if err != nil {
		return err
	}
	// Fetches Authentik's keys now, without failing if it can't, then again
	// every hour and when a token names a key it doesn't have. It stops when
	// ctx ends.
	upstreamKeys, err := keyfunc.NewDefaultCtx(ctx, []string{cfg.upstreamJWKSURL})
	if err != nil {
		return fmt.Errorf("setting up Authentik's keys: %w", err)
	}
	key, err := gateway.NewSigningKey(ctx)
	if err != nil {
		return err
	}
	handler, err := gateway.NewHandler(cfg.gateway, upstreamKeys.Keyfunc, key, cfg.target)
	if err != nil {
		return fmt.Errorf("building the gateway: %w", err)
	}

	servers := []*http.Server{
		{Addr: cfg.listenAddr, Handler: handler, ReadHeaderTimeout: readHeaderTimeout},
		{Addr: cfg.keysAddr, Handler: key, ReadHeaderTimeout: readHeaderTimeout},
	}
	slog.Info("token-gateway starting", logKeyAPI, cfg.listenAddr, logKeyKeys, cfg.keysAddr, logKeyTarget, cfg.target.String())
	return serve(ctx, servers)
}

// serve runs the servers until ctx ends or one fails, then shuts them all
// down and waits for them.
func serve(ctx context.Context, servers []*http.Server) error {
	// Buffered so a server that fails after another one doesn't block.
	failed := make(chan error, len(servers))
	var serving sync.WaitGroup
	for _, server := range servers {
		serving.Go(func() {
			if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				failed <- fmt.Errorf("serving on %q: %w", server.Addr, err)
			}
		})
	}
	var err error
	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	// ctx may be done already; shutting down still gets its own time.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	for _, server := range servers {
		if shutdownErr := server.Shutdown(shutdownCtx); shutdownErr != nil {
			err = errors.Join(err, shutdownErr)
		}
	}
	serving.Wait()
	return err
}
