package order_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"symetra-lab-backend-v2/internal/domain/order"
	"symetra-lab-backend-v2/internal/domain/product"
	orderUC "symetra-lab-backend-v2/internal/usecase/order"
	productUC "symetra-lab-backend-v2/internal/usecase/product"
)

type mockOrderRepo struct {
	created []*order.Order
}

func (m *mockOrderRepo) FindAll(ctx context.Context, userID uuid.UUID) ([]*order.Order, error) {
	return m.created, nil
}

func (m *mockOrderRepo) FindByID(ctx context.Context, userID, id uuid.UUID) (*order.Order, error) {
	for _, o := range m.created {
		if o.ID() == id {
			return o, nil
		}
	}
	return nil, nil
}

func (m *mockOrderRepo) FindByOrderNumber(ctx context.Context, userID uuid.UUID, orderNumber string) (*order.Order, error) {
	for _, o := range m.created {
		if o.OrderNumber() == orderNumber {
			return o, nil
		}
	}
	return nil, nil
}

func (m *mockOrderRepo) Create(ctx context.Context, o *order.Order) error {
	m.created = append(m.created, o)
	return nil
}

func (m *mockOrderRepo) UpdateStatus(ctx context.Context, userID, id uuid.UUID, status string) error {
	return nil
}

func (m *mockOrderRepo) UpdatePaymentStatus(ctx context.Context, userID, id uuid.UUID, paymentStatus string) error {
	return nil
}

func (m *mockOrderRepo) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return nil
}

func (m *mockOrderRepo) GetOrderAllocationSummary(ctx context.Context, userID uuid.UUID, channel string, dateFrom, dateTo *time.Time) (*order.OrderAllocationSummary, error) {
	return nil, nil
}

func (m *mockOrderRepo) GetNextManualOrderNumber(ctx context.Context, userID uuid.UUID, t time.Time) (string, error) {
	return "ORD-202611-0001", nil
}

type mockProductRepo struct {
	byID map[uuid.UUID]*product.Product
}

func (m *mockProductRepo) FindAll(ctx context.Context, userID uuid.UUID, filter product.Filter) ([]*product.Product, int64, error) {
	return nil, 0, nil
}

func (m *mockProductRepo) FindByID(ctx context.Context, userID, id uuid.UUID) (*product.Product, error) {
	if p, ok := m.byID[id]; ok {
		return p, nil
	}
	return nil, product.ErrNotFound
}

func (m *mockProductRepo) FindBySKU(ctx context.Context, userID uuid.UUID, sku string) (*product.Product, error) {
	return nil, product.ErrNotFound
}

