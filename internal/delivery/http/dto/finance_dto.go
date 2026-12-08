package dto

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"symetra-lab-backend-v2/internal/domain/finance"
	financeUC "symetra-lab-backend-v2/internal/usecase/finance"
)

// Zona waktu Indonesia Barat (WIB = UTC+7)
var wibLocation = time.FixedZone("WIB", 7*3600)

// ─── FinanceTransaction DTOs ───────────────────────────────────────────────────

type CreateTransactionRequest struct {
	Type            string  `json:"type"` // INCOME | EXPENSE | CAPITAL_IN
	Category        string  `json:"category"`
	CashAccountID   string  `json:"cash_account_id,omitempty"` // UUID string, nullable
	WalletID        string  `json:"wallet_id,omitempty"`       // UUID string, nullable
	IsReimbursed    *bool   `json:"is_reimbursed,omitempty"`
	PaymentSource   string  `json:"payment_source,omitempty"` // SEABANK | PERSONAL
	Amount          float64 `json:"amount"`
	Quantity        float64 `json:"quantity,omitempty"`
	Description     string  `json:"description"`
	TransactionDate string  `json:"transaction_date"` // Format: "2006-01-02"
	ReferenceType   string  `json:"reference_type,omitempty"`
	ReferenceID     string  `json:"reference_id,omitempty"`
	Notes           string  `json:"notes,omitempty"`
	AttachmentURL   string  `json:"attachment_url,omitempty"`
	PurchasedBy     string  `json:"purchased_by,omitempty"`
}

