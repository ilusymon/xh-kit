package household

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/database"
	"xh_kit/backend/internal/token"
)

type service struct{ db *sqlx.DB }

func (s service) current(ctx context.Context, user string) (*Household, error) {
	return database.InTx(ctx, s.db, &sql.TxOptions{ReadOnly: true}, func(tx *sqlx.Tx) (*Household, error) {
		return firstHousehold(ctx, tx, user)
	})
}

func (s service) personalKitchen(ctx context.Context, user string) (PersonalKitchen, error) {
	found, err := database.InTx(ctx, s.db, &sql.TxOptions{ReadOnly: true}, func(tx *sqlx.Tx) (*PersonalKitchen, error) {
		return findPersonalKitchen(ctx, tx, user)
	})
	if err != nil {
		return PersonalKitchen{}, err
	}
	if found != nil {
		return *found, nil
	}
	return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (PersonalKitchen, error) {
		if err := lockUser(ctx, tx, user); err != nil {
			return PersonalKitchen{}, err
		}
		existing, err := findPersonalKitchen(ctx, tx, user)
		if err != nil {
			return PersonalKitchen{}, err
		}
		if existing != nil {
			return *existing, nil
		}
		created, err := insertPersonalKitchen(ctx, tx, user)
		if err != nil || created == nil {
			return PersonalKitchen{}, err
		}
		return *created, nil
	})
}

type creation struct {
	household *Household
	created   bool
}

func (s service) create(ctx context.Context, user, name, display string) (creation, error) {
	name = strings.TrimSpace(name)
	display = strings.TrimSpace(display)
	if name == "" {
		return creation{}, &apperr.ValidationError{Field: "name", Reason: "请填写家庭名"}
	}
	if display == "" {
		return creation{}, &apperr.ValidationError{Field: "display_name", Reason: "请填写家庭称呼"}
	}

	return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (creation, error) {
		if err := lockUser(ctx, tx, user); err != nil {
			return creation{}, err
		}
		current, err := firstHousehold(ctx, tx, user)
		if err != nil || current != nil {
			return creation{household: current}, err
		}
		h, err := insertHousehold(ctx, tx, user, name, display)
		return creation{household: h, created: true}, err
	})
}

func (s service) list(ctx context.Context, user, after string, limit int) ([]Summary, error) {
	return listHouseholds(ctx, s.db, user, after, limit)
}

// WithMember checks and holds the caller's membership in the same transaction as the resource access.
func WithMember[T any](ctx context.Context, db *sqlx.DB, id, user string, action func(*sqlx.Tx) (T, error)) (T, error) {
	return database.InTx(ctx, db, nil, func(tx *sqlx.Tx) (T, error) {
		var zero T
		err := lockMembership(ctx, tx, id, user)
		if errors.Is(err, sql.ErrNoRows) {
			return zero, fmt.Errorf("check household membership: %w", apperr.ErrForbidden)
		}
		if err != nil {
			return zero, err
		}
		result, err := action(tx)
		if errors.Is(err, sql.ErrNoRows) {
			return zero, fmt.Errorf("read household resource: %w", apperr.ErrNotFound)
		}
		return result, err
	})
}

// WithMemberWrite serializes writes within a household while verifying the caller's active membership.
func WithMemberWrite[T any](ctx context.Context, db *sqlx.DB, id, user string, action func(*sqlx.Tx) (T, error)) (T, error) {
	return database.InTx(ctx, db, nil, func(tx *sqlx.Tx) (T, error) {
		var zero T
		if _, err := lockKitchenMemberForWrite(ctx, tx, id, user); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return zero, fmt.Errorf("check household membership: %w", apperr.ErrForbidden)
			}
			return zero, err
		}
		result, err := action(tx)
		if errors.Is(err, sql.ErrNoRows) {
			return zero, fmt.Errorf("write household resource: %w", apperr.ErrNotFound)
		}
		return result, err
	})
}

func (s service) get(ctx context.Context, id, user string) (Household, error) {
	return WithMember(ctx, s.db, id, user, func(tx *sqlx.Tx) (Household, error) {
		return readHousehold(ctx, tx, id)
	})
}

func (s service) member(ctx context.Context, id, user, target string) (Member, error) {
	return WithMember(ctx, s.db, id, user, func(tx *sqlx.Tx) (Member, error) {
		if err := ensureFamilyHousehold(ctx, tx, id); err != nil {
			return Member{}, err
		}
		return readMember(ctx, tx, id, target)
	})
}

