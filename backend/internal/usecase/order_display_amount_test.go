package usecase

import "testing"

func TestOrderDisplayAmount(t *testing.T) {
	for _, v := range []struct {
		n       float64
		c, want string
	}{{100000, "LAK", "100,000 LAK"}, {1234.56, "USD", "1,234.56 USD"}, {-14000, "LAK", "-14,000 LAK"}, {0, "LAK", "0 LAK"}} {
		if got := formatOrderDisplayAmount(v.n, v.c); got != v.want {
			t.Fatalf("got %q want %q", got, v.want)
		}
	}
}
