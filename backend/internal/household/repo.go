package household

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/token"
)

const ownerIDExpr = "COALESCE(CAST(h.owner_id AS CHAR),'')"

func firstHousehold(ctx context.Context, tx *sqlx.Tx, user string) (*Household, error) {
	var h Household
	err := tx.GetContext(ctx, &h, `SELECT h.id,h.name,`+ownerIDExpr+` AS owner_id FROM household h JOIN household_member m ON m.household_id=h.id
 LEFT JOIN household_selection hs ON hs.user_id=m.user_id AND hs.household_id=h.id
 WHERE m.user_id=? AND m.left_at IS NULL AND h.dissolved_at IS NULL AND h.is_personal=0 ORDER BY (hs.user_id IS NOT NULL) DESC,h.id LIMIT 1`, user)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, loadPantry(ctx, tx, &h)
}

func findPersonalKitchen(ctx context.Context, tx *sqlx.Tx, user string) (*PersonalKitchen, error) {
	var row struct {
		ID      string `db:"id"`
		Name    string `db:"name"`
		OwnerID string `db:"owner_id"`
		Display string `db:"display_name"`
	}
	err := tx.GetContext(ctx, &row, `SELECT CAST(h.id AS CHAR) AS id, h.name, `+ownerIDExpr+` AS owner_id, m.display_name
 FROM household h JOIN household_member m ON m.household_id=h.id AND m.user_id=h.owner_id
 WHERE h.owner_id=? AND h.is_personal=1 AND h.dissolved_at IS NULL AND m.left_at IS NULL LIMIT 1`, user)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pantry := []string{}
	if err := tx.SelectContext(ctx, &pantry, `SELECT i.name FROM household_pantry p JOIN ingredient i ON i.id=p.ingredient_id
 WHERE p.household_id=? ORDER BY i.id`, row.ID); err != nil {
		return nil, err
	}
	return &PersonalKitchen{
		Summary:     Summary{ID: row.ID, Name: row.Name, OwnerID: row.OwnerID},
		IsPersonal:  true,
		DisplayName: row.Display,
		Pantry:      pantry,
	}, nil
}

func insertPersonalKitchen(ctx context.Context, tx *sqlx.Tx, user string) (*PersonalKitchen, error) {
	const name = "我的小灶"
	const display = "我"
	res, err := tx.ExecContext(ctx, "INSERT INTO household(name,owner_id,is_personal) VALUES(?,?,1)", name, user)
	if err != nil {
		return nil, err
	}
	idNum, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	id := strconv.FormatInt(idNum, 10)
	if err := insertMember(ctx, tx, id, user, display); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO household_pantry(household_id,ingredient_id) SELECT ?,id FROM ingredient WHERE default_pantry=1", idNum); err != nil {
		return nil, err
	}
	return findPersonalKitchen(ctx, tx, user)
}

func loadPantry(ctx context.Context, tx *sqlx.Tx, h *Household) error {
	h.Pantry = []string{}
	return tx.SelectContext(ctx, &h.Pantry, `SELECT i.name FROM household_pantry p JOIN ingredient i ON i.id=p.ingredient_id
 WHERE p.household_id=? ORDER BY i.id`, h.ID)
}

func lockUser(ctx context.Context, tx *sqlx.Tx, user string) error {
	var locked string
	return tx.GetContext(ctx, &locked, "SELECT id FROM app_user WHERE id=? FOR UPDATE", user)
}

func insertHousehold(ctx context.Context, tx *sqlx.Tx, user, name, display string) (*Household, error) {
	res, err := tx.ExecContext(ctx, "INSERT INTO household(name,owner_id) VALUES(?,?)", name, user)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	h := Household{Summary: Summary{ID: strconv.FormatInt(id, 10), Name: name, OwnerID: user}}
	if err := insertMember(ctx, tx, h.ID, user, display); err != nil {
		return nil, err
	}
	if err := saveSelection(ctx, tx, h.ID, user); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO household_pantry(household_id,ingredient_id) SELECT ?,id FROM ingredient WHERE default_pantry=1", id)
	if err != nil {
		return nil, err
	}
	return &h, loadPantry(ctx, tx, &h)
}

