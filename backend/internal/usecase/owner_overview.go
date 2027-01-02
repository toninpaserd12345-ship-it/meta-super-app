package usecase

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

var ErrOwnerOverviewFilter = errors.New("invalid owner overview filter")
var ErrOwnerOverviewRange = errors.New("too many orders; choose a shorter period")

type OwnerOverviewFilter struct {
	From      string `json:"from"`
	Through   string `json:"through"`
	Currency  string `json:"currency"`
	Channel   string `json:"channel"`
	Warehouse string `json:"warehouse"`
}

type OwnerCohort struct {
	Orders                int   `json:"orders"`
	Delivered             int   `json:"delivered"`
	CompletedPOS          int   `json:"completedPOS"`
	CompletedPickup       int   `json:"completedPickup"`
	CompletedCarrier      int   `json:"completedCarrier"`
	CompletedOther        int   `json:"completedOther"`
	Returned              int   `json:"returned"`
	Cancelled             int   `json:"cancelled"`
	NetSalesMinor         int64 `json:"netSalesMinor"`
	CostKnownOrders       int   `json:"costKnownOrders"`
	CostEligibleOrders    int   `json:"costEligibleOrders"`
	KnownProductCostMinor int64 `json:"knownProductCostMinor"`
	VerifiedAdsOrders     int   `json:"verifiedAdsOrders"`
}

type OwnerCOD struct {
	VerifiedGrossLAK   int64 `json:"verifiedGrossLak"`
	VerifiedNetLAK     int64 `json:"verifiedNetLak"`
	RemainingLAK       int64 `json:"remainingLak"`
	ExpectedOpenLAK    int64 `json:"expectedOpenLak"`
	ExpectedOpenOrders int   `json:"expectedOpenOrders"`
	LegacyOrders       int   `json:"legacyOrders"`
	LegacyGrossLAK     int64 `json:"legacyGrossLak"`
}

type OwnerOrderLink struct {
	ID     string `json:"id"`
	Number string `json:"number"`
}

type OwnerQueue struct {
	Count  int              `json:"count"`
	Orders []OwnerOrderLink `json:"orders"`
}

type OwnerSpend struct {
	AdAccount      string    `json:"adAccount"`
	Timezone       string    `json:"timezone"`
	Currency       string    `json:"currency"`
	ImportedAt     time.Time `json:"importedAt"`
	Spend          float64   `json:"spend"`
	UnmatchedSpend *float64  `json:"unmatchedSpend,omitempty"`
}

type OwnerStock struct {
	WarehouseID string   `json:"warehouseId"`
	Warehouse   string   `json:"warehouse"`
	ProductID   string   `json:"productId"`
	Product     string   `json:"product"`
	Quantity    int64    `json:"quantity"`
	OnHand      int64    `json:"onHand"`
	DraftHeld   int64    `json:"draftHeld"`
	Threshold   int64    `json:"threshold"`
	StockDays   *float64 `json:"stockDays,omitempty"`
}

type OwnerWarehouse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type OwnerCapital struct {
	StockMinor               int64     `json:"stockMinor"`
	KnownStockUnits          int64     `json:"knownStockUnits"`
	UnknownStockUnits        int64     `json:"unknownStockUnits"`
	SupplierOutstandingMinor int64     `json:"supplierOutstandingMinor"`
	SupplierOverdueMinor     int64     `json:"supplierOverdueMinor"`
	NextDueDate              *string   `json:"nextDueDate,omitempty"`
	AdvanceOutstandingLAK    int64     `json:"advanceOutstandingLak"`
	CODOutstandingLAK        int64     `json:"codOutstandingLak"`
	CODReviewLAK             int64     `json:"codReviewLak"`
	UnreadLeadAlerts         int64     `json:"unreadLeadAlerts"`
	OpenOlderThan3Days       int64     `json:"openOlderThan3Days"`
	OpenOlderCutoff          time.Time `json:"openOlderCutoff"`
}
type OwnerOverview struct {
	DailyDispatch    OwnerDailyDispatch    `json:"dailyDispatch"`
	CarrierFollowups CarrierFollowupCounts `json:"carrierFollowups"`
	Funnel           *FunnelEvidence       `json:"funnel,omitempty"`
	Capital          OwnerCapital          `json:"capital"`
	Filter           OwnerOverviewFilter   `json:"filter"`
	GeneratedAt      time.Time             `json:"generatedAt"`
	Cohort           OwnerCohort           `json:"cohort"`
	Cash             *CashTotals           `json:"cash,omitempty"`
	FinanceRevenue   *OwnerFinanceRevenue  `json:"financeRevenue,omitempty"`
	COD              OwnerCOD              `json:"cod"`
	Queues           map[string]OwnerQueue `json:"queues"`
	Spend            []OwnerSpend          `json:"spend"`
	LowStock         []OwnerStock          `json:"lowStock"`
	LowStockTotal    int64                 `json:"lowStockTotal"`
	Warehouses       []OwnerWarehouse      `json:"warehouses"`
}

