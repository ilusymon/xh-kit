CREATE TABLE business_session (
    user_id BIGINT PRIMARY KEY,
    token_hash BINARY(32) NOT NULL UNIQUE,
    expires_at DATETIME(6) NOT NULL,
    FOREIGN KEY (user_id) REFERENCES app_user(id)
) ENGINE=InnoDB;
