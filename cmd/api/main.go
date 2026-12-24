package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

const yahooChartURL = "https://query2.finance.yahoo.com/v8/finance/chart/%5EGSPC?interval=1d&range=2d"

type sp500Response struct {
	Symbol        string   `json:"symbol"`
	Price         *float64 `json:"price"`
	ChangePercent float64  `json:"changePercent"`
	AsOf          *int64   `json:"asOf"`
	FetchedAt     string   `json:"fetchedAt"`
}

type yahooChartResponse struct {
	Chart struct {
		Error *struct {
			Description string `json:"description"`
		} `json:"error"`
		Result []struct {
			Meta struct {
				Symbol                 string   `json:"symbol"`
				RegularMarketPrice     *float64 `json:"regularMarketPrice"`
				RegularMarketChangePct *float64 `json:"regularMarketChangePercent"`
				ChartPreviousClose     *float64 `json:"chartPreviousClose"`
				RegularMarketTime      *int64   `json:"regularMarketTime"`
			} `json:"meta"`
			Timestamp []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Close []*float64 `json:"close"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
	} `json:"chart"`
}

func welcome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Welcome to the lookout!"})
}

func fetchSp500(ctx context.Context, client *http.Client, chartURL string) (sp500Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, chartURL, nil)
	if err != nil {
		return sp500Response{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")

	res, err := client.Do(req)
	if err != nil {
		return sp500Response{}, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return sp500Response{}, errStatusCode(res.StatusCode)
	}

	var data yahooChartResponse
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		return sp500Response{}, err
	}
	if data.Chart.Error != nil {
		return sp500Response{}, errAPI(data.Chart.Error.Description)
	}
	if len(data.Chart.Result) == 0 {
		return sp500Response{}, errAPI("no market data returned")
	}

	result := data.Chart.Result[0]
	var closes []float64
	if len(result.Indicators.Quote) > 0 {
		for _, close := range result.Indicators.Quote[0].Close {
			if close != nil {
				closes = append(closes, *close)
			}
		}
	}

	price := result.Meta.RegularMarketPrice
	if price == nil && len(closes) > 0 {
		last := closes[len(closes)-1]
		price = &last
	}

	var changePercent float64
	switch {
	case price != nil && len(closes) > 1 && closes[len(closes)-2] != 0:
		// Prefer the actual daily-bar change (previous close vs current), since
		// Yahoo's regularMarketChangePercent can disagree with the close bars.
		changePercent = (*price - closes[len(closes)-2]) / closes[len(closes)-2] * 100
	case result.Meta.RegularMarketChangePct != nil:
		changePercent = *result.Meta.RegularMarketChangePct
	case price != nil && result.Meta.ChartPreviousClose != nil && *result.Meta.ChartPreviousClose != 0:
		changePercent = (*price - *result.Meta.ChartPreviousClose) / *result.Meta.ChartPreviousClose * 100
	default:
		return sp500Response{}, errAPI("could not determine S&P 500 change")
	}

	asOf := result.Meta.RegularMarketTime
	if asOf == nil && len(result.Timestamp) > 0 {
		last := result.Timestamp[len(result.Timestamp)-1]
		asOf = &last
	}

	symbol := result.Meta.Symbol
	if symbol == "" {
		symbol = "^GSPC"
	}

	return sp500Response{
		Symbol:        symbol,
		Price:         price,
		ChangePercent: changePercent,
		AsOf:          asOf,
		FetchedAt:     time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func sp500Handler(client *http.Client, chartURL string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		payload, err := fetchSp500(ctx, client, chartURL)
		if err != nil {
			log.Printf("sp500 fetch failed: %v", err)
			http.Error(w, "failed to fetch market data", http.StatusBadGateway)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(payload)
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type apiError string

func (e apiError) Error() string { return string(e) }

func errStatusCode(code int) error { return apiError(http.StatusText(code)) }
func errAPI(msg string) error      { return apiError(msg) }

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8181"
	}

	client := &http.Client{Timeout: 10 * time.Second}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", welcome)
	mux.HandleFunc("GET /api/sp500", sp500Handler(client, yahooChartURL))
	mux.HandleFunc("GET /sp500", sp500Handler(client, yahooChartURL))

	log.Printf("listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, withCORS(mux)))
}
