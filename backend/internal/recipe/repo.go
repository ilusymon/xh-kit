package recipe

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
)

type recipeRow struct {
	ID              string         `db:"id"`
	HouseholdID     string         `db:"household_id"`
	Name            string         `db:"name"`
	Category        string         `db:"category"`
	Difficulty      string         `db:"difficulty"`
	BaseServings    int            `db:"base_servings"`
	CoverKey        sql.NullString `db:"cover_key"`
	UploadedURL     sql.NullString `db:"uploaded_url"`
	CookingNote     string         `db:"cooking_note"`
	CreatedBy       string         `db:"created_by"`
	SpecialtyUserID sql.NullString `db:"specialty_user_id"`
	SpecialtyName   string         `db:"specialty_name"`
	SourceNoteID    sql.NullString `db:"source_note_id"`
	Revision        int64          `db:"revision"`
	TotalMinutes    int            `db:"total_minutes"`
	TimesCooked     int            `db:"times_cooked"`
	LastCookedAtRaw sql.NullTime   `db:"last_cooked_at_raw"`
	HasCooked       bool           `db:"has_cooked"`
	Favorited       bool           `db:"favorited"`
	Archived        bool           `db:"archived"`
}

func activeMemberExists(ctx context.Context, tx *sqlx.Tx, householdID, userID string) (bool, error) {
	var exists bool
	err := tx.GetContext(ctx, &exists, `SELECT EXISTS(
 SELECT 1 FROM household_member WHERE household_id = ? AND user_id = ? AND left_at IS NULL
)`, householdID, userID)
	return exists, err
}

func imageReferenceUsable(ctx context.Context, tx *sqlx.Tx, coverKey *string) (bool, error) {
	if coverKey == nil || !strings.HasPrefix(*coverKey, "xh/photos/") {
		return true, nil
	}
	var usable bool
	err := tx.GetContext(ctx, &usable, `SELECT confirmed_at IS NOT NULL AND reclaiming_at IS NULL
 FROM image_upload WHERE object_key = ? FOR SHARE`, *coverKey)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return usable, err
}

func liveRecipeNameExists(ctx context.Context, tx *sqlx.Tx, householdID, name, excludeID string) (bool, error) {
	var exists bool
	err := tx.GetContext(ctx, &exists, `SELECT EXISTS(
 SELECT 1 FROM recipe WHERE household_id = ? AND name = ? AND archived_at IS NULL AND id <> ?
)`, householdID, name, excludeID)
	return exists, err
}

// ResolveIngredientID finds or inserts an ingredient dictionary entry by trimmed name.
func ResolveIngredientID(ctx context.Context, tx *sqlx.Tx, name string) (int64, error) {
	return resolveIngredientID(ctx, tx, name)
}

func resolveIngredientID(ctx context.Context, tx *sqlx.Tx, name string) (int64, error) {
	var id int64
	err := tx.GetContext(ctx, &id, "SELECT id FROM ingredient WHERE name = ?", name)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, "INSERT IGNORE INTO ingredient (name, shop_category) VALUES (?, ?)", name, classifyIngredient(name))
	if err != nil {
		return 0, err
	}
	if inserted, err := res.LastInsertId(); err == nil && inserted > 0 {
		return inserted, nil
	}
	err = tx.GetContext(ctx, &id, "SELECT id FROM ingredient WHERE name = ?", name)
	return id, err
}

func insertRecipe(ctx context.Context, tx *sqlx.Tx, householdID, userID string, in writeInput) (CreatedRecipe, error) {
	if taken, err := liveRecipeNameExists(ctx, tx, householdID, in.Name, "0"); err != nil {
		return CreatedRecipe{}, err
	} else if taken {
		return CreatedRecipe{}, apperr.ErrRecipeNameTaken
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO recipe
 (household_id, name, category, difficulty, base_servings, cover_key, cooking_note, created_by, specialty_user_id)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		householdID, in.Name, in.Category, in.Difficulty, in.BaseServings, in.CoverKey, in.CookingNote, userID, in.SpecialtyUserID)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return CreatedRecipe{}, apperr.ErrRecipeNameTaken
		}
		return CreatedRecipe{}, err
	}
	rawID, err := res.LastInsertId()
	if err != nil {
		return CreatedRecipe{}, err
	}
	id := strconv.FormatInt(rawID, 10)
	if err := replaceRecipeLines(ctx, tx, id, in.Ingredients, in.Steps); err != nil {
		return CreatedRecipe{}, err
	}
	return CreatedRecipe{ID: id, HouseholdID: householdID, Revision: 1}, nil
}

