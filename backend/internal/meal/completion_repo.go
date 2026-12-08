package meal

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/recipe"
	"xh_kit/backend/internal/token"
)

func freezeMealCompletion(ctx context.Context, tx *sqlx.Tx, householdID, mealID string, dishes []dishRow, recipeMap map[string]recipe.Recipe) error {
	if _, err := tx.ExecContext(ctx, `UPDATE meal
 SET status = 'completed',
     completed_at = GREATEST(UTC_TIMESTAMP(6), created_at),
     closed_at = COALESCE(closed_at, GREATEST(UTC_TIMESTAMP(6), created_at)),
     revision = revision + 1
 WHERE household_id = ? AND id = ? AND status = 'pending'`, householdID, mealID); err != nil {
		return err
	}
	for i, d := range dishes {
		rec, ok := recipeMap[d.RecipeID]
		if !ok {
			continue
		}
		var coverKey any
		if rec.CoverKey != nil && *rec.CoverKey != "" {
			coverKey = *rec.CoverKey
		}
		var specUserID any
		if rec.SpecialtyUserID != nil && *rec.SpecialtyUserID != "" {
			specUserID = *rec.SpecialtyUserID
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO meal_completion_dish
 (household_id, meal_id, recipe_id, position, added_by, added_by_name, dish_name, category, difficulty,
  base_servings, cover_key, cooking_note, specialty_user_id, specialty_name, total_minutes)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			householdID, mealID, d.RecipeID, i+1, d.AddedBy, d.AddedByName,
			rec.Name, rec.Category, rec.Difficulty, rec.BaseServings,
			coverKey, rec.CookingNote, specUserID, rec.SpecialtyName, rec.TotalMinutes); err != nil {
			return err
		}
		for idx, ing := range rec.Ingredients {
			var qty any
			var qtyText any
			if ing.Quantity != nil {
				qty = *ing.Quantity
			} else if strings.TrimSpace(ing.QuantityText) != "" {
				qtyText = strings.TrimSpace(ing.QuantityText)
			} else if strings.TrimSpace(ing.Amount) != "" {
				qtyText = strings.TrimSpace(ing.Amount)
			} else {
				qtyText = "适量"
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO meal_completion_ingredient
 (meal_id, recipe_id, line_no, ingredient_name, quantity, quantity_text, unit)
 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				mealID, d.RecipeID, idx+1, ing.Name, qty, qtyText, ing.Unit); err != nil {
				return err
			}
		}
		for idx, st := range rec.Steps {
			stepNo := st.StepNo
			if stepNo <= 0 {
				stepNo = idx + 1
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO meal_completion_step
 (meal_id, recipe_id, step_no, instruction, heat, minutes, tip)
 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				mealID, d.RecipeID, stepNo, st.Instruction, st.Heat, st.Minutes, st.Tip); err != nil {
				return err
			}
		}
	}
	return nil
}

