package usecase

import (
	"testing"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
)

func TestCarrierFinanceCODSummaryCompleteAndIncomplete(t *testing.T) {
	zero, one := 0, 1
	kip, thb, usd := int64(290000), 20.0, 1.0
	rows := []carrier.CODBundle{
		{ID: "1", Confirmed: &zero, Transferred: &zero, ReportedKIP: &kip, ReportedTHB: &thb, ReportedUSD: &usd},
		{ID: "2", Confirmed: &one, Transferred: &zero, ReportedKIP: &kip, ReportedTHB: &thb, ReportedUSD: &usd},
		{ID: "3", Confirmed: &one, Transferred: &one, ReportedKIP: &kip, ReportedTHB: &thb, ReportedUSD: &usd},
	}
	out := summarizeCarrierCOD(rows, 3)
	if !out.Complete || out.Covered != 3 || out.Unconfirmed.Count != 1 || out.AwaitingTransfer.Count != 1 || out.Transferred.Count != 1 || *out.Transferred.KIP != 290000 || *out.Unconfirmed.THB != 20 || *out.AwaitingTransfer.USD != 1 {
		t.Fatalf("summary: %+v", out)
	}
	out = summarizeCarrierCOD(rows, 4)
	if out.Complete || out.Unconfirmed.KIP != nil || out.Transferred.THB != nil {
		t.Fatalf("partial total published: %+v", out)
	}
	rows[2].Confirmed = nil
	out = summarizeCarrierCOD(rows, 3)
	if !out.Complete || out.Unknown != 1 || out.Unconfirmed.KIP != nil {
		t.Fatalf("unverified group published: %+v", out)
	}
}