type ownerRemittance struct {
	OrderID string
	Gross   int64
	Net     int64
}

var ownerZone = time.FixedZone("Asia/Vientiane", 7*3600)

func ownerWindow(f OwnerOverviewFilter, now time.Time) (time.Time, time.Time, error) {
	start, err := time.ParseInLocation(time.DateOnly, f.From, ownerZone)
	if err != nil {
		return time.Time{}, time.Time{}, ErrOwnerOverviewFilter
	}
	end, err := time.ParseInLocation(time.DateOnly, f.Through, ownerZone)
	if err != nil || start.After(end) || end.After(start.AddDate(0, 0, 365)) ||
		f.Through > now.In(ownerZone).Format(time.DateOnly) || monetaryScale(f.Currency) == 0 {
		return time.Time{}, time.Time{}, ErrOwnerOverviewFilter
	}
	switch f.Channel {
	case "", "facebook", "whatsapp", "instagram", "unknown":
	default:
		return time.Time{}, time.Time{}, ErrOwnerOverviewFilter
	}
	return start, end.AddDate(0, 0, 1), nil
}

func (u *Orders) OwnerOverview(ctx context.Context, account string, f OwnerOverviewFilter) (OwnerOverview, error) {
	now := time.Now()
	out := OwnerOverview{
		Filter: f, GeneratedAt: now,
		Queues: map[string]OwnerQueue{"packing": {}, "carrier": {}, "returns": {}, "cod": {}},
		Spend:  []OwnerSpend{}, LowStock: []OwnerStock{}, Warehouses: []OwnerWarehouse{},
	}
	start, end, err := ownerWindow(f, now)
	if err != nil {
		return out, err
	}
	err = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&db.WarehouseModel{}).Where("account_id = ?", account).
			Select("id, name").Order("name, id").Scan(&out.Warehouses).Error; err != nil {
			return err
		}
		q := tx.Where("account_id = ? AND created_at >= ? AND created_at < ? AND currency = ?", account, start, end, f.Currency).Where(ownerPackdeeOrderSQL)
		if f.Warehouse != "" {
			found := false
			for _, w := range out.Warehouses {
				found = found || w.ID == f.Warehouse
			}
			if !found {
				return ErrOwnerOverviewFilter
			}
			q = q.Where("warehouse_id = ?", f.Warehouse)
		}
		if f.Channel == "unknown" {
			q = q.Where("COALESCE(customer_platform, '') NOT IN ?", []string{"facebook", "whatsapp", "instagram"})
		} else if f.Channel != "" {
			q = q.Where("customer_platform = ?", f.Channel)
		}
		var orders []db.OrderModel
		if err := q.Order("created_at ASC, id ASC").Limit(10001).Find(&orders).Error; err != nil {
			return err
		}
		if len(orders) > 10000 {
			return ErrOwnerOverviewRange
		}
		if err := attachCarrierFollowups(tx, account, orders, now); err != nil {
			return err
		}
		var codIDs, returnIDs []string
		for _, o := range orders {
			if o.IsCOD {
				codIDs = append(codIDs, o.ID)
			}
			if o.FulfillmentStatus == "returned" {
				returnIDs = append(returnIDs, o.ID)
			}
		}
		remittances, returned, err := ownerEvidence(tx, account, codIDs, returnIDs)
		if err != nil {
			return err
		}
		ads := summarizeOwnerCohort(&out, orders, remittances, returned)
		if f.Channel == "" && f.Warehouse == "" {
			revenue, e := loadOwnerFinanceRevenue(tx, account, f.Currency, orders, remittances, start, end)
			if e != nil {
				return e
			}
			out.FinanceRevenue = &revenue
		}
		worker := *u
		worker.db = tx
		cash, err := worker.CashOverview(ctx, account, f.From, f.Through)
		if err != nil {
			return err
		}
		for _, row := range cash.Totals {
			if row.Currency == f.Currency {
				out.Cash = &row
				break
			}
		}
		if err := loadOwnerSpend(tx, account, start, end, &out, ads); err != nil {
			return err
		}
		if err := loadOwnerStock(tx, account, now.In(ownerZone), &out); err != nil {
			return err
		}
		if err := loadOwnerDailyDispatch(tx, account, now, &out.DailyDispatch); err != nil {
			return err
		}
		out.CarrierFollowups, err = loadCarrierFollowupCounts(tx, account, now)
		if err != nil {
			return err
		}
		return loadOwnerCapital(ctx, &worker, tx, account, f, now.In(ownerZone), &out.Capital)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err == nil {
		out.Funnel, _ = u.channelFunnel(ctx, account, f, now)
	}
	return out, err
}

