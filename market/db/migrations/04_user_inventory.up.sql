CREATE TABLE user_inventory (
    user_id INT NOT NULL,
    skin_id BIGINT NOT NULL REFERENCES skins(id) ON DELETE RESTRICT,
    acquired_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, skin_id),
    FOREIGN KEY (user_id) REFERENCES users(user_id) ON DELETE CASCADE
);
