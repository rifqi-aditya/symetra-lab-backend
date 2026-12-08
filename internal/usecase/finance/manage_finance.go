package finance

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"symetra-lab-backend-v2/internal/domain/finance"
	"symetra-lab-backend-v2/internal/domain/order"
)

// ─── Finance Transaction Use Cases ───────────────────────────────────────────

type CreateTransactionInput struct {
	Type            finance.TransactionType
	Category        finance.TransactionCategory
	CashAccountID   *uuid.UUID // nullable — pos kas yang digunakan
	WalletID        *uuid.UUID // nullable — dompet/rekening sumber atau tujuan
	IsReimbursed    *bool      // nil => auto-infer dari PurchasedBy / PaymentSource
	PaymentSource   string     // "SEABANK" | "PERSONAL"
	Amount          float64
	Quantity        float64
	Description     string
	TransactionDate time.Time
	ReferenceType   string
	ReferenceID     string
	Notes           string
	AttachmentURL   string
	PurchasedBy     string
}

type ListTransactionsUseCase struct {
	repo finance.Repository
}

func NewListTransactionsUseCase(repo finance.Repository) *ListTransactionsUseCase {
	return &ListTransactionsUseCase{repo: repo}
}

func (uc *ListTransactionsUseCase) Execute(ctx context.Context, filter finance.TransactionFilter) ([]*finance.FinanceTransaction, error) {
	return uc.repo.FindTransactions(ctx, filter)
}

type CreateTransactionUseCase struct {
	repo finance.Repository
}

func NewCreateTransactionUseCase(repo finance.Repository) *CreateTransactionUseCase {
	return &CreateTransactionUseCase{repo: repo}
}

func (uc *CreateTransactionUseCase) Execute(ctx context.Context, input CreateTransactionInput) (*finance.FinanceTransaction, error) {
	qty := input.Quantity
	if qty <= 0 {
		qty = 1
	}
	tx, err := finance.NewFinanceTransaction(
		input.Type,
		input.Category,
		input.CashAccountID,
		input.Amount,
		qty,
		input.Description,
		input.TransactionDate,
		input.ReferenceType,
		input.ReferenceID,
		input.Notes,
		input.AttachmentURL,
	)
	if err != nil {
		return nil, err
	}
	if input.PurchasedBy != "" {
		tx.SetPurchasedBy(input.PurchasedBy)
	}

	isReimbursed := true
	walletID := input.WalletID
	if input.Type == finance.TypeExpense {
		src := strings.ToUpper(strings.TrimSpace(input.PaymentSource))
		pic := strings.ToUpper(strings.TrimSpace(input.PurchasedBy))
		if input.IsReimbursed != nil {
			isReimbursed = *input.IsReimbursed
		} else if src == "PERSONAL" {
			isReimbursed = false
		} else if src == "" && walletID == nil && (pic == "RIFQI" || pic == "AURA") {
			// Default aturan bisnis Symetra Lab: pembelian oleh RIFQI/AURA memakai talangan pribadi dulu
			isReimbursed = false
		}
		if !isReimbursed {
			walletID = nil
		}
	}
	tx.SetWalletRouting(walletID, nil, isReimbursed, nil)

	if err := uc.repo.CreateTransaction(ctx, tx); err != nil {
		return nil, err
	}
	return tx, nil
}

type DeleteTransactionUseCase struct {
	repo finance.Repository
}

func NewDeleteTransactionUseCase(repo finance.Repository) *DeleteTransactionUseCase {
	return &DeleteTransactionUseCase{repo: repo}
}

func (uc *DeleteTransactionUseCase) Execute(ctx context.Context, id uuid.UUID) error {
	return uc.repo.DeleteTransaction(ctx, id)
}

type GetSummaryUseCase struct {
	repo finance.Repository
}

func NewGetSummaryUseCase(repo finance.Repository) *GetSummaryUseCase {
	return &GetSummaryUseCase{repo: repo}
}

