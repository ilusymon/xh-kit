package meal

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/recipe"
)

type mealRow struct {
	ID          string         `db:"id"`
	HouseholdID string         `db:"household_id"`
	ServiceDate sql.NullString `db:"service_date"`
	MealType    sql.NullString `db:"meal_type"`
	TargetAt    sql.NullTime   `db:"target_at"`
	Status      string         `db:"status"`
	Diners      int            `db:"diners"`
	Revision    int64          `db:"revision"`
	CreatedAt   time.Time      `db:"created_at"`
	CompletedAt sql.NullTime   `db:"completed_at"`
}

type dishRow struct {
	MealID      string `db:"meal_id"`
	RecipeID    string `db:"recipe_id"`
	AddedBy     string `db:"added_by"`
	AddedByName string `db:"added_by_name"`
	Position    int    `db:"position"`
}

const mealColumns = `SELECT
 CAST(m.id AS CHAR) AS id,
 CAST(m.household_id AS CHAR) AS household_id,
 DATE_FORMAT(m.service_date, '%Y-%m-%d') AS service_date,
 m.meal_type,
 m.target_at,
 m.status,
 m.diners,
 m.revision,
 m.created_at,
 m.completed_at
FROM meal m`

func findDraft(ctx context.Context, q sqlx.QueryerContext, householdID string, forUpdate bool) (*mealRow, error) {
	query := mealColumns + " WHERE m.household_id = ? AND m.status = 'draft'"
	if forUpdate {
		query += " FOR UPDATE"
	}
	var row mealRow
	err := sqlx.GetContext(ctx, q, &row, query, householdID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func findDraftByID(ctx context.Context, q sqlx.QueryerContext, householdID, draftID string) (*mealRow, error) {
	var row mealRow
	err := sqlx.GetContext(ctx, q, &row, mealColumns+" WHERE m.household_id = ? AND m.id = ? AND m.status = 'draft'", householdID, draftID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func ensureDraftForUpdate(ctx context.Context, tx *sqlx.Tx, householdID string) (mealRow, error) {
	existing, err := findDraft(ctx, tx, householdID, true)
	if err != nil {
		return mealRow{}, err
	}
	if existing != nil {
		return *existing, nil
	}
	defaultType := TypeDinner
	_, err = tx.ExecContext(ctx, `INSERT INTO meal (household_id, status, meal_type, diners, revision)
 VALUES (?, 'draft', ?, 4, 1)`, householdID, defaultType)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1062 {
			return mealRow{}, err
		}
	}
	created, err := findDraft(ctx, tx, householdID, true)
	if err != nil {
		return mealRow{}, err
	}
	if created == nil {
		return mealRow{}, sql.ErrNoRows
	}
	return *created, nil
}

func lockScheduledMeal(ctx context.Context, tx *sqlx.Tx, householdID, mealID string) (mealRow, error) {
	var row mealRow
	err := tx.GetContext(ctx, &row, mealColumns+` WHERE m.household_id = ? AND m.id = ? AND m.status <> 'draft' FOR UPDATE`, householdID, mealID)
	return row, err
}

func readScheduledMeal(ctx context.Context, q sqlx.QueryerContext, householdID, userID, mealID string, reader URLReader) (Meal, error) {
	var row mealRow
	if err := sqlx.GetContext(ctx, q, &row, mealColumns+` WHERE m.household_id = ? AND m.id = ? AND m.status <> 'draft'`, householdID, mealID); err != nil {
		return Meal{}, err
	}
	meals, err := hydrateMeals(ctx, q, householdID, userID, []mealRow{row}, reader)
	if err != nil {
		return Meal{}, err
	}
	return meals[0], nil
}

type mealFilter struct {
	Status      string
	ServiceDate string
	FromDate    string
	ToDate      string
	AfterID     string
	Limit       int
}

func queryScheduledMeals(ctx context.Context, q sqlx.QueryerContext, householdID, userID string, f mealFilter, reader URLReader) ([]Meal, error) {
	conds := []string{"m.household_id = ?", "m.status <> 'draft'"}
	args := []any{householdID}
	if f.Status != "" {
		conds = append(conds, "m.status = ?")
		args = append(args, f.Status)
	}
	if f.ServiceDate != "" {
		conds = append(conds, "m.service_date = ?")
		args = append(args, f.ServiceDate)
	}
	if f.FromDate != "" {
		conds = append(conds, "m.service_date >= ?")
		args = append(args, f.FromDate)
	}
	if f.ToDate != "" {
		conds = append(conds, "m.service_date <= ?")
		args = append(args, f.ToDate)
	}
	const rankExpr = "FIELD(m.meal_type, 'breakfast', 'lunch', 'dinner', 'snack')"
	if f.AfterID != "" && f.AfterID != "0" {
		var anchor struct {
			Date string `db:"service_date"`
			Rank int    `db:"rank_no"`
		}
		err := sqlx.GetContext(ctx, q, &anchor, `SELECT DATE_FORMAT(m.service_date, '%Y-%m-%d') AS service_date, `+rankExpr+` AS rank_no
 FROM meal m WHERE m.household_id = ? AND m.id = ? AND m.status <> 'draft'`, householdID, f.AfterID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &apperr.ValidationError{Field: "cursor", Reason: "分页游标无效"}
		}
		if err != nil {
			return nil, err
		}
		conds = append(conds, `(m.service_date > ? OR (m.service_date = ? AND `+rankExpr+` > ?) OR (m.service_date = ? AND `+rankExpr+` = ? AND m.id > ?))`)
		args = append(args, anchor.Date, anchor.Date, anchor.Rank, anchor.Date, anchor.Rank, f.AfterID)
	}
	sqlText := mealColumns + " WHERE " + strings.Join(conds, " AND ") +
		" ORDER BY m.service_date ASC, " + rankExpr + " ASC, m.id ASC"
	if f.Limit > 0 {
		sqlText += " LIMIT ?"
		args = append(args, f.Limit)
	}
	var rows []mealRow
	if err := sqlx.SelectContext(ctx, q, &rows, sqlText, args...); err != nil {
		return nil, err
	}
	return hydrateMeals(ctx, q, householdID, userID, rows, reader)
}

func setDraftDishState(ctx context.Context, tx *sqlx.Tx, householdID, mealID, recipeID, userID string, selected bool) error {
	if selected {
		var live bool
		if err := tx.GetContext(ctx, &live, `SELECT EXISTS(
 SELECT 1 FROM recipe WHERE household_id = ? AND id = ? AND archived_at IS NULL
)`, householdID, recipeID); err != nil {
			return err
		}
		if !live {
			return sql.ErrNoRows
		}
		var present bool
		if err := tx.GetContext(ctx, &present, "SELECT EXISTS(SELECT 1 FROM meal_dish WHERE meal_id = ? AND recipe_id = ?)", mealID, recipeID); err != nil {
			return err
		}
		if present {
			return nil
		}
		var nextPos int
		if err := tx.GetContext(ctx, &nextPos, "SELECT COALESCE(MAX(position), 0) + 1 FROM meal_dish WHERE meal_id = ?", mealID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO meal_dish (household_id, meal_id, recipe_id, added_by, position)
 VALUES (?, ?, ?, ?, ?)`, householdID, mealID, recipeID, userID, nextPos); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE meal SET revision = revision + 1 WHERE id = ?", mealID)
		return err
	}

	res, err := tx.ExecContext(ctx, "DELETE FROM meal_dish WHERE meal_id = ? AND recipe_id = ?", mealID, recipeID)
	if err != nil {
		return err
	}
	removed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if removed == 0 {
		return nil
	}
	if err := repackDishes(ctx, tx, mealID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE meal SET revision = revision + 1 WHERE id = ?", mealID)
	return err
}

func clearDraftDishes(ctx context.Context, tx *sqlx.Tx, mealID string) error {
	res, err := tx.ExecContext(ctx, "DELETE FROM meal_dish WHERE meal_id = ?", mealID)
	if err != nil {
		return err
	}
	removed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM shopping_check WHERE meal_id = ?", mealID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM shopping_extra WHERE meal_id = ?", mealID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shopping_share_meal
 SET invalidated_at = UTC_TIMESTAMP(6), from_draft = 0
 WHERE meal_id = ? AND from_draft = 1 AND invalidated_at IS NULL`, mealID); err != nil {
		return err
	}
	if removed > 0 {
		if _, err := tx.ExecContext(ctx, "UPDATE meal SET revision = revision + 1 WHERE id = ?", mealID); err != nil {
			return err
		}
	}
	return nil
}

func replaceDraftDishes(ctx context.Context, tx *sqlx.Tx, householdID, mealID, userID string, recipeIDs []string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM meal_dish WHERE meal_id = ?", mealID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM shopping_check WHERE meal_id = ?", mealID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM shopping_extra WHERE meal_id = ?", mealID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shopping_share_meal
 SET invalidated_at = UTC_TIMESTAMP(6), from_draft = 0
 WHERE meal_id = ? AND from_draft = 1 AND invalidated_at IS NULL`, mealID); err != nil {
		return err
	}
	for i, rid := range recipeIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO meal_dish (household_id, meal_id, recipe_id, added_by, position)
 VALUES (?, ?, ?, ?, ?)`, householdID, mealID, rid, userID, i+1); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "UPDATE meal SET revision = revision + 1 WHERE id = ?", mealID)
	return err
}

func updateDraftMeta(ctx context.Context, tx *sqlx.Tx, mealID string, mealType *string, hasDate bool, serviceDate *string) error {
	if mealType != nil {
		if _, err := tx.ExecContext(ctx, "UPDATE meal SET meal_type = ? WHERE id = ?", *mealType, mealID); err != nil {
			return err
		}
	}
	if hasDate {
		var val any
		if serviceDate != nil {
			val = *serviceDate
		}
		if _, err := tx.ExecContext(ctx, "UPDATE meal SET service_date = ? WHERE id = ?", val, mealID); err != nil {
			return err
		}
	}
	return nil
}

func loadLiveDraftDishes(ctx context.Context, tx *sqlx.Tx, mealID string) ([]dishRow, error) {
	var rows []dishRow
	err := tx.SelectContext(ctx, &rows, `SELECT
 CAST(d.meal_id AS CHAR) AS meal_id,
 CAST(d.recipe_id AS CHAR) AS recipe_id,
 CAST(d.added_by AS CHAR) AS added_by,
 m.display_name AS added_by_name,
 d.position
FROM meal_dish d
JOIN recipe r ON r.id = d.recipe_id AND r.archived_at IS NULL
JOIN household_member m ON m.household_id = d.household_id AND m.user_id = d.added_by
WHERE d.meal_id = ?
ORDER BY d.position`, mealID)
	return rows, err
}

func insertConfirmedMeal(ctx context.Context, tx *sqlx.Tx, householdID string, draft mealRow, dishes []dishRow, serviceDate, mealType string, targetAt *time.Time) (string, error) {
	var targetVal any
	if targetAt != nil {
		targetVal = targetAt.UTC()
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO meal (household_id, service_date, meal_type, target_at, status, diners, revision)
 VALUES (?, ?, ?, ?, 'pending', ?, 1)`, householdID, serviceDate, mealType, targetVal, draft.Diners)
	if err != nil {
		return "", err
	}
	rawID, err := res.LastInsertId()
	if err != nil {
		return "", err
	}
	newID := strconv.FormatInt(rawID, 10)
	for i, d := range dishes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO meal_dish (household_id, meal_id, recipe_id, added_by, position)
 VALUES (?, ?, ?, ?, ?)`, householdID, newID, d.RecipeID, d.AddedBy, i+1); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE shopping_check SET meal_id = ? WHERE meal_id = ?", newID, draft.ID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE shopping_extra SET meal_id = ? WHERE meal_id = ?", newID, draft.ID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shopping_share_meal
 SET meal_id = ?, from_draft = 0, resolved_from_draft = 1
 WHERE household_id = ? AND meal_id = ? AND from_draft = 1 AND invalidated_at IS NULL`, newID, householdID, draft.ID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM meal_dish WHERE meal_id = ?", draft.ID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE meal
 SET service_date = NULL, target_at = NULL, meal_type = 'dinner', diners = 4, revision = revision + 1
 WHERE id = ?`, draft.ID); err != nil {
		return "", err
	}
	return newID, nil
}

func replacePendingMealDishes(ctx context.Context, tx *sqlx.Tx, householdID, mealID, callerID string, recipeIDs []string) error {
	var liveCount int
	checkQuery, checkArgs, err := sqlx.In("SELECT COUNT(*) FROM recipe WHERE household_id = ? AND archived_at IS NULL AND id IN (?)", householdID, recipeIDs)
	if err != nil {
		return err
	}
	if err := tx.GetContext(ctx, &liveCount, checkQuery, checkArgs...); err != nil {
		return err
	}
	if liveCount != len(recipeIDs) {
		return sql.ErrNoRows
	}

	var existing []struct {
		RecipeID string `db:"recipe_id"`
		AddedBy  string `db:"added_by"`
	}
	if err := tx.SelectContext(ctx, &existing, "SELECT CAST(recipe_id AS CHAR) AS recipe_id, CAST(added_by AS CHAR) AS added_by FROM meal_dish WHERE meal_id = ?", mealID); err != nil {
		return err
	}
	addedByMap := make(map[string]string, len(existing))
	for _, e := range existing {
		addedByMap[e.RecipeID] = e.AddedBy
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM meal_dish WHERE meal_id = ?", mealID); err != nil {
		return err
	}
	for i, rid := range recipeIDs {
		by := addedByMap[rid]
		if by == "" {
			by = callerID
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO meal_dish (household_id, meal_id, recipe_id, added_by, position)
 VALUES (?, ?, ?, ?, ?)`, householdID, mealID, rid, by, i+1); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "UPDATE meal SET revision = revision + 1 WHERE id = ?", mealID)
	return err
}

func repackDishes(ctx context.Context, tx *sqlx.Tx, mealID string) error {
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

func hydrateMeals(ctx context.Context, q sqlx.QueryerContext, householdID, userID string, rows []mealRow, reader URLReader) ([]Meal, error) {
	if len(rows) == 0 {
		return []Meal{}, nil
	}
	mealIDs := make([]string, len(rows))
	var hasCompleted bool
	var completedIDs []string
	for i, r := range rows {
		mealIDs[i] = r.ID
		if r.Status == StatusCompleted {
			hasCompleted = true
			completedIDs = append(completedIDs, r.ID)
		}
	}

	dQuery, dArgs, err := sqlx.In(`SELECT
 CAST(d.meal_id AS CHAR) AS meal_id,
 CAST(d.recipe_id AS CHAR) AS recipe_id,
 CAST(d.added_by AS CHAR) AS added_by,
 m.display_name AS added_by_name,
 d.position
FROM meal_dish d
JOIN household_member m ON m.household_id = d.household_id AND m.user_id = d.added_by
WHERE d.meal_id IN (?)
ORDER BY d.meal_id, d.position`, mealIDs)
	if err != nil {
		return nil, err
	}
	var allDishRows []dishRow
	if err := sqlx.SelectContext(ctx, q, &allDishRows, dQuery, dArgs...); err != nil {
		return nil, err
	}

	// For completed meals, prefer manual completion snapshots and fall back to legacy cook_run snapshots.
	snapshotByMeal := make(map[string][]Dish)
	if len(completedIDs) > 0 {
		compMap, err := loadCompletionSnapshots(ctx, q, householdID, completedIDs, reader)
		if err != nil {
			return nil, err
		}
		for mid, ds := range compMap {
			snapshotByMeal[mid] = ds
		}
		var legacyIDs []string
		for _, mid := range completedIDs {
			if len(snapshotByMeal[mid]) == 0 {
				legacyIDs = append(legacyIDs, mid)
			}
		}
		if len(legacyIDs) > 0 {
			snapMap, err := loadCookRunSnapshots(ctx, q, householdID, legacyIDs, reader)
			if err != nil {
				return nil, err
			}
			for mid, ds := range snapMap {
				snapshotByMeal[mid] = ds
			}
		}
	}

	recipeIDSet := make(map[string]struct{}, len(allDishRows))
	for _, dr := range allDishRows {
		recipeIDSet[dr.RecipeID] = struct{}{}
	}
	recipeIDs := make([]string, 0, len(recipeIDSet))
	for id := range recipeIDSet {
		recipeIDs = append(recipeIDs, id)
	}
	recipeMap, err := recipe.LoadMap(ctx, q, householdID, userID, recipeIDs, hasCompleted, reader)
	if err != nil {
		return nil, err
	}

	dishesByMeal := make(map[string][]dishRow, len(rows))
	for _, dr := range allDishRows {
		dishesByMeal[dr.MealID] = append(dishesByMeal[dr.MealID], dr)
	}

	out := make([]Meal, 0, len(rows))
	for _, r := range rows {
		var svcDate *string
		if r.ServiceDate.Valid && r.ServiceDate.String != "" {
			s := r.ServiceDate.String
			svcDate = &s
		}
		var mType *string
		if r.MealType.Valid && r.MealType.String != "" {
			s := r.MealType.String
			mType = &s
		}
		var targetAt *time.Time
		if r.TargetAt.Valid {
			t := r.TargetAt.Time.UTC()
			targetAt = &t
		}
		var completedAt *time.Time
		if r.CompletedAt.Valid {
			t := r.CompletedAt.Time.UTC()
			completedAt = &t
		}

		var dishes []Dish
		if r.Status == StatusCompleted && len(snapshotByMeal[r.ID]) > 0 {
			dishes = snapshotByMeal[r.ID]
		} else {
			rawList := dishesByMeal[r.ID]
			dishes = make([]Dish, 0, len(rawList))
			for _, dr := range rawList {
				rec, ok := recipeMap[dr.RecipeID]
				if !ok {
					continue
				}
				if r.Status != StatusCompleted && rec.Archived {
					continue
				}
				recCopy := rec
				dishes = append(dishes, Dish{
					RecipeID:    dr.RecipeID,
					AddedBy:     dr.AddedBy,
					AddedByName: dr.AddedByName,
					Position:    len(dishes) + 1,
					Recipe:      &recCopy,
				})
			}
		}
		if dishes == nil {
			dishes = []Dish{}
		}
		totalMin := 0
		for _, d := range dishes {
			if d.Recipe != nil {
				totalMin += d.Recipe.TotalMinutes
			}
		}
		out = append(out, Meal{
			ID:           r.ID,
			HouseholdID:  r.HouseholdID,
			ServiceDate:  svcDate,
			MealType:     mType,
			TargetAt:     targetAt,
			Status:       r.Status,
			Diners:       r.Diners,
			Revision:     r.Revision,
			DishCount:    len(dishes),
			TotalMinutes: totalMin,
			CreatedAt:    r.CreatedAt.UTC(),
			CompletedAt:  completedAt,
			Dishes:       dishes,
		})
	}
	return out, nil
}

func loadCookRunSnapshots(ctx context.Context, q sqlx.QueryerContext, householdID string, mealIDs []string, reader URLReader) (map[string][]Dish, error) {
	result := make(map[string][]Dish)
	runQuery, runArgs, err := sqlx.In(`SELECT
 CAST(cr.meal_id AS CHAR) AS meal_id,
 CAST(cd.run_id AS CHAR) AS run_id,
 CAST(cd.recipe_id AS CHAR) AS recipe_id,
 CAST(cd.added_by AS CHAR) AS added_by,
 m.display_name AS added_by_name,
 cd.dish_name,
 cd.cover_key,
 iu.read_url AS uploaded_url,
 cd.specialty_name
FROM cook_run cr
JOIN cook_run_dish cd ON cd.run_id = cr.id
JOIN household_member m ON m.household_id = cd.household_id AND m.user_id = cd.added_by
LEFT JOIN image_upload iu ON iu.object_key = cd.cover_key
WHERE cr.household_id = ? AND cr.state = 'finished' AND cr.meal_id IN (?)
ORDER BY cr.meal_id, cd.lane_no, cd.recipe_id`, householdID, mealIDs)
	if err != nil {
		return nil, err
	}
	var dishRows []struct {
		MealID        string         `db:"meal_id"`
		RunID         string         `db:"run_id"`
		RecipeID      string         `db:"recipe_id"`
		AddedBy       string         `db:"added_by"`
		AddedByName   string         `db:"added_by_name"`
		DishName      string         `db:"dish_name"`
		CoverKey      sql.NullString `db:"cover_key"`
		UploadedURL   sql.NullString `db:"uploaded_url"`
		SpecialtyName string         `db:"specialty_name"`
	}
	if err := sqlx.SelectContext(ctx, q, &dishRows, runQuery, runArgs...); err != nil {
		return nil, err
	}
	if len(dishRows) == 0 {
		return result, nil
	}
	runSet := make(map[string]struct{})
	for _, dr := range dishRows {
		runSet[dr.RunID] = struct{}{}
	}
	runIDs := make([]string, 0, len(runSet))
	for id := range runSet {
		runIDs = append(runIDs, id)
	}
	stepQuery, stepArgs, err := sqlx.In(`SELECT
 CAST(run_id AS CHAR) AS run_id,
 CAST(recipe_id AS CHAR) AS recipe_id,
 step_no,
 instruction,
 heat,
 GREATEST(1, ROUND((end_sec - start_sec) / 60)) AS minutes,
 tip
FROM cook_run_step WHERE run_id IN (?) ORDER BY run_id, recipe_id, step_no`, runIDs)
	if err != nil {
		return nil, err
	}
	var stepRows []struct {
		RunID       string `db:"run_id"`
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
		k := sr.RunID + ":" + sr.RecipeID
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
		steps := stepsByKey[dr.RunID+":"+dr.RecipeID]
		if steps == nil {
			steps = []recipe.Step{}
		}
		tot := 0
		for _, st := range steps {
			tot += st.Minutes
		}
		snap := recipe.Recipe{
			ID:            dr.RecipeID,
			HouseholdID:   householdID,
			Name:          dr.DishName,
			CoverKey:      coverKey,
			CoverURL:      coverURL,
			SpecialtyName: dr.SpecialtyName,
			TotalMinutes:  tot,
			Ingredients:   []recipe.Ingredient{},
			Steps:         steps,
		}
		pos := len(result[dr.MealID]) + 1
		result[dr.MealID] = append(result[dr.MealID], Dish{
			RecipeID:    dr.RecipeID,
			AddedBy:     dr.AddedBy,
			AddedByName: dr.AddedByName,
			Position:    pos,
			Recipe:      &snap,
		})
	}
	return result, nil
}
