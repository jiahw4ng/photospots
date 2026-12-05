package main

import (
	"context"
	"log"
	"time"

	"photospots/internal/cluster"
	"photospots/internal/label"
	"photospots/internal/model"
	"photospots/internal/spots"
	"photospots/internal/store"
)

// clusterSpots rebuilds the region's spots, then names them unless names is false.
func clusterSpots(ctx context.Context, st *store.Store, region model.Region, names bool) error {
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
	if names {
		nameSpots(ctx, st, region)
	}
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
