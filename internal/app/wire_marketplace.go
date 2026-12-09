package app

import (
	"gorm.io/gorm"

	"symetra-lab-backend-v2/config"
	"symetra-lab-backend-v2/internal/delivery/http/handler"
	"symetra-lab-backend-v2/internal/domain/finance"
	postgresRepo "symetra-lab-backend-v2/internal/repository/postgres"
	marketplacecredUC "symetra-lab-backend-v2/internal/usecase/marketplacecred"
	productUC "symetra-lab-backend-v2/internal/usecase/product"
	shopeeUC "symetra-lab-backend-v2/internal/usecase/shopee"
	tiktokUC "symetra-lab-backend-v2/internal/usecase/tiktok"
	pkgShopee "symetra-lab-backend-v2/pkg/shopee"
)

type MarketplaceModule struct {
	ShopeeHandler          *handler.ShopeeHandler
	TikTokHandler          *handler.TikTokHandler
	MarketplaceCredHandler *handler.MarketplaceCredHandler
	ShopeeUseCases         *shopeeUC.ShopeeUseCases
	MarketplaceCredUseCase *marketplacecredUC.UseCase
}

// WireShopeeUseCases merakit instance ShopeeUseCases lengkap dengan seluruh dependensinya
func WireShopeeUseCases(
	db *gorm.DB,
	cfg *config.Config,
	productModule *ProductModule,
	financeRepo finance.Repository,
) (*shopeeUC.ShopeeUseCases, *marketplacecredUC.UseCase) {
	shopeeRepo := postgresRepo.NewShopeeRepository(db)

	shopeeClient := pkgShopee.NewClient(
		cfg.ShopeePartnerID,
		cfg.ShopeePartnerKey,
		cfg.ShopeeIsProduction,
		cfg.ShopeeRedirectURL,
	)

	costCalculator := productUC.NewCostCalculator(
		productModule.ShopConfigRepo,
		productModule.MachineRepo,
		productModule.ComponentRepo,
		productModule.PackagingRepo,
	)
	skuMatcher := productUC.NewSKUMatcher(productModule.ProductRepo, costCalculator, shopeeRepo)
	processShopeeOrderUC := shopeeUC.NewProcessShopeeOrderUseCase(shopeeRepo, skuMatcher, financeRepo)
	linkShopeeSKUUC := shopeeUC.NewLinkShopeeSKUUseCase(shopeeRepo, financeRepo)
	recalcShopeeFinancesUC := shopeeUC.NewRecalculateFinancesUseCase(shopeeRepo, financeRepo)

	shopeeUseCases := shopeeUC.NewShopeeUseCases(
		cfg,
		shopeeRepo,
		shopeeClient,
		financeRepo,
		processShopeeOrderUC,
		linkShopeeSKUUC,
		recalcShopeeFinancesUC,
	)

	credRepo := postgresRepo.NewMarketplaceCredentialRepository(db, cfg.EncryptionKey)
	credUC := marketplacecredUC.NewUseCase(credRepo, cfg)

	shopeeUseCases.WithCredUseCase(credUC)

	return shopeeUseCases, credUC
}

func wireMarketplaceModule(
	db *gorm.DB,
	cfg *config.Config,
	productModule *ProductModule,
	financeRepo finance.Repository,
) *MarketplaceModule {
	shopeeUseCases, credUC := WireShopeeUseCases(db, cfg, productModule, financeRepo)

	credHandler := handler.NewMarketplaceCredHandler(credUC)
	shopeeHandler := handler.NewShopeeHandler(cfg, shopeeUseCases)
	shopeeHandler.WithCredUseCase(credUC)

	tiktokUseCases := tiktokUC.NewTikTokUseCases(postgresRepo.NewTikTokRepository(db), credUC)
	tiktokHandler := handler.NewTikTokHandler(cfg, tiktokUseCases, credUC)

	return &MarketplaceModule{
		ShopeeHandler:          shopeeHandler,
		TikTokHandler:          tiktokHandler,
		MarketplaceCredHandler: credHandler,
		ShopeeUseCases:         shopeeUseCases,
		MarketplaceCredUseCase: credUC,
	}
}
