package router_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"xh_kit/backend/internal/router"
)

type testBucket struct {
	endpoint string
	mime     string
	size     int64
}

func (b *testBucket) Name() string { return "test-bucket" }

func (b *testBucket) ReadURL(key string) string { return b.endpoint + "/" + key }

func (b *testBucket) Authorize(context.Context, string, string, int64, time.Time) (string, string, error) {
	return b.endpoint, "grant", nil
}

func (b *testBucket) Stat(context.Context, string) (string, int64, error) { return b.mime, b.size, nil }

func TestConfirmUploadedPhoto(t *testing.T) {
	a := integration(t)
	_, owner := a.user()
	_, other := a.user()
	const contents = "test image bytes"
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/xh/photos/") {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, contents)
	}))
	defer cdn.Close()
	bucket := &testBucket{cdn.URL, "text/plain", int64(len(contents))}
	a.router = router.Business{DB: a.db, Images: bucket}.Router(a.db)
	st, r := a.call("POST", "/images", `{"mime_type":"image/jpeg","size":16}`, owner)
	if st != 201 {
		t.Fatal(r)
	}
	grant := r["data"].(map[string]any)
	path := "/images/" + grant["id"].(string) + "/completion"
	if st, _ := a.call("PUT", path, "", other); st != 404 {
		t.Fatal(st)
	}
	if st, _ := a.call("PUT", path, "", owner); st != 400 {
		t.Fatal(st)
	}
	bucket.mime = "image/jpeg"
	st, r = a.call("PUT", path, "", owner)
	if st != 200 {
		t.Fatal(r)
	}
	photo := r["data"].(map[string]any)
	if photo["object_key"] != grant["object_key"] {
		t.Fatal("key changed")
	}
	resp, err := http.Get(photo["read_url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || string(data) != contents {
		t.Fatal("cannot read from a second client")
	}
	if st, _ := a.call("PUT", path, "", owner); st != 200 {
		t.Fatal(st)
	}
}
