package flickr

import (
	"strings"

	"photospots/internal/model"
	"photospots/internal/source"
)

// https://www.flickr.com/services/api/flickr.photos.licenses.getInfo.html
var licenses = map[int]string{
	0: "All Rights Reserved", 1: "CC BY-NC-SA 2.0", 2: "CC BY-NC 2.0", 3: "CC BY-NC-ND 2.0",
	4: "CC BY 2.0", 5: "CC BY-SA 2.0", 6: "CC BY-ND 2.0", 7: "No known copyright restrictions",
	8: "United States Government Work", 9: "CC0 1.0", 10: "Public Domain Mark 1.0",
	11: "CC BY 4.0", 12: "CC BY-SA 4.0", 13: "CC BY-ND 4.0", 14: "CC BY-NC 4.0",
	15: "CC BY-NC-SA 4.0", 16: "CC BY-NC-ND 4.0",
}

// toPhoto converts a search result to a photo. The taken time is kept only
// when Flickr knows at least the month.
func toPhoto(ap apiPhoto) model.Photo {
	views := ap.Views.Int()
	ph := model.Photo{
		Source:       "flickr",
		SourceID:     ap.ID,
		Photographer: "flickr:" + ap.Owner, // owner NSID is stable; names are not
		Title:        ap.Title,
		Lat:          ap.Latitude.Float(),
		Lon:          ap.Longitude.Float(),
		ThumbURL:     ap.URLM,
		PageURL:      "https://www.flickr.com/photos/" + ap.Owner + "/" + ap.ID,
		License:      licenses[ap.License.Int()],
		Views:        &views,
	}
	if ap.Tags != "" {
		ph.Tags = strings.Fields(ap.Tags)
	}
	// Granularity 0 means an exact timestamp; anything else is month/year/circa.
	// 4 = month known, 6 = year only, 8 = circa: drop those, the month is a guess.
	if ap.Unknown.Int() == 0 && ap.Granularity.Int() <= 4 {
		if t, hasTime, ok := source.ParseTaken(ap.DateTaken); ok {
			ph.TakenLocal = &t
			ph.HasTime = hasTime && ap.Granularity.Int() == 0
		}
	}
	return ph
}