func replaceRecipeLines(ctx context.Context, tx *sqlx.Tx, recipeID string, ingredients []normalizedIngredient, steps []stepInput) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM recipe_ingredient WHERE recipe_id = ?", recipeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM recipe_step WHERE recipe_id = ?", recipeID); err != nil {
		return err
	}
	for idx, item := range ingredients {
		ingID, err := resolveIngredientID(ctx, tx, item.Name)
		if err != nil {
			return fmt.Errorf("resolve ingredient %q: %w", item.Name, err)
		}
		var qty any
		if item.Quantity != nil {
			qty = *item.Quantity
		}
		var qtyText any
		if item.QuantityText != nil {
			qtyText = *item.QuantityText
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recipe_ingredient
 (recipe_id, line_no, ingredient_id, quantity, quantity_text, unit) VALUES (?, ?, ?, ?, ?, ?)`,
			recipeID, idx+1, ingID, qty, qtyText, item.Unit); err != nil {
			return err
		}
	}
	for idx, st := range steps {
		if _, err := tx.ExecContext(ctx, `INSERT INTO recipe_step
 (recipe_id, step_no, instruction, heat, minutes, tip) VALUES (?, ?, ?, ?, ?, ?)`,
			recipeID, idx+1, st.Instruction, st.Heat, st.Minutes, st.Tip); err != nil {
			return err
		}
	}
	return nil
}

func lockLiveRecipe(ctx context.Context, tx *sqlx.Tx, householdID, recipeID string) (int64, error) {
	var revision int64
	err := tx.GetContext(ctx, &revision, `SELECT revision FROM recipe
 WHERE household_id = ? AND id = ? AND archived_at IS NULL FOR UPDATE`, householdID, recipeID)
	return revision, err
}

func updateRecipeRow(ctx context.Context, tx *sqlx.Tx, householdID, recipeID string, in writeInput) error {
	if taken, err := liveRecipeNameExists(ctx, tx, householdID, in.Name, recipeID); err != nil {
		return err
	} else if taken {
		return apperr.ErrRecipeNameTaken
	}
	if _, err := tx.ExecContext(ctx, `UPDATE recipe
 SET name = ?, category = ?, difficulty = ?, base_servings = ?, cover_key = ?, cooking_note = ?,
     specialty_user_id = ?, revision = revision + 1, updated_at = GREATEST(UTC_TIMESTAMP(6), created_at)
 WHERE household_id = ? AND id = ? AND archived_at IS NULL`,
		in.Name, in.Category, in.Difficulty, in.BaseServings, in.CoverKey, in.CookingNote,
		in.SpecialtyUserID, householdID, recipeID); err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return apperr.ErrRecipeNameTaken
		}
		return err
	}
	return replaceRecipeLines(ctx, tx, recipeID, in.Ingredients, in.Steps)
}

func archiveRecipeRow(ctx context.Context, tx *sqlx.Tx, householdID, recipeID string) error {
	var archived sql.NullTime
	err := tx.GetContext(ctx, &archived, `SELECT archived_at FROM recipe
 WHERE household_id = ? AND id = ? FOR UPDATE`, householdID, recipeID)
	if err != nil {
		return err
	}
	if archived.Valid {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE recipe
 SET archived_at = GREATEST(UTC_TIMESTAMP(6), created_at), updated_at = GREATEST(UTC_TIMESTAMP(6), created_at)
 WHERE household_id = ? AND id = ? AND archived_at IS NULL`, householdID, recipeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM recipe_favorite WHERE household_id = ? AND recipe_id = ?", householdID, recipeID); err != nil {
		return err
	}
	var affectedMealIDs []int64
	if err := tx.SelectContext(ctx, &affectedMealIDs, `SELECT m.id FROM meal m JOIN meal_dish d ON d.meal_id = m.id
 WHERE m.household_id = ? AND d.recipe_id = ? AND m.status IN ('draft', 'pending') ORDER BY m.id FOR UPDATE`, householdID, recipeID); err != nil {
		return err
	}
	for _, mealID := range affectedMealIDs {
		if _, err := tx.ExecContext(ctx, "DELETE FROM meal_dish WHERE meal_id = ? AND recipe_id = ?", mealID, recipeID); err != nil {
			return err
		}
		if err := repackMealPositions(ctx, tx, mealID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE meal SET revision = revision + 1 WHERE id = ?", mealID); err != nil {
			return err
		}
	}
	return nil
}

