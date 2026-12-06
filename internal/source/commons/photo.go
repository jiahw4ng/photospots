package commons

import (
	"strconv"
	"strings"

	"photospots/internal/model"
	"photospots/internal/source"
)

// toPhotos converts pages to photos, skipping files that aren't photos.
func toPhotos(pages map[int]*page, hits []hit) []model.Photo {
	where := make(map[int]hit, len(hits))
	for _, h := range hits {
		where[h.PageID] = h
	}
	out := make([]model.Photo, 0, len(pages))
	for _, pg := range pages {
		if ph, ok := toPhoto(pg, where[pg.PageID]); ok {
			out = append(out, ph)
		}
	}
	return out
}

// toPhoto converts a page and its geosearch hit to a photo; ok is false
// for files that aren't photos.
func toPhoto(pg *page, h hit) (model.Photo, bool) {
	if !isPhoto(pg, h) {
		return model.Photo{}, false
	}
	ii := pg.ImageInfo[0]
	meta := func(k string) string { return source.StripHTML(ii.ExtMetadata[k].Value) }
	ph := model.Photo{
		Source:       "commons",
		SourceID:     strconv.Itoa(pg.PageID),
		Photographer: photographer(meta("Artist"), ii.User),
		Title:        title(meta("ObjectName"), pg.Title),
		Lat:          h.Lat,
		Lon:          h.Lon,
		ThumbURL:     ii.ThumbURL,
		PageURL:      ii.DescriptionURL,
		License:      meta("LicenseShortName"),
	}
	if t, hasTime, ok := source.ParseTaken(ii.ExtMetadata["DateTimeOriginal"].Value); ok {
		ph.TakenLocal, ph.HasTime = &t, hasTime
	}
	return ph, true
}

// isPhoto drops files without metadata or a location, and maps, diagrams,
// PDFs and videos.
func isPhoto(pg *page, h hit) bool {
	if len(pg.ImageInfo) == 0 || (h.Lat == 0 && h.Lon == 0) {
		return false
	}
	mime := pg.ImageInfo[0].Mime
	return strings.HasPrefix(mime, "image/") && mime != "image/svg+xml"
}

// photographer prefers the Artist field, unless it is missing or a long
// credit line, then the uploader.
func photographer(artist, uploader string) string {
	who := artist
	if who == "" || len(who) > 120 {
		who = uploader
	}
	return strings.ToLower(strings.TrimSpace(who))
}

// title prefers ObjectName, then the file name without "File:" and extension.
func title(objectName, pageTitle string) string {
	if objectName != "" {
		return objectName
	}
	return strings.TrimSuffix(strings.TrimPrefix(pageTitle, "File:"), extOf(pageTitle))
}

// extOf returns the file extension of title, with its dot, or "".
func extOf(title string) string {
	if i := strings.LastIndex(title, "."); i >= 0 {
		return title[i:]
	}
	return ""
}
