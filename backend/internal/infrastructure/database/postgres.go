package database

import (
	"fmt"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func Open(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	// World-Class Standard: Connection Pooling Optimization
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get database instance: %w", err)
	}

	sqlDB.SetMaxIdleConns(10)           // Maximum idle connections in the pool
	sqlDB.SetMaxOpenConns(100)          // Maximum open connections to the database
	sqlDB.SetConnMaxLifetime(time.Hour) // Maximum amount of time a connection may be reused

	return db, nil
}

func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&UserModel{}, &AccountModel{}, &MembershipModel{}, &MembershipClaimModel{}, &WarehouseScopePolicy{}, &PlanModel{}, &SubscriptionModel{}, &TransactionModel{}, &ReplySetModel{}, &ReplyItemModel{}, &AutomationRuleModel{}, &MetaWebhookEventModel{}, &MetaCommentModel{}, &MetaAdPostBinding{}, &ProductModel{}, &ProductShare{}, &ChatMessageModel{}, &ChatReadCursor{}, &MetaConnectionModel{}, &MetaPageTokenModel{}, &MetaWhatsAppConnectionModel{}, &WhatsAppReplyGuard{}, &LeadModel{}, &LeadSettingsModel{}, &NotificationPreferenceModel{}, &OrderPushSubscription{}, &OrderPushJob{}, &ChatMediaAsset{}, &LeadFollowUpStepModel{}, &CAPIEventModel{}, &WarehouseModel{}, &WarehouseStockModel{}, &StockMovement{}, &StockReservation{}, &StockReservationLine{}, &Supplier{}, &Purchase{}, &PurchaseDocument{}, &PurchaseDocumentBlob{}, &PurchaseItem{}, &PurchaseEvent{}, &PurchaseSKUCost{}, &StockTransfer{}, &StaffCommissionRate{}, &WorkspaceAuditEvent{}, &OrderItemAmendment{}, &CarrierParcelSnapshot{}, &CarrierRedispatch{}, &CarrierRedispatchItem{}, &CarrierRouteSync{}, &CashDayClose{}, &MoneyEvent{}, &ReturnInspection{}, &ReturnInspectionItem{}, &CODRemittanceBatch{}, &CODRemittanceLine{}, &CODAdvance{}, &CODSupplementLine{}, &AnousithInbox{}, &AnousithHistory{}, &AnousithDirectory{}, &AnousithCooldown{}, &AnousithConnection{}, &CODCarrierConfirmation{}, &AnousithShipment{}, &CheckoutInvite{}, &InsightSnapshot{}, &AdAccountObservation{}, &FinanceAdPreference{}, &AdEvidence{}, &SpendSnapshot{}, &OrderModel{}, &OrderItemModel{}, &AdStrategySettingsModel{}); err != nil {
		return err
	}
	if err := backfillMerchantAdvanceMarker(db); err != nil {
		return err
	}
	return migrateReplySetCodes(db)
}

// MigrateMetaCredentials keeps the credential tables compatible with the
// running API even when full AUTO_MIGRATE is disabled in production. These
// migrations only add/adjust columns required to load encrypted Meta tokens;
// without them an older database makes every connected account look missing.
func MigrateMetaCredentials(db *gorm.DB) error {
	return db.AutoMigrate(&MetaConnectionModel{}, &MetaPageTokenModel{}, &MetaWhatsAppConnectionModel{}, &WhatsAppReplyGuard{})
}

