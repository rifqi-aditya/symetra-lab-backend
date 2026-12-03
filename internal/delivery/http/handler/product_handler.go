package handler

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"symetra-lab-backend-v2/internal/delivery/http/dto"
	"symetra-lab-backend-v2/internal/domain/costing"
	"symetra-lab-backend-v2/internal/domain/product"
	"symetra-lab-backend-v2/internal/domain/shopconfig"
	productUC "symetra-lab-backend-v2/internal/usecase/product"
)

type ProductHandler struct {
	listUC         *productUC.ListProductsUseCase
	getUC          *productUC.GetProductUseCase
	createUC       *productUC.CreateProductUseCase
	updateUC       *productUC.UpdateProductUseCase
	deleteUC       *productUC.DeleteProductUseCase
	autoGenSKUUC   *productUC.AutoGenerateSKUsUseCase
	productRepo    product.Repository
	shopConfigRepo shopconfig.Repository
}

func NewProductHandler(
	listUC *productUC.ListProductsUseCase,
	getUC *productUC.GetProductUseCase,
	createUC *productUC.CreateProductUseCase,
	updateUC *productUC.UpdateProductUseCase,
	deleteUC *productUC.DeleteProductUseCase,
	autoGenSKUUC *productUC.AutoGenerateSKUsUseCase,
	productRepo product.Repository,
	shopConfigRepo shopconfig.Repository,
) *ProductHandler {
	return &ProductHandler{
		listUC:         listUC,
		getUC:          getUC,
		createUC:       createUC,
		updateUC:       updateUC,
		deleteUC:       deleteUC,
		autoGenSKUUC:   autoGenSKUUC,
		productRepo:    productRepo,
		shopConfigRepo: shopConfigRepo,
	}
}

func (h *ProductHandler) getActiveShopeeInput(ctx context.Context, userID uuid.UUID) *costing.MarketplacePlatformInput {
	if h.shopConfigRepo == nil {
		return nil
	}
	mp, err := h.shopConfigRepo.GetActiveMarketplace(ctx, userID, "shopee")
	if err != nil || mp == nil {
		return nil
	}
	return &costing.MarketplacePlatformInput{
		CommissionPercent:   mp.CommissionPercent(),
		PromoFeePercent:     mp.PromoFeePercent(),
		FreeShippingPercent: mp.FreeShippingPercent(),
		OrderFeeIDR:         mp.OrderFeeIDR(),
		IsActive:            mp.IsActive(),
	}
}

func getUserID(c echo.Context) (uuid.UUID, error) {
	if ctxVal := c.Get("user_id"); ctxVal != nil {
		if id, ok := ctxVal.(uuid.UUID); ok && id != uuid.Nil {
			return id, nil
		}
		if s, ok := ctxVal.(string); ok && s != "" {
			if parsed, err := uuid.Parse(s); err == nil && parsed != uuid.Nil {
				return parsed, nil
			}
		}
	}

	val := c.Request().Header.Get("X-User-ID")
	if val != "" {
		if parsed, err := uuid.Parse(val); err == nil && parsed != uuid.Nil {
			return parsed, nil
		}
	}

	// Fallback to default workshop user if not provided in single-tenant app
	return uuid.MustParse("00000000-0000-0000-0000-000000000001"), nil
}

func (h *ProductHandler) List(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	isPaginated := page > 0 || limit > 0
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	filter := product.Filter{
		Search:    c.QueryParam("search"),
		Category:  c.QueryParam("category"),
		ParentSKU: c.QueryParam("parent_sku"),
	}
	if isPaginated {
		filter.Limit = limit
		filter.Offset = (page - 1) * limit
	}

	output, err := h.listUC.Execute(c.Request().Context(), userID, filter)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to retrieve products", err.Error()))
	}

	items := make([]dto.ProductListItemResponse, len(output.Items))
	for i, item := range output.Items {
		items[i] = dto.ToProductListItemResponse(item.Product, item.TotalSold, item.CostBreakdown.ShopeeRecommendedPrice)
	}

	if isPaginated {
		totalPages := 0
		if output.TotalCount > 0 {
			totalPages = int(math.Ceil(float64(output.TotalCount) / float64(limit)))
		}
		return c.JSON(http.StatusOK, dto.SuccessPaginated(items, output.TotalCount, page, limit, totalPages))
	}

	return c.JSON(http.StatusOK, dto.Success(items))
}

