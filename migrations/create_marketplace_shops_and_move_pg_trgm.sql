-- Migration: create_marketplace_shops_and_move_pg_trgm.sql
-- 1. Pindahkan extension pg_trgm dari public ke extensions
CREATE SCHEMA IF NOT EXISTS extensions;
ALTER EXTENSION pg_trgm SET SCHEMA extensions;

-- 2. Tabel terpadu marketplace_shops untuk semua platform (SHOPEE, TOKOPEDIA, dll.)
CREATE TABLE IF NOT EXISTS public.marketplace_shops (
    id BIGSERIAL PRIMARY KEY,
    platform VARCHAR(30) NOT NULL,
    external_shop_id TEXT NOT NULL,
    shop_name TEXT,
    region VARCHAR(10),
    access_token TEXT NOT NULL,
    refresh_token TEXT NOT NULL,
    access_token_expires_at TIMESTAMPTZ,
    refresh_token_expires_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_marketplace_shops_platform_external_id UNIQUE (platform, external_shop_id)
);

CREATE INDEX IF NOT EXISTS idx_marketplace_shops_platform ON public.marketplace_shops(platform);
