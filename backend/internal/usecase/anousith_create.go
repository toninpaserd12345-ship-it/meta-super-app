package usecase

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrCarrierDraft = errors.New("invalid or unconfirmed domestic shipment draft")
var ErrCarrierCOD = errors.New("COD requires verified Anousith account")
var carrierPhone = regexp.MustCompile(`^[0-9]{7,8}$`)

// Domestic reference fee from the carrier form: the final measured fee can differ.
func domesticQuote(size, weight int, origin, dest string) float64 {
	base := (200*size + 1900*weight) * 115 / 100
	if weight == 1 && size < 45 {
		base = 8000
	}
	group := func(id string) int {
		switch id {
		case "3", "5", "10", "11", "12", "8", "9":
			return 1
		case "13", "14", "15", "16", "17", "19", "21", "22", "23", "18":
			return 2
		}
		return 0
	}
	if a, b := group(origin), group(dest); a != 0 && b != 0 && a != b {
		base = base * 140 / 100
	}
	fee := float64(base/1000*1000 - 1000)
	switch {
	case size <= 43:
		fee += 1000
	case size <= 50:
		fee += 2000
	case size <= 60:
		fee += 4000
	case size <= 75:
		fee += 5000
	case size <= 80:
		fee += 7000
	case size <= 90:
		fee += 8000
	case size <= 99:
		fee += 10000
	case size <= 120:
		fee += 11000
	case size <= 130:
		fee += 12000
	case size <= 150:
		fee += 14000
	default:
		fee += 15000
	}
	switch {
	case weight >= 41:
		fee += 10000
	case weight >= 16:
		fee += 2000
	case weight >= 6:
		fee += 1000
	}
	return fee
}

func buildCarrierItem(o db.OrderModel, merchant string, d carrier.Directory) (carrier.ItemInput, error) {
	p := o.ShipmentDraft
	if p == nil || o.DeliveryCourier != "Anousith Express" || o.BranchID == "" || o.CarrierCategoryID == "" || merchant == "" {
		return carrier.ItemInput{}, ErrCarrierDraft
	}
	// Validate against current session's directory, never trust the editable order snapshot.
	var origin, dest carrier.Location
	var category carrier.Category
	for _, b := range d.Branches {
		if b.ID == p.OriginBranchID {
			origin = b
		}
		if b.ID == o.BranchID {
			dest = b
		}
	}
	for _, c := range d.Categories {
		if c.ID == o.CarrierCategoryID {
			category = c
		}
	}
	if origin.ID == "" || dest.ID == "" || origin.ProvinceID == "" || dest.ProvinceID == "" || category.ID == "" {
		return carrier.ItemInput{}, ErrCarrierDraft
	}
	phone := strings.TrimPrefix(strings.TrimSpace(p.Phone), "+856")
	if len(phone) > 8 && (strings.HasPrefix(phone, "20") || strings.HasPrefix(phone, "30")) {
		phone = phone[2:]
	}
	if !carrierPhone.MatchString(phone) || strings.TrimSpace(p.Recipient) == "" || strings.TrimSpace(p.ParcelName) == "" {
		return carrier.ItemInput{}, ErrCarrierDraft
	}
	item := carrier.ItemInput{ItemName: p.ParcelName, ReceiverName: p.Recipient, ReceiverPhone: phone, ItemStatus: "REQUESTED", IsCustomerCreated: 1, CategoryID: category.ID, OriginProvinceID: origin.ProvinceID, DestProvinceID: dest.ProvinceID, DestBranchID: dest.ID, OriginBranchID: origin.ID, CustomerID: merchant, IsCOD: "0"}
	if p.FeePaid {
		item.ChargeOnShop = 1
	}
	if p.COD {
		if o.Currency != "LAK" || p.CODAmount <= 0 || p.CODAmount != math.Trunc(p.CODAmount) || p.CODAmount > float64(math.MaxInt32) || !o.IsCOD || p.CODAmount != o.CODAmount {
			return carrier.ItemInput{}, ErrCarrierDraft
		}
		item.IsCOD = "1"
		item.ItemValueKIP = int64(p.CODAmount)
	} else if o.IsCOD && o.CODAmount > 0 {
		return carrier.ItemInput{}, ErrCarrierDraft
	}
	if category.ID == "46" {
		size := p.LengthCM + p.WidthCM + p.HeightCM
		if !(size >= 40 && size <= 350 && p.WeightKg > 0 && p.WeightKg <= 80) {
			return carrier.ItemInput{}, ErrCarrierDraft
		}
		item.Width = int(math.Ceil(size))
		item.Weight = int(math.Ceil(p.WeightKg))
		item.PackagePrice = domesticQuote(item.Width, item.Weight, origin.ProvinceID, dest.ProvinceID)
	} else {
		if category.PackagePrice == nil || *category.PackagePrice <= 0 || category.Title == "" {
			return carrier.ItemInput{}, ErrCarrierDraft
		}
		item.IsExtraItem = 1
		item.ItemName = category.Title
		item.PackagePrice = *category.PackagePrice
	}
	if _, err := strconv.ParseInt(merchant, 10, 64); err != nil {
		return carrier.ItemInput{}, ErrCarrierDraft
	}
	return item, nil
}

