package costing

import (
	"math"
	"strings"
)

// Calculate computes the full HPP, margin, and marketplace recommended pricing.
func Calculate(input CalculationInput) ProductCostBreakdown {
	cfg := input.ShopConfig
	if cfg == nil {
		cfg = &ShopConfigInput{
			FilamentPricePerRoll:    175000,
			FilamentWeightGrams:     1000,
			ElectricityTariffPerKwh: 1700,
			PrinterPowerWatts:       175,
			PrinterPrice:            6800000,
			PrinterLifespanHours:    4000,
			FailureBufferPercent:    10,
			MaintenanceRatePerHour:  500,
		}
	}

	// 1. Filament Cost — calculated WITHOUT the buffer multiplier.
	// The buffer amount is isolated into EmergencyFundCost below so it can be
	// allocated to the dedicated Kas Cadangan Risiko cash account.
	filamentCost := 0.0
	if input.DefaultWeightGrams > 0 {
		costPerGram := input.CustomRatePerGram
		if costPerGram <= 0 {
			switch strings.ToUpper(strings.TrimSpace(input.MaterialType)) {
			case "PLA SILK":
				costPerGram = 210
			case "PETG":
				costPerGram = 190
			case "TPU":
				costPerGram = 250
			case "ABS":
				costPerGram = 180
			case "PLA":
				costPerGram = 175
			default:
				if cfg.FilamentWeightGrams > 0 && cfg.FilamentPricePerRoll > 0 {
					costPerGram = cfg.FilamentPricePerRoll / cfg.FilamentWeightGrams
				} else {
					costPerGram = 175
				}
			}
		}
		// Base filament cost (pure material, no buffer).
		filamentCost = input.DefaultWeightGrams * costPerGram
	}

	// 2. Hardware / Components Cost (pure base cost, no separate markup)
	hardwareCost := 0.0
	for _, c := range input.Components {
		hardwareCost += c.PricePerUnit * c.Quantity
	}

	// 3. Packaging Cost
	packagingCost := 0.0
	if input.HasPackagingPreset && input.PackagingPresetTotal > 0 {
		packagingCost = input.PackagingPresetTotal
	} else if len(input.PackagingItems) > 0 {
		for _, pi := range input.PackagingItems {
			packagingCost += pi.UnitCost * pi.QuantityUsed
		}
		if packagingCost == 0 && input.PackingFeeIDR > 0 {
			packagingCost = float64(input.PackingFeeIDR)
		}
	} else if input.PackingFeeIDR > 0 {
		packagingCost = float64(input.PackingFeeIDR)
	}

	// 4. Electricity & Machine Depreciation
	printerWatts := cfg.PrinterPowerWatts
	if input.Machine != nil && input.Machine.AvgPowerWatts > 0 {
		printerWatts = float64(input.Machine.AvgPowerWatts)
	}
	hours := input.DefaultPrintTimeHours
	kwhUsed := (printerWatts / 1000.0) * hours
	electricityCost := kwhUsed * cfg.ElectricityTariffPerKwh

	machinePrice := cfg.PrinterPrice
	lifespanHours := cfg.PrinterLifespanHours
	if input.Machine != nil {
		if input.Machine.TotalPurchaseCost > 0 {
			machinePrice = input.Machine.TotalPurchaseCost
		}
		if input.Machine.LifespanHours > 0 {
			lifespanHours = input.Machine.LifespanHours
		}
	}
	depreciationPerHour := 0.0
	if lifespanHours > 0 {
		depreciationPerHour = machinePrice / lifespanHours
		if depreciationPerHour < 0 {
			depreciationPerHour = 0
		}
	}
	depreciationCost := depreciationPerHour * hours

	// Maintenance Cost: dynamic based on fleet rate per hour
	maintRate := cfg.MaintenanceRatePerHour
	var maintenanceCost float64
	if maintRate > 0 {
		maintenanceCost = RoundTwo(maintRate * hours)
	} else {
		maintenanceCost = RoundTwo(depreciationCost * 0.5)
	}

	// 5. Base HPP & Failure Buffer (aligned with Frontend: buffer on print costs; components subject to margin; packaging excluded from margin)
	printBase := filamentCost + electricityCost + depreciationCost + maintenanceCost
	emergencyFundCost := printBase * (cfg.FailureBufferPercent / 100.0)
	hppMarginable := printBase + emergencyFundCost + hardwareCost
	baseHPP := hppMarginable + packagingCost
	if baseHPP == 0 && input.BaseHPP > 0 {
		baseHPP = input.BaseHPP
		hppMarginable = baseHPP
	}

	// 6. Target Profit & Selling Price (Gross Margin on print+buffer+components, packaging added without margin)
	marginPercent := input.TargetMarginPercent
	if marginPercent <= 0 {
		marginPercent = 30
	}
	effectiveMargin := float64(marginPercent)
	if effectiveMargin >= 100 {
		effectiveMargin = 99
	}
	rawSellingPrice := (hppMarginable / (1.0 - effectiveMargin/100.0)) + packagingCost
	baseSellingPrice := math.Ceil(rawSellingPrice/50.0) * 50.0
	targetProfit := baseSellingPrice - baseHPP
	if input.BaseSellingPrice > 0 && input.BaseSellingPrice > baseHPP {
		baseSellingPrice = input.BaseSellingPrice
		targetProfit = baseSellingPrice - baseHPP
	}

	// 7. Shopee Recommended Price
	shopeeRecommended := CalculateShopeePrice(baseSellingPrice, input.Marketplace)

	return ProductCostBreakdown{
		FilamentCost:           RoundTwo(filamentCost),
		EmergencyFundCost:      RoundTwo(emergencyFundCost),
		HardwareCost:           RoundTwo(hardwareCost),
		PackagingCost:          RoundTwo(packagingCost),
		ElectricityCost:        RoundTwo(electricityCost),
		MaintenanceCost:        maintenanceCost,
		DepreciationCost:       RoundTwo(depreciationCost),
		BaseHPP:                RoundTwo(baseHPP),
		TargetMarginPercent:    marginPercent,
		TargetProfitIDR:        RoundTwo(targetProfit),
		BaseSellingPrice:       RoundTwo(baseSellingPrice),
		ShopeeRecommendedPrice: RoundTwo(shopeeRecommended),
	}
}

// CalculateShopeePrice grosses up a base selling price with active Shopee fees
// and rounds up to the nearest Rp 50.
func CalculateShopeePrice(baseSellingPrice float64, mp *MarketplacePlatformInput) float64 {
	if baseSellingPrice <= 0 {
		return 0
	}

	totalFeePercent := 0.14
	flatFee := 1250.0
	if mp != nil && mp.IsActive {
		pFees := (mp.CommissionPercent + mp.PromoFeePercent + mp.FreeShippingPercent) / 100.0
		if pFees >= 0 && pFees < 0.9 {
			totalFeePercent = pFees
		}
		if mp.OrderFeeIDR >= 0 {
			flatFee = mp.OrderFeeIDR
		}
	}

	raw := (baseSellingPrice + flatFee) / (1.0 - totalFeePercent)
	return RoundTwo(math.Ceil(raw/50.0) * 50.0)
}
