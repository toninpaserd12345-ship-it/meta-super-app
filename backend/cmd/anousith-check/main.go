// Run only via scripts/anousith-check.py. The backend fixture has no database.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"github.com/meta-super-app/backend/internal/infrastructure/anousith"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type report struct {
	Code     string `json:"graphql_code,omitempty"`
	Path     string `json:"graphql_path,omitempty"`
	Category string `json:"category"`
	HTTP     int    `json:"provider_http"`
	Graph    string `json:"graphql"`
	Token    bool   `json:"token_returned"`
	ID       bool   `json:"id_returned"`
}
type login struct{ Workspace, Username, Password string }

// Match Go's default TLS protocol negotiation without routing test secrets through environment proxies.
func loginTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	return t
}

func main() {
	if !run() {
		os.Exit(1)
	}
}
func run() bool {
	live := len(os.Args) == 2 && os.Args[1] == "--live"
	if !live && len(os.Args) != 1 {
		return false
	}
	var input login
	if json.NewDecoder(io.LimitReader(os.Stdin, 4096)).Decode(&input) != nil || input.Username == "" || input.Password == "" {
		return false
	}
	input.Workspace = "00000000-0000-4000-8000-000000000001"
	session := rand.Text()
	var used, attempt, accepted atomic.Bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+session {
			w.WriteHeader(401)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/auth/me" {
			fmt.Fprintf(w, `{"id":"test","accounts":[{"account":{"id":"%s"},"claims":["settings:update","orders:read"]}]}`, input.Workspace)
			return
		}
		var got login
		if r.Method != "POST" || r.URL.Path != "/api/v1/anousith" || r.Header.Get("X-Account-ID") != input.Workspace || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&got) != nil || got != input || !used.CompareAndSwap(false, true) {
			w.WriteHeader(403)
			return
		}
		result := report{Graph: "unavailable"}
		client := anousith.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != "https://pro.api.anousith.express/graphql" || req.Method != "POST" || req.Header.Values("Authorization") != nil || req.Header.Get("Accept") != "*/*" || req.Header.Values("Accept-Language") != nil || req.Header.Get("Content-Type") != "application/json" || req.Header.Values("Origin") != nil || req.Header.Get("Referer") != "https://app.anousith.express/" || !attempt.CompareAndSwap(false, true) {
				return nil, errors.New("blocked")
			}
			var res *http.Response
			if live {
				// Dedicated transport, no environment proxy, redirects or reused connections.
				t := loginTransport()
				var err error
				res, err = t.RoundTrip(req)
				if err != nil {
					return nil, err
				}
			} else {
				var payload struct {
					OperationName string
					Variables     struct {
						Where struct{ Username, Password string }
					}
				}
				if json.NewDecoder(req.Body).Decode(&payload) != nil || payload.OperationName != "CustomerLogin" || payload.Variables.Where.Username != input.Username || payload.Variables.Where.Password != input.Password {
					return nil, errors.New("contract")
				}
				res = &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":{"customerLogin":{"accessToken":"fixture","data":{"id_list":"77","isActive":true}}}}`))}
			}
			result.HTTP = res.StatusCode
			defer res.Body.Close()
			b, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
			if err != nil {
				return nil, err
			}
			result = inspect(res.StatusCode, b)
			res.Body = io.NopCloser(bytes.NewReader(b))
			return res, nil
		})}
		id, token, err := client.Login(r.Context(), got.Username, got.Password)
		json.NewEncoder(os.Stdout).Encode(result)
		if !result.valid(id, token, err) {
			var limited *anousith.RateLimit
			if errors.As(err, &limited) {
				w.WriteHeader(429)
				return
			}
			w.WriteHeader(422)
			return
		}
		accepted.Store(true)
		io.WriteString(w, `{"state":"connected"}`)
	}))
	defer api.Close()
	socket, _ := os.Getwd()
	socket += "/nitro.sock"
	node := exec.Command("node", ".output/server/index.mjs")
	node.Env = []string{"NITRO_UNIX_SOCKET=" + socket, "NUXT_API_BASE_URL=" + api.URL}
	if node.Start() != nil {
		return false
	}
	defer func() { node.Process.Kill(); node.Wait() }()
	hc := http.Client{Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	call := func(method, path string, body io.Reader) int {
		req, _ := http.NewRequest(method, "http://localhost"+path, body)
		req.Header.Set("Cookie", "app_session="+session+"; active_account="+input.Workspace)
		req.Header.Set("X-Packdee-Workspace", input.Workspace)
		req.Header.Set("Content-Type", "application/json")
		res, err := hc.Do(req)
		if err != nil {
			return 0
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	for i := 0; i < 100; i++ {
		if _, e := os.Stat(socket); e == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if call("GET", "/api/auth/me", nil) != 200 {
		return false
	}
	body, _ := json.Marshal(map[string]string{"workspace": input.Workspace, "username": input.Username, "password": input.Password})
	status := call("POST", "/api/proxy/api/v1/anousith", bytes.NewReader(body))
	fmt.Printf("proxy_http=%d\n", status)
	ok := status == 200 && attempt.Load() && accepted.Load()
	fmt.Printf("live_pass=%t fixture_only=%t\n", live && ok, !live)
	return ok
}
