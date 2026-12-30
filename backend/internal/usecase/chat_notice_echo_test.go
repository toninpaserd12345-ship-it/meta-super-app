package usecase

import "testing"

func TestCollapseNoticeEchoes(t *testing.T) {
	text := "ສະບາຍດີ! ໃບຝາກພັດສະດຸ Anousith ຂອງທ່ານ\nfixture"
	local := ChatEvent{AccountID: "a", PageID: "p", SenderID: "s", Message: text, Type: "text", Platform: "system", Timestamp: "1798654140000"}
	echo := local
	echo.MID = "actual"
	echo.Timestamp = "1798654141000"
	foreign := local
	foreign.AccountID = "other"
	later := local
	later.Timestamp = "1798654340000"
	inbound := local
	inbound.Inbound = true
	ordinary := local
	ordinary.Message = "hello"
	ordinaryEcho := ordinary
	ordinaryEcho.MID = "ordinary"
	rows := collapseNoticeEchoes([]ChatEvent{local, echo, foreign, later, inbound, ordinary, ordinaryEcho})
	if len(rows) != 6 || rows[0].MID != "actual" || rows[1].AccountID != "other" {
		t.Fatalf("unexpected dedup result: %d", len(rows))
	}
}