func (uc *GetSummaryUseCase) Execute(ctx context.Context, from, to time.Time) (*finance.FinanceSummary, error) {
	return uc.repo.GetSummary(ctx, from, to)
}

type GetProfitLossUseCase struct {
	repo finance.Repository
}

func NewGetProfitLossUseCase(repo finance.Repository) *GetProfitLossUseCase {
	return &GetProfitLossUseCase{repo: repo}
}

func (uc *GetProfitLossUseCase) Execute(ctx context.Context, from, to *time.Time, channel string) (*finance.ProfitLossReport, error) {
	return uc.repo.GetProfitLoss(ctx, from, to, channel)
}

// ─── Purchase Order Use Cases ─────────────────────────────────────────────────

type CreatePurchaseOrderItemInput struct {
	ItemType  finance.PurchaseItemType
	ItemName  string
	Quantity  float64
	Unit      string
	UnitPrice float64
}

type CreatePurchaseOrderInput struct {
	SupplierName string
	PurchaseDate time.Time
	Notes        string
	Items        []CreatePurchaseOrderItemInput
}

type CreatePurchaseOrderUseCase struct {
	repo finance.Repository
}

func NewCreatePurchaseOrderUseCase(repo finance.Repository) *CreatePurchaseOrderUseCase {
	return &CreatePurchaseOrderUseCase{repo: repo}
}

// Execute: Buat purchase order DAN otomatis buat finance_transaction EXPENSE yang ter-link
func (uc *CreatePurchaseOrderUseCase) Execute(ctx context.Context, input CreatePurchaseOrderInput) (*finance.PurchaseOrder, error) {
	items := make([]finance.PurchaseOrderItem, len(input.Items))
	for i, it := range input.Items {
		items[i] = finance.NewPurchaseOrderItem(
			it.ItemType,
			it.ItemName,
			it.Quantity,
			it.Unit,
			it.UnitPrice,
		)
	}

	po, err := finance.NewPurchaseOrder(input.SupplierName, input.PurchaseDate, input.Notes, items)
	if err != nil {
		return nil, err
	}

	// 1. Simpan purchase order dulu
	if err := uc.repo.CreatePurchaseOrder(ctx, po); err != nil {
		return nil, err
	}

	// 2. Tentukan kategori expense berdasarkan jenis item pertama / mayoritas
	category := finance.CategoryOtherExpense
	if len(input.Items) > 0 {
		switch input.Items[0].ItemType {
		case finance.PurchaseItemFilament:
			category = finance.CategoryFilament
		case finance.PurchaseItemHardware:
			category = finance.CategoryHardware
		case finance.PurchaseItemPackaging:
			category = finance.CategoryPackaging
		}
	}

	// 3. Otomatis buat finance_transaction EXPENSE yang ter-link ke PO ini
	var totalQty float64
	for _, it := range input.Items {
		totalQty += it.Quantity
	}
	if totalQty <= 0 {
		totalQty = 1
	}
	tx, err := finance.NewFinanceTransaction(
		finance.TypeExpense,
		category,
		nil,
		po.TotalAmount(),
		totalQty,
		"Pembelian dari "+input.SupplierName,
		input.PurchaseDate,
		"PURCHASE_ORDER",
		po.ID().String(),
		input.Notes,
		"",
	)
	if err != nil {
		return nil, err
	}
	if err := uc.repo.CreateTransaction(ctx, tx); err != nil {
		return nil, err
	}

	// 4. Update link di purchase order
	if err := uc.repo.UpdatePurchaseOrderTransaction(ctx, po.ID(), tx.ID()); err != nil {
		return nil, err
	}

	po.SetLinkedTransaction(tx.ID())
	return po, nil
}

type ListPurchaseOrdersUseCase struct {
	repo finance.Repository
}

func NewListPurchaseOrdersUseCase(repo finance.Repository) *ListPurchaseOrdersUseCase {
	return &ListPurchaseOrdersUseCase{repo: repo}
}

