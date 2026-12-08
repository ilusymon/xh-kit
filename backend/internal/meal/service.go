package meal

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/household"
	"xh_kit/backend/internal/idempotency"
	"xh_kit/backend/internal/recipe"
	"xh_kit/backend/internal/token"
)

// URLReader resolves an object key into a public read URL.
type URLReader interface {
	ReadURL(string) string
}

type service struct {
	db     *sqlx.DB
	reader URLReader
}

func (s service) getDraft(ctx context.Context, householdID, userID string) (Meal, error) {
	found, err := household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (*Meal, error) {
		row, err := findDraft(ctx, tx, householdID, false)
		if err != nil || row == nil {
			return nil, err
		}
		items, err := hydrateMeals(ctx, tx, householdID, userID, []mealRow{*row}, s.reader)
		if err != nil {
			return nil, err
		}
		return &items[0], nil
	})
	if err != nil {
		return Meal{}, err
	}
	if found != nil {
		return *found, nil
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Meal, error) {
		row, err := ensureDraftForUpdate(ctx, tx, householdID)
		if err != nil {
			return Meal{}, err
		}
		items, err := hydrateMeals(ctx, tx, householdID, userID, []mealRow{row}, s.reader)
		if err != nil {
			return Meal{}, err
		}
		return items[0], nil
	})
}

func (s service) getDraftByID(ctx context.Context, householdID, userID, draftID string) (Meal, error) {
	return household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Meal, error) {
		row, err := findDraftByID(ctx, tx, householdID, draftID)
		if err != nil {
			return Meal{}, err
		}
		items, err := hydrateMeals(ctx, tx, householdID, userID, []mealRow{*row}, s.reader)
		if err != nil {
			return Meal{}, err
		}
		return items[0], nil
	})
}

func (s service) patchDraft(ctx context.Context, householdID, userID string, mealType *string, hasDate bool, serviceDate *string) (Meal, error) {
	if mealType != nil && !validMealType(*mealType) {
		return Meal{}, &apperr.ValidationError{Field: "meal_type", Reason: "餐别须为 breakfast、lunch、dinner 或 snack"}
	}
	if hasDate && serviceDate != nil {
		if err := validateServiceDate("service_date", *serviceDate); err != nil {
			return Meal{}, err
		}
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Meal, error) {
		draft, err := ensureDraftForUpdate(ctx, tx, householdID)
		if err != nil {
			return Meal{}, err
		}
		if err := updateDraftMeta(ctx, tx, draft.ID, mealType, hasDate, serviceDate); err != nil {
			return Meal{}, err
		}
		updated, err := findDraft(ctx, tx, householdID, false)
		if err != nil {
			return Meal{}, err
		}
		items, err := hydrateMeals(ctx, tx, householdID, userID, []mealRow{*updated}, s.reader)
		if err != nil {
			return Meal{}, err
		}
		return items[0], nil
	})
}

func (s service) setDraftDish(ctx context.Context, householdID, userID, recipeID string, selected bool) (Meal, error) {
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Meal, error) {
		draft, err := ensureDraftForUpdate(ctx, tx, householdID)
		if err != nil {
			return Meal{}, err
		}
		if err := setDraftDishState(ctx, tx, householdID, draft.ID, recipeID, userID, selected); err != nil {
			return Meal{}, err
		}
		updated, err := findDraft(ctx, tx, householdID, false)
		if err != nil {
			return Meal{}, err
		}
		items, err := hydrateMeals(ctx, tx, householdID, userID, []mealRow{*updated}, s.reader)
		if err != nil {
			return Meal{}, err
		}
		return items[0], nil
	})
}

func (s service) clearDraft(ctx context.Context, householdID, userID string) (Meal, error) {
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Meal, error) {
		draft, err := ensureDraftForUpdate(ctx, tx, householdID)
		if err != nil {
			return Meal{}, err
		}
		if err := clearDraftDishes(ctx, tx, draft.ID); err != nil {
			return Meal{}, err
		}
		updated, err := findDraft(ctx, tx, householdID, false)
		if err != nil {
			return Meal{}, err
		}
		items, err := hydrateMeals(ctx, tx, householdID, userID, []mealRow{*updated}, s.reader)
		if err != nil {
			return Meal{}, err
		}
		return items[0], nil
	})
}

