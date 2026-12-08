package recipe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/household"
	"xh_kit/backend/internal/idempotency"
)

// URLReader resolves an object key into a public read URL.
type URLReader interface {
	ReadURL(string) string
}

type service struct {
	db     *sqlx.DB
	reader URLReader
}

type createOutcome struct {
	status  int
	message string
	data    CreatedRecipe
}

func (s service) create(ctx context.Context, householdID, userID, requestID string, raw writeRequest) (createOutcome, error) {
	reqUUID, err := idempotency.ParseUUID("request_id", requestID)
	if err != nil {
		return createOutcome{}, err
	}
	in, err := normalizeWrite(raw, userID)
	if err != nil {
		return createOutcome{}, err
	}
	reqHash, err := idempotency.Hash(in)
	if err != nil {
		return createOutcome{}, err
	}

	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (createOutcome, error) {
		replay, err := idempotency.Check[CreatedRecipe](ctx, tx, householdID, reqUUID, "create_recipe", userID, "", reqHash)
		if err != nil {
			return createOutcome{}, err
		}
		if replay.Hit {
			return createOutcome{status: replay.StatusCode, message: replay.Message, data: replay.Data}, nil
		}
		if err := validateTxRefs(ctx, tx, householdID, in); err != nil {
			return createOutcome{}, err
		}
		created, err := insertRecipe(ctx, tx, householdID, userID, in)
		if err != nil {
			return createOutcome{}, err
		}
		const msg = "已保存"
		if err := idempotency.Save(ctx, tx, householdID, reqUUID, "create_recipe", userID, "", reqHash, http.StatusCreated, msg, created); err != nil {
			return createOutcome{}, err
		}
		return createOutcome{status: http.StatusCreated, message: msg, data: created}, nil
	})
}

func (s service) update(ctx context.Context, householdID, userID, recipeID string, revision int64, raw writeRequest) (Recipe, error) {
	if revision < 1 {
		return Recipe{}, &apperr.ValidationError{Field: "revision", Reason: "版本号须为正整数"}
	}
	in, err := normalizeWrite(raw, userID)
	if err != nil {
		return Recipe{}, err
	}
	return household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Recipe, error) {
		currentRev, err := lockLiveRecipe(ctx, tx, householdID, recipeID)
		if err != nil {
			return Recipe{}, err
		}
		if currentRev != revision {
			return Recipe{}, &apperr.RevisionConflictError{Field: "revision", CurrentRevision: currentRev}
		}
		if err := validateTxRefs(ctx, tx, householdID, in); err != nil {
			return Recipe{}, err
		}
		if err := updateRecipeRow(ctx, tx, householdID, recipeID, in); err != nil {
			return Recipe{}, err
		}
		return readLiveRecipe(ctx, tx, householdID, userID, recipeID, s.reader)
	})
}

func (s service) archive(ctx context.Context, householdID, userID, recipeID string) error {
	_, err := household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (struct{}, error) {
		return struct{}{}, archiveRecipeRow(ctx, tx, householdID, recipeID)
	})
	return err
}

func (s service) setFavorite(ctx context.Context, householdID, userID, recipeID string, favorited bool) error {
	_, err := household.WithMemberWrite(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (struct{}, error) {
		return struct{}{}, setFavoriteRow(ctx, tx, householdID, userID, recipeID, favorited)
	})
	return err
}

func (s service) get(ctx context.Context, householdID, userID, recipeID string, servings int) (Recipe, error) {
	if servings != 0 && (servings < 1 || servings > 12) {
		return Recipe{}, &apperr.ValidationError{Field: "servings", Reason: "换算人份须为 1–12"}
	}
	return household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) (Recipe, error) {
		r, err := readLiveRecipe(ctx, tx, householdID, userID, recipeID, s.reader)
		if err != nil {
			return Recipe{}, err
		}
		target := servings
		if target == 0 {
			target = r.BaseServings
		}
		r.Servings = target
		for i := range r.Ingredients {
			r.Ingredients[i].DisplayAmount = ScaleAmount(r.Ingredients[i].Quantity, r.Ingredients[i].QuantityText, r.BaseServings, target)
		}
		return r, nil
	})
}

func (s service) list(ctx context.Context, householdID, userID string, f listFilter) ([]Recipe, error) {
	if f.Category != "" && !validCategory(f.Category) {
		return nil, &apperr.ValidationError{Field: "category", Reason: "分类须为荤菜、素菜、汤或主食"}
	}
	return household.WithMember(ctx, s.db, householdID, userID, func(tx *sqlx.Tx) ([]Recipe, error) {
		return queryLiveRecipes(ctx, tx, householdID, userID, f, s.reader)
	})
}

