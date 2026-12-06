package cluster

import (
	"math"
	"testing"
)

// Reference values generated with pyproj 3.8.0 (PROJ 9.8.1):
// +proj=tmerc +lon_0=LON0 +lat_0=LAT0 +k=1 +x_0=0 +y_0=0 +ellps=WGS84
var projReference = []struct {
	name       string
	lon0, lat0 float64
	lon, lat   float64
	x, y       float64
}{
	{"Singapore", 103.825, 1.34, 103.825, 1.34, 0.000000, 0.000000},
	{"Singapore", 103.825, 1.34, 103.6, 1.2, -25041.493733, -15479.445335},
	{"Singapore", 103.825, 1.34, 104.05, 1.48, 25038.650436, 15481.762608},
	{"Singapore", 103.825, 1.34, 103.8198, 1.3521, -578.701257, 1337.956771},
	{"London", -0.1, 51.5, -0.5, 51.3, -27897.560796, -22175.185451},
	{"London", -0.1, 51.5, 0.3, 51.7, 27654.409743, 22327.704734},
	{"Sydney", 151.0, -33.8, 150.5, -34.2, -46084.070985, -44481.980355},
	{"Sydney", 151.0, -33.8, 151.3, -33.6, 27844.717076, 22143.054931},
	{"Oslo, wide", 10.0, 60.0, 5.0, 58.0, -295499.610522, -211844.880726},
	{"Oslo, wide", 10.0, 60.0, 15.0, 63.0, 253174.933531, 344163.396770},
	{"far off meridian", 0.0, 0.0, 20.0, 30.0, 1949320.326404, 3494725.886266},
}

func TestProjectorMatchesPROJ(t *testing.T) {
	for _, c := range projReference {
		p := NewProjector(c.lon0, c.lat0)
		x, y := p.Forward(c.lon, c.lat)
		if math.Abs(x-c.x) > 1e-5 || math.Abs(y-c.y) > 1e-5 {
			t.Errorf("%s: Forward(%v, %v) = %.6f, %.6f, PROJ says %.6f, %.6f", c.name, c.lon, c.lat, x, y, c.x, c.y)
		}
		lon, lat := p.Inverse(c.x, c.y)
		if math.Abs(lon-c.lon) > 1e-10 || math.Abs(lat-c.lat) > 1e-10 {
			t.Errorf("%s: Inverse(%.6f, %.6f) = %.12f, %.12f, want %v, %v", c.name, c.x, c.y, lon, lat, c.lon, c.lat)
		}
	}
}

// Across a region, Forward then Inverse lands on the same point to well
// under a millimetre (1e-9 degrees is about 0.1 mm).
func TestProjectorRoundTrip(t *testing.T) {
	p := NewProjector(103.825, 1.34)
	for lon := 103.0; lon <= 104.6; lon += 0.1 {
		for lat := 0.5; lat <= 2.2; lat += 0.1 {
			gotLon, gotLat := p.Inverse(p.Forward(lon, lat))
			if math.Abs(gotLon-lon) > 1e-9 || math.Abs(gotLat-lat) > 1e-9 {
				t.Fatalf("round trip of %v, %v gave %v, %v", lon, lat, gotLon, gotLat)
			}
		}
	}
}

// Distances near the centre are true ground distances: 0.001° of latitude
// is about 110.6 m at the equator (geodesic distance from PROJ: 110.574 m).
func TestProjectorDistance(t *testing.T) {
	p := NewProjector(103.825, 1.34)
	x1, y1 := p.Forward(103.825, 1.34)
	x2, y2 := p.Forward(103.825, 1.341)
	if d := math.Hypot(x2-x1, y2-y1); math.Abs(d-110.574) > 0.01 {
		t.Fatalf("0.001° of latitude = %.3f m, want 110.574", d)
	}
}
