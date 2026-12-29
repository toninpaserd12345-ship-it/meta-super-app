package usecase

import (
	"strconv"
	"testing"
	"time"
)

func TestCheckoutWindow(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, platform := range []string{"facebook", "whatsapp"} {
		for _, age := range []time.Duration{-time.Minute, time.Hour, 24 * time.Hour} {
			sent := now.Add(-age)
			timestamp := sent.Unix()
			if platform == "facebook" {
				timestamp = sent.UnixMilli()
			}
			m := ChatEvent{MID: "synthetic", Inbound: true, Platform: platform, Message: "Order", Type: "text", Timestamp: strconv.FormatInt(timestamp, 10)}
			if _, ok := window(m, now); ok != (age == time.Hour) {
				t.Fatal(platform, age)
			}
			m.Inbound = false
			if _, ok := window(m, now); ok {
				t.Fatal("outbound echo")
			}
		}
	}
}