type FinanceTransactionResponse struct {
	ID              uuid.UUID  `json:"id"`
	Type            string     `json:"type"`
	Category        string     `json:"category"`
	CashAccountID   *uuid.UUID `json:"cash_account_id,omitempty"`
	WalletID        *uuid.UUID `json:"wallet_id,omitempty"`
	ToWalletID      *uuid.UUID `json:"to_wallet_id,omitempty"`
	IsReimbursed    bool       `json:"is_reimbursed"`
	ReimbursedAt    *time.Time `json:"reimbursed_at,omitempty"`
	Amount          float64    `json:"amount"`
	Quantity        float64    `json:"quantity"`
	Description     string     `json:"description"`
	TransactionDate string     `json:"transaction_date"`
	ReferenceType   string     `json:"reference_type,omitempty"`
	ReferenceID     string     `json:"reference_id,omitempty"`
	Notes           string     `json:"notes,omitempty"`
	AttachmentURL   string     `json:"attachment_url,omitempty"`
	PurchasedBy     string     `json:"purchased_by,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func ToFinanceTransactionResponse(t *finance.FinanceTransaction) FinanceTransactionResponse {
	return FinanceTransactionResponse{
		ID:              t.ID(),
		Type:            string(t.Type()),
		Category:        string(t.Category()),
		CashAccountID:   t.CashAccountID(),
		WalletID:        t.WalletID(),
		ToWalletID:      t.ToWalletID(),
		IsReimbursed:    t.IsReimbursed(),
		ReimbursedAt:    t.ReimbursedAt(),
		Amount:          t.Amount(),
		Quantity:        t.Quantity(),
		Description:     t.Description(),
		TransactionDate: t.TransactionDate().In(wibLocation).Format("2006-01-02 15:04:05"),
		ReferenceType:   t.ReferenceType(),
		ReferenceID:     t.ReferenceID(),
		Notes:           t.Notes(),
		AttachmentURL:   t.AttachmentURL(),
		PurchasedBy:     t.PurchasedBy(),
		CreatedAt:       t.CreatedAt(),
		UpdatedAt:       t.UpdatedAt(),
	}
}

type FinanceTransactionListQuery struct {
	Type     string `query:"type"`
	Category string `query:"category"`
	DateFrom string `query:"date_from"` // Format: "2006-01-02"
	DateTo   string `query:"date_to"`
}

// ─── CashAccount DTOs ──────────────────────────────────────────────────────────

type CashAccountResponse struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	Code            string    `json:"code"`
	Description     string    `json:"description"`
	Color           string    `json:"color"`
	AllocatedAmount float64   `json:"allocated_amount"`
	SpentAmount     float64   `json:"spent_amount"`
	CurrentBalance  float64   `json:"current_balance"`
	IsActive        bool      `json:"is_active"`
}

func ToCashAccountResponse(ca *finance.CashAccount) CashAccountResponse {
	return CashAccountResponse{
		ID:              ca.ID(),
		Name:            ca.Name(),
		Code:            ca.Code(),
		Description:     ca.Description(),
		Color:           ca.Color(),
		AllocatedAmount: ca.AllocatedAmount(),
		SpentAmount:     ca.SpentAmount(),
		CurrentBalance:  ca.CurrentBalance(),
		IsActive:        ca.IsActive(),
	}
}

type FinanceSummaryResponse struct {
	TotalIncome    float64            `json:"total_income"`
	TotalExpense   float64            `json:"total_expense"`
	TotalCapitalIn float64            `json:"total_capital_in"`
	NetCashFlow    float64            `json:"net_cash_flow"`
	ByCategory     map[string]float64 `json:"by_category"`
	PeriodFrom     string             `json:"period_from"`
	PeriodTo       string             `json:"period_to"`
}

func ToFinanceSummaryResponse(s *finance.FinanceSummary, from, to time.Time) FinanceSummaryResponse {
	byCat := make(map[string]float64, len(s.ByCategory))
	for k, v := range s.ByCategory {
		byCat[string(k)] = v
	}
	return FinanceSummaryResponse{
		TotalIncome:    s.TotalIncome,
		TotalExpense:   s.TotalExpense,
		TotalCapitalIn: s.TotalCapitalIn,
		NetCashFlow:    s.NetCashFlow,
		ByCategory:     byCat,
		PeriodFrom:     from.Format("2006-01-02"),
		PeriodTo:       to.Format("2006-01-02"),
	}
}

// ─── PurchaseOrder DTOs ────────────────────────────────────────────────────────

type CreatePurchaseOrderItemRequest struct {
	ItemType  string  `json:"item_type"` // FILAMENT | HARDWARE | PACKAGING | OTHER
	ItemName  string  `json:"item_name"`
	Quantity  float64 `json:"quantity"`
	Unit      string  `json:"unit"` // kg, pcs, roll, dll.
	UnitPrice float64 `json:"unit_price"`
}

type CreatePurchaseOrderRequest struct {
	SupplierName string                           `json:"supplier_name"`
	PurchaseDate string                           `json:"purchase_date"` // Format: "2006-01-02"
	Notes        string                           `json:"notes,omitempty"`
	Items        []CreatePurchaseOrderItemRequest `json:"items"`
}

type PurchaseOrderItemResponse struct {
	ID         uuid.UUID `json:"id"`
	ItemType   string    `json:"item_type"`
	ItemName   string    `json:"item_name"`
	Quantity   float64   `json:"quantity"`
	Unit       string    `json:"unit"`
	UnitPrice  float64   `json:"unit_price"`
	TotalPrice float64   `json:"total_price"`
}

type PurchaseOrderResponse struct {
	ID                  uuid.UUID                   `json:"id"`
	SupplierName        string                      `json:"supplier_name"`
	PurchaseDate        string                      `json:"purchase_date"`
	TotalAmount         float64                     `json:"total_amount"`
	Status              string                      `json:"status"`
	Notes               string                      `json:"notes,omitempty"`
	LinkedTransactionID *uuid.UUID                  `json:"linked_transaction_id,omitempty"`
	Items               []PurchaseOrderItemResponse `json:"items"`
	CreatedAt           time.Time                   `json:"created_at"`
}

func ToPurchaseOrderItemResponse(i *finance.PurchaseOrderItem) PurchaseOrderItemResponse {
	return PurchaseOrderItemResponse{
		ID:         i.ID(),
		ItemType:   string(i.ItemType()),
		ItemName:   i.ItemName(),
		Quantity:   i.Quantity(),
		Unit:       i.Unit(),
		UnitPrice:  i.UnitPrice(),
		TotalPrice: i.TotalPrice(),
	}
}

func ToPurchaseOrderResponse(po *finance.PurchaseOrder) PurchaseOrderResponse {
	items := make([]PurchaseOrderItemResponse, len(po.Items()))
	for i := range po.Items() {
		it := po.Items()[i]
		items[i] = ToPurchaseOrderItemResponse(&it)
	}
	return PurchaseOrderResponse{
		ID:                  po.ID(),
		SupplierName:        po.SupplierName(),
		PurchaseDate:        po.PurchaseDate().Format("2006-01-02"),
		TotalAmount:         po.TotalAmount(),
		Status:              po.Status(),
		Notes:               po.Notes(),
		LinkedTransactionID: po.LinkedTransactionID(),
		Items:               items,
		CreatedAt:           po.CreatedAt(),
	}
}

// ─── CapitalRecord DTOs ────────────────────────────────────────────────────────

type CreateCapitalRecordRequest struct {
	Type                  string  `json:"type"` // INITIAL | ADDITION | REINVEST | CAPITAL_OUT
	Amount                float64 `json:"amount"`
	Description           string  `json:"description"`
	RecordDate            string  `json:"record_date"` // Format: "2006-01-02"
	Notes                 string  `json:"notes,omitempty"`
	Founder               string  `json:"founder,omitempty"`
	SourceCashAccountCode string  `json:"source_cash_account_code,omitempty"`
	AffectSeaBank         bool    `json:"affect_seabank,omitempty"`
}

type CapitalRecordResponse struct {
	ID                    uuid.UUID  `json:"id"`
	Type                  string     `json:"type"`
	Amount                float64    `json:"amount"`
	Description           string     `json:"description"`
	RecordDate            string     `json:"record_date"`
	LinkedTransactionID   *uuid.UUID `json:"linked_transaction_id,omitempty"`
	Notes                 string     `json:"notes,omitempty"`
	Founder               string     `json:"founder,omitempty"`
	SourceCashAccountCode string     `json:"source_cash_account_code,omitempty"`
	WalletID              *uuid.UUID `json:"wallet_id,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
}

