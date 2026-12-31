// Package docintel reads scans and photos with Azure Document Intelligence (Read model).
// We only use its words and their positions. Table logic is our own (package words),
// so native PDFs and scans go through exactly the same checks.
package docintel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/biomarkly/biomarkly/internal/words"
)

// Client talks to one Document Intelligence resource.
type Client struct {
	Endpoint string // https://<name>.cognitiveservices.azure.com
	Key      string
	HTTP     *http.Client
	Poll     time.Duration
}

// Configured says whether the client can be used.
func (c *Client) Configured() bool { return c != nil && c.Endpoint != "" && c.Key != "" }

type analyzeResult struct {
	Status        string `json:"status"`
	AnalyzeResult struct {
		Pages []struct {
			PageNumber int     `json:"pageNumber"`
			Width      float64 `json:"width"`
			Height     float64 `json:"height"`
			Words      []struct {
				Content    string    `json:"content"`
				Polygon    []float64 `json:"polygon"`
				Confidence float64   `json:"confidence"`
			} `json:"words"`
		} `json:"pages"`
	} `json:"analyzeResult"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Read sends a file and returns words with positions as fractions of the page.
// pages is a Document Intelligence page list like "2,4-5"; empty means all pages.
func (c *Client) Read(ctx context.Context, data []byte, mime, pages string) ([]words.Word, error) {
	if !c.Configured() {
		return nil, errors.New("document intelligence is not configured")
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	url := strings.TrimRight(c.Endpoint, "/") + "/documentintelligence/documentModels/prebuilt-read:analyze?api-version=2024-11-30"
	if pages != "" {
		url += "&pages=" + pages
	}
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Ocp-Apim-Subscription-Key", c.Key)
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		return nil, fmt.Errorf("document intelligence refused the file (status %d)", resp.StatusCode)
	}
	op := resp.Header.Get("Operation-Location")
	if op == "" {
		return nil, errors.New("document intelligence gave no operation link")
	}
	poll := c.Poll
	if poll == 0 {
		poll = 1500 * time.Millisecond
	}
	for i := 0; i < 150; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(poll):
		}
		g, _ := http.NewRequestWithContext(ctx, "GET", op, nil)
		g.Header.Set("Ocp-Apim-Subscription-Key", c.Key)
		r2, err := hc.Do(g)
		if err != nil {
			return nil, err
		}
		var ar analyzeResult
		err = json.NewDecoder(io.LimitReader(r2.Body, 32<<20)).Decode(&ar)
		r2.Body.Close()
		if err != nil {
			return nil, err
		}
		switch ar.Status {
		case "succeeded":
			return toWords(ar), nil
		case "failed":
			msg := "analysis failed"
			if ar.Error != nil {
				msg = ar.Error.Message
			}
			return nil, errors.New(msg)
		}
	}
	return nil, errors.New("document intelligence took too long")
}

func toWords(ar analyzeResult) []words.Word {
	var out []words.Word
	for _, p := range ar.AnalyzeResult.Pages {
		if p.Width <= 0 || p.Height <= 0 {
			continue
		}
		for _, w := range p.Words {
			if len(w.Polygon) < 8 {
				continue
			}
			minx, maxx, miny, maxy := w.Polygon[0], w.Polygon[0], w.Polygon[1], w.Polygon[1]
			for i := 0; i+1 < len(w.Polygon); i += 2 {
				x, y := w.Polygon[i], w.Polygon[i+1]
				if x < minx {
					minx = x
				}
				if x > maxx {
					maxx = x
				}
				if y < miny {
					miny = y
				}
				if y > maxy {
					maxy = y
				}
			}
			out = append(out, words.Word{Page: p.PageNumber, Text: w.Content, X0: minx / p.Width, X1: maxx / p.Width, Y0: miny / p.Height, Y1: maxy / p.Height})
		}
	}
	return out
}
