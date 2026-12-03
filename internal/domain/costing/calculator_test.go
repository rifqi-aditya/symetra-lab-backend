package costing

import (
	"testing"
)

func TestCalculate_DefaultValues(t *testing.T) {
	input := CalculationInput{
		MaterialType:          "PLA",
		DefaultWeightGrams:    50,
		DefaultPrintTimeHours: 2.0,
		TargetMarginPercent:   30,
	}

	result := Calculate(input)

	if result.FilamentCost <= 0 {
		t.Errorf("Expected filament cost > 0, got %f", result.FilamentCost)
	}
	if result.ElectricityCost <= 0 {
		t.Errorf("Expected electricity cost > 0, got %f", result.ElectricityCost)
	}
	if result.DepreciationCost <= 0 {
		t.Errorf("Expected depreciation cost > 0, got %f", result.DepreciationCost)
	}
	// With 2 hours print time and default 500/hour maintenance rate:
	if result.MaintenanceCost != 1000.0 {
		t.Errorf("Expected maintenance cost 1000.0 (500*2), got %f", result.MaintenanceCost)
	}
	if result.BaseHPP <= 0 {
		t.Errorf("Expected base HPP > 0, got %f", result.BaseHPP)
	}
	if result.BaseSellingPrice <= result.BaseHPP {
		t.Errorf("Expected base selling price (%f) > base HPP (%f)", result.BaseSellingPrice, result.BaseHPP)
	}
	if result.ShopeeRecommendedPrice <= result.BaseSellingPrice {
		t.Errorf("Expected Shopee recommended price (%f) > base selling price (%f)", result.ShopeeRecommendedPrice, result.BaseSellingPrice)
	}
}

func TestCalculate_WithComponentsAndPackaging(t *testing.T) {
	input := CalculationInput{
		MaterialType:          "PLA",
		DefaultWeightGrams:    10,
		DefaultPrintTimeHours: 1.0,
		TargetMarginPercent:   30,
		Components: []ComponentCostInput{
			{PricePerUnit: 500, Quantity: 4},
		},
		PackingFeeIDR: 2000,
		ShopConfig: &ShopConfigInput{
			FilamentPricePerRoll:    175000,
			FilamentWeightGrams:     1000,
			ElectricityTariffPerKwh: 1700,
			PrinterPowerWatts:       175,
			PrinterPrice:            6800000,
			PrinterLifespanHours:    4000,
			FailureBufferPercent:    0, // simplify exact hand calculation
			MaintenanceRatePerHour:  500,
		},
	}

	result := Calculate(input)

	expectedHardware := 500.0 * 4.0 // 2000 (base cost, no markup)
	if result.HardwareCost != expectedHardware {
		t.Errorf("Expected hardware cost %f, got %f", expectedHardware, result.HardwareCost)
	}
	if result.PackagingCost != 2000 {
		t.Errorf("Expected packaging cost 2000, got %f", result.PackagingCost)
	}

	// Print base: filament(1750) + elec(297.5) + dep(1700) + maint(500) = 4247.5
	// Marginable HPP = printBase(4247.5) + hardware(2000) = 6247.5
	// Total BaseHPP = 6247.5 + packing(2000) = 8247.5
	if result.BaseHPP != 8247.5 {
		t.Errorf("Expected BaseHPP 8247.5, got %f", result.BaseHPP)
	}

	// Gross margin 30% on marginable ONLY, packing added after without margin:
	// (6247.5 / 0.70) + 2000 = 8925 + 2000 = 10925 -> ceil to 50 = 10950
	if result.BaseSellingPrice != 10950 {
		t.Errorf("Expected BaseSellingPrice 10950, got %f", result.BaseSellingPrice)
	}
}

func TestCalculate_CustomMaintenanceRate(t *testing.T) {
	input := CalculationInput{
		MaterialType:          "PLA",
		DefaultWeightGrams:    50,
		DefaultPrintTimeHours: 3.0,
		TargetMarginPercent:   30,
		ShopConfig: &ShopConfigInput{
			FilamentPricePerRoll:    175000,
			FilamentWeightGrams:     1000,
			ElectricityTariffPerKwh: 1700,
			PrinterPowerWatts:       175,
			PrinterPrice:            6800000,
			PrinterLifespanHours:    4000,
			FailureBufferPercent:    10,
			MaintenanceRatePerHour:  750,
		},
	}

	result := Calculate(input)

	expectedMaint := 750.0 * 3.0 // 2250
	if result.MaintenanceCost != expectedMaint {
		t.Errorf("Expected maintenance cost %f, got %f", expectedMaint, result.MaintenanceCost)
	}
}

func TestCalculateShopeePrice(t *testing.T) {
	t.Run("uses active marketplace fees and rounds up to nearest 50", func(t *testing.T) {
		mp := &MarketplacePlatformInput{
			CommissionPercent:   6.5,
			PromoFeePercent:     2.0,
			FreeShippingPercent: 4.0, // total = 12.5%
			OrderFeeIDR:         1250,
			IsActive:            true,
		}
		// (10000 + 1250) / (1 - 0.125) = 11250 / 0.875 = 12857.1428... -> ceil to 50 = 12900
		got := CalculateShopeePrice(10000, mp)
		if got != 12900 {
			t.Errorf("expected 12900, got %f", got)
		}
	})

	t.Run("respects explicit zero fees and zero order fee on active platform", func(t *testing.T) {
		mp := &MarketplacePlatformInput{
			CommissionPercent:   0,
			PromoFeePercent:     0,
			FreeShippingPercent: 0,
			OrderFeeIDR:         0,
			IsActive:            true,
		}
		// (10010 + 0) / 1.0 = 10010 -> ceil to 50 = 10050
		got := CalculateShopeePrice(10010, mp)
		if got != 10050 {
			t.Errorf("expected 10050, got %f", got)
		}
	})

	t.Run("returns 0 when base selling price is zero or negative", func(t *testing.T) {
		mp := &MarketplacePlatformInput{
			CommissionPercent:   6.5,
			PromoFeePercent:     2.0,
			FreeShippingPercent: 4.0,
			OrderFeeIDR:         1250,
			IsActive:            true,
		}
		if got := CalculateShopeePrice(0, mp); got != 0 {
			t.Errorf("expected 0 for zero price, got %f", got)
		}
		if got := CalculateShopeePrice(-500, mp); got != 0 {
			t.Errorf("expected 0 for negative price, got %f", got)
		}
	})

	t.Run("falls back to 14% + 1250 when platform is nil or inactive", func(t *testing.T) {
		// (10000 + 1250) / 0.86 = 13081.395... -> ceil to 50 = 13100
		if got := CalculateShopeePrice(10000, nil); got != 13100 {
			t.Errorf("expected 13100 for nil platform, got %f", got)
		}
		inactive := &MarketplacePlatformInput{
			CommissionPercent: 5,
			OrderFeeIDR:       500,
			IsActive:          false,
		}
		if got := CalculateShopeePrice(10000, inactive); got != 13100 {
			t.Errorf("expected 13100 for inactive platform, got %f", got)
		}
	})

	t.Run("guards against fee percent >= 90% or negative by using default 14%", func(t *testing.T) {
		extreme := &MarketplacePlatformInput{
			CommissionPercent:   50,
			PromoFeePercent:     30,
			FreeShippingPercent: 20, // 100%
			OrderFeeIDR:         1250,
			IsActive:            true,
		}
		got := CalculateShopeePrice(10000, extreme)
		if got != 13100 {
			t.Errorf("expected fallback 13100 for >=90%% fee, got %f", got)
		}
	})
}
