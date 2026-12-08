package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"symetra-lab-backend-v2/config"
	postgresRepo "symetra-lab-backend-v2/internal/repository/postgres"
	credUC "symetra-lab-backend-v2/internal/usecase/marketplacecred"
	tiktokUC "symetra-lab-backend-v2/internal/usecase/tiktok"
)

// Pemetaan Product ID Tokopedia -> SKU katalog products (untuk pesanan historis yg seller_sku-nya kosong).
// 3 produk lain (Toothless, Infinity NADO, Keyboard Fidget) dibiarkan kosong -> masuk sebagai UNMAPPED.
var historicalProductSKUMap = map[string]string{
	"1737940986077021572": "TLS-BAT1865-2S",   // Box Baterai 18650 2 Slot
	"1737263678027629956": "TOY-BOXBEYX-V1",   // Box BeyBlade 3 Slot
	"1737290836595869060": "FDG-ROTARY-STD",   // Gantungan Kunci Mesin Rotary Engine
	"1737941475805529476": "TLS-KARAMBIT-CUT", // Cutter Lipat Karambit
	"1737324383845516676": "DIO-STCKLFT-5",    // Rak Display Diecast 1:64 (5 Stack)
	"1738301309649192324": "TLS-BAT1865-4S",   // Box Baterai 18650 4 Slot (Model 1)
	"1738397503213569412": "TLS-BAT1865-4S",   // Box Baterai 18650 4 Slot (Model 2)
	"1737949266194171268": "KEY-ORCA-STD",     // Gantungan Kunci Paus Orca
	"1737324203011507588": "DIO-HYDLIFT-V2",   // Miniatur Car Lift 1:64
}

func main() {
	days := flag.Int("days", 90, "Jumlah hari ke belakang untuk impor pesanan Tokopedia")
	flag.Parse()

	cfg := config.Load()
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  cfg.DatabaseURL,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Error),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "DB error: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()
	credRepo := postgresRepo.NewMarketplaceCredentialRepository(db, cfg.EncryptionKey)
	cUC := credUC.NewUseCase(credRepo, cfg)
	tRepo := postgresRepo.NewTikTokRepository(db)
	tUC := tiktokUC.NewTikTokUseCases(tRepo, cUC)

	fmt.Printf("Memulai impor pesanan Tokopedia %d hari terakhir dengan Finance API v202501 & 8 SKU terverifikasi...\n", *days)
	count, err := tUC.SyncOrdersWithSKUMap(ctx, "", *days, historicalProductSKUMap)
	if err != nil {
		fmt.Fprintf(os.Stderr, "SyncOrdersWithSKUMap error (synced %d): %v\n", count, err)
		os.Exit(1)
	}
	fmt.Printf("Selesai! %d pesanan Tokopedia berhasil disimpan ke orders + 8 pos kas tersinkronisasi.\n", count)
}