func (h *ProductHandler) GetByID(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	idParam := c.Param("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid product ID", err.Error()))
	}

	detail, err := h.getUC.Execute(c.Request().Context(), userID, id)
	if err != nil {
		return c.JSON(http.StatusNotFound, dto.Fail("Product not found", err.Error()))
	}

	return c.JSON(http.StatusOK, dto.Success(dto.ToProductResponse(detail.Product, detail.TotalSold, detail.CostBreakdown)))
}

func (h *ProductHandler) GetBySKU(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	sku := c.Param("sku")
	detail, err := h.getUC.ExecuteBySKU(c.Request().Context(), userID, sku)
	if err != nil {
		return c.JSON(http.StatusNotFound, dto.Fail("Product not found", err.Error()))
	}

	return c.JSON(http.StatusOK, dto.Success(dto.ToProductResponse(detail.Product, detail.TotalSold, detail.CostBreakdown)))
}

func parseUUIDPtr(val *string) *uuid.UUID {
	if val == nil {
		return nil
	}
	s := strings.TrimSpace(*val)
	if s == "" || strings.EqualFold(s, "null") || strings.EqualFold(s, "none") {
		return nil
	}
	if parsed, err := uuid.Parse(s); err == nil {
		return &parsed
	}
	return nil
}

func (h *ProductHandler) Create(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	var req dto.CreateProductRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid payload", err.Error()))
	}

	comps := make([]productUC.ComponentInput, len(req.Components))
	for i, comp := range req.Components {
		comps[i] = productUC.ComponentInput{
			ComponentID:   parseUUIDPtr(comp.ComponentID),
			Quantity:      comp.Quantity,
			MarkupPercent: comp.MarkupPercent,
		}
	}

	packs := make([]productUC.PackagingItemInput, len(req.PackagingItems))
	for i, pack := range req.PackagingItems {
		pkgID, _ := uuid.Parse(pack.PackagingItemID)
		packs[i] = productUC.PackagingItemInput{
			PackagingItemID: pkgID,
			QuantityUsed:    pack.QuantityUsed,
		}
	}

	input := productUC.CreateProductInput{
		ParentID:              parseUUIDPtr(req.ParentID),
		VariantName:           req.VariantName,
		Name:                  req.Name,
		ParentSKU:             req.ParentSKU,
		SKU:                   req.SKU,
		Description:           req.Description,
		Category:              req.Category,
		CategoryID:            parseUUIDPtr(req.CategoryID),
		ThumbnailURL:          req.ThumbnailURL,
		DesignLink:            req.DesignLink,
		DefaultWeightGrams:    req.DefaultWeightGrams,
		PlateWeightGrams:      req.PlateWeightGrams,
		MaterialType:          req.MaterialType,
		DefaultPrintTimeHours: req.DefaultPrintTimeHours,
		PlatePrintTimeHours:   req.PlatePrintTimeHours,
		BatchSize:             req.BatchSize,
		TargetMarginPercent:   req.TargetMarginPercent,
		Components:            comps,
		PackagingItems:        packs,
	}

	prod, cb, err := h.createUC.Execute(c.Request().Context(), userID, input)
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Failed to create product", err.Error()))
	}

	return c.JSON(http.StatusCreated, dto.Success(dto.ToProductResponse(prod, 0, cb)))
}

