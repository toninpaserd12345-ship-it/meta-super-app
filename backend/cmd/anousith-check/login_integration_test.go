package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/meta-super-app/backend/internal/infrastructure/anousith"
)

var liveLogin = flag.Bool("anousith-live", false, "allow one real CustomerLogin request using dedicated environment variables")

// checkLogin runs the actual Packdee client. The only returned diagnostic is
// an allowlisted category, HTTP status and presence flags, never the response.
func checkLogin(username, password string, next http.RoundTripper) (report, bool) {
	var sent atomic.Bool
	result := report{Graph: "unavailable", Category: "transport"}
	client := anousith.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if !sent.CompareAndSwap(false, true) || req.Method != "POST" || req.URL.String() != "https://pro.api.anousith.express/graphql" ||
			req.Header.Values("Authorization") != nil || req.Header.Values("Accept") != nil || req.Header.Values("Accept-Language") != nil || req.Header.Get("Content-Type") != "application/json" ||
			req.Header.Values("Origin") != nil || req.Header.Get("Referer") != "https://app.anousith.express/" {
			result.Category = "contract"
			return nil, errors.New("blocked")
		}
		res, err := next.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		result.HTTP = res.StatusCode
		body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
		if err != nil {
			return nil, err
		}
		result = inspect(res.StatusCode, body)
		res.Body = io.NopCloser(bytes.NewReader(body))
		return res, nil
	})}
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	defer cancel()
	merchant, accessToken, err := client.Login(ctx, username, password)
	return result, sent.Load() && result.valid(merchant, accessToken, err)
}

func TestAnousithCustomerLoginLive(t *testing.T) {
	if !*liveLogin {
		t.Skip("offline by default")
	}
	phone := strings.TrimSpace(os.Getenv("PACKDEE_TEST_ANOUSITH_PHONE"))
	password := os.Getenv("PACKDEE_TEST_ANOUSITH_PASSWORD")
	os.Unsetenv("PACKDEE_TEST_ANOUSITH_PHONE")
	os.Unsetenv("PACKDEE_TEST_ANOUSITH_PASSWORD")
	phone = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(phone)
	if !regexp.MustCompile(`^\+?[0-9]{7,15}$`).MatchString(phone) || strings.TrimSpace(password) == "" || len(password) > 512 {
		t.Fatal("missing or invalid dedicated login inputs; no request sent")
	}
	result, pass := checkLogin(phone, password, loginTransport())
	safe, _ := json.Marshal(result)
	t.Log(string(safe))
	if !pass {
		t.Fatal("CustomerLogin did not return a successful merchant session; do not automatically retry")
	}
}

func TestAnousithCustomerLoginOffline(t *testing.T) {
	const good = `{"data":{"customerLogin":{"accessToken":"private-fixture","data":{"id_list":"77","profile_img":null,"status":1,"address":null,"district":{"id_list":"6"},"state":{"id_state":"5"},"isActive":1,"isVerify":"1","Bank_KIP":"private-fixture"}}}}`
	for _, tc := range []struct {
		status         int
		body, category string
		pass           bool
	}{
		{200, good, "ok", true},
		{200, `{"errors":[{"message":"PHONE_NUMBER_OR_PASSWORD_IS_INCORRECT","locations":[{"line":2,"column":3}],"path":["customerLogin"],"extensions":{"code":"INTERNAL_SERVER_ERROR"}}],"data":{"customerLogin":null}}`, "credentials_rejected", false},
		{200, `{"errors":[{"message":"private-fixture","extensions":{"code":"INTERNAL_SERVER_ERROR"}}]}`, "provider_error", false},
		{200, strings.ReplaceAll(good, "private-fixture", ""), "missing_token", false},
		{200, strings.ReplaceAll(good, `"id_list":"77"`, `"id_list":null`), "missing_id", false},
		{200, `{"errors":[{"message":"BLOCK_USER ResultLimitToDay"}]}`, "daily_limit", false},
		{200, `{"errors":[{"message":"private-fixture","extensions":{"code":"GRAPHQL_VALIDATION_FAILED"}}]}`, "schema", false},
		{200, `{"errors":[{"message":"private-fixture"}],` + good[1:], "unknown_graphql_error", false},
		{429, "", "rate_limit", false},
	} {
		t.Run(tc.category, func(t *testing.T) {
			calls := 0
			result, pass := checkLogin("02000000000", "fixture-only", transport(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			}))
			if calls != 1 || result.Category != tc.category || pass != tc.pass {
				t.Fatal("incorrect result or repeated request")
			}
		})
	}
}

func TestLoginTransportDefaults(t *testing.T) {
	tr := loginTransport()
	if !tr.ForceAttemptHTTP2 || tr.DisableKeepAlives || tr.Proxy != nil {
		t.Fatal("unexpected login transport defaults")
	}
}
