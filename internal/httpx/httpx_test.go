package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Callers post these errors to chat, so they must never contain the URL's query (API keys).
func TestErrorsHideURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, run := range map[string]func() error{
		"bad status": func() error { _, err := Get(context.Background(), srv.URL+"/?key=SECRET"); return err },
		"transport":  func() error { _, err := Get(ctx, srv.URL+"/?key=SECRET"); return err },
	} {
		err := run()
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: err = %v, want an error without the query", name, err)
		}
	}
}
