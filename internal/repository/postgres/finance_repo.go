package postgres

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"symetra-lab-backend-v2/internal/domain/finance"
)

// ─── GORM Structs ─────────────────────────────────────────────────────────────

func stringToNullablePtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nullablePtrToString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

type financeTransactionGORM struct {
	ID              uuid.UUID  `gorm:"column:id;primaryKey;type:uuid"`
	Type            string     `gorm:"column:type"`
	Category        string     `gorm:"column:category"`
	CashAccountID   *uuid.UUID `gorm:"column:cash_account_id;type:uuid"`
	WalletID        *uuid.UUID `gorm:"column:wallet_id;type:uuid"`
	ToWalletID      *uuid.UUID `gorm:"column:to_wallet_id;type:uuid"`
	IsReimbursed    bool       `gorm:"column:is_reimbursed"`
	ReimbursedAt    *time.Time `gorm:"column:reimbursed_at"`
	Amount          float64    `gorm:"column:amount"`
	Quantity        float64    `gorm:"column:quantity;default:1"`
	Description     string     `gorm:"column:description"`
	TransactionDate time.Time  `gorm:"column:transaction_date"`
	ReferenceType   *string    `gorm:"column:reference_type"`
	ReferenceID     *string    `gorm:"column:reference_id"`
	Notes           string     `gorm:"column:notes"`
	AttachmentURL   string     `gorm:"column:attachment_url"`
	PurchasedBy     string     `gorm:"column:purchased_by"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (financeTransactionGORM) TableName() string { return "finance_transactions" }

type financeWalletGORM struct {
	ID             uuid.UUID `gorm:"column:id;primaryKey;type:uuid"`
	Code           string    `gorm:"column:code"`
	Name           string    `gorm:"column:name"`
	Type           string    `gorm:"column:type"`
	OpeningBalance float64   `gorm:"column:opening_balance"`
	OpeningDate    time.Time `gorm:"column:opening_date"`
	CurrentBalance float64   `gorm:"column:current_balance"`
	IsActive       bool      `gorm:"column:is_active"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
}

func (financeWalletGORM) TableName() string { return "finance_wallets" }

type cashAccountGORM struct {
	ID              uuid.UUID `gorm:"column:id;primaryKey;type:uuid"`
	Name            string    `gorm:"column:name"`
	Code            string    `gorm:"column:code"`
	Description     string    `gorm:"column:description"`
	Color           string    `gorm:"column:color"`
	AllocatedAmount float64   `gorm:"column:allocated_amount"`
	SpentAmount     float64   `gorm:"column:spent_amount"`
	CurrentBalance  float64   `gorm:"column:current_balance"`
	IsActive        bool      `gorm:"column:is_active"`
	CreatedAt       time.Time `gorm:"column:created_at"`
	UpdatedAt       time.Time `gorm:"column:updated_at"`
}

func (cashAccountGORM) TableName() string { return "cash_accounts" }

type purchaseOrderGORM struct {
	ID                  uuid.UUID               `gorm:"column:id;primaryKey;type:uuid"`
	SupplierName        string                  `gorm:"column:supplier_name"`
	PurchaseDate        time.Time               `gorm:"column:purchase_date"`
	TotalAmount         float64                 `gorm:"column:total_amount"`
	Status              string                  `gorm:"column:status"`
	Notes               string                  `gorm:"column:notes"`
	LinkedTransactionID *uuid.UUID              `gorm:"column:linked_transaction_id;type:uuid"`
	CreatedAt           time.Time               `gorm:"column:created_at"`
	UpdatedAt           time.Time               `gorm:"column:updated_at"`
	Items               []purchaseOrderItemGORM `gorm:"foreignKey:PurchaseOrderID;references:ID;constraint:OnDelete:CASCADE"`
}

func (purchaseOrderGORM) TableName() string { return "purchase_orders" }

