package shopping

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/recipe"
	"xh_kit/backend/internal/token"
)

func loadHouseholdName(ctx context.Context, q sqlx.QueryerContext, householdID string) (string, error) {
	var name string
	err := sqlx.GetContext(ctx, q, &name, `SELECT name FROM household WHERE id = ? AND dissolved_at IS NULL`, householdID)
	return name, err
}

func findDraftMealID(ctx context.Context, q sqlx.QueryerContext, householdID string) (string, error) {
	var id string
	err := sqlx.GetContext(ctx, q, &id, `SELECT CAST(id AS CHAR) FROM meal WHERE household_id = ? AND status = 'draft'`, householdID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func ensureDraftMealID(ctx context.Context, tx *sqlx.Tx, householdID string) (string, error) {
	id, err := findDraftMealID(ctx, tx, householdID)
	if err != nil || id != "" {
		return id, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO meal (household_id, status, meal_type, diners, revision)
 VALUES (?, 'draft', 'dinner', 4, 1)`, householdID)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1062 {
			return "", err
		}
		return findDraftMealID(ctx, tx, householdID)
	}
	raw, err := res.LastInsertId()
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(raw, 10), nil
}

func loadMealsForShopping(ctx context.Context, q sqlx.QueryerContext, householdID string, mealIDs []string, forUpdate bool) ([]MealSummary, error) {
	if len(mealIDs) == 0 {
		return []MealSummary{}, nil
	}
	query, args, err := sqlx.In(`SELECT
 CAST(m.id AS CHAR) AS id,
 DATE_FORMAT(m.service_date, '%Y-%m-%d') AS service_date,
 m.meal_type,
 m.status,
 m.diners,
 (SELECT COUNT(*) FROM meal_dish d JOIN recipe r ON r.id = d.recipe_id AND r.archived_at IS NULL WHERE d.meal_id = m.id) AS dish_count
FROM meal m
WHERE m.household_id = ? AND m.id IN (?)`, householdID, mealIDs)
	if err != nil {
		return nil, err
	}
	if forUpdate {
		query += " FOR UPDATE"
	}
	var rows []struct {
		ID          string         `db:"id"`
		ServiceDate sql.NullString `db:"service_date"`
		MealType    sql.NullString `db:"meal_type"`
		Status      string         `db:"status"`
		Diners      int            `db:"diners"`
		DishCount   int            `db:"dish_count"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, query, args...); err != nil {
		return nil, err
	}
	if len(rows) != len(mealIDs) {
		return nil, sql.ErrNoRows
	}
	byID := make(map[string]MealSummary, len(rows))
	for _, r := range rows {
		var sd *string
		if r.ServiceDate.Valid && r.ServiceDate.String != "" {
			s := r.ServiceDate.String
			sd = &s
		}
		var mt *string
		if r.MealType.Valid && r.MealType.String != "" {
			s := r.MealType.String
			mt = &s
		}
		byID[r.ID] = MealSummary{
			ID:          r.ID,
			ServiceDate: sd,
			MealType:    mt,
			Status:      r.Status,
			Diners:      r.Diners,
			DishCount:   r.DishCount,
		}
	}
	ordered := make([]MealSummary, 0, len(mealIDs))
	for _, id := range mealIDs {
		ordered = append(ordered, byID[id])
	}
	return ordered, nil
}

func queryDemands(ctx context.Context, q sqlx.QueryerContext, householdID string, mealIDs []string) ([]DemandLine, error) {
	if len(mealIDs) == 0 {
		return nil, nil
	}
	query, args, err := sqlx.In(`SELECT
 CAST(m.id AS CHAR) AS meal_id,
 m.diners,
 r.name AS dish_name,
 r.base_servings,
 CAST(i.id AS CHAR) AS ingredient_id,
 i.name AS ingredient_name,
 i.shop_category,
 i.skip_shopping,
 ri.quantity,
 ri.quantity_text,
 ri.unit
FROM meal m
JOIN meal_dish d ON d.meal_id = m.id
JOIN recipe r ON r.id = d.recipe_id AND r.archived_at IS NULL
JOIN recipe_ingredient ri ON ri.recipe_id = r.id
JOIN ingredient i ON i.id = ri.ingredient_id
WHERE m.household_id = ? AND m.id IN (?)
ORDER BY m.id, d.position, ri.line_no`, householdID, mealIDs)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		MealID       string          `db:"meal_id"`
		Diners       int             `db:"diners"`
		DishName     string          `db:"dish_name"`
		BaseServings int             `db:"base_servings"`
		IngredientID string          `db:"ingredient_id"`
		Name         string          `db:"ingredient_name"`
		ShopCategory string          `db:"shop_category"`
		SkipShopping bool            `db:"skip_shopping"`
		Quantity     sql.NullFloat64 `db:"quantity"`
		QuantityText sql.NullString  `db:"quantity_text"`
		Unit         string          `db:"unit"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, query, args...); err != nil {
		return nil, err
	}
	out := make([]DemandLine, 0, len(rows))
	for _, r := range rows {
		line := DemandLine{
			MealID:       r.MealID,
			Diners:       r.Diners,
			DishName:     r.DishName,
			BaseServings: r.BaseServings,
			IngredientID: r.IngredientID,
			Name:         r.Name,
			ShopCategory: r.ShopCategory,
			SkipShopping: r.SkipShopping,
			Unit:         r.Unit,
		}
		if r.Quantity.Valid {
			v := r.Quantity.Float64
			line.Quantity = &v
		}
		if r.QuantityText.Valid {
			line.QuantityText = r.QuantityText.String
		}
		out = append(out, line)
	}
	return out, nil
}

func loadPantry(ctx context.Context, q sqlx.QueryerContext, householdID string) (map[string]bool, []string, error) {
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, `SELECT CAST(i.id AS CHAR) AS id, i.name
 FROM household_pantry p
 JOIN ingredient i ON i.id = p.ingredient_id
 WHERE p.household_id = ?
 ORDER BY i.id ASC`, householdID); err != nil {
		return nil, nil, err
	}
	ids := make(map[string]bool, len(rows))
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		ids[r.ID] = true
		names = append(names, r.Name)
	}
	return ids, names, nil
}

func loadChecks(ctx context.Context, q sqlx.QueryerContext, householdID string, mealIDs []string) (map[string]map[string]bool, error) {
	out := make(map[string]map[string]bool)
	if len(mealIDs) == 0 {
		return out, nil
	}
	query, args, err := sqlx.In(`SELECT CAST(ingredient_id AS CHAR) AS ingredient_id, CAST(meal_id AS CHAR) AS meal_id
 FROM shopping_check WHERE household_id = ? AND meal_id IN (?)`, householdID, mealIDs)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		IngredientID string `db:"ingredient_id"`
		MealID       string `db:"meal_id"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, query, args...); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if out[r.IngredientID] == nil {
			out[r.IngredientID] = make(map[string]bool)
		}
		out[r.IngredientID][r.MealID] = true
	}
	return out, nil
}