func repackMealPositions(ctx context.Context, tx *sqlx.Tx, mealID int64) error {
	var recipeIDs []int64
	if err := tx.SelectContext(ctx, &recipeIDs, "SELECT recipe_id FROM meal_dish WHERE meal_id = ? ORDER BY position", mealID); err != nil {
		return err
	}
	for i, rid := range recipeIDs {
		if _, err := tx.ExecContext(ctx, "UPDATE meal_dish SET position = ? WHERE meal_id = ? AND recipe_id = ?", -(i + 1), mealID, rid); err != nil {
			return err
		}
	}
	for i, rid := range recipeIDs {
		if _, err := tx.ExecContext(ctx, "UPDATE meal_dish SET position = ? WHERE meal_id = ? AND recipe_id = ?", i+1, mealID, rid); err != nil {
			return err
		}
	}
	return nil
}

func setFavoriteRow(ctx context.Context, tx *sqlx.Tx, householdID, userID, recipeID string, favorited bool) error {
	var exists bool
	if err := tx.GetContext(ctx, &exists, "SELECT EXISTS(SELECT 1 FROM recipe WHERE household_id = ? AND id = ? AND archived_at IS NULL)", householdID, recipeID); err != nil {
		return err
	}
	if !exists {
		return sql.ErrNoRows
	}
	if favorited {
		_, err := tx.ExecContext(ctx, "INSERT IGNORE INTO recipe_favorite (household_id, user_id, recipe_id) VALUES (?, ?, ?)", householdID, userID, recipeID)
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM recipe_favorite WHERE household_id = ? AND user_id = ? AND recipe_id = ?", householdID, userID, recipeID)
	return err
}

const baseRecipeSelect = `SELECT
 CAST(r.id AS CHAR) AS id,
 CAST(r.household_id AS CHAR) AS household_id,
 r.name,
 r.category,
 r.difficulty,
 r.base_servings,
 r.cover_key,
 iu.read_url AS uploaded_url,
 r.cooking_note,
 CAST(r.created_by AS CHAR) AS created_by,
 CAST(r.specialty_user_id AS CHAR) AS specialty_user_id,
 COALESCE(m.display_name, a.nickname, '') AS specialty_name,
 CAST(r.source_note_id AS CHAR) AS source_note_id,
 r.revision,
 COALESCE((SELECT SUM(s.minutes) FROM recipe_step s WHERE s.recipe_id = r.id), 0) AS total_minutes,
 COALESCE((SELECT COUNT(*) FROM meal_completion_dish mcd
   JOIN meal ml ON ml.id = mcd.meal_id AND ml.status = 'completed'
   WHERE mcd.household_id = r.household_id AND mcd.recipe_id = r.id), 0)
 + COALESCE((SELECT COUNT(*) FROM cook_run_dish cd
   JOIN cook_run cr ON cr.id = cd.run_id AND cr.state = 'finished'
   WHERE cd.household_id = r.household_id AND cd.recipe_id = r.id
     AND NOT EXISTS (SELECT 1 FROM meal_completion_dish mcd2 WHERE mcd2.meal_id = cr.meal_id AND mcd2.recipe_id = cd.recipe_id)), 0) AS times_cooked,
 GREATEST(
   COALESCE((SELECT MAX(ml.completed_at) FROM meal_completion_dish mcd
     JOIN meal ml ON ml.id = mcd.meal_id AND ml.status = 'completed'
     WHERE mcd.household_id = r.household_id AND mcd.recipe_id = r.id), TIMESTAMP('1970-01-01 00:00:00')),
   COALESCE((SELECT MAX(cr.ended_at) FROM cook_run_dish cd
     JOIN cook_run cr ON cr.id = cd.run_id AND cr.state = 'finished'
     WHERE cd.household_id = r.household_id AND cd.recipe_id = r.id), TIMESTAMP('1970-01-01 00:00:00'))
 ) AS last_cooked_at_raw,
 (EXISTS(SELECT 1 FROM meal_completion_dish mcd JOIN meal ml ON ml.id = mcd.meal_id AND ml.status = 'completed' WHERE mcd.household_id = r.household_id AND mcd.recipe_id = r.id)
  OR EXISTS(SELECT 1 FROM cook_run_dish cd JOIN cook_run cr ON cr.id = cd.run_id AND cr.state = 'finished' WHERE cd.household_id = r.household_id AND cd.recipe_id = r.id)) AS has_cooked,
 (rf.user_id IS NOT NULL) AS favorited,
 (r.archived_at IS NOT NULL) AS archived
FROM recipe r
LEFT JOIN household_member m ON m.household_id = r.household_id AND m.user_id = r.specialty_user_id
LEFT JOIN note n ON n.id = r.source_note_id
LEFT JOIN app_user a ON a.id = n.author_id
LEFT JOIN image_upload iu ON iu.object_key = r.cover_key
LEFT JOIN recipe_favorite rf ON rf.user_id = ? AND rf.recipe_id = r.id`

func readLiveRecipe(ctx context.Context, q sqlx.QueryerContext, householdID, userID, recipeID string, reader URLReader) (Recipe, error) {
	var row recipeRow
	err := sqlx.GetContext(ctx, q, &row, baseRecipeSelect+` WHERE r.household_id = ? AND r.id = ? AND r.archived_at IS NULL`, userID, householdID, recipeID)
	if err != nil {
		return Recipe{}, err
	}
	items, err := hydrateRecipes(ctx, q, []recipeRow{row}, reader)
	if err != nil {
		return Recipe{}, err
	}
	return items[0], nil
}

type listFilter struct {
	Category  string
	Query     string
	Favorited bool
	AfterID   string
	Limit     int
}

func queryLiveRecipes(ctx context.Context, q sqlx.QueryerContext, householdID, userID string, f listFilter, reader URLReader) ([]Recipe, error) {
	var conds []string
	args := []any{userID, householdID}
	conds = append(conds, "r.household_id = ?", "r.archived_at IS NULL")
	if f.Category != "" {
		conds = append(conds, "r.category = ?")
		args = append(args, f.Category)
	}
	if f.Favorited {
		conds = append(conds, "rf.user_id IS NOT NULL")
	}
	if f.Query != "" {
		like := "%" + escapeLike(f.Query) + "%"
		conds = append(conds, `(r.name LIKE ? ESCAPE '\\' OR COALESCE(m.display_name, a.nickname, '') LIKE ? ESCAPE '\\'
 OR EXISTS (SELECT 1 FROM recipe_ingredient ri JOIN ingredient i ON i.id = ri.ingredient_id WHERE ri.recipe_id = r.id AND i.name LIKE ? ESCAPE '\\'))`)
		args = append(args, like, like, like)
	}
	if f.AfterID != "" && f.AfterID != "0" {
		var anchorRank int
		err := sqlx.GetContext(ctx, q, &anchorRank, `SELECT FIELD(category, '荤菜', '素菜', '汤', '主食')
 FROM recipe WHERE household_id = ? AND id = ?`, householdID, f.AfterID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &apperr.ValidationError{Field: "cursor", Reason: "分页游标无效"}
		}
		if err != nil {
			return nil, err
		}
		conds = append(conds, "(FIELD(r.category, '荤菜', '素菜', '汤', '主食') > ? OR (FIELD(r.category, '荤菜', '素菜', '汤', '主食') = ? AND r.id > ?))")
		args = append(args, anchorRank, anchorRank, f.AfterID)
	}
	sqlText := baseRecipeSelect + " WHERE " + strings.Join(conds, " AND ") +
		" ORDER BY FIELD(r.category, '荤菜', '素菜', '汤', '主食') ASC, r.id ASC"
	if f.Limit > 0 {
		sqlText += " LIMIT ?"
		args = append(args, f.Limit)
	}
	var rows []recipeRow
	if err := sqlx.SelectContext(ctx, q, &rows, sqlText, args...); err != nil {
		return nil, err
	}
	return hydrateRecipes(ctx, q, rows, reader)
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func hydrateRecipes(ctx context.Context, q sqlx.QueryerContext, rows []recipeRow, reader URLReader) ([]Recipe, error) {
	if len(rows) == 0 {
		return []Recipe{}, nil
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	ingQuery, ingArgs, err := sqlx.In(`SELECT CAST(ri.recipe_id AS CHAR) AS recipe_id, i.name, ri.quantity, ri.quantity_text, ri.unit
 FROM recipe_ingredient ri JOIN ingredient i ON i.id = ri.ingredient_id
 WHERE ri.recipe_id IN (?) ORDER BY ri.recipe_id, ri.line_no`, ids)
	if err != nil {
		return nil, err
	}
	var ingRows []struct {
		RecipeID     string          `db:"recipe_id"`
		Name         string          `db:"name"`
		Quantity     sql.NullFloat64 `db:"quantity"`
		QuantityText sql.NullString  `db:"quantity_text"`
		Unit         string          `db:"unit"`
	}
	if err := sqlx.SelectContext(ctx, q, &ingRows, ingQuery, ingArgs...); err != nil {
		return nil, err
	}
	ingByRecipe := make(map[string][]Ingredient, len(rows))
	for _, ir := range ingRows {
		item := Ingredient{Name: ir.Name, Unit: ir.Unit}
		if ir.Quantity.Valid {
			val := ir.Quantity.Float64
			item.Quantity = &val
			item.Amount = formatQuantity(val)
		} else if ir.QuantityText.Valid {
			item.QuantityText = ir.QuantityText.String
			item.Amount = ir.QuantityText.String
		}
		ingByRecipe[ir.RecipeID] = append(ingByRecipe[ir.RecipeID], item)
	}

	stepQuery, stepArgs, err := sqlx.In(`SELECT CAST(recipe_id AS CHAR) AS recipe_id, step_no, instruction, heat, minutes, tip
 FROM recipe_step WHERE recipe_id IN (?) ORDER BY recipe_id, step_no`, ids)
	if err != nil {
		return nil, err
	}
	var stepRows []struct {
		RecipeID    string `db:"recipe_id"`
		StepNo      int    `db:"step_no"`
		Instruction string `db:"instruction"`
		Heat        string `db:"heat"`
		Minutes     int    `db:"minutes"`
		Tip         string `db:"tip"`
	}
	if err := sqlx.SelectContext(ctx, q, &stepRows, stepQuery, stepArgs...); err != nil {
		return nil, err
	}
	stepsByRecipe := make(map[string][]Step, len(rows))
	for _, sr := range stepRows {
		stepsByRecipe[sr.RecipeID] = append(stepsByRecipe[sr.RecipeID], Step{
			StepNo:      sr.StepNo,
			Instruction: sr.Instruction,
			Heat:        sr.Heat,
			Minutes:     sr.Minutes,
			Tip:         sr.Tip,
		})
	}

	out := make([]Recipe, 0, len(rows))
	for _, r := range rows {
		var coverKey *string
		var coverURL string
		if r.CoverKey.Valid && r.CoverKey.String != "" {
			k := r.CoverKey.String
			coverKey = &k
			if strings.HasPrefix(k, "xh/photos/") {
				if reader != nil {
					coverURL = reader.ReadURL(k)
				} else if r.UploadedURL.Valid {
					coverURL = r.UploadedURL.String
				}
			}
		}
		var specID *string
		if r.SpecialtyUserID.Valid {
			s := r.SpecialtyUserID.String
			specID = &s
		}
		var srcNoteID *string
		if r.SourceNoteID.Valid {
			s := r.SourceNoteID.String
			srcNoteID = &s
		}
		var lastCooked *time.Time
		if r.HasCooked && r.LastCookedAtRaw.Valid {
			t := r.LastCookedAtRaw.Time.UTC()
			lastCooked = &t
		}
		ings := ingByRecipe[r.ID]
		if ings == nil {
			ings = []Ingredient{}
		}
		steps := stepsByRecipe[r.ID]
		if steps == nil {
			steps = []Step{}
		}
		out = append(out, Recipe{
			ID:              r.ID,
			HouseholdID:     r.HouseholdID,
			Name:            r.Name,
			Category:        r.Category,
			Difficulty:      r.Difficulty,
			BaseServings:    r.BaseServings,
			CoverKey:        coverKey,
			CoverURL:        coverURL,
			CookingNote:     r.CookingNote,
			CreatedBy:       r.CreatedBy,
			SpecialtyUserID: specID,
			SpecialtyName:   r.SpecialtyName,
			SourceNoteID:    srcNoteID,
			Revision:        r.Revision,
			TotalMinutes:    r.TotalMinutes,
			TimesCooked:     r.TimesCooked,
			LastCookedAt:    lastCooked,
			Favorited:       r.Favorited,
			Archived:        r.Archived,
			Ingredients:     ings,
			Steps:           steps,
		})
	}
	return out, nil
}