func (h *ProductHandler) Update(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	idParam := c.Param("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid product ID", err.Error()))
	}

	var req dto.UpdateProductRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid payload", err.Error()))
	}

	var comps *[]productUC.ComponentInput
	if req.Components != nil {
		cList := make([]productUC.ComponentInput, len(*req.Components))
		for i, comp := range *req.Components {
			cList[i] = productUC.ComponentInput{
				ComponentID:   parseUUIDPtr(comp.ComponentID),
				Quantity:      comp.Quantity,
				MarkupPercent: comp.MarkupPercent,
			}
		}
		comps = &cList
	}

	var packs *[]productUC.PackagingItemInput
	if req.PackagingItems != nil {
		pList := make([]productUC.PackagingItemInput, len(*req.PackagingItems))
		for i, pack := range *req.PackagingItems {
			pkgID, _ := uuid.Parse(pack.PackagingItemID)
			pList[i] = productUC.PackagingItemInput{
				PackagingItemID: pkgID,
				QuantityUsed:    pack.QuantityUsed,
			}
		}
		packs = &pList
	}

	input := productUC.UpdateProductInput{
		ID:                    id,
		VariantName:           req.VariantName,
		Name:                  req.Name,
		ParentSKU:             req.ParentSKU,
		SKU:                   req.SKU,
		Description:           req.Description,
		Category:              req.Category,
		CategoryID:            parseUUIDPtr(req.CategoryID),
		ThumbnailURL:          req.ThumbnailURL,
		DesignLink:            req.DesignLink,
		DefaultWeightGrams:    req.DefaultWeightGrams,
		PlateWeightGrams:      req.PlateWeightGrams,
		MaterialType:          req.MaterialType,
		DefaultPrintTimeHours: req.DefaultPrintTimeHours,
		PlatePrintTimeHours:   req.PlatePrintTimeHours,
		BatchSize:             req.BatchSize,
		TargetMarginPercent:   req.TargetMarginPercent,
		Components:            comps,
		PackagingItems:        packs,
	}

	prod, cb, err := h.updateUC.Execute(c.Request().Context(), userID, input)
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Failed to update product", err.Error()))
	}

	return c.JSON(http.StatusOK, dto.Success(dto.ToProductResponse(prod, 0, cb)))
}

func (h *ProductHandler) Delete(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	idParam := c.Param("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid product ID", err.Error()))
	}

	if err := h.deleteUC.Execute(c.Request().Context(), userID, id); err != nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to delete product", err.Error()))
	}

	return c.JSON(http.StatusOK, dto.Success(map[string]string{
		"message": "Product and BOM successfully deleted",
	}))
}

func (h *ProductHandler) AutoGenerateDraftSKUs(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	count, err := h.autoGenSKUUC.Execute(c.Request().Context(), userID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to generate SKUs", err.Error()))
	}

	return c.JSON(http.StatusOK, dto.Success(map[string]interface{}{
		"message":       fmt.Sprintf("Draft SKUs generated for %d products", count),
		"total_updated": count,
	}))
}

func (h *ProductHandler) ListParentProducts(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	summaries, err := h.productRepo.FindParentSummaries(c.Request().Context(), userID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to retrieve parent products", err.Error()))
	}

	mpInput := h.getActiveShopeeInput(c.Request().Context(), userID)

	resp := make([]dto.ParentProductSummaryResponse, len(summaries))
	for i, s := range summaries {
		resp[i] = dto.ParentProductSummaryResponse{
			ID:             s.ID,
			ParentSKU:      s.ParentSKU,
			Name:           s.Name,
			CategoryID:     s.CategoryID,
			CategoryName:   s.CategoryName,
			ThumbnailURL:   s.ThumbnailURL,
			DesignLink:     s.DesignLink,
			VariantCount:   s.VariantCount,
			MinPrice:       s.MinPrice,
			MaxPrice:       s.MaxPrice,
			MinShopeePrice: costing.CalculateShopeePrice(s.MinPrice, mpInput),
			MaxShopeePrice: costing.CalculateShopeePrice(s.MaxPrice, mpInput),
			TotalSold:      s.TotalSold,
			CreatedAt:      s.CreatedAt,
			UpdatedAt:      s.UpdatedAt,
		}
	}

	return c.JSON(http.StatusOK, dto.Success(resp))
}