func createResult(o db.OrderModel) CarrierCreateResult {
	return CarrierCreateResult{o.CarrierSyncState, o.CarrierParcelID, o.DeliveryTracking}
}

// Reserve a durable submission before sending the non-idempotent mutation.
// A timeout/crash without a parcel ID is ambiguous and must never resend.
func (u *Anousith) CreateShipment(ctx context.Context, a, id string) (CarrierCreateResult, error) {
	var o db.OrderModel
	if err := u.db.WithContext(ctx).Where("account_id=? AND id=?", a, id).First(&o).Error; err != nil {
		return CarrierCreateResult{}, err
	}
	if o.CarrierSyncState != "" {
		return u.reconcileCreate(ctx, a, o)
	}
	if o.ShipmentDraft == nil {
		return CarrierCreateResult{}, ErrCarrierDraft
	}
	initialUpdated := o.UpdatedAt
	verifiedRevision := ""
	if o.ShipmentDraft.COD {
		verifiedSession, verifiedToken, sessionErr := u.session(u.db.WithContext(ctx), a)
		if sessionErr != nil {
			return CarrierCreateResult{}, carrier.Unauthorized
		}
		verifiedRevision = verifiedSession.Revision
		if err := checkCooldown(u.db.WithContext(ctx), a, true); err != nil {
			return CarrierCreateResult{}, err
		}
		verified, err := u.api.CODReady(ctx, verifiedToken, verifiedSession.Merchant)
		if err != nil {
			_ = saveCooldown(u.db.WithContext(ctx), a, err)
			return CarrierCreateResult{}, err
		}
		if !verified {
			return CarrierCreateResult{}, ErrCarrierCOD
		}
	}
	var session db.AnousithConnection
	var token string
	var payload carrier.ItemInput
	reserved := false
	err := u.changeSession(ctx, a, func(tx *gorm.DB) error {
		var e error
		session, token, e = u.session(tx, a)
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return carrier.Unauthorized
		}
		if e != nil {
			return e
		}
		if e = checkCooldown(tx, a, true); e != nil {
			return e
		}
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, id).First(&o).Error; e != nil {
			return e
		}
		if o.CarrierSyncState != "" {
			return nil
		}
		if !o.UpdatedAt.Equal(initialUpdated) || o.ShipmentDraft == nil || (o.ShipmentDraft.COD && session.Revision != verifiedRevision) {
			return ErrShipmentConflict
		}
		if o.FulfillmentStatus != "pending" && o.FulfillmentStatus != "confirmed" || o.DeliveryTracking != "" {
			return ErrShipmentConflict
		}
		directory, e := cachedDirectory(tx, a, session.Revision)
		if e != nil {
			return ErrCarrierDraft
		}
		payload, e = buildCarrierItem(o, session.Merchant, directory)
		if e != nil {
			return e
		}
		now := time.Now().UTC()
		e = tx.Model(&o).Updates(map[string]any{"carrier_sync_state": "submitting", "carrier_merchant": session.Merchant, "carrier_submitted_at": now}).Error
		if e == nil {
			reserved = true
			o.CarrierSyncState = "submitting"
			o.CarrierMerchant = session.Merchant
			o.CarrierSubmittedAt = &now
		}
		return e
	})
	if err != nil {
		return CarrierCreateResult{}, err
	}
	if !reserved {
		return u.reconcileCreate(ctx, a, o)
	}
	externalID, callErr := u.api.CreateItem(ctx, token, payload)
	// Persist even if the browser timed out. Never mark a failed network call retryable.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	state := "ambiguous"
	if callErr == nil && externalID != "" {
		state = "accepted"
	}
	result := u.db.WithContext(finish).Model(&db.OrderModel{}).Where("account_id=? AND id=? AND carrier_sync_state=?", a, id, "submitting").Updates(map[string]any{"carrier_sync_state": state, "carrier_parcel_id": externalID})
	if result.Error != nil {
		return CarrierCreateResult{}, result.Error
	}
	if result.RowsAffected != 1 {
		return CarrierCreateResult{}, ErrShipmentConflict
	}
	o.CarrierSyncState = state
	o.CarrierParcelID = externalID
	if callErr != nil {
		_ = saveCooldown(u.db.WithContext(finish), a, callErr)
		return createResult(o), nil
	}
	// Best-effort tracking lookup, bounded independently of the committed creation.
	lookup, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	if result, err := u.reconcileCreate(lookup, a, o); err == nil {
		return result, nil
	}
	return createResult(o), nil
}