func loadCompletionSnapshots(ctx context.Context, q sqlx.QueryerContext, householdID string, mealIDs []string, reader URLReader) (map[string][]Dish, error) {
	result := make(map[string][]Dish)
	dishQuery, dishArgs, err := sqlx.In(`SELECT
 CAST(d.meal_id AS CHAR) AS meal_id,
 CAST(d.recipe_id AS CHAR) AS recipe_id,
 d.position,
 CAST(d.added_by AS CHAR) AS added_by,
 d.added_by_name,
 d.dish_name,
 d.category,
 d.difficulty,
 d.base_servings,
 d.cover_key,
 iu.read_url AS uploaded_url,
 d.cooking_note,
 CAST(d.specialty_user_id AS CHAR) AS specialty_user_id,
 d.specialty_name,
 d.total_minutes
FROM meal_completion_dish d
LEFT JOIN image_upload iu ON iu.object_key = d.cover_key
WHERE d.household_id = ? AND d.meal_id IN (?)
ORDER BY d.meal_id, d.position`, householdID, mealIDs)
	if err != nil {
		return nil, err
	}
	var dishRows []struct {
		MealID          string         `db:"meal_id"`
		RecipeID        string         `db:"recipe_id"`
		Position        int            `db:"position"`
		AddedBy         string         `db:"added_by"`
		AddedByName     string         `db:"added_by_name"`
		DishName        string         `db:"dish_name"`
		Category        string         `db:"category"`
		Difficulty      string         `db:"difficulty"`
		BaseServings    int            `db:"base_servings"`
		CoverKey        sql.NullString `db:"cover_key"`
		UploadedURL     sql.NullString `db:"uploaded_url"`
		CookingNote     string         `db:"cooking_note"`
		SpecialtyUserID sql.NullString `db:"specialty_user_id"`
		SpecialtyName   string         `db:"specialty_name"`
		TotalMinutes    int            `db:"total_minutes"`
	}
	if err := sqlx.SelectContext(ctx, q, &dishRows, dishQuery, dishArgs...); err != nil {
		return nil, err
	}
	if len(dishRows) == 0 {
		return result, nil
	}

	ingQuery, ingArgs, err := sqlx.In(`SELECT
 CAST(meal_id AS CHAR) AS meal_id,
 CAST(recipe_id AS CHAR) AS recipe_id,
 ingredient_name,
 quantity,
 quantity_text,
 unit
FROM meal_completion_ingredient
WHERE meal_id IN (?)
ORDER BY meal_id, recipe_id, line_no`, mealIDs)
	if err != nil {
		return nil, err
	}
	var ingRows []struct {
		MealID       string          `db:"meal_id"`
		RecipeID     string          `db:"recipe_id"`
		Name         string          `db:"ingredient_name"`
		Quantity     sql.NullFloat64 `db:"quantity"`
		QuantityText sql.NullString  `db:"quantity_text"`
		Unit         string          `db:"unit"`
	}
	if err := sqlx.SelectContext(ctx, q, &ingRows, ingQuery, ingArgs...); err != nil {
		return nil, err
	}
	ingByKey := make(map[string][]recipe.Ingredient)
	for _, ir := range ingRows {
		item := recipe.Ingredient{Name: ir.Name, Unit: ir.Unit}
		if ir.Quantity.Valid {
			val := ir.Quantity.Float64
			item.Quantity = &val
			item.Amount = strconv.FormatFloat(val, 'f', -1, 64)
		} else if ir.QuantityText.Valid {
			item.QuantityText = ir.QuantityText.String
			item.Amount = ir.QuantityText.String
		}
		k := ir.MealID + ":" + ir.RecipeID
		ingByKey[k] = append(ingByKey[k], item)
	}

	stepQuery, stepArgs, err := sqlx.In(`SELECT
 CAST(meal_id AS CHAR) AS meal_id,
 CAST(recipe_id AS CHAR) AS recipe_id,
 step_no,
 instruction,
 heat,
 minutes,
 tip
FROM meal_completion_step
WHERE meal_id IN (?)
ORDER BY meal_id, recipe_id, step_no`, mealIDs)
	if err != nil {
		return nil, err
	}
	var stepRows []struct {
		MealID      string `db:"meal_id"`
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
	stepsByKey := make(map[string][]recipe.Step)
	for _, sr := range stepRows {
		k := sr.MealID + ":" + sr.RecipeID
		stepsByKey[k] = append(stepsByKey[k], recipe.Step{
			StepNo:      sr.StepNo,
			Instruction: sr.Instruction,
			Heat:        sr.Heat,
			Minutes:     sr.Minutes,
			Tip:         sr.Tip,
		})
	}

	for _, dr := range dishRows {
		var coverKey *string
		var coverURL string
		if dr.CoverKey.Valid && dr.CoverKey.String != "" {
			ck := dr.CoverKey.String
			coverKey = &ck
			if strings.HasPrefix(ck, "xh/photos/") {
				if reader != nil {
					coverURL = reader.ReadURL(ck)
				} else if dr.UploadedURL.Valid {
					coverURL = dr.UploadedURL.String
				}
			}
		}
		var specID *string
		if dr.SpecialtyUserID.Valid && dr.SpecialtyUserID.String != "" {
			s := dr.SpecialtyUserID.String
			specID = &s
		}
		k := dr.MealID + ":" + dr.RecipeID
		ings := ingByKey[k]
		if ings == nil {
			ings = []recipe.Ingredient{}
		}
		steps := stepsByKey[k]
		if steps == nil {
			steps = []recipe.Step{}
		}
		snap := recipe.Recipe{
			ID:              dr.RecipeID,
			HouseholdID:     householdID,
			Name:            dr.DishName,
			Category:        dr.Category,
			Difficulty:      dr.Difficulty,
			BaseServings:    dr.BaseServings,
			CoverKey:        coverKey,
			CoverURL:        coverURL,
			CookingNote:     dr.CookingNote,
			SpecialtyUserID: specID,
			SpecialtyName:   dr.SpecialtyName,
			TotalMinutes:    dr.TotalMinutes,
			Ingredients:     ings,
			Steps:           steps,
		}
		result[dr.MealID] = append(result[dr.MealID], Dish{
			RecipeID:    dr.RecipeID,
			AddedBy:     dr.AddedBy,
			AddedByName: dr.AddedByName,
			Position:    dr.Position,
			Recipe:      &snap,
		})
	}
	return result, nil
}

func queryHouseholdNameAndCookCount(ctx context.Context, q sqlx.QueryerContext, householdID string) (string, int, error) {
	var row struct {
		Name      string `db:"name"`
		CookCount int    `db:"cook_count"`
	}
	err := sqlx.GetContext(ctx, q, &row, `SELECT
 h.name,
 (SELECT COUNT(*) FROM meal m
  WHERE m.household_id = h.id
    AND (m.status = 'completed'
         OR EXISTS (SELECT 1 FROM cook_run cr WHERE cr.meal_id = m.id AND cr.state = 'finished'))) AS cook_count
FROM household h
WHERE h.id = ? AND h.dissolved_at IS NULL`, householdID)
	return row.Name, row.CookCount, err
}

func queryHouseholdStats(ctx context.Context, q sqlx.QueryerContext, householdID string, reader URLReader) (Stats, error) {
	name, cookCount, err := queryHouseholdNameAndCookCount(ctx, q, householdID)
	if err != nil {
		return Stats{}, err
	}
	var recipeCount int
	if err := sqlx.GetContext(ctx, q, &recipeCount, `SELECT COUNT(*) FROM recipe WHERE household_id = ? AND archived_at IS NULL`, householdID); err != nil {
		return Stats{}, err
	}

	var topRows []struct {
		RecipeID        string         `db:"recipe_id"`
		Name            string         `db:"name"`
		Category        string         `db:"category"`
		CoverKey        sql.NullString `db:"cover_key"`
		UploadedURL     sql.NullString `db:"uploaded_url"`
		SpecialtyUserID sql.NullString `db:"specialty_user_id"`
		SpecialtyName   string         `db:"specialty_name"`
		TimesCooked     int            `db:"times_cooked"`
		LastCookedAt    sql.NullTime   `db:"last_cooked_at"`
	}
	if err := sqlx.SelectContext(ctx, q, &topRows, `SELECT
 CAST(v.recipe_id AS CHAR) AS recipe_id,
 v.name,
 v.category,
 r.cover_key,
 iu.read_url AS uploaded_url,
 CAST(v.specialty_user_id AS CHAR) AS specialty_user_id,
 COALESCE(v.specialty_name, '') AS specialty_name,
 v.times_cooked,
 v.last_cooked_at
FROM v_recipe_summary v
JOIN recipe r ON r.id = v.recipe_id
LEFT JOIN image_upload iu ON iu.object_key = r.cover_key
WHERE v.household_id = ? AND v.times_cooked > 0
ORDER BY v.times_cooked DESC, v.last_cooked_at DESC, v.recipe_id ASC
LIMIT 4`, householdID); err != nil {
		return Stats{}, err
	}
	top := make([]TopRecipe, 0, len(topRows))
	for _, tr := range topRows {
		var coverKey *string
		var coverURL string
		if tr.CoverKey.Valid && tr.CoverKey.String != "" {
			ck := tr.CoverKey.String
			coverKey = &ck
			if strings.HasPrefix(ck, "xh/photos/") {
				if reader != nil {
					coverURL = reader.ReadURL(ck)
				} else if tr.UploadedURL.Valid {
					coverURL = tr.UploadedURL.String
				}
			}
		}
		var specID *string
		if tr.SpecialtyUserID.Valid && tr.SpecialtyUserID.String != "" {
			s := tr.SpecialtyUserID.String
			specID = &s
		}
		var lastCooked *time.Time
		if tr.LastCookedAt.Valid {
			t := tr.LastCookedAt.Time.UTC()
			lastCooked = &t
		}
		top = append(top, TopRecipe{
			RecipeID:        tr.RecipeID,
			Name:            tr.Name,
			Category:        tr.Category,
			CoverKey:        coverKey,
			CoverURL:        coverURL,
			SpecialtyUserID: specID,
			SpecialtyName:   tr.SpecialtyName,
			TimesCooked:     tr.TimesCooked,
			LastCookedAt:    lastCooked,
		})
	}

	var memberRows []struct {
		UserID         string `db:"user_id"`
		DisplayName    string `db:"display_name"`
		CookingBio     string `db:"cooking_bio"`
		IsOwner        bool   `db:"is_owner"`
		SpecialtyCount int    `db:"specialty_count"`
		MadeCount      int    `db:"made_count"`
	}
	if err := sqlx.SelectContext(ctx, q, &memberRows, `SELECT
 CAST(hm.user_id AS CHAR) AS user_id,
 hm.display_name,
 hm.cooking_bio,
 (h.owner_id = hm.user_id) AS is_owner,
 COALESCE((SELECT COUNT(*) FROM recipe r
   WHERE r.household_id = hm.household_id AND r.specialty_user_id = hm.user_id AND r.archived_at IS NULL), 0) AS specialty_count,
 COALESCE((SELECT SUM(v.times_cooked) FROM v_recipe_summary v
   WHERE v.household_id = hm.household_id AND v.specialty_user_id = hm.user_id), 0) AS made_count
FROM household_member hm
JOIN household h ON h.id = hm.household_id
WHERE hm.household_id = ? AND hm.left_at IS NULL
ORDER BY hm.joined_at ASC, hm.user_id ASC`, householdID); err != nil {
		return Stats{}, err
	}
	members := make([]MemberStat, 0, len(memberRows))
	for _, mr := range memberRows {
		members = append(members, MemberStat{
			UserID:         mr.UserID,
			DisplayName:    mr.DisplayName,
			CookingBio:     mr.CookingBio,
			IsOwner:        mr.IsOwner,
			SpecialtyCount: mr.SpecialtyCount,
			MadeCount:      mr.MadeCount,
		})
	}

	return Stats{
		HouseholdID:   householdID,
		HouseholdName: name,
		RecipeCount:   recipeCount,
		CookCount:     cookCount,
		TopRecipes:    top,
		Members:       members,
	}, nil
}

func insertMealRecordShare(ctx context.Context, tx *sqlx.Tx, householdID, mealID, userID, rawToken string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO meal_record_share (household_id, meal_id, created_by, token_hash)
 VALUES (?, ?, ?, ?)`, householdID, mealID, userID, token.Digest(rawToken))
	return err
}

type mealRecordShareRow struct {
	HouseholdID string `db:"household_id"`
	MealID      string `db:"meal_id"`
}

func findMealRecordShare(ctx context.Context, q sqlx.QueryerContext, rawToken string) (mealRecordShareRow, error) {
	var row mealRecordShareRow
	err := sqlx.GetContext(ctx, q, &row, `SELECT CAST(household_id AS CHAR) AS household_id, CAST(meal_id AS CHAR) AS meal_id
 FROM meal_record_share WHERE token_hash = ?`, token.Digest(rawToken))
	if errors.Is(err, sql.ErrNoRows) {
		return mealRecordShareRow{}, sql.ErrNoRows
	}
	return row, err
}
