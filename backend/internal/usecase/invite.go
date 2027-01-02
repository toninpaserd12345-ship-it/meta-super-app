package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strconv"
	"strings"
	"time"
)

type CheckoutSender interface {
	SendMessage(context.Context, string, string, string, string) error
}

// A link-capable sender uses the channel's native CTA, while an older
// sender receives exactly the same plain text. Never retry as text after
// an uncertain button send: that could create a duplicate customer message.
type linkButtonSender interface {
	SendLinkButton(context.Context, string, string, string, string, string, string, string) error
}

func sendCustomerLink(ctx context.Context, sender CheckoutSender, a, page, recipient, platform, text, title, link string) error {
	if native, ok := sender.(linkButtonSender); ok {
		return native.SendLinkButton(ctx, a, page, recipient, platform, text, title, link)
	}
	return sender.SendMessage(ctx, a, page, recipient, text)
}

var unavailable = errors.New("checkout unavailable")

func window(m ChatEvent, now time.Time) (time.Time, bool) {
	if !m.Inbound || m.MID == "" || m.Type != "text" || strings.TrimSpace(m.Message) == "" {
		return time.Time{}, false
	}
	stamp, err := strconv.ParseInt(m.Timestamp, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	var sent time.Time
	switch m.Platform {
	case "facebook":
		sent = time.UnixMilli(stamp)
	case "whatsapp":
		sent = time.Unix(stamp, 0)
	default:
		return time.Time{}, false
	}
	expires := sent.Add(24*time.Hour - time.Minute)
	return expires, !sent.After(now) && now.Before(expires)
}
func (u *Orders) Invite(ctx context.Context, a, id, warehouse string, sender CheckoutSender, origin string, actor string) (*db.CheckoutInvite, error) {
	tx := u.db.WithContext(ctx)
	var l db.LeadModel
	if tx.Where("account_id=? AND id=?", a, id).First(&l).Error != nil || l.Status == "purchased" || u.stream == nil {
		return nil, unavailable
	}
	p, e := binding(tx, l)
	if e != nil || p == "" {
		return nil, unavailable
	}
	var wh db.WarehouseModel
	if tx.Where("account_id=? AND id=? AND is_active=true", a, warehouse).First(&wh).Error != nil {
		return nil, unavailable
	}
	history, e := u.stream.GetHistory(ctx, a)
	if e != nil {
		return nil, e
	}
	var inv db.CheckoutInvite
	for _, m := range history {
		if m.AccountID != a || m.SenderID != l.SenderID || m.PageID != l.PageID {
			continue
		}
		end, ok := window(m, time.Now())
		if !ok || !end.After(inv.Expires) {
			continue
		}
		inv = db.CheckoutInvite{Token: uuid.NewString(), Source: a + ":" + l.PageID + ":" + m.Platform + ":" + m.MID, AccountID: a, LeadID: id, SenderID: l.SenderID, PageID: l.PageID, AdID: l.SourceID, ProductID: p, WarehouseID: warehouse, Platform: m.Platform, Expires: end}
	}
	if inv.Token == "" {
		return nil, unavailable
	}
	if actor == "" {
		return nil, unavailable
	}
	inv.CreatedBy = actor
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&inv)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		var old db.CheckoutInvite
		if tx.Where("source=? AND account_id=? AND lead_id=? AND warehouse_id=? AND product_id=? AND ad_id=? AND sender_id=?", inv.Source, a, id, warehouse, p, l.SourceID, l.SenderID).First(&old).Error != nil {
			return nil, unavailable
		}
		inv = old
	}
	if !time.Now().Before(inv.Expires) {
		return nil, unavailable
	}
	if sender != nil {
		claimed := tx.Model(&inv).Where("attempted=false AND expires>?", time.Now()).Update("attempted", true)
		if claimed.Error != nil || claimed.RowsAffected != 1 {
			return nil, unavailable
		}
		link := origin + "/checkout#" + inv.Token
		if err := sendCustomerLink(ctx, sender, a, l.PageID, l.SenderID, inv.Platform, "Review and confirm your COD order: "+link, "Confirm order", link); err != nil {
			return nil, unavailable
		}
	}
	return &inv, nil
}
func (u *Orders) Offer(ctx context.Context, token string) (db.CheckoutInvite, db.ProductModel, error) {
	var i db.CheckoutInvite
	var p db.ProductModel
	tx := u.db.WithContext(ctx)
	if _, err := uuid.Parse(token); err != nil || tx.Where("token=? AND expires>?", token, time.Now()).First(&i).Error != nil {
		return i, p, unavailable
	}
	if tx.Where("account_id=? AND id=? AND status='active'", i.AccountID, i.ProductID).First(&p).Error != nil {
		return i, p, unavailable
	}
	return i, p, nil
}

