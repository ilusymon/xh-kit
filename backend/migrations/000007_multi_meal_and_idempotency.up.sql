ALTER TABLE meal
    DROP INDEX meal_one_open,
    DROP COLUMN open_slot,
    MODIFY COLUMN service_date DATE NULL COMMENT '上海时区的用餐日期，草稿可为空',
    MODIFY COLUMN target_at DATETIME(6) NULL COMMENT '目标开饭时间，未排灶时可为空',
    ADD COLUMN status VARCHAR(16) NOT NULL DEFAULT 'draft' COMMENT '餐次状态：draft、pending、completed',
    ADD COLUMN meal_type VARCHAR(16) NULL COMMENT '餐别：breakfast、lunch、dinner、snack',
    ADD COLUMN completed_at DATETIME(6) NULL COMMENT '餐次完成结算时间';

UPDATE meal m
LEFT JOIN (
    SELECT meal_id, MAX(ended_at) AS finished_at
    FROM cook_run
    WHERE state = 'finished'
    GROUP BY meal_id
) cr ON cr.meal_id = m.id
SET m.meal_type = CASE
        WHEN m.target_at IS NULL THEN 'dinner'
        WHEN TIME(m.target_at + INTERVAL 8 HOUR) < '10:30:00' THEN 'breakfast'
        WHEN TIME(m.target_at + INTERVAL 8 HOUR) < '15:00:00' THEN 'lunch'
        WHEN TIME(m.target_at + INTERVAL 8 HOUR) < '21:30:00' THEN 'dinner'
        ELSE 'snack'
    END,
    m.status = CASE
        WHEN cr.finished_at IS NOT NULL OR m.closed_at IS NOT NULL THEN 'completed'
        ELSE 'pending'
    END,
    m.completed_at = CASE
        WHEN cr.finished_at IS NOT NULL THEN GREATEST(cr.finished_at, m.created_at)
        WHEN m.closed_at IS NOT NULL THEN GREATEST(m.closed_at, m.created_at)
        ELSE NULL
    END,
    m.closed_at = CASE
        WHEN cr.finished_at IS NOT NULL AND m.closed_at IS NULL THEN GREATEST(cr.finished_at, m.created_at)
        ELSE m.closed_at
    END;

ALTER TABLE meal
    ADD COLUMN draft_slot TINYINT GENERATED ALWAYS AS (IF(status = 'draft', 1, NULL)) VIRTUAL COMMENT '每家唯一草稿标记，草稿为1，其余为NULL',
    ADD UNIQUE INDEX meal_one_draft (household_id, draft_slot),
    ADD INDEX meal_by_status_day (household_id, status, service_date, id),
    ADD CONSTRAINT chk_meal_status CHECK (status IN ('draft','pending','completed')),
    ADD CONSTRAINT chk_meal_type CHECK (meal_type IN ('breakfast','lunch','dinner','snack')),
    ADD CONSTRAINT chk_meal_schedule CHECK (status = 'draft' OR (service_date IS NOT NULL AND meal_type IS NOT NULL)),
    ADD CONSTRAINT chk_meal_completed_at CHECK ((status = 'completed') = (completed_at IS NOT NULL)),
    ADD CONSTRAINT chk_meal_completed_after_create CHECK (completed_at IS NULL OR completed_at >= created_at);

CREATE OR REPLACE VIEW v_shopping_list AS
WITH demand AS (
    SELECT m.household_id, m.id AS meal_id, i.id AS ingredient_id, i.name, i.shop_category,
           ri.unit, ri.quantity * m.diners / r.base_servings AS amount, ri.quantity_text,
           r.name AS dish_name
    FROM meal m
    JOIN meal_dish d ON d.meal_id = m.id
    JOIN recipe r ON r.id = d.recipe_id AND r.archived_at IS NULL
    JOIN recipe_ingredient ri ON ri.recipe_id = r.id
    JOIN ingredient i ON i.id = ri.ingredient_id AND NOT i.skip_shopping
    WHERE m.status IN ('draft', 'pending')
), by_unit AS (
    SELECT household_id, meal_id, ingredient_id, name, shop_category, unit, SUM(amount) AS quantity
    FROM demand GROUP BY household_id, meal_id, ingredient_id, name, shop_category, unit
), distinct_texts AS (
    SELECT DISTINCT meal_id, ingredient_id, unit, quantity_text
    FROM demand WHERE quantity_text IS NOT NULL
), unit_texts AS (
    SELECT meal_id, ingredient_id, unit, JSON_ARRAYAGG(quantity_text) AS texts
    FROM distinct_texts GROUP BY meal_id, ingredient_id, unit
), automatic AS (
    SELECT b.household_id, b.meal_id, b.ingredient_id, b.name, b.shop_category,
           JSON_ARRAYAGG(JSON_MERGE_PATCH(
               JSON_OBJECT('unit', b.unit), JSON_OBJECT('quantity', b.quantity, 'texts', t.texts)
           )) AS amounts
    FROM by_unit b LEFT JOIN unit_texts t USING (meal_id, ingredient_id, unit)
    GROUP BY b.household_id, b.meal_id, b.ingredient_id, b.name, b.shop_category
), distinct_sources AS (
    SELECT DISTINCT meal_id, ingredient_id, dish_name FROM demand
), sources AS (
    SELECT meal_id, ingredient_id, JSON_ARRAYAGG(dish_name) AS dishes
    FROM distinct_sources GROUP BY meal_id, ingredient_id
)
SELECT a.household_id, a.meal_id, 'ingredient' AS item_type, a.ingredient_id AS item_id,
       a.name AS label, a.shop_category, a.amounts, s.dishes,
       (p.ingredient_id IS NOT NULL) AS is_pantry, (c.checked_at IS NOT NULL) AS is_checked
FROM automatic a JOIN sources s USING (meal_id, ingredient_id)
LEFT JOIN household_pantry p ON p.household_id = a.household_id AND p.ingredient_id = a.ingredient_id
LEFT JOIN shopping_check c ON c.meal_id = a.meal_id AND c.ingredient_id = a.ingredient_id
UNION ALL
SELECT e.household_id, e.meal_id, 'extra', e.id, e.label, NULL, JSON_ARRAY(), JSON_ARRAY(),
       FALSE, (e.checked_at IS NOT NULL)
FROM shopping_extra e JOIN meal m ON m.id = e.meal_id WHERE m.status IN ('draft', 'pending');

CREATE TABLE household_request (
    household_id BIGINT NOT NULL COMMENT '家庭ID',
    request_id BINARY(16) NOT NULL COMMENT '客户端请求幂等键，16字节UUID',
    operation VARCHAR(32) NOT NULL COMMENT '业务操作标识' CHECK (trim(operation) <> ''),
    actor_id BIGINT NOT NULL COMMENT '发起成员用户ID',
    target_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '目标资源标识',
    request_hash BINARY(32) NOT NULL COMMENT '业务请求参数SHA-256摘要',
    status_code SMALLINT NOT NULL COMMENT '首次成功HTTP状态码' CHECK (status_code IN (200, 201)),
    response_message VARCHAR(128) NOT NULL COMMENT '首次成功响应提示',
    response_data JSON NOT NULL COMMENT '首次成功响应data载荷',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '首次提交时间',
    PRIMARY KEY (household_id, request_id),
    FOREIGN KEY (household_id, actor_id) REFERENCES household_member (household_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='家庭写操作幂等记录';