func (uc *ListPurchaseOrdersUseCase) Execute(ctx context.Context) ([]*finance.PurchaseOrder, error) {
	return uc.repo.FindPurchaseOrders(ctx)
}

type GetPurchaseOrderUseCase struct {
	repo finance.Repository
}

func NewGetPurchaseOrderUseCase(repo finance.Repository) *GetPurchaseOrderUseCase {
	return &GetPurchaseOrderUseCase{repo: repo}
}

func (uc *GetPurchaseOrderUseCase) Execute(ctx context.Context, id uuid.UUID) (*finance.PurchaseOrder, error) {
	return uc.repo.FindPurchaseOrderByID(ctx, id)
}

type DeletePurchaseOrderUseCase struct {
	repo finance.Repository
}

func NewDeletePurchaseOrderUseCase(repo finance.Repository) *DeletePurchaseOrderUseCase {
	return &DeletePurchaseOrderUseCase{repo: repo}
}

func (uc *DeletePurchaseOrderUseCase) Execute(ctx context.Context, id uuid.UUID) error {
	return uc.repo.DeletePurchaseOrder(ctx, id)
}

// ─── Capital Record Use Cases ─────────────────────────────────────────────────

type CreateCapitalRecordInput struct {
	Type                  finance.CapitalRecordType
	Amount                float64
	Description           string
	RecordDate            time.Time
	Notes                 string
	Founder               string
	SourceCashAccountCode string
	AffectSeaBank         bool
}

type CreateCapitalRecordUseCase struct {
	repo finance.Repository
}

func NewCreateCapitalRecordUseCase(repo finance.Repository) *CreateCapitalRecordUseCase {
	return &CreateCapitalRecordUseCase{repo: repo}
}

// Execute: Buat capital record DAN otomatis buat finance_transaction yang sinkron (CAPITAL_IN / REINVEST / CAPITAL_OUT)
func (uc *CreateCapitalRecordUseCase) Execute(ctx context.Context, input CreateCapitalRecordInput) (*finance.CapitalRecord, error) {
	cr, err := finance.NewCapitalRecord(input.Type, input.Amount, input.Description, input.RecordDate, input.Notes)
	if err != nil {
		return nil, err
	}

	founder := strings.ToUpper(strings.TrimSpace(input.Founder))
	sourceCode := strings.ToUpper(strings.TrimSpace(input.SourceCashAccountCode))
	if input.Type == finance.CapitalReinvest {
		if founder == "" {
			founder = "TOKO"
		}
		if sourceCode == "" {
			sourceCode = "NET_PROFIT"
		}
	} else if founder == "" {
		founder = "BERSAMA"
	}

	var walletID *uuid.UUID
	if input.AffectSeaBank {
		walletID = uc.repo.FindWalletIDByCode(ctx, "SEABANK")
	}

	cr.SetMetadata(founder, sourceCode, walletID)

	// 1. Simpan capital record
	if err := uc.repo.CreateCapitalRecord(ctx, cr); err != nil {
		return nil, err
	}

	// 2. Tentukan tipe, kategori & pos kas untuk finance_transactions
	txType := finance.TypeCapitalIn
	category := finance.CategoryAdditionalCapital
	var cashAccountID *uuid.UUID

	switch input.Type {
	case finance.CapitalInitial:
		category = finance.CategoryInitialCapital
	case finance.CapitalReinvest:
		txType = finance.TypeExpense
		category = finance.CategoryCapitalReinvest
		cashAccountID = uc.repo.FindCashAccountIDByCode(ctx, sourceCode)
	case finance.CapitalOut:
		txType = finance.TypeCapitalOut
		category = finance.CategoryCapitalOut
	}

	// 3. Otomatis buat finance_transaction yang ter-link
	tx, err := finance.NewFinanceTransaction(
		txType,
		category,
		cashAccountID,
		input.Amount,
		1,
		input.Description,
		input.RecordDate,
		"CAPITAL_RECORD",
		cr.ID().String(),
		input.Notes,
		"",
	)
	if err != nil {
		return nil, err
	}
	tx.SetWalletRouting(walletID, nil, true, nil)

	if err := uc.repo.CreateTransaction(ctx, tx); err != nil {
		return nil, err
	}

	cr.SetLinkedTransaction(tx.ID())
	return cr, nil
}

