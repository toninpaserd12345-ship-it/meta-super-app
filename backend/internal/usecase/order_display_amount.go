package usecase

import (
	"strconv"
	"strings"
)

// Currency display only. Amount fields and database precision are unchanged.
func formatOrderDisplayAmount(amount float64, currency string) string {
	digits := 2
	if currency == "LAK" {
		digits = 0
	}
	text := strconv.FormatFloat(amount, 'f', digits, 64)
	before, after, decimal := strings.Cut(text, ".")
	sign := ""
	if strings.HasPrefix(before, "-") {
		sign = "-"
		before = before[1:]
	}
	var b strings.Builder
	b.WriteString(sign)
	for i, r := range before {
		if i > 0 && (len(before)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if decimal {
		b.WriteByte('.')
		b.WriteString(after)
	}
	return b.String() + " " + currency
}
