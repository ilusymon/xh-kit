package photos

import (
	"time"
)

type UploadGrant struct {
	ID          string    `json:"id"`
	ObjectKey   string    `json:"object_key"`
	UploadURL   string    `json:"upload_url"`
	UploadToken string    `json:"upload_token"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type Photo struct {
	ObjectKey string `json:"object_key"`
	ReadURL   string `json:"read_url"`
}

type upload struct {
	Photo
	mime      string
	size      int64
	confirmed bool
}