func ToCapitalRecordResponse(cr *finance.CapitalRecord) CapitalRecordResponse {
	return CapitalRecordResponse{
		ID:                    cr.ID(),
		Type:                  string(cr.RecordType()),
		Amount:                cr.Amount(),
		Description:           cr.Description(),
		RecordDate:            cr.RecordDate().Format("2006-01-02"),
		LinkedTransactionID:   cr.LinkedTransactionID(),
		Notes:                 cr.Notes(),
		Founder:               cr.Founder(),
		SourceCashAccountCode: cr.SourceCashAccountCode(),
		WalletID:              cr.WalletID(),
		CreatedAt:             cr.CreatedAt(),
	}
}

// parseTransactionDateTime mem-parse string tanggal/waktu transaksi secara fleksibel dengan zona waktu WIB
func parseTransactionDateTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Now().In(wibLocation), nil
	}
	// 1. ISO8601 / RFC3339 dengan timezone
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(wibLocation), nil
	}
	// 2. Format lengkap dengan detik (pemisah T)
	if t, err := time.ParseInLocation("2006-01-02T15:04:05", s, wibLocation); err == nil {
		return t, nil
	}
	// 3. Format lengkap dengan detik (pemisah spasi)
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", s, wibLocation); err == nil {
		return t, nil
	}
	// 4. Format tanpa detik (pemisah T) -> detik ambil dari waktu sekarang
	if t, err := time.ParseInLocation("2006-01-02T15:04", s, wibLocation); err == nil {
		now := time.Now().In(wibLocation)
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), now.Second(), 0, wibLocation), nil
	}
	// 5. Format tanpa detik (pemisah spasi)
	if t, err := time.ParseInLocation("2006-01-02 15:04", s, wibLocation); err == nil {
		now := time.Now().In(wibLocation)
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), now.Second(), 0, wibLocation), nil
	}
	// 6. Tanggal saja (YYYY-MM-DD) -> gunakan jam, menit, dan detik saat ini di WIB
	if t, err := time.ParseInLocation("2006-01-02", s, wibLocation); err == nil {
		now := time.Now().In(wibLocation)
		return time.Date(t.Year(), t.Month(), t.Day(), now.Hour(), now.Minute(), now.Second(), 0, wibLocation), nil
	}
	return time.Time{}, fmt.Errorf("format tanggal tidak valid: %s", s)
}

