package usecase

import (
	"context"
	"math"
	"sort"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	"gorm.io/gorm"
)

type CarrierCODTotals struct {
	Count int      `json:"count"`
	KIP   *int64   `json:"kip"`
	THB   *float64 `json:"thb"`
	USD   *float64 `json:"usd"`
}
type CarrierCODSummary struct {
	Total            int                `json:"total"`
	Covered          int                `json:"covered"`
	Complete         bool               `json:"complete"`
	Unconfirmed      CarrierCODTotals   `json:"unconfirmed"`
	AwaitingTransfer CarrierCODTotals   `json:"awaitingTransfer"`
	Transferred      CarrierCODTotals   `json:"transferred"`
	Unknown          int                `json:"unknown"`
	TransferMinutes  CODTransferMinutes `json:"transferMinutes"`
}

type CODTransferMinute struct {
	Minute string `json:"minute"`
	CarrierCODTotals
}
type CODTransferMinutes struct {
	Groups      []CODTransferMinute `json:"groups"`
	UnknownTime int                 `json:"unknownTime"`
	Covered     int                 `json:"covered"`
	Total       int                 `json:"total"`
	Complete    bool                `json:"complete"`
}

// Group only mutually confirmed and transferred statements by the minute the
// carrier reported, not by presumed bank transaction. The statement creation
// or confirmation filter remains unchanged. Date-only values cannot prove time.
func summarizeCODTransferMinutes(rows []carrier.CODBundle, total int) CODTransferMinutes {
	out := CODTransferMinutes{Groups: []CODTransferMinute{}, Covered: len(rows), Total: total, Complete: len(rows) == total}
	seen := map[string]bool{}
	buckets := map[string]*CarrierCODTotals{}
	for _, r := range rows {
		if r.ID == "" || seen[r.ID] {
			// An ambiguous list must not publish a potentially duplicated subtotal.
			out.Complete = false
			out.Groups = nil
			return out
		}
		seen[r.ID] = true
		if r.Confirmed == nil || r.Transferred == nil || *r.Confirmed != 1 || *r.Transferred != 1 {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, r.TransferDate)
		if err != nil {
			out.UnknownTime++
			continue
		}
		key := t.UTC().Truncate(time.Minute).Format(time.RFC3339)
		if buckets[key] == nil {
			v := codTotals()
			buckets[key] = &v
		}
		addCODTotals(buckets[key], r)
	}
	for key, totals := range buckets {
		out.Groups = append(out.Groups, CODTransferMinute{Minute: key, CarrierCODTotals: *totals})
	}
	sort.Slice(out.Groups, func(i, j int) bool { return out.Groups[i].Minute > out.Groups[j].Minute })
	return out
}

func codTotals() CarrierCODTotals {
	k, t, d := int64(0), 0.0, 0.0
	return CarrierCODTotals{KIP: &k, THB: &t, USD: &d}
}
func addCODTotals(dst *CarrierCODTotals, b carrier.CODBundle) {
	dst.Count++
	if dst.KIP != nil && b.ReportedKIP != nil && *b.ReportedKIP <= 9007199254740991-*dst.KIP {
		*dst.KIP += *b.ReportedKIP
	} else {
		dst.KIP = nil
	}
	add := func(sum **float64, v *float64) {
		if *sum == nil || v == nil || math.Abs(**sum+*v) > 90071992547409 {
			*sum = nil
			return
		}
		**sum = math.Round((**sum+*v)*100) / 100
	}
	add(&dst.THB, b.ReportedTHB)
	add(&dst.USD, b.ReportedUSD)
}

// A carrier-wide, creation-date cohort. These totals are not cash in the bank
// and are never added to Packdee revenue. Publish sums only for a complete scan.
func summarizeCarrierCOD(rows []carrier.CODBundle, total int) CarrierCODSummary {
	out := CarrierCODSummary{Total: total, Covered: len(rows), Complete: len(rows) == total, Unconfirmed: codTotals(), AwaitingTransfer: codTotals(), Transferred: codTotals(), TransferMinutes: summarizeCODTransferMinutes(rows, total)}
	for _, r := range rows {
		if r.Confirmed == nil || r.Transferred == nil {
			out.Unknown++
			continue
		}
		switch {
		case *r.Confirmed == 0 && *r.Transferred == 0:
			addCODTotals(&out.Unconfirmed, r)
		case *r.Confirmed == 1 && *r.Transferred == 0:
			addCODTotals(&out.AwaitingTransfer, r)
		case *r.Confirmed == 1 && *r.Transferred == 1:
			addCODTotals(&out.Transferred, r)
		default:
			out.Unknown++
		}
	}
	if !out.Complete || out.Unknown > 0 {
		for _, group := range []*CarrierCODTotals{&out.Unconfirmed, &out.AwaitingTransfer, &out.Transferred} {
			group.KIP = nil
			group.THB = nil
			group.USD = nil
		}
	}
	return out
}
func (u *Anousith) financeCODSummary(ctx context.Context, g *gorm.DB, a, token, merchant string, from, through time.Time) (*CarrierCODSummary, error) {
	// Bound provider requests, preserve cooldowns, and never call a partial sum complete.
	const maxPages = 5
	rows := []carrier.CODBundle{}
	seen := map[string]bool{}
	total := 0
	for page := 0; page < maxPages; page++ {
		if e := checkCooldown(g, a); e != nil {
			return nil, e
		}
		p, e := u.api.CODBundles(ctx, token, merchant, "all", "", from, through, page*carrier.CODPageSize)
		if x := saveCooldown(g, a, e); x != nil {
			return nil, x
		}
		if e != nil {
			return nil, e
		}
		if page == 0 {
			total = p.Total
		} else if p.Total != total {
			return nil, carrier.Unavailable
		}
		for _, r := range p.Rows {
			if seen[r.ID] {
				return nil, carrier.Unavailable
			}
			seen[r.ID] = true
			rows = append(rows, r)
		}
		if len(rows) > total {
			return nil, carrier.Unavailable
		}
		if len(rows) == total || len(p.Rows) < carrier.CODPageSize {
			break
		}
	}
	out := summarizeCarrierCOD(rows, total)
	return &out, nil
}