func loadExtras(ctx context.Context, q sqlx.QueryerContext, householdID string, mealIDs []string) ([]Extra, error) {
	if len(mealIDs) == 0 {
		return []Extra{}, nil
	}
	query, args, err := sqlx.In(`SELECT
 CAST(e.id AS CHAR) AS id,
 CAST(e.meal_id AS CHAR) AS meal_id,
 e.label,
 CAST(e.added_by AS CHAR) AS added_by,
 COALESCE(m.display_name, '') AS added_by_name,
 CAST(e.checked_by AS CHAR) AS checked_by,
 e.checked_at
FROM shopping_extra e
LEFT JOIN household_member m ON m.household_id = e.household_id AND m.user_id = e.added_by
WHERE e.household_id = ? AND e.meal_id IN (?)
ORDER BY e.id ASC`, householdID, mealIDs)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID          string         `db:"id"`
		MealID      string         `db:"meal_id"`
		Label       string         `db:"label"`
		AddedBy     string         `db:"added_by"`
		AddedByName string         `db:"added_by_name"`
		CheckedBy   sql.NullString `db:"checked_by"`
		CheckedAt   sql.NullTime   `db:"checked_at"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, query, args...); err != nil {
		return nil, err
	}
	out := make([]Extra, 0, len(rows))
	for _, r := range rows {
		ex := Extra{
			ID:          r.ID,
			MealID:      r.MealID,
			Label:       r.Label,
			AddedBy:     r.AddedBy,
			AddedByName: r.AddedByName,
			Checked:     r.CheckedAt.Valid,
		}
		if r.CheckedBy.Valid && r.CheckedBy.String != "" {
			s := r.CheckedBy.String
			ex.CheckedBy = &s
		}
		if r.CheckedAt.Valid {
			t := r.CheckedAt.Time.UTC()
			ex.CheckedAt = &t
		}
		out = append(out, ex)
	}
	return out, nil
}

func readExtra(ctx context.Context, q sqlx.QueryerContext, householdID, mealID, extraID string) (Extra, error) {
	var r struct {
		ID          string         `db:"id"`
		MealID      string         `db:"meal_id"`
		Label       string         `db:"label"`
		AddedBy     string         `db:"added_by"`
		AddedByName string         `db:"added_by_name"`
		CheckedBy   sql.NullString `db:"checked_by"`
		CheckedAt   sql.NullTime   `db:"checked_at"`
	}
	if err := sqlx.GetContext(ctx, q, &r, `SELECT
 CAST(e.id AS CHAR) AS id,
 CAST(e.meal_id AS CHAR) AS meal_id,
 e.label,
 CAST(e.added_by AS CHAR) AS added_by,
 COALESCE(m.display_name, '') AS added_by_name,
 CAST(e.checked_by AS CHAR) AS checked_by,
 e.checked_at
FROM shopping_extra e
LEFT JOIN household_member m ON m.household_id = e.household_id AND m.user_id = e.added_by
WHERE e.household_id = ? AND e.meal_id = ? AND e.id = ?`, householdID, mealID, extraID); err != nil {
		return Extra{}, err
	}
	ex := Extra{
		ID:          r.ID,
		MealID:      r.MealID,
		Label:       r.Label,
		AddedBy:     r.AddedBy,
		AddedByName: r.AddedByName,
		Checked:     r.CheckedAt.Valid,
	}
	if r.CheckedBy.Valid && r.CheckedBy.String != "" {
		s := r.CheckedBy.String
		ex.CheckedBy = &s
	}
	if r.CheckedAt.Valid {
		t := r.CheckedAt.Time.UTC()
		ex.CheckedAt = &t
	}
	return ex, nil
}

func computeListInTx(ctx context.Context, q sqlx.QueryerContext, householdID string, mealIDs []string) (List, error) {
	name, err := loadHouseholdName(ctx, q, householdID)
	if err != nil {
		return List{}, err
	}
	meals, err := loadMealsForShopping(ctx, q, householdID, mealIDs, false)
	if err != nil {
		return List{}, err
	}
	demands, err := queryDemands(ctx, q, householdID, mealIDs)
	if err != nil {
		return List{}, err
	}
	pantryIDs, pantryNames, err := loadPantry(ctx, q, householdID)
	if err != nil {
		return List{}, err
	}
	checks, err := loadChecks(ctx, q, householdID, mealIDs)
	if err != nil {
		return List{}, err
	}
	extras, err := loadExtras(ctx, q, householdID, mealIDs)
	if err != nil {
		return List{}, err
	}
	return BuildList(householdID, name, meals, demands, pantryIDs, pantryNames, checks, extras), nil
}

func updateMealsDiners(ctx context.Context, tx *sqlx.Tx, householdID string, mealIDs []string, diners int) error {
	meals, err := loadMealsForShopping(ctx, tx, householdID, mealIDs, true)
	if err != nil {
		return err
	}
	for _, m := range meals {
		if m.Status == "completed" {
			return apperr.ErrMealCompleted
		}
	}
	query, args, err := sqlx.In(`UPDATE meal SET diners = ?, revision = revision + 1 WHERE household_id = ? AND id IN (?)`, diners, householdID, mealIDs)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, query, args...)
	return err
}

func addPantryItem(ctx context.Context, tx *sqlx.Tx, householdID, name string) error {
	ingID, err := recipe.ResolveIngredientID(ctx, tx, name)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT IGNORE INTO household_pantry (household_id, ingredient_id) VALUES (?, ?)`, householdID, ingID)
	return err
}