func ownerEvidence(tx *gorm.DB, account string, codIDs, returnIDs []string) (map[string]ownerRemittance, map[string]bool, error) {
	cod := map[string]ownerRemittance{}
	returned := map[string]bool{}
	if len(codIDs) != 0 {
		var rows []ownerRemittance
		if err := tx.Model(&db.CODRemittanceLine{}).
			Where("account_id = ? AND order_id IN ?", account, codIDs).
			Select("order_id, SUM(gross_lak) AS gross, SUM(net_lak) AS net").
			Group("order_id").Scan(&rows).Error; err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			cod[row.OrderID] = row
		}
	}
	if len(returnIDs) != 0 {
		var complete []string
		// One order can be inspected in multiple visits. Compare inspected units
		// per item against the order before removing it from the review queue.
		if err := tx.Raw(`
			SELECT o.id FROM order_models o
			WHERE o.account_id = ? AND o.id IN ?
			AND EXISTS (SELECT 1 FROM order_item_models i WHERE i.order_id = o.id)
			AND NOT EXISTS (
				SELECT 1 FROM order_item_models i WHERE i.order_id = o.id AND i.quantity > (
					SELECT COALESCE(SUM(ri.sellable + ri.damaged + ri.lost), 0)
					FROM return_inspection_items ri JOIN return_inspections r ON r.id = ri.inspection_id
					WHERE r.account_id = o.account_id AND r.order_id = o.id
					AND ri.account_id = o.account_id AND ri.order_item_id = i.id
				)
			)`, account, returnIDs).Scan(&complete).Error; err != nil {
			return nil, nil, err
		}
		for _, id := range complete {
			returned[id] = true
		}
	}
	return cod, returned, nil
}

const ownerPackdeeOrderSQL = "COALESCE(origin,'')<>'carrier_import' AND external_imported_at IS NULL"

func isExternalCarrierHistory(o db.OrderModel) bool {
	return o.Origin == "carrier_import" || o.ExternalImportedAt != nil
}

// Terminal outcomes for integrated shipments require the same linked evidence as the registry.
func carrierReportFulfillment(o db.OrderModel) string {
	if o.DeliveryCourier == "Anousith Express" {
		switch o.FulfillmentStatus {
		case "delivered":
			if o.CarrierRegistryState != "delivered" {
				return "review"
			}
		case "returned":
			if o.CarrierRegistryState != "returning" || (o.CarrierTrackingStatus != "COMPLETED" && o.CarrierTrackingStatus != "RETURN_COMPLETED" && o.CarrierTrackingStatus != "ORIGIN_BRANCH_RECEIVED_BACKWARD") {
				return "review"
			}
		}
	}
	return o.FulfillmentStatus
}

