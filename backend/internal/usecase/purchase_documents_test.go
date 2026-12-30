package usecase

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestPrivatePurchaseDocumentsDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.Purchase{}, &db.PurchaseDocument{}, &db.PurchaseDocumentBlob{}, &db.WorkspaceAuditEvent{}); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	a, foreign, actor := uuid.NewString(), uuid.NewString(), uuid.NewString()
	makePurchase := func(account string) db.Purchase {
		return db.Purchase{ID: uuid.NewString(), AccountID: account, WarehouseID: uuid.NewString(), SupplierID: uuid.NewString(), Currency: "LAK"}
	}
	p, q, r := makePurchase(a), makePurchase(a), makePurchase(foreign)
	insertOwnerFixtures(t, g, &p, &q, &r)
	u := &Inventory{db: g}
	in := PurchaseDocumentInput{Filename: "../invoice.pdf", ContentBase64: base64.StdEncoding.EncodeToString([]byte("%PDF-1.7\nSynthetic invoice fixture"))}
	first, e := u.SavePurchaseDocument(ctx, a, p.ID, actor, in)
	if e != nil || first.Filename != "invoice.pdf" {
		t.Fatalf("save: %+v %v", first, e)
	}
	again, e := u.SavePurchaseDocument(ctx, a, p.ID, actor, in)
	if e != nil || again.ID != first.ID {
		t.Fatalf("dedup: %+v %v", again, e)
	}
	second, e := u.SavePurchaseDocument(ctx, a, q.ID, actor, in)
	if e != nil || second.ID == first.ID {
		t.Fatalf("second purchase: %+v %v", second, e)
	}
	var blobs int64
	if e = g.Model(&db.PurchaseDocumentBlob{}).Where("account_id=?", a).Count(&blobs).Error; e != nil || blobs != 1 {
		t.Fatalf("blob dedup: %d %v", blobs, e)
	}
	doc, e := u.GetPurchaseDocument(ctx, a, p.ID, first.ID)
	if e != nil || doc.ContentBase64 != in.ContentBase64 || doc.ContentType != "application/pdf" {
		t.Fatalf("download mismatch: %v", e)
	}
	if _, e = u.GetPurchaseDocument(ctx, a, q.ID, first.ID); e == nil {
		t.Fatal("cross-purchase leak")
	}
	if _, e = u.GetPurchaseDocument(ctx, foreign, p.ID, first.ID); e == nil {
		t.Fatal("cross-tenant leak")
	}
	if _, e = u.SavePurchaseDocument(ctx, a, r.ID, actor, in); e == nil {
		t.Fatal("cross-tenant write")
	}
	rows, e := u.ListPurchaseDocuments(ctx, a, p.ID)
	if e != nil || len(rows) != 1 {
		t.Fatalf("list: %v", e)
	}
	bad := PurchaseDocumentInput{Filename: "bad.txt", ContentBase64: base64.StdEncoding.EncodeToString([]byte("plain text"))}
	if _, e = u.SavePurchaseDocument(ctx, a, p.ID, actor, bad); !errors.Is(e, ErrPurchaseDocument) {
		t.Fatalf("MIME guard: %v", e)
	}
	bad.ContentBase64 = strings.Repeat("A", base64.StdEncoding.EncodedLen(maxPurchaseDocumentBytes)+4)
	if _, e = u.SavePurchaseDocument(ctx, a, p.ID, actor, bad); !errors.Is(e, ErrPurchaseDocument) {
		t.Fatalf("size guard: %v", e)
	}
}
