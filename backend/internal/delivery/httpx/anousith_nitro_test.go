package httpx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Only identity records and the external carrier are synthetic. Exercise the
// actual Packdee routes, auth middleware, encrypted DB and built Nitro server.
type shippingIdentity struct {
	domain.UserRepository
	domain.AccountRepository
	domain.TokenService
	ids []string
}

func (s shippingIdentity) Parse(token string) (*domain.TokenClaims, error) {
	if token != "manager" && token != "reader" {
		return nil, errors.New("invalid")
	}
	return &domain.TokenClaims{UserID: token}, nil
}
func (s shippingIdentity) FindByID(_ context.Context, id string) (*domain.User, error) {
	return &domain.User{ID: id}, nil
}
func (s shippingIdentity) ListForUser(_ context.Context, user string) ([]domain.Membership, error) {
	claims := []domain.Permission{"orders:read"}
	if user == "manager" {
		claims = append(claims, "settings:update")
	}
	var out []domain.Membership
	for _, id := range s.ids {
		out = append(out, domain.Membership{Account: domain.Account{ID: id, Name: "Fixture"}, Claims: claims})
	}
	return out, nil
}
func (s shippingIdentity) FindMembership(ctx context.Context, user, id string) (*domain.Membership, error) {
	rows, _ := s.ListForUser(ctx, user)
	for _, row := range rows {
		if row.Account.ID == id {
			return &row, nil
		}
	}
	return nil, errors.New("foreign workspace")
}

func TestAnousithNitro(t *testing.T) {
	sock, entry := os.Getenv("PACKDEE_TEST_SOCKET"), os.Getenv("PACKDEE_TEST_NITRO")
	if sock == "" || entry == "" {
		t.Skip("requires disposable PostgreSQL socket and isolated Nitro entry")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g, err := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{})
	check(err)
	check(g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithDirectory{}, &db.AnousithCooldown{}))
	a, b := uuid.NewString(), uuid.NewString()
	identity := shippingIdentity{ids: []string{a, b}}
	fake := &fixtureCarrier{}
	h := Handler{auth: usecase.NewAuth(identity, identity, nil, identity), tokens: identity}
	app := h.WithAnousith(usecase.NewAnousith(g, strings.Repeat("k", 32), carrier.Client{Transport: fake})).App()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, e := app.Test(r)
		if e != nil {
			w.WriteHeader(500)
			return
		}
		defer res.Body.Close()
		w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
		w.WriteHeader(res.StatusCode)
		io.Copy(w, res.Body)
	}))
	defer server.Close()
	socket := filepath.Join(sock, "nitro.sock")
	node := exec.Command("node", entry)
	node.Dir = filepath.Dir(entry)
	node.Env = []string{"NITRO_UNIX_SOCKET=" + socket, "NUXT_API_BASE_URL=" + server.URL}
	check(node.Start())
	defer func() { node.Process.Kill(); node.Wait() }()
	for i := 0; i < 100; i++ {
		if _, e := os.Stat(socket); e == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	const path = "/api/anousith/session"
	const page = "/settings/anousith"
	visit := func(user, id, method, url string, status int, want string) {
		t.Helper()
		body := ""
		if method == "POST" {
			body = fmt.Sprintf(`{"workspace":"%s","username":"02000000000","password":"synthetic-password"}`, id)
		}
		req, e := http.NewRequest(method, "http://localhost"+url, strings.NewReader(body))
		check(e)
		req.Header.Set("Cookie", "app_session="+user+"; active_account="+id)
		if url != page {
			req.Header.Set("X-Packdee-Workspace", id)
			req.Header.Set("Content-Type", "application/json")
		}
		res, e := client.Do(req)
		check(e)
		defer res.Body.Close()
		data, e := io.ReadAll(res.Body)
		check(e)
		if res.StatusCode != status || !bytes.Contains(data, []byte(want)) || bytes.Contains(data, []byte("synthetic-")) || bytes.Contains(data, []byte("02000000000")) {
			t.Fatalf("%s %s status %d expected %d or missing %s", method, url, res.StatusCode, status, want)
		}
		if method == "DELETE" && len(res.Header.Values("Set-Cookie")) != 0 {
			t.Fatal("disconnect modified Packdee session cookies")
		}
	}
	counts := func() (int, int) { fake.mu.Lock(); defer fake.mu.Unlock(); return fake.calls, fake.logins }
	visit("manager", a, "GET", page, 200, "merchant-phone")
	for _, method := range []string{"POST", "DELETE"} {
		visit("reader", a, method, path, 403, "")
		req, _ := http.NewRequest(method, server.URL+"/api/v1/anousith", nil)
		req.Header.Set("Authorization", "Bearer reader")
		req.Header.Set("X-Account-ID", a)
		res, e := http.DefaultClient.Do(req)
		check(e)
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Fatal("backend claim bypass")
		}
	}
	if calls, _ := counts(); calls != 0 {
		t.Fatal("pre-login carrier call")
	}
	for _, id := range []string{a, b} {
		visit("manager", id, "POST", path, 200, "connected")
		visit("manager", id, "GET", page, 200, "disconnect-anousith")
		visit("manager", id, "POST", path, 200, "connected")
		visit("manager", id, "GET", "/api/anousith/branches", 200, "Branch2")
		var c db.AnousithConnection
		check(g.Where("account_id=?", id).First(&c).Error)
		if len(c.Ciphertext) == 0 || bytes.Contains(c.Ciphertext, []byte("synthetic-")) {
			t.Fatal("invalid encrypted session")
		}
	}
	visit("manager", a, "GET", "/api/anousith/verification", 200, "true")
	visit("manager", a, "GET", "/api/anousith/requested?date=2030-12-31", 200, "[]")
	before, logins := counts()
	if logins != 2 {
		t.Fatal("duplicate login")
	}
	visit("manager", a, "DELETE", path, 200, "disconnected")
	visit("manager", a, "GET", page, 200, "merchant-password")
	visit("manager", a, "GET", "/api/auth/me", 200, a)
	visit("manager", b, "GET", page, 200, "disconnect-anousith")
	visit("manager", b, "GET", "/api/anousith/branches", 200, "Branch2")
	if calls, _ := counts(); calls != before {
		t.Fatal("disconnect or cached read reached provider")
	}
	for _, model := range []any{&db.AnousithConnection{}, &db.AnousithDirectory{}} {
		var n int64
		check(g.Model(model).Where("account_id=?", a).Count(&n).Error)
		if n != 0 {
			t.Fatal("workspace data remained after disconnect")
		}
		check(g.Model(model).Where("account_id=?", b).Count(&n).Error)
		if n != 1 {
			t.Fatal("other workspace affected")
		}
	}
	for mode, code := range map[string]string{"gateway": "login_http", "transport": "login_transport", "internal": "login_graphql"} {
		fake.mu.Lock()
		fake.mode = mode
		fake.mu.Unlock()
		_, before := counts()
		visit("manager", a, "POST", path, 503, code)
		visit("manager", a, "GET", path, 200, "disconnected")
		if _, after := counts(); after != before+1 {
			t.Fatal("login failure retried")
		}
	}
}
