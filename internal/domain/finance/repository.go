package finance

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Repository interface {
	// FinanceTransaction
	CreateTransaction(ctx context.Context, t *FinanceTransaction) error
	CreateTransactionIfNotExists(ctx context.Context, t *FinanceTransaction) error // idempotent, skip if reference already exists
	UpsertShopeeEscrowTransaction(ctx context.Context, t *FinanceTransaction) error // inserts or updates settlement date & amount
	FindTransactionByID(ctx context.Context, id uuid.UUID) (*FinanceTransaction, error)
	FindTransactions(ctx context.Context, filter TransactionFilter) ([]*FinanceTransaction, error)
	DeleteTransaction(ctx context.Context, id uuid.UUID) error
	GetSummary(ctx context.Context, from, to time.Time) (*FinanceSummary, error)
	GetProfitLoss(ctx context.Context, from, to *time.Time, channel string) (*ProfitLossReport, error)

	// CashAccount (Pos Kas)
	ListCashAccounts(ctx context.Context) ([]*CashAccount, error)
	FindCashAccountIDByCode(ctx context.Context, code string) *uuid.UUID
	FindWalletIDByCode(ctx context.Context, code string) *uuid.UUID
	SyncRunningBalances(ctx context.Context) error

	// Wallets & Reimbursements (Dompet & Rekening)
	GetWalletsOverview(ctx context.Context) (*WalletsOverview, error)
	WithdrawToBank(ctx context.Context, fromWalletID uuid.UUID, amount float64, txDate time.Time, notes string) (*FinanceTransaction, error)
	ReconcileWallet(ctx context.Context, walletID uuid.UUID, actualBalance float64, notes string) (*FinanceWallet, error)
	PayReimbursements(ctx context.Context, transactionIDs []uuid.UUID, purchasedBy string) (int, float64, error)

	// PurchaseOrder
	CreatePurchaseOrder(ctx context.Context, po *PurchaseOrder) error
	FindPurchaseOrderByID(ctx context.Context, id uuid.UUID) (*PurchaseOrder, error)
	FindPurchaseOrders(ctx context.Context) ([]*PurchaseOrder, error)
	UpdatePurchaseOrderTransaction(ctx context.Context, poID, txID uuid.UUID) error
	DeletePurchaseOrder(ctx context.Context, id uuid.UUID) error

	// CapitalRecord
	CreateCapitalRecord(ctx context.Context, cr *CapitalRecord) error
	FindCapitalRecordByID(ctx context.Context, id uuid.UUID) (*CapitalRecord, error)
	FindCapitalRecords(ctx context.Context) ([]*CapitalRecord, error)
	FindCapitalRecordsFiltered(ctx context.Context, filter CapitalFilter) ([]*CapitalRecord, int64, error)
	UpdateCapitalRecord(ctx context.Context, cr *CapitalRecord) error
	DeleteCapitalRecord(ctx context.Context, id uuid.UUID) error
	GetTotalCapital(ctx context.Context) (float64, error)
	GetCapitalSummary(ctx context.Context) (*CapitalSummary, error)
}

type TransactionFilter struct {
	Type     TransactionType
	Category TransactionCategory
	DateFrom *time.Time
	DateTo   *time.Time
}
