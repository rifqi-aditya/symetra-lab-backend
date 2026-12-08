package finance

import (
	"time"

	"github.com/google/uuid"
)

// ─── Konstanta Tipe & Kategori ───────────────────────────────────────────────

type TransactionType string

const (
	TypeIncome     TransactionType = "INCOME"
	TypeExpense    TransactionType = "EXPENSE"
	TypeCapitalIn  TransactionType = "CAPITAL_IN"
	TypeCapitalOut TransactionType = "CAPITAL_OUT"
	TypeTransfer   TransactionType = "TRANSFER"
)

type TransactionCategory string

const (
	// INCOME categories
	CategorySalesShopee    TransactionCategory = "SALES_SHOPEE"
	CategorySalesTokopedia TransactionCategory = "SALES_TOKOPEDIA"
	CategorySalesManual    TransactionCategory = "SALES_MANUAL"
	CategoryOtherIncome    TransactionCategory = "OTHER_INCOME"

	// EXPENSE & ALLOCATION categories
	CategoryFilament           TransactionCategory = "FILAMENT"
	CategoryHardware           TransactionCategory = "HARDWARE"
	CategoryPackaging          TransactionCategory = "PACKAGING"
	CategoryElectricity        TransactionCategory = "ELECTRICITY"
	CategoryInternet           TransactionCategory = "INTERNET"
	CategoryMachineMaintenance TransactionCategory = "MACHINE_MAINTENANCE"
	CategoryMachinePurchase    TransactionCategory = "MACHINE_PURCHASE"
	CategoryCapexEquipment     TransactionCategory = "CAPEX_EQUIPMENT"
	CategoryProfitSharing      TransactionCategory = "PROFIT_SHARING"
	CategoryWorkshopSupplies   TransactionCategory = "WORKSHOP_SUPPLIES"
	CategoryShipping           TransactionCategory = "SHIPPING_COST"
	CategoryMarketing          TransactionCategory = "MARKETING"
	CategoryRent               TransactionCategory = "RENT"
	CategoryOtherExpense       TransactionCategory = "OTHER_EXPENSE"
	CategoryReimbursement      TransactionCategory = "REIMBURSEMENT"
	// CategoryEmergencyFund records drawdowns from the Kas Cadangan Risiko account
	// (e.g. writing off failed prints, compensating operational losses).
	CategoryEmergencyFund TransactionCategory = "EMERGENCY_FUND"

	// TRANSFER categories
	CategoryWalletWithdrawal TransactionCategory = "WALLET_WITHDRAWAL"
	CategoryWalletAdjustment TransactionCategory = "WALLET_ADJUSTMENT"

	// CAPITAL_IN & CAPITAL_OUT categories
	CategoryInitialCapital    TransactionCategory = "INITIAL_CAPITAL"
	CategoryAdditionalCapital TransactionCategory = "ADDITIONAL_CAPITAL"
	CategoryCapitalReinvest   TransactionCategory = "CAPITAL_REINVEST"
	CategoryCapitalOut        TransactionCategory = "CAPITAL_OUT"
)

type PurchaseItemType string

const (
	PurchaseItemFilament  PurchaseItemType = "FILAMENT"
	PurchaseItemHardware  PurchaseItemType = "HARDWARE"
	PurchaseItemPackaging PurchaseItemType = "PACKAGING"
	PurchaseItemOther     PurchaseItemType = "OTHER"
)

type CapitalRecordType string

const (
	CapitalInitial  CapitalRecordType = "INITIAL"
	CapitalAddition CapitalRecordType = "ADDITION"
	CapitalReinvest CapitalRecordType = "REINVEST"
	CapitalOut      CapitalRecordType = "CAPITAL_OUT"
)

// ─── CashAccount Entity (Pos Kas) ────────────────────────────────────────────

type CashAccount struct {
	id              uuid.UUID
	name            string
	code            string
	description     string
	color           string
	allocatedAmount float64
	spentAmount     float64
	currentBalance  float64
	isActive        bool
	createdAt       time.Time
	updatedAt       time.Time
}

func ReconstructCashAccount(
	id uuid.UUID,
	name, code, description, color string,
	allocatedAmount, spentAmount, currentBalance float64,
	isActive bool,
	createdAt, updatedAt time.Time,
) *CashAccount {
	return &CashAccount{
		id:              id,
		name:            name,
		code:            code,
		description:     description,
		color:           color,
		allocatedAmount: allocatedAmount,
		spentAmount:     spentAmount,
		currentBalance:  currentBalance,
		isActive:        isActive,
		createdAt:       createdAt,
		updatedAt:       updatedAt,
	}
}

