package meta

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestFinanceSpendReadOnlyAllAccountsAndNativeTotals(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	g := &GraphConnector{cfg: GraphConfig{Version: "v24.0"}, sessions: map[string]*graphSession{"shop": {UserToken: "shop-token", TokenExpiresAt: 4102444800}, "other": {UserToken: "other-token", TokenExpiresAt: 4102444800}}}
	g.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		if r.Method != "GET" {
			t.Errorf("unexpected mutation %s", r.Method)
		}
		if r.URL.Host == "www.bcel.com.la" {
			if r.URL.Query().Get("access_token") != "" {
				t.Fatal("Meta credential leaked")
			}
			body := `<strong>Date: 2027-01-01</strong><table><tr><td data-title="Currency Code">USD 50-100</td><td data-title="Sell Rates">22,761</td></tr><tr><td data-title="Currency Code">THB</td><td data-title="Sell Rates">678.39</td></tr><tr><td data-title="Currency Code">VND</td><td data-title="Sell Rates">0.8728</td></tr></table>`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		}
		token := r.URL.Query().Get("access_token")
		var body string
		switch r.URL.Path {
		case "/v24.0/me/adaccounts":
			if token == "shop-token" {
				body = `{"data":[{"id":"act_1","name":"First"},{"id":"act_2","name":"Second"},{"id":"act_3","name":"Inactive"},{"id":"act_4","name":"Missing"}]}`
			} else {
				body = `{"data":[{"id":"act_9","name":"Other tenant"}]}`
			}
		case "/v24.0/me/businesses":
			body = `{"data":[]}`
		case "/v24.0/act_1", "/v24.0/act_3", "/v24.0/act_4", "/v24.0/act_9":
			body = `{"currency":"USD","timezone_name":"Asia/Vientiane"}`
		case "/v24.0/act_2":
			body = `{"currency":"THB","timezone_name":"Asia/Bangkok"}`
		case "/v24.0/act_1/insights", "/v24.0/act_2/insights", "/v24.0/act_9/insights":
			if r.URL.Query().Get("time_range") != `{"since":"2026-12-02","until":"2027-01-01"}` || r.URL.Query().Get("level") != "account" {
				t.Errorf("wrong scoped period: %s", r.URL.RawQuery)
			}
			amount := "12.34"
			if strings.Contains(r.URL.Path, "act_2") {
				amount = "50.15"
			}
			if strings.Contains(r.URL.Path, "act_9") {
				amount = "999"
			}
			body = fmt.Sprintf(`{"data":[{"spend":"%s","date_start":"2026-12-02","date_stop":"2027-01-01"}]}`, amount)
		case "/v24.0/act_3/insights":
			body = `{"data":[]}`
		case "/v24.0/act_4/insights":
			body = `{"data":null}`
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			body = `{}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	ctx := context.Background()
	result, err := g.FinanceSpend(ctx, "owner", "shop", "2026-12-02", "2027-01-01")
	if err != nil || result.Complete || len(result.Rows) != 4 || result.Totals["USD"] != 12.34 || result.Totals["THB"] != 50.15 {
		t.Fatalf("bad report %#v %v", result, err)
	}
	for _, r := range result.Rows {
		if r.AdAccount == "act_4" && r.Spend != nil {
			t.Fatal("missing spend became zero")
		}
		if r.AdAccount == "act_3" && (r.Status != "no_activity" || r.Spend == nil || *r.Spend != 0) {
			t.Fatal("empty valid result not distinguished")
		}
	}
	mu.Lock()
	before := calls
	mu.Unlock()
	_, err = g.FinanceSpend(ctx, "owner", "shop", "2026-12-02", "2027-01-01")
	mu.Lock()
	after := calls
	mu.Unlock()
	if err != nil || before != after {
		t.Fatal("cached spend refetched")
	}
	foreign, err := g.FinanceSpend(ctx, "owner", "other", "2026-12-02", "2027-01-01")
	if err != nil || !foreign.Complete || len(foreign.Rows) != 1 || foreign.Totals["USD"] != 999 {
		t.Fatalf("tenant cache mixed %#v %v", foreign, err)
	}
}
