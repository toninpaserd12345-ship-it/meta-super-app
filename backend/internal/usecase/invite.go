package usecase

import (
	"context"
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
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
	if tx.Where("account_id=? AND id=?", a, warehouse).First(&wh).Error != nil {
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