type ListCapitalRecordsUseCase struct {
	repo finance.Repository
}

func NewListCapitalRecordsUseCase(repo finance.Repository) *ListCapitalRecordsUseCase {
	return &ListCapitalRecordsUseCase{repo: repo}
}

func (uc *ListCapitalRecordsUseCase) Execute(ctx context.Context) ([]*finance.CapitalRecord, error) {
	return uc.repo.FindCapitalRecords(ctx)
}

func (uc *ListCapitalRecordsUseCase) ExecuteFiltered(ctx context.Context, filter finance.CapitalFilter) ([]*finance.CapitalRecord, int64, error) {
	return uc.repo.FindCapitalRecordsFiltered(ctx, filter)
}

type GetCapitalRecordByIDUseCase struct {
	repo finance.Repository
}

func NewGetCapitalRecordByIDUseCase(repo finance.Repository) *GetCapitalRecordByIDUseCase {
	return &GetCapitalRecordByIDUseCase{repo: repo}
}

func (uc *GetCapitalRecordByIDUseCase) Execute(ctx context.Context, id uuid.UUID) (*finance.CapitalRecord, error) {
	return uc.repo.FindCapitalRecordByID(ctx, id)
}

type UpdateCapitalRecordInput struct {
	ID                    uuid.UUID
	Type                  finance.CapitalRecordType
	Amount                float64
	Description           string
	RecordDate            time.Time
	Notes                 string
	Founder               string
	SourceCashAccountCode string
	AffectSeaBank         bool
}

type UpdateCapitalRecordUseCase struct {
	repo finance.Repository
}

func NewUpdateCapitalRecordUseCase(repo finance.Repository) *UpdateCapitalRecordUseCase {
	return &UpdateCapitalRecordUseCase{repo: repo}
}

func (uc *UpdateCapitalRecordUseCase) Execute(ctx context.Context, input UpdateCapitalRecordInput) (*finance.CapitalRecord, error) {
	cr, err := uc.repo.FindCapitalRecordByID(ctx, input.ID)
	if err != nil {
		return nil, err
	}

	if err := cr.Update(input.Type, input.Amount, input.Description, input.RecordDate, input.Notes); err != nil {
		return nil, err
	}

	founder := strings.ToUpper(strings.TrimSpace(input.Founder))
	sourceCode := strings.ToUpper(strings.TrimSpace(input.SourceCashAccountCode))
	if input.Type == finance.CapitalReinvest {
		if founder == "" {
			founder = "TOKO"
		}
		if sourceCode == "" {
			sourceCode = "NET_PROFIT"
		}
	} else if founder == "" {
		founder = "BERSAMA"
	}

	var walletID *uuid.UUID
	if input.AffectSeaBank {
		walletID = uc.repo.FindWalletIDByCode(ctx, "SEABANK")
	}
	cr.SetMetadata(founder, sourceCode, walletID)

	if err := uc.repo.UpdateCapitalRecord(ctx, cr); err != nil {
		return nil, err
	}

	return cr, nil
}

type DeleteCapitalRecordUseCase struct {
	repo finance.Repository
}

func NewDeleteCapitalRecordUseCase(repo finance.Repository) *DeleteCapitalRecordUseCase {
	return &DeleteCapitalRecordUseCase{repo: repo}
}

func (uc *DeleteCapitalRecordUseCase) Execute(ctx context.Context, id uuid.UUID) error {
	return uc.repo.DeleteCapitalRecord(ctx, id)
}

type GetTotalCapitalUseCase struct {
	repo finance.Repository
}