func (m *mockProductRepo) Create(ctx context.Context, p *product.Product) error { return nil }
func (m *mockProductRepo) Update(ctx context.Context, p *product.Product) error { return nil }
func (m *mockProductRepo) Delete(ctx context.Context, userID, id uuid.UUID) error { return nil }
func (m *mockProductRepo) GetTotalSoldMap(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (m *mockProductRepo) GetSoldQtyByID(ctx context.Context, userID, productID uuid.UUID) (int, error) {
	return 0, nil
}
func (m *mockProductRepo) FindAllWithoutSKU(ctx context.Context, userID uuid.UUID) ([]*product.Product, error) {
	return nil, nil
}
func (m *mockProductRepo) FindAllParents(ctx context.Context, userID uuid.UUID, filter product.Filter) ([]*product.ParentProduct, int64, error) {
	return nil, 0, nil
}
func (m *mockProductRepo) FindParentByID(ctx context.Context, userID, id uuid.UUID) (*product.ParentProduct, error) {
	return nil, nil
}
func (m *mockProductRepo) FindParentBySKU(ctx context.Context, userID uuid.UUID, parentSKU string) (*product.ParentProduct, error) {
	return nil, nil
}
func (m *mockProductRepo) CreateParent(ctx context.Context, pp *product.ParentProduct) error { return nil }
func (m *mockProductRepo) UpdateParent(ctx context.Context, pp *product.ParentProduct) error { return nil }
func (m *mockProductRepo) DeleteParent(ctx context.Context, userID, id uuid.UUID) error { return nil }
func (m *mockProductRepo) FindVariantsByParentID(ctx context.Context, parentID uuid.UUID) ([]*product.Product, error) {
	return nil, nil
}
func (m *mockProductRepo) FindParentSummaries(ctx context.Context, userID uuid.UUID) ([]*product.ParentProductSummary, error) {
	return nil, nil
}
func (m *mockProductRepo) FindParentDetailByID(ctx context.Context, id, userID uuid.UUID) (*product.ParentProduct, error) {
	return nil, nil
}
func (m *mockProductRepo) DeleteVariant(ctx context.Context, variantID, userID uuid.UUID) error { return nil }
func (m *mockProductRepo) GetParentTotalSold(ctx context.Context, parentID uuid.UUID) (int, error) { return 0, nil }

type mockLedgerSync struct{}

func (m *mockLedgerSync) SyncRunningBalances(ctx context.Context) error {
	return nil
}

func TestCreateOrderGranularBreakdown(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	parentID := uuid.New()
	variantID := uuid.New()

	parent := product.ReconstructParentProduct(
		parentID,
		userID,
		"PAR-DRAGON",
		"Articulated Dragon",
		nil,
		"Toys",
		nil,
		nil,
		nil,
		nil,
		time.Now(),
		time.Now(),
	)

	variantSKU := "VAR-DRAGON-GOLD"
	variant := product.ReconstructProduct(
		variantID,
		parentID,
		"Silk Gold",
		&variantSKU,
		"PLA",
		120.0, // weightGrams
		4.5,   // printTimeHours
		1,
		30,
		0,
		85000,
		parent,
		nil,
		nil,
		time.Now(),
		time.Now(),
	)

	prodRepo := &mockProductRepo{
		byID: map[uuid.UUID]*product.Product{
			variantID: variant,
		},
	}
	ordRepo := &mockOrderRepo{}
	ledgerSync := &mockLedgerSync{}
	costCalc := productUC.NewCostCalculator(nil, nil, nil, nil)

	uc := orderUC.NewCreateOrderUseCase(ordRepo, prodRepo, ledgerSync, costCalc)

	t.Run("known product computes granular breakdown and 8 pos kas", func(t *testing.T) {
		input := orderUC.CreateOrderInput{
			CustomerName:    "Budi Santoso",
			CustomerContact: "08123456789",
			Source:          "MANUAL",
			PaymentStatus:   "UNPAID",
			Items: []orderUC.CreateOrderItemInput{
				{
					ProductID:    &variantID,
					Quantity:     2,
					SellingPrice: 85000,
				},
			},
		}

		ord, err := uc.Execute(ctx, userID, input)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ord == nil {
			t.Fatal("expected order to be non-nil")
		}

		items := ord.Items()
		if len(items) != 1 {
			t.Fatalf("expected 1 item, got %d", len(items))
		}

		item := items[0]
		if item.ProductName() != "Articulated Dragon (Silk Gold)" {
			t.Errorf("expected product name 'Articulated Dragon (Silk Gold)', got %s", item.ProductName())
		}
		if item.SKU() != "VAR-DRAGON-GOLD" {
			t.Errorf("expected SKU 'VAR-DRAGON-GOLD', got %s", item.SKU())
		}
		if item.Quantity() != 2 {
			t.Errorf("expected quantity 2, got %d", item.Quantity())
		}
		if item.SellingPrice() != 85000.0 {
			t.Errorf("expected selling price 85000, got %f", item.SellingPrice())
		}

		// Verify granular 6 cost components on item are populated (> 0)
		if item.FilamentCost() <= 0 {
			t.Errorf("expected item.FilamentCost() > 0, got %f", item.FilamentCost())
		}
		if item.EnergyCost() <= 0 {
			t.Errorf("expected item.EnergyCost() > 0, got %f", item.EnergyCost())
		}
		if item.MaintenanceCost() <= 0 {
			t.Errorf("expected item.MaintenanceCost() > 0, got %f", item.MaintenanceCost())
		}
		if item.DepreciationCost() <= 0 {
			t.Errorf("expected item.DepreciationCost() > 0, got %f", item.DepreciationCost())
		}
		if item.TotalCogs() <= 0 {
			t.Errorf("expected item.TotalCogs() > 0, got %f", item.TotalCogs())
		}
		if item.NetProfit() <= 0 {
			t.Errorf("expected item.NetProfit() > 0, got %f", item.NetProfit())
		}

		// Verify 8 Pos Kas fund allocations on Order are populated (> 0)
		if ord.FundFilament() <= 0 {
			t.Errorf("expected ord.FundFilament() > 0, got %f", ord.FundFilament())
		}
		if ord.FundEmergency() <= 0 {
			t.Errorf("expected ord.FundEmergency() > 0, got %f", ord.FundEmergency())
		}
		if ord.FundElectricity() <= 0 {
			t.Errorf("expected ord.FundElectricity() > 0, got %f", ord.FundElectricity())
		}
		if ord.FundMaintenance() <= 0 {
			t.Errorf("expected ord.FundMaintenance() > 0, got %f", ord.FundMaintenance())
		}
		if ord.FundDepreciation() <= 0 {
			t.Errorf("expected ord.FundDepreciation() > 0, got %f", ord.FundDepreciation())
		}
		if ord.FundNetProfit() <= 0 {
			t.Errorf("expected ord.FundNetProfit() > 0, got %f", ord.FundNetProfit())
		}

		// Verify exact conservation of funds across 8 Pos Kas accounts
		totalAllocated := ord.FundFilament() + ord.FundEmergency() + ord.FundElectricity() +
			ord.FundMaintenance() + ord.FundDepreciation() + ord.FundComponent() +
			ord.FundPackaging() + ord.FundNetProfit()
		if math.Abs(totalAllocated-ord.GrossAmount()) > 0.05 {
			t.Errorf("Cash leak: total allocated %f != gross amount %f", totalAllocated, ord.GrossAmount())
		}
	})

	t.Run("non-existent productID falls back and remains unmapped", func(t *testing.T) {
		unknownID := uuid.New()
		input := orderUC.CreateOrderInput{
			CustomerName: "Ghost Product Client",
			Source:       "MANUAL",
			Items: []orderUC.CreateOrderItemInput{
				{
					ProductID:    &unknownID,
					ProductName:  "Unknown Widget",
					Quantity:     1,
					SellingPrice: 40000,
					HPP:          15000,
				},
			},
		}

		ord, err := uc.Execute(ctx, userID, input)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ord == nil {
			t.Fatal("expected order to be non-nil")
		}

		items := ord.Items()
		if len(items) != 1 {
			t.Fatalf("expected 1 item, got %d", len(items))
		}
		item := items[0]

		if item.MappingStatus() != "UNMAPPED" {
			t.Errorf("expected UNMAPPED, got %s", item.MappingStatus())
		}
		if item.EnergyCost() != 0.0 {
			t.Errorf("expected energy cost 0, got %f", item.EnergyCost())
		}
	})

	t.Run("manual custom item without productID falls back", func(t *testing.T) {
		input := orderUC.CreateOrderInput{
			CustomerName: "Custom Client",
			Source:       "MANUAL",
			Items: []orderUC.CreateOrderItemInput{
				{
					ProductID:    nil,
					ProductName:  "Custom Prototype",
					Quantity:     1,
					SellingPrice: 50000,
					HPP:          20000,
				},
			},
		}

		ord, err := uc.Execute(ctx, userID, input)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ord == nil {
			t.Fatal("expected order to be non-nil")
		}

		items := ord.Items()
		if len(items) != 1 {
			t.Fatalf("expected 1 item, got %d", len(items))
		}
		item := items[0]

		if item.ProductName() != "Custom Prototype" {
			t.Errorf("expected 'Custom Prototype', got %s", item.ProductName())
		}
		if item.EnergyCost() != 0.0 {
			t.Errorf("expected energy cost 0, got %f", item.EnergyCost())
		}
		if item.MaintenanceCost() != 0.0 {
			t.Errorf("expected maintenance cost 0, got %f", item.MaintenanceCost())
		}
		if item.DepreciationCost() != 0.0 {
			t.Errorf("expected depreciation cost 0, got %f", item.DepreciationCost())
		}

		// Fallback allocates HPP to filament fund minus buffer
		if ord.FundElectricity() != 0.0 {
			t.Errorf("expected FundElectricity 0, got %f", ord.FundElectricity())
		}
		if ord.FundMaintenance() != 0.0 {
			t.Errorf("expected FundMaintenance 0, got %f", ord.FundMaintenance())
		}
		if ord.FundDepreciation() != 0.0 {
			t.Errorf("expected FundDepreciation 0, got %f", ord.FundDepreciation())
		}
	})
}
