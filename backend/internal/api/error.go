package api

import (
	"errors"

	"github.com/gin-gonic/gin"

	"xh_kit/backend/internal/apperr"
)

// FailError maps semantic errors, including wrapped errors, to the R01 response.
func FailError(c *gin.Context, err error) {
	var validation *apperr.ValidationError
	if errors.As(err, &validation) {
		Fail(c, ValidationError, ErrorDetail{Field: validation.Field, Issue: validation.Reason})
		return
	}
	var conflict *apperr.RevisionConflictError
	if errors.As(err, &conflict) {
		field := conflict.Field
		if field == "" {
			field = "revision"
		}
		Fail(c, RevisionConflict, ErrorDetail{Field: field, CurrentRevision: conflict.CurrentRevision})
		return
	}
	code := InternalError
	switch {
	case errors.Is(err, apperr.ErrUnauthenticated):
		code = Unauthenticated
	case errors.Is(err, apperr.ErrForbidden):
		code = HouseholdForbidden
	case errors.Is(err, apperr.ErrOwnerRequired):
		code = HouseholdOwnerRequired
	case errors.Is(err, apperr.ErrOwnerCannotLeave):
		code = HouseholdOwnerCannotLeave
	case errors.Is(err, apperr.ErrNotFound):
		code = ResourceNotFound
	case errors.Is(err, apperr.ErrIdempotencyConflict):
		code = IdempotencyConflict
	case errors.Is(err, apperr.ErrEmptyDraft):
		code = EmptyDraft
	case errors.Is(err, apperr.ErrRecipeNameTaken):
		code = RecipeNameTaken
	case errors.Is(err, apperr.ErrMealCompleted):
		code = MealCompleted
	case errors.Is(err, apperr.ErrInviteInvalid):
		code = InviteInvalid
	}
	if code == InternalError && err != nil {
		_ = c.Error(err)
	}
	Fail(c, code)
}
