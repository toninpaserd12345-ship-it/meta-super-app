package usecase

import "testing"

func TestAnousithRecipientPhone(t *testing.T) {
	cases := map[string]string{
		"02012345678": "12345678", "+8562012345678": "12345678", "20 1234 5678": "12345678", "0301234567": "1234567", "12345678": "12345678",
		"00000000": "", "02000000000": "", "+8562000000000": "", "000": "", "+6621234567": "", "abc12345678": "", "1234567890123": "",
	}
	for input, want := range cases {
		if got := anousithSubscriber(input); got != want {
			t.Errorf("%q got %q want %q", input, got, want)
		}
	}
	if usableContactPhone("00000000") || !usableContactPhone("+66 2 123 4567") {
		t.Fatal("generic contact validation incorrect")
	}
}
