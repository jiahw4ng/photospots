// Package spots rebuilds the spots table from the photos table.
package spots

import (
	"context"

	"photospots/internal/cluster"
	"photospots/internal/model"
	"photospots/internal/store"
)

// Summary is what Build did: photos read, the points clustered from them,
// the spots found, and how many photos ended up in a spot.
type Summary struct {
	Photos, PhotographerPoints, Spots, PhotosInSpots int
}

// Build re-clusters every photo inside region and replaces that region's
// spots and their map clusters.
func Build(ctx context.Context, st *store.Store, region model.Region, params cluster.Params) (Summary, error) {
	photos, err := st.PhotosIn(ctx, region.BBox)
	if err != nil {
		return Summary{}, err
	}
	b := region.BBox
	proj := cluster.NewProjector((b.MinLon+b.MaxLon)/2, (b.MinLat+b.MaxLat)/2)
	points := photographerPoints(photos, proj)
	clusters := cluster.Run(points.points, params)
	spots := describeSpots(clusters, points, photos, proj)
	nodes := buildNodes(spots, proj, (b.MinLat+b.MaxLat)/2)
	if err := replaceSpots(ctx, st, region.BBox, spots, nodes); err != nil {
		return Summary{}, err
	}
	return Summary{
		Photos:             len(photos),
		PhotographerPoints: len(points.points),
		Spots:              len(spots),
		PhotosInSpots:      photosIn(spots),
	}, nil
}
