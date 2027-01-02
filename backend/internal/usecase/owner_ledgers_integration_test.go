package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func openOwnerLedgerFixture(t *testing.T) *gorm.DB {
	t.Helper()
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	if !filepath.IsAbs(socket) {
		t.Fatal("PACKDEE_TEST_SOCKET must be an absolute local socket directory")
	}
	info, err := os.Stat(socket)
	if err != nil || !info.IsDir() {
		t.Fatal("PACKDEE_TEST_SOCKET is not a directory")
	}
	params := url.Values{"host": {socket}, "sslmode": {"disable"}, "connect_timeout": {"5"}}
	dsn := url.URL{Scheme: "postgres", Path: "/postgres", RawQuery: params.Encode()}
	cfg := &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true}
	admin, err := gorm.Open(postgres.Open(dsn.String()), cfg)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := admin.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	schema := "test_owner_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := admin.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := admin.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Errorf("remove disposable schema: %v", err)
		}
	})
	params.Set("search_path", schema)
	dsn.RawQuery = params.Encode()
	g, err := gorm.Open(postgres.Open(dsn.String()), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	testPool, err := g.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = testPool.Close() })
	if err := g.AutoMigrate(
		&db.AccountModel{}, &db.FinanceAdPreference{}, &db.WarehouseModel{}, &db.ProductModel{}, &db.WarehouseStockModel{},
		&db.OrderModel{}, &db.AnousithShipment{}, &db.OrderItemModel{}, &db.MoneyEvent{}, &db.CashDayClose{},
		&db.CODRemittanceBatch{}, &db.CODRemittanceLine{}, &db.CODAdvance{}, &db.CODSupplementLine{}, &db.StockMovement{}, &db.StockReservation{}, &db.StockReservationLine{}, &db.StockTransfer{},
		&db.PurchaseSKUCost{}, &db.ReturnInspection{}, &db.ReturnInspectionItem{}, &db.CarrierRedispatch{}, &db.CarrierRedispatchItem{},
	); err != nil {
		t.Fatal(err)
	}
	return g
}

func insertOwnerFixtures(t *testing.T, g *gorm.DB, rows ...any) {
	t.Helper()
	for _, row := range rows {
		if err := g.Create(row).Error; err != nil {
			t.Fatalf("create synthetic %T: %v", row, err)
		}
	}
}

