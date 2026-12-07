package api

import (
	"log"
	"sync"
	"time"
)

// ZoneFinder names the IANA time zone at a point, such as Asia/Singapore,
// or Etc/GMT-8 out at sea. *tzf.DefaultFinder is one.
type ZoneFinder interface {
	GetTimezoneName(lng, lat float64) string
}

// locations caches loaded time zones by name; loading one reads tzdata.
var locations sync.Map // string -> *time.Location

// zoneAt returns the time zone at lat, lon, so sun times read as local
// clocks there. A point with no known zone, or without a Zones finder, gets UTC.
func (s *Server) zoneAt(lat, lon float64) *time.Location {
	if s.Zones == nil {
		return time.UTC
	}
	name := s.Zones.GetTimezoneName(lon, lat)
	if loc, ok := locations.Load(name); ok {
		return loc.(*time.Location)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		log.Printf("api: time zone %q at %v,%v: %v; using UTC", name, lat, lon, err)
		return time.UTC
	}
	locations.Store(name, loc)
	return loc
}