func (c *CashAccount) ID()              uuid.UUID { return c.id }
func (c *CashAccount) Name()            string    { return c.name }
func (c *CashAccount) Code()            string    { return c.code }
func (c *CashAccount) Description()     string    { return c.description }
func (c *CashAccount) Color()           string    { return c.color }
func (c *CashAccount) AllocatedAmount() float64   { return c.allocatedAmount }
func (c *CashAccount) SpentAmount()     float64   { return c.spentAmount }
func (c *CashAccount) CurrentBalance()  float64   { return c.currentBalance }
func (c *CashAccount) IsActive()        bool      { return c.isActive }
func (c *CashAccount) CreatedAt()       time.Time { return c.createdAt }
func (c *CashAccount) UpdatedAt()       time.Time { return c.updatedAt }

// ─── FinanceTransaction Entity ───────────────────────────────────────────────

type FinanceTransaction struct {
	id              uuid.UUID
	txType          TransactionType
	category        TransactionCategory
	cashAccountID   *uuid.UUID // nullable — pos kas yang digunakan
	walletID        *uuid.UUID // nullable — dompet/rekening sumber atau tujuan
	toWalletID      *uuid.UUID // nullable — dompet tujuan saat TRANSFER
	isReimbursed    bool
	reimbursedAt    *time.Time
	amount          float64
	quantity        float64
	description     string
	transactionDate time.Time
	referenceType   string
	referenceID     string
	notes           string
	attachmentURL   string
	purchasedBy     string
	createdAt       time.Time
	updatedAt       time.Time
}

// Constructor: buat transaksi baru (untuk create)
func NewFinanceTransaction(
	txType TransactionType,
	category TransactionCategory,
	cashAccountID *uuid.UUID,
	amount float64,
	quantity float64,
	description string,
	transactionDate time.Time,
	referenceType, referenceID, notes, attachmentURL string,
) (*FinanceTransaction, error) {
	if amount <= 0 {
		return nil, ErrAmountMustBePositive
	}
	if description == "" {
		return nil, ErrDescriptionRequired
	}
	if quantity <= 0 {
		quantity = 1
	}
	now := time.Now()
	return &FinanceTransaction{
		id:              uuid.New(),
		txType:          txType,
		category:        category,
		cashAccountID:   cashAccountID,
		isReimbursed:    true,
		amount:          amount,
		quantity:        quantity,
		description:     description,
		transactionDate: transactionDate,
		referenceType:   referenceType,
		referenceID:     referenceID,
		notes:           notes,
		attachmentURL:   attachmentURL,
		createdAt:       now,
		updatedAt:       now,
	}, nil
}

// Constructor: rebuild dari database (untuk read)
func ReconstructFinanceTransaction(
	id uuid.UUID,
	txType TransactionType,
	category TransactionCategory,
	cashAccountID *uuid.UUID,
	amount float64,
	quantity float64,
	description string,
	transactionDate time.Time,
	referenceType, referenceID, notes, attachmentURL, purchasedBy string,
	createdAt, updatedAt time.Time,
) *FinanceTransaction {
	if quantity <= 0 {
		quantity = 1
	}
	return &FinanceTransaction{
		id:              id,
		txType:          txType,
		category:        category,
		cashAccountID:   cashAccountID,
		isReimbursed:    true,
		amount:          amount,
		quantity:        quantity,
		description:     description,
		transactionDate: transactionDate,
		referenceType:   referenceType,
		referenceID:     referenceID,
		notes:           notes,
		attachmentURL:   attachmentURL,
		purchasedBy:     purchasedBy,
		createdAt:       createdAt,
		updatedAt:       updatedAt,
	}
}

func (t *FinanceTransaction) SetPurchasedBy(p string) {
	t.purchasedBy = p
}

func (t *FinanceTransaction) SetWalletRouting(walletID, toWalletID *uuid.UUID, isReimbursed bool, reimbursedAt *time.Time) {
	t.walletID = walletID
	t.toWalletID = toWalletID
	t.isReimbursed = isReimbursed
	t.reimbursedAt = reimbursedAt
}

