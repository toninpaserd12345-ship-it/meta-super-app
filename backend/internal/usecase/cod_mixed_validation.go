package usecase

import (
	"errors"
	"strings"
)

var ErrMixedCOD = errors.New("mixed COD evidence does not reconcile")
var ErrMixedCODUnresolved = errors.New("mixed COD funding source is unresolved")

const (
	CODCustomerFunds   = "customer"
	CODAdvanceRecovery = "merchant_advance"
	CODExternalFunds   = "external"
)

// MixedCODLine is evidence, not a cash posting. The source and reference
// must ultimately be verified against stored carrier and bank evidence.
type MixedCODLine struct {
	Reference  string
	Source     string
	OrderID    string
	AdvanceID  string
	GrossLAK   int64
	FreightLAK int64
	FeeLAK     int64
	NetLAK     int64
}

type MixedCODTotals struct {
	BankNetLAK           int64
	CustomerNetLAK       int64
	AdvanceNetLAK        int64
	AdvanceGrossLAK      int64
	AdvanceDeductionsLAK int64
	ExternalNetLAK       int64
}

// ValidateMixedCOD checks the arithmetic and routing of a proposed payout.
// It does not establish the authenticity of evidence or authorize posting.
// outstandingAdvance is supplied by the locked, tenant-scoped advance ledger.
func ValidateMixedCOD(bankNet int64, lines []MixedCODLine, outstandingAdvance map[string]int64) (MixedCODTotals, error) {
	var t MixedCODTotals
	if bankNet <= 0 || bankNet > 1e13 || len(lines) == 0 || len(lines) > 100 {
		return t, ErrMixedCOD
	}
	seen := map[string]bool{}
	advances := map[string]int64{}
	for _, line := range lines {
		ref := strings.TrimSpace(line.Reference)
		if ref == "" || len(ref) > 120 || seen[ref] || line.GrossLAK <= 0 || line.GrossLAK > 1e11 ||
			line.FreightLAK < 0 || line.FreightLAK > line.GrossLAK || line.FeeLAK < 0 || line.FeeLAK > line.GrossLAK-line.FreightLAK ||
			line.NetLAK != line.GrossLAK-line.FreightLAK-line.FeeLAK {
			return MixedCODTotals{}, ErrMixedCOD
		}
		seen[ref] = true
		switch line.Source {
		case CODCustomerFunds:
			if line.OrderID == "" || line.AdvanceID != "" {
				return MixedCODTotals{}, ErrMixedCOD
			}
			t.CustomerNetLAK += line.NetLAK
		case CODAdvanceRecovery:
			if line.AdvanceID == "" || line.OrderID != "" {
				return MixedCODTotals{}, ErrMixedCOD
			}
			advances[line.AdvanceID] += line.GrossLAK
			if advances[line.AdvanceID] > outstandingAdvance[line.AdvanceID] {
				return MixedCODTotals{}, ErrMixedCOD
			}
			t.AdvanceGrossLAK += line.GrossLAK
			t.AdvanceNetLAK += line.NetLAK
			t.AdvanceDeductionsLAK += line.FreightLAK + line.FeeLAK
		case CODExternalFunds:
			if line.OrderID != "" || line.AdvanceID != "" {
				return MixedCODTotals{}, ErrMixedCOD
			}
			t.ExternalNetLAK += line.NetLAK
		default:
			return MixedCODTotals{}, ErrMixedCODUnresolved
		}
		t.BankNetLAK += line.NetLAK
	}
	if t.BankNetLAK != bankNet {
		return MixedCODTotals{}, ErrMixedCOD
	}
	return t, nil
}
