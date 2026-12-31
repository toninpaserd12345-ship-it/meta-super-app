package usecase

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"strconv"
)

// This is Anousith's customer-facing bill share URL, as used by the existing
// Facebook Order API. It is not the merchant's custom shipping label.
func AnousithBillURL(tracking string) string {
	tracking = strings.TrimSpace(tracking)
	if tracking == "" || len(tracking) > 100 || strings.ContainsAny(tracking, "\r\n\x00") {
		return ""
	}
	return "https://app.anousith.express/landing/search_tracking/bill_share?" + url.Values{"tacking_number": []string{tracking}}.Encode()
}
func billPatch(o db.OrderModel, tracking, status string) map[string]any {
	patch := map[string]any{}
	link := AnousithBillURL(tracking)
	if link != "" && o.CarrierBillURL != link {
		patch["carrier_bill_url"] = link
	}
	if o.CarrierTrackingStatus != status {
		patch["carrier_tracking_status"] = status
	}
	// Old orders/drafts are not automatically messaged. Only an explicit new
	// shipment preparation opt-in queues a bill after carrier verification.
	if link != "" && o.CarrierBillNoticeState == "" && o.ShipmentDraft != nil && o.ShipmentDraft.AutoSendBill {
		if o.PageID != "" && o.SenderID != "" && (o.CustomerPlatform == "facebook" || o.CustomerPlatform == "whatsapp") {
			patch["carrier_bill_notice_state"] = "pending"
		} else {
			patch["carrier_bill_notice_state"] = "manual"
		}
	}
	return patch
}

// At-most-once send: claim before network call. If the response is ambiguous,
// mark needs_review rather than silently resend a potentially delivered bill.
func (u *Anousith) ProcessBillNotices(ctx context.Context, chat *ChatStream, sender CheckoutSender) error {
	if u == nil || chat == nil || sender == nil {
		return nil
	}
	g := u.db.WithContext(ctx)
	var rows []db.OrderModel
	if e := g.Where("carrier_bill_notice_state=?", "pending").Order("updated_at").Limit(8).Find(&rows).Error; e != nil {
		return e
	}
	for _, o := range rows {
		// Invalid durable rows must not occupy the first eight queue slots
		// forever. Quarantine them, but never retry an ambiguous network send.
		set := func(state string) error {
			return g.Model(&db.OrderModel{}).Where("account_id=? AND id=? AND carrier_bill_notice_state=? AND updated_at=?", o.AccountID, o.ID, "pending", o.UpdatedAt).Update("carrier_bill_notice_state", state).Error
		}
		if o.FulfillmentStatus == "cancelled" || o.FulfillmentStatus == "returned" || o.PaymentStatus == "refunded" {
			if e := set("skipped"); e != nil {
				return e
			}
			continue
		}
		if o.CarrierSyncState != "synced" || o.DeliveryCourier != "Anousith Express" || o.ShipmentDraft == nil || !o.ShipmentDraft.AutoSendBill || o.DeliveryTracking == "" || o.CarrierBillURL == "" {
			if e := set("needs_review"); e != nil {
				return e
			}
			continue
		}
		var link db.AnousithShipment
		if e := g.Where("account_id=? AND order_id=? AND tracking=?", o.AccountID, o.ID, o.DeliveryTracking).Take(&link).Error; e != nil {
			if !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
			if e = set("needs_review"); e != nil {
				return e
			}
			continue
		}
		// Re-derive from the verified registry, never send an arbitrary stored URL.
		expected := AnousithBillURL(link.Tracking)
		if expected == "" || expected != o.CarrierBillURL || link.Merchant == "" || o.CarrierMerchant != "" && o.CarrierMerchant != link.Merchant {
			if e := set("needs_review"); e != nil {
				return e
			}
			continue
		}
		eligible, e := chat.canSendBill(ctx, o.AccountID, o.PageID, o.SenderID, o.CustomerPlatform, time.Now())
		if e != nil {
			continue
		}
		if !eligible {
			if e = set("window_closed"); e != nil {
				return e
			}
			continue
		}
		// Claim before doing any external send. An uncertain response is never replayed.
		claim := g.Model(&db.OrderModel{}).Where("account_id=? AND id=? AND carrier_bill_notice_state=? AND delivery_tracking=? AND page_id=? AND sender_id=? AND customer_platform=? AND carrier_bill_url=? AND carrier_sync_state=? AND updated_at=? AND fulfillment_status NOT IN ? AND payment_status<>?", o.AccountID, o.ID, "pending", o.DeliveryTracking, o.PageID, o.SenderID, o.CustomerPlatform, expected, "synced", o.UpdatedAt, []string{"cancelled", "returned"}, "refunded").Updates(map[string]any{"carrier_bill_notice_state": "attempted", "carrier_bill_notice_at": time.Now()})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			continue
		}
		text := "ສະບາຍດີ! ໃບຝາກພັດສະດຸ Anousith ຂອງທ່ານ\nເລກຕິດຕາມ: " + link.Tracking + "\nກວດໃບຝາກ ແລະຕິດຕາມ: " + expected
		state := "sent"
		if e = sendCustomerLink(ctx, sender, o.AccountID, o.PageID, o.SenderID, o.CustomerPlatform, text, "ກວດໃບຝາກ", expected); e != nil {
			state = "needs_review"
		}
		if e = g.Model(&db.OrderModel{}).Where("account_id=? AND id=? AND carrier_bill_notice_state=?", o.AccountID, o.ID, "attempted").Update("carrier_bill_notice_state", state).Error; e != nil {
			return e
		}
		// Facebook already supplies the authoritative outbound MID via webhook.
		if state == "sent" && o.CustomerPlatform == "whatsapp" {
			chat.Broadcast(o.AccountID, ChatEvent{AccountID: o.AccountID, PageID: o.PageID, SenderID: o.SenderID, Platform: "system", Type: "text", Message: text, Timestamp: strconv.FormatInt(time.Now().UnixMilli(), 10)})
		}
	}
	return nil
}
