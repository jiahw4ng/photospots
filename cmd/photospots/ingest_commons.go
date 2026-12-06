package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"photospots/internal/model"
	"photospots/internal/source/commons"
	"photospots/internal/store"
)

// ingestCommons imports the region's geotagged Commons photos as pending
// photos for the tagger. It resumes an interrupted import unless fresh is set.
func ingestCommons(ctx context.Context, st *store.Store, region model.Region, fresh bool) error {
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	cp, err := loadCheckpoints(ctx, st, region, fresh)
	if err != nil {
		return err
	}
	prog := &commonsProgress{start: time.Now(), lastLog: time.Now()}
	cc := newCommonsClient(ctx, cp, prog)

	log.Printf("commons: importing %s (progress every 15s)", region.Name)
	err = cc.Fetch(ctx, region.BBox, func(ph []model.Photo) error {
		if err := importPhotos(ctx, st, ph); err != nil {
			return err
		}
		prog.photos += len(ph)
		prog.report(false)
		return nil
	})
	prog.report(true)
	if err != nil {
		return err
	}
	log.Printf("commons: done. New photos are pending: run the tagger, then `cluster`.")
	return nil
}

// newCommonsClient wires the client to the checkpoints, so finished boxes
// are skipped and newly finished ones are saved.
func newCommonsClient(ctx context.Context, cp *checkpoints, prog *commonsProgress) *commons.Client {
	cc := commons.New()
	if os.Getenv("VERBOSE") != "" {
		cc.Log = log.Printf
	}
	cc.IsDone = cp.isDone
	cc.MarkDone = func(b model.BBox) error {
		prog.areas++
		prog.report(false)
		return cp.markDone(ctx, b)
	}
	return cc
}

// checkpoints records which boxes of a Commons import are finished, so an
// interrupted import resumes where it stopped.
type checkpoints struct {
	st     *store.Store
	prefix string
	done   map[string]bool
}

// loadCheckpoints reads the region's finished boxes; fresh forgets them.
func loadCheckpoints(ctx context.Context, st *store.Store, region model.Region, fresh bool) (*checkpoints, error) {
	cp := &checkpoints{st: st, prefix: "commons:" + region.Name + ":done:"}
	if fresh {
		if err := st.ClearState(ctx, cp.prefix); err != nil {
			return nil, err
		}
	}
	done, err := st.StateKeys(ctx, cp.prefix)
	if err != nil {
		return nil, err
	}
	cp.done = done
	if len(done) > 0 {
		log.Printf("commons: resuming, %d areas already done (use -fresh to start over)", len(done))
	}
	return cp, nil
}

// key is the state key for box b; coordinates are rounded so the same box
// always gets the same key.
func (cp *checkpoints) key(b model.BBox) string {
	return fmt.Sprintf("%s%.5f,%.5f,%.5f,%.5f", cp.prefix, b.MinLon, b.MinLat, b.MaxLon, b.MaxLat)
}

// isDone reports whether b was finished by an earlier run.
func (cp *checkpoints) isDone(b model.BBox) bool { return cp.done[cp.key(b)] }

// markDone saves b as finished, with the time it finished.
func (cp *checkpoints) markDone(ctx context.Context, b model.BBox) error {
	return cp.st.SetState(ctx, cp.key(b), time.Now().UTC().Format(time.RFC3339))
}

// commonsProgress logs import progress at most every 15 seconds.
type commonsProgress struct {
	photos, areas  int
	start, lastLog time.Time
}

// report logs progress if 15 s have passed since the last report, or
// always when force is set.
func (p *commonsProgress) report(force bool) {
	if !force && time.Since(p.lastLog) <= 15*time.Second {
		return
	}
	log.Printf("commons: %d photos imported, %d areas finished (%s)", p.photos, p.areas, time.Since(p.start).Round(time.Second))
	p.lastLog = time.Now()
}
