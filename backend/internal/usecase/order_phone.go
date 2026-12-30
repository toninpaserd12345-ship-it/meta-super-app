package usecase

import (
	"regexp"
	"strings"
	"unicode"
)

var genericPhone = regexp.MustCompile(`^\+?[0-9]{7,15}$`)
var subscriberPhone = regexp.MustCompile(`^[0-9]{7,8}$`)
var hasNonZero = regexp.MustCompile(`[1-9]`)

func compactPhone(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '(' || r == ')' || r == '-' {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
}
func usableContactPhone(s string) bool {
	n := compactPhone(s)
	return genericPhone.MatchString(n) && hasNonZero.MatchString(n)
}
func anousithSubscriber(s string) string {
	n := compactPhone(s)
	switch {
	case strings.HasPrefix(n, "+856"):
		n = n[4:]
	case strings.HasPrefix(n, "00856"):
		n = n[5:]
	case strings.HasPrefix(n, "856") && len(n) >= 10:
		n = n[3:]
	}
	if strings.HasPrefix(n, "020") && len(n) == 11 || strings.HasPrefix(n, "030") && len(n) == 10 {
		n = n[1:]
	}
	if strings.HasPrefix(n, "20") && len(n) == 10 || strings.HasPrefix(n, "30") && len(n) == 9 {
		n = n[2:]
	}
	if !subscriberPhone.MatchString(n) || !hasNonZero.MatchString(n) {
		return ""
	}
	return n
}
