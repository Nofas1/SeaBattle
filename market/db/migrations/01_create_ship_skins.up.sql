CREATE TABLE ship_skins (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    ship_type TEXT NOT NULL,
    image_url TEXT NOT NULL,
    price BIGINT NOT NULL CHECK (price >= 0),
    is_available BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ship_skins_available_idx
    ON ship_skins (id)
    WHERE is_available = TRUE;
