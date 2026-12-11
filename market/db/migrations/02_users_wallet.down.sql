DROP TABLE IF EXISTS users_wallet;

DO $$
BEGIN
    IF to_regclass('skins') IS NOT NULL
       AND EXISTS (
           SELECT 1
           FROM pg_attribute
           WHERE attrelid = to_regclass('skins')
             AND attname = 'background_image'
             AND NOT attisdropped
       )
       AND NOT EXISTS (
           SELECT 1
           FROM pg_attribute
           WHERE attrelid = to_regclass('skins')
             AND attname = 'image_url'
             AND NOT attisdropped
       ) THEN
        ALTER TABLE skins RENAME COLUMN background_image TO image_url;
    END IF;

    IF to_regclass('skins') IS NOT NULL AND to_regclass('ship_skins') IS NULL THEN
        ALTER TABLE skins RENAME TO ship_skins;
    END IF;
END $$;
