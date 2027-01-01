package usecase

import (
	"errors"
	"testing"
)

func TestValidateMixedCOD(t *testing.T) {
	lines := []MixedCODLine{
		{Reference: "customer-1", Source: CODCustomerFunds, OrderID: "order", GrossLAK: 310000, FreightLAK: 10000, NetLAK: 300000},
		{Reference: "advance-1", Source: CODAdvanceRecovery, AdvanceID: "advance", GrossLAK: 210000, FeeLAK: 10000, NetLAK: 200000},
		{Reference: "external-1", Source: CODExternalFunds, GrossLAK: 50000, NetLAK: 50000},
	}
	balances := map[string]int64{"advance": 210000}
	got, err := ValidateMixedCOD(550000, lines, balances)
	if err != nil || got.CustomerNetLAK != 300000 || got.AdvanceNetLAK != 200000 || got.AdvanceGrossLAK != 210000 || got.AdvanceDeductionsLAK != 10000 || got.ExternalNetLAK != 50000 {
		t.Fatalf("unexpected %+v %v", got, err)
	}
	if _, err = ValidateMixedCOD(550001, lines, balances); !errors.Is(err, ErrMixedCOD) {
		t.Fatal("accepted incorrect bank net")
	}
	if _, err = ValidateMixedCOD(550000, lines, map[string]int64{"advance": 209999}); !errors.Is(err, ErrMixedCOD) {
		t.Fatal("accepted excessive recovery")
	}
	duplicate := append(append([]MixedCODLine{}, lines...), lines[0])
	if _, err = ValidateMixedCOD(850000, duplicate, balances); !errors.Is(err, ErrMixedCOD) {
		t.Fatal("accepted duplicate")
	}
	lines[2].Source = "unknown"
	if _, err = ValidateMixedCOD(550000, lines, balances); !errors.Is(err, ErrMixedCODUnresolved) {
		t.Fatal("accepted unknown source")
	}
}
