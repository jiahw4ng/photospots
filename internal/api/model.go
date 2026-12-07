package api

import "time"

// The JSON the API returns. web/src/api/types.ts must mirror these.

// SpotView is one photography spot (circle) as the map and list show it. DistanceM is set only
// for ?lat=&lon= searches.
type SpotView struct {
	ID                int      `json:"id"`
	Lat               float64  `json:"lat"`
	Lon               float64  `json:"lon"`
	RadiusM           float32  `json:"radius_m"`
	PhotoCount        int      `json:"photo_count"`
	PhotographerCount int      `json:"photographer_count"`
	Score             float32  `json:"score"`
	Label             string   `json:"label"`
	CoverThumb        string   `json:"cover_thumb"`
	HourHistogram     []int32  `json:"hour_histogram"`
	MonthHistogram    []int32  `json:"month_histogram"`
	Genres            []string `json:"genres"` // slugs, most common first
	DistanceM         *float64 `json:"distance_m,omitempty"`
}

// NodeView is one map cluster: the spots near each other at one zoom
// level, counting only those that pass the filters. It sits at their
// photographer-weighted centre. TopSpotID and TopLabel are its best-scored
// spot; when SpotCount is 1 that is the only one.
type NodeView struct {
	ID            int        `json:"id"`
	Lat           float64    `json:"lat"`
	Lon           float64    `json:"lon"`
	SpotCount     int        `json:"spot_count"`
	Photographers int        `json:"photographers"` // summed over its spots
	Bounds        [4]float64 `json:"bounds"`        // minLon, minLat, maxLon, maxLat of its spots
	TopSpotID     int        `json:"top_spot_id"`
	TopLabel      string     `json:"top_label"`
}

// PhotoView represents one gallery photo. Quality is the tagger's aesthetic score
// (about 1-10), nil when untagged; Genres are slugs that passed their threshold.
type PhotoView struct {
	Title        string     `json:"title"`
	Photographer string     `json:"photographer"`
	ThumbURL     string     `json:"thumb_url"`
	PageURL      string     `json:"page_url"`
	License      string     `json:"license"`
	Source       string     `json:"source"`
	TakenLocal   *time.Time `json:"taken_local,omitempty"`
	// Quality is nullable for now since not all photos have been processed.
	Quality *float32 `json:"quality"`
	Genres  []string `json:"genres"`
}

// GenreView is a genre users can filter by. Spots counts the spots that
// have it; HiddenByDefault genres (transport) are left off the map unless picked.
type GenreView struct {
	Slug            string `json:"slug"`
	Name            string `json:"name"`
	HiddenByDefault bool   `json:"hidden_by_default"`
	Spots           int    `json:"spots"`
}

// TimeWindowView is a span of time, such as golden hour.
type TimeWindowView struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// SunDayView is one day's sunrise, sunset, and golden and blue hours, in
// the time zone where they were asked for. TimeZone names that zone (IANA,
// such as Asia/Singapore) so clients show local times there, not the viewer's.
type SunDayView struct {
	Date          string         `json:"date"`
	TimeZone      string         `json:"time_zone"`
	Sunrise       time.Time      `json:"sunrise"`
	Sunset        time.Time      `json:"sunset"`
	MorningBlue   TimeWindowView `json:"morning_blue_hour"`
	MorningGolden TimeWindowView `json:"morning_golden_hour"`
	EveningGolden TimeWindowView `json:"evening_golden_hour"`
	EveningBlue   TimeWindowView `json:"evening_blue_hour"`
}
