package community

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/recipe"
)

const noteSelect = `SELECT n.id,n.household_id,n.author_id,u.nickname AS author,n.title,n.body,n.cover_key,
 COALESCE(img.read_url,'') AS cover_url,n.cover_ratio,n.published_at,r.id AS recipe_id,
 COALESCE((SELECT GROUP_CONCAT(channel ORDER BY channel) FROM note_channel WHERE note_id=n.id),'') AS channel_names,
 (SELECT COUNT(*) FROM note_like WHERE note_id=n.id) AS likes,
 (SELECT COUNT(*) FROM note_favorite WHERE note_id=n.id) AS favorites,
 (SELECT COUNT(*) FROM note_comment WHERE note_id=n.id AND hidden_at IS NULL) AS comments,
 EXISTS(SELECT 1 FROM note_like WHERE note_id=n.id AND user_id=?) AS liked,
 EXISTS(SELECT 1 FROM note_favorite WHERE note_id=n.id AND user_id=?) AS favorited,
 EXISTS(SELECT 1 FROM user_follow WHERE author_id=n.author_id AND follower_id=?) AS following`

const noteFrom = ` FROM note n JOIN app_user u ON u.id=n.author_id
 LEFT JOIN recipe r ON r.id=n.attached_recipe_id AND r.archived_at IS NULL
 LEFT JOIN image_upload img ON img.object_key=n.cover_key
 WHERE n.hidden_at IS NULL`

func (s service) present(n *note) {
	n.Channels = []string{}
	if n.ChannelNames != "" {
		n.Channels = strings.Split(n.ChannelNames, ",")
	}
	if strings.HasPrefix(n.CoverKey, "xh/photos/") {
		if s.reader != nil {
			n.CoverURL = s.reader.ReadURL(n.CoverKey)
		}
	} else if n.CoverURL == "" {
		n.CoverURL = n.CoverKey
	}
	n.PublishedAt = n.PublishedAt.UTC()
}

func (s service) read(ctx context.Context, q sqlx.QueryerContext, user, id string) (note, error) {
	var n note
	err := sqlx.GetContext(ctx, q, &n, noteSelect+noteFrom+" AND n.id=?", user, user, user, id)
	if err != nil {
		return n, err
	}
	s.present(&n)
	if n.RecipeID != nil {
		recipes, err := recipe.LoadMap(ctx, q, n.HouseholdID, user, []string{*n.RecipeID}, false, s.reader)
		if err != nil {
			return n, err
		}
		if r, ok := recipes[*n.RecipeID]; ok {
			cover := r.CoverURL
			if cover == "" && r.CoverKey != nil && !strings.HasPrefix(*r.CoverKey, "xh/photos/") {
				cover = *r.CoverKey
			}
			n.Recipe = &publicRecipe{
				ID: r.ID, Name: r.Name, Category: r.Category, Difficulty: r.Difficulty,
				BaseServings: r.BaseServings, CoverURL: cover, CookingNote: r.CookingNote,
				Ingredients: r.Ingredients, Steps: r.Steps,
			}
		}
	}
	return n, nil
}

// Use the same distance expression for the anchor and candidates. The ID breaks ties
// for both equal distances and equal publication timestamps.
const distanceExpr = `ROUND(6371008.8 * 2 * ASIN(SQRT(LEAST(1,
 POW(SIN(RADIANS(latitude-?)/2),2)+COS(RADIANS(?))*COS(RADIANS(latitude))*POW(SIN(RADIANS(longitude-?)/2),2)))))`

