// Package anousith implements the two operations evidenced by the merchant API.
package anousith

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var (
	Unauthorized        = errors.New("reconnect required")
	Unavailable         = errors.New("carrier unavailable")
	LoginTransport      = fmt.Errorf("login transport: %w", Unavailable)
	LoginHTTP           = fmt.Errorf("login HTTP: %w", Unavailable)
	LoginGraphQL        = fmt.Errorf("login GraphQL: %w", Unavailable)
	Missing             = errors.New("tracking not verified")
	DirectionUnverified = errors.New("carrier completion direction not verified")
	QueryTransport      = fmt.Errorf("query transport: %w", Unavailable)
	QueryHTTP           = fmt.Errorf("query HTTP: %w", Unavailable)
	QueryGraphQL        = fmt.Errorf("query GraphQL: %w", Unavailable)
	QueryDecode         = fmt.Errorf("query decode: %w", Unavailable)
)

const endpoint = "https://pro.api.anousith.express/graphql"
const loginQuery = `mutation CustomerLogin($where: CustomerLoginInput!) {
  customerLogin(where: $where) {
    accessToken
    data {
      id_list
      full_name
      profile_img
      status
      contact_info
      address
      village
      district {
        id_list
        title
      }
      state {
        provinceName
        id_state
      }
      Bank_KIP
      BANK_THB
      BANK_USD
      BANK_NAME
      gender
      isActive
      isVerify
    }
  }
}`

type RateLimit struct{ Until time.Time }

func (r *RateLimit) Error() string { return "carrier rate limited" }
func cooldown(header string, daily bool) error {
	now := time.Now()
	if seconds, e := strconv.ParseInt(header, 10, 32); e == nil && seconds > 0 {
		return &RateLimit{now.Add(time.Duration(seconds) * time.Second)}
	}
	if when, e := http.ParseTime(header); e == nil && when.After(now) {
		return &RateLimit{when}
	}
	if daily {
		// Local suppression only. No provider reset time was supplied.
		return &RateLimit{}
	}
	return &RateLimit{now.Add(time.Minute)}
}

type Client struct{ Transport http.RoundTripper }

// NewDirectTransport keeps standard TLS and HTTP/2 negotiation, without an
// environment proxy for merchant credentials or authenticated carrier calls.
func NewDirectTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	return t
}

var directTransport = NewDirectTransport()

func (c Client) transport() http.RoundTripper {
	if c.Transport != nil {
		return c.Transport
	}
	return directTransport
}

func (c Client) call(ctx context.Context, op, query, token string, variables any, target any) error {
	body, e := json.Marshal(struct {
		OperationName string `json:"operationName"`
		Variables     any    `json:"variables"`
		Query         string `json:"query"`
	}{op, variables, query})
	if e != nil {
		return Unavailable
	}
	return c.send(ctx, op, token, body, target)
}

// Keep the merchant login payload in the same field order as the verified request.
type loginRequest struct {
	OperationName string `json:"operationName"`
	Variables     struct {
		Where struct {
			Username string `json:"username"`
			Password string `json:"password"`
		} `json:"where"`
	} `json:"variables"`
	Query string `json:"query"`
}