// MigrateRuntimeSchema applies additive columns needed by code paths that are
// used on every deployment. Production may disable full seed migrations, but
// it must never start with a schema older than the running automation API.
func MigrateRuntimeSchema(db *gorm.DB) error {
	if err := db.AutoMigrate(&UserModel{}, &AccountModel{}, &WarehouseScopePolicy{}, &PlanModel{}, &SubscriptionModel{}, &TransactionModel{}, &AutomationRuleModel{}, &MetaWebhookEventModel{}, &MetaCommentModel{}, &MetaAdPostBinding{}, &ChatMessageModel{}, &ChatReadCursor{}, &ProductModel{}, &ProductShare{}, &ReplySetModel{}, &LeadModel{}, &LeadSettingsModel{}, &NotificationPreferenceModel{}, &LeadFollowUpStepModel{}, &CAPIEventModel{}, &WarehouseModel{}, &WarehouseStockModel{}, &StockMovement{}, &StockReservation{}, &StockReservationLine{}, &Supplier{}, &Purchase{}, &PurchaseDocument{}, &PurchaseDocumentBlob{}, &PurchaseItem{}, &PurchaseEvent{}, &PurchaseSKUCost{}, &StockTransfer{}, &StaffCommissionRate{}, &WorkspaceAuditEvent{}, &OrderItemAmendment{}, &CarrierParcelSnapshot{}, &CarrierRedispatch{}, &CarrierRedispatchItem{}, &CarrierRouteSync{}, &CashDayClose{}, &MoneyEvent{}, &ReturnInspection{}, &ReturnInspectionItem{}, &CODRemittanceBatch{}, &CODRemittanceLine{}, &CODAdvance{}, &CODSupplementLine{}, &AnousithInbox{}, &AnousithHistory{}, &AnousithDirectory{}, &AnousithCooldown{}, &AnousithConnection{}, &CODCarrierConfirmation{}, &AnousithShipment{}, &CheckoutInvite{}, &InsightSnapshot{}, &AdAccountObservation{}, &FinanceAdPreference{}, &AdEvidence{}, &SpendSnapshot{}, &OrderModel{}, &OrderItemModel{}, &AdStrategySettingsModel{}); err != nil {
		return err
	}
	if err := backfillMerchantAdvanceMarker(db); err != nil {
		return err
	}
	if err := migrateReplySetCodes(db); err != nil {
		return err
	}
	// Backfill status for existing accounts
	_ = db.Exec(`
		UPDATE account_models
		SET status = 'active'
		WHERE status IS NULL OR status = ''
	`).Error
	// Ensure trigger_name can hold long Facebook post captions
	_ = db.Exec(`
		ALTER TABLE automation_rule_models ALTER COLUMN trigger_name TYPE text;
	`).Error
	// Decouple chat_message_models by removing any legacy foreign key constraint
	_ = db.Exec(`
		DO $$ 
		BEGIN 
			IF EXISTS (
				SELECT 1 FROM information_schema.table_constraints 
				WHERE constraint_name = 'fk_chat_message_models_account' 
				AND table_name = 'chat_message_models'
			) THEN 
				ALTER TABLE chat_message_models DROP CONSTRAINT fk_chat_message_models_account; 
			END IF; 
		END $$;
	`).Error
	// Backfill synthetic emails for legacy users with blank email to avoid unique constraint violations
	_ = db.Exec(`
		UPDATE user_models
		SET email = concat('fb_', COALESCE(facebook_id, id::text), '@users.meta-app.internal')
		WHERE email = '' OR email IS NULL
	`).Error
	// Backfill locked_price for existing subscriptions from their plan price
	_ = db.Exec(`
		UPDATE subscription_models sm
		SET locked_price = pm.price
		FROM plan_models pm
		WHERE sm.plan_id = pm.id AND (sm.locked_price IS NULL OR sm.locked_price = 0)
	`).Error
	// Older releases stored one row per Ad/Post without a flow identity. Group
	// compatible rows deterministically so the new dashboard shows one
	// automation with many targets and keeps all existing bindings intact.
	return db.Exec(`
		UPDATE automation_rule_models
		SET flow_id = md5(concat_ws('|', account_id::text, page_id, COALESCE(product_id::text, ''), reply_set_id::text, is_active::text)),
			flow_name = CASE WHEN COALESCE(flow_name, '') = '' THEN 'Imported automation' ELSE flow_name END,
			first_message_only = TRUE
		WHERE COALESCE(flow_id, '') = ''
	`).Error
}

// migrateReplySetCodes preserves old Reply Sets while giving every set a
// stable, human-readable code. The partial case-insensitive index prevents
// duplicate codes inside one workspace without blocking a rolling deploy
// while legacy rows are being backfilled.
func migrateReplySetCodes(db *gorm.DB) error {
	if err := db.Exec(`
		UPDATE reply_set_models
		SET code = 'RS-' || upper(substr(replace(id::text, '-', ''), 1, 16))
		WHERE code IS NULL OR trim(code) = ''
	`).Error; err != nil {
		return err
	}
	return db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_reply_set_account_code
		ON reply_set_models (account_id, lower(code))
		WHERE code IS NOT NULL AND trim(code) <> ''
	`).Error
}

// Existing advances are already owner-attested. Derive only the order funding marker.
func backfillMerchantAdvanceMarker(db *gorm.DB) error {
	return db.Exec(`UPDATE order_models o SET cod_merchant_advance_lak=s.amount FROM
 (SELECT account_id,order_id,SUM(gross_lak) AS amount FROM cod_advances GROUP BY account_id,order_id) s
 WHERE s.account_id=o.account_id AND s.order_id=o.id AND COALESCE(o.cod_merchant_advance_lak,0)<>s.amount`).Error
}