func (s service) randomizeDraft(ctx context.Context, householdID, userID string) (Meal, error) {
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Meal, error) {
		draft, err := ensureDraftForUpdate(ctx, tx, householdID)
		if err != nil {
			return Meal{}, err
		}
		pool, err := recipe.ListAllLive(ctx, tx, householdID, userID, s.reader)
		if err != nil {
			return Meal{}, err
		}
		chosen := pickRandomDishes(pool, 3)
		if len(chosen) > 0 {
			if err := replaceDraftDishes(ctx, tx, householdID, draft.ID, userID, chosen); err != nil {
				return Meal{}, err
			}
		} else if err := clearDraftDishes(ctx, tx, draft.ID); err != nil {
			return Meal{}, err
		}
		updated, err := findDraft(ctx, tx, householdID, false)
		if err != nil {
			return Meal{}, err
		}
		items, err := hydrateMeals(ctx, tx, householdID, userID, []mealRow{*updated}, s.reader)
		if err != nil {
			return Meal{}, err
		}
		return items[0], nil
	})
}

func pickRandomDishes(pool []recipe.Recipe, maxCount int) []string {
	if len(pool) == 0 || maxCount <= 0 {
		return nil
	}
	target := maxCount
	if len(pool) < target {
		target = len(pool)
	}
	pickedSet := make(map[string]bool, target)
	chosen := make([]string, 0, target)
	for _, cat := range []string{"荤菜", "素菜", "汤"} {
		if len(chosen) >= target {
			break
		}
		var cands []string
		for _, r := range pool {
			if r.Category == cat && !pickedSet[r.ID] {
				cands = append(cands, r.ID)
			}
		}
		if len(cands) > 0 {
			id := cands[rand.IntN(len(cands))]
			pickedSet[id] = true
			chosen = append(chosen, id)
		}
	}
	for len(chosen) < target {
		var remaining []string
		for _, r := range pool {
			if !pickedSet[r.ID] {
				remaining = append(remaining, r.ID)
			}
		}
		if len(remaining) == 0 {
			break
		}
		id := remaining[rand.IntN(len(remaining))]
		pickedSet[id] = true
		chosen = append(chosen, id)
	}
	return chosen
}

type confirmInput struct {
	RequestID   string
	DraftID     string
	Revision    int64
	ServiceDate string
	MealType    string
	TargetAt    *string
}

type confirmOutcome struct {
	status  int
	message string
	data    Meal
}

