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

// Name asks Claude for the spot's name. ErrNoName means it gave no usable
// one; other errors are from the API (credentials, network, limits).
func (c *Claude) Name(ctx context.Context, s Spot) (string, error) {
	params, err := request(s)
	if err != nil {
		return "", err
	}
	resp, err := c.client.Messages.New(ctx, params)
	if err != nil {
		return "", err
	}
	return parseName(resp)
}

// request shows the model the spot as JSON and asks for {"name": ...}.
func request(s Spot) (anthropic.MessageNewParams, error) {
	in, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return anthropic.MessageNewParams{}, err
	}
	return anthropic.MessageNewParams{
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
	}, nil
}

// parseName reads the name from a finished response's JSON text block.
func parseName(resp *anthropic.Message) (string, error) {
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

// clean trims quotes and punctuation the model may add, and rejects empty
// or rambling names.
func clean(name string) (string, error) {
	name = strings.Trim(strings.TrimSpace(name), `"'.`)
	if name == "" || len(name) > 80 {
		return "", fmt.Errorf("%w: %q", ErrNoName, name)
	}
	return name, nil
}
