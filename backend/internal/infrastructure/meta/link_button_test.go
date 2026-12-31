package meta

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/meta-super-app/backend/internal/domain"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLinkButtonPayloadAndNoDuplicateFallback(t *testing.T) {
	g := NewGraphConnector(GraphConfig{Version: "v23.0"}, nil)
	g.sessions["shop"] = &graphSession{Pages: map[string]graphPage{
		"fb": {MetaPage: domain.MetaPage{ID: "fb", Connected: true}, AccessToken: "fixture-fb"},
		"wa": {MetaPage: domain.MetaPage{ID: "wa", Category: "WhatsApp", Connected: true}, AccessToken: "fixture-wa"},
	}}
	calls := 0
	fail := false
	missingReceipt := false
	g.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if fail {
			return nil, errors.New("synthetic timeout")
		}
		var v map[string]any
		if e := json.NewDecoder(req.Body).Decode(&v); e != nil {
			t.Fatal(e)
		}
		if req.URL.Path == "/v23.0/fb/messages" {
			if req.URL.Query().Get("access_token") != "fixture-fb" {
				t.Fatal("incorrect Facebook token")
			}
			a := v["message"].(map[string]any)["attachment"].(map[string]any)["payload"].(map[string]any)
			b := a["buttons"].([]any)[0].(map[string]any)
			if a["template_type"] != "button" || b["type"] != "web_url" || b["url"] != "https://example.invalid/checkout#fixture" {
				t.Fatalf("bad Facebook payload: %+v", v)
			}
		} else if req.URL.Path == "/v23.0/wa/messages" {
			if req.Header.Get("Authorization") != "Bearer fixture-wa" {
				t.Fatal("incorrect WhatsApp token")
			}
			i := v["interactive"].(map[string]any)
			a := i["action"].(map[string]any)
			b := a["parameters"].(map[string]any)
			if v["type"] != "interactive" || i["type"] != "cta_url" || a["name"] != "cta_url" || b["url"] != "https://example.invalid/checkout#fixture" || b["display_text"] != "Confirm order" {
				t.Fatalf("bad WA CTA: %+v", v)
			}
		} else {
			t.Fatalf("unexpected path %s", req.URL.Path)
		}
		if missingReceipt {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`)), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"fixture"}],"message_id":"fixture"}`)), Header: make(http.Header)}, nil
	})}
	ctx := context.Background()
	link := "https://example.invalid/checkout#fixture"
	text := "Review order " + link
	for _, p := range []struct{ page, platform string }{{"fb", "facebook"}, {"wa", "whatsapp"}} {
		if e := g.SendLinkButton(ctx, "shop", p.page, "recipient", p.platform, text, "Confirm order", link); e != nil {
			t.Fatal(e)
		}
	}
	if e := g.SendLinkButton(ctx, "other", "fb", "recipient", "facebook", text, "Confirm order", link); e == nil || calls != 2 {
		t.Fatal("wrong workspace accepted")
	}
	if e := g.SendLinkButton(ctx, "shop", "wa", "recipient", "facebook", text, "Confirm order", link); e == nil || calls != 2 {
		t.Fatal("wrong platform accepted")
	}
	if e := g.SendLinkButton(ctx, "shop", "fb", "recipient", "facebook", "javascript:alert(1)", "Confirm order", "javascript:alert(1)"); e == nil || calls != 2 {
		t.Fatal("unsafe URL accepted")
	}
	missingReceipt = true
	for _, p := range []struct{ page, platform string }{{"fb", "facebook"}, {"wa", "whatsapp"}} {
		if e := g.SendLinkButton(ctx, "shop", p.page, "recipient", p.platform, text, "Confirm order", link); e == nil {
			t.Fatal("missing provider receipt accepted")
		}
	}
	if calls != 4 {
		t.Fatal("unexpected retry")
	}
	missingReceipt = false
	fail = true
	if e := g.SendLinkButton(ctx, "shop", "fb", "recipient", "facebook", text, "Confirm order", link); e == nil || calls != 5 {
		t.Fatal("ambiguous response must not send again")
	}
}