// LoadMap loads live or historical recipes by ID within an already-authorized household transaction.
func LoadMap(ctx context.Context, q sqlx.QueryerContext, householdID, userID string, ids []string, includeArchived bool, reader URLReader) (map[string]Recipe, error) {
	out := make(map[string]Recipe, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	cond := " AND r.archived_at IS NULL"
	if includeArchived {
		cond = ""
	}
	query, args, err := sqlx.In(baseRecipeSelect+` WHERE r.household_id = ? AND r.id IN (?)`+cond, userID, householdID, ids)
	if err != nil {
		return nil, err
	}
	var rows []recipeRow
	if err := sqlx.SelectContext(ctx, q, &rows, query, args...); err != nil {
		return nil, err
	}
	items, err := hydrateRecipes(ctx, q, rows, reader)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		out[item.ID] = item
	}
	return out, nil
}

// ListAllLive returns all live recipes of a household within an active transaction.
func ListAllLive(ctx context.Context, q sqlx.QueryerContext, householdID, userID string, reader URLReader) ([]Recipe, error) {
	return queryLiveRecipes(ctx, q, householdID, userID, listFilter{}, reader)
}

func validateTxRefs(ctx context.Context, tx *sqlx.Tx, householdID string, in writeInput) error {
	ok, err := activeMemberExists(ctx, tx, householdID, in.SpecialtyUserID)
	if err != nil {
		return err
	}
	if !ok {
		return &apperr.ValidationError{Field: "specialty_user_id", Reason: "拿手人须为当前家庭有效成员"}
	}
	usable, err := imageReferenceUsable(ctx, tx, in.CoverKey)
	if err != nil {
		return err
	}
	if !usable {
		return &apperr.ValidationError{Field: "cover_key", Reason: "封面图片不可用，请重新上传"}
	}
	return nil
}

type writeRequest struct {
	Name            string            `json:"name"`
	SpecialtyUserID string            `json:"specialty_user_id"`
	Category        string            `json:"category"`
	Difficulty      string            `json:"difficulty"`
	BaseServings    int               `json:"base_servings"`
	CoverKey        *string           `json:"cover_key"`
	CookingNote     string            `json:"cooking_note"`
	Ingredients     []ingredientInput `json:"ingredients"`
	Steps           []stepInput       `json:"steps"`
}

func validCategory(c string) bool {
	return c == "荤菜" || c == "素菜" || c == "汤" || c == "主食"
}

func validDifficulty(d string) bool {
	return d == "简单" || d == "中等" || d == "有点难"
}

func validHeat(h string) bool {
	return h == "大火" || h == "中火" || h == "小火" || h == "备菜"
}