// Getters
func (t *FinanceTransaction) ID()              uuid.UUID           { return t.id }
func (t *FinanceTransaction) Type()            TransactionType     { return t.txType }
func (t *FinanceTransaction) Category()        TransactionCategory { return t.category }
func (t *FinanceTransaction) CashAccountID()   *uuid.UUID          { return t.cashAccountID }
func (t *FinanceTransaction) WalletID()        *uuid.UUID          { return t.walletID }
func (t *FinanceTransaction) ToWalletID()      *uuid.UUID          { return t.toWalletID }
func (t *FinanceTransaction) IsReimbursed()    bool                { return t.isReimbursed }
func (t *FinanceTransaction) ReimbursedAt()    *time.Time          { return t.reimbursedAt }
func (t *FinanceTransaction) Amount()          float64             { return t.amount }
func (t *FinanceTransaction) Quantity()        float64             { return t.quantity }
func (t *FinanceTransaction) Description()     string              { return t.description }
func (t *FinanceTransaction) TransactionDate() time.Time           { return t.transactionDate }
func (t *FinanceTransaction) ReferenceType()   string              { return t.referenceType }
func (t *FinanceTransaction) ReferenceID()     string              { return t.referenceID }
func (t *FinanceTransaction) Notes()           string              { return t.notes }
func (t *FinanceTransaction) AttachmentURL()   string              { return t.attachmentURL }
func (t *FinanceTransaction) PurchasedBy()     string              { return t.purchasedBy }
func (t *FinanceTransaction) CreatedAt()       time.Time           { return t.createdAt }
func (t *FinanceTransaction) UpdatedAt()       time.Time           { return t.updatedAt }

// ─── PurchaseOrderItem Entity ─────────────────────────────────────────────────

type PurchaseOrderItem struct {
	id              uuid.UUID
	purchaseOrderID uuid.UUID
	itemType        PurchaseItemType
	itemName        string
	quantity        float64
	unit            string
	unitPrice       float64
	totalPrice      float64
	createdAt       time.Time
}

func NewPurchaseOrderItem(
	itemType PurchaseItemType,
	itemName string,
	quantity float64,
	unit string,
	unitPrice float64,
) PurchaseOrderItem {
	return PurchaseOrderItem{
		id:         uuid.New(),
		itemType:   itemType,
		itemName:   itemName,
		quantity:   quantity,
		unit:       unit,
		unitPrice:  unitPrice,
		totalPrice: quantity * unitPrice,
		createdAt:  time.Now(),
	}
}

func ReconstructPurchaseOrderItem(
	id, purchaseOrderID uuid.UUID,
	itemType PurchaseItemType,
	itemName string,
	quantity float64,
	unit string,
	unitPrice, totalPrice float64,
	createdAt time.Time,
) PurchaseOrderItem {
	return PurchaseOrderItem{
		id:              id,
		purchaseOrderID: purchaseOrderID,
		itemType:        itemType,
		itemName:        itemName,
		quantity:        quantity,
		unit:            unit,
		unitPrice:       unitPrice,
		totalPrice:      totalPrice,
		createdAt:       createdAt,
	}
}

func (i *PurchaseOrderItem) ID()              uuid.UUID        { return i.id }
func (i *PurchaseOrderItem) PurchaseOrderID() uuid.UUID        { return i.purchaseOrderID }
func (i *PurchaseOrderItem) ItemType()        PurchaseItemType { return i.itemType }
func (i *PurchaseOrderItem) ItemName()        string           { return i.itemName }
func (i *PurchaseOrderItem) Quantity()        float64          { return i.quantity }
func (i *PurchaseOrderItem) Unit()            string           { return i.unit }
func (i *PurchaseOrderItem) UnitPrice()       float64          { return i.unitPrice }
func (i *PurchaseOrderItem) TotalPrice()      float64          { return i.totalPrice }
func (i *PurchaseOrderItem) CreatedAt()       time.Time        { return i.createdAt }

// ─── PurchaseOrder Entity ─────────────────────────────────────────────────────

type PurchaseOrder struct {
	id                  uuid.UUID
	supplierName        string
	purchaseDate        time.Time
	totalAmount         float64
	status              string
	notes               string
	linkedTransactionID *uuid.UUID
	items               []PurchaseOrderItem
	createdAt           time.Time
	updatedAt           time.Time
}

