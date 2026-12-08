package household

import (
	"time"
)

type Summary struct {
	ID      string `json:"id" db:"id"`
	Name    string `json:"name" db:"name"`
	OwnerID string `json:"owner_id" db:"owner_id"`
}
type Household struct {
	Summary
	Pantry []string `json:"pantry" db:"-"`
}
type PersonalKitchen struct {
	Summary
	IsPersonal  bool     `json:"is_personal"`
	DisplayName string   `json:"display_name"`
	Pantry      []string `json:"pantry"`
}
type Member struct {
	UserID  string `db:"user_id" json:"user_id"`
	Display string `db:"display_name" json:"display_name"`
	Bio     string `db:"cooking_bio" json:"cooking_bio"`
	IsOwner bool   `db:"is_owner" json:"is_owner"`
}
type Invitation struct {
	HouseholdID   string    `json:"household_id" db:"household_id"`
	HouseholdName string    `json:"household_name" db:"household_name"`
	InviterName   string    `json:"inviter_name" db:"inviter_name"`
	Expires       time.Time `json:"expires_at" db:"expires_at"`
	Token         string    `json:"token,omitempty" db:"-"`
}