func validPositiveID(v string) bool {
	n, err := strconv.ParseInt(v, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == v
}

func normalizeWrite(raw writeRequest, callerUserID string) (writeInput, error) {
	name := strings.TrimSpace(raw.Name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 12 {
		return writeInput{}, &apperr.ValidationError{Field: "name", Reason: "菜名须为 1–12 个字符"}
	}
	if !validCategory(raw.Category) {
		return writeInput{}, &apperr.ValidationError{Field: "category", Reason: "分类须为荤菜、素菜、汤或主食"}
	}
	if !validDifficulty(raw.Difficulty) {
		return writeInput{}, &apperr.ValidationError{Field: "difficulty", Reason: "难度须为简单、中等或有点难"}
	}
	if raw.BaseServings < 1 || raw.BaseServings > 12 {
		return writeInput{}, &apperr.ValidationError{Field: "base_servings", Reason: "基础人份须为 1–12"}
	}
	specialtyID := strings.TrimSpace(raw.SpecialtyUserID)
	if specialtyID == "" {
		specialtyID = callerUserID
	} else if !validPositiveID(specialtyID) {
		return writeInput{}, &apperr.ValidationError{Field: "specialty_user_id", Reason: "拿手人 ID 格式无效"}
	}
	var coverKey *string
	if raw.CoverKey != nil {
		trimmed := strings.TrimSpace(*raw.CoverKey)
		if len(trimmed) > 512 {
			return writeInput{}, &apperr.ValidationError{Field: "cover_key", Reason: "封面标识过长"}
		}
		if trimmed != "" {
			coverKey = &trimmed
		}
	}
	note := strings.TrimSpace(raw.CookingNote)
	if utf8.RuneCountInString(note) > 1000 {
		return writeInput{}, &apperr.ValidationError{Field: "cooking_note", Reason: "烹饪心得最多 1000 个字符"}
	}
	if len(raw.Ingredients) == 0 {
		return writeInput{}, &apperr.ValidationError{Field: "ingredients", Reason: "至少填写一行用料"}
	}
	ings := make([]normalizedIngredient, 0, len(raw.Ingredients))
	for i, item := range raw.Ingredients {
		ingName := strings.TrimSpace(item.Name)
		if n := utf8.RuneCountInString(ingName); n < 1 || n > 128 {
			return writeInput{}, &apperr.ValidationError{Field: fmt.Sprintf("ingredients[%d].name", i), Reason: "请填写 1–128 个字符的食材名称"}
		}
		unit := strings.TrimSpace(item.Unit)
		if utf8.RuneCountInString(unit) > 32 {
			return writeInput{}, &apperr.ValidationError{Field: fmt.Sprintf("ingredients[%d].unit", i), Reason: "单位最多 32 个字符"}
		}
		qty, qtyText, err := parseIngredientAmount(i, item.Quantity, item.QuantityText)
		if err != nil {
			return writeInput{}, err
		}
		ings = append(ings, normalizedIngredient{
			Name:         ingName,
			Quantity:     qty,
			QuantityText: qtyText,
			Unit:         unit,
		})
	}
	if len(raw.Steps) == 0 {
		return writeInput{}, &apperr.ValidationError{Field: "steps", Reason: "至少填写一步做法"}
	}
	steps := make([]stepInput, 0, len(raw.Steps))
	for i, st := range raw.Steps {
		inst := strings.TrimSpace(st.Instruction)
		if inst == "" || utf8.RuneCountInString(inst) > 1000 {
			return writeInput{}, &apperr.ValidationError{Field: fmt.Sprintf("steps[%d].instruction", i), Reason: "请填写步骤说明"}
		}
		if !validHeat(st.Heat) {
			return writeInput{}, &apperr.ValidationError{Field: fmt.Sprintf("steps[%d].heat", i), Reason: "火候须为大火、中火、小火或备菜"}
		}
		if st.Minutes < 1 || st.Minutes > 240 {
			return writeInput{}, &apperr.ValidationError{Field: fmt.Sprintf("steps[%d].minutes", i), Reason: "每步时长须为 1–240 分钟"}
		}
		tip := strings.TrimSpace(st.Tip)
		if utf8.RuneCountInString(tip) > 500 {
			return writeInput{}, &apperr.ValidationError{Field: fmt.Sprintf("steps[%d].tip", i), Reason: "步骤窍门最多 500 个字符"}
		}
		steps = append(steps, stepInput{
			Instruction: inst,
			Heat:        st.Heat,
			Minutes:     st.Minutes,
			Tip:         tip,
		})
	}
	return writeInput{
		Name:            name,
		SpecialtyUserID: specialtyID,
		Category:        raw.Category,
		Difficulty:      raw.Difficulty,
		BaseServings:    raw.BaseServings,
		CoverKey:        coverKey,
		CookingNote:     note,
		Ingredients:     ings,
		Steps:           steps,
	}, nil
}

func parseIngredientAmount(index int, rawQty json.RawMessage, rawText string) (*float64, *string, error) {
	field := fmt.Sprintf("ingredients[%d].quantity", index)
	trimmedRaw := bytes.TrimSpace(rawQty)
	text := strings.TrimSpace(rawText)
	if len(trimmedRaw) > 0 && !bytes.Equal(trimmedRaw, []byte("null")) {
		if text != "" {
			return nil, nil, &apperr.ValidationError{Field: field, Reason: "数值用量与文字用量只能填写一项"}
		}
		if trimmedRaw[0] == '"' {
			var s string
			if err := json.Unmarshal(trimmedRaw, &s); err != nil {
				return nil, nil, &apperr.ValidationError{Field: field, Reason: "字段类型或格式不正确"}
			}
			return parseStringAmount(field, strings.TrimSpace(s))
		}
		var v float64
		if err := json.Unmarshal(trimmedRaw, &v); err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, nil, &apperr.ValidationError{Field: field, Reason: "字段类型或格式不正确"}
		}
		if v <= 0 || v > 99999999 {
			return nil, nil, &apperr.ValidationError{Field: field, Reason: "数值用量须大于 0"}
		}
		return &v, nil, nil
	}
	return parseStringAmount(field, text)
}

func parseStringAmount(field, s string) (*float64, *string, error) {
	if s == "" {
		def := "适量"
		return nil, &def, nil
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
		if v <= 0 || v > 99999999 {
			return nil, nil, &apperr.ValidationError{Field: field, Reason: "数值用量须大于 0"}
		}
		return &v, nil, nil
	}
	if utf8.RuneCountInString(s) > 255 {
		return nil, nil, &apperr.ValidationError{Field: field, Reason: "文字用量过长"}
	}
	return nil, &s, nil
}