func NewPurchaseOrder(
	supplierName string,
	purchaseDate time.Time,
	notes string,
	items []PurchaseOrderItem,
) (*PurchaseOrder, error) {
	if supplierName == "" {
		return nil, ErrSupplierNameRequired
	}
	if len(items) == 0 {
		return nil, ErrPurchaseItemsRequired
	}
	var total float64
	for _, item := range items {
		total += item.TotalPrice()
	}
	now := time.Now()
	return &PurchaseOrder{
		id:           uuid.New(),
		supplierName: supplierName,
		purchaseDate: purchaseDate,
		totalAmount:  total,
		status:       "RECEIVED",
		notes:        notes,
		items:        items,
		createdAt:    now,
		updatedAt:    now,
	}, nil
}

func ReconstructPurchaseOrder(
	id uuid.UUID,
	supplierName string,
	purchaseDate time.Time,
	totalAmount float64,
	status, notes string,
	linkedTransactionID *uuid.UUID,
	items []PurchaseOrderItem,
	createdAt, updatedAt time.Time,
) *PurchaseOrder {
	return &PurchaseOrder{
		id:                  id,
		supplierName:        supplierName,
		purchaseDate:        purchaseDate,
		totalAmount:         totalAmount,
		status:              status,
		notes:               notes,
		linkedTransactionID: linkedTransactionID,
		items:               items,
		createdAt:           createdAt,
		updatedAt:           updatedAt,
	}
}

func (p *PurchaseOrder) ID()                  uuid.UUID           { return p.id }
func (p *PurchaseOrder) SupplierName()        string              { return p.supplierName }
func (p *PurchaseOrder) PurchaseDate()        time.Time           { return p.purchaseDate }
func (p *PurchaseOrder) TotalAmount()         float64             { return p.totalAmount }
func (p *PurchaseOrder) Status()              string              { return p.status }
func (p *PurchaseOrder) Notes()               string              { return p.notes }
func (p *PurchaseOrder) LinkedTransactionID() *uuid.UUID          { return p.linkedTransactionID }
func (p *PurchaseOrder) Items()               []PurchaseOrderItem { return p.items }
func (p *PurchaseOrder) CreatedAt()           time.Time           { return p.createdAt }
func (p *PurchaseOrder) UpdatedAt()           time.Time           { return p.updatedAt }

func (p *PurchaseOrder) SetLinkedTransaction(txID uuid.UUID) {
	p.linkedTransactionID = &txID
	p.updatedAt = time.Now()
}

// ─── CapitalRecord Entity ─────────────────────────────────────────────────────

type CapitalRecord struct {
	id                    uuid.UUID
	recordType            CapitalRecordType
	amount                float64
	description           string
	recordDate            time.Time
	linkedTransactionID   *uuid.UUID
	notes                 string
	founder               string
	sourceCashAccountCode string
	walletID              *uuid.UUID
	createdAt             time.Time
	updatedAt             time.Time
}

func NewCapitalRecord(
	recordType CapitalRecordType,
	amount float64,
	description string,
	recordDate time.Time,
	notes string,
) (*CapitalRecord, error) {
	if amount <= 0 {
		return nil, ErrAmountMustBePositive
	}
	if description == "" {
		return nil, ErrDescriptionRequired
	}
	now := time.Now()
	return &CapitalRecord{
		id:          uuid.New(),
		recordType:  recordType,
		amount:      amount,
		description: description,
		recordDate:  recordDate,
		notes:       notes,
		createdAt:   now,
		updatedAt:   now,
	}, nil
}

func ReconstructCapitalRecord(
	id uuid.UUID,
	recordType CapitalRecordType,
	amount float64,
	description string,
	recordDate time.Time,
	linkedTransactionID *uuid.UUID,
	notes string,
	createdAt, updatedAt time.Time,
) *CapitalRecord {
	return &CapitalRecord{
		id:                  id,
		recordType:          recordType,
		amount:              amount,
		description:         description,
		recordDate:          recordDate,
		linkedTransactionID: linkedTransactionID,
		notes:               notes,
		createdAt:           createdAt,
		updatedAt:           updatedAt,
	}
}

func (c *CapitalRecord) ID()                    uuid.UUID         { return c.id }
func (c *CapitalRecord) RecordType()            CapitalRecordType { return c.recordType }
func (c *CapitalRecord) Amount()                float64           { return c.amount }
func (c *CapitalRecord) Description()           string            { return c.description }
func (c *CapitalRecord) RecordDate()            time.Time         { return c.recordDate }
func (c *CapitalRecord) LinkedTransactionID()   *uuid.UUID        { return c.linkedTransactionID }
func (c *CapitalRecord) Notes()                 string            { return c.notes }
func (c *CapitalRecord) Founder()               string            { return c.founder }
func (c *CapitalRecord) SourceCashAccountCode() string            { return c.sourceCashAccountCode }
func (c *CapitalRecord) WalletID()              *uuid.UUID        { return c.walletID }
func (c *CapitalRecord) CreatedAt()             time.Time         { return c.createdAt }
func (c *CapitalRecord) UpdatedAt()             time.Time         { return c.updatedAt }