func ToCreateTransactionInput(req CreateTransactionRequest) (financeUC.CreateTransactionInput, error) {
	date, err := parseTransactionDateTime(req.TransactionDate)
	if err != nil {
		return financeUC.CreateTransactionInput{}, err
	}

	var cashAccountID *uuid.UUID
	if req.CashAccountID != "" {
		parsed, err := uuid.Parse(req.CashAccountID)
		if err != nil {
			return financeUC.CreateTransactionInput{}, err
		}
		cashAccountID = &parsed
	}

	var walletID *uuid.UUID
	if req.WalletID != "" {
		parsed, err := uuid.Parse(req.WalletID)
		if err != nil {
			return financeUC.CreateTransactionInput{}, err
		}
		walletID = &parsed
	}

	return financeUC.CreateTransactionInput{
		Type:            finance.TransactionType(req.Type),
		Category:        finance.TransactionCategory(req.Category),
		CashAccountID:   cashAccountID,
		WalletID:        walletID,
		IsReimbursed:    req.IsReimbursed,
		PaymentSource:   req.PaymentSource,
		Amount:          req.Amount,
		Quantity:        req.Quantity,
		Description:     req.Description,
		TransactionDate: date,
		ReferenceType:   req.ReferenceType,
		ReferenceID:     req.ReferenceID,
		Notes:           req.Notes,
		AttachmentURL:   req.AttachmentURL,
		PurchasedBy:     req.PurchasedBy,
	}, nil
}

func ToCreatePurchaseOrderInput(req CreatePurchaseOrderRequest) (financeUC.CreatePurchaseOrderInput, error) {
	date, err := time.Parse("2006-01-02", req.PurchaseDate)
	if err != nil {
		return financeUC.CreatePurchaseOrderInput{}, err
	}
	items := make([]financeUC.CreatePurchaseOrderItemInput, len(req.Items))
	for i, it := range req.Items {
		items[i] = financeUC.CreatePurchaseOrderItemInput{
			ItemType:  finance.PurchaseItemType(it.ItemType),
			ItemName:  it.ItemName,
			Quantity:  it.Quantity,
			Unit:      it.Unit,
			UnitPrice: it.UnitPrice,
		}
	}
	return financeUC.CreatePurchaseOrderInput{
		SupplierName: req.SupplierName,
		PurchaseDate: date,
		Notes:        req.Notes,
		Items:        items,
	}, nil
}

func ToCreateCapitalRecordInput(req CreateCapitalRecordRequest) (financeUC.CreateCapitalRecordInput, error) {
	date, err := time.Parse("2006-01-02", req.RecordDate)
	if err != nil {
		return financeUC.CreateCapitalRecordInput{}, err
	}
	return financeUC.CreateCapitalRecordInput{
		Type:                  finance.CapitalRecordType(req.Type),
		Amount:                req.Amount,
		Description:           req.Description,
		RecordDate:            date,
		Notes:                 req.Notes,
		Founder:               req.Founder,
		SourceCashAccountCode: req.SourceCashAccountCode,
		AffectSeaBank:         req.AffectSeaBank,
	}, nil
}

type UpdateCapitalRecordRequest struct {
	Type                  string  `json:"type"` // INITIAL | ADDITION | REINVEST | CAPITAL_OUT
	Amount                float64 `json:"amount"`
	Description           string  `json:"description"`
	RecordDate            string  `json:"record_date"` // Format: "2006-01-02"
	Notes                 string  `json:"notes,omitempty"`
	Founder               string  `json:"founder,omitempty"`
	SourceCashAccountCode string  `json:"source_cash_account_code,omitempty"`
	AffectSeaBank         bool    `json:"affect_seabank,omitempty"`
}

func ToUpdateCapitalRecordInput(id uuid.UUID, req UpdateCapitalRecordRequest) (financeUC.UpdateCapitalRecordInput, error) {
	date, err := time.Parse("2006-01-02", req.RecordDate)
	if err != nil {
		return financeUC.UpdateCapitalRecordInput{}, err
	}
	return financeUC.UpdateCapitalRecordInput{
		ID:                    id,
		Type:                  finance.CapitalRecordType(req.Type),
		Amount:                req.Amount,
		Description:           req.Description,
		RecordDate:            date,
		Notes:                 req.Notes,
		Founder:               req.Founder,
		SourceCashAccountCode: req.SourceCashAccountCode,
		AffectSeaBank:         req.AffectSeaBank,
	}, nil
}