// CompletedCheckout resolves only the order created by the exact unexpired
// invite. It returns the existing status capability, never customer details.
func (u *Orders) CompletedCheckout(ctx context.Context, token string) (string, error) {
	tx := u.db.WithContext(ctx)
	var i db.CheckoutInvite
	if _, e := uuid.Parse(token); e != nil {
		return "", unavailable
	}
	if e := tx.Where("token=? AND expires>?", token, time.Now()).Take(&i).Error; e != nil {
		return "", unavailable
	}
	var o db.OrderModel
	e := tx.Select("status_token").Where("account_id=? AND request_key=? AND origin='customer_checkout' AND lead_id=? AND page_id=? AND sender_id=?", i.AccountID, i.AccountID+":"+i.Token, i.LeadID, i.PageID, i.SenderID).Take(&o).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if e != nil {
		return "", e
	}
	if o.StatusToken == nil || *o.StatusToken == "" {
		return "", unavailable
	}
	return *o.StatusToken, nil
}

// CheckoutOption contains only the public sale price and sellable quantity.
// Catalog stock spans warehouses; active reservations are not sellable.
type CheckoutOption struct {
	Color, Size string
	Price       *float64
	Quantity    int64
}

func (u *Orders) CheckoutOptions(ctx context.Context, token string) (db.ProductModel, []CheckoutOption, error) {
	i, p, e := u.Offer(ctx, token)
	if e != nil {
		return p, nil, e
	}
	tx := u.db.WithContext(ctx)
	var wh db.WarehouseModel
	if tx.Where("account_id=? AND id=? AND is_active=true", i.AccountID, i.WarehouseID).First(&wh).Error != nil {
		return p, nil, unavailable
	}
	var row db.WarehouseStockModel
	e = tx.Where("account_id=? AND warehouse_id=? AND product_id=?", i.AccountID, i.WarehouseID, p.ID).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return p, []CheckoutOption{}, nil
	}
	if e != nil {
		return p, nil, e
	}
	catalog, _, e := catalogCounts(p)
	if e != nil {
		return p, nil, e
	}
	holds, e := reservedSKU(tx, i.AccountID, i.WarehouseID, p.ID)
	if e != nil {
		return p, nil, e
	}
	var options []CheckoutOption
	if len(catalog) > 0 {
		// The same conservative location mapping as stock deduction.
		counts, e := locationSKU(tx, p, row, catalog)
		if e != nil {
			return p, nil, e
		}
		if e = json.Unmarshal([]byte(p.Variants), &options); e != nil {
			return p, nil, e
		}
		for n := range options {
			v := &options[n]
			k := skuKey(v.Color, v.Size)
			v.Quantity = max(0, min(catalog[k], counts[k]-holds[k]))
		}
	} else {
		// Legacy products have one physical balance, shared across choices.
		q := max(0, row.Quantity-countSum(holds))
		if p.Quantity != nil {
			q = min(q, *p.Quantity)
		}
		for _, color := range strings.Split(p.Colors, ",") {
			for _, size := range strings.Split(p.Sizes, ",") {
				options = append(options, CheckoutOption{strings.TrimSpace(color), strings.TrimSpace(size), p.SalePrice, q})
			}
		}
	}
	valid := []CheckoutOption{}
	for _, v := range options {
		if v.Price == nil {
			v.Price = p.SalePrice
		}
		if saleSKUEnabled(p, skuKey(v.Color, v.Size)) && v.Quantity > 0 && v.Price != nil && *v.Price > 0 {
			valid = append(valid, v)
		}
	}
	if p.Currency == "" {
		p.Currency = "LAK"
	}
	return p, valid, nil
}

type Confirmation struct {
	Name, Phone, Address, Color, Size, Currency string
	Quantity                                    int
	Price                                       float64
	Confirmed                                   bool
}

func (u *Orders) Confirm(ctx context.Context, token string, c Confirmation) (string, error) {
	i, _, e := u.Offer(ctx, token)
	if e != nil || !c.Confirmed || c.Quantity < 1 || c.Quantity > 100 || len(c.Name) > 255 || len(c.Phone) > 50 || len(c.Address) > 1000 {
		return "", unavailable
	}
	o, e := u.CreateOrder(ctx, i.AccountID, CreateOrderInput{invite: &i, Key: i.Token, Confirmed: true, CustomerName: c.Name, CustomerPhone: c.Phone, CustomerAddress: c.Address, PaymentMethod: "cod", PaymentStatus: "unpaid", Currency: c.Currency, PageID: i.PageID, SenderID: i.SenderID, LeadID: i.LeadID, WarehouseID: i.WarehouseID, Items: []CreateOrderItemInput{{ProductID: i.ProductID, Color: c.Color, Size: c.Size, Quantity: c.Quantity, UnitPrice: c.Price}}})
	if e != nil || o.StatusToken == nil {
		return "", unavailable
	}
	return *o.StatusToken, nil
}