func (h *ProductHandler) GetParentProductByID(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid parent product ID", err.Error()))
	}

	parent, err := h.productRepo.FindParentDetailByID(c.Request().Context(), id, userID)
	if err != nil {
		if errors.Is(err, product.ErrNotFound) {
			return c.JSON(http.StatusNotFound, dto.Fail("Parent product not found", err.Error()))
		}
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to retrieve parent product", err.Error()))
	}

	soldMap, _ := h.productRepo.GetTotalSoldMap(c.Request().Context(), userID)
	parentTotalSold, _ := h.productRepo.GetParentTotalSold(c.Request().Context(), id)
	mpInput := h.getActiveShopeeInput(c.Request().Context(), userID)

	variants := make([]dto.ProductResponse, len(parent.Variants()))
	variantsSumSold := 0
	for i, v := range parent.Variants() {
		sold := soldMap[v.ID()]
		variantsSumSold += sold
		variants[i] = dto.ToProductResponse(v, sold, costing.ProductCostBreakdown{
			BaseHPP:                v.BaseHPP(),
			BaseSellingPrice:       v.BaseSellingPrice(),
			TargetMarginPercent:    v.TargetMarginPercent(),
			ShopeeRecommendedPrice: costing.CalculateShopeePrice(v.BaseSellingPrice(), mpInput),
		})
	}

	// If parentTotalSold is higher than sum of variant sales (e.g. single variant or legacy order),
	// and there is only 1 variant whose sold count is 0, attribute to that variant
	if len(variants) == 1 && variants[0].TotalSold == 0 && parentTotalSold > 0 {
		variants[0].TotalSold = parentTotalSold
	}
	if parentTotalSold < variantsSumSold {
		parentTotalSold = variantsSumSold
	}

	detail := dto.ParentProductDetailResponse{
		ID:           parent.ID(),
		ParentSKU:    parent.ParentSKU(),
		Name:         parent.Name(),
		CategoryID:   parent.CategoryID(),
		CategoryName: parent.CategoryName(),
		Description:  parent.Description(),
		ThumbnailURL: parent.ThumbnailURL(),
		DesignLink:   parent.DesignLink(),
		TotalSold:    parentTotalSold,
		CreatedAt:    parent.CreatedAt(),
		UpdatedAt:    parent.UpdatedAt(),
		Variants:     variants,
	}

	return c.JSON(http.StatusOK, dto.Success(detail))
}

func (h *ProductHandler) CreateParentProduct(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	var req dto.CreateParentProductRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid payload", err.Error()))
	}

	cleanName := strings.TrimSpace(req.Name)
	if cleanName == "" {
		return c.JSON(http.StatusBadRequest, dto.Fail("Validation failed", "name is required"))
	}

	pSKU := ""
	if req.ParentSKU != nil && strings.TrimSpace(*req.ParentSKU) != "" {
		pSKU = strings.TrimSpace(strings.ToUpper(*req.ParentSKU))
	}

	var catID *uuid.UUID = req.CategoryID
	if catID != nil && *catID == uuid.Nil {
		catID = nil
	}

	newParent, err := product.NewParentProduct(
		userID,
		cleanName,
		pSKU,
		catID,
		req.Description,
		req.ThumbnailURL,
		req.DesignLink,
	)
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Failed to create parent product", err.Error()))
	}

	if err := h.productRepo.CreateParent(c.Request().Context(), newParent); err != nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to save parent product", err.Error()))
	}

	return c.JSON(http.StatusCreated, dto.Success(map[string]interface{}{
		"id":         newParent.ID(),
		"name":       newParent.Name(),
		"parent_sku": newParent.ParentSKU(),
	}))
}