func (s service) confirm(ctx context.Context, householdID, userID string, in confirmInput) (confirmOutcome, error) {
	reqUUID, err := idempotency.ParseUUID("request_id", in.RequestID)
	if err != nil {
		return confirmOutcome{}, err
	}
	if !validPositiveID(in.DraftID) {
		return confirmOutcome{}, &apperr.ValidationError{Field: "draft_id", Reason: "草稿 ID 格式无效"}
	}
	if in.Revision < 1 {
		return confirmOutcome{}, &apperr.ValidationError{Field: "revision", Reason: "版本号须为正整数"}
	}
	if err := validateServiceDate("service_date", in.ServiceDate); err != nil {
		return confirmOutcome{}, err
	}
	if !validMealType(in.MealType) {
		return confirmOutcome{}, &apperr.ValidationError{Field: "meal_type", Reason: "餐别须为 breakfast、lunch、dinner 或 snack"}
	}
	var parsedTarget *time.Time
	var canonicalTarget string
	if in.TargetAt != nil && strings.TrimSpace(*in.TargetAt) != "" {
		t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(*in.TargetAt))
		if err != nil {
			return confirmOutcome{}, &apperr.ValidationError{Field: "target_at", Reason: "目标开饭时间须为含时区偏移的 RFC 3339 格式"}
		}
		if t.In(shanghaiZone).Format("2006-01-02") != in.ServiceDate {
			return confirmOutcome{}, &apperr.ValidationError{Field: "target_at", Reason: "目标开饭时间换算为上海时区后须与用餐日期一致"}
		}
		utc := t.UTC()
		parsedTarget = &utc
		canonicalTarget = utc.Format(time.RFC3339Nano)
	}

	reqHash, err := idempotency.Hash(struct {
		DraftID     string `json:"draft_id"`
		Revision    int64  `json:"revision"`
		ServiceDate string `json:"service_date"`
		MealType    string `json:"meal_type"`
		TargetAt    string `json:"target_at,omitempty"`
	}{
		DraftID:     in.DraftID,
		Revision:    in.Revision,
		ServiceDate: in.ServiceDate,
		MealType:    in.MealType,
		TargetAt:    canonicalTarget,
	})
	if err != nil {
		return confirmOutcome{}, err
	}

	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (confirmOutcome, error) {
		replay, err := idempotency.Check[Meal](ctx, tx, householdID, reqUUID, "confirm_meal", userID, in.DraftID, reqHash)
		if err != nil {
			return confirmOutcome{}, err
		}
		if replay.Hit {
			return confirmOutcome{status: replay.StatusCode, message: replay.Message, data: replay.Data}, nil
		}

		draft, err := findDraft(ctx, tx, householdID, true)
		if err != nil {
			return confirmOutcome{}, err
		}
		if draft == nil || draft.ID != in.DraftID {
			return confirmOutcome{}, apperr.ErrNotFound
		}
		if draft.Revision != in.Revision {
			return confirmOutcome{}, &apperr.RevisionConflictError{Field: "revision", CurrentRevision: draft.Revision}
		}
		dishes, err := loadLiveDraftDishes(ctx, tx, draft.ID)
		if err != nil {
			return confirmOutcome{}, err
		}
		if len(dishes) == 0 {
			return confirmOutcome{}, apperr.ErrEmptyDraft
		}

		newID, err := insertConfirmedMeal(ctx, tx, householdID, *draft, dishes, in.ServiceDate, in.MealType, parsedTarget)
		if err != nil {
			return confirmOutcome{}, err
		}
		created, err := readScheduledMeal(ctx, tx, householdID, userID, newID, s.reader)
		if err != nil {
			return confirmOutcome{}, err
		}
		const msg = "已安排"
		if err := idempotency.Save(ctx, tx, householdID, reqUUID, "confirm_meal", userID, in.DraftID, reqHash, http.StatusCreated, msg, created); err != nil {
			return confirmOutcome{}, err
		}
		return confirmOutcome{status: http.StatusCreated, message: msg, data: created}, nil
	})
}

func (s service) listMeals(ctx context.Context, householdID, userID string, f mealFilter) ([]Meal, error) {
	if f.Status != "" && !validListStatus(f.Status) {
		return nil, &apperr.ValidationError{Field: "status", Reason: "状态筛选须为 pending 或 completed"}
	}
	if f.ServiceDate != "" {
		if err := validateServiceDate("service_date", f.ServiceDate); err != nil {
			return nil, err
		}
	}
	if f.FromDate != "" {
		if err := validateServiceDate("from_date", f.FromDate); err != nil {
			return nil, err
		}
	}
	if f.ToDate != "" {
		if err := validateServiceDate("to_date", f.ToDate); err != nil {
			return nil, err
		}
	}
	return household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) ([]Meal, error) {
		return queryScheduledMeals(ctx, tx, householdID, userID, f, s.reader)
	})
}

func (s service) getMeal(ctx context.Context, householdID, userID, mealID string) (Meal, error) {
	return household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Meal, error) {
		return readScheduledMeal(ctx, tx, householdID, userID, mealID, s.reader)
	})
}

