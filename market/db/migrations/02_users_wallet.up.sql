DO $$
BEGIN
    IF to_regclass('ship_skins') IS NOT NULL AND to_regclass('skins') IS NULL THEN
        ALTER TABLE ship_skins RENAME TO skins;
    END IF;

    IF to_regclass('skins') IS NOT NULL
       AND EXISTS (
           SELECT 1
           FROM pg_attribute
           WHERE attrelid = to_regclass('skins')
             AND attname = 'image_url'
             AND NOT attisdropped
       )
       AND NOT EXISTS (
           SELECT 1
           FROM pg_attribute
           WHERE attrelid = to_regclass('skins')
             AND attname = 'background_image'
             AND NOT attisdropped
       ) THEN
        ALTER TABLE skins RENAME COLUMN image_url TO background_image;
    END IF;
END $$;

CREATE TABLE users_wallet (
    user_id INT PRIMARY KEY REFERENCES users(user_id) ON DELETE CASCADE,
    balance BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
