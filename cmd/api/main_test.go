package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWelcome(t *testing.T) {
	w := httptest.NewRecorder()
	welcome(w, httptest.NewRequest("GET", "/", nil))

	want := `{"message":"Welcome to the lookout!"}`
	if got := strings.TrimSpace(w.Body.String()); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

const sampleYahooResponse = `{
  "chart": {
    "result": [{
      "meta": {
        "symbol": "^GSPC",
        "regularMarketPrice": 7378.44,
        "regularMarketChangePercent": 0.398,
        "chartPreviousClose": 7349.16,
        "regularMarketTime": 1798059600
      },
      "timestamp": [1797949800, 1798036200],
      "indicators": {
        "quote": [{"close": [7318.06982421875, 7378.43994140625]}]
      }
    }]
  }
}`

func TestFetchSp500UsesDailyBarChange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(sampleYahooResponse))
	}))
	defer server.Close()

	got, err := fetchSp500(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("fetchSp500 failed: %v", err)
	}
	if got.Symbol != "^GSPC" {
		t.Errorf("symbol = %q, want ^GSPC", got.Symbol)
	}
	if got.Price == nil || *got.Price != 7378.44 {
		t.Errorf("price = %v, want 7378.44", got.Price)
	}
	if got.ChangePercent < 0.824 || got.ChangePercent > 0.826 {
		t.Errorf("changePercent = %v, want ~0.825", got.ChangePercent)
	}
	if got.AsOf == nil || *got.AsOf != 1798059600 {
		t.Errorf("asOf = %v, want 1798059600", got.AsOf)
	}
}

func TestSp500HandlerCORS(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sampleYahooResponse))
	}))
	defer upstream.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/sp500", sp500Handler(upstream.Client(), upstream.URL))
	handler := withCORS(mux)

	preflight := httptest.NewRecorder()
	handler.ServeHTTP(preflight, httptest.NewRequest(http.MethodOptions, "/api/sp500", nil))
	if preflight.Code != http.StatusNoContent {
		t.Errorf("preflight status = %d, want 204", preflight.Code)
	}
	if preflight.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("missing CORS header: %v", preflight.Header())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/sp500", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", w.Code)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("missing CORS header on GET: %v", w.Header())
	}
	if !strings.Contains(w.Body.String(), `"changePercent":0.82494`) {
		t.Errorf("unexpected body: %s", w.Body.String())
	}
}
