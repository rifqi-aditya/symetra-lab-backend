package packaging

import (
	"context"

	"github.com/google/uuid"

	"symetra-lab-backend-v2/internal/domain/packaging"
)

type CreatePackagingItemInput struct {
	Name             string
	Category         string
	UnitType         string
	UnitCost         float64
	PurchasePrice    float64
	PurchaseQuantity float64
	StockQuantity    float64
}

type CreatePackagingItemUseCase struct {
	repo packaging.Repository
}

func NewCreatePackagingItemUseCase(repo packaging.Repository) *CreatePackagingItemUseCase {
	return &CreatePackagingItemUseCase{repo: repo}
}

func (uc *CreatePackagingItemUseCase) Execute(ctx context.Context, userID uuid.UUID, input CreatePackagingItemInput) (*packaging.PackagingItem, error) {
	unitCost := input.UnitCost
	if unitCost <= 0 && input.PurchasePrice > 0 && input.PurchaseQuantity > 0 {
		unitCost = input.PurchasePrice / input.PurchaseQuantity
	}
	item, err := packaging.NewPackagingItem(
		userID,
		input.Name,
		input.UnitType,
		unitCost,
		input.StockQuantity,
	)
	if err != nil {
		return nil, err
	}
	if err := uc.repo.Create(ctx, item); err != nil {
		return nil, err
	}
	return item, nil
}

type UpdatePackagingItemInput struct {
	ID               uuid.UUID
	Name             string
	Category         string
	UnitType         string
	UnitCost         float64
	PurchasePrice    float64
	PurchaseQuantity float64
	StockQuantity    float64
}

type UpdatePackagingItemUseCase struct {
	repo packaging.Repository
}

func NewUpdatePackagingItemUseCase(repo packaging.Repository) *UpdatePackagingItemUseCase {
	return &UpdatePackagingItemUseCase{repo: repo}
}

func (uc *UpdatePackagingItemUseCase) Execute(ctx context.Context, userID uuid.UUID, input UpdatePackagingItemInput) (*packaging.PackagingItem, error) {
	item, err := uc.repo.FindByID(ctx, userID, input.ID)
	if err != nil {
		return nil, err
	}
	unitCost := input.UnitCost
	if unitCost <= 0 && input.PurchasePrice > 0 && input.PurchaseQuantity > 0 {
		unitCost = input.PurchasePrice / input.PurchaseQuantity
	}
	if err := item.Update(input.Name, input.UnitType, unitCost, input.StockQuantity); err != nil {
		return nil, err
	}
	if err := uc.repo.Update(ctx, item); err != nil {
		return nil, err
	}
	return item, nil
}

type DeletePackagingItemUseCase struct {
	repo packaging.Repository
}

func NewDeletePackagingItemUseCase(repo packaging.Repository) *DeletePackagingItemUseCase {
	return &DeletePackagingItemUseCase{repo: repo}
}

func (uc *DeletePackagingItemUseCase) Execute(ctx context.Context, userID, id uuid.UUID, force bool) error {
	return uc.repo.Delete(ctx, userID, id, force)
}