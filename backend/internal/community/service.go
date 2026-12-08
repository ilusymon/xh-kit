package community

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/api"
	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/database"
	"xh_kit/backend/internal/household"
	"xh_kit/backend/internal/idempotency"
	"xh_kit/backend/internal/recipe"
)

type service struct {
	db     *sqlx.DB
	reader recipe.URLReader
}

func invalid(field, reason string) error {
	return &apperr.ValidationError{Field: field, Reason: reason}
}

func (s service) publish(ctx context.Context, hid, user string, in publishInput) (reference, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return reference{}, invalid("title", "请填写标题")
	}
	if (in.Latitude == nil) != (in.Longitude == nil) {
		return reference{}, invalid("latitude", "请同时提供经纬度")
	}
	for _, v := range []struct{ field, id string }{{"recipe_id", in.RecipeID}, {"meal_id", in.MealID}} {
		if v.id != "" && !api.ValidID(v.id) {
			return reference{}, invalid(v.field, "ID 格式无效")
		}
	}
	uuid, err := idempotency.ParseUUID("request_id", in.RequestID)
	if err != nil {
		return reference{}, err
	}
	sort.Strings(in.Channels)
	hash, err := idempotency.Hash(in)
	if err != nil {
		return reference{}, err
	}
	return household.WithMemberWrite(ctx, s.db, hid, user, func(tx *sqlx.Tx) (reference, error) {
		replay, err := idempotency.Check[reference](ctx, tx, hid, uuid, "publish_note", user, "", hash)
		if err != nil || replay.Hit {
			return replay.Data, err
		}
		out, err := insertNote(ctx, tx, hid, user, in)
		if err != nil {
			return reference{}, err
		}
		return out, idempotency.Save(ctx, tx, hid, uuid, "publish_note", user, "", hash, 201, "已发布", out)
	})
}

func (s service) react(ctx context.Context, id, user, table string, on bool) (note, error) {
	return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (note, error) {
		if err := lockedNote(ctx, tx, id); err != nil {
			return note{}, err
		}
		if err := setRelation(ctx, tx, table, "user_id", "note_id", user, id, on); err != nil {
			return note{}, err
		}
		return s.read(ctx, tx, user, id)
	})
}

func (s service) follow(ctx context.Context, user, author string, on bool) (bool, error) {
	if author == user {
		return false, invalid("author_id", "不能关注自己")
	}
	return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (bool, error) {
		var id string
		if err := tx.GetContext(ctx, &id, "SELECT id FROM app_user WHERE id=? FOR SHARE", author); err != nil {
			return false, err
		}
		return on, setRelation(ctx, tx, "user_follow", "follower_id", "author_id", user, author, on)
	})
}

func (s service) addComment(ctx context.Context, id, user, body, requestID string) (reference, error) {
	uuid, err := idempotency.ParseUUID("request_id", requestID)
	if err != nil {
		return reference{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return reference{}, invalid("body", "请填写评论")
	}
	return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (reference, error) {
		if err := lockedNote(ctx, tx, id); err != nil {
			return reference{}, err
		}
		return insertComment(ctx, tx, id, user, body, uuid)
	})
}

func (s service) comments(ctx context.Context, id, after string, limit int) ([]comment, error) {
	return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) ([]comment, error) {
		var found string
		if err := tx.GetContext(ctx, &found, "SELECT id FROM note WHERE id=? AND hidden_at IS NULL", id); err != nil {
			return nil, err
		}
		return listComments(ctx, tx, id, after, limit)
	})
}

func (s service) importRecipe(ctx context.Context, hid, user, nid, name string) (reference, error) {
	return household.WithMemberWrite(ctx, s.db, hid, user, func(tx *sqlx.Tx) (reference, error) {
		if err := lockedNote(ctx, tx, nid); err != nil {
			return reference{}, err
		}
		var src struct {
			ID, Name    string
			HouseholdID string `db:"household_id"`
		}
		err := tx.GetContext(ctx, &src, `SELECT r.id,r.name,r.household_id FROM note n JOIN recipe r ON r.id=n.attached_recipe_id
 WHERE n.id=? AND r.archived_at IS NULL FOR SHARE`, nid)
		if err != nil {
			return reference{}, err
		}
		dest := src.ID
		if src.HouseholdID != hid {
			err = tx.GetContext(ctx, &dest, "SELECT id FROM recipe WHERE household_id=? AND source_recipe_id=? AND archived_at IS NULL", hid, src.ID)
			if errors.Is(err, sql.ErrNoRows) {
				if name == "" {
					name = src.Name
				}
				dest, err = copyRecipe(ctx, tx, hid, user, nid, src.ID, name)
			}
			if err != nil {
				return reference{}, err
			}
		}
		return reference{dest}, setRelation(ctx, tx, "note_favorite", "user_id", "note_id", user, nid, true)
	})
}

func (s service) detail(ctx context.Context, user, id, hid string) (note, error) {
	if hid == "" {
		return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (note, error) { return s.read(ctx, tx, user, id) })
	}
	return household.WithMember(ctx, s.db, hid, user, func(tx *sqlx.Tx) (note, error) {
		n, err := s.read(ctx, tx, user, id)
		if err != nil || n.RecipeID == nil {
			return n, err
		}
		err = tx.GetContext(ctx, &n.LocalRecipeID, `SELECT id FROM recipe WHERE household_id=? AND archived_at IS NULL
 AND (id=? OR source_recipe_id=?) ORDER BY id LIMIT 1`, hid, *n.RecipeID, *n.RecipeID)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return n, err
	})
}
