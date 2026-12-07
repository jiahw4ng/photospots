package api

import (
	"net/http"
	"time"

	"github.com/sixdouglas/suncalc"
)

// handleGetSun returns golden and blue hours for ?lat=&lon= on ?date=YYYY-MM-DD
// (default today), as local times at that point.
func (s *Server) handleGetSun(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lat, lon, ok := parseLatLon(q)
	if !ok {
		httpError(w, http.StatusBadRequest, errLatLon.Error())
		return
	}
	day, err := day(q.Get("date"), s.zoneAt(lat, lon))
	if err != nil {
		httpError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return
	}
	writeJSON(w, sunTimes(day, lat, lon))
}

// day parses YYYY-MM-DD in loc; empty means today there.
func day(date string, loc *time.Location) (time.Time, error) {
	if date == "" {
		return time.Now().In(loc), nil
	}
	t, err := time.ParseInLocation("2006-01-02", date, loc)
	return t.Add(12 * time.Hour), err
}

// sunTimes uses suncalc's angles: golden hour while the sun is below 6°,
// blue hour approximated as civil twilight (sun between 0° and -6°).
func sunTimes(day time.Time, lat, lon float64) SunDayView {
	// suncalc keys the computation off the instant passed in; use local noon.
	noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, day.Location())
	t := suncalc.GetTimes(noon, lat, lon)
	at := func(n suncalc.DayTimeName) time.Time { return t[n].Value.In(day.Location()) }
	return SunDayView{
		Date:          noon.Format("2006-01-02"),
		TimeZone:      day.Location().String(),
		Sunrise:       at(suncalc.Sunrise),
		Sunset:        at(suncalc.Sunset),
		MorningBlue:   TimeWindowView{at(suncalc.Dawn), at(suncalc.Sunrise)},
		MorningGolden: TimeWindowView{at(suncalc.Sunrise), at(suncalc.GoldenHourEnd)},
		EveningGolden: TimeWindowView{at(suncalc.GoldenHour), at(suncalc.Sunset)},
		EveningBlue:   TimeWindowView{at(suncalc.Sunset), at(suncalc.Dusk)},
	}
}
