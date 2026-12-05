package label

// Bump when the prompt or schema changes, so cached names are regenerated.
const promptVersion = "1"

const model = "claude-haiku-5-5"

const system = `You name photography spots for a map app. You get the titles of photos taken
within about 100 m of one spot, its coordinates and its most common photo genres.

Reply with the name a visitor would recognise for the place, the way a map or guidebook would
write it: "Henderson Waves", "Siloso Beach", "Haw Par Villa", "Kent Ridge Park".

- Take the name from the titles when they name the place, preferring names several titles agree on.
- Ignore noise in titles. noise includes but is not limited to: dates, file numbers, vehicle plates, bus / train / plane / ship numbers,
  species names, photographer names, camera details and words like "panoramio".
- If the titles only name the subject (a bus, a bird, a flower), name the place it was shot:
  a landmark you are confident is at these coordinates, or else the road, park or district.
- Never invent a name. When unsure, a plain description with an area is better: "Bus stop on XYZ Road".
- At most 6 words. No quotes, no country name, no trailing punctuation.`

var schema = map[string]any{
	"type":                 "object",
	"properties":           map[string]any{"name": map[string]any{"type": "string"}},
	"required":             []string{"name"},
	"additionalProperties": false,
}
