package meta

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/meta-super-app/backend/internal/domain"
)

func TestManualMessageRequiresProviderReceipt(t *testing.T) {
	g := NewGraphConnector(GraphConfig{Version: "v23.0"}, nil)
	g.sessions["shop"] = &graphSession{Pages: map[string]graphPage{
		"fb": {MetaPage: domain.MetaPage{ID: "fb", Connected: true}, AccessToken: "fixture-fb"},
		"wa": {MetaPage: domain.MetaPage{ID: "wa", Category: "WhatsApp", Connected: true}, AccessToken: "fixture-wa"},
	}}
	ctx := context.Background()
	for _, channel := range []string{"fb", "wa"} {
		for _, media := range []bool{false, true} {
			for _, tc := range []struct {
				name, body       string
				status           int
				transportErr, ok bool
			}{
				{"confirmed", `{"message_id":"mid.fixture","messages":[{"id":"wamid.fixture"}]}`, 200, false, true},
				{"missing", `{}`, 200, false, false},
				{"blank", `{"message_id":" ","messages":[{"id":" "}]}`, 200, false, false},
				{"malformed", `<html>oops</html>`, 200, false, false},
				{"declined", `{"error":{"code":190,"message":"expired"}}`, 200, false, false},
				{"non_success", `{"message_id":"fake","messages":[{"id":"fake"}]}`, 302, false, false},
				{"timeout", ``, 0, true, false},
			} {
				t.Run(channel+"/"+tc.name+map[bool]string{true: "/media", false: "/text"}[media], func(t *testing.T) {
					calls := 0
					g.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
						calls++
						if req.URL.Path != "/v23.0/"+channel+"/messages" {
							t.Fatal("wrong channel")
						}
						var payload map[string]any
						if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
							t.Fatal(err)
						}
						if media && channel == "wa" && (payload["type"] != "document" || payload["document"] == nil) {
							t.Fatal("file was not sent as document")
						}
						if tc.transportErr {
							return nil, errors.New("synthetic timeout")
						}
						return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body))}, nil
					})}
					var err error
					if media {
						err = g.SendMedia(ctx, "shop", channel, "recipient", "file", "https://example.invalid/test.pdf")
					} else {
						err = g.SendMessage(ctx, "shop", channel, "recipient", "test message")
					}
					if (err == nil) != tc.ok || calls != 1 {
						t.Fatalf("receipt acceptance mismatch: calls=%d err=%v", calls, err)
					}
					if err != nil && strings.Contains(err.Error(), "fixture-fb") {
						t.Fatal("transport error exposed an access token")
					}
				})
			}
		}
	}
}