func (c *CapitalRecord) SetLinkedTransaction(txID uuid.UUID) {
	c.linkedTransactionID = &txID
	c.updatedAt = time.Now()
}

func (c *CapitalRecord) SetMetadata(founder, sourceCashAccountCode string, walletID *uuid.UUID) {
	c.founder = founder
	c.sourceCashAccountCode = sourceCashAccountCode
	c.walletID = walletID
	c.updatedAt = time.Now()
}

func (c *CapitalRecord) Update(recordType CapitalRecordType, amount float64, description string, recordDate time.Time, notes string) error {
	if amount <= 0 {
		return ErrAmountMustBePositive
	}
	if description == "" {
		return ErrDescriptionRequired
	}
	c.recordType = recordType
	c.amount = amount
	c.description = description
	c.recordDate = recordDate
	c.notes = notes
	c.updatedAt = time.Now()
	return nil
}

// ─── CapitalFilter & Summary ──────────────────────────────────────────────────

type CapitalFilter struct {
	Type     CapitalRecordType // "INITIAL", "ADDITION", or "" for all
	Search   string            // matches description or notes
	DateFrom *time.Time
	DateTo   *time.Time
	Page     int
	Limit    int
}

type CapitalSummary struct {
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

// ─── FinanceSummary (untuk dashboard) ────────────────────────────────────────

type FinanceSummary struct {
	TotalIncome    float64
	TotalExpense   float64
	TotalCapitalIn float64
	NetCashFlow    float64 // TotalIncome - TotalExpense

	ByCategory map[TransactionCategory]float64
}

// ─── ProfitLossReport (Laporan Laba Rugi Standar ERP) ─────────────────────────

type ProfitLossReport struct {
	Channel    string
	OrderCount int64

	// 1. Penjualan Kotor & Potongan Marketplace (di luar PPh Pasal 22)
	GrossSales               float64
	CommissionFee            float64
	ServiceFee               float64
	ShippingServiceFee       float64
	OrderProcessingFee       float64
	TransactionFee           float64
	SellerVoucherDiscount    float64
	OtherPlatformAdjustments float64
	TotalMarketplaceFees     float64
	NetRevenue               float64

	// 2. Harga Pokok Penjualan / HPP Akrual (dari order_allocations pesanan cair)
	CogsFilament     float64
	CogsEmergency    float64
	CogsComponent    float64
	CogsPackaging    float64
	CogsElectricity  float64
	CogsMaintenance  float64
	CogsDepreciation float64
	TotalCOGS        float64

	// 3. Laba Kotor (Gross Profit)
	GrossProfit        float64
	GrossMarginPercent float64

	// 4. Beban Operasional Non-HPP (OPEX)
	OpexMarketing        float64
	OpexWorkshopSupplies float64
	OpexInternet         float64
	OpexRent             float64
	OpexShipping         float64
	OpexOther            float64
	TotalOPEX            float64
	OpexSharedExcluded   bool // true jika filter channel != ALL (OPEX bersifat lintas saluran)

	// 5. Pajak Penghasilan Dipungut (PPh Pasal 22)
	TaxPPh22 float64

	// 6. Laba Bersih Usaha (Net Operating Profit)
	NetOperatingProfit float64
	NetMarginPercent   float64

	// 7. Arus Kas Non-OPEX (Below-the-Line: CAPEX & Bagi Hasil)
	CapexEquipment  float64
	ProfitSharing   float64
	NetCashRetained float64
}

// ─── FinanceWallet & Reimbursement Entities (Dompet & Rekening) ──────────────

type FinanceWallet struct {
	ID             uuid.UUID
	Code           string
	Name           string
	Type           string // BANK | MARKETPLACE
	OpeningBalance float64
	OpeningDate    time.Time
	CurrentBalance float64
	IsActive       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type WalletsOverview struct {
	Wallets                   []*FinanceWallet
	TotalRealCash             float64
	TotalPendingReimbursement float64
	PendingByPerson           map[string]float64
	PendingTransactions       []*FinanceTransaction
	RecentWalletMutations     []*FinanceTransaction
}



