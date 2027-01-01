package usecase

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCarrierLegCostsSplitDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithCooldown{}, &db.AnousithShipment{}, &db.CarrierParcelSnapshot{}); e != nil {
		t.Fatal(e)
	}
	a, b := uuid.NewString(), uuid.NewString()
	u := NewAnousith(g, strings.Repeat("h", 32), carrier.Client{Transport: &historyFixture{}})
	ctx := context.Background()
	if _, e := u.Connect(ctx, a, "fixture", "fixture"); e != nil {
		t.Fatal(e)
	}
	c, _, e := u.session(g, a)
	if e != nil {
		t.Fatal(e)
	}
	o := testCarrierOrder(a)
	o.DeliveryCourier = "Anousith Express"
	o.DeliveryTracking = "8260000000111"
	o.CarrierMerchant = "123"
	o.ReturnFee = 8000
	insertOwnerFixtures(t, g, &o, &db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: c.Merchant})
	tracks := []string{o.DeliveryTracking, "8260000000222", "8260000000333"}
	for i, track := range tracks {
		if i > 0 {
			insertOwnerFixtures(t, g, &db.CarrierRedispatch{ID: uuid.NewString(), AccountID: a, Merchant: c.Merchant, Tracking: track, ParcelID: track, OrderID: o.ID, ParentTracking: o.DeliveryTracking, AssociationKind: "redispatch"})
		}
		price := float64(8000 + 1000*i)
		origin := time.Now().Format(time.RFC3339)
		charge := 0
		row := carrier.MerchantParcel{ID: json.Number(track), TrackingID: track, PackagePrice: &price, ChargeOnShop: &charge, OriginReceiveDate: &origin, ItemStatus: "ORIGIN_BRANCH_RECEIVED_FORWARD"}
		row.Customer.ID = json.Number(c.Merchant)
		raw, _ := json.Marshal(row)
		insertOwnerFixtures(t, g, &db.CarrierParcelSnapshot{AccountID: a, Provider: "Anousith Express", Merchant: c.Merchant, ParcelID: track, Tracking: track, Revision: c.Revision, Data: raw, LastSeenAt: time.Now()})
	}
	result, e := u.LegCosts(ctx, a, o.ID)
	if e != nil || len(result.Legs) != 3 || result.KnownServiceFeeKIP != 27000 || result.UnknownFeeCount != 0 || result.RecordedReturnFee != 8000 || result.CODFreightDeductedKIP != 0 {
		t.Fatalf("cost evidence: %+v %v", result, e)
	}
	if _, e = u.LegCosts(ctx, b, o.ID); e == nil {
		t.Fatal("cross-workspace order exposed")
	}
	// A stale snapshot is never included in the known sum, and no ledger was written.
	if e = g.Model(&db.CarrierParcelSnapshot{}).Where("account_id=? AND tracking=?", a, tracks[2]).Update("revision", "stale").Error; e != nil {
		t.Fatal(e)
	}
	result, e = u.LegCosts(ctx, a, o.ID)
	if e != nil || result.KnownServiceFeeKIP != 17000 || result.UnknownFeeCount != 1 {
		t.Fatalf("stale cost: %+v %v", result, e)
	}
	var entries int64
	if e = g.Model(&db.MoneyEvent{}).Count(&entries).Error; e != nil || entries != 0 {
		t.Fatal("evidence unexpectedly posted money")
	}
}
