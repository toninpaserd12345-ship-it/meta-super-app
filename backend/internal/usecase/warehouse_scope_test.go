package usecase

import (
	"errors"
	"testing"
)

func TestWarehouseScopeExplicitModes(t *testing.T) {
	a, b := "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"
	for _, input := range []struct {
		mode string
		ids  []string
	}{
		{"", nil}, {"restricted", nil}, {"unrestricted", []string{a}}, {"restricted", []string{"invalid"}}, {"restricted", []string{a, a}},
	} {
		if _, err := scopeIDs(input.mode, input.ids); !errors.Is(err, ErrWarehouseScopeInvalid) {
			t.Fatalf("%+v accepted: %v", input, err)
		}
	}
	ids, err := scopeIDs("restricted", []string{b, a})
	if err != nil || ids[0] != a || !warehouseScopeMatches(true, ids, "restricted", []string{a, b}) || warehouseScopeMatches(false, ids, "restricted", []string{a, b}) {
		t.Fatalf("canonical IDs: %v, %v", ids, err)
	}
}
func TestWarehouseScopeDefaultsAndFailClosed(t *testing.T) {
	unrestricted := WarehouseScope{account: "tenant"}
	if unrestricted.Require("") != nil || unrestricted.Require("known") != nil {
		t.Fatal("default changed")
	}
	restricted := WarehouseScope{account: "tenant", Restricted: true, WarehouseIDs: []string{"allowed"}}
	if restricted.Require("allowed") != nil || !errors.Is(restricted.Require("other"), ErrWarehouseScopeDenied) ||
		!errors.Is(restricted.Require(""), ErrWarehouseScopeDenied) || !errors.Is((WarehouseScope{}).Require("allowed"), ErrWarehouseScopeDenied) ||
		!errors.Is((WarehouseScope{account: "tenant", Restricted: true}).Require("inactive"), ErrWarehouseScopeDenied) {
		t.Fatal("scope failed open")
	}
}