func (h *ProductHandler) UpdateParentProduct(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	parentID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid parent product ID", err.Error()))
	}

	var req dto.UpdateParentProductRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid payload", err.Error()))
	}

	parent, err := h.productRepo.FindParentByID(c.Request().Context(), userID, parentID)
	if err != nil {
		if errors.Is(err, product.ErrNotFound) {
			return c.JSON(http.StatusNotFound, dto.Fail("Parent product not found", err.Error()))
		}
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to retrieve parent product", err.Error()))
	}

	name := parent.Name()
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		name = strings.TrimSpace(*req.Name)
	}

	parentSKU := parent.ParentSKU()
	if req.ParentSKU != nil && strings.TrimSpace(*req.ParentSKU) != "" {
		parentSKU = strings.TrimSpace(strings.ToUpper(*req.ParentSKU))
	}

	catID := parent.CategoryID()
	if req.CategoryID != nil {
		catID = req.CategoryID
	}

	desc := parent.Description()
	if req.Description != nil {
		desc = req.Description
	}

	thumb := parent.ThumbnailURL()
	if req.ThumbnailURL != nil {
		thumb = req.ThumbnailURL
	}

	dLink := parent.DesignLink()
	if req.DesignLink != nil {
		dLink = req.DesignLink
	}

	if err := parent.Update(name, parentSKU, catID, desc, thumb, dLink); err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Failed to update parent product", err.Error()))
	}

	if err := h.productRepo.UpdateParent(c.Request().Context(), parent); err != nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to save parent product updates", err.Error()))
	}

	return c.JSON(http.StatusOK, dto.Success(map[string]interface{}{
		"id":         parent.ID(),
		"name":       parent.Name(),
		"parent_sku": parent.ParentSKU(),
	}))
}

func (h *ProductHandler) CreateVariant(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	parentID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid parent product ID", err.Error()))
	}

	var req dto.CreateVariantRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid payload", err.Error()))
	}

	if strings.TrimSpace(req.VariantName) == "" {
		return c.JSON(http.StatusBadRequest, dto.Fail("Validation failed", "variant_name is required"))
	}
	if req.DefaultWeightGrams <= 0 {
		return c.JSON(http.StatusBadRequest, dto.Fail("Validation failed", "default_weight_grams must be greater than zero"))
	}
	if req.DefaultPrintTimeHours <= 0 {
		return c.JSON(http.StatusBadRequest, dto.Fail("Validation failed", "default_print_time_hours must be greater than zero"))
	}

	comps := make([]productUC.ComponentInput, len(req.Components))
	for i, comp := range req.Components {
		comps[i] = productUC.ComponentInput{
			ComponentID:   parseUUIDPtr(comp.ComponentID),
			Quantity:      comp.Quantity,
			MarkupPercent: comp.MarkupPercent,
		}
	}

	packs := make([]productUC.PackagingItemInput, len(req.PackagingItems))
	for i, pack := range req.PackagingItems {
		pkgID, _ := uuid.Parse(pack.PackagingItemID)
		packs[i] = productUC.PackagingItemInput{
			PackagingItemID: pkgID,
			QuantityUsed:    pack.QuantityUsed,
		}
	}

	input := productUC.CreateProductInput{
		ParentID:              &parentID,
		VariantName:           req.VariantName,
		SKU:                   req.SKU,
		DefaultWeightGrams:    req.DefaultWeightGrams,
		DefaultPrintTimeHours: req.DefaultPrintTimeHours,
		TargetMarginPercent:   req.TargetMarginPercent,
		Components:            comps,
		PackagingItems:        packs,
	}

	prod, cb, err := h.createUC.Execute(c.Request().Context(), userID, input)
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Failed to create variant", err.Error()))
	}

	if req.BaseSellingPrice != nil && *req.BaseSellingPrice > 0 {
		prod.SetPricing(prod.BaseHPP(), *req.BaseSellingPrice)
		cb.BaseSellingPrice = *req.BaseSellingPrice
		cb.ShopeeRecommendedPrice = costing.CalculateShopeePrice(*req.BaseSellingPrice, h.getActiveShopeeInput(c.Request().Context(), userID))
		if err := h.productRepo.Update(c.Request().Context(), prod); err != nil {
			return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to update variant price", err.Error()))
		}
	}

	return c.JSON(http.StatusCreated, dto.Success(dto.ToProductResponse(prod, 0, cb)))
}

