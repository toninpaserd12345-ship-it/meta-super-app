package usecase

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCarrierPerformanceScopesAndIncompleteEvidenceDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithShipment{}, &db.CarrierParcelSnapshot{}); e != nil {
		t.Fatal(e)
	}
	a, b := uuid.NewString(), uuid.NewString()
	now := time.Now().In(ownerZone)
	from, through := now.AddDate(0, 0, -7).Format(time.DateOnly), now.Format(time.DateOnly)
	for _, tc := range []struct {
		account, origin string
		advance         int64
	}{{a, "manual", 0}, {a, "carrier_import", 0}, {a, "manual", 100000}, {b, "manual", 0}} {
		o := testCarrierOrder(tc.account)
		o.CreatedAt = now
		o.Origin = tc.origin
		o.FulfillmentStatus = "delivered"
		o.PaymentStatus = "unpaid"
		o.IsCOD = true
		o.CODAmount = 100000
		o.CODMerchantAdvanceLAK = tc.advance
		o.CarrierSyncState = "synced"
		o.CarrierTrackingStatus = "COMPLETED"
		o.CarrierMerchant = "123"
		o.CarrierParcelID = "fixture"
		o.DeliveryTracking = "8260000000783"
		fee := 9000.0
		o.ActualShipping = &fee
		insertOwnerFixtures(t, g, &o)
		if tc.account == a && tc.origin == "manual" && tc.advance == 0 {
			insertOwnerFixtures(t, g, &db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: "123", CarrierStatus: "COMPLETED", CompletionDirection: completionDirection("COMPLETED", "delivered")})
		}
	}
	legacy := testCarrierOrder(a)
	legacy.CreatedAt = now
	legacy.Origin = "manual"
	legacy.FulfillmentStatus = "delivered"
	legacy.IsCOD = true
	legacy.CODAmount = 100000
	legacy.CarrierSyncState = "synced"
	legacy.CarrierTrackingStatus = "COMPLETED"
	legacy.CarrierMerchant = "123"
	legacy.CarrierParcelID = "legacy"
	legacy.DeliveryTracking = "8260000000784"
	insertOwnerFixtures(t, g, &legacy, &db.AnousithShipment{AccountID: a, OrderID: legacy.ID, Tracking: legacy.DeliveryTracking, Merchant: "123", CarrierStatus: "COMPLETED"})
	u := &Orders{db: g}
	r, e := u.CarrierPerformance(context.Background(), a, from, through)
	if e != nil || len(r.Rows) != 1 || r.Rows[0].Orders != 2 || r.Rows[0].Review != 1 || r.Rows[0].CODReview != 100000 || r.Rows[0].CODOutstanding != 100000 || r.Rows[0].ActualFreight != 9000 || r.ObservationStatus != "not_connected" {
		t.Fatalf("%+v %v", r, e)
	}
	insertOwnerFixtures(t, g, &db.AnousithConnection{AccountID: a, Merchant: "123", Revision: "qa", Ciphertext: []byte("qa-only"), ExpiresAt: now.Add(time.Hour)})
	add := func(account, merchant, tracking, customer, origin, complete string, direction any) {
		raw, _ := json.Marshal(map[string]any{"_id": json.Number("123"), "trackingId": tracking, "customerId": map[string]any{"id_list": customer}, "itemStatus": "COMPLETED", "isBackward": direction, "originReceiveDate": origin, "sendCompleteDate": complete})
		insertOwnerFixtures(t, g, &db.CarrierParcelSnapshot{AccountID: account, Provider: "Anousith Express", Merchant: merchant, ParcelID: tracking, Tracking: tracking, Data: raw, Revision: "qa", LastSeenAt: now})
	}
	accepted := now.Add(-3 * 24 * time.Hour).Format(time.RFC3339)
	complete := now.Add(-24 * time.Hour).Format(time.RFC3339)
	add(a, "123", "999000001", "123", accepted, complete, 0)
	add(a, "123", "999000002", "123", accepted, now.Add(time.Hour).Format(time.RFC3339), 0)
	add(a, "123", "999000003", "123", "", complete, 0)
	add(a, "123", "999000004", "999", accepted, complete, 0)
	add(a, "999", "999000005", "999", accepted, complete, 0)
	add(b, "123", "999000006", "123", accepted, complete, 0)
	add(a, "123", "999000007", "123", accepted, complete, nil)
	add(a, "123", "999000008", "123", accepted, complete, 1)
	r, e = u.CarrierPerformance(context.Background(), a, from, through)
	if e != nil || r.ObservationStatus != "partial" || len(r.Observations) != 1 {
		t.Fatalf("%+v %v", r, e)
	}
	obs := r.Observations[0]
	if obs.Observations != 4 || obs.Delivered != 2 || obs.Returned != 1 || obs.Unlinked != 4 || obs.DeliveryTimesKnown != 1 || obs.AverageDeliveryDays == nil || *obs.AverageDeliveryDays != 2 || obs.MissingAcceptanceDate != 1 || obs.InvalidRows != 2 {
		t.Fatalf("%+v", obs)
	}
}
