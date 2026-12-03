package dto

import (
	"time"

	"github.com/google/uuid"
)

type ParentProductSummaryResponse struct {
	ID           uuid.UUID  `json:"id"`
	ParentSKU    string     `json:"parent_sku"`
	Name         string     `json:"name"`
	CategoryID   *uuid.UUID `json:"category_id"`
	CategoryName string     `json:"category_name"`
	ThumbnailURL *string    `json:"thumbnail_url"`
	DesignLink   *string    `json:"design_link"`
	VariantCount   int        `json:"variant_count"`
	MinPrice       float64    `json:"min_price"`
	MaxPrice       float64    `json:"max_price"`
	MinShopeePrice float64    `json:"min_shopee_price"`
	MaxShopeePrice float64    `json:"max_shopee_price"`
	TotalSold      int        `json:"total_sold"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type ParentProductDetailResponse struct {
	ID           uuid.UUID         `json:"id"`
	ParentSKU    string            `json:"parent_sku"`
	Name         string            `json:"name"`
	CategoryID   *uuid.UUID        `json:"category_id"`
	CategoryName string            `json:"category_name"`
	Description  *string           `json:"description"`
	ThumbnailURL *string           `json:"thumbnail_url"`
	DesignLink   *string           `json:"design_link"`
	TotalSold    int               `json:"total_sold"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	Variants     []ProductResponse `json:"variants"`
}

type CreateParentProductRequest struct {
	Name         string     `json:"name"`
	ParentSKU    *string    `json:"parent_sku,omitempty"`
	CategoryID   *uuid.UUID `json:"category_id,omitempty"`
	Category     string     `json:"category,omitempty"`
	Description  *string    `json:"description,omitempty"`
	ThumbnailURL *string    `json:"thumbnail_url,omitempty"`
	DesignLink   *string    `json:"design_link,omitempty"`
}

type UpdateParentProductRequest struct {
	Name         *string    `json:"name,omitempty"`
	ParentSKU    *string    `json:"parent_sku,omitempty"`
	CategoryID   *uuid.UUID `json:"category_id,omitempty"`
	Description  *string    `json:"description,omitempty"`
	ThumbnailURL *string    `json:"thumbnail_url,omitempty"`
	DesignLink   *string    `json:"design_link,omitempty"`
}

type CreateVariantRequest struct {
	VariantName           string                  `json:"variant_name"`
	SKU                   *string                 `json:"sku,omitempty"`
	DefaultWeightGrams    float64                 `json:"default_weight_grams"`
	DefaultPrintTimeHours float64                 `json:"default_print_time_hours"`
	TargetMarginPercent   int                     `json:"target_margin_percent,omitempty"`
	BaseSellingPrice      *float64                `json:"base_selling_price,omitempty"`
	Components            []ProductComponentInput `json:"components,omitempty"`
	PackagingItems        []ProductPackagingInput `json:"packaging_items,omitempty"`
}

type UpdateVariantRequest struct {
	VariantName           *string                  `json:"variant_name,omitempty"`
	SKU                   *string                  `json:"sku,omitempty"`
	DefaultWeightGrams    *float64                 `json:"default_weight_grams,omitempty"`
	DefaultPrintTimeHours *float64                 `json:"default_print_time_hours,omitempty"`
	TargetMarginPercent   *int                     `json:"target_margin_percent,omitempty"`
	BaseSellingPrice      *float64                 `json:"base_selling_price,omitempty"`
	Components            *[]ProductComponentInput `json:"components,omitempty"`
	PackagingItems        *[]ProductPackagingInput `json:"packaging_items,omitempty"`
}