type CapitalSummaryResponse struct {
	TotalCapital      float64            `json:"total_capital"`
	TotalInflow       float64            `json:"total_inflow"`
	TotalOutflow      float64            `json:"total_outflow"`
	InitialCapital    float64            `json:"initial_capital"`
	AdditionalCapital float64            `json:"additional_capital"`
	ReinvestCapital   float64            `json:"reinvest_capital"`
	CapitalOut        float64            `json:"capital_out"`
	ByFounder         map[string]float64 `json:"by_founder"`
	TotalCount        int64              `json:"total_count"`
}

// ─── Profit & Loss (Laporan Laba Rugi) DTO ────────────────────────────────────

type ProfitLossResponse struct {
	Channel    string `json:"channel"`
	PeriodFrom string `json:"period_from,omitempty"`
	PeriodTo   string `json:"period_to,omitempty"`
	OrderCount int64  `json:"order_count"`

	GrossSales               float64 `json:"gross_sales"`
	CommissionFee            float64 `json:"commission_fee"`
	ServiceFee               float64 `json:"service_fee"`
	ShippingServiceFee       float64 `json:"shipping_service_fee"`
	OrderProcessingFee       float64 `json:"order_processing_fee"`
	TransactionFee           float64 `json:"transaction_fee"`
	SellerVoucherDiscount    float64 `json:"seller_voucher_discount"`
	OtherPlatformAdjustments float64 `json:"other_platform_adjustments"`
	TotalMarketplaceFees     float64 `json:"total_marketplace_fees"`
	NetRevenue               float64 `json:"net_revenue"`

	CogsFilament     float64 `json:"cogs_filament"`
	CogsEmergency    float64 `json:"cogs_emergency"`
	CogsComponent    float64 `json:"cogs_component"`
	CogsPackaging    float64 `json:"cogs_packaging"`
	CogsElectricity  float64 `json:"cogs_electricity"`
	CogsMaintenance  float64 `json:"cogs_maintenance"`
	CogsDepreciation float64 `json:"cogs_depreciation"`
	TotalCOGS        float64 `json:"total_cogs"`

	GrossProfit        float64 `json:"gross_profit"`
	GrossMarginPercent float64 `json:"gross_margin_percent"`

	OpexMarketing        float64 `json:"opex_marketing"`
	OpexWorkshopSupplies float64 `json:"opex_workshop_supplies"`
	OpexInternet         float64 `json:"opex_internet"`
	OpexRent             float64 `json:"opex_rent"`
	OpexShipping         float64 `json:"opex_shipping"`
	OpexOther            float64 `json:"opex_other"`
	TotalOPEX            float64 `json:"total_opex"`
	OpexSharedExcluded   bool    `json:"opex_shared_excluded"`

	TaxPPh22 float64 `json:"tax_pph22"`

	NetOperatingProfit float64 `json:"net_operating_profit"`
	NetMarginPercent   float64 `json:"net_margin_percent"`

	CapexEquipment  float64 `json:"capex_equipment"`
	ProfitSharing   float64 `json:"profit_sharing"`
	NetCashRetained float64 `json:"net_cash_retained"`
}

func ToProfitLossResponse(r *finance.ProfitLossReport, from, to *time.Time) ProfitLossResponse {
	fromStr := ""
	toStr := ""
	if from != nil {
		fromStr = from.In(wibLocation).Format("2006-01-02")
	}
	if to != nil {
		toStr = to.In(wibLocation).Format("2006-01-02")
	}
	return ProfitLossResponse{
		Channel:                  r.Channel,
		PeriodFrom:               fromStr,
		PeriodTo:                 toStr,
		OrderCount:               r.OrderCount,
		GrossSales:               r.GrossSales,
		CommissionFee:            r.CommissionFee,
		ServiceFee:               r.ServiceFee,
		ShippingServiceFee:       r.ShippingServiceFee,
		OrderProcessingFee:       r.OrderProcessingFee,
		TransactionFee:           r.TransactionFee,
		SellerVoucherDiscount:    r.SellerVoucherDiscount,
		OtherPlatformAdjustments: r.OtherPlatformAdjustments,
		TotalMarketplaceFees:     r.TotalMarketplaceFees,
		NetRevenue:               r.NetRevenue,
		CogsFilament:             r.CogsFilament,
		CogsEmergency:            r.CogsEmergency,
		CogsComponent:            r.CogsComponent,
		CogsPackaging:            r.CogsPackaging,
		CogsElectricity:          r.CogsElectricity,
		CogsMaintenance:          r.CogsMaintenance,
		CogsDepreciation:         r.CogsDepreciation,
		TotalCOGS:                r.TotalCOGS,
		GrossProfit:              r.GrossProfit,
		GrossMarginPercent:       r.GrossMarginPercent,
		OpexMarketing:            r.OpexMarketing,
		OpexWorkshopSupplies:     r.OpexWorkshopSupplies,
		OpexInternet:             r.OpexInternet,
		OpexRent:                 r.OpexRent,
		OpexShipping:             r.OpexShipping,
		OpexOther:                r.OpexOther,
		TotalOPEX:                r.TotalOPEX,
		OpexSharedExcluded:       r.OpexSharedExcluded,
		TaxPPh22:                 r.TaxPPh22,
		NetOperatingProfit:       r.NetOperatingProfit,
		NetMarginPercent:         r.NetMarginPercent,
		CapexEquipment:           r.CapexEquipment,
		ProfitSharing:            r.ProfitSharing,
		NetCashRetained:          r.NetCashRetained,
	}
}

