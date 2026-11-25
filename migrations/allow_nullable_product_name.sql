-- ==============================================================================
-- MIGRATION: ALLOW NULLABLE PRODUCT NAME (Symetra Lab)
-- - Variant table (public.products) uses variant_name while master listing uses
--   parent_products.name.
-- - Drops NOT NULL constraint and sets default '' on products.name so variant
--   creation never fails on legacy column constraint.
-- ==============================================================================

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_schema = 'public' AND table_name = 'products' AND column_name = 'name'
    ) THEN
        ALTER TABLE public.products ALTER COLUMN name DROP NOT NULL;
        ALTER TABLE public.products ALTER COLUMN name SET DEFAULT '';
    END IF;
END $$;
