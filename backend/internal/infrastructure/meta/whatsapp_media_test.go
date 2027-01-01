package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestWhatsAppPrivateMediaDB(t *testing.T) {
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	if !strings.HasPrefix(socket, "/") {
		t.Fatal("local socket required")
	}
	db, e := gorm.Open(postgres.Open("host="+socket+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&database.MetaWhatsAppConnectionModel{}, &database.ChatMessageModel{}); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	a, b, phone := uuid.NewString(), uuid.NewString(), fmt.Sprint(time.Now().UnixNano())
	g := NewGraphConnector(GraphConfig{Version: "v24.0", EncryptionKey: "qa-key"}, nil)
	g.db = db
	if e = g.saveWhatsAppConnection(ctx, database.MetaWhatsAppConnectionModel{AccountID: a, PhoneNumberID: phone, WABAID: "qa-waba", AccessToken: g.encryptToken("fixture-secret"), IsConnected: true}); e != nil {
		t.Fatal(e)
	}
	repo := repository.NewGormChat(db)
	stream := usecase.NewChatStream(repo)
	ref := WhatsAppAttachment{ID: "1234567890", Filename: "photo.png", MIMEType: "image/png"}
	raw, _ := json.Marshal(ref)
	msg := usecase.ChatEvent{AccountID: a, PageID: phone, SenderID: "qa", MID: "wamid.private", Type: "wa_attachment", Platform: "whatsapp", Inbound: true, Timestamp: "1700000000", Message: string(raw)}
	if _, ok, e := stream.PersistInboundOnce(ctx, msg); e != nil || !ok {
		t.Fatalf("save reference: %v", e)
	}
	if _, e := stream.WhatsAppAttachment(ctx, b, phone, msg.MID); e == nil {
		t.Fatal("foreign message reference leaked")
	}
	row, e := stream.WhatsAppAttachment(ctx, a, phone, msg.MID)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	mediaURL := "https://lookaside.fbsbx.com/fixture"
	g.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Header.Get("Authorization") != "Bearer fixture-secret" {
			t.Fatal("missing scoped provider token")
		}
		if req.URL.Hostname() == "graph.facebook.com" {
			if req.URL.Query().Get("phone_number_id") != phone {
				t.Fatal("phone ownership not checked")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"id":"1234567890","url":%q,"mime_type":"image/png","file_size":8}`, mediaURL))), Header: make(http.Header)}, nil
		}
		if req.URL.Hostname() != "lookaside.fbsbx.com" {
			t.Fatal("token sent to untrusted host")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("\x89PNG\r\n\x1a\n")), Header: http.Header{"Content-Type": []string{"image/png"}}, ContentLength: 8}, nil
	})}
	if _, e := g.WhatsAppMedia(ctx, b, phone, row.Message); e == nil || calls != 0 {
		t.Fatal("foreign token used")
	}
	output, e := g.WhatsAppMedia(ctx, a, phone, row.Message)
	if e != nil || len(output.Data) != 8 || output.Filename != "photo.png" || output.ContentType != "image/png" || calls != 2 {
		t.Fatalf("media retrieval result %v %d", e, calls)
	}
	mediaURL = "https://lookaside.fbsbx.com.evil.invalid/secret"
	if _, e = g.WhatsAppMedia(ctx, a, phone, row.Message); e == nil || calls != 3 {
		t.Fatal("untrusted URL accepted")
	}
	for _, url := range []string{"http://graph.facebook.com/media", "https://evil@lookaside.fbsbx.com/media", "https://lookaside.fbsbx.com:444/media", "https://127.0.0.1/media"} {
		if trustedWhatsAppMediaURL(url) {
			t.Fatalf("untrusted URL %s", url)
		}
	}
}
