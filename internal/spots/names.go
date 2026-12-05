package spots

import (
	"context"
	"fmt"
	"log"
	"sync"

	"golang.org/x/sync/errgroup"

	"photospots/internal/label"
	"photospots/internal/model"
	"photospots/internal/store"
)

// Namer gives a spot a readable name. label.Claude implements it.
type Namer interface {
	// CacheKey changes whenever the name could change: different input,
	// model or prompt.
	CacheKey(label.Spot) string
	Name(context.Context, label.Spot) (string, error)
}

type NameSummary struct {
	Spots, Cached, Named, Failed int
}

// Up to this many photo titles per spot, spread across photographers so one
// person's series of shots doesn't fill the list.
const titlesPerSpot = 30

// Parallel requests to the namer.
const nameWorkers = 4

// Name replaces the title-based labels of the region's spots (set by Build)
// with names from n. Spots whose input is unchanged since an earlier run
// reuse the cached name without calling n. A spot that can't be named keeps
// its title-based label. The returned error means naming stopped early,
// e.g. no credentials; spots named before that keep their names.
func Name(ctx context.Context, st *store.Store, region model.Region, n Namer) (NameSummary, error) {
	var sum NameSummary
	rows, err := st.DB.Query(ctx, `
		SELECT s.id, ST_Y(s.geom), ST_X(s.geom),
		       ARRAY(SELECT g.slug FROM spot_genres sg JOIN genres g ON g.id = sg.genre_id
		             WHERE sg.spot_id = s.id AND sg.share >= 0.25 ORDER BY sg.share DESC, g.slug),
		       ARRAY(SELECT title FROM (
		               SELECT title, quality, source_id, row_number() OVER (
		                        PARTITION BY photographer ORDER BY quality DESC NULLS LAST, md5(source_id)) AS rn
		               FROM photos WHERE spot_id = s.id AND status = 'ok' AND title <> ''
		             ) t ORDER BY rn, quality DESC NULLS LAST, md5(source_id) LIMIT $5)
		FROM spots s
		WHERE s.geom && ST_MakeEnvelope($1,$2,$3,$4,4326)
		ORDER BY s.id`,
		region.BBox.MinLon, region.BBox.MinLat, region.BBox.MaxLon, region.BBox.MaxLat, titlesPerSpot)
	if err != nil {
		return sum, err
	}
	type todo struct {
		id  int
		in  label.Spot
		key string
	}
	var spots []todo
	for rows.Next() {
		t := todo{in: label.Spot{Region: region.Name}}
		if err := rows.Scan(&t.id, &t.in.Lat, &t.in.Lon, &t.in.Genres, &t.in.Titles); err != nil {
			rows.Close()
			return sum, err
		}
		t.key = n.CacheKey(t.in)
		spots = append(spots, t)
	}
	if err := rows.Err(); err != nil {
		return sum, err
	}
	sum.Spots = len(spots)

	// Reuse cached names.
	keys := make([]string, len(spots))
	for i, t := range spots {
		keys[i] = t.key
	}
	cached := map[string]string{}
	rows, err = st.DB.Query(ctx, `SELECT input_hash, label FROM spot_label_cache WHERE input_hash = ANY($1)`, keys)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return sum, err
		}
		cached[k] = v
	}
	if err := rows.Err(); err != nil {
		return sum, err
	}

	var missing []todo
	for _, t := range spots {
		if name, ok := cached[t.key]; ok {
			if err := setLabel(ctx, st, t.id, name); err != nil {
				return sum, err
			}
			sum.Cached++
		} else {
			missing = append(missing, t)
		}
	}

	save := func(t todo, name string) error {
		if _, err := st.DB.Exec(ctx, `
			INSERT INTO spot_label_cache (input_hash, label) VALUES ($1, $2)
			ON CONFLICT (input_hash) DO UPDATE SET label = EXCLUDED.label, created_at = now()`, t.key, name); err != nil {
			return err
		}
		return setLabel(ctx, st, t.id, name)
	}
	if len(missing) == 0 {
		return sum, nil
	}

	// The first call runs alone: if it fails (no credentials, no network),
	// stop instead of failing every spot the same way.
	first := missing[0]
	name, err := n.Name(ctx, first.in)
	if err != nil {
		sum.Failed = len(missing)
		return sum, fmt.Errorf("naming spot %d: %w", first.id, err)
	}
	if err := save(first, name); err != nil {
		return sum, err
	}
	sum.Named++

	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(nameWorkers)
	for _, t := range missing[1:] {
		g.Go(func() error {
			name, err := n.Name(gctx, t.in)
			if err != nil {
				if gctx.Err() != nil {
					return gctx.Err()
				}
				log.Printf("names: spot %d keeps its title-based label: %v", t.id, err)
				mu.Lock()
				sum.Failed++
				mu.Unlock()
				return nil
			}
			if err := save(t, name); err != nil {
				return err
			}
			mu.Lock()
			sum.Named++
			mu.Unlock()
			return nil
		})
	}
	return sum, g.Wait()
}

func setLabel(ctx context.Context, st *store.Store, id int, name string) error {
	_, err := st.DB.Exec(ctx, `UPDATE spots SET label = $2 WHERE id = $1`, id, name)
	return err
}
