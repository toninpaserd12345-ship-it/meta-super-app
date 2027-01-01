package meta

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/meta-super-app/backend/internal/domain"
)

type financeSpendCacheEntry struct {
	report    *domain.MetaFinanceSpend
	expiresAt time.Time
}

// FinanceSpend uses a lightweight account summary, not full campaign insights.
// Listing the authorized accounts first prevents arbitrary foreign account access.
func (g *GraphConnector) FinanceSpend(ctx context.Context, user, account, from, through string) (*domain.MetaFinanceSpend, error) {
	token, err := g.userToken(ctx, account)
	if err != nil {
		return nil, err
	}
	key := account + ":" + from + ":" + through
	g.mu.RLock()
	cached, ok := g.financeSpendCache[key]
	g.mu.RUnlock()
	if ok && time.Now().Before(cached.expiresAt) {
		return cached.report, nil
	}
	accounts, err := g.ListAdAccounts(ctx, user, account)
	if err != nil {
		return nil, err
	}
	out := &domain.MetaFinanceSpend{From: from, Through: through, Rows: make([]domain.MetaFinanceSpendRow, len(accounts)), Totals: map[string]float64{}, Complete: len(accounts) > 0}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); out.FXDate, out.FXRates = g.financeFX(ctx, through) }()
	semaphore := make(chan struct{}, 3)
	for i, a := range accounts {
		wg.Add(1)
		go func(i int, a domain.MetaAdAccount) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
				out.Rows[i] = g.financeAccountSpend(ctx, token, a, from, through)
			case <-ctx.Done():
				out.Rows[i] = domain.MetaFinanceSpendRow{AdAccount: a.ID, Name: a.Name, Status: "unavailable"}
			}
		}(i, a)
	}
	wg.Wait()
	for _, row := range out.Rows {
		if row.Spend == nil {
			out.Complete = false
			continue
		}
		out.Totals[row.Currency] += *row.Spend
	}
	out.GeneratedAt = time.Now()
	ttl := 3 * time.Minute
	if !out.Complete {
		ttl = 30 * time.Second
	}
	g.mu.Lock()
	if g.financeSpendCache == nil {
		g.financeSpendCache = make(map[string]financeSpendCacheEntry)
	}
	for k, v := range g.financeSpendCache {
		if time.Now().After(v.expiresAt) {
			delete(g.financeSpendCache, k)
		}
	}
	if len(g.financeSpendCache) < 150 {
		g.financeSpendCache[key] = financeSpendCacheEntry{report: out, expiresAt: time.Now().Add(ttl)}
	}
	g.mu.Unlock()
	return out, nil
}

func (g *GraphConnector) financeAccountSpend(ctx context.Context, token string, a domain.MetaAdAccount, from, through string) domain.MetaFinanceSpendRow {
	row := domain.MetaFinanceSpendRow{AdAccount: a.ID, Name: a.Name, Status: "unavailable"}
	id := strings.TrimPrefix(a.ID, "act_")
	if id == "" || strings.IndexFunc(id, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return row
	}
	base := "https://graph.facebook.com/" + g.cfg.Version + "/act_" + id
	var meta struct {
		Currency  string `json:"currency"`
		Timezone  string `json:"timezone_name"`
		Country   string `json:"business_country_code"`
		TaxStatus *int   `json:"tax_id_status"`
	}
	q := url.Values{"fields": {"currency,timezone_name,business_country_code,tax_id_status"}, "access_token": {token}}
	if err := g.getJSON(ctx, base+"?"+q.Encode(), &meta); err != nil {
		q.Set("fields", "currency,timezone_name")
		if err = g.getJSON(ctx, base+"?"+q.Encode(), &meta); err != nil {
			return row
		}
	}
	if len(meta.Currency) != 3 || strings.IndexFunc(meta.Currency, func(r rune) bool { return r < 'A' || r > 'Z' }) >= 0 || meta.Timezone == "" {
		row.Status = "metadata_missing"
		return row
	}
	row.Currency, row.Timezone = meta.Currency, meta.Timezone
	row.Country, row.TaxStatus = meta.Country, meta.TaxStatus
	q = url.Values{"fields": {"spend,date_start,date_stop"}, "level": {"account"}, "time_range": {fmt.Sprintf(`{"since":"%s","until":"%s"}`, from, through)}, "limit": {"2"}, "access_token": {token}}
	var response struct {
		Data   []graphInsightRow `json:"data"`
		Paging struct {
			Next string `json:"next"`
		} `json:"paging"`
	}
	if err := g.getJSON(ctx, base+"/insights?"+q.Encode(), &response); err != nil {
		return row
	}
	if response.Data == nil || response.Paging.Next != "" {
		row.Status = "invalid_report"
		return row
	}
	if len(response.Data) == 0 {
		row.Status = "no_activity"
		zero := 0.0
		row.Spend = &zero
		return row
	}
	if len(response.Data) != 1 || response.Data[0].DateStart != from || response.Data[0].DateStop != through {
		row.Status = "invalid_report"
		return row
	}
	spend := numberPointer(response.Data[0].Spend)
	if spend == nil || *spend < 0 || math.IsNaN(*spend) || math.IsInf(*spend, 0) {
		row.Status = "invalid_report"
		return row
	}
	row.Spend = spend
	row.Status = "reported"
	return row
}
