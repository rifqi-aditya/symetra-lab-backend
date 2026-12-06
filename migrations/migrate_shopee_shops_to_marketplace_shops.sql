-- Migration: migrate_shopee_shops_to_marketplace_shops.sql
-- Menyalin data toko Shopee dari public.shops ke tabel terpadu public.marketplace_shops.
-- Tabel public.shops dibiarkan sementara sebagai backup sebelum dihapus setelah verifikasi stabil.

INSERT INTO public.marketplace_shops (
    platform,
    external_shop_id,
    shop_name,
    region,
    access_token,
    refresh_token,
    access_token_expires_at,
    refresh_token_expires_at,
    metadata,
    created_at,
    updated_at
)
SELECT
    'SHOPEE',
    shop_id::text,
    shop_name,
    region,
    access_token,
    refresh_token,
    access_token_expires_at,
    refresh_token_expires_at,
    '{}'::jsonb,
    COALESCE(created_at, now()),
    COALESCE(updated_at, now())
FROM public.shops
ON CONFLICT (platform, external_shop_id) DO UPDATE SET
    shop_name = EXCLUDED.shop_name,
    region = EXCLUDED.region,
    access_token = EXCLUDED.access_token,
    refresh_token = EXCLUDED.refresh_token,
    access_token_expires_at = EXCLUDED.access_token_expires_at,
    refresh_token_expires_at = EXCLUDED.refresh_token_expires_at,
    updated_at = EXCLUDED.updated_at;
