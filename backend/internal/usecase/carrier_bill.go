package usecase

import (
	"context"
	"net/url"
	"strings"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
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
	if e := g.Where("carrier_bill_notice_state=? AND carrier_bill_url<>? AND delivery_tracking<>?", "pending", "", "").Order("updated_at").Limit(8).Find(&rows).Error; e != nil {
		return e
	}
	for _, o := range rows {
		var link db.AnousithShipment
		if e := g.Where("account_id=? AND order_id=? AND tracking=?", o.AccountID, o.ID, o.DeliveryTracking).Take(&link).Error; e != nil {
			continue
		}
		if o.FulfillmentStatus == "cancelled" || o.FulfillmentStatus == "returned" {
			_ = g.Model(&o).Where("carrier_bill_notice_state=?", "pending").Update("carrier_bill_notice_state", "skipped").Error
			continue
		}
		// Re-derive the URL from a verified shipment. No arbitrary stored URL is sent.
		expected := AnousithBillURL(link.Tracking)
		if expected == "" || expected != o.CarrierBillURL {
			continue
		}
		eligible, e := chat.canSendBill(ctx, o.AccountID, o.PageID, o.SenderID, o.CustomerPlatform, time.Now())
		if e != nil {
			continue
		}
		if !eligible {
			_ = g.Model(&o).Where("carrier_bill_notice_state=?", "pending").Update("carrier_bill_notice_state", "window_closed").Error
			continue
		}
		// Claim before doing any external send. An uncertain response is never replayed.
		claim := g.Model(&db.OrderModel{}).Where("account_id=? AND id=? AND carrier_bill_notice_state=? AND delivery_tracking=? AND page_id=? AND sender_id=? AND customer_platform=? AND carrier_bill_url=? AND fulfillment_status NOT IN ?", o.AccountID, o.ID, "pending", o.DeliveryTracking, o.PageID, o.SenderID, o.CustomerPlatform, expected, []string{"cancelled", "returned"}).Updates(map[string]any{"carrier_bill_notice_state": "attempted", "carrier_bill_notice_at": time.Now()})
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
