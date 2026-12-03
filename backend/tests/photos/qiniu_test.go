package photos_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/qiniu/go-sdk/v7/storagev2/credentials"
	"github.com/qiniu/go-sdk/v7/storagev2/region"

	"xh_kit/backend/internal/photos"
)

func TestUploadPolicy(t *testing.T) {
	b := photos.NewBucket("test", "https://cdn.test", credentials.NewCredentials("ak", "sk"), &region.Region{Up: region.Endpoints{Preferred: []string{"up.test"}}})
	deadline := time.Now().Add(time.Minute).Truncate(time.Second)
	url, signed, err := b.Authorize(context.Background(), "xh/photos/key", "image/jpeg", 128, deadline)
	if err != nil || url != "https://up.test" {
		t.Fatal(err, url)
	}
	raw, err := base64.URLEncoding.DecodeString(strings.Split(signed, ":")[2])
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err = json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]any{"scope": "test:xh/photos/key", "deadline": float64(deadline.Unix()), "fsizeMin": float64(128), "fsizeLimit": float64(128), "mimeLimit": "image/jpeg", "insertOnly": float64(1), "detectMime": float64(1)} {
		if p[k] != want {
			t.Errorf("%s = %v want %v", k, p[k], want)
		}
	}
}