func removePantryItem(ctx context.Context, tx *sqlx.Tx, householdID, name string) error {
	_, err := tx.ExecContext(ctx, `DELETE p FROM household_pantry p
 JOIN ingredient i ON i.id = p.ingredient_id
 WHERE p.household_id = ? AND i.name = ?`, householdID, name)
	return err
}

func setCheckState(ctx context.Context, tx *sqlx.Tx, householdID, userID string, mealIDs []string, ingredientID string, checked bool) error {
	if _, err := loadMealsForShopping(ctx, tx, householdID, mealIDs, true); err != nil {
		return err
	}
	// Only touch the subset of requested meals that actually require this ingredient (R30).
	reqQuery, reqArgs, err := sqlx.In(`SELECT DISTINCT CAST(m.id AS CHAR)
 FROM meal m
 JOIN meal_dish d ON d.meal_id = m.id
 JOIN recipe r ON r.id = d.recipe_id AND r.archived_at IS NULL
 JOIN recipe_ingredient ri ON ri.recipe_id = r.id
 WHERE m.household_id = ? AND m.id IN (?) AND ri.ingredient_id = ?`, householdID, mealIDs, ingredientID)
	if err != nil {
		return err
	}
	var matchingMeals []string
	if err := tx.SelectContext(ctx, &matchingMeals, reqQuery, reqArgs...); err != nil {
		return err
	}
	if len(matchingMeals) == 0 {
		// Fall back to deleting/checking only requested meals if ingredient exists in dictionary.
		var exists bool
		if err := tx.GetContext(ctx, &exists, "SELECT EXISTS(SELECT 1 FROM ingredient WHERE id = ?)", ingredientID); err != nil {
			return err
		}
		if !exists {
			return sql.ErrNoRows
		}
		matchingMeals = mealIDs
	}
	if checked {
		for _, mid := range matchingMeals {
			if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO shopping_check (household_id, meal_id, ingredient_id, checked_by)
 VALUES (?, ?, ?, ?)`, householdID, mid, ingredientID, userID); err != nil {
				return err
			}
		}
		return nil
	}
	delQuery, delArgs, err := sqlx.In(`DELETE FROM shopping_check WHERE household_id = ? AND ingredient_id = ? AND meal_id IN (?)`, householdID, ingredientID, matchingMeals)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, delQuery, delArgs...)
	return err
}

func insertExtra(ctx context.Context, tx *sqlx.Tx, householdID, mealID, userID, label string) (Extra, error) {
	meals, err := loadMealsForShopping(ctx, tx, householdID, []string{mealID}, true)
	if err != nil {
		return Extra{}, err
	}
	if meals[0].Status == "completed" {
		return Extra{}, apperr.ErrMealCompleted
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO shopping_extra (household_id, meal_id, label, added_by)
 VALUES (?, ?, ?, ?)`, householdID, mealID, label, userID)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return Extra{}, &apperr.ValidationError{Field: "label", Reason: "这一餐已经加过这个物品了"}
		}
		return Extra{}, err
	}
	rawID, err := res.LastInsertId()
	if err != nil {
		return Extra{}, err
	}
	return readExtra(ctx, tx, householdID, mealID, strconv.FormatInt(rawID, 10))
}