func (c Client) send(ctx context.Context, op, token string, body []byte, target any) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if e != nil {
		return Unavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", "https://app.anousith.express/")
	if op != "CustomerLogin" && token != "" {
		req.Header.Set("Authorization", token)
	}
	client := http.Client{Transport: c.transport(), Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if errors.Is(e, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if e != nil {
		if op == "CustomerLogin" {
			return LoginTransport
		}
		return QueryTransport
	}
	defer res.Body.Close()
	if res.StatusCode == 429 || res.StatusCode == 503 && res.Header.Get("Retry-After") != "" {
		return cooldown(res.Header.Get("Retry-After"), false)
	}
	if res.StatusCode == 401 {
		return Unauthorized
	}
	if res.StatusCode != 200 {
		if op == "CustomerLogin" {
			return LoginHTTP
		}
		return QueryHTTP
	}
	var out struct {
		Data   json.RawMessage
		Errors []struct {
			Message    string
			Extensions struct{ Code string }
		}
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if errors.Is(e, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if e != nil || json.Unmarshal(b, &out) != nil {
		return QueryDecode
	}
	if len(out.Errors) > 0 {
		for _, issue := range out.Errors {
			reason := strings.ToLower(issue.Message + " " + issue.Extensions.Code)
			if strings.Contains(reason, "resultlimittoday") || strings.Contains(reason, "block_user") {
				return cooldown(res.Header.Get("Retry-After"), true)
			}
			if issue.Extensions.Code == "RATE_LIMITED" || issue.Extensions.Code == "TOO_MANY_REQUESTS" {
				return cooldown(res.Header.Get("Retry-After"), false)
			}
		}
		if op == "CustomerLogin" {
			for _, issue := range out.Errors {
				if issue.Message == "PHONE_NUMBER_OR_PASSWORD_IS_INCORRECT" {
					return Unauthorized
				}
			}
		}
		for _, issue := range out.Errors {
			switch issue.Extensions.Code {
			case "INTERNAL_SERVER_ERROR", "GRAPHQL_VALIDATION_FAILED", "SERVICE_UNAVAILABLE":
				if op == "CustomerLogin" {
					return LoginGraphQL
				}
				return QueryGraphQL
			}
		}
		if op == "CustomerLogin" || out.Errors[0].Extensions.Code == "UNAUTHENTICATED" {
			return Unauthorized
		}
		return QueryGraphQL
	}
	if json.Unmarshal(out.Data, target) != nil {
		return QueryDecode
	}
	return nil
}
func (c Client) Login(ctx context.Context, user, password string) (string, string, error) {
	var out struct {
		CustomerLogin struct {
			AccessToken string
			Data        struct {
				ID     json.Number `json:"id_list"`
				Active any         `json:"isActive"`
			}
		}
	}
	request := loginRequest{OperationName: "CustomerLogin", Query: loginQuery}
	request.Variables.Where.Username = user
	request.Variables.Where.Password = password
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(request); err != nil {
		return "", "", Unavailable
	}
	err := c.send(ctx, request.OperationName, "", bytes.TrimSuffix(body.Bytes(), []byte{'\n'}), &out)
	if err != nil {
		return "", "", err
	}
	m := out.CustomerLogin
	id, e := m.Data.ID.Int64()
	if e != nil || id <= 0 || strings.TrimSpace(m.AccessToken) == "" || strings.ContainsAny(m.AccessToken, "\r\n") {
		return "", "", Unauthorized
	}
	switch m.Data.Active {
	case false, "0", float64(0), "false":
		return "", "", Unauthorized
	}
	return strconv.FormatInt(id, 10), m.AccessToken, nil
}

type TrackingEvidence struct {
	Status              string
	Backward            bool
	BackwardKnown       bool
	OriginReceived      string
	DestinationReceived string
	DestinationBranch   string
}

func (c Client) Track(ctx context.Context, merchant, token, tracking string) (TrackingEvidence, error) {
	statuses, e := c.TrackMany(ctx, merchant, token, []string{tracking})
	if e != nil {
		return TrackingEvidence{}, e
	}
	if status := statuses[tracking]; status.Status != "" {
		return status, nil
	}
	return TrackingEvidence{}, Missing
}

func (c Client) TrackMany(ctx context.Context, merchant, token string, requested []string) (map[string]TrackingEvidence, error) {
	wanted := map[string]bool{}
	for _, tracking := range requested {
		if tracking != "" {
			wanted[tracking] = true
		}
	}
	found := map[string]TrackingEvidence{}
	if len(wanted) == 0 {
		return found, nil
	}
	id, e := strconv.ParseInt(merchant, 10, 64)
	if e != nil || id <= 0 || token == "" {
		return nil, Unauthorized
	}
	scan, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	skip := 0
	total := -1
	for i := 0; i < merchantTrackingPageLimit; i++ {
		page, err := c.merchantActivityPage(scan, token, id, skip)
		if err != nil {
			return nil, err
		}
		if total < 0 {
			total = *page.Total
		} else if total != *page.Total {
			return nil, Unavailable
		}
		for _, row := range page.Data {
			if wanted[row.TrackingID] && row.Customer.ID.String() == merchant && row.ItemStatus != "" {
				evidence := TrackingEvidence{Status: row.ItemStatus, Backward: row.IsBackward != nil && *row.IsBackward == 1, BackwardKnown: row.IsBackward != nil && (*row.IsBackward == 0 || *row.IsBackward == 1)}
				if row.OriginReceiveDate != nil {
					evidence.OriginReceived = *row.OriginReceiveDate
				}
				if row.DestReceiveDate != nil {
					evidence.DestinationReceived = *row.DestReceiveDate
				}
				evidence.DestinationBranch = row.DestinationBranch.Name
				if prior, ok := found[row.TrackingID]; ok && prior != evidence {
					return nil, Unavailable
				}
				found[row.TrackingID] = evidence
			}
		}
		skip += len(page.Data)
		if len(found) == len(wanted) || skip == total {
			return found, nil
		}
	}
	// Missing from the bounded scan is not evidence of cancellation or delivery.
	return found, nil
}
