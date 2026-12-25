// Command token-gateway lets services call a service that only accepts
// RFC 9068 access tokens, such as XWiki, with Authentik access tokens. See
// the README.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/pixil98/token-gateway/cmd/token-gateway/command"
)

const logKeyError = "error"

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if err := command.Run(ctx, os.LookupEnv); err != nil {
		slog.Error("token-gateway stopped", logKeyError, err)
		return 1
	}
	return 0
}
