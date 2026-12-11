CREATE TABLE user_purchase_history (
    id BIGSERIAL PRIMARY KEY,
    user_id INT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    skin_id BIGINT NOT NULL REFERENCES skins(id) ON DELETE RESTRICT,
    price_paid BIGINT NOT NULL CHECK (price_paid >= 0),
    purchase_date TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX user_purchase_history_user_date_idx
    ON user_purchase_history (user_id, purchase_date DESC);
