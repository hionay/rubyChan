// Package httpx is the shared HTTP client for outbound API calls.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Nominatim's usage policy requires an identifying User-Agent; harmless elsewhere.
const userAgent = "rubyChan-matrix-bot/1.0 (https://github.com/hionay/rubyChan)"

const maxBody = 4 << 20

// client has a timeout so a hung API can't pin a command goroutine forever.
var client = &http.Client{Timeout: 10 * time.Second}

// Do sends req with the bot's User-Agent and returns the body of a 200 response.
func Do(req *http.Request) ([]byte, error) {
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		// *url.Error embeds the full URL, API keys included, and callers post errors to chat.
		if ue, ok := errors.AsType[*url.Error](err); ok {
			return nil, fmt.Errorf("%s: %w", req.URL.Host, ue.Err)
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned status %d", req.URL.Host, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBody))
}

// Get fetches url and returns the body of a 200 response.
func Get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, errors.New("invalid request URL") // the parse error would echo the URL
	}
	return Do(req)
}

// GetJSON fetches url and decodes its JSON body into out.
func GetJSON(ctx context.Context, url string, out any) error {
	body, err := Get(ctx, url)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}
