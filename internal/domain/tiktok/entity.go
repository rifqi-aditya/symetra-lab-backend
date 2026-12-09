package tiktok

import (
	"context"
	"errors"
	"time"
)

var (
	ErrShopNotFound     = errors.New("tiktok shop not found")
	ErrAppNotConfig     = errors.New("tiktok app credentials not configured")
	ErrInvalidCallback  = errors.New("invalid tiktok callback parameters")
	ErrNoAuthorizedShop = errors.New("tiktok tidak mengembalikan toko yang terotorisasi")
)

// TikTokShop adalah toko TikTok Shop / Tokopedia yang sudah memberi otorisasi ke app.
// Satu seller (open_id) bisa memiliki beberapa toko dengan token yang sama.
type TikTokShop struct {
	id                    uint64
	shopID                string
	shopCipher            string
	shopName              string
	region                string
	sellerType            string
	openID                string
	accessToken           string
	refreshToken          string
	accessTokenExpiresAt  time.Time
	refreshTokenExpiresAt time.Time
	createdAt             time.Time
	updatedAt             time.Time
}

func ReconstructShop(
	id uint64,
	shopID, shopCipher, shopName, region, sellerType, openID, accessToken, refreshToken string,
	accessExpires, refreshExpires, createdAt, updatedAt time.Time,
) *TikTokShop {
	return &TikTokShop{
		id: id, shopID: shopID, shopCipher: shopCipher, shopName: shopName, region: region,
		sellerType: sellerType, openID: openID, accessToken: accessToken, refreshToken: refreshToken,
		accessTokenExpiresAt: accessExpires, refreshTokenExpiresAt: refreshExpires,
		createdAt: createdAt, updatedAt: updatedAt,
	}
}

func (s *TikTokShop) ID() uint64                       { return s.id }
func (s *TikTokShop) ShopID() string                   { return s.shopID }
func (s *TikTokShop) ShopCipher() string               { return s.shopCipher }
func (s *TikTokShop) ShopName() string                 { return s.shopName }
func (s *TikTokShop) Region() string                   { return s.region }
func (s *TikTokShop) SellerType() string               { return s.sellerType }
func (s *TikTokShop) OpenID() string                   { return s.openID }
func (s *TikTokShop) AccessToken() string              { return s.accessToken }
func (s *TikTokShop) RefreshToken() string             { return s.refreshToken }
func (s *TikTokShop) AccessTokenExpiresAt() time.Time  { return s.accessTokenExpiresAt }
func (s *TikTokShop) RefreshTokenExpiresAt() time.Time { return s.refreshTokenExpiresAt }
func (s *TikTokShop) CreatedAt() time.Time             { return s.createdAt }
func (s *TikTokShop) UpdatedAt() time.Time             { return s.updatedAt }

func (s *TikTokShop) IsTokenExpired() bool {
	return time.Now().Add(5 * time.Minute).After(s.accessTokenExpiresAt)
}

func (s *TikTokShop) UpdateTokens(access, refresh string, accessExpires, refreshExpires time.Time) {
	s.accessToken = access
	s.refreshToken = refresh
	s.accessTokenExpiresAt = accessExpires
	s.refreshTokenExpiresAt = refreshExpires
	s.updatedAt = time.Now()
}

// TikTokOrderItem merepresentasikan satu SKU dalam pesanan Tokopedia/TikTok Shop (sudah diagregasi qty-nya).
type TikTokOrderItem struct {
	ProductID   string
	SkuID       string
	ProductName string
	SKU         string
	Quantity    int
	UnitPrice   float64
}

// TikTokOrder merepresentasikan pesanan Tokopedia/TikTok Shop yang siap disimpan ke tabel orders terpadu.
type TikTokOrder struct {
	OrderID         string
	ShopID          string
	RawStatus       string
	BuyerUserID     string
	CustomerName    string
	BuyerMessage    string
	CancelReason    string
	ShippingCarrier string
	TrackingNumber  string
	GrossAmount        float64
	SellerDiscount     float64
	HasSettlement      bool
	IsSettled          bool
	ChannelFee         float64
	CommissionFee      float64
	ServiceFee         float64
	ShippingServiceFee float64
	OrderProcessingFee float64
	TransactionFee     float64
	TaxAmount          float64
	EscrowAmount       float64
	CreateTime         time.Time
	UpdateTime      time.Time
	PaidAt          *time.Time
	ShipByDateTime  *time.Time
	Items           []TikTokOrderItem
}

type Repository interface {
	FindShop(ctx context.Context, shopID string) (*TikTokShop, error)
	FindDefaultShop(ctx context.Context) (*TikTokShop, error)
	FindAllShops(ctx context.Context) ([]*TikTokShop, error)
	SaveShop(ctx context.Context, shop *TikTokShop) error
	SaveOrder(ctx context.Context, o *TikTokOrder) error
	FindUnsettledOrderNumbers(ctx context.Context, limit int) ([]string, error)
	SyncCashLedger(ctx context.Context) error
}