func (h *ProductHandler) UpdateVariant(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	variantID, err := uuid.Parse(c.Param("variant_id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid variant ID", err.Error()))
	}

	var req dto.UpdateVariantRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid payload", err.Error()))
	}

	var comps *[]productUC.ComponentInput
	if req.Components != nil {
		cList := make([]productUC.ComponentInput, len(*req.Components))
		for i, comp := range *req.Components {
			cList[i] = productUC.ComponentInput{
				ComponentID:   parseUUIDPtr(comp.ComponentID),
				Quantity:      comp.Quantity,
				MarkupPercent: comp.MarkupPercent,
			}
		}
		comps = &cList
	}

	var packs *[]productUC.PackagingItemInput
	if req.PackagingItems != nil {
		pList := make([]productUC.PackagingItemInput, len(*req.PackagingItems))
		for i, pack := range *req.PackagingItems {
			pkgID, _ := uuid.Parse(pack.PackagingItemID)
			pList[i] = productUC.PackagingItemInput{
				PackagingItemID: pkgID,
				QuantityUsed:    pack.QuantityUsed,
			}
		}
		packs = &pList
	}

	input := productUC.UpdateProductInput{
		ID:                    variantID,
		VariantName:           req.VariantName,
		SKU:                   req.SKU,
		DefaultWeightGrams:    req.DefaultWeightGrams,
		DefaultPrintTimeHours: req.DefaultPrintTimeHours,
		TargetMarginPercent:   req.TargetMarginPercent,
		Components:            comps,
		PackagingItems:        packs,
	}

	prod, cb, err := h.updateUC.Execute(c.Request().Context(), userID, input)
	if err != nil {
		if errors.Is(err, product.ErrNotFound) {
			return c.JSON(http.StatusNotFound, dto.Fail("Variant not found", err.Error()))
		}
		return c.JSON(http.StatusBadRequest, dto.Fail("Failed to update variant", err.Error()))
	}

	if req.BaseSellingPrice != nil && *req.BaseSellingPrice > 0 {
		prod.SetPricing(prod.BaseHPP(), *req.BaseSellingPrice)
		cb.BaseSellingPrice = *req.BaseSellingPrice
		cb.ShopeeRecommendedPrice = costing.CalculateShopeePrice(*req.BaseSellingPrice, h.getActiveShopeeInput(c.Request().Context(), userID))
		if err := h.productRepo.Update(c.Request().Context(), prod); err != nil {
			return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to update variant price", err.Error()))
		}
	}

	return c.JSON(http.StatusOK, dto.Success(dto.ToProductResponse(prod, 0, cb)))
}

func (h *ProductHandler) DeleteVariant(c echo.Context) error {
	userID, err := getUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", err.Error()))
	}

	variantID, err := uuid.Parse(c.Param("variant_id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Invalid variant ID", err.Error()))
	}

	if err := h.productRepo.DeleteVariant(c.Request().Context(), variantID, userID); err != nil {
		if errors.Is(err, product.ErrNotFound) {
			return c.JSON(http.StatusNotFound, dto.Fail("Variant not found", err.Error()))
		}
		if errors.Is(err, product.ErrCannotDeleteOrderedProduct) || errors.Is(err, product.ErrProductInUseInOrder) {
			return c.JSON(http.StatusBadRequest, dto.Fail("Cannot delete variant with order history", err.Error()))
		}
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to delete variant", err.Error()))
	}

	return c.JSON(http.StatusOK, dto.Success(map[string]string{
		"message": "Variant successfully deleted",
	}))
}
