package main

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"symetra-lab-backend-v2/config"
	"symetra-lab-backend-v2/internal/domain/costing"
	postgresRepo "symetra-lab-backend-v2/internal/repository/postgres"
)

func main() {
	cfg := config.Load()

	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  cfg.DatabaseURL,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	ctx := context.Background()
	productRepo := postgresRepo.NewProductRepository(db)
	shopConfigRepo := postgresRepo.NewShopConfigRepository(db)
	componentRepo := postgresRepo.NewComponentRepository(db)
	packagingRepo := postgresRepo.NewPackagingRepository(db)

	var sCfgInput *costing.ShopConfigInput
	if sc, err := shopConfigRepo.GetByUserID(ctx, uuid.Nil); err == nil && sc != nil {
		sCfgInput = &costing.ShopConfigInput{
			FilamentPricePerRoll:    sc.FilamentPricePerRoll(),
			FilamentWeightGrams:     sc.FilamentWeightGrams(),
			ElectricityTariffPerKwh: sc.ElectricityTariffPerKwh(),
			PrinterPowerWatts:       sc.PrinterPowerWatts(),
			PrinterPrice:            sc.PrinterPrice(),
			PrinterLifespanHours:    sc.PrinterLifespanHours(),
			FailureBufferPercent:    sc.FailureBufferPercent(),
			MaintenanceRatePerHour:  sc.MaintenanceRatePerHour(),
		}
	}

	compPrices := make(map[uuid.UUID]float64)
	if comps, err := componentRepo.FindAll(ctx, uuid.Nil); err == nil {
		for _, c := range comps {
			compPrices[c.ID()] = c.PricePerUnit()
		}
	}

	pkgCosts := make(map[uuid.UUID]float64)
	if pkgs, err := packagingRepo.FindAll(ctx, uuid.Nil); err == nil {
		for _, pk := range pkgs {
			uCost := pk.UnitCost()
			if uCost <= 0 {
				uCost = pk.CalculateUnitCost()
			}
			pkgCosts[pk.ID()] = uCost
		}
	}

	type productRow struct {
		ID                    uuid.UUID
		VariantName           string
		MaterialType          string
		DefaultWeightGrams    float64
		DefaultPrintTimeHours float64
		BatchSize             int
		TargetMarginPercent   int
		BaseHPP               float64
		BaseSellingPrice      float64
	}
	var rows []productRow
	if err := db.WithContext(ctx).Table("products").Find(&rows).Error; err != nil {
		log.Fatalf("Failed to list products: %v", err)
	}

	type compLink struct {
		ProductID   uuid.UUID
		ComponentID *uuid.UUID
		Quantity    float64
	}
	var compLinks []compLink
	_ = db.WithContext(ctx).Table("product_components").Find(&compLinks).Error
	compByProduct := make(map[uuid.UUID][]costing.ComponentCostInput)
	for _, cl := range compLinks {
		price := 0.0
		if cl.ComponentID != nil {
			price = compPrices[*cl.ComponentID]
		}
		compByProduct[cl.ProductID] = append(compByProduct[cl.ProductID], costing.ComponentCostInput{
			PricePerUnit: price,
			Quantity:     cl.Quantity,
		})
	}

	type pkgLink struct {
		ProductID       uuid.UUID
		PackagingItemID uuid.UUID
		QuantityUsed    float64
	}
	var pkgLinks []pkgLink
	_ = db.WithContext(ctx).Table("product_packaging_items").Find(&pkgLinks).Error
	pkgByProduct := make(map[uuid.UUID][]costing.PackagingCostInput)
	for _, pl := range pkgLinks {
		pkgByProduct[pl.ProductID] = append(pkgByProduct[pl.ProductID], costing.PackagingCostInput{
			UnitCost:     pkgCosts[pl.PackagingItemID],
			QuantityUsed: pl.QuantityUsed,
		})
	}

	updated := 0
	for _, r := range rows {
		batch := r.BatchSize
		if batch <= 0 {
			batch = 1
		}
		margin := r.TargetMarginPercent
		if margin <= 0 {
			margin = 30
		}

		cb := costing.Calculate(costing.CalculationInput{
			MaterialType:          r.MaterialType,
			DefaultWeightGrams:    r.DefaultWeightGrams,
			DefaultPrintTimeHours: r.DefaultPrintTimeHours,
			BatchSize:             batch,
			TargetMarginPercent:   margin,
			Components:            compByProduct[r.ID],
			PackagingItems:        pkgByProduct[r.ID],
			ShopConfig:            sCfgInput,
		})

		if err := db.WithContext(ctx).Table("products").
			Where("id = ?", r.ID).
			Updates(map[string]interface{}{
				"base_hpp":           cb.BaseHPP,
				"base_selling_price": cb.BaseSellingPrice,
				"updated_at":         time.Now(),
			}).Error; err != nil {
			log.Printf("Failed updating product %s (%s): %v", r.ID, r.VariantName, err)
			continue
		}
		updated++
	}

	_ = productRepo
	log.Printf("[Recalculate] Recalculated %d/%d products successfully.", updated, len(rows))
}