func listHouseholds(ctx context.Context, db *sqlx.DB, user, after string, limit int) ([]Summary, error) {
	var rows []Summary
	err := db.SelectContext(ctx, &rows, `SELECT h.id,h.name,`+ownerIDExpr+` AS owner_id FROM household h JOIN household_member m ON m.household_id=h.id
 WHERE m.user_id=? AND m.left_at IS NULL AND h.dissolved_at IS NULL AND h.is_personal=0 AND h.id>? ORDER BY h.id LIMIT ?`, user, after, limit)
	return rows, err
}

func ensureFamilyHousehold(ctx context.Context, tx *sqlx.Tx, id string) error {
	var found string
	return tx.GetContext(ctx, &found, "SELECT id FROM household WHERE id=? AND dissolved_at IS NULL AND is_personal=0", id)
}

func lockMembership(ctx context.Context, tx *sqlx.Tx, id, user string) error {
	var member string
	return tx.GetContext(ctx, &member, `SELECT m.user_id FROM household_member m JOIN household h ON h.id=m.household_id
 WHERE m.household_id=? AND m.user_id=? AND m.left_at IS NULL AND h.dissolved_at IS NULL FOR SHARE`, id, user)
}

func readHousehold(ctx context.Context, tx *sqlx.Tx, id string) (Household, error) {
	h := Household{Summary: Summary{ID: id}}
	if err := tx.QueryRowContext(ctx, "SELECT h.name,"+ownerIDExpr+" AS owner_id FROM household h WHERE h.id=? AND h.dissolved_at IS NULL AND h.is_personal=0", id).
		Scan(&h.Name, &h.OwnerID); err != nil {
		return Household{}, err
	}
	err := loadPantry(ctx, tx, &h)
	return h, err
}

func readMember(ctx context.Context, tx *sqlx.Tx, id, user string) (Member, error) {
	var m Member
	err := tx.GetContext(ctx, &m, `SELECT m.user_id,m.display_name,m.cooking_bio,(`+ownerIDExpr+`=CAST(m.user_id AS CHAR)) AS is_owner
 FROM household_member m JOIN household h ON h.id=m.household_id
 WHERE m.household_id=? AND m.user_id=? AND m.left_at IS NULL AND h.dissolved_at IS NULL`, id, user)
	return m, err
}

func listMembers(ctx context.Context, tx *sqlx.Tx, id, after string, limit int) ([]Member, error) {
	var rows []Member
	err := tx.SelectContext(ctx, &rows, `SELECT m.user_id,m.display_name,m.cooking_bio,(`+ownerIDExpr+`=CAST(m.user_id AS CHAR)) AS is_owner
 FROM household_member m JOIN household h ON h.id=m.household_id
 WHERE m.household_id=? AND m.left_at IS NULL AND h.dissolved_at IS NULL AND m.user_id>? ORDER BY m.user_id LIMIT ?`, id, after, limit)
	return rows, err
}

