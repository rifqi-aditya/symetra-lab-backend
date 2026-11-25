-- ==============================================================================
-- MIGRATION: CLEANUP REDUNDANT PRODUCT USER_ID & SINGLE-TENANT LIBERATION
-- - Drops redundant user_id column from public.products (now child variant table)
-- - Drops any lingering foreign key constraints on products.user_id
-- - Sets default fallback '00000000-0000-0000-0000-000000000001'::uuid and
--   allows NULL on user_id across workshop tables so operational writes never fail
--   due to auth/user_id mismatches in single-tenant workshop environment.
-- ==============================================================================

-- 1. Hapus Foreign Key constraint pada products.user_id jika ada
DO $$
DECLARE r RECORD;
BEGIN
    FOR r IN (
        SELECT constraint_name 
        FROM information_schema.table_constraints 
        WHERE table_schema = 'public' 
          AND table_name = 'products' 
          AND constraint_type = 'FOREIGN KEY'
          AND constraint_name LIKE '%user_id%'
    ) LOOP
        EXECUTE 'ALTER TABLE public.products DROP CONSTRAINT ' || quote_ident(r.constraint_name);
    END LOOP;
END $$;

-- 2. Hapus kolom user_id dari tabel products jika masih ada
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_schema = 'public' AND table_name = 'products' AND column_name = 'user_id'
    ) THEN
        ALTER TABLE public.products DROP COLUMN user_id;
    END IF;
END $$;

-- 3. Pembebasan Single-Tenant: Pastikan kolom user_id di parent_products tidak memblokir insert
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_schema = 'public' AND table_name = 'parent_products' AND column_name = 'user_id'
    ) THEN
        ALTER TABLE public.parent_products ALTER COLUMN user_id DROP NOT NULL;
        ALTER TABLE public.parent_products ALTER COLUMN user_id SET DEFAULT '00000000-0000-0000-0000-000000000001'::uuid;
    END IF;
END $$;

-- 4. Pastikan tabel operasional workshop lainnya memiliki fallback default user_id dan tidak blocking
DO $$
DECLARE
    t TEXT;
    tbls TEXT[] := ARRAY[
        'orders',
        'product_categories',
        'filaments',
        'spools',
        'printers',
        'components',
        'packaging_items',
        'shop_configs',
        'marketplace_credentials',
        'cash_accounts',
        'finance_transactions'
    ];
BEGIN
    FOREACH t IN ARRAY tbls LOOP
        IF EXISTS (
            SELECT 1 FROM information_schema.columns 
            WHERE table_schema = 'public' AND table_name = t AND column_name = 'user_id'
        ) THEN
            EXECUTE format('ALTER TABLE public.%I ALTER COLUMN user_id DROP NOT NULL;', t);
            EXECUTE format('ALTER TABLE public.%I ALTER COLUMN user_id SET DEFAULT ''00000000-0000-0000-0000-000000000001''::uuid;', t);
        END IF;
    END LOOP;
END $$;