func (s service) list(ctx context.Context, f feedFilter, after string, limit int) ([]note, error) {
	args := []any{f.User, f.User, f.User}
	query := noteSelect
	near := f.Feed == "nearby"
	if near {
		query += ", " + distanceExpr + " AS distance_m"
		args = append(args, f.Latitude, f.Latitude, f.Longitude)
	}
	query += noteFrom
	switch f.Feed {
	case "nearby":
		query += " AND n.latitude IS NOT NULL"
	case "following":
		query += " AND EXISTS(SELECT 1 FROM user_follow WHERE follower_id=? AND author_id=n.author_id)"
		args = append(args, f.User)
	case "mine":
		query += " AND n.author_id=?"
		args = append(args, f.User)
	case "favorites":
		query += " AND EXISTS(SELECT 1 FROM note_favorite WHERE user_id=? AND note_id=n.id)"
		args = append(args, f.User)
	}
	if f.Channel != "" {
		query += " AND EXISTS(SELECT 1 FROM note_channel WHERE note_id=n.id AND channel=?)"
		args = append(args, f.Channel)
	}
	if f.Query != "" {
		query += ` AND (INSTR(n.title,?) OR INSTR(n.body,?) OR INSTR(u.nickname,?) OR INSTR(r.name,?)
 OR EXISTS(SELECT 1 FROM note_channel WHERE note_id=n.id AND INSTR(channel,?)))`
		args = append(args, f.Query, f.Query, f.Query, f.Query, f.Query)
	}
	if after != "0" {
		var anchor struct {
			Published string
			Distance  *float64
		}
		expr := "NULL"
		anchorArgs := []any{}
		if near {
			expr = distanceExpr
			anchorArgs = append(anchorArgs, f.Latitude, f.Latitude, f.Longitude)
		}
		err := s.db.GetContext(ctx, &anchor, "SELECT CAST(published_at AS CHAR) AS published,"+expr+" AS distance FROM note WHERE id=?", append(anchorArgs, after)...)
		if errors.Is(err, sql.ErrNoRows) || err == nil && near && anchor.Distance == nil {
			return nil, &apperr.ValidationError{Field: "cursor", Reason: "分页游标无效"}
		}
		if err != nil {
			return nil, err
		}
		if near {
			query += " HAVING distance_m>? OR (distance_m=? AND (n.published_at,n.id)<(?,?))"
			args = append(args, *anchor.Distance, *anchor.Distance)
		} else {
			query += " AND (n.published_at,n.id)<(?,?)"
		}
		args = append(args, anchor.Published, after)
	}
	query += " ORDER BY "
	if near {
		query += "distance_m ASC,"
	}
	query += "n.published_at DESC,n.id DESC LIMIT ?"
	var rows []note
	err := s.db.SelectContext(ctx, &rows, query, append(args, limit)...)
	for i := range rows {
		s.present(&rows[i])
	}
	return rows, err
}

func lockedNote(ctx context.Context, tx *sqlx.Tx, id string) error {
	var found string
	return tx.GetContext(ctx, &found, "SELECT id FROM note WHERE id=? AND hidden_at IS NULL FOR UPDATE", id)
}

func setRelation(ctx context.Context, tx *sqlx.Tx, table, userColumn, targetColumn, user, target string, on bool) error {
	// All three identifiers are constants selected by the calling endpoint.
	if on {
		_, err := tx.ExecContext(ctx, "INSERT INTO "+table+" ("+userColumn+","+targetColumn+") VALUES (?,?) ON DUPLICATE KEY UPDATE "+targetColumn+"="+targetColumn, user, target)
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+userColumn+"=? AND "+targetColumn+"=?", user, target)
	return err
}