// Trusted aliases only. This mirrors classifyCarrierRegistry's delivered condition
// for workspace-wide SQL outside the selected-date cohort.
func verifiedDeliveredSQL(alias string) string {
	prefix := alias + "."
	return "(COALESCE(" + prefix + "delivery_courier,'')<>'Anousith Express' OR (" + prefix + "carrier_sync_state='synced' AND " + prefix + "carrier_tracking_status='COMPLETED' AND " + prefix + "delivery_tracking ~ '^[0-9]{8,30}$' AND COALESCE(" + prefix + "carrier_merchant,'')<>'' AND COALESCE(" + prefix + "carrier_parcel_id,'')<>'' AND EXISTS (SELECT 1 FROM anousith_shipments s WHERE s.account_id=" + prefix + "account_id AND s.order_id=" + prefix + "id AND s.merchant=" + prefix + "carrier_merchant AND s.tracking=" + prefix + "delivery_tracking AND s.carrier_status='COMPLETED' AND s.completion_direction=0)))"
}

func verifiedReturnedSQL(alias string) string {
	p := alias + "."
	return "(COALESCE(" + p + "delivery_courier,'')<>'Anousith Express' OR (" + p + "carrier_sync_state='synced' AND " + p + "delivery_tracking ~ '^[0-9]{8,30}$' AND COALESCE(" + p + "carrier_merchant,'')<>'' AND COALESCE(" + p + "carrier_parcel_id,'')<>'' AND EXISTS (SELECT 1 FROM anousith_shipments s WHERE s.account_id=" + p + "account_id AND s.order_id=" + p + "id AND s.merchant=" + p + "carrier_merchant AND s.tracking=" + p + "delivery_tracking AND s.carrier_status=" + p + "carrier_tracking_status AND (s.carrier_status IN ('RETURN_COMPLETED','ORIGIN_BRANCH_RECEIVED_BACKWARD') OR (s.carrier_status='COMPLETED' AND s.completion_direction=1)))))"
}
func summarizeOwnerCohort(out *OwnerOverview, orders []db.OrderModel, cod map[string]ownerRemittance, returned map[string]bool) map[string]bool {
	verifiedAds := map[string]bool{}
	scale := float64(monetaryScale(out.Filter.Currency))
	for _, o := range orders {
		if isExternalCarrierHistory(o) {
			continue
		}
		out.Cohort.Orders++
		evidence := cod[o.ID]
		if o.Currency == "LAK" {
			out.COD.VerifiedGrossLAK += evidence.Gross
			out.COD.VerifiedNetLAK += evidence.Net
		}
		status := carrierReportFulfillment(o)
		switch status {
		case "review":
			addOwnerQueue(out, "carrier", o)
		case "cancelled":
			out.Cohort.Cancelled++
			continue
		case "delivered":
			if o.CODMerchantAdvanceLAK == 0 {
				out.Cohort.Delivered++
				switch {
				case o.Origin == "pos":
					out.Cohort.CompletedPOS++
				case o.DeliveryCourier == "Store Pickup":
					out.Cohort.CompletedPickup++
				case o.DeliveryCourier == "Anousith Express" && o.CarrierSyncState == "synced" && o.CarrierTrackingStatus == "COMPLETED" && numericHistoryTracking.MatchString(o.DeliveryTracking):
					out.Cohort.CompletedCarrier++
				default:
					out.Cohort.CompletedOther++
				}
			}
		case "returned":
			out.Cohort.Returned++
			if !returned[o.ID] {
				addOwnerQueue(out, "returns", o)
			}
		case "pending", "confirmed":
			if o.CarrierSyncState == "" && o.DeliveryTracking == "" {
				addOwnerQueue(out, "packing", o)
			}
		}
		if o.CarrierSyncState == "ambiguous" || o.CarrierSyncState == "accepted" || o.CarrierSyncState == "failed" {
			if o.FulfillmentStatus != "returned" && o.FulfillmentStatus != "delivered" {
				addOwnerQueue(out, "carrier", o)
			}
		}
		reversed := o.FulfillmentStatus == "returned" || o.PaymentStatus == "refunded" || o.CODMerchantAdvanceLAK > 0
		if !reversed && status != "review" {
			out.Cohort.NetSalesMinor += int64(math.Round(o.TotalAmount * scale))
		}
		out.Cohort.CostEligibleOrders++
		if o.CostKnown {
			out.Cohort.CostKnownOrders++
			out.Cohort.KnownProductCostMinor += int64(math.Round(o.ProductCost * scale))
		}
		if o.VerifiedAd != "" && o.AdAccount != "" {
			out.Cohort.VerifiedAdsOrders++
			verifiedAds[o.AdAccount+"\x00"+o.VerifiedAd] = true
		}
		if !o.IsCOD || o.Currency != "LAK" || reversed || status == "review" {
			continue
		}
		remaining := max(0, int64(math.Round(o.CODAmount))-evidence.Gross)
		// Estimated gross from orders not delivered yet, never bank receipts.
		if o.FulfillmentStatus != "delivered" {
			if o.Origin == "carrier_import" || o.ExternalImportedAt != nil {
				continue
			}
			switch o.FulfillmentStatus {
			case "pending", "confirmed", "shipping":
				if remaining > 0 && o.CODTransferStatus != "transferred" {
					out.COD.ExpectedOpenLAK += remaining
					out.COD.ExpectedOpenOrders++
				}
			}
			continue
		}
		if o.CODTransferStatus == "transferred" && remaining > 0 {
			out.COD.LegacyOrders++
			out.COD.LegacyGrossLAK += remaining
		} else {
			out.COD.RemainingLAK += remaining
		}
		if remaining > 0 {
			addOwnerQueue(out, "cod", o)
		}
	}
	return verifiedAds
}

