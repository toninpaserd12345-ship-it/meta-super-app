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
