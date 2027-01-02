package httpx

import (
	"github.com/gofiber/fiber/v3"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnsafeLegacyAdAnalysisReplaced(t *testing.T) {
	app := fiber.New()
	h := &Handler{}
	app.Get("/analysis", h.getAdPerformanceAnalysis)
	res, err := app.Test(httptest.NewRequest("GET", "/analysis", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 410 || !strings.Contains(string(body), "/api/v1/orders/ad-profit") || !strings.Contains(string(body), "analysis_replaced") {
		t.Fatalf("wrong response %d %s", res.StatusCode, body)
	}
}