func addOwnerQueue(out *OwnerOverview, key string, order db.OrderModel) {
	queue := out.Queues[key]
	queue.Count++
	if len(queue.Orders) < 5 {
		queue.Orders = append(queue.Orders, OwnerOrderLink{ID: order.ID, Number: order.OrderNumber})
	}
	out.Queues[key] = queue
}

func loadOwnerSpend(tx *gorm.DB, account string, start, end time.Time, out *OwnerOverview, verified map[string]bool) error {
	var snapshots []db.InsightSnapshot
	if err := tx.Where("account_id = ? AND period = ?", account, out.Filter.From+"/"+out.Filter.Through).
		Order("ad_account").Find(&snapshots).Error; err != nil {
		return err
	}
	canCompareAttribution := len(snapshots) > 0 && out.Filter.Channel == "" && out.Filter.Warehouse == "" && out.Filter.Currency == "LAK"
	if canCompareAttribution {
		var otherOrders int64
		if err := tx.Model(&db.OrderModel{}).Where("account_id = ? AND created_at >= ? AND created_at < ? AND COALESCE(currency, '') <> ?", account, start, end, out.Filter.Currency).
			Count(&otherOrders).Error; err != nil {
			return err
		}
		canCompareAttribution = otherOrders == 0
	}
	for _, snapshot := range snapshots {
		var rows []db.SpendSnapshot
		if err := json.Unmarshal([]byte(snapshot.Data), &rows); err != nil {
			return err
		}
		report := OwnerSpend{AdAccount: snapshot.AdAccount, Timezone: snapshot.Zone, ImportedAt: snapshot.UpdatedAt}
		if snapshot.VerifiedZero {
			report.Currency = snapshot.Currency
		}
		matchedPeriod := false
		if loc, err := time.LoadLocation(snapshot.Zone); err == nil {
			matchedPeriod = start.In(loc).Format("2006-01-02 15:04") == out.Filter.From+" 00:00" &&
				end.In(loc).Format("2006-01-02 15:04") == end.Format(time.DateOnly)+" 00:00"
		}
		var unmatched float64
		for _, row := range rows {
			if report.Currency != "" && report.Currency != row.Currency {
				return errors.New("mixed currency in a single spend snapshot")
			}
			report.Currency = row.Currency
			report.Spend += row.Spend
			if !verified[row.AdAccount+"\x00"+row.AdID] {
				unmatched += row.Spend
			}
		}
		if report.Currency != "" && matchedPeriod && canCompareAttribution {
			report.UnmatchedSpend = &unmatched
		}
		out.Spend = append(out.Spend, report)
	}
	return nil
}

