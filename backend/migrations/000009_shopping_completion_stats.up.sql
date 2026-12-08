-- V9: 手动完成餐次冻结快照、采购清单分享、餐后记录卡分享及统一统计视图

CREATE TABLE meal_completion_dish (
    household_id BIGINT NOT NULL COMMENT '家庭ID',
    meal_id BIGINT NOT NULL COMMENT '已完成餐次ID',
    recipe_id BIGINT NOT NULL COMMENT '原菜谱ID',
    position INTEGER NOT NULL COMMENT '完成时的菜单顺序' CHECK (position > 0),
    added_by BIGINT NOT NULL COMMENT '点菜人用户ID',
    added_by_name VARCHAR(128) NOT NULL COMMENT '完成时的点菜人称呼' CHECK (trim(added_by_name) <> ''),
    dish_name VARCHAR(64) NOT NULL COMMENT '完成时的菜名' CHECK (trim(dish_name) <> ''),
    category VARCHAR(16) NOT NULL COMMENT '完成时的菜谱分类' CHECK (category IN ('荤菜','素菜','汤','主食')),
    difficulty VARCHAR(8) NOT NULL COMMENT '完成时的难度' CHECK (difficulty IN ('简单','中等','费事')),
    base_servings SMALLINT NOT NULL COMMENT '完成时的基准人份' CHECK (base_servings BETWEEN 1 AND 12),
    cover_key VARCHAR(512) NULL COMMENT '完成时的封面对象存储键',
    cooking_note TEXT NOT NULL DEFAULT ('') COMMENT '完成时的做菜备注',
    specialty_user_id BIGINT NULL COMMENT '完成时的拿手人用户ID',
    specialty_name VARCHAR(128) NOT NULL DEFAULT '' COMMENT '完成时的拿手人称呼',
    total_minutes INTEGER NOT NULL DEFAULT 0 COMMENT '完成时的总时长（分钟）' CHECK (total_minutes >= 0),
    PRIMARY KEY (meal_id, recipe_id),
    UNIQUE (meal_id, position),
    FOREIGN KEY (household_id, meal_id) REFERENCES meal (household_id, id),
    FOREIGN KEY (household_id, recipe_id) REFERENCES recipe (household_id, id),
    FOREIGN KEY (household_id, added_by) REFERENCES household_member (household_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='手动完成餐次菜品快照';
CREATE INDEX meal_completion_dish_recipe ON meal_completion_dish (household_id, recipe_id, meal_id);
CREATE INDEX meal_completion_dish_image ON meal_completion_dish (cover_key);

CREATE TRIGGER meal_completion_dish_image_insert BEFORE INSERT ON meal_completion_dish
FOR EACH ROW CALL check_image_reference(NEW.cover_key);

CREATE TRIGGER meal_completion_dish_keep_snapshot BEFORE UPDATE ON meal_completion_dish
FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Meal completion snapshots are immutable';

CREATE TRIGGER meal_completion_dish_keep_history BEFORE DELETE ON meal_completion_dish
FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Meal completion snapshots are immutable';

CREATE TABLE meal_completion_ingredient (
    meal_id BIGINT NOT NULL COMMENT '已完成餐次ID',
    recipe_id BIGINT NOT NULL COMMENT '原菜谱ID',
    line_no INTEGER NOT NULL COMMENT '用料顺序' CHECK (line_no > 0),
    ingredient_name VARCHAR(64) NOT NULL COMMENT '完成时的食材名' CHECK (trim(ingredient_name) <> ''),
    quantity DECIMAL(10,3) NULL COMMENT '完成时的数值用量' CHECK (quantity > 0),
    quantity_text VARCHAR(32) NULL COMMENT '完成时的文字用量' CHECK (trim(quantity_text) <> ''),
    unit VARCHAR(16) NOT NULL DEFAULT '' COMMENT '完成时的单位',
    CHECK ((quantity IS NOT NULL) <> (quantity_text IS NOT NULL)),
    PRIMARY KEY (meal_id, recipe_id, line_no),
    FOREIGN KEY (meal_id, recipe_id) REFERENCES meal_completion_dish (meal_id, recipe_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='手动完成餐次用料快照';

CREATE TRIGGER meal_completion_ingredient_keep_snapshot BEFORE UPDATE ON meal_completion_ingredient
FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Meal completion snapshots are immutable';

CREATE TRIGGER meal_completion_ingredient_keep_history BEFORE DELETE ON meal_completion_ingredient
FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Meal completion snapshots are immutable';

CREATE TABLE meal_completion_step (
    meal_id BIGINT NOT NULL COMMENT '已完成餐次ID',
    recipe_id BIGINT NOT NULL COMMENT '原菜谱ID',
    step_no INTEGER NOT NULL COMMENT '步骤序号' CHECK (step_no > 0),
    instruction TEXT NOT NULL COMMENT '完成时的步骤说明' CHECK (trim(instruction) <> ''),
    heat VARCHAR(8) NOT NULL COMMENT '完成时的火候或备菜类型' CHECK (heat IN ('大火','中火','小火','备菜')),
    minutes SMALLINT NOT NULL COMMENT '完成时的步骤时长（分钟）' CHECK (minutes BETWEEN 1 AND 240),
    tip TEXT NOT NULL DEFAULT ('') COMMENT '完成时的步骤窍门',
    PRIMARY KEY (meal_id, recipe_id, step_no),
    FOREIGN KEY (meal_id, recipe_id) REFERENCES meal_completion_dish (meal_id, recipe_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='手动完成餐次步骤快照';

CREATE TRIGGER meal_completion_step_keep_snapshot BEFORE UPDATE ON meal_completion_step
FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Meal completion snapshots are immutable';

CREATE TRIGGER meal_completion_step_keep_history BEFORE DELETE ON meal_completion_step
FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Meal completion snapshots are immutable';

CREATE TABLE shopping_share (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '采购清单分享主键',
    household_id BIGINT NOT NULL COMMENT '家庭ID',
    created_by BIGINT NOT NULL COMMENT '创建人用户ID',
    token_hash BINARY(32) NOT NULL UNIQUE COMMENT '分享令牌SHA-256摘要',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '创建时间',
    FOREIGN KEY (household_id) REFERENCES household (id),
    FOREIGN KEY (household_id, created_by) REFERENCES household_member (household_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='家庭采购清单分享记录';

CREATE TABLE shopping_share_meal (
    share_id BIGINT NOT NULL COMMENT '采购清单分享ID',
    household_id BIGINT NOT NULL COMMENT '家庭ID',
    meal_id BIGINT NOT NULL COMMENT '指向的餐次ID（草稿确认后自动指向原确认餐）',
    position INTEGER NOT NULL COMMENT '餐次顺序' CHECK (position > 0),
    from_draft BOOLEAN NOT NULL DEFAULT FALSE COMMENT '当前是否仍指向未确认草稿' CHECK (from_draft IN (0, 1)),
    resolved_from_draft BOOLEAN NOT NULL DEFAULT FALSE COMMENT '是否由草稿确认自动迁移而来' CHECK (resolved_from_draft IN (0, 1)),
    invalidated_at DATETIME(6) NULL COMMENT '草稿被清空或作废时间',
    PRIMARY KEY (share_id, meal_id),
    UNIQUE (share_id, position),
    FOREIGN KEY (share_id) REFERENCES shopping_share (id),
    FOREIGN KEY (household_id, meal_id) REFERENCES meal (household_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='采购清单分享包含的餐次';
CREATE INDEX shopping_share_meal_draft ON shopping_share_meal (household_id, meal_id, from_draft);

CREATE TABLE meal_record_share (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '餐后记录卡分享主键',
    household_id BIGINT NOT NULL COMMENT '家庭ID',
    meal_id BIGINT NOT NULL COMMENT '已完成餐次ID',
    created_by BIGINT NOT NULL COMMENT '创建人用户ID',
    token_hash BINARY(32) NOT NULL UNIQUE COMMENT '分享令牌SHA-256摘要',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '创建时间',
    FOREIGN KEY (household_id, meal_id) REFERENCES meal (household_id, id),
    FOREIGN KEY (household_id, created_by) REFERENCES household_member (household_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='餐后记录卡分享记录';
CREATE INDEX meal_record_share_meal ON meal_record_share (household_id, meal_id);

-- 统一菜谱做菜次数与最近做菜时间：合并手动完成快照与历史开火记录，不重复计数。
CREATE OR REPLACE VIEW v_recipe_summary AS
WITH cooked AS (
    SELECT mcd.household_id, mcd.recipe_id, mcd.meal_id, ml.completed_at AS cooked_at
    FROM meal_completion_dish mcd
    JOIN meal ml ON ml.id = mcd.meal_id AND ml.status = 'completed'
    UNION ALL
    SELECT cd.household_id, cd.recipe_id, cr.meal_id, cr.ended_at AS cooked_at
    FROM cook_run_dish cd
    JOIN cook_run cr ON cr.id = cd.run_id AND cr.state = 'finished'
    WHERE NOT EXISTS (
        SELECT 1 FROM meal_completion_dish mcd2
        WHERE mcd2.meal_id = cr.meal_id AND mcd2.recipe_id = cd.recipe_id
    )
), recipe_stats AS (
    SELECT household_id, recipe_id, COUNT(*) AS times_cooked, MAX(cooked_at) AS last_cooked_at
    FROM cooked
    GROUP BY household_id, recipe_id
)
SELECT r.household_id, r.id AS recipe_id, r.name, r.category, r.difficulty,
       r.specialty_user_id, COALESCE(m.display_name, a.nickname) AS specialty_name,
       r.source_note_id,
       COALESCE((SELECT SUM(s.minutes) FROM recipe_step s WHERE s.recipe_id = r.id), 0) AS total_minutes,
       COALESCE(rs.times_cooked, 0) AS times_cooked,
       rs.last_cooked_at
FROM recipe r
LEFT JOIN household_member m ON m.household_id = r.household_id AND m.user_id = r.specialty_user_id
LEFT JOIN note n ON n.id = r.source_note_id
LEFT JOIN app_user a ON a.id = n.author_id
LEFT JOIN recipe_stats rs ON rs.household_id = r.household_id AND rs.recipe_id = r.id
WHERE r.archived_at IS NULL;

-- 统一家庭开饭次数：每顿已完成的餐次计一次。
CREATE OR REPLACE VIEW v_household_cook_count AS
SELECT h.id AS household_id,
       COUNT(m.id) AS meals_served
FROM household h
LEFT JOIN meal m ON m.household_id = h.id
     AND (m.status = 'completed'
          OR EXISTS (SELECT 1 FROM cook_run cr WHERE cr.meal_id = m.id AND cr.state = 'finished'))
GROUP BY h.id;
