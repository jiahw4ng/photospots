package api

import "time"

// The JSON the API returns. web/src/api/types.ts mirrors these.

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

type PhotoView struct {
	Title        string     `json:"title"`
	Photographer string     `json:"photographer"`
	ThumbURL     string     `json:"thumb_url"`
	PageURL      string     `json:"page_url"`
	License      string     `json:"license"`
	Source       string     `json:"source"`
	TakenLocal   *time.Time `json:"taken_local,omitempty"`
	Quality      *float32   `json:"quality"`
	Genres       []string   `json:"genres"`
}

type GenreView struct {
	Slug            string `json:"slug"`
	Name            string `json:"name"`
	HiddenByDefault bool   `json:"hidden_by_default"`
	Spots           int    `json:"spots"`
}

type TimeWindowView struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type SunDayView struct {
	Date          string         `json:"date"`
	Sunrise       time.Time      `json:"sunrise"`
	Sunset        time.Time      `json:"sunset"`
	MorningBlue   TimeWindowView `json:"morning_blue_hour"`
	MorningGolden TimeWindowView `json:"morning_golden_hour"`
	EveningGolden TimeWindowView `json:"evening_golden_hour"`
	EveningBlue   TimeWindowView `json:"evening_blue_hour"`
}