func loadOwnerStock(tx *gorm.DB, account string, now time.Time, out *OwnerOverview) error {
	holds := activeHoldQuery(tx, account, "", "").Select("h.warehouse_id,l.product_id,SUM(l.quantity) AS held").Group("h.warehouse_id,l.product_id")
	q := tx.Table("warehouse_stock_models s").
		Joins("JOIN warehouse_models w ON w.id = s.warehouse_id AND w.account_id = s.account_id").
		Joins("JOIN product_models p ON p.id = s.product_id AND p.account_id = s.account_id").
		Joins("LEFT JOIN (?) h ON h.warehouse_id=s.warehouse_id AND h.product_id=s.product_id", holds).
		Where("s.account_id=? AND p.currency=? AND p.status='active' AND w.is_active=true AND GREATEST(0,s.quantity-COALESCE(h.held,0))<=s.alert_threshold", account, out.Filter.Currency)
	if out.Filter.Warehouse != "" {
		q = q.Where("s.warehouse_id = ?", out.Filter.Warehouse)
	}
	if err := q.Session(&gorm.Session{}).Count(&out.LowStockTotal).Error; err != nil {
		return err
	}
	if err := q.Select("s.warehouse_id, w.name AS warehouse, s.product_id, p.name AS product, GREATEST(0,s.quantity-COALESCE(h.held,0)) AS quantity, s.quantity AS on_hand, COALESCE(h.held,0) AS draft_held, s.alert_threshold AS threshold").
		Order("GREATEST(0,s.quantity-COALESCE(h.held,0)), p.name, s.warehouse_id, s.product_id").Limit(20).Scan(&out.LowStock).Error; err != nil {
		return err
	}
	// Stock is a current physical balance. Historical rate is workspace-wide
	// demand, never allocated to an order channel.
	if len(out.LowStock) == 0 {
		return nil
	}
	var productIDs []string
	for _, item := range out.LowStock {
		productIDs = append(productIDs, item.ProductID)
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ownerZone)
	var demand []struct {
		ProductID, WarehouseID string
		Units, Days            int
	}
	if err := tx.Table("order_item_models i").Joins("JOIN order_models o ON o.id = i.order_id").
		Where("o.account_id = ? AND o.currency = ? AND o.created_at >= ? AND o.created_at < ? AND o.fulfillment_status = ? AND o.payment_status <> ? AND COALESCE(o.origin,'')<>'carrier_import' AND o.external_imported_at IS NULL AND COALESCE(o.cod_merchant_advance_lak,0)=0 AND i.product_id IN ?",
			account, out.Filter.Currency, today.AddDate(0, 0, -28), today, "delivered", "refunded", productIDs).Where(verifiedDeliveredSQL("o")).
		Select("i.product_id, o.warehouse_id, SUM(i.quantity) AS units, COUNT(DISTINCT date(o.created_at AT TIME ZONE 'Asia/Vientiane')) AS days").
		Group("i.product_id, o.warehouse_id").Scan(&demand).Error; err != nil {
		return err
	}
	for i := range out.LowStock {
		item := &out.LowStock[i]
		for _, row := range demand {
			if item.ProductID == row.ProductID && item.WarehouseID == row.WarehouseID && row.Units > 0 && row.Days >= 7 && item.OnHand >= 0 {
				days := float64(item.OnHand) * 28 / float64(row.Units)
				item.StockDays = &days
				break
			}
		}
	}
	return nil
}