func TestOwnerMoneyAndCloseIntegration(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	ctx := context.Background()
	account, foreign := uuid.NewString(), uuid.NewString()
	u := &Orders{db: g}
	order, foreignOrder := testCarrierOrder(account), testCarrierOrder(foreign)
	order.TotalAmount, foreignOrder.TotalAmount = 10000, 10000
	insertOwnerFixtures(t, g, &order, &foreignOrder)
	date := time.Now().In(time.FixedZone("ICT", 7*3600)).Format(time.DateOnly)
	receipt := MoneyInput{Kind: "receipt", Reference: "synthetic-receipt", OrderID: order.ID, AmountMinor: 10000, Currency: "LAK", Method: "cash", Date: date, Confirmed: true}
	first, err := u.RecordMoney(ctx, account, "fixture-owner", receipt)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := u.RecordMoney(ctx, account, "fixture-owner", receipt); err != nil || again.ID != first.ID {
		t.Fatalf("identical receipt retry: %v", err)
	}
	changed := receipt
	changed.AmountMinor--
	if _, err := u.RecordMoney(ctx, account, "fixture-owner", changed); !errors.Is(err, ErrMoneyConflict) {
		t.Fatalf("changed reference reuse: %v", err)
	}
	changed.Reference, changed.OrderID = "foreign-reference", foreignOrder.ID
	if _, err := u.RecordMoney(ctx, account, "fixture-owner", changed); !errors.Is(err, ErrMoneyConflict) {
		t.Fatalf("cross-tenant order access: %v", err)
	}
	refund := receipt
	refund.Kind, refund.Reference, refund.AmountMinor = "refund", "synthetic-refund", 2000
	if _, err := u.RecordMoney(ctx, account, "fixture-owner", refund); err != nil {
		t.Fatal(err)
	}
	expense := MoneyInput{Kind: "expense", Category: "utilities", Note: "Synthetic expense", Reference: "synthetic-expense", AmountMinor: 500, Currency: "LAK", Method: "transfer", Date: date, Confirmed: true}
	if _, err := u.RecordMoney(ctx, account, "fixture-owner", expense); err != nil {
		t.Fatal(err)
	}
	if _, err := u.RecordMoney(ctx, foreign, "fixture-owner", expense); err != nil {
		t.Fatalf("reference must be scoped to workspace: %v", err)
	}
	view, err := u.CashOverview(ctx, account, date, date)
	if err != nil || len(view.Totals) != 1 || len(view.Events) != 3 {
		t.Fatalf("cash overview: %+v, %v", view, err)
	}
	total := view.Totals[0]
	if total.ReceiptsMinor != 10000 || total.RefundsMinor != 2000 || total.ExpenseMinor != 500 || total.NetFlowMinor != 7500 {
		t.Fatalf("cash totals: %+v", total)
	}
	closeInput := CloseDayInput{Date: date, Note: "Fixture close", Confirmed: true}
	closed, err := u.CloseCashDay(ctx, account, "fixture-owner", closeInput)
	if err != nil || len(closed.Totals) != 1 || !reflect.DeepEqual(closed.Totals[0], total) {
		t.Fatalf("close: %+v, %v", closed, err)
	}
	again, err := u.CloseCashDay(ctx, account, "fixture-owner", closeInput)
	if err != nil || again.ClosedAt.Sub(closed.ClosedAt).Abs() > time.Microsecond || len(again.Totals) != 1 || !reflect.DeepEqual(again.Totals[0], total) {
		t.Fatalf("closure replay: %+v, %v", again, err)
	}
	expense.Reference = "closed-day-retry"
	if _, err := u.RecordMoney(ctx, account, "fixture-owner", expense); !errors.Is(err, ErrClosedCashDate) {
		t.Fatalf("closed date accepted a new expense: %v", err)
	}
	if _, err := u.RecordMoney(ctx, foreign, "fixture-owner", expense); err != nil {
		t.Fatalf("closure affected another workspace: %v", err)
	}
}