func (u *Anousith) reconcileCreate(ctx context.Context, a string, o db.OrderModel) (CarrierCreateResult, error) {
	if o.CarrierSyncState != "accepted" || o.CarrierParcelID == "" || o.CarrierSubmittedAt == nil {
		return createResult(o), nil
	}
	g := u.db.WithContext(ctx)
	session, token, err := u.session(g, a)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return createResult(o), carrier.Unauthorized
	}
	if err != nil {
		return createResult(o), err
	}
	if session.Merchant != o.CarrierMerchant {
		return createResult(o), ErrShipmentConflict
	}
	if err = checkCooldown(g, a, true); err != nil {
		return createResult(o), err
	}
	zone, err := time.LoadLocation("Asia/Vientiane")
	if err != nil {
		zone = time.FixedZone("ICT", 7*3600)
	}
	parcels, err := u.api.Requested(ctx, token, session.Merchant, o.CarrierSubmittedAt.In(zone))
	if err != nil {
		_ = saveCooldown(g, a, err)
		return createResult(o), err
	}
	for _, p := range parcels {
		if p.ID != o.CarrierParcelID || strings.TrimSpace(p.Tracking) == "" {
			continue
		}
		err = g.Transaction(func(tx *gorm.DB) error {
			var current db.OrderModel
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, o.ID).First(&current).Error; e != nil {
				return e
			}
			if current.CarrierSyncState == "synced" {
				o = current
				return nil
			}
			if current.CarrierSyncState != "accepted" || current.CarrierParcelID != p.ID || current.CarrierMerchant != session.Merchant {
				return ErrShipmentConflict
			}
			link := db.AnousithShipment{AccountID: a, OrderID: o.ID, Merchant: session.Merchant, Tracking: p.Tracking, CarrierStatus: "REQUESTED"}
			if tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).RowsAffected != 1 {
				return ErrShipmentConflict
			}
			if e := tx.Model(&current).Updates(map[string]any{"carrier_sync_state": "synced", "delivery_tracking": p.Tracking}).Error; e != nil {
				return e
			}
			o.CarrierSyncState = "synced"
			o.DeliveryTracking = p.Tracking
			return nil
		})
		return createResult(o), err
	}
	return createResult(o), nil
}

// CheckShipment is deliberately read/reconciliation only. A stale UI cannot turn
// a tracking check into a new carrier mutation.
func (u *Anousith) CheckShipment(ctx context.Context, a, id string) (CarrierCreateResult, error) {
	var o db.OrderModel
	if err := u.db.WithContext(ctx).Where("account_id=? AND id=?", a, id).First(&o).Error; err != nil {
		return CarrierCreateResult{}, err
	}
	if o.CarrierSyncState == "" {
		return CarrierCreateResult{}, ErrShipmentConflict
	}
	return u.reconcileCreate(ctx, a, o)
}
