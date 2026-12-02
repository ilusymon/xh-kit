-- 星禾小灶 · 原型 v4 / MySQL 8.4 LTS
-- 用 mysql 客户端在选定的空数据库执行一次。所有 DATETIME(6) 按 UTC 写入。
SET NAMES utf8mb4 COLLATE utf8mb4_0900_bin;
SET SESSION time_zone = '+00:00';

CREATE TABLE app_user (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '记录主键',
    wx_appid varchar(64) NOT NULL COMMENT '微信小程序AppID' CHECK (wx_appid <> ''),
    wx_openid varchar(128) NOT NULL COMMENT '用户在该小程序中的OpenID' CHECK (wx_openid <> ''),
    nickname varchar(128) NOT NULL COMMENT '公开昵称' CHECK (trim(nickname) <> ''),
    avatar_key varchar(512) COMMENT '头像对象存储键',
    avatar_color varchar(7) COMMENT '默认头像颜色' CHECK (REGEXP_LIKE(avatar_color, '^#[0-9A-Fa-f]{6}$', 'c')),
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '创建时间',
    UNIQUE (wx_appid, wx_openid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='小程序用户';

CREATE TABLE household (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '家庭主键',
    name varchar(128) NOT NULL COMMENT '家庭名称' CHECK (trim(name) <> ''),
    stove_count smallint NOT NULL DEFAULT 2 COMMENT '家庭可用灶数' CHECK (stove_count BETWEEN 1 AND 4),
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '建立时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='家庭厨房';

CREATE TABLE household_member (
    household_id bigint NOT NULL COMMENT '家庭ID',
    user_id bigint NOT NULL COMMENT '成员用户ID',
    display_name varchar(128) NOT NULL COMMENT '家庭内称呼' CHECK (trim(display_name) <> ''),
    cooking_bio varchar(512) NOT NULL DEFAULT '' COMMENT '厨艺简介',
    joined_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '加入时间',
    left_at datetime(6) COMMENT '退出时间，空表示当前成员',
    CHECK (left_at >= joined_at),
    PRIMARY KEY (household_id, user_id),
    FOREIGN KEY (household_id) REFERENCES household (id),
    FOREIGN KEY (user_id) REFERENCES app_user (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='家庭成员关系';
CREATE INDEX member_by_user ON household_member (user_id, left_at, household_id);

CREATE TABLE household_invite (
    token_hash varbinary(32) PRIMARY KEY COMMENT '邀请令牌的SHA-256二进制摘要' CHECK (octet_length(token_hash) = 32),
    household_id bigint NOT NULL COMMENT '受邀加入的家庭ID',
    invited_by bigint NOT NULL COMMENT '邀请人用户ID',
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '发起时间',
    expires_at datetime(6) NOT NULL COMMENT '到期时间',
    CHECK (expires_at > created_at),
    revoked_at datetime(6) COMMENT '撤销时间',
    CHECK (revoked_at >= created_at),
    FOREIGN KEY (household_id, invited_by) REFERENCES household_member (household_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='家庭邀请';

CREATE TABLE ingredient (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '食材主键',
    name varchar(128) NOT NULL UNIQUE COMMENT '规范食材名' CHECK (name = trim(name) AND name <> ''),
    shop_category varchar(16) NOT NULL DEFAULT '其他' COMMENT '买菜分类'
        CHECK (shop_category IN ('肉禽蛋','蔬菜豆制品','主食干货','调料','其他')),
    skip_shopping boolean NOT NULL DEFAULT false COMMENT '是否从采购清单排除' CHECK (skip_shopping IN (0,1)),
    default_pantry boolean NOT NULL DEFAULT false COMMENT '是否为新家庭的初始常备食材' CHECK (default_pantry IN (0,1)),
    CHECK (NOT (skip_shopping AND default_pantry))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='食材字典';
INSERT INTO ingredient (name, shop_category, default_pantry) VALUES
    ('盐','调料',true), ('糖','调料',true), ('冰糖','调料',true), ('生抽','调料',true),
    ('老抽','调料',true), ('料酒','调料',true), ('食用油','调料',true), ('香油','调料',true),
    ('白醋','调料',true), ('香醋','调料',true), ('蚝油','调料',true), ('淀粉','调料',true);
INSERT INTO ingredient (name, skip_shopping) VALUES
    ('水',true), ('温水',true), ('热水',true), ('清水',true), ('开水',true);

CREATE TABLE household_pantry (
    household_id bigint NOT NULL COMMENT '家庭ID',
    ingredient_id bigint NOT NULL COMMENT '常备食材ID',
    PRIMARY KEY (household_id, ingredient_id),
    FOREIGN KEY (household_id) REFERENCES household (id),
    FOREIGN KEY (ingredient_id) REFERENCES ingredient (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='家庭常备食材';

CREATE TABLE recipe (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '菜谱主键',
    household_id bigint NOT NULL COMMENT '所属家庭ID',
    name varchar(12) NOT NULL COMMENT '菜名' CHECK (name = trim(name) AND name <> ''),
    category varchar(16) NOT NULL COMMENT '菜品分类' CHECK (category IN ('荤菜','素菜','汤','主食')),
    difficulty varchar(16) NOT NULL COMMENT '制作难度' CHECK (difficulty IN ('简单','中等','有点难')),
    base_servings smallint NOT NULL COMMENT '原方适用人数' CHECK (base_servings BETWEEN 1 AND 12),
    cover_key varchar(512) COMMENT '封面对象存储键',
    cooking_note text NOT NULL DEFAULT ('') COMMENT '烹饪心得',
    created_by bigint NOT NULL COMMENT '录入人用户ID',
    specialty_user_id bigint COMMENT '家庭拿手人用户ID',
    source_note_id bigint COMMENT '导入来源笔记ID',
    source_recipe_id bigint COMMENT '导入来源菜谱ID',
    revision bigint NOT NULL DEFAULT 1 COMMENT '乐观锁版本' CHECK (revision > 0),
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '创建时间',
    updated_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '最近编辑时间',
    archived_at datetime(6) COMMENT '归档时间',
    live_slot tinyint GENERATED ALWAYS AS (IF(archived_at IS NULL, 1, NULL)) VIRTUAL COMMENT '有效菜谱唯一标记，有效为1，归档为NULL',
    UNIQUE (household_id, id),
    FOREIGN KEY (household_id, created_by) REFERENCES household_member (household_id, user_id),
    FOREIGN KEY (household_id, specialty_user_id) REFERENCES household_member (household_id, user_id),
    CHECK ((source_note_id IS NULL) = (source_recipe_id IS NULL)),
    CHECK (source_recipe_id IS NOT NULL OR specialty_user_id IS NOT NULL),
    FOREIGN KEY (household_id) REFERENCES household (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='家庭菜谱';
CREATE UNIQUE INDEX recipe_live_name ON recipe (household_id, name, live_slot);
CREATE UNIQUE INDEX recipe_live_import ON recipe (household_id, source_recipe_id, live_slot);
CREATE INDEX recipe_category ON recipe (household_id, archived_at, category, id);

CREATE TABLE recipe_ingredient (
    recipe_id bigint NOT NULL COMMENT '菜谱ID',
    line_no integer NOT NULL COMMENT '用料行序，从1开始' CHECK (line_no > 0),
    ingredient_id bigint NOT NULL COMMENT '食材ID',
    quantity decimal(20,8) COMMENT '基础人份对应的数值用量' CHECK (quantity > 0),
    quantity_text varchar(255) COMMENT '文字用量，如适量' CHECK (trim(quantity_text) <> ''),
    unit varchar(32) NOT NULL DEFAULT '' COMMENT '计量单位' CHECK (unit = trim(unit)),
    PRIMARY KEY (recipe_id, line_no),
    CHECK ((quantity IS NULL) <> (quantity_text IS NULL)),
    FOREIGN KEY (recipe_id) REFERENCES recipe (id),
    FOREIGN KEY (ingredient_id) REFERENCES ingredient (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='菜谱用料明细';
CREATE INDEX ingredient_in_recipes ON recipe_ingredient (ingredient_id, recipe_id);

CREATE TABLE recipe_step (
    recipe_id bigint NOT NULL COMMENT '菜谱ID',
    step_no integer NOT NULL COMMENT '步骤序号，从1开始' CHECK (step_no > 0),
    instruction text NOT NULL COMMENT '操作说明' CHECK (trim(instruction) <> ''),
    heat varchar(8) NOT NULL COMMENT '火候或备菜类型' CHECK (heat IN ('大火','中火','小火','备菜')),
    minutes smallint NOT NULL COMMENT '步骤时长，分钟' CHECK (minutes BETWEEN 1 AND 240),
    tip text NOT NULL DEFAULT ('') COMMENT '本步窍门',
    PRIMARY KEY (recipe_id, step_no),
    FOREIGN KEY (recipe_id) REFERENCES recipe (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='菜谱步骤';

CREATE TABLE recipe_favorite (
    household_id bigint NOT NULL COMMENT '所属家庭ID',
    user_id bigint NOT NULL COMMENT '收藏人用户ID',
    recipe_id bigint NOT NULL COMMENT '收藏的菜谱ID',
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '收藏时间',
    PRIMARY KEY (user_id, recipe_id),
    FOREIGN KEY (household_id, user_id) REFERENCES household_member (household_id, user_id),
    FOREIGN KEY (household_id, recipe_id) REFERENCES recipe (household_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='个人菜谱收藏';

CREATE TABLE meal (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '餐次主键',
    household_id bigint NOT NULL COMMENT '家庭ID',
    service_date date NOT NULL COMMENT '上海时区的用餐日期',
    target_at datetime(6) NOT NULL COMMENT '目标开饭时间',
    diners smallint NOT NULL DEFAULT 4 COMMENT '就餐人数' CHECK (diners BETWEEN 1 AND 12),
    revision bigint NOT NULL DEFAULT 1 COMMENT '协作版本' CHECK (revision > 0),
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '创建时间',
    closed_at datetime(6) COMMENT '收桌时间',
    open_slot tinyint GENERATED ALWAYS AS (IF(closed_at IS NULL, 1, NULL)) VIRTUAL COMMENT '打开餐次唯一标记，打开为1，收桌为NULL',
    CHECK (closed_at >= created_at),
    UNIQUE (household_id, id),
    CHECK (service_date = DATE(target_at + INTERVAL 8 HOUR)),
    FOREIGN KEY (household_id) REFERENCES household (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='家庭餐次';
CREATE UNIQUE INDEX meal_one_open ON meal (household_id, open_slot);
CREATE INDEX meal_by_day ON meal (household_id, service_date DESC, id DESC);

CREATE TABLE meal_dish (
    household_id bigint NOT NULL COMMENT '家庭ID',
    meal_id bigint NOT NULL COMMENT '餐次ID',
    recipe_id bigint NOT NULL COMMENT '菜谱ID',
    added_by bigint NOT NULL COMMENT '点菜人用户ID',
    position integer NOT NULL COMMENT '菜单显示顺序' CHECK (position > 0),
    PRIMARY KEY (meal_id, recipe_id),
    UNIQUE (meal_id, position),
    FOREIGN KEY (household_id, meal_id) REFERENCES meal (household_id, id),
    FOREIGN KEY (household_id, recipe_id) REFERENCES recipe (household_id, id),
    FOREIGN KEY (household_id, added_by) REFERENCES household_member (household_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='餐次点菜明细';

-- 自动项按食材勾选。单位和菜名均不参与勾选主键。
CREATE TABLE shopping_check (
    household_id bigint NOT NULL COMMENT '家庭ID',
    meal_id bigint NOT NULL COMMENT '餐次ID',
    ingredient_id bigint NOT NULL COMMENT '已买食材ID',
    checked_by bigint NOT NULL COMMENT '勾选人用户ID',
    checked_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '勾选时间',
    PRIMARY KEY (meal_id, ingredient_id),
    FOREIGN KEY (household_id, meal_id) REFERENCES meal (household_id, id),
    FOREIGN KEY (household_id, checked_by) REFERENCES household_member (household_id, user_id),
    FOREIGN KEY (ingredient_id) REFERENCES ingredient (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='自动采购项已买标记';

CREATE TABLE shopping_extra (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '额外采购项主键',
    household_id bigint NOT NULL COMMENT '家庭ID',
    meal_id bigint NOT NULL COMMENT '餐次ID',
    label varchar(255) NOT NULL COMMENT '顺手带的物品名称' CHECK (label = trim(label) AND label <> ''),
    added_by bigint NOT NULL COMMENT '添加人用户ID',
    checked_by bigint COMMENT '勾选人用户ID',
    checked_at datetime(6) COMMENT '勾选时间，空表示未买',
    UNIQUE (meal_id, label),
    FOREIGN KEY (household_id, meal_id) REFERENCES meal (household_id, id),
    FOREIGN KEY (household_id, added_by) REFERENCES household_member (household_id, user_id),
    FOREIGN KEY (household_id, checked_by) REFERENCES household_member (household_id, user_id),
    CHECK ((checked_at IS NULL) = (checked_by IS NULL))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='餐次额外采购项';

-- 一次开火对应一次尝试。中止后可沿用同一张菜单重开。
CREATE TABLE cook_run (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '开火记录主键',
    household_id bigint NOT NULL COMMENT '家庭ID',
    meal_id bigint NOT NULL COMMENT '餐次ID',
    request_id binary(16) NOT NULL COMMENT '开火请求幂等键，16字节UUID',
    started_by bigint NOT NULL COMMENT '发起人用户ID',
    stove_count smallint NOT NULL COMMENT '开火时的灶数' CHECK (stove_count BETWEEN 1 AND 4),
    diners smallint NOT NULL COMMENT '开火时的就餐人数' CHECK (diners BETWEEN 1 AND 12),
    started_at datetime(6) NOT NULL COMMENT '开火时间',
    target_at datetime(6) NOT NULL COMMENT '原定开饭时间',
    planned_end_at datetime(6) NOT NULL COMMENT '排期预计结束时间',
    state varchar(16) NOT NULL DEFAULT 'running' COMMENT '运行状态：运行、暂停、中止或完成'
        CHECK (state IN ('running','paused','cancelled','finished')),
    planned_seconds bigint GENERATED ALWAYS AS (
        (TIMESTAMPDIFF(MICROSECOND, started_at, planned_end_at) + 999999) DIV 1000000
    ) VIRTUAL COMMENT '计划总秒数，向上取整',
    elapsed_base_sec integer NOT NULL DEFAULT 0 COMMENT '最近设置时钟锚点前的累计运行秒数' CHECK (elapsed_base_sec >= 0),
    clock_anchor_at datetime(6) COMMENT '当前计时段起点',
    ended_at datetime(6) COMMENT '中止或完成时间',
    kept_slot tinyint GENERATED ALWAYS AS (IF(state <> 'cancelled', 1, NULL)) VIRTUAL COMMENT '非中止记录唯一标记，非中止为1，否则为NULL',
    active_slot tinyint GENERATED ALWAYS AS (IF(state IN ('running','paused'), 1, NULL)) VIRTUAL COMMENT '活跃运行唯一标记，运行或暂停为1，否则为NULL',
    UNIQUE (household_id, id),
    UNIQUE (household_id, request_id),
    FOREIGN KEY (household_id, meal_id) REFERENCES meal (household_id, id),
    FOREIGN KEY (household_id, started_by) REFERENCES household_member (household_id, user_id),
    CHECK (planned_end_at >= target_at AND planned_end_at > started_at),
    CHECK (elapsed_base_sec <= planned_seconds),
    CHECK (state <> 'finished' OR elapsed_base_sec = planned_seconds),
    CHECK ((state = 'running') = (clock_anchor_at IS NOT NULL)),
    CHECK (clock_anchor_at >= started_at),
    CHECK ((state IN ('cancelled','finished')) = (ended_at IS NOT NULL)),
    CHECK (ended_at >= started_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='开火记录';
CREATE UNIQUE INDEX run_one_per_meal ON cook_run (meal_id, kept_slot);
CREATE UNIQUE INDEX run_one_active ON cook_run (household_id, active_slot);
CREATE INDEX run_history ON cook_run (household_id, state, ended_at DESC);

-- 每次开火按灶数自动建行。写入下一步时，InnoDB 锁定对应灶位并推进结束秒数。
CREATE TABLE cook_run_lane (
    run_id bigint NOT NULL COMMENT '开火记录ID',
    lane_no smallint NOT NULL COMMENT '灶位序号，从1开始' CHECK (lane_no BETWEEN 1 AND 4),
    scheduled_until_sec integer NOT NULL DEFAULT 0 COMMENT '该灶已排步骤的最晚结束秒数，相对开火时刻' CHECK (scheduled_until_sec >= 0),
    PRIMARY KEY (run_id, lane_no),
    FOREIGN KEY (run_id) REFERENCES cook_run (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='开火灶位排期';

CREATE TRIGGER cook_run_create_lanes AFTER INSERT ON cook_run
FOR EACH ROW
    INSERT INTO cook_run_lane (run_id, lane_no)
    SELECT NEW.id, n FROM (SELECT 1 AS n UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4) lanes
    WHERE n <= NEW.stove_count;

CREATE TABLE cook_run_dish (
    household_id bigint NOT NULL COMMENT '家庭ID',
    run_id bigint NOT NULL COMMENT '开火记录ID',
    recipe_id bigint NOT NULL COMMENT '原菜谱ID',
    added_by bigint NOT NULL COMMENT '点菜人用户ID',
    dish_name varchar(12) NOT NULL COMMENT '开火时的菜名' CHECK (trim(dish_name) <> ''),
    cover_key varchar(512) COMMENT '开火时的封面对象存储键',
    specialty_name varchar(128) NOT NULL COMMENT '开火时的拿手人称呼' CHECK (trim(specialty_name) <> ''),
    lane_no smallint NOT NULL COMMENT '分配的灶位序号' CHECK (lane_no BETWEEN 1 AND 4),
    PRIMARY KEY (run_id, recipe_id),
    UNIQUE (run_id, recipe_id, lane_no),
    FOREIGN KEY (run_id, lane_no) REFERENCES cook_run_lane (run_id, lane_no),
    FOREIGN KEY (household_id, run_id) REFERENCES cook_run (household_id, id),
    FOREIGN KEY (household_id, recipe_id) REFERENCES recipe (household_id, id),
    FOREIGN KEY (household_id, added_by) REFERENCES household_member (household_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='开火菜品快照';
CREATE INDEX cooked_recipe ON cook_run_dish (household_id, recipe_id, run_id);

CREATE TABLE cook_run_step (
    run_id bigint NOT NULL COMMENT '开火记录ID',
    recipe_id bigint NOT NULL COMMENT '菜谱ID',
    lane_no smallint NOT NULL COMMENT '分配的灶位序号',
    step_no integer NOT NULL COMMENT '菜内步骤序号' CHECK (step_no > 0),
    start_sec integer NOT NULL COMMENT '开始偏移秒数，含起点' CHECK (start_sec >= 0),
    end_sec integer NOT NULL COMMENT '结束偏移秒数，不含终点',
    CHECK (end_sec > start_sec),
    instruction text NOT NULL COMMENT '开火时的操作说明' CHECK (trim(instruction) <> ''),
    heat varchar(8) NOT NULL COMMENT '开火时的火候或备菜类型' CHECK (heat IN ('大火','中火','小火','备菜')),
    tip text NOT NULL DEFAULT ('') COMMENT '开火时的步骤窍门',
    PRIMARY KEY (run_id, recipe_id, step_no),
    FOREIGN KEY (run_id, recipe_id, lane_no) REFERENCES cook_run_dish (run_id, recipe_id, lane_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='开火步骤快照';
CREATE INDEX run_timeline ON cook_run_step (run_id, start_sec, recipe_id);

-- 时间轴在开火事务内按各灶的 start_sec 升序写入，允许初始等待和两步之间的空档。
DELIMITER $$
CREATE TRIGGER cook_step_reserve_lane BEFORE INSERT ON cook_run_step
FOR EACH ROW
BEGIN
    UPDATE cook_run_lane
    SET scheduled_until_sec = NEW.end_sec
    WHERE run_id = NEW.run_id AND lane_no = NEW.lane_no
      AND scheduled_until_sec <= NEW.start_sec;
    IF ROW_COUNT() <> 1 THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Invalid lane or step overlaps the existing schedule';
    END IF;
END$$
DELIMITER ;

CREATE TRIGGER cook_step_keep_snapshot BEFORE UPDATE ON cook_run_step
FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Cooking step snapshots are immutable';
CREATE TRIGGER cook_step_keep_history BEFORE DELETE ON cook_run_step
FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Cooking step snapshots are immutable';

CREATE TABLE note (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '笔记主键',
    household_id bigint NOT NULL COMMENT '发布家庭ID',
    author_id bigint NOT NULL COMMENT '作者用户ID',
    title varchar(20) NOT NULL COMMENT '笔记标题' CHECK (trim(title) <> ''),
    body text NOT NULL DEFAULT ('') COMMENT '笔记正文',
    cover_key varchar(512) NOT NULL COMMENT '封面对象存储键' CHECK (cover_key <> ''),
    cover_ratio decimal(6,3) NOT NULL COMMENT '封面高宽比' CHECK (cover_ratio > 0),
    attached_recipe_id bigint COMMENT '附带的家庭菜谱ID',
    from_run_id bigint COMMENT '来源开火记录ID',
    latitude decimal(7,4) COMMENT '发布地点纬度' CHECK (latitude BETWEEN -90 AND 90),
    longitude decimal(7,4) COMMENT '发布地点经度' CHECK (longitude BETWEEN -180 AND 180),
    published_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '发布时间',
    UNIQUE (id, attached_recipe_id),
    FOREIGN KEY (household_id, author_id) REFERENCES household_member (household_id, user_id),
    FOREIGN KEY (household_id, attached_recipe_id) REFERENCES recipe (household_id, id),
    FOREIGN KEY (household_id, from_run_id) REFERENCES cook_run (household_id, id),
    CHECK ((latitude IS NULL) = (longitude IS NULL))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='公开烹饪笔记';
CREATE INDEX note_feed ON note (published_at DESC, id DESC);
CREATE INDEX note_by_author ON note (author_id, published_at DESC, id DESC);
CREATE INDEX note_nearby ON note (latitude, longitude);

-- 导入记录保留最初的来源笔记及其所附菜谱，多个家庭可以独立保存。
ALTER TABLE recipe ADD FOREIGN KEY (source_note_id, source_recipe_id)
    REFERENCES note (id, attached_recipe_id);

-- 来源在创建副本时指定，后续编辑只能修改菜谱内容。
DELIMITER $$
CREATE TRIGGER recipe_keep_origin BEFORE UPDATE ON recipe
FOR EACH ROW
BEGIN
    IF NOT (OLD.source_note_id <=> NEW.source_note_id AND OLD.source_recipe_id <=> NEW.source_recipe_id) THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Recipe origin is immutable';
    END IF;
END$$
DELIMITER ;

CREATE TABLE note_channel (
    note_id bigint NOT NULL COMMENT '笔记ID',
    channel varchar(16) NOT NULL COMMENT '频道名称' CHECK (channel IN ('家常菜','快手菜','下饭','主食','汤羹')),
    PRIMARY KEY (note_id, channel),
    FOREIGN KEY (note_id) REFERENCES note (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='笔记所属频道';
CREATE INDEX channel_feed ON note_channel (channel, note_id);

CREATE TABLE note_like (
    user_id bigint NOT NULL COMMENT '点赞人用户ID',
    note_id bigint NOT NULL COMMENT '笔记ID',
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '点赞时间',
    PRIMARY KEY (user_id, note_id),
    FOREIGN KEY (user_id) REFERENCES app_user (id),
    FOREIGN KEY (note_id) REFERENCES note (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='笔记点赞';
CREATE INDEX like_by_note ON note_like (note_id);

CREATE TABLE note_favorite (
    user_id bigint NOT NULL COMMENT '收藏人用户ID',
    note_id bigint NOT NULL COMMENT '笔记ID',
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '收藏时间',
    PRIMARY KEY (user_id, note_id),
    FOREIGN KEY (user_id) REFERENCES app_user (id),
    FOREIGN KEY (note_id) REFERENCES note (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='个人笔记收藏';
CREATE INDEX favorite_by_note ON note_favorite (note_id);

CREATE TABLE note_comment (
    id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '评论主键',
    note_id bigint NOT NULL COMMENT '笔记ID',
    author_id bigint NOT NULL COMMENT '评论人用户ID',
    body text NOT NULL COMMENT '评论正文' CHECK (trim(body) <> ''),
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '评论时间',
    FOREIGN KEY (note_id) REFERENCES note (id),
    FOREIGN KEY (author_id) REFERENCES app_user (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='笔记评论';
CREATE INDEX comments_by_note ON note_comment (note_id, created_at, id);

CREATE TABLE user_follow (
    follower_id bigint NOT NULL COMMENT '关注人用户ID',
    author_id bigint NOT NULL COMMENT '被关注作者用户ID',
    created_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '关注时间',
    PRIMARY KEY (follower_id, author_id),
    CHECK (follower_id <> author_id),
    FOREIGN KEY (follower_id) REFERENCES app_user (id),
    FOREIGN KEY (author_id) REFERENCES app_user (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='用户关注关系';

-- 时长由步骤计算，做菜次数由已完成的运行计算。
CREATE VIEW v_recipe_summary AS
SELECT r.household_id, r.id AS recipe_id, r.name, r.category, r.difficulty,
       r.specialty_user_id, COALESCE(m.display_name, a.nickname) AS specialty_name,
       r.source_note_id,
       COALESCE((SELECT SUM(s.minutes) FROM recipe_step s WHERE s.recipe_id = r.id), 0) AS total_minutes,
       h.times_cooked, h.last_cooked_at
FROM recipe r
LEFT JOIN household_member m ON m.household_id = r.household_id AND m.user_id = r.specialty_user_id
LEFT JOIN note n ON n.id = r.source_note_id
LEFT JOIN app_user a ON a.id = n.author_id
JOIN LATERAL (
    SELECT COUNT(*) AS times_cooked, MAX(cr.ended_at) AS last_cooked_at
    FROM cook_run_dish cd JOIN cook_run cr ON cr.id = cd.run_id
    WHERE cd.household_id = r.household_id AND cd.recipe_id = r.id AND cr.state = 'finished'
) h ON TRUE
WHERE r.archived_at IS NULL;

CREATE VIEW v_household_cook_count AS
SELECT h.id AS household_id, COUNT(r.id) AS meals_served
FROM household h LEFT JOIN cook_run r ON r.household_id = h.id AND r.state = 'finished'
GROUP BY h.id;

-- 一顿饭中的一种食材或一个顺手带项目占一行。
CREATE VIEW v_shopping_list AS
WITH demand AS (
    SELECT m.household_id, m.id AS meal_id, i.id AS ingredient_id, i.name, i.shop_category,
           ri.unit, ri.quantity * m.diners / r.base_servings AS amount, ri.quantity_text,
           r.name AS dish_name
    FROM meal m
    JOIN meal_dish d ON d.meal_id = m.id
    JOIN recipe r ON r.id = d.recipe_id AND r.archived_at IS NULL
    JOIN recipe_ingredient ri ON ri.recipe_id = r.id
    JOIN ingredient i ON i.id = ri.ingredient_id AND NOT i.skip_shopping
    WHERE m.closed_at IS NULL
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
FROM shopping_extra e JOIN meal m ON m.id = e.meal_id WHERE m.closed_at IS NULL;