func TestOwnerReturnAndTransferIntegration(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	ctx := context.Background()
	account, foreign := uuid.NewString(), uuid.NewString()
	source := db.WarehouseModel{ID: uuid.NewString(), AccountID: account, Name: "Fixture source", IsActive: true}
	destination := db.WarehouseModel{ID: uuid.NewString(), AccountID: account, Name: "Fixture destination", IsActive: true}
	foreignWarehouse := db.WarehouseModel{ID: uuid.NewString(), AccountID: foreign, Name: "Foreign fixture", IsActive: true}
	quantity := int64(5)
	product := db.ProductModel{ID: uuid.NewString(), AccountID: account, Name: "Synthetic SKU", Price: "100", Quantity: &quantity, Variants: `[{"color":"black","size":"L","quantity":5}]`}
	sku := skuKey("black", "L")
	stocks, err := json.Marshal(map[string]int64{sku: quantity})
	if err != nil {
		t.Fatal(err)
	}
	stock := db.WarehouseStockModel{ID: uuid.NewString(), AccountID: account, WarehouseID: source.ID, ProductID: product.ID, Quantity: quantity, SKUStock: string(stocks)}
	cost := db.PurchaseSKUCost{AccountID: account, WarehouseID: source.ID, ProductID: product.ID, SKU: sku, Quantity: quantity, CostMinor: 500, Currency: "LAK", Complete: true}
	order := testCarrierOrder(account)
	requestKey := uuid.NewString()
	order.WarehouseID, order.FulfillmentStatus, order.RequestKey = source.ID, "returned", &requestKey
	item := db.OrderItemModel{ID: uuid.NewString(), OrderID: order.ID, ProductID: product.ID, ProductName: product.Name, Color: "black", Size: "L", Quantity: 3, CostSource: "weighted_purchase", TotalCost: 100}
	insertOwnerFixtures(t, g, &source, &destination, &foreignWarehouse, &product, &stock, &cost, &order, &item)

	orders, inventory := &Orders{db: g}, &Inventory{db: g}
	input := ReturnInspectionInput{RequestKey: uuid.NewString(), Confirmed: true, Note: "Synthetic inspection", Items: []ReturnLineInput{{OrderItemID: item.ID, Sellable: 1, Damaged: 1, Lost: 1}}}
	result, err := orders.InspectReturn(ctx, account, "fixture-owner", order.ID, input)
	if err != nil || len(result.Items) != 1 || result.Items[0].Sellable != 1 || result.Items[0].Damaged != 1 || result.Items[0].Lost != 1 {
		t.Fatalf("return: %+v, %v", result, err)
	}
	if again, err := orders.InspectReturn(ctx, account, "fixture-owner", order.ID, input); err != nil || again.ID != result.ID {
		t.Fatalf("return replay: %v", err)
	}
	changed := input
	changed.Note = "Changed replay"
	if _, err := orders.InspectReturn(ctx, account, "fixture-owner", order.ID, changed); !errors.Is(err, ErrReturnInspection) {
		t.Fatalf("changed inspection replay: %v", err)
	}
	if _, err := orders.InspectReturn(ctx, foreign, "fixture-owner", order.ID, input); !errors.Is(err, ErrReturnInspection) {
		t.Fatalf("cross-tenant return: %v", err)
	}

	checkPool := func(warehouse string, wantQuantity, wantCost int64) {
		t.Helper()
		var row db.WarehouseStockModel
		if err := g.Where("account_id=? AND product_id=? AND warehouse_id=?", account, product.ID, warehouse).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		var counts map[string]int64
		if err := json.Unmarshal([]byte(row.SKUStock), &counts); err != nil || row.Quantity != wantQuantity || counts[sku] != wantQuantity {
			t.Fatalf("warehouse stock: %+v, %v", row, err)
		}
		var evidence db.PurchaseSKUCost
		if err := purchaseCostQuery(g, account, warehouse, product.ID, sku).Take(&evidence).Error; err != nil ||
			!evidence.Complete || evidence.Currency != "LAK" || evidence.Quantity != wantQuantity || evidence.CostMinor != wantCost {
			t.Fatalf("SKU cost: %+v, %v", evidence, err)
		}
	}
	checkPool(source.ID, 6, 533)
	move := StockTransferInput{RequestKey: uuid.NewString(), ProductID: product.ID, SourceID: source.ID, DestinationID: destination.ID, Color: "black", Size: "L", Quantity: 2, Confirmed: true, Note: "Synthetic transfer"}
	transfer, err := inventory.TransferStock(ctx, account, "fixture-owner", move)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := inventory.TransferStock(ctx, account, "fixture-owner", move); err != nil || again.ID != transfer.ID {
		t.Fatalf("transfer replay: %v", err)
	}
	replay := move
	replay.Quantity = 1
	if _, err := inventory.TransferStock(ctx, account, "fixture-owner", replay); !errors.Is(err, ErrStockTransfer) {
		t.Fatalf("changed transfer replay: %v", err)
	}
	replay.RequestKey, replay.DestinationID = uuid.NewString(), foreignWarehouse.ID
	if _, err := inventory.TransferStock(ctx, account, "fixture-owner", replay); !errors.Is(err, ErrStockTransfer) {
		t.Fatalf("cross-tenant destination: %v", err)
	}
	checkPool(source.ID, 4, 356)
	checkPool(destination.ID, 2, 177)
	var catalog db.ProductModel
	if err := g.Where("id=?", product.ID).Take(&catalog).Error; err != nil || catalog.Quantity == nil || *catalog.Quantity != 6 {
		t.Fatalf("catalog stock: %+v, %v", catalog.Quantity, err)
	}
	var movements []db.StockMovement
	if err := g.Where("account_id=? AND product_id=?", account, product.ID).Find(&movements).Error; err != nil || len(movements) != 3 {
		t.Fatalf("stock movements: %+v, %v", movements, err)
	}
	deltas := map[string]int64{}
	for _, movement := range movements {
		deltas[movement.Reason] += movement.Delta
	}
	if deltas["return_received"] != 1 || deltas["transfer_out"] != -2 || deltas["transfer_in"] != 2 {
		t.Fatalf("movement deltas: %+v", deltas)
	}
}
