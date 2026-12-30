package main

import (
	"encoding/json"
	"strings"
)

// Only fixed labels can leave the process. Never interpolate upstream messages.
func classify(code, message string) string {
	if message == "PHONE_NUMBER_OR_PASSWORD_IS_INCORRECT" {
		return "credentials_rejected"
	}
	text := strings.ToUpper(code + " " + message)
	for _, entry := range []struct {
		label   string
		markers []string
	}{
		{"daily_limit", []string{"RESULTLIMITTODAY"}},
		{"blocked", []string{"BLOCK_USER"}},
		{"rate_limit", []string{"RATE_LIMITED", "TOO_MANY_REQUESTS", "TOO MANY REQUESTS"}},
		{"schema", []string{"GRAPHQL_VALIDATION_FAILED", "GRAPHQL_PARSE_FAILED", "CANNOT QUERY FIELD", "UNKNOWN ARGUMENT", "UNKNOWN TYPE"}},
		{"bad_input", []string{"BAD_USER_INPUT", "INVALID INPUT"}},
		{"credentials_rejected", []string{"INVALID_CREDENTIALS", "INVALID_PASSWORD", "INCORRECT_PASSWORD", "WRONG_PASSWORD", "INVALID PASSWORD", "INCORRECT PASSWORD", "WRONG PASSWORD", "INVALID USERNAME OR PASSWORD"}},
		{"unauthenticated", []string{"UNAUTHENTICATED"}},
		{"forbidden", []string{"FORBIDDEN"}},
		{"provider_error", []string{"INTERNAL_SERVER_ERROR", "SERVICE_UNAVAILABLE"}},
	} {
		for _, marker := range entry.markers {
			if strings.Contains(text, marker) {
				return entry.label
			}
		}
	}
	return "unknown_graphql_error"
}

// Only exact provider identifiers are safe to emit. GraphQL aliases and
// arbitrary field names are never echoed, even on malformed responses.
func safeCode(code string) string {
	switch code {
	case "INTERNAL_SERVER_ERROR", "SERVICE_UNAVAILABLE", "GRAPHQL_VALIDATION_FAILED", "GRAPHQL_PARSE_FAILED", "UNAUTHENTICATED", "FORBIDDEN", "BAD_USER_INPUT", "RATE_LIMITED", "TOO_MANY_REQUESTS", "BLOCK_USER", "INVALID_CREDENTIALS":
		return code
	case "":
		return "absent"
	default:
		return "other"
	}
}
func safePath(path []any) string {
	if len(path) == 0 {
		return "absent"
	}
	if path[0] != "customerLogin" {
		return "other"
	}
	if len(path) == 1 {
		return "customerLogin"
	}
	if path[1] == "data" {
		return "customerLogin.data"
	}
	if path[1] == "accessToken" {
		return "customerLogin.accessToken"
	}
	return "customerLogin.nested"
}
func inspect(status int, b []byte) report {
	out := report{HTTP: status, Graph: "unavailable", Category: "invalid_response"}
	if status == 429 {
		out.Category = "rate_limit"
	} else if status != 200 {
		out.Category = "http_error"
	}
	var envelope struct {
		Errors []json.RawMessage
		Data   struct {
			CustomerLogin *struct {
				AccessToken string
				Data        struct {
					ID     json.Number `json:"id_list"`
					Active any         `json:"isActive"`
				}
			}
		}
	}
	if json.Unmarshal(b, &envelope) != nil {
		return out
	}
	m := envelope.Data.CustomerLogin
	if m != nil {
		out.Token = validToken(m.AccessToken)
		n, err := m.Data.ID.Int64()
		out.ID = err == nil && n > 0
	}
	if len(envelope.Errors) > 0 {
		out.Graph = "error"
		for _, raw := range envelope.Errors {
			var issue struct {
				Message, Code string
				Path          []any
				Extensions    struct{ Code string }
			}
			_ = json.Unmarshal(raw, &issue)
			category := classify(issue.Code+" "+issue.Extensions.Code, issue.Message)
			if status == 200 && (out.Category == "invalid_response" || out.Category == "unknown_graphql_error" || (out.Category == "provider_error" && category == "credentials_rejected") || category == "daily_limit" || category == "blocked" || category == "rate_limit") {
				out.Category = category
				code := issue.Extensions.Code
				if code == "" {
					code = issue.Code
				}
				out.Code = safeCode(code)
				out.Path = safePath(issue.Path)
			}
		}
		return out
	}
	if m == nil || status != 200 {
		return out
	}
	out.Graph = "data"
	switch m.Data.Active {
	case false, "0", float64(0), "false":
		out.Category = "inactive"
		return out
	}
	switch {
	case !out.Token:
		out.Category = "missing_token"
	case !out.ID:
		out.Category = "missing_id"
	default:
		out.Category = "ok"
	}
	return out
}
func validToken(token string) bool {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "", "undefined", "null", "false":
		return false
	}
	return !strings.ContainsAny(token, " \t\r\n")
}
func (r report) valid(id, token string, err error) bool {
	return err == nil && r.HTTP == 200 && r.Graph == "data" && r.Category == "ok" && r.Token && r.ID && id != "" && validToken(token)
}
