package usecase

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrRecipientLocked = errors.New("recipient cannot be changed after handoff or carrier submission")
var ErrOrderRevision = errors.New("order changed; reload before editing")
var ErrRecipientInvalid = errors.New("enter a valid recipient name and phone")

type UpdateOrderRecipientInput struct {
	ActorID   string    `json:"-"`
	UpdatedAt time.Time `json:"updatedAt"`
	Name      string    `json:"customerName"`
	Phone     string    `json:"customerPhone"`
	Address   string    `json:"customerAddress"`
}

// Amend local contact information only; never alter the original channel,
// payment, items, stock or carrier record. Carrier drafts must be regenerated.
func (u *Orders) UpdateOrderRecipient(ctx context.Context, accountID, id string, in UpdateOrderRecipientInput) (*database.OrderModel, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Phone = compactPhone(in.Phone)
	in.Address = strings.TrimSpace(in.Address)
	if in.ActorID == "" || in.Name == "" || utf8.RuneCountInString(in.Name) > 255 || !usableContactPhone(in.Phone) || utf8.RuneCountInString(in.Address) > 2000 {
		return nil, ErrRecipientInvalid
	}
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, err := requestWarehouseScope(ctx, tx, accountID, true)
		if err != nil {
			return err
		}
		var o database.OrderModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", accountID, id).First(&o).Error; err != nil {
			return err
		}
		if err := scope.Require(o.WarehouseID); err != nil {
			return err
		}
		if o.Origin == "pos" || o.Origin == "carrier_import" || o.ExternalImportedAt != nil || o.CarrierSyncState != "" || o.CarrierSubmittedAt != nil || o.CarrierOriginReceivedAt != nil || o.CarrierParcelID != "" || o.DeliveryTracking != "" || o.LabelURL != "" || carrierHandedOff(o) || (o.FulfillmentStatus != "pending" && o.FulfillmentStatus != "confirmed") {
			return ErrRecipientLocked
		}
		var count int64
		if err := tx.Model(&database.AnousithShipment{}).Where("account_id=? AND order_id=?", accountID, id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrRecipientLocked
		}
		if o.DeliveryCourier == "Anousith Express" && anousithSubscriber(in.Phone) == "" {
			return ErrRecipientInvalid
		}
		if o.CustomerName == in.Name && o.CustomerPhone == in.Phone && o.CustomerAddress == in.Address {
			return nil
		}
		if in.UpdatedAt.IsZero() || !o.UpdatedAt.Equal(in.UpdatedAt) {
			return ErrOrderRevision
		}
		// Workspace audit summaries are limited to 300 characters and may
		// be visible to managers. Never copy full personal details into them.
		changed := []string{}
		if o.CustomerName != in.Name {
			changed = append(changed, "name")
		}
		if o.CustomerPhone != in.Phone {
			changed = append(changed, "phone")
		}
		if o.CustomerAddress != in.Address {
			changed = append(changed, "address")
		}
		detail := "recipient fields changed: " + strings.Join(changed, ", ") + "; draft and packing reset"

		if err := tx.Model(&o).Updates(map[string]any{"customer_name": in.Name, "customer_phone": in.Phone, "customer_address": in.Address, "shipment_draft": nil, "packed_at": nil, "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		return tx.Create(&database.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: accountID, ActorID: in.ActorID, Action: "order_recipient_updated", TargetID: id, Detail: detail}).Error
	})
	if err != nil {
		return nil, err
	}
	return u.GetOrder(ctx, accountID, id)
}
