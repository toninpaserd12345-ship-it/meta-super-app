package meta

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestCommentCampaignProductDelivery(t *testing.T) {
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	if !strings.HasPrefix(socket, "/") {
		t.Fatal("local socket required")
	}
	db, err := gorm.Open(postgres.Open("host="+socket+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&database.MetaPageTokenModel{}, &database.MetaCommentModel{}, &database.MetaAdPostBinding{}, &database.MetaWebhookEventModel{}, &database.AutomationRuleModel{}, &database.ReplySetModel{}, &database.ReplyItemModel{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	account, foreign, page := uuid.NewString(), uuid.NewString(), uuid.NewString()
	campaign, ad := "campaign-"+page, "ad-"+page
	if err = db.Create(&database.MetaPageTokenModel{AccountID: account, PageID: page, Name: "QA", AccessToken: "fixture-token", IsConnected: true}).Error; err != nil {
		t.Fatal(err)
	}
	g := NewGraphConnector(GraphConfig{Version: "v24.0", AppSecret: "qa-secret"}, nil)
	g.db = db
	g.sessions[account] = &graphSession{UserToken: "fixture-token", TokenExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(), Pages: map[string]graphPage{page: {MetaPage: domain.MetaPage{ID: page, Connected: true}, AccessToken: "fixture-token"}}}
	repo := repository.NewMemory("")
	p, err := repo.SaveProduct(ctx, account, domain.Product{Name: "QA Shirt", Price: "110000 LAK", Description: "Black size L"})
	if err != nil {
		t.Fatal(err)
	}
	g.SetProductRepo(repo)
	rule := database.AutomationRuleModel{ID: uuid.NewString(), AccountID: account, PageID: page, TriggerType: "campaign", TriggerValue: campaign, ProductID: &p.ID, ReplySetID: uuid.NewString(), IsActive: true, FlowID: "qa-flow"}
	if err = db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	g.SetAutomationProvider(&mockCommentAutomationProvider{items: []domain.ReplyItem{{Type: "image", Content: "https://example.test/shirt.png", IsEnabled: true}}})
	var requests []string
	g.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := `{"id":"fixture-reply"}`
		if req.Method == "GET" {
			if !strings.HasSuffix(req.URL.Path, "/"+campaign+"/ads") || !strings.Contains(req.URL.Query().Get("fields"), "effective_object_story_id") {
				t.Fatalf("unexpected lookup %s", req.URL.Path)
			}
			body = `{"data":[{"id":"` + ad + `","adset_id":"set","creative":{"effective_object_story_id":"` + page + `_story"}}]}`
		} else {
			_ = req.ParseForm()
			requests = append(requests, req.URL.Path+"|"+req.Form.Get("message"))
			if strings.Contains(req.URL.Path, "failed/private_replies") {
				body = `{"error":{"message":"not allowed"}}`
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	if err = g.RefreshCommentTargets(ctx); err != nil {
		t.Fatal(err)
	}
	if r, b := g.cachedCommentRule(ctx, account, page, "story"); b || r == nil || r.ID != rule.ID {
		t.Fatalf("mapping not resolved: %v %v", r, b)
	}
	if r, _ := g.cachedCommentRule(ctx, foreign, page, "story"); r != nil {
		t.Fatal("cross workspace mapping")
	}
	invoke := func(id, story, sender string) {
		raw := []byte(`{"object":"page","entry":[{"id":"` + page + `","changes":[{"field":"feed","value":{"item":"comment","verb":"add","post_id":"` + story + `","comment_id":"` + id + `","message":"Interested","from":{"id":"` + sender + `"}}}]}]}`)
		if e := g.ReceiveWebhook(ctx, raw, signPayload("qa-secret", raw)); e != nil {
			t.Fatal(e)
		}
	}
	invoke("one", "story", "buyer-one")
	if len(requests) != 3 || !strings.Contains(requests[1], "/private_replies|QA Shirt\nລາຄາ: 110000 LAK\nBlack size L") || !strings.Contains(requests[2], "/comments|") || !strings.Contains(requests[2], "Inbox ແລ້ວ") {
		t.Fatalf("private product then public confirmation: %v", requests)
	}
	invoke("one", "story", "buyer-one")
	if len(requests) != 3 {
		t.Fatal("duplicate comment sent")
	}
	invoke("failed", page+"_story", "buyer-two")
	if len(requests) != 6 || !strings.Contains(requests[5], "ສາມາດທັກ Inbox") || strings.Contains(requests[5], "Inbox ແລ້ວ") {
		t.Fatalf("false success on private error: %v", requests)
	}
	rows, err := g.ListInboxComments(ctx, account, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.CommentID == "one" && (r.PrivateState != "sent" || r.PublicState != "sent") {
			t.Fatal(r)
		}
		if r.CommentID == "failed" && (r.PrivateState != "unknown" || r.PublicState != "sent") {
			t.Fatal(r)
		}
	}
	// Same exact story reused for another product/flow must remain pending.
	other := rule
	other.ID = uuid.NewString()
	other.TriggerType = "ad"
	other.TriggerValue = ad
	other.FlowID = "different"
	other.ReplySetID = uuid.NewString()
	if err = db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if r, ambiguous := g.cachedCommentRule(ctx, account, page, "story"); r != nil || !ambiguous {
		t.Fatal("ambiguous story not blocked")
	}
	invoke("ambiguous", "story", "buyer-three")
	if len(requests) != 6 {
		t.Fatal("ambiguous comment sent")
	}
	if err = db.Model(&database.MetaAdPostBinding{}).Where("account_id = ?", account).Update("verified_at", time.Now().Add(-25*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if r, _ := g.cachedCommentRule(ctx, account, page, "story"); r != nil {
		t.Fatal("expired mapping used")
	}
}