type purchaseOrderItemGORM struct {
	ID              uuid.UUID `gorm:"column:id;primaryKey;type:uuid"`
	PurchaseOrderID uuid.UUID `gorm:"column:purchase_order_id;type:uuid"`
	ItemType        string    `gorm:"column:item_type"`
	ItemName        string    `gorm:"column:item_name"`
	Quantity        float64   `gorm:"column:quantity"`
	Unit            string    `gorm:"column:unit"`
	UnitPrice       float64   `gorm:"column:unit_price"`
	TotalPrice      float64   `gorm:"column:total_price"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

func (purchaseOrderItemGORM) TableName() string { return "purchase_order_items" }

type capitalRecordGORM struct {
	ID                    uuid.UUID  `gorm:"column:id;primaryKey;type:uuid"`
	Type                  string     `gorm:"column:type"`
	Amount                float64    `gorm:"column:amount"`
	Description           string     `gorm:"column:description"`
	RecordDate            time.Time  `gorm:"column:record_date"`
	LinkedTransactionID   *uuid.UUID `gorm:"column:linked_transaction_id;type:uuid"`
	Notes                 string     `gorm:"column:notes"`
	Founder               string     `gorm:"column:founder"`
	SourceCashAccountCode string     `gorm:"column:source_cash_account_code"`
	WalletID              *uuid.UUID `gorm:"column:wallet_id;type:uuid"`
	CreatedAt             time.Time  `gorm:"column:created_at"`
	UpdatedAt             time.Time  `gorm:"column:updated_at"`
}

func (capitalRecordGORM) TableName() string { return "capital_records" }

// ─── Repository Struct ────────────────────────────────────────────────────────

type FinanceRepository struct {
	db *gorm.DB
}

func NewFinanceRepository(db *gorm.DB) *FinanceRepository {
	return &FinanceRepository{db: db}
}

// ─── Mappers ──────────────────────────────────────────────────────────────────

func mapFinanceTxGORMToDomain(g *financeTransactionGORM) *finance.FinanceTransaction {
	qty := g.Quantity
	if qty <= 0 {
		qty = 1
	}
	tx := finance.ReconstructFinanceTransaction(
		g.ID,
		finance.TransactionType(g.Type),
		finance.TransactionCategory(g.Category),
		g.CashAccountID,
		g.Amount,
		qty,
		g.Description,
		g.TransactionDate,
		nullablePtrToString(g.ReferenceType),
		nullablePtrToString(g.ReferenceID),
		g.Notes,
		g.AttachmentURL,
		g.PurchasedBy,
		g.CreatedAt,
		g.UpdatedAt,
	)
	tx.SetWalletRouting(g.WalletID, g.ToWalletID, g.IsReimbursed, g.ReimbursedAt)
	return tx
}

func mapWalletGORMToDomain(g *financeWalletGORM) *finance.FinanceWallet {
	return &finance.FinanceWallet{
		ID:             g.ID,
		Code:           g.Code,
		Name:           g.Name,
		Type:           g.Type,
		OpeningBalance: g.OpeningBalance,
		OpeningDate:    g.OpeningDate,
		CurrentBalance: g.CurrentBalance,
		IsActive:       g.IsActive,
		CreatedAt:      g.CreatedAt,
		UpdatedAt:      g.UpdatedAt,
	}
}

func mapPurchaseOrderItemGORMToDomain(g *purchaseOrderItemGORM) finance.PurchaseOrderItem {
	return finance.ReconstructPurchaseOrderItem(
		g.ID, g.PurchaseOrderID,
		finance.PurchaseItemType(g.ItemType),
		g.ItemName, g.Quantity, g.Unit,
		g.UnitPrice, g.TotalPrice, g.CreatedAt,
	)
}

func mapPurchaseOrderGORMToDomain(g *purchaseOrderGORM) *finance.PurchaseOrder {
	items := make([]finance.PurchaseOrderItem, len(g.Items))
	for i, it := range g.Items {
		items[i] = mapPurchaseOrderItemGORMToDomain(&it)
	}
	return finance.ReconstructPurchaseOrder(
		g.ID, g.SupplierName, g.PurchaseDate,
		g.TotalAmount, g.Status, g.Notes,
		g.LinkedTransactionID, items,
		g.CreatedAt, g.UpdatedAt,
	)
}

func mapCapitalRecordGORMToDomain(g *capitalRecordGORM) *finance.CapitalRecord {
	cr := finance.ReconstructCapitalRecord(
		g.ID,
		finance.CapitalRecordType(g.Type),
		g.Amount,
		g.Description,
		g.RecordDate,
		g.LinkedTransactionID,
		g.Notes,
		g.CreatedAt,
		g.UpdatedAt,
	)
	cr.SetMetadata(g.Founder, g.SourceCashAccountCode, g.WalletID)
	return cr
}

// ─── FinanceTransaction Methods ───────────────────────────────────────────────

func (r *FinanceRepository) FindWalletIDByCode(ctx context.Context, code string) *uuid.UUID {
	var w financeWalletGORM
	if err := r.db.WithContext(ctx).Select("id").Where("code = ?", code).First(&w).Error; err == nil && w.ID != uuid.Nil {
		id := w.ID
		return &id
	}
	return nil
}

func (r *FinanceRepository) FindCashAccountIDByCode(ctx context.Context, code string) *uuid.UUID {
	var ca cashAccountGORM
	if err := r.db.WithContext(ctx).Select("id").Where("code = ?", code).First(&ca).Error; err == nil && ca.ID != uuid.Nil {
		id := ca.ID
		return &id
	}
	return nil
}

func (r *FinanceRepository) findWalletIDByCode(ctx context.Context, code string) *uuid.UUID {
	return r.FindWalletIDByCode(ctx, code)
}

func (r *FinanceRepository) CreateTransaction(ctx context.Context, t *finance.FinanceTransaction) error {
	qty := t.Quantity()
	if qty <= 0 {
		qty = 1
	}
	walletID := t.WalletID()
	if walletID == nil {
		if t.Type() == finance.TypeExpense && t.IsReimbursed() {
			walletID = r.findWalletIDByCode(ctx, "SEABANK")
		} else if t.Type() == finance.TypeIncome && (t.Category() == finance.CategorySalesManual || t.Category() == finance.CategoryOtherIncome) {
			walletID = r.findWalletIDByCode(ctx, "SEABANK")
		}
	}
	t.SetWalletRouting(walletID, t.ToWalletID(), t.IsReimbursed(), t.ReimbursedAt())

	g := financeTransactionGORM{
		ID:              t.ID(),
		Type:            string(t.Type()),
		Category:        string(t.Category()),
		CashAccountID:   t.CashAccountID(),
		WalletID:        walletID,
		ToWalletID:      t.ToWalletID(),
		IsReimbursed:    t.IsReimbursed(),
		ReimbursedAt:    t.ReimbursedAt(),
		Amount:          t.Amount(),
		Quantity:        qty,
		Description:     t.Description(),
		TransactionDate: t.TransactionDate(),
		ReferenceType:   stringToNullablePtr(t.ReferenceType()),
		ReferenceID:     stringToNullablePtr(t.ReferenceID()),
		Notes:           t.Notes(),
		AttachmentURL:   t.AttachmentURL(),
		PurchasedBy:     t.PurchasedBy(),
		CreatedAt:       t.CreatedAt(),
		UpdatedAt:       t.UpdatedAt(),
	}
	if err := r.db.WithContext(ctx).Create(&g).Error; err != nil {
		return err
	}
	_ = SyncCashAccountLedger(ctx, r.db)
	return nil
}

// CreateTransactionIfNotExists: idempotent insert — skip if reference already exists
func (r *FinanceRepository) CreateTransactionIfNotExists(ctx context.Context, t *finance.FinanceTransaction) error {
	qty := t.Quantity()
	if qty <= 0 {
		qty = 1
	}
	g := financeTransactionGORM{
		ID:              t.ID(),
		Type:            string(t.Type()),
		Category:        string(t.Category()),
		CashAccountID:   t.CashAccountID(),
		WalletID:        t.WalletID(),
		ToWalletID:      t.ToWalletID(),
		IsReimbursed:    t.IsReimbursed(),
		ReimbursedAt:    t.ReimbursedAt(),
		Amount:          t.Amount(),
		Quantity:        qty,
		Description:     t.Description(),
		TransactionDate: t.TransactionDate(),
		ReferenceType:   stringToNullablePtr(t.ReferenceType()),
		ReferenceID:     stringToNullablePtr(t.ReferenceID()),
		Notes:           t.Notes(),
		AttachmentURL:   t.AttachmentURL(),
		PurchasedBy:     t.PurchasedBy(),
		CreatedAt:       t.CreatedAt(),
		UpdatedAt:       t.UpdatedAt(),
	}

	var existing financeTransactionGORM
	err := r.db.WithContext(ctx).
		Where("reference_type = ? AND reference_id = ?", t.ReferenceType(), t.ReferenceID()).
		First(&existing).Error
	if err == nil {
		// Sudah ada, skip
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if err := r.db.WithContext(ctx).Create(&g).Error; err != nil {
		return err
	}
	_ = SyncCashAccountLedger(ctx, r.db)
	return nil
}

// UpsertShopeeEscrowTransaction creates or updates an escrow transaction with the exact settlement date
func (r *FinanceRepository) UpsertShopeeEscrowTransaction(ctx context.Context, t *finance.FinanceTransaction) error {
	var existing financeTransactionGORM
	err := r.db.WithContext(ctx).
		Where("reference_type = ? AND reference_id = ?", t.ReferenceType(), t.ReferenceID()).
		First(&existing).Error

	// Jika amount <= 0 (misal pesanan di-refund penuh): batalkan/hapus transaksi pencairan kas
	if t.Amount() <= 0 {
		if err == nil {
			if delErr := r.db.WithContext(ctx).Delete(&existing).Error; delErr != nil {
				return delErr
			}
			_ = SyncCashAccountLedger(ctx, r.db)
		}
		return nil
	}

	if err == nil {
		// Update transaction_date dan amount jika ada pembaruan tanggal pencairan
		updateFields := map[string]interface{}{
			"transaction_date": t.TransactionDate(),
			"amount":           t.Amount(),
			"updated_at":       time.Now(),
		}
		if t.Description() != "" {
			updateFields["description"] = t.Description()
		}
		if err := r.db.WithContext(ctx).Model(&existing).Updates(updateFields).Error; err != nil {
			return err
		}
		_ = SyncCashAccountLedger(ctx, r.db)
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	shopeeWalletID := r.findWalletIDByCode(ctx, "SHOPEE_WALLET")
	g := financeTransactionGORM{
		ID:              t.ID(),
		Type:            string(t.Type()),
		Category:        string(t.Category()),
		CashAccountID:   t.CashAccountID(),
		WalletID:        shopeeWalletID,
		IsReimbursed:    true,
		Amount:          t.Amount(),
		Description:     t.Description(),
		TransactionDate: t.TransactionDate(),
		ReferenceType:   stringToNullablePtr(t.ReferenceType()),
		ReferenceID:     stringToNullablePtr(t.ReferenceID()),
		Notes:           t.Notes(),
		CreatedAt:       t.CreatedAt(),
		UpdatedAt:       t.UpdatedAt(),
	}

	if err := r.db.WithContext(ctx).Create(&g).Error; err != nil {
		return err
	}
	_ = SyncCashAccountLedger(ctx, r.db)
	return nil
}

func (r *FinanceRepository) FindTransactionByID(ctx context.Context, id uuid.UUID) (*finance.FinanceTransaction, error) {
	var g financeTransactionGORM
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&g).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, finance.ErrTransactionNotFound
		}
		return nil, err
	}
	return mapFinanceTxGORMToDomain(&g), nil
}

func (r *FinanceRepository) FindTransactions(ctx context.Context, filter finance.TransactionFilter) ([]*finance.FinanceTransaction, error) {
	query := r.db.WithContext(ctx).Model(&financeTransactionGORM{})
	if filter.Type != "" {
		query = query.Where("type = ?", string(filter.Type))
	}
	if filter.Category != "" {
		query = query.Where("category = ?", string(filter.Category))
	}
	if filter.DateFrom != nil {
		query = query.Where("transaction_date >= ?", filter.DateFrom)
	}
	if filter.DateTo != nil {
		query = query.Where("transaction_date <= ?", filter.DateTo)
	}
	var list []financeTransactionGORM
	if err := query.Order("transaction_date DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	results := make([]*finance.FinanceTransaction, len(list))
	for i := range list {
		results[i] = mapFinanceTxGORMToDomain(&list[i])
	}
	return results, nil
}

func (r *FinanceRepository) DeleteTransaction(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txRecord financeTransactionGORM
		if err := tx.Where("id = ?", id).First(&txRecord).Error; err == nil {
			// Jika berasal dari modal usaha (CAPITAL_RECORD), hapus juga dari capital_records
			if txRecord.ReferenceType != nil && *txRecord.ReferenceType == "CAPITAL_RECORD" && txRecord.ReferenceID != nil && *txRecord.ReferenceID != "" {
				if crID, parseErr := uuid.Parse(*txRecord.ReferenceID); parseErr == nil {
					_ = tx.Where("id = ?", crID).Delete(&capitalRecordGORM{}).Error
				}
			}
		}

		if err := tx.Where("id = ?", id).Delete(&financeTransactionGORM{}).Error; err != nil {
			return err
		}
		_ = SyncCashAccountLedger(ctx, tx)
		return nil
	})
}

func (r *FinanceRepository) GetSummary(ctx context.Context, from, to time.Time) (*finance.FinanceSummary, error) {
	type row struct {
		Type     string  `gorm:"column:type"`
		Category string  `gorm:"column:category"`
		Total    float64 `gorm:"column:total"`
	}
	var rows []row
	err := r.db.WithContext(ctx).Raw(`
		SELECT type, category, COALESCE(SUM(amount), 0) AS total
		FROM finance_transactions
		WHERE transaction_date >= ? AND transaction_date <= ?
		GROUP BY type, category
	`, from, to).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	summary := &finance.FinanceSummary{
		ByCategory: make(map[finance.TransactionCategory]float64),
	}
	for _, rw := range rows {
		summary.ByCategory[finance.TransactionCategory(rw.Category)] += rw.Total
		switch finance.TransactionType(rw.Type) {
		case finance.TypeIncome:
			summary.TotalIncome += rw.Total
		case finance.TypeExpense:
			if rw.Category != string(finance.CategoryReimbursement) {
				summary.TotalExpense += rw.Total
			}
		case finance.TypeCapitalIn:
			summary.TotalCapitalIn += rw.Total
		}
	}
	// NetCashFlow = murni saldo kas perputaran uang operasional (total pemasukan - total pengeluaran).
	// Saldo kas perputaran dan saldo modal (capital) dicatat terpisah dan tidak digabung.
	summary.NetCashFlow = summary.TotalIncome - summary.TotalExpense
	return summary, nil
}

func (r *FinanceRepository) GetProfitLoss(ctx context.Context, from, to *time.Time, channel string) (*finance.ProfitLossReport, error) {
	ch := strings.ToUpper(strings.TrimSpace(channel))
	if ch == "" {
		ch = "ALL"
	}

	type revAgg struct {
		OrderCount            int64   `gorm:"column:order_count"`
		GrossSales            float64 `gorm:"column:gross_sales"`
		SettledNetPayout      float64 `gorm:"column:settled_net_payout"`
		CommissionFee         float64 `gorm:"column:commission_fee"`
		ServiceFee            float64 `gorm:"column:service_fee"`
		ShippingServiceFee    float64 `gorm:"column:shipping_service_fee"`
		OrderProcessingFee    float64 `gorm:"column:order_processing_fee"`
		TransactionFee        float64 `gorm:"column:transaction_fee"`
		SellerVoucherDiscount float64 `gorm:"column:seller_voucher_discount"`
		TaxPPh22              float64 `gorm:"column:tax_pph22"`
	}

	var rev revAgg
	revSQL := `
		SELECT
			COUNT(*) AS order_count,
			COALESCE(SUM(
				CASE
					WHEN o.channel = 'TOKOPEDIA' THEN o.gross_amount + COALESCE(m.seller_voucher_discount, 0)
					WHEN o.gross_amount > 0 THEN o.gross_amount
					ELSE (o.net_amount + o.channel_fee)
				END
			), 0) AS gross_sales,
			COALESCE(SUM(o.net_amount), 0) AS settled_net_payout,
			COALESCE(SUM(COALESCE(m.commission_fee, 0)), 0) AS commission_fee,
			COALESCE(SUM(COALESCE(m.service_fee, 0)), 0) AS service_fee,
			COALESCE(SUM(COALESCE(m.shipping_service_fee, 0)), 0) AS shipping_service_fee,
			COALESCE(SUM(COALESCE(m.seller_order_processing_fee, 0)), 0) AS order_processing_fee,
			COALESCE(SUM(COALESCE(m.seller_transaction_fee, 0)), 0) AS transaction_fee,
			COALESCE(SUM(COALESCE(m.seller_voucher_discount, 0)), 0) AS seller_voucher_discount,
			COALESCE(SUM(COALESCE(m.tax_amount, 0)), 0) AS tax_pph22
		FROM orders o
		LEFT JOIN order_marketplace_details m ON m.order_id = o.id
		WHERE o.payment_status = 'PAID'
		  AND o.status != 'CANCELLED'
		  AND (? = 'ALL' OR o.channel = ?)
		  AND (?::timestamptz IS NULL OR o.created_at >= ?)
		  AND (?::timestamptz IS NULL OR o.created_at <= ?)
	`
	if err := r.db.WithContext(ctx).Raw(revSQL, ch, ch, from, from, to, to).Scan(&rev).Error; err != nil {
		return nil, err
	}

	explicitFeesExclTax := rev.CommissionFee + rev.ServiceFee + rev.ShippingServiceFee +
		rev.OrderProcessingFee + rev.TransactionFee + rev.SellerVoucherDiscount
	totalGapBeforeTax := rev.GrossSales - rev.TaxPPh22 - rev.SettledNetPayout
	otherAdj := math.Round((totalGapBeforeTax-explicitFeesExclTax)*100) / 100
	if math.Abs(otherAdj) < 0.01 {
		otherAdj = 0
	}
	totalMarketplaceFees := explicitFeesExclTax + otherAdj
	netRevenue := rev.GrossSales - totalMarketplaceFees

	// 2. Accrual COGS dari order_allocations untuk pesanan cair pada periode tersebut
	type cogsRow struct {
		AccountCode string  `gorm:"column:account_code"`
		Total       float64 `gorm:"column:total"`
	}
	var cogsRows []cogsRow
	cogsSQL := `
		SELECT
			oa.account_code,
			COALESCE(SUM(oa.amount), 0) AS total
		FROM order_allocations oa
		JOIN orders o ON o.id = oa.order_id
		WHERE o.payment_status = 'PAID'
		  AND o.status != 'CANCELLED'
		  AND oa.account_code IN ('FILAMENT', 'EMERGENCY', 'COMPONENT', 'PACKAGING', 'ELECTRICITY', 'MAINTENANCE', 'DEPRECIATION')
		  AND (? = 'ALL' OR o.channel = ?)
		  AND (?::timestamptz IS NULL OR o.created_at >= ?)
		  AND (?::timestamptz IS NULL OR o.created_at <= ?)
		GROUP BY oa.account_code
	`
	if err := r.db.WithContext(ctx).Raw(cogsSQL, ch, ch, from, from, to, to).Scan(&cogsRows).Error; err != nil {
		return nil, err
	}

	report := &finance.ProfitLossReport{
		Channel:                  ch,
		OrderCount:               rev.OrderCount,
		GrossSales:               rev.GrossSales,
		CommissionFee:            rev.CommissionFee,
		ServiceFee:               rev.ServiceFee,
		ShippingServiceFee:       rev.ShippingServiceFee,
		OrderProcessingFee:       rev.OrderProcessingFee,
		TransactionFee:           rev.TransactionFee,
		SellerVoucherDiscount:    rev.SellerVoucherDiscount,
		OtherPlatformAdjustments: otherAdj,
		TotalMarketplaceFees:     totalMarketplaceFees,
		NetRevenue:               netRevenue,
		TaxPPh22:                 rev.TaxPPh22,
	}

	for _, cr := range cogsRows {
		switch cr.AccountCode {
		case "FILAMENT":
			report.CogsFilament = cr.Total
		case "EMERGENCY":
			report.CogsEmergency = cr.Total
		case "COMPONENT":
			report.CogsComponent = cr.Total
		case "PACKAGING":
			report.CogsPackaging = cr.Total
		case "ELECTRICITY":
			report.CogsElectricity = cr.Total
		case "MAINTENANCE":
			report.CogsMaintenance = cr.Total
		case "DEPRECIATION":
			report.CogsDepreciation = cr.Total
		}
		report.TotalCOGS += cr.Total
	}

	report.GrossProfit = report.NetRevenue - report.TotalCOGS
	if report.GrossSales > 0 {
		report.GrossMarginPercent = (report.GrossProfit / report.GrossSales) * 100.0
	}

	// 3. Beban Operasional Non-HPP (OPEX) & Arus Kas Non-OPEX (CAPEX, Profit Sharing)
	// Hanya dibebankan penuh saat channel == 'ALL' karena OPEX bersifat lintas saluran toko.
	if ch == "ALL" {
		type expRow struct {
			Category string  `gorm:"column:category"`
			Total    float64 `gorm:"column:total"`
		}
		var expRows []expRow
		expSQL := `
			SELECT
				category,
				COALESCE(SUM(amount), 0) AS total
			FROM finance_transactions
			WHERE type = 'EXPENSE'
			  AND (?::timestamptz IS NULL OR transaction_date >= ?)
			  AND (?::timestamptz IS NULL OR transaction_date <= ?)
			GROUP BY category
		`
		if err := r.db.WithContext(ctx).Raw(expSQL, from, from, to, to).Scan(&expRows).Error; err != nil {
			return nil, err
		}

		for _, er := range expRows {
			switch finance.TransactionCategory(er.Category) {
			case finance.CategoryMarketing:
				report.OpexMarketing += er.Total
			case finance.CategoryWorkshopSupplies:
				report.OpexWorkshopSupplies += er.Total
			case finance.CategoryInternet:
				report.OpexInternet += er.Total
			case finance.CategoryRent:
				report.OpexRent += er.Total
			case finance.CategoryShipping:
				report.OpexShipping += er.Total
			case finance.CategoryOtherExpense:
				report.OpexOther += er.Total
			case finance.CategoryCapexEquipment, finance.CategoryMachinePurchase:
				report.CapexEquipment += er.Total
			case finance.CategoryProfitSharing:
				report.ProfitSharing += er.Total
			}
		}

		report.TotalOPEX = report.OpexMarketing + report.OpexWorkshopSupplies +
			report.OpexInternet + report.OpexRent + report.OpexShipping + report.OpexOther
	} else {
		report.OpexSharedExcluded = true
	}

	report.NetOperatingProfit = report.GrossProfit - report.TotalOPEX - report.TaxPPh22
	if report.GrossSales > 0 {
		report.NetMarginPercent = (report.NetOperatingProfit / report.GrossSales) * 100.0
	}
	report.NetCashRetained = report.NetOperatingProfit - report.CapexEquipment - report.ProfitSharing

	return report, nil
}

// ─── PurchaseOrder Methods ────────────────────────────────────────────────────

func (r *FinanceRepository) CreatePurchaseOrder(ctx context.Context, po *finance.PurchaseOrder) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		g := purchaseOrderGORM{
			ID:                  po.ID(),
			SupplierName:        po.SupplierName(),
			PurchaseDate:        po.PurchaseDate(),
			TotalAmount:         po.TotalAmount(),
			Status:              po.Status(),
			Notes:               po.Notes(),
			LinkedTransactionID: po.LinkedTransactionID(),
			CreatedAt:           po.CreatedAt(),
			UpdatedAt:           po.UpdatedAt(),
		}
		if err := tx.Create(&g).Error; err != nil {
			return err
		}
		for _, item := range po.Items() {
			ig := purchaseOrderItemGORM{
				ID:              item.ID(),
				PurchaseOrderID: po.ID(),
				ItemType:        string(item.ItemType()),
				ItemName:        item.ItemName(),
				Quantity:        item.Quantity(),
				Unit:            item.Unit(),
				UnitPrice:       item.UnitPrice(),
				TotalPrice:      item.TotalPrice(),
				CreatedAt:       item.CreatedAt(),
			}
			if err := tx.Create(&ig).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *FinanceRepository) FindPurchaseOrderByID(ctx context.Context, id uuid.UUID) (*finance.PurchaseOrder, error) {
	var g purchaseOrderGORM
	err := r.db.WithContext(ctx).Preload("Items").Where("id = ?", id).First(&g).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, finance.ErrPurchaseOrderNotFound
		}
		return nil, err
	}
	return mapPurchaseOrderGORMToDomain(&g), nil
}

func (r *FinanceRepository) FindPurchaseOrders(ctx context.Context) ([]*finance.PurchaseOrder, error) {
	var list []purchaseOrderGORM
	if err := r.db.WithContext(ctx).Preload("Items").Order("purchase_date DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	results := make([]*finance.PurchaseOrder, len(list))
	for i := range list {
		results[i] = mapPurchaseOrderGORMToDomain(&list[i])
	}
	return results, nil
}

func (r *FinanceRepository) UpdatePurchaseOrderTransaction(ctx context.Context, poID, txID uuid.UUID) error {
	return r.db.WithContext(ctx).Model(&purchaseOrderGORM{}).
		Where("id = ?", poID).
		Updates(map[string]interface{}{
			"linked_transaction_id": txID,
			"updated_at":            time.Now(),
		}).Error
}

func (r *FinanceRepository) DeletePurchaseOrder(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Delete linked transaction in finance_transactions
		var po purchaseOrderGORM
		if err := tx.Where("id = ?", id).First(&po).Error; err == nil {
			if po.LinkedTransactionID != nil {
				_ = tx.Where("id = ?", *po.LinkedTransactionID).Delete(&financeTransactionGORM{}).Error
			}
		}
		_ = tx.Where("reference_type = 'PURCHASE_ORDER' AND reference_id = ?", id.String()).Delete(&financeTransactionGORM{}).Error

		// 2. Delete purchase_order_items
		_ = tx.Where("purchase_order_id = ?", id).Delete(&purchaseOrderItemGORM{}).Error

		// 3. Delete purchase_order
		return tx.Where("id = ?", id).Delete(&purchaseOrderGORM{}).Error
	})
}

// ─── CapitalRecord Methods ────────────────────────────────────────────────────

func (r *FinanceRepository) CreateCapitalRecord(ctx context.Context, cr *finance.CapitalRecord) error {
	g := capitalRecordGORM{
		ID:                    cr.ID(),
		Type:                  string(cr.RecordType()),
		Amount:                cr.Amount(),
		Description:           cr.Description(),
		RecordDate:            cr.RecordDate(),
		LinkedTransactionID:   cr.LinkedTransactionID(),
		Notes:                 cr.Notes(),
		Founder:               cr.Founder(),
		SourceCashAccountCode: cr.SourceCashAccountCode(),
		WalletID:              cr.WalletID(),
		CreatedAt:             cr.CreatedAt(),
		UpdatedAt:             cr.UpdatedAt(),
	}
	return r.db.WithContext(ctx).Create(&g).Error
}

func (r *FinanceRepository) FindCapitalRecordByID(ctx context.Context, id uuid.UUID) (*finance.CapitalRecord, error) {
	var g capitalRecordGORM
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&g).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, finance.ErrCapitalRecordNotFound
		}
		return nil, err
	}
	return mapCapitalRecordGORMToDomain(&g), nil
}

func (r *FinanceRepository) FindCapitalRecords(ctx context.Context) ([]*finance.CapitalRecord, error) {
	records, _, err := r.FindCapitalRecordsFiltered(ctx, finance.CapitalFilter{})
	return records, err
}

func (r *FinanceRepository) FindCapitalRecordsFiltered(ctx context.Context, filter finance.CapitalFilter) ([]*finance.CapitalRecord, int64, error) {
	q := r.db.WithContext(ctx).Model(&capitalRecordGORM{})

	if filter.Type != "" {
		q = q.Where("type = ?", string(filter.Type))
	}
	if filter.Search != "" {
		pattern := "%" + filter.Search + "%"
		q = q.Where("description ILIKE ? OR notes ILIKE ?", pattern, pattern)
	}
	if filter.DateFrom != nil {
		q = q.Where("record_date >= ?", *filter.DateFrom)
	}
	if filter.DateTo != nil {
		q = q.Where("record_date <= ?", *filter.DateTo)
	}

	var totalCount int64
	if err := q.Count(&totalCount).Error; err != nil {
		return nil, 0, err
	}

	// Default sort by date descending, then created_at descending
	q = q.Order("record_date DESC, created_at DESC")

	if filter.Limit > 0 {
		q = q.Limit(filter.Limit)
	}
	if filter.Page > 1 && filter.Limit > 0 {
		offset := (filter.Page - 1) * filter.Limit
		q = q.Offset(offset)
	}

	var list []capitalRecordGORM
	if err := q.Find(&list).Error; err != nil {
		return nil, 0, err
	}

	results := make([]*finance.CapitalRecord, len(list))
	for i := range list {
		results[i] = mapCapitalRecordGORMToDomain(&list[i])
	}
	return results, totalCount, nil
}

func (r *FinanceRepository) UpdateCapitalRecord(ctx context.Context, cr *finance.CapitalRecord) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Update capital_records
		updates := map[string]interface{}{
			"type":                     string(cr.RecordType()),
			"amount":                   cr.Amount(),
			"description":              cr.Description(),
			"record_date":              cr.RecordDate(),
			"notes":                    cr.Notes(),
			"founder":                  cr.Founder(),
			"source_cash_account_code": cr.SourceCashAccountCode(),
			"wallet_id":                cr.WalletID(),
			"updated_at":               time.Now(),
		}
		if err := tx.Model(&capitalRecordGORM{}).Where("id = ?", cr.ID()).Updates(updates).Error; err != nil {
			return err
		}

		// 2. Tentukan tipe & kategori transaksi keuangan yang sinkron
		txType := string(finance.TypeCapitalIn)
		category := string(finance.CategoryAdditionalCapital)
		var cashAccountID *uuid.UUID
		walletID := cr.WalletID()

		switch cr.RecordType() {
		case finance.CapitalInitial:
			category = string(finance.CategoryInitialCapital)
		case finance.CapitalReinvest:
			txType = string(finance.TypeExpense)
			category = string(finance.CategoryCapitalReinvest)
			code := cr.SourceCashAccountCode()
			if code == "" {
				code = "NET_PROFIT"
			}
			cashAccountID = r.FindCashAccountIDByCode(ctx, code)
		case finance.CapitalOut:
			txType = string(finance.TypeCapitalOut)
			category = string(finance.CategoryCapitalOut)
		}

		// 3. Update transaksi keuangan terkait di finance_transactions agar kas & buku besar selalu akurat
		txUpdates := map[string]interface{}{
			"type":             txType,
			"category":         category,
			"cash_account_id":  cashAccountID,
			"wallet_id":        walletID,
			"amount":           cr.Amount(),
			"description":      cr.Description(),
			"transaction_date": cr.RecordDate(),
			"notes":            cr.Notes(),
			"updated_at":       time.Now(),
		}
		_ = tx.Model(&financeTransactionGORM{}).
			Where("reference_type = 'CAPITAL_RECORD' AND reference_id = ?", cr.ID().String()).
			Updates(txUpdates).Error

		_ = SyncCashAccountLedger(ctx, tx)
		return nil
	})
}

func (r *FinanceRepository) DeleteCapitalRecord(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Hapus transaksi terkait di finance_transactions jika ada
		_ = tx.Where("reference_type = 'CAPITAL_RECORD' AND reference_id = ?", id.String()).Delete(&financeTransactionGORM{}).Error

		// 2. Hapus dari capital_records
		if err := tx.Where("id = ?", id).Delete(&capitalRecordGORM{}).Error; err != nil {
			return err
		}
		_ = SyncCashAccountLedger(ctx, tx)
		return nil
	})
}

func (r *FinanceRepository) GetTotalCapital(ctx context.Context) (float64, error) {
	var total float64
	err := r.db.WithContext(ctx).
		Raw(`
			SELECT
				COALESCE(SUM(CASE WHEN type IN ('INITIAL', 'ADDITION', 'REINVEST') THEN amount ELSE 0 END), 0)
				- COALESCE(SUM(CASE WHEN type = 'CAPITAL_OUT' THEN amount ELSE 0 END), 0)
			FROM capital_records
		`).
		Scan(&total).Error
	return total, err
}

func (r *FinanceRepository) GetCapitalSummary(ctx context.Context) (*finance.CapitalSummary, error) {
	type summaryResult struct {
		InitialCapital    float64 `gorm:"column:initial_capital"`
		AdditionalCapital float64 `gorm:"column:additional_capital"`
		ReinvestCapital   float64 `gorm:"column:reinvest_capital"`
		CapitalOut        float64 `gorm:"column:capital_out"`
		TotalCount        int64   `gorm:"column:total_count"`
	}
	var res summaryResult
	query := `
		SELECT 
			COALESCE(SUM(CASE WHEN type = 'INITIAL' THEN amount ELSE 0 END), 0) AS initial_capital,
			COALESCE(SUM(CASE WHEN type = 'ADDITION' THEN amount ELSE 0 END), 0) AS additional_capital,
			COALESCE(SUM(CASE WHEN type = 'REINVEST' THEN amount ELSE 0 END), 0) AS reinvest_capital,
			COALESCE(SUM(CASE WHEN type = 'CAPITAL_OUT' THEN amount ELSE 0 END), 0) AS capital_out,
			COUNT(*) AS total_count
		FROM capital_records
	`
	if err := r.db.WithContext(ctx).Raw(query).Scan(&res).Error; err != nil {
		return nil, err
	}

	type founderRow struct {
		Founder string  `gorm:"column:founder"`
		Total   float64 `gorm:"column:total"`
	}
	var founderRows []founderRow
	_ = r.db.WithContext(ctx).Raw(`
		SELECT
			COALESCE(NULLIF(UPPER(TRIM(founder)), ''), 'BERSAMA') AS founder,
			COALESCE(SUM(CASE WHEN type IN ('INITIAL', 'ADDITION', 'REINVEST') THEN amount ELSE -amount END), 0) AS total
		FROM capital_records
		GROUP BY COALESCE(NULLIF(UPPER(TRIM(founder)), ''), 'BERSAMA')
	`).Scan(&founderRows).Error

	byFounder := make(map[string]float64)
	for _, fr := range founderRows {
		byFounder[fr.Founder] = fr.Total
	}

	totalInflow := res.InitialCapital + res.AdditionalCapital + res.ReinvestCapital
	totalOutflow := res.CapitalOut
	return &finance.CapitalSummary{
		TotalCapital:      totalInflow - totalOutflow,
		TotalInflow:       totalInflow,
		TotalOutflow:      totalOutflow,
		InitialCapital:    res.InitialCapital,
		AdditionalCapital: res.AdditionalCapital,
		ReinvestCapital:   res.ReinvestCapital,
		CapitalOut:        res.CapitalOut,
		ByFounder:         byFounder,
		TotalCount:        res.TotalCount,
	}, nil
}

// ─── CashAccount Methods ─────────────────────────────────────────────────────────

func (r *FinanceRepository) ListCashAccounts(ctx context.Context) ([]*finance.CashAccount, error) {
	var list []cashAccountGORM
	err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Order("name ASC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	results := make([]*finance.CashAccount, len(list))
	for i, g := range list {
		results[i] = finance.ReconstructCashAccount(
			g.ID, g.Name, g.Code, g.Description, g.Color,
			g.AllocatedAmount, g.SpentAmount, g.CurrentBalance,
			g.IsActive, g.CreatedAt, g.UpdatedAt,
		)
	}
	return results, nil
}

func (r *FinanceRepository) SyncRunningBalances(ctx context.Context) error {
	return SyncCashAccountLedger(ctx, r.db)
}

// ─── Wallets & Reimbursement Methods (Dompet & Rekening) ──────────────────────

func (r *FinanceRepository) GetWalletsOverview(ctx context.Context) (*finance.WalletsOverview, error) {
	_ = SyncCashAccountLedger(ctx, r.db)

	var walletRows []financeWalletGORM
	err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Order("CASE code WHEN 'SEABANK' THEN 1 WHEN 'SHOPEE_WALLET' THEN 2 WHEN 'TOKOPEDIA_WALLET' THEN 3 ELSE 4 END, name ASC").
		Find(&walletRows).Error
	if err != nil {
		return nil, err
	}

	wallets := make([]*finance.FinanceWallet, len(walletRows))
	var totalRealCash float64
	for i := range walletRows {
		wallets[i] = mapWalletGORMToDomain(&walletRows[i])
		totalRealCash += walletRows[i].CurrentBalance
	}

	var pendingRows []financeTransactionGORM
	if err := r.db.WithContext(ctx).
		Where("type = 'EXPENSE' AND is_reimbursed = false").
		Order("transaction_date DESC, created_at DESC").
		Find(&pendingRows).Error; err != nil {
		return nil, err
	}

	pendingTxs := make([]*finance.FinanceTransaction, len(pendingRows))
	pendingByPerson := make(map[string]float64)
	var totalPending float64
	for i := range pendingRows {
		pendingTxs[i] = mapFinanceTxGORMToDomain(&pendingRows[i])
		totalPending += pendingRows[i].Amount
		person := strings.ToUpper(strings.TrimSpace(pendingRows[i].PurchasedBy))
		if person == "" {
			person = "LAINNYA"
		}
		pendingByPerson[person] += pendingRows[i].Amount
	}

	var recentRows []financeTransactionGORM
	_ = r.db.WithContext(ctx).
		Where("type = 'TRANSFER' OR (type = 'EXPENSE' AND reimbursed_at IS NOT NULL)").
		Order("COALESCE(reimbursed_at, transaction_date) DESC").
		Limit(25).
		Find(&recentRows).Error

	recentTxs := make([]*finance.FinanceTransaction, len(recentRows))
	for i := range recentRows {
		recentTxs[i] = mapFinanceTxGORMToDomain(&recentRows[i])
	}

	return &finance.WalletsOverview{
		Wallets:                   wallets,
		TotalRealCash:             totalRealCash,
		TotalPendingReimbursement: totalPending,
		PendingByPerson:           pendingByPerson,
		PendingTransactions:       pendingTxs,
		RecentWalletMutations:     recentTxs,
	}, nil
}

func (r *FinanceRepository) WithdrawToBank(
	ctx context.Context,
	fromWalletID uuid.UUID,
	amount float64,
	txDate time.Time,
	notes string,
) (*finance.FinanceTransaction, error) {
	if amount <= 0 {
		return nil, finance.ErrAmountMustBePositive
	}

	var createdTx *finance.FinanceTransaction
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_ = SyncCashAccountLedger(ctx, tx)

		var fromWallet financeWalletGORM
		if err := tx.Where("id = ?", fromWalletID).First(&fromWallet).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return finance.ErrWalletNotFound
			}
			return err
		}
		if fromWallet.Type != "MARKETPLACE" {
			return finance.ErrInvalidWithdrawalSource
		}
		if amount > fromWallet.CurrentBalance+1 {
			return finance.ErrInsufficientWalletBalance
		}

		var seabank financeWalletGORM
		if err := tx.Where("code = 'SEABANK'").First(&seabank).Error; err != nil {
			return finance.ErrWalletNotFound
		}

		now := time.Now()
		refType := "WALLET_WITHDRAWAL"
		g := financeTransactionGORM{
			ID:              uuid.New(),
			Type:            string(finance.TypeTransfer),
			Category:        string(finance.CategoryWalletWithdrawal),
			WalletID:        &fromWallet.ID,
			ToWalletID:      &seabank.ID,
			IsReimbursed:    true,
			Amount:          amount,
			Quantity:        1,
			Description:     "Penarikan Dana " + fromWallet.Name + " ke " + seabank.Name,
			TransactionDate: txDate,
			ReferenceType:   &refType,
			Notes:           notes,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := tx.Create(&g).Error; err != nil {
			return err
		}
		if err := SyncCashAccountLedger(ctx, tx); err != nil {
			return err
		}
		createdTx = mapFinanceTxGORMToDomain(&g)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return createdTx, nil
}

func (r *FinanceRepository) ReconcileWallet(
	ctx context.Context,
	walletID uuid.UUID,
	actualBalance float64,
	notes string,
) (*finance.FinanceWallet, error) {
	var updatedWallet *finance.FinanceWallet
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_ = SyncCashAccountLedger(ctx, tx)

		var w financeWalletGORM
		if err := tx.Where("id = ?", walletID).First(&w).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return finance.ErrWalletNotFound
			}
			return err
		}

		diff := math.Round((actualBalance-w.CurrentBalance)*100) / 100
		if math.Abs(diff) >= 0.01 {
			now := time.Now()
			refType := "WALLET_ADJUSTMENT"
			noteText := strings.TrimSpace(notes)
			if noteText == "" {
				noteText = "Penyesuaian rekonsiliasi saldo aktual"
			}

			var fromID, toID *uuid.UUID
			desc := "Rekonsiliasi Saldo (+): " + w.Name
			absAmount := diff
			if diff > 0 {
				id := w.ID
				toID = &id
			} else {
				id := w.ID
				fromID = &id
				absAmount = -diff
				desc = "Rekonsiliasi Saldo (-): " + w.Name
			}

			g := financeTransactionGORM{
				ID:              uuid.New(),
				Type:            string(finance.TypeTransfer),
				Category:        string(finance.CategoryWalletAdjustment),
				WalletID:        fromID,
				ToWalletID:      toID,
				IsReimbursed:    true,
				Amount:          absAmount,
				Quantity:        1,
				Description:     desc,
				TransactionDate: now,
				ReferenceType:   &refType,
				Notes:           noteText,
				CreatedAt:       now,
				UpdatedAt:       now,
			}
			if err := tx.Create(&g).Error; err != nil {
				return err
			}
			if err := SyncCashAccountLedger(ctx, tx); err != nil {
				return err
			}
			if err := tx.Where("id = ?", walletID).First(&w).Error; err != nil {
				return err
			}
		}

		updatedWallet = mapWalletGORMToDomain(&w)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updatedWallet, nil
}

func (r *FinanceRepository) PayReimbursements(
	ctx context.Context,
	transactionIDs []uuid.UUID,
	purchasedBy string,
) (int, float64, error) {
	var paidCount int
	var totalPaid float64

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var seabank financeWalletGORM
		if err := tx.Where("code = 'SEABANK'").First(&seabank).Error; err != nil {
			return finance.ErrWalletNotFound
		}

		q := tx.Model(&financeTransactionGORM{}).Where("type = 'EXPENSE' AND is_reimbursed = false")
		if len(transactionIDs) > 0 {
			q = q.Where("id IN ?", transactionIDs)
		} else if strings.TrimSpace(purchasedBy) != "" && strings.ToUpper(strings.TrimSpace(purchasedBy)) != "ALL" {
			q = q.Where("UPPER(TRIM(purchased_by)) = UPPER(TRIM(?))", purchasedBy)
		}

		var matching []financeTransactionGORM
		if err := q.Find(&matching).Error; err != nil {
			return err
		}
		if len(matching) == 0 {
			return nil
		}

		ids := make([]uuid.UUID, len(matching))
		for i, row := range matching {
			ids[i] = row.ID
			totalPaid += row.Amount
		}
		paidCount = len(matching)

		now := time.Now()
		if err := tx.Model(&financeTransactionGORM{}).
			Where("id IN ?", ids).
			Updates(map[string]interface{}{
				"is_reimbursed": true,
				"reimbursed_at": now,
				"wallet_id":     seabank.ID,
				"updated_at":    now,
			}).Error; err != nil {
			return err
		}

		return SyncCashAccountLedger(ctx, tx)
	})

	return paidCount, totalPaid, err
}
