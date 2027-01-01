package httpx

import (
	"errors"
	"testing"
)

func TestOrderRejectionReason(t *testing.T) {
	for message, want := range map[string]string{"invalid Lao recipient phone": "phone", "insufficient warehouse stock": "stock", "check price and currency": "price", "lead mismatch": "channel", "origin requires a valid carrier branch": "delivery", "invalid quick order": "validate", "db password: private": "unknown"} {
		if got := orderRejectionReason(errors.New(message)); got != want {
			t.Errorf("reason = %s, want %s", got, want)
		}
	}
}
