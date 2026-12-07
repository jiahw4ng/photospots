package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/ringsaturn/tzf"

	"photospots/internal/api"
	"photospots/internal/store"
)

// How long in-flight requests get to finish after Ctrl-C or SIGTERM.
const shutdownGrace = 10 * time.Second

// serve runs the HTTP server on addr until ctx is cancelled (Ctrl-C or SIGTERM), then
// shuts down gracefully. It serves every region; sun times use the time
// zone at each spot, looked up from its coordinates.
func serve(ctx context.Context, st *store.Store, addr string) error {
	zones, err := tzf.NewDefaultFinder()
	if err != nil {
		return fmt.Errorf("loading time zone boundaries: %w", err)
	}
	srv := &http.Server{Addr: addr, Handler: (&api.Server{Store: st, Zones: zones}).Handler()}
	shutdown := shutdownOnCancel(ctx, srv)
	log.Printf("serving on http://localhost%s", addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// Wait for in-flight requests to finish before the database pool closes.
	if err := <-shutdown; err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// shutdownOnCancel shuts srv down gracefully once ctx is cancelled and
// reports the result on the returned channel.
func shutdownOnCancel(ctx context.Context, srv *http.Server) <-chan error {
	done := make(chan error, 1)
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		done <- srv.Shutdown(sctx)
	}()
	return done
}