// Current balances are separate from selected-date sales and payment flows.
func loadOwnerCapital(ctx context.Context, worker *Orders, tx *gorm.DB, account string, f OwnerOverviewFilter, now time.Time, out *OwnerCapital) error {
	stock, err := worker.StockInsights(ctx, account, f.From, f.Through, 30)
	if err != nil {
		return err
	}
	for _, row := range stock.Rows {
		if row.Currency != f.Currency || row.OnHand <= 0 || f.Warehouse != "" && row.WarehouseID != f.Warehouse {
			continue
		}
		if row.VerifiedCostMinor != nil {
			out.StockMinor += *row.VerifiedCostMinor
			out.KnownStockUnits += row.OnHand
		} else {
			out.UnknownStockUnits += row.OnHand
		}
	}
	q := tx.Model(&db.Purchase{}).Where("account_id=? AND currency=? AND total-paid-COALESCE(supplier_credit,0)>0", account, f.Currency)
	if f.Warehouse != "" {
		q = q.Where("warehouse_id=?", f.Warehouse)
	}
	var payable struct {
		SupplierOutstandingMinor, SupplierOverdueMinor int64
		NextDueDate                                    *string
	}
	if err = q.Select("COALESCE(SUM(total-paid-COALESCE(supplier_credit,0)),0) AS supplier_outstanding_minor, COALESCE(SUM(CASE WHEN due_date<>'' AND due_date<? THEN total-paid-COALESCE(supplier_credit,0) ELSE 0 END),0) AS supplier_overdue_minor, MIN(NULLIF(due_date,'')) AS next_due_date", now.Format(time.DateOnly)).Scan(&payable).Error; err != nil {
		return err
	}
	out.SupplierOutstandingMinor = payable.SupplierOutstandingMinor
	out.SupplierOverdueMinor = payable.SupplierOverdueMinor
	out.NextDueDate = payable.NextDueDate
	cod := tx.Model(&db.OrderModel{}).Where("account_id=? AND is_cod AND currency='LAK' AND fulfillment_status='delivered' AND payment_status<>'refunded' AND COALESCE(cod_merchant_advance_lak,0)=0", account).Where(ownerPackdeeOrderSQL)
	if f.Warehouse != "" {
		cod = cod.Where("warehouse_id=?", f.Warehouse)
	}
	amountSQL := "CAST(COALESCE(SUM(GREATEST(0,cod_amount-COALESCE(cod_recorded_gross_lak,0))),0) AS BIGINT)"
	confirmed := verifiedDeliveredSQL("order_models")
	if err = cod.Session(&gorm.Session{}).Where(confirmed).Select(amountSQL).Scan(&out.CODOutstandingLAK).Error; err != nil {
		return err
	}
	// Missing direction is a review balance, not money confirmed owed.
	if err = cod.Session(&gorm.Session{}).Where("NOT COALESCE(" + confirmed + ",false)").Select(amountSQL).Scan(&out.CODReviewLAK).Error; err != nil {
		return err
	}
	advance := tx.Model(&db.CODAdvance{}).Where("cod_advances.account_id=?", account)
	if f.Warehouse != "" {
		advance = advance.Joins("JOIN order_models ON order_models.id=cod_advances.order_id AND order_models.account_id=cod_advances.account_id").Where("order_models.warehouse_id=?", f.Warehouse)
	}
	if err = advance.Select("COALESCE(SUM(cod_advances.gross_lak-cod_advances.recovered_lak),0)").Scan(&out.AdvanceOutstandingLAK).Error; err != nil {
		return err
	}
	if err = tx.Model(&db.LeadModel{}).Where("account_id=? AND alert_read=false", account).Count(&out.UnreadLeadAlerts).Error; err != nil {
		return err
	}
	out.OpenOlderCutoff = now.AddDate(0, 0, -3).Truncate(time.Millisecond)
	open := tx.Model(&db.OrderModel{}).Where("account_id=? AND fulfillment_status NOT IN ('delivered','returned','cancelled') AND payment_status<>'refunded' AND created_at<?", account, out.OpenOlderCutoff).Where(ownerPackdeeOrderSQL)
	if f.Warehouse != "" {
		open = open.Where("warehouse_id=?", f.Warehouse)
	}
	return open.Count(&out.OpenOlderThan3Days).Error
}
