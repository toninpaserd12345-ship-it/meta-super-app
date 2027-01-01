package usecase

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCODSnapshotExactBatchDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.CarrierParcelSnapshot{}); err != nil {
		t.Fatal(err)
	}
	a, b := uuid.NewString(), uuid.NewString()
	now := time.Now().UTC().Truncate(time.Second)
	put := func(account, merchant, revision, id, tracking, bill string) {
		t.Helper()
		data, err := json.Marshal(map[string]any{"_id": json.Number(id), "trackingId": tracking, "billNumber": bill, "customerId": map[string]any{"id_list": merchant}, "itemValueKIP": 290000, "realItemValueKIP": 290000, "packagePrice": 9000})
		if err != nil {
			t.Fatal(err)
		}
		if err = g.Create(&db.CarrierParcelSnapshot{AccountID: account, Provider: "Anousith Express", Merchant: merchant, Revision: revision, ParcelID: id, Tracking: tracking, Data: data, LastSeenAt: now}).Error; err != nil {
			t.Fatal(err)
		}
	}
	put(a, "123", "current", "11", "1111111111111", "456")
	put(b, "123", "current", "12", "2222222222222", "456")
	put(a, "999", "current", "13", "3333333333333", "456")
	put(a, "123", "old", "14", "4444444444444", "456")
	put(a, "123", "current", "15", "5555555555555", "789")
	count := int64(1)
	bundle := carrier.CODBundle{ID: "456", ItemCount: &count}
	rows, observed, err := codSnapshotItems(g, a, "123", "current", bundle, 0)
	if err != nil || len(rows.Rows) != 1 || rows.Total != 1 || rows.Rows[0].Tracking != "1111111111111" || rows.Rows[0].RealKIP == nil || *rows.Rows[0].RealKIP != 290000 || !observed.Equal(now) {
		t.Fatalf("unexpected evidence: %+v %v %v", rows, observed, err)
	}
	count = 2
	rows, _, err = codSnapshotItems(g, a, "123", "current", bundle, 0)
	if err == nil || len(rows.Rows) > 0 {
		t.Fatal("partial bundle must not pass")
	}
}
