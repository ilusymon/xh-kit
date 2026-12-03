ALTER TABLE image_upload
    ADD COLUMN reclaiming_at DATETIME(6),
    ADD COLUMN reclaimed_at DATETIME(6),
    ADD COLUMN next_check_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    ADD INDEX image_gc_queue (storage_bucket,reclaimed_at,next_check_at,id);

CREATE INDEX recipe_image ON recipe (cover_key);
CREATE INDEX note_image ON note (cover_key);
CREATE INDEX cook_run_dish_image ON cook_run_dish (cover_key);
CREATE INDEX app_user_image ON app_user (avatar_key);

-- A reference writer holds the same inventory row through commit as the collector.
-- Legacy keys outside the upload inventory remain valid.
CREATE PROCEDURE check_image_reference(IN new_key VARCHAR(512))
BEGIN
    DECLARE usable BOOLEAN DEFAULT TRUE;
    DECLARE CONTINUE HANDLER FOR NOT FOUND SET usable = TRUE;
    IF new_key IS NOT NULL AND new_key LIKE 'xh/photos/%' THEN
        SELECT confirmed_at IS NOT NULL AND reclaiming_at IS NULL INTO usable
        FROM image_upload WHERE object_key = new_key FOR SHARE;
        IF NOT usable THEN
            SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Image is unavailable';
        END IF;
    END IF;
END;

CREATE TRIGGER recipe_image_insert BEFORE INSERT ON recipe
FOR EACH ROW CALL check_image_reference(NEW.cover_key);

CREATE TRIGGER recipe_image_update BEFORE UPDATE ON recipe
FOR EACH ROW
BEGIN
    IF NOT (OLD.cover_key <=> NEW.cover_key) THEN
        CALL check_image_reference(NEW.cover_key);
    END IF;
END;

CREATE TRIGGER note_image_insert BEFORE INSERT ON note
FOR EACH ROW CALL check_image_reference(NEW.cover_key);

CREATE TRIGGER note_image_update BEFORE UPDATE ON note
FOR EACH ROW
BEGIN
    IF NOT (OLD.cover_key <=> NEW.cover_key) THEN
        CALL check_image_reference(NEW.cover_key);
    END IF;
END;

CREATE TRIGGER cook_run_dish_image_insert BEFORE INSERT ON cook_run_dish
FOR EACH ROW CALL check_image_reference(NEW.cover_key);

CREATE TRIGGER cook_run_dish_image_update BEFORE UPDATE ON cook_run_dish
FOR EACH ROW
BEGIN
    IF NOT (OLD.cover_key <=> NEW.cover_key) THEN
        CALL check_image_reference(NEW.cover_key);
    END IF;
END;

CREATE TRIGGER app_user_image_insert BEFORE INSERT ON app_user
FOR EACH ROW CALL check_image_reference(NEW.avatar_key);

CREATE TRIGGER app_user_image_update BEFORE UPDATE ON app_user
FOR EACH ROW
BEGIN
    IF NOT (OLD.avatar_key <=> NEW.avatar_key) THEN
        CALL check_image_reference(NEW.avatar_key);
    END IF;
END;
