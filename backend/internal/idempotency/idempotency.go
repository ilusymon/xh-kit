package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
)

// Replay holds the stored outcome of an already-committed idempotent write.
type Replay[T any] struct {
	Hit        bool
	StatusCode int
	Message    string
	Data       T
}

// ParseUUID validates a canonical 36-character UUID string and returns its 16 raw bytes.
func ParseUUID(field, raw string) ([16]byte, error) {
	var out [16]byte
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 36 || trimmed[8] != '-' || trimmed[13] != '-' || trimmed[18] != '-' || trimmed[23] != '-' {
		return out, &apperr.ValidationError{Field: field, Reason: "请求号须为有效的 UUID"}
	}
	compact := trimmed[0:8] + trimmed[9:13] + trimmed[14:18] + trimmed[19:23] + trimmed[24:36]
	decoded, err := hex.DecodeString(compact)
	if err != nil || len(decoded) != 16 {
		return out, &apperr.ValidationError{Field: field, Reason: "请求号须为有效的 UUID"}
	}
	copy(out[:], decoded)
	return out, nil
}

// Hash computes a deterministic SHA-256 digest over a canonical struct or map value.
func Hash(value any) ([32]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return [32]byte{}, fmt.Errorf("marshal idempotency payload: %w", err)
	}
	return sha256.Sum256(encoded), nil
}

// Check inspects whether requestID was already committed in householdID.
// A matching operation, actor, target, and payload hash replays the original response;
// any mismatch returns apperr.ErrIdempotencyConflict.
func Check[T any](
	ctx context.Context,
	tx *sqlx.Tx,
	householdID string,
	requestID [16]byte,
	operation, actorID, targetID string,
	requestHash [32]byte,
) (Replay[T], error) {
	var stored struct {
		Operation string `db:"operation"`
		ActorID   string `db:"actor_id"`
		TargetID  string `db:"target_id"`
		Hash      []byte `db:"request_hash"`
		Status    int    `db:"status_code"`
		Message   string `db:"response_message"`
		Data      []byte `db:"response_data"`
	}
	err := tx.GetContext(ctx, &stored, `SELECT operation, CAST(actor_id AS CHAR) AS actor_id, target_id,
 request_hash, status_code, response_message, response_data
 FROM household_request WHERE household_id = ? AND request_id = ? FOR UPDATE`, householdID, requestID[:])
	if errors.Is(err, sql.ErrNoRows) {
		return Replay[T]{}, nil
	}
	if err != nil {
		return Replay[T]{}, fmt.Errorf("read idempotency record: %w", err)
	}
	if stored.Operation != operation || stored.ActorID != actorID || stored.TargetID != targetID || !bytes.Equal(stored.Hash, requestHash[:]) {
		return Replay[T]{}, fmt.Errorf("verify idempotency record: %w", apperr.ErrIdempotencyConflict)
	}
	var payload T
	if err := json.Unmarshal(stored.Data, &payload); err != nil {
		return Replay[T]{}, fmt.Errorf("decode idempotency response: %w", err)
	}
	return Replay[T]{
		Hit:        true,
		StatusCode: stored.Status,
		Message:    stored.Message,
		Data:       payload,
	}, nil
}

// Save persists the response of a newly committed idempotent write within the same transaction.
func Save(
	ctx context.Context,
	tx *sqlx.Tx,
	householdID string,
	requestID [16]byte,
	operation, actorID, targetID string,
	requestHash [32]byte,
	statusCode int,
	message string,
	data any,
) error {
	encoded, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode idempotency response: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO household_request
 (household_id, request_id, operation, actor_id, target_id, request_hash, status_code, response_message, response_data)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		householdID, requestID[:], operation, actorID, targetID, requestHash[:], statusCode, message, encoded)
	if err != nil {
		return fmt.Errorf("insert idempotency record: %w", err)
	}
	return nil
}
