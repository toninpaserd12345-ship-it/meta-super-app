package anousith

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

type loginTransport func(*http.Request) (*http.Response, error)

func (f loginTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCustomerLoginWireContract(t *testing.T) {
	for _, data := range []string{`{"accessToken":"fixture","data":{"id_list":"42","isActive":true}}`, `{"accessToken":"fixture","data":{}}`, `{"data":{"id_list":42}}`, `{"accessToken":"fixture","data":{"id_list":42,"isActive":false}}`} {
		calls := 0
		client := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "POST" || r.URL.String() != "https://pro.api.anousith.express/graphql" || r.Header.Get("Content-Type") != "application/json" || r.Header.Values("Accept") != nil || r.Header.Values("Accept-Language") != nil || r.Header.Get("Referer") != "https://app.anousith.express/" || r.Header.Values("Origin") != nil || r.Header.Values("Authorization") != nil {
				t.Fatal("login transport mismatch")
			}
			if end, ok := r.Context().Deadline(); !ok || time.Until(end) > 15*time.Second {
				t.Fatal("missing provider deadline")
			}
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Fatal("invalid JSON")
			}
			query, _ := body["query"].(string)
			if strings.Join(strings.Fields(query), "") != "mutationCustomerLogin($where:CustomerLoginInput!){customerLogin(where:$where){accessTokendata{id_listfull_nameprofile_imgstatuscontact_infoaddressvillagedistrict{id_listtitle}state{provinceNameid_state}Bank_KIPBANK_THBBANK_USDBANK_NAMEgenderisActiveisVerify}}}" {
				t.Fatal("mutation shape")
			}
			want := map[string]any{"operationName": "CustomerLogin", "query": query, "variables": map[string]any{"where": map[string]any{"username": "02000000000", "password": " fixture "}}}
			if !reflect.DeepEqual(body, want) {
				t.Fatal("unexpected login variables")
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"data":{"customerLogin":` + data + `}}`))}, nil
		})}
		id, token, err := client.Login(context.Background(), "02000000000", " fixture ")
		if calls != 1 {
			t.Fatal("automatic retry")
		}
		if strings.Contains(data, "true") {
			if err != nil || id != "42" || token != "fixture" {
				t.Fatal("valid login rejected")
			}
		} else if err == nil || token != "" || id != "" {
			t.Fatal("invalid session accepted")
		}
	}
}
