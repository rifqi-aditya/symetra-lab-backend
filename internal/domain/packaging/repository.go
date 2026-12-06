package packaging

import (
	"context"

	"github.com/google/uuid"
)

type Repository interface {
	FindAll(ctx context.Context, userID uuid.UUID) ([]*PackagingItem, error)
	FindByID(ctx context.Context, userID, id uuid.UUID) (*PackagingItem, error)
	Create(ctx context.Context, p *PackagingItem) error
	Update(ctx context.Context, p *PackagingItem) error
	Delete(ctx context.Context, userID, id uuid.UUID, force bool) error
}