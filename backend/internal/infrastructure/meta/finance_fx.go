package meta

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const financeFXPage = "https://www.bcel.com.la/bcel/exchange-rate.html"

var publishedDate = regexp.MustCompile(`^Date:\s*(\d{4}-\d{2}-\d{2})$`)

// Published sell rate at the report end (or nearest preceding business day)
// is a reference estimate, never a bank charge. No Meta credentials are sent.
func (g *GraphConnector) financeFX(ctx context.Context, through string) (string, map[string]float64) {
	requested, e := time.Parse(time.DateOnly, through)
	if e != nil {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for days := 0; days <= 7 && ctx.Err() == nil; days++ {
		day := requested.AddDate(0, 0, -days).Format(time.DateOnly)
		q := url.Values{"exDate": {day}, "lang": {"en"}}
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, financeFXPage+"?"+q.Encode(), nil)
		if e != nil {
			return "", nil
		}
		resp, e := g.client.Do(req)
		if e != nil {
			continue
		}
		date, rates := parseFinanceFX(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if resp.StatusCode != 200 || date == "" || len(rates) < 2 {
			continue
		}
		actual, e := time.Parse(time.DateOnly, date)
		if e == nil && !actual.After(requested) && requested.Sub(actual) <= 7*24*time.Hour {
			return date, rates
		}
	}
	return "", nil
}
func parseFinanceFX(r io.Reader) (string, map[string]float64) {
	root, e := html.Parse(r)
	if e != nil {
		return "", nil
	}
	date := ""
	rates := map[string]float64{"LAK": 1}
	var content func(*html.Node) string
	content = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return n.Data
		}
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(content(c))
		}
		return b.String()
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "strong" {
			if found := publishedDate.FindStringSubmatch(strings.TrimSpace(content(n))); len(found) == 2 {
				date = found[1]
			}
		}
		if n.Type == html.ElementNode && n.Data == "tr" {
			code, sell := "", ""
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type != html.ElementNode || c.Data != "td" {
					continue
				}
				for _, a := range c.Attr {
					if a.Key == "data-title" {
						switch a.Val {
						case "Currency Code":
							code = strings.TrimSpace(content(c))
						case "Sell Rates":
							sell = strings.TrimSpace(content(c))
						}
					}
				}
			}
			if fields := strings.Fields(code); len(fields) > 0 && len(fields[0]) == 3 {
				value, e := strconv.ParseFloat(strings.ReplaceAll(sell, ",", ""), 64)
				if e == nil && value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0) {
					// Multiple denominations should use the conservative highest
					// published sell rate, not add currency rows together.
					if value > rates[fields[0]] {
						rates[fields[0]] = value
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return date, rates
}
