package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"photospots/internal/api"
	"photospots/internal/model"
	"photospots/internal/store"
)

// How long in-flight requests get to finish after Ctrl-C.
const shutdownGrace = 10 * time.Second

// serve runs the HTTP server on addr until ctx is cancelled (Ctrl-C), then
// shuts down gracefully. Sun times use the region's time zone.
func serve(ctx context.Context, st *store.Store, region model.Region, addr string) error {
	loc, err := time.LoadLocation(region.TimeZone)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: (&api.Server{Store: st, Location: loc}).Handler()}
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
