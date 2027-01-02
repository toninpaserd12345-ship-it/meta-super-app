package usecase

import "testing"

func TestCarrierFulfillmentEvidence(t *testing.T) {
	cases := []struct {
		status         string
		back, known    bool
		previous, want string
	}{
		{"REQUESTED", false, true, "", "confirmed"},
		{"LOCKED", false, true, "", "confirmed"},
		{"ORIGIN_BRANCH_RECEIVED_FORWARD", false, true, "REQUESTED", "shipping"},
		{"TRANSIT_TO_DEST_BRANCH", false, true, "", "shipping"},
		{"DEST_BRANCH_RECEIVED_FORWARD", false, true, "", "shipping"},
		{"COMPLETED", false, true, "", "delivered"},
		{"COMPLETED", true, true, "", "returned"},
		{"COMPLETED", false, true, "ORIGIN_BRANCH_RECEIVED_BACKWARD", "returned"},
		{"COMPLETED", false, false, "", ""},
		{"COMPLETED", false, false, "TRANSIT_TO_ORIGIN_BRANCH", "returned"},
		{"RETURN_COMPLETED", false, false, "", "returned"},
	}
	for _, c := range cases {
		if got := carrierFulfillmentEvidence(c.status, c.back, c.known, c.previous); got != c.want {
			t.Errorf("%s: %s want %s", c.status, got, c.want)
		}
	}
}
