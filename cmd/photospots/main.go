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
	"flag"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"time"

	"photospots/internal/api"
	"photospots/internal/cluster"
	"photospots/internal/label"
	"photospots/internal/model"
	"photospots/internal/source/commons"
	"photospots/internal/source/flickr"
	"photospots/internal/spots"
	"photospots/internal/store"
)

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

// run does the work of main. It returns errors instead of exiting so that
// deferred cleanup (signal handler, database pool) always runs.
func run(cmd string, args []string) error {
	fsFlags := flag.NewFlagSet(cmd, flag.ExitOnError)
	regionName := fsFlags.String("region", "singapore", "region to work on")
	addr := fsFlags.String("addr", ":8080", "listen address (serve)")
	fresh := fsFlags.Bool("fresh", false, "Commons: ignore saved progress and re-import everything")
	names := fsFlags.Bool("names", true, "cluster: name spots with Claude Haiku (needs ANTHROPIC_API_KEY); false keeps names from photo titles")
	since := fsFlags.String("since", "", "Flickr: only photos uploaded after this date (default: resume from last run, else 2004-01-01)")
	_ = fsFlags.Parse(args) // ExitOnError: bad flags exit here, Parse never returns an error

	region, ok := model.Regions[*regionName]
	if !ok {
		return fmt.Errorf("unknown region %q (known: %v)", *regionName, regionNames())
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://spots:spots@localhost:5432/photospots"
	}
	st, err := store.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer st.Close()

	switch cmd {
	case "migrate":
		if err := st.Migrate(ctx); err != nil {
			return err
		}
		log.Print("schema up to date")
		return nil
	case "ingest-commons":
		return ingestCommons(ctx, st, region, *fresh)
	case "ingest-flickr":
		return ingestFlickr(ctx, st, region, *since)
	case "cluster":
		if err := st.Migrate(ctx); err != nil {
			return err
		}
		start := time.Now()
		sum, err := spots.Build(ctx, st, region, cluster.DefaultParams)
		if err != nil {
			return err
		}
		log.Printf("cluster: %d photos → %d photographer-locations → %d spots (%d photos in spots) in %s",
			sum.Photos, sum.PhotographerPoints, sum.Spots, sum.PhotosInSpots, time.Since(start).Round(time.Millisecond))
		if *names {
			nameSpots(ctx, st, region)
		}
		return nil
	case "serve":
		return serve(ctx, st, region, *addr)
	default:
		return errUsage
	}
}

func ingestCommons(ctx context.Context, st *store.Store, region model.Region, fresh bool) error {
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	prefix := "commons:" + region.Name + ":done:"
	if fresh {
		if err := st.ClearState(ctx, prefix); err != nil {
			return err
		}
	}
	done, err := st.StateKeys(ctx, prefix)
	if err != nil {
		return err
	}
	boxKey := func(b model.BBox) string {
		return fmt.Sprintf("%s%.5f,%.5f,%.5f,%.5f", prefix, b.MinLon, b.MinLat, b.MaxLon, b.MaxLat)
	}
	if len(done) > 0 {
		log.Printf("commons: resuming, %d areas already done (use -fresh to start over)", len(done))
	}

	total, areas := 0, 0
	start, lastLog := time.Now(), time.Now()
	progress := func(force bool) {
		if force || time.Since(lastLog) > 15*time.Second {
			log.Printf("commons: %d photos imported, %d areas finished (%s)", total, areas, time.Since(start).Round(time.Second))
			lastLog = time.Now()
		}
	}
	cc := commons.New()
	if os.Getenv("VERBOSE") != "" {
		cc.Log = log.Printf
	}
	cc.IsDone = func(b model.BBox) bool { return done[boxKey(b)] }
	cc.MarkDone = func(b model.BBox) error {
		areas++
		progress(false)
		return st.SetState(ctx, boxKey(b), time.Now().UTC().Format(time.RFC3339))
	}
	log.Printf("commons: importing %s (progress every 15s)", region.Name)
	err = cc.Fetch(ctx, region.BBox, func(ph []model.Photo) error {
		if err := st.UpsertPhotos(ctx, ph); err != nil {
			return err
		}
		logImported(ph)
		total += len(ph)
		progress(false)
		return nil
	})
	progress(true)
	if err != nil {
		return err
	}
	log.Printf("commons: done. New photos are pending: run the tagger, then `cluster`.")
	return nil
}

func ingestFlickr(ctx context.Context, st *store.Store, region model.Region, since string) error {
	key := os.Getenv("FLICKR_API_KEY")
	if key == "" {
		return errors.New("set FLICKR_API_KEY (get one at https://www.flickr.com/services/apps/create/)")
	}
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	stateKey := "flickr:" + region.Name + ":uploaded_until"
	from := time.Date(2004, 1, 1, 0, 0, 0, 0, time.UTC)
	var err error
	if since != "" {
		if from, err = time.Parse("2006-01-02", since); err != nil {
			return err
		}
	} else if v, _ := st.GetState(ctx, stateKey); v != "" {
		if from, err = time.Parse(time.RFC3339, v); err != nil {
			return err
		}
	}
	to := time.Now().UTC()
	log.Printf("flickr: fetching uploads %s → %s", from.Format("2006-01-02"), to.Format("2006-01-02"))
	total := 0
	// Walk year by year so progress is saved and an interrupted run resumes.
	for cur := from; cur.Before(to); {
		next := cur.AddDate(1, 0, 0)
		if next.After(to) {
			next = to
		}
		n := 0
		err := flickr.New(key).Fetch(ctx, region.BBox, cur, next, func(ph []model.Photo) error {
			if err := st.UpsertPhotos(ctx, ph); err != nil {
				return err
			}
			logImported(ph)
			n += len(ph)
			return nil
		})
		if err != nil {
			return err
		}
		total += n
		log.Printf("flickr: %s: %d photos", cur.Format("2006"), n)
		if err := st.SetState(ctx, stateKey, next.Format(time.RFC3339)); err != nil {
			return err
		}
		cur = next
	}
	log.Printf("flickr: done, %d photos", total)
	return nil
}

// nameSpots gives spots readable names with Claude. Spots keep the
// title-based labels from Build if it fails, so it only logs.
func nameSpots(ctx context.Context, st *store.Store, region model.Region) {
	start := time.Now()
	sum, err := spots.Name(ctx, st, region, label.New())
	log.Printf("names: %d spots: %d from cache, %d named by Claude, %d kept title-based labels (%s)",
		sum.Spots, sum.Cached, sum.Named, sum.Failed, time.Since(start).Round(time.Millisecond))
	if err != nil {
		log.Printf("names: stopped early, remaining spots keep title-based labels: %v", err)
	}
}

func serve(ctx context.Context, st *store.Store, region model.Region, addr string) error {
	loc, err := time.LoadLocation(region.TimeZone)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: (&api.Server{Store: st, Location: loc}).Handler()}
	shutdown := make(chan error, 1)
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdown <- srv.Shutdown(sctx)
	}()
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

// logImported writes one line per photo. New photos wait for the tagger
// (status pending) before they can appear on the map.
func logImported(photos []model.Photo) {
	for _, p := range photos {
		title := p.Title
		if len(title) > 60 {
			title = title[:60] + "…"
		}
		log.Printf("%s/%s imported %q by %s at %.5f,%.5f", p.Source, p.SourceID, title, p.Photographer, p.Lat, p.Lon)
	}
}

func regionNames() []string {
	return slices.Sorted(maps.Keys(model.Regions))
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: photospots migrate | ingest-commons | ingest-flickr | cluster | serve  [-region singapore]")
	os.Exit(2)
}
