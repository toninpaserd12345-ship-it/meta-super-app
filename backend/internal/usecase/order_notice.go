package usecase

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

func orderConfirmationMessage(o db.OrderModel, items []db.OrderItemModel) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ຂອບໃຈທີ່ອຸດໜູນຮ້ານ! ອໍເດີຂອງທ່ານສ້າງສຳເລັດແລ້ວ.\nເລກອໍເດີ: %s\n", o.OrderNumber)
	for i, item := range items {
		if i >= 8 {
			fmt.Fprintf(&b, "+ %d ລາຍການອື່ນໆ\n", len(items)-i)
			break
		}
		name := []rune(strings.Join(strings.Fields(item.ProductName), " "))
		if len(name) > 100 {
			name = name[:100]
		}
		variant := strings.TrimSpace(strings.Join([]string{item.Color, item.Size}, " "))
		if len([]rune(variant)) > 80 {
			variant = string([]rune(variant)[:80])
		}
		fmt.Fprintf(&b, "• %s %s × %d\n", string(name), strings.Join(strings.Fields(variant), " "), item.Quantity)
	}
	if o.Currency == "LAK" {
		fmt.Fprintf(&b, "ຍອດໃນ Order: %.0f LAK\n", o.TotalAmount)
	} else {
		fmt.Fprintf(&b, "ຍອດໃນ Order: %.2f %s\n", o.TotalAmount, o.Currency)
	}
	if o.IsCOD {
		b.WriteString("ຊຳລະປາຍທາງ (COD). ຄ່າຝາກຂົນສົ່ງອາດແຍກຕາມໃບຝາກ.\n")
	}
	if o.DeliveryCourier == "Store Pickup" {
		b.WriteString("ຮ້ານຈະແຈ້ງເມື່ອສິນຄ້າພ້ອມຮັບ.")
	} else {
		b.WriteString("ຮ້ານຈະແຈ້ງເລກ Tracking ຫຼັງຈາກຝາກພັດສະດຸ.")
	}
	return strings.TrimSpace(b.String())
}

// Durable opt-in confirmations belong only to newly committed chat orders.
// Claim the exact row before send; ambiguous results are never auto-replayed.
func (u *Orders) ProcessOrderNotices(ctx context.Context, chat *ChatStream, sender CheckoutSender) error {
	if u == nil || chat == nil || sender == nil {
		return nil
	}
	return processOrderNotices(ctx, u.db, chat, sender)
}
func processOrderNotices(ctx context.Context, dbConn *gorm.DB, chat *ChatStream, sender CheckoutSender) error {
	g := dbConn.WithContext(ctx)
	var rows []db.OrderModel
	if e := g.Where("order_notice_state=? AND order_notice_text<>? AND origin=?", "pending", "", "live_chat").Order("created_at").Limit(8).Find(&rows).Error; e != nil {
		return e
	}
	for _, o := range rows {
		set := func(state string) error {
			return g.Model(&db.OrderModel{}).Where("account_id=? AND id=? AND order_notice_state=?", o.AccountID, o.ID, "pending").Update("order_notice_state", state).Error
		}
		if o.FulfillmentStatus == "cancelled" || o.FulfillmentStatus == "returned" || o.PaymentStatus == "refunded" {
			if e := set("skipped"); e != nil {
				return e
			}
			continue
		}
		if time.Since(o.CreatedAt) >= 24*time.Hour {
			if e := set("window_closed"); e != nil {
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
		claim := g.Model(&db.OrderModel{}).Where("account_id=? AND id=? AND order_notice_state=? AND page_id=? AND sender_id=? AND customer_platform=? AND order_notice_text=? AND fulfillment_status NOT IN ? AND payment_status<>?", o.AccountID, o.ID, "pending", o.PageID, o.SenderID, o.CustomerPlatform, o.OrderNoticeText, []string{"cancelled", "returned"}, "refunded").Updates(map[string]any{"order_notice_state": "attempted", "order_notice_at": time.Now()})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			continue
		}
		state := "sent"
		if e = sender.SendMessage(ctx, o.AccountID, o.PageID, o.SenderID, o.OrderNoticeText); e != nil {
			state = "needs_review"
		}
		if e = g.Model(&db.OrderModel{}).Where("account_id=? AND id=? AND order_notice_state=?", o.AccountID, o.ID, "attempted").Update("order_notice_state", state).Error; e != nil {
			return e
		}
		// Facebook already supplies the authoritative outbound MID via webhook.
		if state == "sent" && o.CustomerPlatform == "whatsapp" {
			chat.Broadcast(o.AccountID, ChatEvent{AccountID: o.AccountID, PageID: o.PageID, SenderID: o.SenderID, Platform: "system", Type: "text", Message: o.OrderNoticeText, Timestamp: strconv.FormatInt(time.Now().UnixMilli(), 10)})
		}
	}
	return nil
}
