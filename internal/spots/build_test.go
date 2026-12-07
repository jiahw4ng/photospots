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

// A patch of open ocean, so the integration test never touches real data.
var testRegion = model.Region{
	Name:     "test-ocean",
	BBox:     model.BBox{MinLon: -30.01, MinLat: -0.01, MaxLon: -29.99, MaxLat: 0.01},
	TimeZone: "UTC",
}

const inTestRegion = `geom && ST_MakeEnvelope(-30.01,-0.01,-29.99,0.01,4326)`

// Integration test: needs a PostGIS database in TEST_DATABASE_URL.
func TestBuildAgainstDatabase(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	seedPhotos(t, st)

	sum, err := Build(ctx, st, testRegion, cluster.DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Spots != 1 {
		t.Fatalf("got %d spots, want 1 (summary %+v)", sum.Spots, sum)
	}
	checkSpotStats(t, st)
	checkSunsetShare(t, st)
	checkNodes(t, st)
	checkNaming(t, st)

	// A rebuild replaces the clusters rather than adding to them.
	if _, err := Build(ctx, st, testRegion, cluster.DefaultParams); err != nil {
		t.Fatal(err)
	}
	checkNodes(t, st)
}

// openTestStore connects, migrates, and clears test rows before and after the test.
func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		st.DB.Exec(ctx, `DELETE FROM photos WHERE source = 'test'`)
		st.DB.Exec(ctx, `DELETE FROM spots WHERE `+inTestRegion)
		st.DB.Exec(ctx, `DELETE FROM spot_nodes WHERE `+inTestRegion)
		st.DB.Exec(ctx, `DELETE FROM spot_label_cache WHERE input_hash LIKE 'test-%'`)
	}
	cleanup()
	t.Cleanup(func() {
		cleanup()
		st.Close()
	})
	return st
}

// seedPhotos adds three groups: one real spot, one prolific photographer
// who must not make a spot alone, and one spot-sized group still waiting
// for the tagger. Two of the spot's six photographers shot sunsets.
func seedPhotos(t *testing.T, st *store.Store) {
	t.Helper()
	var photos []model.Photo
	photos = append(photos, photoGroup("sunset", -30.0, 0.0, 6, 2, 18)...)       // 6 photographers -> a spot, peak at 18h
	photos = append(photos, photoGroup("balcony", -29.995, 0.005, 1, 300, 9)...) // 1 photographer, 300 photos -> not a spot
	photos = append(photos, photoGroup("untagged", -29.992, 0.0, 6, 2, 12)...)   // would be a spot, but still pending tagging
	ctx := context.Background()
	if err := st.UpsertPhotos(ctx, photos); err != nil {
		t.Fatal(err)
	}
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
}

// photoGroup makes each of n photographers take `each` photos a metre
// apart at lon,lat, at the given hour.
func photoGroup(prefix string, lon, lat float64, photographers, each, hour int) []model.Photo {
	var photos []model.Photo
	for p := range photographers {
		for k := range each {
			ts := time.Date(2020, time.Month(1+p%12), 1, hour, 0, 0, 0, time.UTC)
			photos = append(photos, model.Photo{
				Source: "test", SourceID: fmt.Sprintf("%s-%d-%d", prefix, p, k),
				Photographer: fmt.Sprintf("%s-person-%d", prefix, p),
				Lon:          lon + float64(k)*0.00001, Lat: lat,
				TakenLocal: &ts, HasTime: true, ThumbURL: "x",
			})
		}
	}
	return photos
}

func checkSpotStats(t *testing.T, st *store.Store) {
	t.Helper()
	var photographers, photoCount int
	var hours []int32
	err := st.DB.QueryRow(context.Background(), `SELECT photographer_count, photo_count, hour_histogram FROM spots
		WHERE `+inTestRegion).Scan(&photographers, &photoCount, &hours)
	if err != nil {
		t.Fatal(err)
	}
	if photographers != 6 || photoCount != 12 || hours[18] != 6 {
		t.Fatalf("got photographers=%d photos=%d hours[18]=%d, want 6, 12, 6", photographers, photoCount, hours[18])
	}
}

func checkSunsetShare(t *testing.T, st *store.Store) {
	t.Helper()
	var share float32
	err := st.DB.QueryRow(context.Background(), `SELECT sg.share FROM spot_genres sg JOIN genres g ON g.id = sg.genre_id
		JOIN spots s ON s.id = sg.spot_id
		WHERE g.slug = 'sunset' AND s.`+inTestRegion).Scan(&share)
	if err != nil {
		t.Fatal(err)
	}
	if share < 0.33 || share > 0.34 {
		t.Fatalf("sunset share = %v, want 2/6", share)
	}
}

// checkNodes: the one spot has one map cluster at every zoom level, sitting
// on the spot, and nothing else is left in the region.
func checkNodes(t *testing.T, st *store.Store) {
	t.Helper()
	var nodes, ancestors, levels, offSpot int
	err := st.DB.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM spot_nodes WHERE `+inTestRegion+`),
		       count(*), count(DISTINCT a.zoom),
		       count(*) FILTER (WHERE NOT ST_DWithin(n.geom, s.geom, 1e-9))
		FROM spots s JOIN spot_ancestors a ON a.spot_id = s.id JOIN spot_nodes n ON n.id = a.node_id
		WHERE s.`+inTestRegion).Scan(&nodes, &ancestors, &levels, &offSpot)
	if err != nil {
		t.Fatal(err)
	}
	want := MaxNodeZoom - MinNodeZoom + 1
	if nodes != want || ancestors != want || levels != want || offSpot != 0 {
		t.Fatalf("got %d nodes, %d ancestor rows over %d levels, %d off the spot; want %d, %d, %d, 0",
			nodes, ancestors, levels, offSpot, want, want, want)
	}
}

// checkNaming: the first run asks the namer, a second run reuses the cache.
func checkNaming(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	namer := &fakeNamer{}
	ns, err := Name(ctx, st, testRegion, namer)
	if err != nil {
		t.Fatal(err)
	}
	if ns != (NameSummary{Spots: 1, Named: 1}) || namer.calls != 1 {
		t.Fatalf("first naming: %+v, %d calls", ns, namer.calls)
	}
	ns, err = Name(ctx, st, testRegion, namer)
	if err != nil {
		t.Fatal(err)
	}
	if ns != (NameSummary{Spots: 1, Cached: 1}) || namer.calls != 1 {
		t.Fatalf("second naming: %+v, %d calls, want the cached name and no new call", ns, namer.calls)
	}
	var name string
	if err := st.DB.QueryRow(ctx, `SELECT label FROM spots WHERE `+inTestRegion).Scan(&name); err != nil {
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
