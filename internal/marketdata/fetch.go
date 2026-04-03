package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const frankfurterURL = "https://api.frankfurter.app/latest?from=USD&to=EUR,GBP,PLN,RUB,BYN"

// Payload corresponds to GET /stocks-data.json (актуальные курсы валют к USD).
type Payload struct {
	Source    string             `json:"source"`
	FetchedAt time.Time          `json:"fetched_at"`
	Base      string             `json:"base"`
	Rates     map[string]float64 `json:"rates"`
}

type frankfurterResp struct {
	Amount float64            `json:"amount"`
	Base   string             `json:"base"`
	Date   string             `json:"date"`
	Rates  map[string]float64 `json:"rates"`
}

// Fetch downloads real FX rates (не статические тестовые данные).
func Fetch(ctx context.Context, hc *http.Client) (*Payload, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, frankfurterURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("frankfurter: %s", res.Status)
	}
	var body frankfurterResp
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, err
	}
	return &Payload{
		Source:    "Frankfurter (ECB)",
		FetchedAt: time.Now().UTC(),
		Base:      body.Base,
		Rates:     body.Rates,
	}, nil
}
