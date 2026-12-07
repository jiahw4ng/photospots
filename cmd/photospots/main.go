// Command photospots ingests geotagged photos, clusters them into spots and
// serves them.
//
//	photospots migrate
//	photospots ingest-commons [-region singapore] [-fresh]
//	photospots ingest-flickr  [-region singapore] [-since 2004-01-01]   (needs FLICKR_API_KEY)
//	photospots cluster        [-region singapore] [-names=false]   (names spots with Claude; needs ANTHROPIC_API_KEY)
//	photospots serve          [-addr :8080]
//
// DATABASE_URL defaults to postgres://spots:spots@localhost:5432/photospots.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"photospots/internal/store"
)

// main runs the command named by the first argument and exits non-zero on error.
func main() {
	log.SetFlags(log.Ltime)
	if len(os.Args) < 2 {
		usage()
	}
	err := run(os.Args[1], os.Args[2:])
	if errors.Is(err, errUsage) {
		usage()
	}
	if err != nil {
		log.Fatal(err)
	}
}

var errUsage = errors.New("unknown command")

// usage prints the commands and exits with status 2.
func usage() {
	fmt.Fprintln(os.Stderr, "usage: photospots migrate | ingest-commons | ingest-flickr | cluster | serve  [-region singapore]")
	os.Exit(2)
}

// run does the work of main. It returns errors instead of exiting so that
// deferred cleanup (signal handler, database pool) always runs.
func run(cmd string, args []string) error {
	opts, err := parseOptions(cmd, args)
	if err != nil {
		return err
	}
	// Ctrl-C sends SIGINT; `docker stop` and most hosts send SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer st.Close()
	return dispatch(ctx, st, cmd, opts)
}

// dispatch runs cmd. An unknown cmd returns errUsage.
func dispatch(ctx context.Context, st *store.Store, cmd string, opts options) error {
	switch cmd {
	case "migrate":
		return migrate(ctx, st)
	case "ingest-commons":
		return ingestCommons(ctx, st, opts.region, opts.fresh)
	case "ingest-flickr":
		return ingestFlickr(ctx, st, opts.region, opts.since)
	case "cluster":
		return clusterSpots(ctx, st, opts.region, opts.names)
	case "serve":
		return serve(ctx, st, opts.addr)
	default:
		return errUsage
	}
}

// openStore connects to DATABASE_URL, or to a local default database.
func openStore(ctx context.Context) (*store.Store, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://spots:spots@localhost:5432/photospots"
	}
	return store.Open(ctx, dsn)
}

// migrate creates or updates the database schema (schema.sql).
func migrate(ctx context.Context, st *store.Store) error {
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	log.Print("schema up to date")
	return nil
}
