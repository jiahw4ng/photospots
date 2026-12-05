package spots

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"photospots/internal/cluster"
	"photospots/internal/label"
	"photospots/internal/model"
	"photospots/internal/store"
)

// Integration test: needs a PostGIS database in TEST_DATABASE_URL.
// Uses a patch of open ocean so it never touches real data.
func TestBuildAgainstDatabase(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	region := model.Region{Name: "test-ocean", BBox: model.BBox{MinLon: -30.01, MinLat: -0.01, MaxLon: -29.99, MaxLat: 0.01}, TimeZone: "UTC"}
	cleanup := func() {
		st.DB.Exec(ctx, `DELETE FROM photos WHERE source = 'test'`)
		st.DB.Exec(ctx, `DELETE FROM spots WHERE geom && ST_MakeEnvelope(-30.01,-0.01,-29.99,0.01,4326)`)
		st.DB.Exec(ctx, `DELETE FROM spot_label_cache WHERE input_hash LIKE 'test-%'`)
	}
	cleanup()
	defer cleanup()

	var photos []model.Photo
	add := func(prefix string, lon, lat float64, photographers, each, hour int) {
		for p := 0; p < photographers; p++ {
			for k := 0; k < each; k++ {
				ts := time.Date(2020, time.Month(1+p%12), 1, hour, 0, 0, 0, time.UTC)
				photos = append(photos, model.Photo{
					Source: "test", SourceID: fmt.Sprintf("%s-%d-%d", prefix, p, k),
					Photographer: fmt.Sprintf("%s-person-%d", prefix, p),
					Lon:          lon + float64(k)*0.00001, Lat: lat,
					TakenLocal: &ts, HasTime: true, ThumbURL: "x",
				})
			}
		}
	}
	add("sunset", -30.0, 0.0, 6, 2, 18)       // 6 photographers -> a spot, peak at 18h
	add("balcony", -29.995, 0.005, 1, 300, 9) // 1 photographer, 300 photos -> not a spot
	add("untagged", -29.992, 0.0, 6, 2, 12)   // would be a spot, but still pending tagging
	if err := st.UpsertPhotos(ctx, photos); err != nil {
		t.Fatal(err)
	}
	// Tag everything except the "untagged" group. Two of the six sunset
	// photographers' photos clear the sunset threshold.
	if _, err := st.DB.Exec(ctx, `UPDATE photos SET status = 'ok' WHERE source = 'test' AND source_id NOT LIKE 'untagged-%'`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(ctx, `
		INSERT INTO photo_genres (source, source_id, genre_id, score)
		SELECT p.source, p.source_id, g.id,
		       CASE WHEN p.photographer IN ('sunset-person-0','sunset-person-1') THEN 0.95 ELSE 0.1 END
		FROM photos p, genres g WHERE p.source = 'test' AND g.slug = 'sunset'`); err != nil {
		t.Fatal(err)
	}

	sum, err := Build(ctx, st, region, cluster.DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Spots != 1 {
		t.Fatalf("got %d spots, want 1 (summary %+v)", sum.Spots, sum)
	}
	var photographers, photoCount int
	var hours []int32
	err = st.DB.QueryRow(ctx, `SELECT photographer_count, photo_count, hour_histogram FROM spots
		WHERE geom && ST_MakeEnvelope(-30.01,-0.01,-29.99,0.01,4326)`).Scan(&photographers, &photoCount, &hours)
	if err != nil {
		t.Fatal(err)
	}
	if photographers != 6 || photoCount != 12 || hours[18] != 6 {
		t.Fatalf("got photographers=%d photos=%d hours[18]=%d, want 6, 12, 6", photographers, photoCount, hours[18])
	}
	var share float32
	err = st.DB.QueryRow(ctx, `SELECT sg.share FROM spot_genres sg JOIN genres g ON g.id = sg.genre_id
		JOIN spots s ON s.id = sg.spot_id
		WHERE g.slug = 'sunset' AND s.geom && ST_MakeEnvelope(-30.01,-0.01,-29.99,0.01,4326)`).Scan(&share)
	if err != nil {
		t.Fatal(err)
	}
	if share < 0.33 || share > 0.34 {
		t.Fatalf("sunset share = %v, want 2/6", share)
	}

	// Naming: the first run asks the namer, a second run reuses the cache.
	namer := &fakeNamer{}
	ns, err := Name(ctx, st, region, namer)
	if err != nil {
		t.Fatal(err)
	}
	if ns != (NameSummary{Spots: 1, Named: 1}) || namer.calls != 1 {
		t.Fatalf("first naming: %+v, %d calls", ns, namer.calls)
	}
	ns, err = Name(ctx, st, region, namer)
	if err != nil {
		t.Fatal(err)
	}
	if ns != (NameSummary{Spots: 1, Cached: 1}) || namer.calls != 1 {
		t.Fatalf("second naming: %+v, %d calls, want the cached name and no new call", ns, namer.calls)
	}
	var name string
	if err := st.DB.QueryRow(ctx, `SELECT label FROM spots
		WHERE geom && ST_MakeEnvelope(-30.01,-0.01,-29.99,0.01,4326)`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Test Spot sunset" {
		t.Fatalf("label = %q", name)
	}
}

type fakeNamer struct{ calls int }

func (f *fakeNamer) CacheKey(s label.Spot) string {
	return "test-" + strings.Join(s.Genres, ",") + fmt.Sprintf("-%.5f,%.5f", s.Lat, s.Lon)
}

func (f *fakeNamer) Name(_ context.Context, s label.Spot) (string, error) {
	f.calls++
	return "Test Spot " + strings.Join(s.Genres, ","), nil
}
