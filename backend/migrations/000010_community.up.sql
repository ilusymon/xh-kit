ALTER TABLE note
    ADD COLUMN from_meal_id BIGINT NULL,
    ADD FOREIGN KEY (household_id, from_meal_id) REFERENCES meal(household_id, id),
    ADD COLUMN hidden_at DATETIME(6) NULL,
    ADD INDEX note_visible_feed (hidden_at, published_at DESC, id DESC);

UPDATE note n JOIN cook_run cr ON cr.id = n.from_run_id SET n.from_meal_id = cr.meal_id;

ALTER TABLE note_comment
    ADD COLUMN request_id BINARY(16) NULL,
    ADD UNIQUE INDEX comment_request (author_id, request_id),
    ADD COLUMN hidden_at DATETIME(6) NULL;