// ─── Wallets & Reimbursements DTOs ────────────────────────────────────────────

type FinanceWalletResponse struct {
	ID             uuid.UUID `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	OpeningBalance float64   `json:"opening_balance"`
	OpeningDate    string    `json:"opening_date"`
	CurrentBalance float64   `json:"current_balance"`
	IsActive       bool      `json:"is_active"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func ToFinanceWalletResponse(w *finance.FinanceWallet) FinanceWalletResponse {
	return FinanceWalletResponse{
		ID:             w.ID,
		Code:           w.Code,
		Name:           w.Name,
		Type:           w.Type,
		OpeningBalance: w.OpeningBalance,
		OpeningDate:    w.OpeningDate.Format("2006-01-02"),
		CurrentBalance: w.CurrentBalance,
		IsActive:       w.IsActive,
		UpdatedAt:      w.UpdatedAt,
	}
}

type WalletsOverviewResponse struct {
	Wallets                   []FinanceWalletResponse      `json:"wallets"`
	TotalRealCash             float64                      `json:"total_real_cash"`
	TotalPendingReimbursement float64                      `json:"total_pending_reimbursement"`
	PendingByPerson           map[string]float64           `json:"pending_by_person"`
	PendingTransactions       []FinanceTransactionResponse `json:"pending_transactions"`
	RecentWalletMutations     []FinanceTransactionResponse `json:"recent_wallet_mutations"`
}

func ToWalletsOverviewResponse(ov *finance.WalletsOverview) WalletsOverviewResponse {
	wallets := make([]FinanceWalletResponse, len(ov.Wallets))
	for i, w := range ov.Wallets {
		wallets[i] = ToFinanceWalletResponse(w)
	}
	pending := make([]FinanceTransactionResponse, len(ov.PendingTransactions))
	for i, t := range ov.PendingTransactions {
		pending[i] = ToFinanceTransactionResponse(t)
	}
	recent := make([]FinanceTransactionResponse, len(ov.RecentWalletMutations))
	for i, t := range ov.RecentWalletMutations {
		recent[i] = ToFinanceTransactionResponse(t)
	}
	byPerson := ov.PendingByPerson
	if byPerson == nil {
		byPerson = map[string]float64{}
	}
	return WalletsOverviewResponse{
		Wallets:                   wallets,
		TotalRealCash:             ov.TotalRealCash,
		TotalPendingReimbursement: ov.TotalPendingReimbursement,
		PendingByPerson:           byPerson,
		PendingTransactions:       pending,
		RecentWalletMutations:     recent,
	}
}

type WithdrawWalletRequest struct {
	FromWalletID    string  `json:"from_wallet_id"`
	Amount          float64 `json:"amount"`
	TransactionDate string  `json:"transaction_date,omitempty"`
	Notes           string  `json:"notes,omitempty"`
}

type ReconcileWalletRequest struct {
	ActualBalance float64 `json:"actual_balance"`
	Notes         string  `json:"notes,omitempty"`
}

type PayReimbursementsRequest struct {
	TransactionIDs []string `json:"transaction_ids,omitempty"`
	PurchasedBy    string   `json:"purchased_by,omitempty"` // "RIFQI" | "AURA" | "ALL"
}

type PayReimbursementsResponse struct {
	PaidCount int     `json:"paid_count"`
	TotalPaid float64 `json:"total_paid"`
}
