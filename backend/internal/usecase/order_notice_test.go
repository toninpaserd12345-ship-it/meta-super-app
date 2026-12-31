package usecase

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type confirmationChat struct{}

func (confirmationChat) SaveMessage(context.Context, ChatEvent) error { return nil }
func (confirmationChat) GetRecentMessages(context.Context, string, int) ([]ChatEvent, error) {
	return nil, nil
}
func (confirmationChat) LatestInboundText(_ context.Context, a, p, s, platform string) (ChatEvent, error) {
	if s == "closed" {
		return ChatEvent{}, nil
	}
	stamp := time.Now().Add(-time.Hour).UnixMilli()
	if platform == "whatsapp" {
		stamp = time.Now().Add(-time.Hour).Unix()
	}
	return ChatEvent{AccountID: a, PageID: p, SenderID: s, Platform: platform, Inbound: true, MID: "fixture", Type: "text", Message: "fixture", Timestamp: strconv.FormatInt(stamp, 10)}, nil
}

type confirmationSender struct{ calls map[string]int }

func (s confirmationSender) SendMessage(_ context.Context, a, p, recipient, message string) error {
	s.calls[recipient]++
	if recipient == "failure" {
		return errors.New("uncertain send")
	}
	return nil
}
func TestOrderConfirmationDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.OrderModel{}); e != nil {
		t.Fatal(e)
	}
	a := uuid.NewString()
	ctx := context.Background()
	ids := map[string]string{}
	for _, sender := range []string{"self", "closed", "failure", "old"} {
		o := testCarrierOrder(a)
		o.Origin = "live_chat"
		o.PageID = "page"
		o.SenderID = sender
		o.CustomerPlatform = "facebook"
		o.IsCOD = true
		o.Currency = "LAK"
		o.TotalAmount = 112000
		o.OrderNumber = "FIXTURE-" + sender
		if sender != "old" {
			o.OrderNoticeState = "pending"
			o.OrderNoticeText = orderConfirmationMessage(o, []db.OrderItemModel{{ProductName: "Shirt", Color: "black", Size: "L", Quantity: 1, CostPrice: 987654}})
		}
		if strings.Contains(o.OrderNoticeText, "987654") {
			t.Fatal("private cost leaked")
		}
		if e = g.Create(&o).Error; e != nil {
			t.Fatal(e)
		}
		ids[sender] = o.ID
	}
	sender := confirmationSender{calls: map[string]int{}}
	chat := NewChatStream(confirmationChat{})
	for i := 0; i < 2; i++ {
		if e = processOrderNotices(ctx, g, chat, sender); e != nil {
			t.Fatal(e)
		}
	}
	if sender.calls["self"] != 1 || sender.calls["failure"] != 1 || sender.calls["closed"] != 0 || sender.calls["old"] != 0 {
		t.Fatalf("wrong delivery counts: %#v", sender.calls)
	}
	for recipient, state := range map[string]string{"self": "sent", "closed": "window_closed", "failure": "needs_review", "old": ""} {
		var o db.OrderModel
		if e = g.Where("id=? AND account_id=?", ids[recipient], a).First(&o).Error; e != nil || o.OrderNoticeState != state {
			t.Fatalf("unexpected %s state %s: %v", recipient, o.OrderNoticeState, e)
		}
	}
}