func NewGetTotalCapitalUseCase(repo finance.Repository) *GetTotalCapitalUseCase {
	return &GetTotalCapitalUseCase{repo: repo}
}

func (uc *GetTotalCapitalUseCase) Execute(ctx context.Context) (float64, error) {
	return uc.repo.GetTotalCapital(ctx)
}

type GetCapitalSummaryUseCase struct {
	repo finance.Repository
}

func NewGetCapitalSummaryUseCase(repo finance.Repository) *GetCapitalSummaryUseCase {
	return &GetCapitalSummaryUseCase{repo: repo}
}

func (uc *GetCapitalSummaryUseCase) Execute(ctx context.Context) (*finance.CapitalSummary, error) {
	return uc.repo.GetCapitalSummary(ctx)
}

type GetOrderAllocationUseCase struct {
	orderRepo order.Repository
}

func NewGetOrderAllocationUseCase(orderRepo order.Repository) *GetOrderAllocationUseCase {
	return &GetOrderAllocationUseCase{orderRepo: orderRepo}
}

func (uc *GetOrderAllocationUseCase) Execute(ctx context.Context, userID uuid.UUID, channel string, dateFrom, dateTo *time.Time) (*order.OrderAllocationSummary, error) {
	return uc.orderRepo.GetOrderAllocationSummary(ctx, userID, channel, dateFrom, dateTo)
}

// ─── CashAccount Use Cases ──────────────────────────────────────────────

type ListCashAccountsUseCase struct {
	repo finance.Repository
}

func NewListCashAccountsUseCase(repo finance.Repository) *ListCashAccountsUseCase {
	return &ListCashAccountsUseCase{repo: repo}
}

func (uc *ListCashAccountsUseCase) Execute(ctx context.Context) ([]*finance.CashAccount, error) {
	return uc.repo.ListCashAccounts(ctx)
}

// ─── Wallets & Reimbursement Use Cases (Dompet & Rekening) ────────────────────

type GetWalletsOverviewUseCase struct {
	repo finance.Repository
}

func NewGetWalletsOverviewUseCase(repo finance.Repository) *GetWalletsOverviewUseCase {
	return &GetWalletsOverviewUseCase{repo: repo}
}

func (uc *GetWalletsOverviewUseCase) Execute(ctx context.Context) (*finance.WalletsOverview, error) {
	return uc.repo.GetWalletsOverview(ctx)
}

type WithdrawWalletInput struct {
	FromWalletID uuid.UUID
	Amount       float64
	Date         time.Time
	Notes        string
}

type WithdrawWalletUseCase struct {
	repo finance.Repository
}

func NewWithdrawWalletUseCase(repo finance.Repository) *WithdrawWalletUseCase {
	return &WithdrawWalletUseCase{repo: repo}
}

func (uc *WithdrawWalletUseCase) Execute(ctx context.Context, input WithdrawWalletInput) (*finance.FinanceTransaction, error) {
	return uc.repo.WithdrawToBank(ctx, input.FromWalletID, input.Amount, input.Date, input.Notes)
}

type ReconcileWalletUseCase struct {
	repo finance.Repository
}

func NewReconcileWalletUseCase(repo finance.Repository) *ReconcileWalletUseCase {
	return &ReconcileWalletUseCase{repo: repo}
}

func (uc *ReconcileWalletUseCase) Execute(ctx context.Context, walletID uuid.UUID, actualBalance float64, notes string) (*finance.FinanceWallet, error) {
	return uc.repo.ReconcileWallet(ctx, walletID, actualBalance, notes)
}

type PayReimbursementsUseCase struct {
	repo finance.Repository
}

func NewPayReimbursementsUseCase(repo finance.Repository) *PayReimbursementsUseCase {
	return &PayReimbursementsUseCase{repo: repo}
}

func (uc *PayReimbursementsUseCase) Execute(ctx context.Context, transactionIDs []uuid.UUID, purchasedBy string) (int, float64, error) {
	return uc.repo.PayReimbursements(ctx, transactionIDs, purchasedBy)
}
