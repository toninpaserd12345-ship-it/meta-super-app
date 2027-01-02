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

func TestCarrierTransferMinuteGroups(t *testing.T) {
	zero, one := 0, 1
	k1, k2, k3 := int64(290000), int64(580000), int64(2699000)
	f := 0.0
	rows := []carrier.CODBundle{
		{ID: "1", Confirmed: &one, Transferred: &one, TransferDate: "2026-12-28T02:08:00Z", ReportedKIP: &k1, ReportedTHB: &f, ReportedUSD: &f},
		{ID: "2", Confirmed: &one, Transferred: &one, TransferDate: "2026-12-28T09:08:43+07:00", ReportedKIP: &k2, ReportedTHB: &f, ReportedUSD: &f},
		{ID: "3", Confirmed: &one, Transferred: &one, TransferDate: "2026-12-08T03:31:00Z", ReportedKIP: &k3, ReportedTHB: &f, ReportedUSD: &f},
		{ID: "4", Confirmed: &one, Transferred: &one, TransferDate: "2026-12-08", ReportedKIP: &k1},
		{ID: "5", Confirmed: &zero, Transferred: &one, TransferDate: "2026-12-28T02:08:00Z", ReportedKIP: &k1},
		{ID: "6", Confirmed: &one, Transferred: &zero, TransferDate: "2026-12-28T02:08:00Z", ReportedKIP: &k1},
	}
	out := summarizeCODTransferMinutes(rows, 6)
	if !out.Complete || out.UnknownTime != 1 || len(out.Groups) != 2 || out.Groups[0].Count != 2 || *out.Groups[0].KIP != 870000 || out.Groups[0].Minute != "2026-12-28T02:08:00Z" || *out.Groups[1].KIP != 2699000 {
		t.Fatalf("group evidence: %+v", out)
	}
	rows[1].ReportedKIP = nil
	out = summarizeCODTransferMinutes(rows, 7)
	if out.Complete || out.Groups[0].KIP != nil || out.Covered != 6 || out.Total != 7 {
		t.Fatalf("partial or unknown: %+v", out)
	}
	rows[1].ID = rows[0].ID
	out = summarizeCODTransferMinutes(rows, 6)
	if out.Complete || out.Groups != nil {
		t.Fatalf("duplicate: %+v", out)
	}
}