func (s service) updateMealDishes(ctx context.Context, householdID, userID, mealID string, revision int64, recipeIDs []string) (Meal, error) {
	if revision < 1 {
		return Meal{}, &apperr.ValidationError{Field: "revision", Reason: "版本号须为正整数"}
	}
	if len(recipeIDs) == 0 {
		return Meal{}, &apperr.ValidationError{Field: "recipe_ids", Reason: "待做餐次至少保留一道菜"}
	}
	dedup := make([]string, 0, len(recipeIDs))
	seen := make(map[string]bool, len(recipeIDs))
	for i, raw := range recipeIDs {
		id := strings.TrimSpace(raw)
		if !validPositiveID(id) {
			return Meal{}, &apperr.ValidationError{Field: "recipe_ids[" + strconv.Itoa(i) + "]", Reason: "菜谱 ID 格式无效"}
		}
		if seen[id] {
			return Meal{}, &apperr.ValidationError{Field: "recipe_ids[" + strconv.Itoa(i) + "]", Reason: "同一餐次不能重复添加同一道菜"}
		}
		seen[id] = true
		dedup = append(dedup, id)
	}

	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Meal, error) {
		m, err := lockScheduledMeal(ctx, tx, householdID, mealID)
		if err != nil {
			return Meal{}, err
		}
		if m.Status == StatusCompleted {
			return Meal{}, apperr.ErrMealCompleted
		}
		if m.Revision != revision {
			return Meal{}, &apperr.RevisionConflictError{Field: "revision", CurrentRevision: m.Revision}
		}
		if err := replacePendingMealDishes(ctx, tx, householdID, mealID, userID, dedup); err != nil {
			return Meal{}, err
		}
		return readScheduledMeal(ctx, tx, householdID, userID, mealID, s.reader)
	})
}

func (s service) completeMeal(ctx context.Context, householdID, userID, mealID, requestID string, revision int64) (CompletionResult, error) {
	reqUUID, err := idempotency.ParseUUID("request_id", requestID)
	if err != nil {
		return CompletionResult{}, err
	}
	if revision < 1 {
		return CompletionResult{}, &apperr.ValidationError{Field: "revision", Reason: "版本号须为正整数"}
	}
	reqHash, err := idempotency.Hash(struct {
		MealID   string `json:"meal_id"`
		Revision int64  `json:"revision"`
	}{
		MealID:   mealID,
		Revision: revision,
	})
	if err != nil {
		return CompletionResult{}, err
	}

	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (CompletionResult, error) {
		replay, err := idempotency.Check[CompletionResult](ctx, tx, householdID, reqUUID, "complete_meal", userID, mealID, reqHash)
		if err != nil {
			return CompletionResult{}, err
		}
		if replay.Hit {
			return replay.Data, nil
		}

		m, err := lockScheduledMeal(ctx, tx, householdID, mealID)
		if err != nil {
			return CompletionResult{}, err
		}
		// R01 & R33: Unique settlement across concurrent members. If already completed,
		// return the stored completion result BEFORE checking stale revision.
		if m.Status == StatusCompleted {
			completed, err := readScheduledMeal(ctx, tx, householdID, userID, mealID, s.reader)
			if err != nil {
				return CompletionResult{}, err
			}
			completedAt := completed.CreatedAt
			if completed.CompletedAt != nil {
				completedAt = *completed.CompletedAt
			}
			res := CompletionResult{
				ID:          completed.ID,
				Status:      completed.Status,
				Revision:    completed.Revision,
				CompletedAt: completedAt,
				Meal:        completed,
			}
			if err := idempotency.Save(ctx, tx, householdID, reqUUID, "complete_meal", userID, mealID, reqHash, http.StatusOK, "已完成", res); err != nil {
				return CompletionResult{}, err
			}
			return res, nil
		}
		if m.Revision != revision {
			return CompletionResult{}, &apperr.RevisionConflictError{Field: "revision", CurrentRevision: m.Revision}
		}

		dishes, err := loadLiveDraftDishes(ctx, tx, mealID)
		if err != nil {
			return CompletionResult{}, err
		}
		if len(dishes) == 0 {
			return CompletionResult{}, apperr.ErrEmptyDraft
		}
		recipeIDs := make([]string, len(dishes))
		for i, d := range dishes {
			recipeIDs[i] = d.RecipeID
		}
		recipeMap, err := recipe.LoadMap(ctx, tx, householdID, userID, recipeIDs, false, s.reader)
		if err != nil {
			return CompletionResult{}, err
		}
		if err := freezeMealCompletion(ctx, tx, householdID, mealID, dishes, recipeMap); err != nil {
			return CompletionResult{}, err
		}
		completed, err := readScheduledMeal(ctx, tx, householdID, userID, mealID, s.reader)
		if err != nil {
			return CompletionResult{}, err
		}
		completedAt := completed.CreatedAt
		if completed.CompletedAt != nil {
			completedAt = *completed.CompletedAt
		}
		res := CompletionResult{
			ID:          completed.ID,
			Status:      completed.Status,
			Revision:    completed.Revision,
			CompletedAt: completedAt,
			Meal:        completed,
		}
		if err := idempotency.Save(ctx, tx, householdID, reqUUID, "complete_meal", userID, mealID, reqHash, http.StatusOK, "已完成", res); err != nil {
			return CompletionResult{}, err
		}
		return res, nil
	})
}

