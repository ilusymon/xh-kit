ALTER TABLE household
    ADD COLUMN owner_id BIGINT COMMENT '创建人用户ID',
    ADD COLUMN dissolved_at DATETIME(6) COMMENT '解散时间，空表示有效',
    ADD CONSTRAINT fk_household_owner FOREIGN KEY (owner_id) REFERENCES app_user (id),
    ADD CONSTRAINT chk_household_dissolved_at CHECK (dissolved_at >= created_at);

UPDATE household h
SET owner_id = (
    SELECT m.user_id
    FROM household_member m
    WHERE m.household_id = h.id
    ORDER BY (m.left_at IS NOT NULL) ASC, m.joined_at ASC, m.user_id ASC
    LIMIT 1
)
WHERE h.owner_id IS NULL;
