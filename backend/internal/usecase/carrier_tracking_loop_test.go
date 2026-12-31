package usecase

import "testing"

func TestCarrierFulfillmentEvidence(t *testing.T) {
	cases := []struct {
		status         string
		back           bool
		previous, want string
	}{
		{"REQUESTED", false, "", "confirmed"},
		{"LOCKED", false, "", "confirmed"},
		{"ORIGIN_BRANCH_RECEIVED_FORWARD", false, "REQUESTED", "shipping"},
		{"TRANSIT_TO_DEST_BRANCH", false, "", "shipping"},
		{"DEST_BRANCH_RECEIVED_FORWARD", false, "", "shipping"},
		{"COMPLETED", false, "", "delivered"},
		{"COMPLETED", true, "", "returned"},
		{"COMPLETED", false, "ORIGIN_BRANCH_RECEIVED_BACKWARD", "returned"},
	}
	for _, c := range cases {
		if got := carrierFulfillmentEvidence(c.status, c.back, c.previous); got != c.want {
			t.Errorf("%s: %s want %s", c.status, got, c.want)
		}
	}
}
