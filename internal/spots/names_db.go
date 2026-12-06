package spots

import (
	"context"

	"github.com/jackc/pgx/v5"

	"photospots/internal/label"
	"photospots/internal/model"
	"photospots/internal/store"
)

// Up to this many photo titles per spot, spread across photographers so one
// person's series of shots doesn't fill the list.
const titlesPerSpot = 30

// loadNameTasks reads what the namer is shown for each of the region's spots:
// its main genres and photo titles, one title per photographer before seconds.
func loadNameTasks(ctx context.Context, st *store.Store, region model.Region, n Namer) ([]nameTask, error) {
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
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (nameTask, error) {
		t := nameTask{in: label.Spot{Region: region.Name}}
		if err := r.Scan(&t.id, &t.in.Lat, &t.in.Lon, &t.in.Genres, &t.in.Titles); err != nil {
			return t, err
		}
		t.key = n.CacheKey(t.in)
		return t, nil
	})
}

// applyCachedNames labels every task whose name is cached and returns the
// tasks that still need one.
func applyCachedNames(ctx context.Context, st *store.Store, tasks []nameTask) (missing []nameTask, err error) {
	cached, err := cachedNames(ctx, st, tasks)
	if err != nil {
		return tasks, err
	}
	for i, t := range tasks {
		name, ok := cached[t.key]
		if !ok {
			missing = append(missing, t)
			continue
		}
		if err := setLabel(ctx, st, t.id, name); err != nil {
			return append(missing, tasks[i:]...), err
		}
	}
	return missing, nil
}

// cachedNames maps the tasks' cache keys to names given in earlier runs.
func cachedNames(ctx context.Context, st *store.Store, tasks []nameTask) (map[string]string, error) {
	keys := make([]string, len(tasks))
	for i, t := range tasks {
		keys[i] = t.key
	}
	rows, err := st.DB.Query(ctx, `SELECT input_hash, label FROM spot_label_cache WHERE input_hash = ANY($1)`, keys)
	if err != nil {
		return nil, err
	}
	type entry struct{ key, name string }
	entries, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (entry, error) {
		var e entry
		err := r.Scan(&e.key, &e.name)
		return e, err
	})
	cached := make(map[string]string, len(entries))
	for _, e := range entries {
		cached[e.key] = e.name
	}
	return cached, err
}

// saveName caches a new name and labels the spot with it.
func saveName(ctx context.Context, st *store.Store, t nameTask, name string) error {
	if _, err := st.DB.Exec(ctx, `
		INSERT INTO spot_label_cache (input_hash, label) VALUES ($1, $2)
		ON CONFLICT (input_hash) DO UPDATE SET label = EXCLUDED.label, created_at = now()`, t.key, name); err != nil {
		return err
	}
	return setLabel(ctx, st, t.id, name)
}

// setLabel sets the spot's label.
func setLabel(ctx context.Context, st *store.Store, id int, name string) error {
	_, err := st.DB.Exec(ctx, `UPDATE spots SET label = $2 WHERE id = $1`, id, name)
	return err
}
