package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestStrictLogin(t *testing.T) {
	const success = `{"data":{"customerLogin":{"accessToken":"private-fixture","data":{"id_list":"77"}}}}`
	for _, tc := range []struct {
		status         int
		body, category string
		pass           bool
	}{
		{200, success, "ok", true},
		{200, strings.Replace(success, "private-fixture", "", 1), "missing_token", false},
		{200, strings.ReplaceAll(success, "private-fixture", "undefined"), "missing_token", false},
		{200, strings.ReplaceAll(success, `"id_list":"77"`, `"other":0`), "missing_id", false},
		{200, `{"errors":[{"message":"private-fixture","extensions":{"code":"GRAPHQL_VALIDATION_FAILED"}}]}`, "schema", false},
		{200, `{"errors":[{"message":"private-fixture"}]}`, "unknown_graphql_error", false},
		{200, `{"errors":[{"message":"BLOCK_USER ResultLimitToDay private-fixture"}]}`, "daily_limit", false},
		{200, `{"errors":[{"message":"private-fixture","extensions":{"code":"INVALID_CREDENTIALS"}}]}`, "credentials_rejected", false},
		{200, `{"errors":[{"message":"private-fixture"}],` + success[1:], "unknown_graphql_error", false},
		{429, "", "rate_limit", false},
		{502, success, "http_error", false},
	} {
		r := inspect(tc.status, []byte(tc.body))
		if r.Category != tc.category || r.valid("77", "private-fixture", nil) != tc.pass || r.valid("77", "", nil) || r.valid("", "private-fixture", nil) || r.valid("77", "private-fixture", errors.New("failure")) {
			t.Fatalf("unexpected result for %s", tc.category)
		}
		safe, _ := json.Marshal(r)
		if strings.Contains(string(safe), "private-fixture") {
			t.Fatal("untrusted output")
		}
	}
}

func TestProviderDiagnosticRedaction(t *testing.T) {
	for _, tc := range []struct{ code, path, wantCode, wantPath string }{
		{"INTERNAL_SERVER_ERROR", `["customerLogin"]`, "INTERNAL_SERVER_ERROR", "customerLogin"},
		{"SERVICE_UNAVAILABLE", `["customerLogin","data","secret-field"]`, "SERVICE_UNAVAILABLE", "customerLogin.data"},
		{"GRAPHQL_VALIDATION_FAILED", `[]`, "GRAPHQL_VALIDATION_FAILED", "absent"},
		{"secret-code", `["secret-alias"]`, "other", "other"},
	} {
		r := inspect(200, []byte(`{"errors":[{"message":"secret-text","path":`+tc.path+`,"extensions":{"code":"`+tc.code+`"}}]}`))
		b, _ := json.Marshal(r)
		if r.Code != tc.wantCode || r.Path != tc.wantPath || strings.Contains(string(b), "secret") {
			t.Fatal("unsafe or ambiguous diagnostic")
		}
	}
}