func setExtraCheck(ctx context.Context, tx *sqlx.Tx, householdID, mealID, extraID, userID string, checked bool) (Extra, error) {
	var exists bool
	if err := tx.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM shopping_extra WHERE household_id = ? AND meal_id = ? AND id = ?)`, householdID, mealID, extraID); err != nil {
		return Extra{}, err
	}
	if !exists {
		return Extra{}, sql.ErrNoRows
	}
	if checked {
		if _, err := tx.ExecContext(ctx, `UPDATE shopping_extra
 SET checked_by = COALESCE(checked_by, ?), checked_at = COALESCE(checked_at, UTC_TIMESTAMP(6))
 WHERE household_id = ? AND meal_id = ? AND id = ?`, userID, householdID, mealID, extraID); err != nil {
			return Extra{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE shopping_extra
 SET checked_by = NULL, checked_at = NULL
 WHERE household_id = ? AND meal_id = ? AND id = ?`, householdID, mealID, extraID); err != nil {
			return Extra{}, err
		}
	}
	return readExtra(ctx, tx, householdID, mealID, extraID)
}

func deleteExtra(ctx context.Context, tx *sqlx.Tx, householdID, mealID, extraID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM shopping_extra WHERE household_id = ? AND meal_id = ? AND id = ?`, householdID, mealID, extraID)
	return err
}

func insertShoppingShare(ctx context.Context, tx *sqlx.Tx, householdID, userID string, meals []MealSummary, rawToken string) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO shopping_share (household_id, created_by, token_hash)
 VALUES (?, ?, ?)`, householdID, userID, token.Digest(rawToken))
	if err != nil {
		return err
	}
	shareID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for i, m := range meals {
		fromDraft := 0
		if m.Status == "draft" {
			fromDraft = 1
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO shopping_share_meal (share_id, household_id, meal_id, position, from_draft)
 VALUES (?, ?, ?, ?, ?)`, shareID, householdID, m.ID, i+1, fromDraft); err != nil {
			return err
		}
	}
	return nil
}

type shoppingShareHeader struct {
	ID          int64  `db:"id"`
	HouseholdID string `db:"household_id"`
}

func findShoppingShare(ctx context.Context, q sqlx.QueryerContext, rawToken string) (shoppingShareHeader, error) {
	var row shoppingShareHeader
	err := sqlx.GetContext(ctx, q, &row, `SELECT id, CAST(household_id AS CHAR) AS household_id
 FROM shopping_share WHERE token_hash = ?`, token.Digest(rawToken))
	return row, err
}

type shareMealRow struct {
	MealID            string       `db:"meal_id"`
	FromDraft         bool         `db:"from_draft"`
	ResolvedFromDraft bool         `db:"resolved_from_draft"`
	InvalidatedAt     sql.NullTime `db:"invalidated_at"`
}

func loadShoppingShareMeals(ctx context.Context, q sqlx.QueryerContext, shareID int64) ([]shareMealRow, error) {
	var rows []shareMealRow
	err := sqlx.SelectContext(ctx, q, &rows, `SELECT
 CAST(meal_id AS CHAR) AS meal_id,
 from_draft,
 resolved_from_draft,
 invalidated_at
FROM shopping_share_meal
WHERE share_id = ?
ORDER BY position ASC`, shareID)
	return rows, err
}