func (s service) members(ctx context.Context, id, user, after string, limit int) ([]Member, error) {
	return WithMember(ctx, s.db, id, user, func(tx *sqlx.Tx) ([]Member, error) {
		if err := ensureFamilyHousehold(ctx, tx, id); err != nil {
			return nil, err
		}
		return listMembers(ctx, tx, id, after, limit)
	})
}

func (s service) selectHousehold(ctx context.Context, id, user string) error {
	_, err := WithMember(ctx, s.db, id, user, func(tx *sqlx.Tx) (struct{}, error) {
		if err := ensureFamilyHousehold(ctx, tx, id); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, saveSelection(ctx, tx, id, user)
	})
	return err
}

func (s service) leave(ctx context.Context, id, user string) error {
	_, err := database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (struct{}, error) {
		ownerID, err := lockHouseholdMemberForWrite(ctx, tx, id, user)
		if errors.Is(err, sql.ErrNoRows) {
			return struct{}{}, fmt.Errorf("check household membership: %w", apperr.ErrForbidden)
		}
		if err != nil {
			return struct{}{}, err
		}
		if ownerID == user {
			return struct{}{}, fmt.Errorf("leave household: %w", apperr.ErrOwnerCannotLeave)
		}
		return struct{}{}, markMemberLeft(ctx, tx, id, user)
	})
	return err
}

func (s service) dissolve(ctx context.Context, id, user string) error {
	_, err := database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (struct{}, error) {
		ownerID, err := lockHouseholdMemberForWrite(ctx, tx, id, user)
		if errors.Is(err, sql.ErrNoRows) {
			return struct{}{}, fmt.Errorf("check household membership: %w", apperr.ErrForbidden)
		}
		if err != nil {
			return struct{}{}, err
		}
		if ownerID != user {
			return struct{}{}, fmt.Errorf("dissolve household: %w", apperr.ErrOwnerRequired)
		}
		return struct{}{}, markHouseholdDissolved(ctx, tx, id)
	})
	return err
}

func (s service) invite(ctx context.Context, id, user string) (Invitation, error) {
	return WithMember(ctx, s.db, id, user, func(tx *sqlx.Tx) (Invitation, error) {
		if err := ensureFamilyHousehold(ctx, tx, id); err != nil {
			return Invitation{}, err
		}
		value, err := token.New()
		if err != nil {
			return Invitation{}, err
		}
		expires := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
		if err := insertInvite(ctx, tx, id, user, value, expires); err != nil {
			return Invitation{}, err
		}
		inv, err := loadInvitation(ctx, tx, value)
		inv.Token = value
		return inv, err
	})
}

func (s service) preview(ctx context.Context, value string) (Invitation, error) {
	return loadInvitation(ctx, s.db, value)
}

type membership struct {
	householdID   string
	alreadyActive bool
}

func (s service) join(ctx context.Context, user, value, display string) (membership, error) {
	display = strings.TrimSpace(display)
	if display == "" {
		return membership{}, &apperr.ValidationError{Field: "display_name", Reason: "请填写家庭称呼"}
	}

	return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (membership, error) {
		if err := lockUser(ctx, tx, user); err != nil {
			return membership{}, err
		}
		if err := lockInviteHousehold(ctx, tx, value); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return membership{}, fmt.Errorf("read invitation: %w", apperr.ErrInviteInvalid)
			}
			return membership{}, fmt.Errorf("read invitation: %w", err)
		}
		inv, err := loadInvitation(ctx, tx, value)
		if err != nil {
			return membership{}, err
		}
		id := inv.HouseholdID
		active, err := membershipStatus(ctx, tx, id, user)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			err = insertMember(ctx, tx, id, user, display)
		case err == nil && !active:
			err = restoreMember(ctx, tx, id, user, display)
		}
		if err != nil {
			return membership{}, err
		}
		return membership{householdID: id, alreadyActive: active}, saveSelection(ctx, tx, id, user)
	})
}

func loadInvitation(ctx context.Context, q sqlx.QueryerContext, value string) (Invitation, error) {
	inv, err := findInvite(ctx, q, value)
	if errors.Is(err, sql.ErrNoRows) {
		return Invitation{}, fmt.Errorf("read invitation: %w", apperr.ErrInviteInvalid)
	}
	if err != nil {
		return Invitation{}, fmt.Errorf("read invitation: %w", err)
	}
	return inv, nil
}
