package usecase

import (
	"encoding/json"
	"testing"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCommerceAttributionSavedEvidence(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, ownerZone)
	ad := db.AdEvidence{AdID: "ad", AdAccount: "act_1", Campaign: "campaign", AdSet: "set"}
	amount := 0.0
	order := db.OrderModel{ID: "o", Currency: "LAK", VerifiedAd: "ad", AdAccount: "act_1", FulfillmentStatus: "delivered", IsCOD: true, CODAmount: 100, TotalAmount: 100, ProductCost: 30, CostKnown: true, ActualShipping: &amount, Fees: &amount}
	spend, _ := json.Marshal([]db.SpendSnapshot{{AdID: "ad", AdAccount: "act_1", Campaign: "campaign", AdSet: "set", Currency: "USD", Spend: 2, FX: 10}})
	snapshot := db.InsightSnapshot{AdAccount: "act_1", Zone: "Asia/Vientiane", Data: string(spend)}
	cases := []struct {
		name, zone, account string
		gross, net          int64
		want                *int64
		unattributed        int
	}{
		{"uses net without double deduction", "Asia/Vientiane", "act_1", 100, 90, attributionTestInt(40), 0},
		{"timezone mismatch", "UTC", "act_1", 100, 90, nil, 0},
		{"partial COD", "Asia/Vientiane", "act_1", 50, 40, nil, 0},
		{"unverified account", "Asia/Vientiane", "act_2", 100, 90, nil, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := AttributionReport{Filter: AttributionFilter{Currency: "LAK"}}
			order.AdAccount = tc.account
			snapshot.Zone = tc.zone
			summarizeAttribution(&out, start, start.AddDate(0, 0, 1), []db.OrderModel{order}, []db.AdEvidence{ad}, []db.InsightSnapshot{snapshot}, map[string]ownerRemittance{"o": {Gross: tc.gross, Net: tc.net}}, nil, nil)
			if len(out.Rows) != 1 || out.Unattributed.Orders != tc.unattributed {
				t.Fatalf("unexpected rows: %+v", out)
			}
			got := out.Rows[0].ContributionMinor
			if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
				t.Fatalf("contribution: %v, want %v", got, tc.want)
			}
		})
	}
}

func attributionTestInt(n int64) *int64 { return &n }

func TestCommerceAttributionExcludesOutsideHistoryAndMerchantAdvance(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, ownerZone)
	ad := db.AdEvidence{AdID: "ad", AdAccount: "act_1", Campaign: "campaign", AdSet: "set"}
	zero := 0.0
	own := db.OrderModel{ID: "own", Currency: "LAK", VerifiedAd: "ad", AdAccount: "act_1", FulfillmentStatus: "delivered", TotalAmount: 100, ProductCost: 30, CostKnown: true, ActualShipping: &zero, Fees: &zero}
	external := own
	external.ID = "external"
	external.Origin = "carrier_import"
	imported := own
	imported.ID = "imported"
	imported.ExternalImportedAt = &start
	advance := own
	advance.ID = "advance"
	advance.CODMerchantAdvanceLAK = 100
	spend, _ := json.Marshal([]db.SpendSnapshot{{AdID: "ad", AdAccount: "act_1", Campaign: "campaign", AdSet: "set", Currency: "LAK", Spend: 20, FX: 1}})
	snap := db.InsightSnapshot{AdAccount: "act_1", Zone: "Asia/Vientiane", Data: string(spend)}
	out := AttributionReport{Filter: AttributionFilter{Currency: "LAK"}}
	cash := map[string]attributionCash{"own": {receipt: 100}, "external": {receipt: 100}, "imported": {receipt: 100}, "advance": {receipt: 100}}
	summarizeAttribution(&out, start, start.AddDate(0, 0, 1), []db.OrderModel{own, external, imported, advance}, []db.AdEvidence{ad}, []db.InsightSnapshot{snap}, nil, nil, cash)
	if len(out.Rows) != 1 || out.Rows[0].Orders != 1 || out.Rows[0].SalesMinor != 100 || out.Rows[0].ReceiptsMinor != 100 || out.Rows[0].ContributionMinor == nil || *out.Rows[0].ContributionMinor != 50 || out.Unattributed.Orders != 0 {
		t.Fatalf("outside history or merchant advance contaminated Ads cohort: %+v", out)
	}
}

func TestAttributionCompletionReviewPreventsDecision(t *testing.T) {
	zero := 0.0
	o := db.OrderModel{ID: "review", Currency: "LAK", DeliveryCourier: "Anousith Express", CarrierRegistryState: "review", FulfillmentStatus: "delivered", TotalAmount: 100000, ProductCost: 30000, CostKnown: true, ActualShipping: &zero, Fees: &zero}
	row := AttributionRow{}
	if got := addAttributionOrder(&row, o, ownerRemittance{}, false, attributionCash{receipt: 100000}, 1); got != 0 || row.SalesMinor != 0 || row.ReceiptsMinor != 100000 || len(row.Missing) != 1 || row.Missing[0] != "carrier_completion_review" {
		t.Fatalf("unknown receipt attributed as resolved: %+v", row)
	}
}
