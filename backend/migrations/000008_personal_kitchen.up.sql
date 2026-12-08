ALTER TABLE household
    ADD COLUMN is_personal BOOLEAN NOT NULL DEFAULT FALSE COMMENT '是否为账号专属个人小灶' CHECK (is_personal IN (0, 1)),
    ADD COLUMN personal_owner_slot BIGINT GENERATED ALWAYS AS (IF(is_personal AND dissolved_at IS NULL, owner_id, NULL)) VIRTUAL COMMENT '每账号唯一有效个人小灶标记',
    ADD UNIQUE INDEX household_one_personal (personal_owner_slot);
