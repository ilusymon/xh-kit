package shopping

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/household"
	"xh_kit/backend/internal/token"
)

type service struct {
	db *sqlx.DB
}

func (s service) getList(ctx context.Context, householdID, userID string, rawMealIDs []string) (List, error) {
	dedup, err := validateMealIDs(rawMealIDs, false)
	if err != nil {
		return List{}, err
	}
	return household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (List, error) {
		ids := dedup
		if len(ids) == 0 {
			draftID, err := findDraftMealID(ctx, tx, householdID)
			if err != nil {
				return List{}, err
			}
			if draftID == "" {
				name, err := loadHouseholdName(ctx, tx, householdID)
				if err != nil {
					return List{}, err
				}
				_, pantryNames, err := loadPantry(ctx, tx, householdID)
				if err != nil {
					return List{}, err
				}
				return BuildList(householdID, name, nil, nil, map[string]bool{}, pantryNames, nil, nil), nil
			}
			ids = []string{draftID}
		}
		return computeListInTx(ctx, tx, householdID, ids)
	})
}

func (s service) setMealsDiners(ctx context.Context, householdID, userID string, rawMealIDs []string, diners int) (List, error) {
	if diners < 1 || diners > 12 {
		return List{}, &apperr.ValidationError{Field: "diners", Reason: "就餐人数须在 1 到 12 之间"}
	}
	dedup, err := validateMealIDs(rawMealIDs, true)
	if err != nil {
		return List{}, err
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (List, error) {
		if err := updateMealsDiners(ctx, tx, householdID, dedup, diners); err != nil {
			return List{}, err
		}
		return computeListInTx(ctx, tx, householdID, dedup)
	})
}

func (s service) setDraftDiners(ctx context.Context, householdID, userID string, diners int) (List, error) {
	if diners < 1 || diners > 12 {
		return List{}, &apperr.ValidationError{Field: "diners", Reason: "就餐人数须在 1 到 12 之间"}
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (List, error) {
		draftID, err := ensureDraftMealID(ctx, tx, householdID)
		if err != nil {
			return List{}, err
		}
		if err := updateMealsDiners(ctx, tx, householdID, []string{draftID}, diners); err != nil {
			return List{}, err
		}
		return computeListInTx(ctx, tx, householdID, []string{draftID})
	})
}

func (s service) getPantry(ctx context.Context, householdID, userID string) ([]string, error) {
	return household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) ([]string, error) {
		_, names, err := loadPantry(ctx, tx, householdID)
		return names, err
	})
}

func (s service) addPantry(ctx context.Context, householdID, userID, rawName string) ([]string, error) {
	name := strings.TrimSpace(rawName)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return nil, &apperr.ValidationError{Field: "name", Reason: "常备食材名称须为 1 到 64 个字"}
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) ([]string, error) {
		if err := addPantryItem(ctx, tx, householdID, name); err != nil {
			return nil, err
		}
		_, names, err := loadPantry(ctx, tx, householdID)
		return names, err
	})
}

func (s service) removePantry(ctx context.Context, householdID, userID, rawName string) ([]string, error) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return nil, &apperr.ValidationError{Field: "name", Reason: "请提供要移除的常备食材名称"}
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) ([]string, error) {
		if err := removePantryItem(ctx, tx, householdID, name); err != nil {
			return nil, err
		}
		_, names, err := loadPantry(ctx, tx, householdID)
		return names, err
	})
}

func (s service) setCheck(ctx context.Context, householdID, userID string, rawMealIDs []string, ingredientID string, checked bool) (List, error) {
	dedup, err := validateMealIDs(rawMealIDs, true)
	if err != nil {
		return List{}, err
	}
	ingID := strings.TrimSpace(ingredientID)
	if !validPositiveID(ingID) {
		return List{}, &apperr.ValidationError{Field: "ingredient_id", Reason: "食材 ID 格式无效"}
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (List, error) {
		if err := setCheckState(ctx, tx, householdID, userID, dedup, ingID, checked); err != nil {
			return List{}, err
		}
		return computeListInTx(ctx, tx, householdID, dedup)
	})
}

func (s service) addExtra(ctx context.Context, householdID, userID, mealID, rawLabel string) (Extra, error) {
	label := strings.TrimSpace(rawLabel)
	if label == "" || utf8.RuneCountInString(label) > 64 {
		return Extra{}, &apperr.ValidationError{Field: "label", Reason: "物品名称须为 1 到 64 个字"}
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Extra, error) {
		return insertExtra(ctx, tx, householdID, mealID, userID, label)
	})
}