func saveSelection(ctx context.Context, tx *sqlx.Tx, id, user string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO household_selection(user_id,household_id) VALUES(?,?)
 ON DUPLICATE KEY UPDATE household_id=?`, user, id, id)
	return err
}

func insertInvite(ctx context.Context, tx *sqlx.Tx, id, user, value string, expires time.Time) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO household_invite(token_hash,household_id,invited_by,expires_at) VALUES(?,?,?,?)", token.Digest(value), id, user, expires)
	return err
}

func lockInviteHousehold(ctx context.Context, tx *sqlx.Tx, value string) error {
	var id string
	if err := tx.GetContext(ctx, &id, "SELECT household_id FROM household_invite WHERE token_hash=?", token.Digest(value)); err != nil {
		return err
	}
	return tx.GetContext(ctx, &id, "SELECT id FROM household WHERE id=? AND dissolved_at IS NULL FOR SHARE", id)
}

func findInvite(ctx context.Context, q sqlx.QueryerContext, value string) (Invitation, error) {
	var inv Invitation
	err := sqlx.GetContext(ctx, q, &inv, `SELECT h.id AS household_id,h.name AS household_name,m.display_name AS inviter_name,i.expires_at
 FROM household_invite i JOIN household h ON h.id=i.household_id
 JOIN household_member m ON m.household_id=i.household_id AND m.user_id=i.invited_by
 WHERE i.token_hash=? AND i.expires_at>UTC_TIMESTAMP(6) AND i.revoked_at IS NULL AND m.left_at IS NULL AND h.dissolved_at IS NULL FOR SHARE`, token.Digest(value))

	return inv, err
}

func lockKitchenMemberForWrite(ctx context.Context, tx *sqlx.Tx, id, user string) (string, error) {
	var ownerID string
	if err := tx.GetContext(ctx, &ownerID, "SELECT "+ownerIDExpr+" AS owner_id FROM household h WHERE h.id=? AND h.dissolved_at IS NULL FOR UPDATE", id); err != nil {
		return "", err
	}
	var member string
	if err := tx.GetContext(ctx, &member, "SELECT user_id FROM household_member WHERE household_id=? AND user_id=? AND left_at IS NULL FOR UPDATE", id, user); err != nil {
		return "", err
	}
	return ownerID, nil
}

func lockHouseholdMemberForWrite(ctx context.Context, tx *sqlx.Tx, id, user string) (string, error) {
	var row struct {
		OwnerID    string `db:"owner_id"`
		IsPersonal bool   `db:"is_personal"`
	}
	if err := tx.GetContext(ctx, &row, "SELECT "+ownerIDExpr+" AS owner_id, h.is_personal FROM household h WHERE h.id=? AND h.dissolved_at IS NULL FOR UPDATE", id); err != nil {
		return "", err
	}
	var member string
	if err := tx.GetContext(ctx, &member, "SELECT user_id FROM household_member WHERE household_id=? AND user_id=? AND left_at IS NULL FOR UPDATE", id, user); err != nil {
		return "", err
	}
	if row.IsPersonal {
		return "", apperr.ErrNotFound
	}
	return row.OwnerID, nil
}

func markMemberLeft(ctx context.Context, tx *sqlx.Tx, id, user string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE household_member SET left_at=GREATEST(UTC_TIMESTAMP(6),joined_at) WHERE household_id=? AND user_id=? AND left_at IS NULL", id, user); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE household_invite SET revoked_at=GREATEST(UTC_TIMESTAMP(6),created_at) WHERE household_id=? AND invited_by=? AND revoked_at IS NULL", id, user); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM household_selection WHERE user_id=? AND household_id=?", user, id)
	return err
}

func markHouseholdDissolved(ctx context.Context, tx *sqlx.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE household SET dissolved_at=GREATEST(UTC_TIMESTAMP(6),created_at) WHERE id=? AND dissolved_at IS NULL", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE household_member SET left_at=GREATEST(UTC_TIMESTAMP(6),joined_at) WHERE household_id=? AND left_at IS NULL", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE household_invite SET revoked_at=GREATEST(UTC_TIMESTAMP(6),created_at) WHERE household_id=? AND revoked_at IS NULL", id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM household_selection WHERE household_id=?", id)
	return err
}

func membershipStatus(ctx context.Context, tx *sqlx.Tx, id, user string) (bool, error) {
	var active bool
	err := tx.GetContext(ctx, &active, "SELECT left_at IS NULL FROM household_member WHERE household_id=? AND user_id=? FOR UPDATE", id, user)
	return active, err
}

func insertMember(ctx context.Context, tx *sqlx.Tx, id, user, display string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO household_member(household_id,user_id,display_name) VALUES(?,?,?)", id, user, display)
	return err
}

func restoreMember(ctx context.Context, tx *sqlx.Tx, id, user, display string) error {
	_, err := tx.ExecContext(ctx, "UPDATE household_member SET display_name=?,joined_at=UTC_TIMESTAMP(6),left_at=NULL WHERE household_id=? AND user_id=?", display, id, user)
	return err
}