func copyRecipe(ctx context.Context, tx *sqlx.Tx, hid, user, nid, src, name string) (string, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO recipe(household_id,name,category,difficulty,base_servings,cover_key,cooking_note,created_by,source_note_id,source_recipe_id)
 SELECT ?,?,category,difficulty,base_servings,cover_key,cooking_note,?,?,id FROM recipe WHERE id=?`, hid, name, user, nid, src)
	if err != nil {
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1062 {
			return "", apperr.ErrRecipeNameTaken
		}
		return "", err
	}
	dest, err := res.LastInsertId()
	if err != nil {
		return "", err
	}
	for _, query := range []string{
		`INSERT INTO recipe_ingredient(recipe_id,line_no,ingredient_id,quantity,quantity_text,unit)
 SELECT ?,line_no,ingredient_id,quantity,quantity_text,unit FROM recipe_ingredient WHERE recipe_id=?`,
		`INSERT INTO recipe_step(recipe_id,step_no,instruction,heat,minutes,tip)
 SELECT ?,step_no,instruction,heat,minutes,tip FROM recipe_step WHERE recipe_id=?`,
	} {
		if _, err := tx.ExecContext(ctx, query, dest, src); err != nil {
			return "", err
		}
	}
	return strconv.FormatInt(dest, 10), nil
}

func (s service) stats(ctx context.Context, user string) (summary, error) {
	var out summary
	err := s.db.GetContext(ctx, &out, `SELECT (SELECT COUNT(*) FROM note WHERE author_id=? AND hidden_at IS NULL) AS notes,
 (SELECT COUNT(*) FROM note_like l JOIN note n ON n.id=l.note_id WHERE n.author_id=? AND n.hidden_at IS NULL) AS likes,
 (SELECT COUNT(*) FROM note_favorite f JOIN note n ON n.id=f.note_id WHERE f.user_id=? AND n.hidden_at IS NULL) AS favorites,
 (SELECT COUNT(*) FROM user_follow WHERE follower_id=?) AS following`, user, user, user, user)
	return out, err
}

func insertNote(ctx context.Context, tx *sqlx.Tx, hid, user string, in publishInput) (reference, error) {
	var err error
	var found string
	if in.MealID != "" {
		err = tx.GetContext(ctx, &found, "SELECT id FROM meal WHERE id=? AND household_id=? AND status='completed'", in.MealID, hid)
		if err != nil {
			return reference{}, err
		}
	}
	if in.RecipeID != "" {
		err = tx.GetContext(ctx, &found, "SELECT id FROM recipe WHERE id=? AND household_id=? AND archived_at IS NULL", in.RecipeID, hid)
		if err != nil {
			return reference{}, err
		}
	}
	var usable bool
	err = tx.GetContext(ctx, &usable, `SELECT EXISTS(SELECT 1 FROM image_upload WHERE user_id=? AND object_key=?
    AND confirmed_at IS NOT NULL AND reclaiming_at IS NULL AND reclaimed_at IS NULL)
   OR EXISTS(SELECT 1 FROM meal_completion_dish WHERE household_id=? AND meal_id=NULLIF(?,'') AND cover_key=?)
   OR EXISTS(SELECT 1 FROM cook_run cr JOIN cook_run_dish d ON d.run_id=cr.id WHERE cr.household_id=? AND cr.meal_id=NULLIF(?,'') AND cr.state='finished' AND d.cover_key=?)`, user, in.CoverKey, hid, in.MealID, in.CoverKey, hid, in.MealID, in.CoverKey)
	if err != nil {
		return reference{}, err
	}
	if !usable {
		return reference{}, invalid("cover_key", "请选择已上传的照片或当餐照片")
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO note(household_id,author_id,title,body,cover_key,cover_ratio,attached_recipe_id,from_meal_id,latitude,longitude)
 VALUES(?,?,?,?,?,?,NULLIF(?,''),NULLIF(?,''),?,?)`, hid, user, in.Title, in.Body, in.CoverKey, in.CoverRatio, in.RecipeID, in.MealID, in.Latitude, in.Longitude)
	if err != nil {
		return reference{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return reference{}, err
	}
	for _, ch := range in.Channels {
		if _, err = tx.ExecContext(ctx, "INSERT INTO note_channel(note_id,channel) VALUES(?,?)", id, ch); err != nil {
			return reference{}, err
		}
	}
	out := reference{strconv.FormatInt(id, 10)}
	return out, nil
}

func insertComment(ctx context.Context, tx *sqlx.Tx, id, user, body string, uuid [16]byte) (reference, error) {
	// A single statement also serializes simultaneous reuse of a UUID on different notes.
	_, err := tx.ExecContext(ctx, `INSERT INTO note_comment(note_id,author_id,body,request_id)
 VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE id=id`, id, user, body, uuid[:])
	if err != nil {
		return reference{}, err
	}
	var saved struct {
		ID, Body string
		NoteID   string `db:"note_id"`
	}
	err = tx.GetContext(ctx, &saved, "SELECT id,note_id,body FROM note_comment WHERE author_id=? AND request_id=?", user, uuid[:])
	if err != nil {
		return reference{}, err
	}
	if saved.NoteID != id || saved.Body != body {
		return reference{}, apperr.ErrIdempotencyConflict
	}
	return reference{saved.ID}, nil
}

func listComments(ctx context.Context, tx *sqlx.Tx, id, after string, limit int) ([]comment, error) {
	query := `SELECT c.id,c.author_id,u.nickname AS author,c.body,c.created_at FROM note_comment c JOIN app_user u ON u.id=c.author_id
 WHERE c.note_id=? AND c.hidden_at IS NULL`
	args := []any{id}
	if after != "0" {
		var timestamp string
		err := tx.GetContext(ctx, &timestamp, "SELECT CAST(created_at AS CHAR) FROM note_comment WHERE note_id=? AND id=?", id, after)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, invalid("cursor", "分页游标无效")
		}
		if err != nil {
			return nil, err
		}
		query += " AND (c.created_at,c.id)<(?,?)"
		args = append(args, timestamp, after)
	}
	var rows []comment
	err := tx.SelectContext(ctx, &rows, query+" ORDER BY c.created_at DESC,c.id DESC LIMIT ?", append(args, limit)...)
	for i := range rows {
		rows[i].CreatedAt = rows[i].CreatedAt.UTC()
	}
	return rows, err
}
