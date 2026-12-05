// Package label names spots with Claude, from the titles of the photos
// taken there.
package label

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// Spot is what the model is shown about one spot.
type Spot struct {
	Region string   `json:"region"`
	Lat    float64  `json:"lat"`
	Lon    float64  `json:"lon"`
	Genres []string `json:"genres"` // most common first
	Titles []string `json:"titles"` // photo titles, spread across photographers
}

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

// Claude names spots with Claude Haiku.
type Claude struct {
	client anthropic.Client
}

// New uses the default credentials: ANTHROPIC_API_KEY, or a profile from `ant auth login`.
func New() *Claude {
	return &Claude{client: anthropic.NewClient()}
}

// CacheKey identifies the input together with the model and prompt, so an
// unchanged spot can reuse the name it was given last time.
func (c *Claude) CacheKey(s Spot) string {
	b, _ := json.Marshal(s)
	h := sha256.Sum256([]byte(model + "\x00" + promptVersion + "\x00" + string(b)))
	return hex.EncodeToString(h[:])
}

// ErrNoName means the model gave no usable name; keep the fallback label.
var ErrNoName = errors.New("no usable name")

func (c *Claude) Name(ctx context.Context, s Spot) (string, error) {
	in, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}
	resp, err := c.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     model,
		MaxTokens: 1024, // leaves room for thinking before the short answer
		System:    []anthropic.TextBlockParam{{Text: system}},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffortLow,
			Format: anthropic.JSONOutputFormatParam{Schema: schema},
		},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(string(in))),
		},
	})
	if err != nil {
		return "", err
	}
	if resp.StopReason != anthropic.StopReasonEndTurn {
		return "", fmt.Errorf("%w: stop reason %s", ErrNoName, resp.StopReason)
	}
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			var out struct{ Name string }
			if err := json.Unmarshal([]byte(t.Text), &out); err != nil {
				return "", fmt.Errorf("%w: %w", ErrNoName, err)
			}
			return clean(out.Name)
		}
	}
	return "", fmt.Errorf("%w: no text in response", ErrNoName)
}

func clean(name string) (string, error) {
	name = strings.Trim(strings.TrimSpace(name), `"'.`)
	if name == "" || len(name) > 80 {
		return "", fmt.Errorf("%w: %q", ErrNoName, name)
	}
	return name, nil
}
