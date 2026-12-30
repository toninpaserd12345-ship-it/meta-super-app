package anousith

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
)

// Capture the actual JSON and standard Go transport headers only on loopback.
// The original provider URL never reaches a network transport.
func TestSyntheticLoginWireCapture(t *testing.T) {
	want, err := os.ReadFile("testdata/customer_login.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, h2 := range []bool{false, true} {
		s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, key := range []string{"Authorization", "Origin", "Accept", "Accept-Language", "Cache-Control"} {
				if len(r.Header.Values(key)) != 0 {
					t.Errorf("unexpected login header %s", key)
				}
			}
			b, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error("capture failed")
				return
			}
			var m map[string]any
			if json.Unmarshal(b, &m) != nil {
				t.Error("invalid body")
				return
			}
			q, _ := m["query"].(string)
			if !bytes.Equal(b, want) {
				t.Errorf("different login bytes: got %d, want %d", len(b), len(want))
			}
			if (r.ProtoMajor == 2) != h2 {
				t.Error("incorrect HTTP negotiation")
			}
			t.Logf("%s agent=%q accept-encoding=%q content-encoding=%q body=%d sha256=%x query=%d sha256=%x", r.Proto, r.UserAgent(), r.Header.Get("Accept-Encoding"), r.Header.Get("Content-Encoding"), len(b), sha256.Sum256(b), len(q), sha256.Sum256([]byte(q)))
			io.WriteString(w, `{"data":{"customerLogin":{"accessToken":"fixture","data":{"id_list":"77"}}}}`)
		}))
		s.EnableHTTP2 = h2
		s.StartTLS()
		target, _ := url.Parse(s.URL)
		client := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
			r.URL.Host = target.Host
			r.Host = target.Host
			return s.Client().Transport.RoundTrip(r)
		})}
		_, _, err := client.Login(context.Background(), "02000000000", "fixture-only")
		s.Close()
		if err != nil {
			t.Fatal("loopback failed")
		}
	}
}

func TestDirectCarrierTransport(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	tr, ok := (Client{}).transport().(*http.Transport)
	if !ok || tr.Proxy != nil || !tr.ForceAttemptHTTP2 || tr == http.DefaultTransport {
		t.Fatal("expected dedicated direct carrier transport with HTTP/2 support")
	}
}