func (s service) checkExtra(ctx context.Context, householdID, userID, mealID, extraID string, checked bool) (Extra, error) {
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Extra, error) {
		return setExtraCheck(ctx, tx, householdID, mealID, extraID, userID, checked)
	})
}

func (s service) deleteExtra(ctx context.Context, householdID, userID, mealID, extraID string) error {
	_, err := household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (struct{}, error) {
		return struct{}{}, deleteExtra(ctx, tx, householdID, mealID, extraID)
	})
	return err
}

func (s service) createShare(ctx context.Context, householdID, userID string, rawMealIDs []string) (ShareCreated, error) {
	dedup, err := validateMealIDs(rawMealIDs, false)
	if err != nil {
		return ShareCreated{}, err
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (ShareCreated, error) {
		ids := dedup
		if len(ids) == 0 {
			draftID, err := ensureDraftMealID(ctx, tx, householdID)
			if err != nil {
				return ShareCreated{}, err
			}
			ids = []string{draftID}
		}
		meals, err := loadMealsForShopping(ctx, tx, householdID, ids, false)
		if err != nil {
			return ShareCreated{}, err
		}
		rawToken, err := token.New()
		if err != nil {
			return ShareCreated{}, err
		}
		if err := insertShoppingShare(ctx, tx, householdID, userID, meals, rawToken); err != nil {
			return ShareCreated{}, err
		}
		return ShareCreated{
			Token:       rawToken,
			HouseholdID: householdID,
			MealIDs:     ids,
		}, nil
	})
}

func (s service) getShare(ctx context.Context, userID, rawToken string) (ShareView, error) {
	trimmed := strings.TrimSpace(rawToken)
	if len(trimmed) < 16 {
		return ShareView{}, &apperr.ValidationError{Field: "token", Reason: "分享标识格式无效"}
	}
	header, err := findShoppingShare(ctx, s.db, trimmed)
	if errors.Is(err, sql.ErrNoRows) {
		return ShareView{}, apperr.ErrNotFound
	}
	if err != nil {
		return ShareView{}, err
	}
	return household.WithMember(ctx, s.db, header.HouseholdID, userID, func(tx *sqlx.Tx) (ShareView, error) {
		name, err := loadHouseholdName(ctx, tx, header.HouseholdID)
		if err != nil {
			return ShareView{}, err
		}
		rows, err := loadShoppingShareMeals(ctx, tx, header.ID)
		if err != nil {
			return ShareView{}, err
		}
		if len(rows) == 0 {
			return ShareView{
				Token:         trimmed,
				Valid:         false,
				InvalidReason: "这份采购清单已失效，请让家人重新分享",
				HouseholdID:   header.HouseholdID,
				HouseholdName: name,
			}, nil
		}
		mealIDs := make([]string, 0, len(rows))
		resolved := false
		for _, r := range rows {
			if r.InvalidatedAt.Valid {
				return ShareView{
					Token:         trimmed,
					Valid:         false,
					InvalidReason: "原草稿采购清单已清空或重置，请让家人重新分享",
					HouseholdID:   header.HouseholdID,
					HouseholdName: name,
				}, nil
			}
			if r.ResolvedFromDraft {
				resolved = true
			}
			mealIDs = append(mealIDs, r.MealID)
		}
		list, err := computeListInTx(ctx, tx, header.HouseholdID, mealIDs)
		if err != nil {
			return ShareView{}, err
		}
		return ShareView{
			Token:             trimmed,
			Valid:             true,
			ResolvedFromDraft: resolved,
			HouseholdID:       header.HouseholdID,
			HouseholdName:     name,
			List:              &list,
		}, nil
	})
}

func validateMealIDs(raw []string, required bool) ([]string, error) {
	dedup := DeduplicateIDs(raw)
	if required && len(dedup) == 0 {
		return nil, &apperr.ValidationError{Field: "meal_ids", Reason: "请至少选择一个餐次"}
	}
	for i, id := range dedup {
		if !validPositiveID(id) {
			return nil, &apperr.ValidationError{Field: "meal_ids[" + strconv.Itoa(i) + "]", Reason: "餐次 ID 格式无效"}
		}
	}
	return dedup, nil
}

func validPositiveID(v string) bool {
	n, err := strconv.ParseInt(v, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == v
}