func (s service) stats(ctx context.Context, householdID, userID string) (Stats, error) {
	return household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Stats, error) {
		return queryHouseholdStats(ctx, tx, householdID, s.reader)
	})
}

func (s service) createRecordShare(ctx context.Context, householdID, userID, mealID string) (RecordShare, error) {
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (RecordShare, error) {
		m, err := lockScheduledMeal(ctx, tx, householdID, mealID)
		if err != nil {
			return RecordShare{}, err
		}
		if m.Status != StatusCompleted {
			return RecordShare{}, &apperr.ValidationError{Field: "meal_id", Reason: "只有已完成的餐次才能生成餐后记录卡"}
		}
		rawToken, err := token.New()
		if err != nil {
			return RecordShare{}, err
		}
		if err := insertMealRecordShare(ctx, tx, householdID, mealID, userID, rawToken); err != nil {
			return RecordShare{}, err
		}
		name, cookCount, err := queryHouseholdNameAndCookCount(ctx, tx, householdID)
		if err != nil {
			return RecordShare{}, err
		}
		completed, err := readScheduledMeal(ctx, tx, householdID, userID, mealID, s.reader)
		if err != nil {
			return RecordShare{}, err
		}
		return RecordShare{
			Token:         rawToken,
			HouseholdID:   householdID,
			HouseholdName: name,
			MealID:        mealID,
			CookCount:     cookCount,
			Meal:          completed,
		}, nil
	})
}

func (s service) getRecordShare(ctx context.Context, userID, rawToken string) (RecordShare, error) {
	trimmed := strings.TrimSpace(rawToken)
	if len(trimmed) < 16 {
		return RecordShare{}, &apperr.ValidationError{Field: "token", Reason: "分享标识格式无效"}
	}
	share, err := findMealRecordShare(ctx, s.db, trimmed)
	if errors.Is(err, sql.ErrNoRows) {
		return RecordShare{}, apperr.ErrNotFound
	}
	if err != nil {
		return RecordShare{}, err
	}
	return household.WithMember(ctx, s.db, share.HouseholdID, userID, func(tx *sqlx.Tx) (RecordShare, error) {
		name, cookCount, err := queryHouseholdNameAndCookCount(ctx, tx, share.HouseholdID)
		if err != nil {
			return RecordShare{}, err
		}
		completed, err := readScheduledMeal(ctx, tx, share.HouseholdID, userID, share.MealID, s.reader)
		if err != nil {
			return RecordShare{}, err
		}
		if completed.Status != StatusCompleted {
			return RecordShare{}, apperr.ErrNotFound
		}
		return RecordShare{
			Token:         trimmed,
			HouseholdID:   share.HouseholdID,
			HouseholdName: name,
			MealID:        share.MealID,
			CookCount:     cookCount,
			Meal:          completed,
		}, nil
	})
}

func validateServiceDate(field, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 10 {
		return &apperr.ValidationError{Field: field, Reason: "日期格式须为 YYYY-MM-DD"}
	}
	parsed, err := time.ParseInLocation("2006-01-02", trimmed, shanghaiZone)
	if err != nil || parsed.Format("2006-01-02") != trimmed {
		return &apperr.ValidationError{Field: field, Reason: "日期格式须为有效的 YYYY-MM-DD"}
	}
	return nil
}

func validPositiveID(v string) bool {
	n, err := strconv.ParseInt(v, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == v
}
