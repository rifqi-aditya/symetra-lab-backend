-- ==============================================================================
-- MIGRATION: DROP REDUNDANT PRODUCT NAME COLUMN (Symetra Lab)
-- - Drops legacy index on products.name if exists
-- - Drops redundant 'name' column from public.products table
-- - Ensures single source of truth:
--   Master product name: parent_products.name
--   Variant designation: products.variant_name
-- ==============================================================================

-- 1. Hapus index trigram lama pada products.name jika ada
DROP INDEX IF EXISTS public.idx_products_name_trgm;

-- 2. Hapus index pencarian pada variant_name jika belum ada (opsional untuk performa)
CREATE INDEX IF NOT EXISTS idx_products_variant_name ON public.products(variant_name);

-- 3. Hapus kolom redundan 'name' dari tabel products
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_schema = 'public' AND table_name = 'products' AND column_name = 'name'
    ) THEN
        ALTER TABLE public.products DROP COLUMN name CASCADE;
    END IF;
END $$;
