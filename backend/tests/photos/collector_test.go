package photos_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/photos"
)

type cleanupBucket struct {
	name  string
	calls map[string]int
	drop  func(string) error
}

func (b cleanupBucket) Name() string { return b.name }
func (b cleanupBucket) Delete(_ context.Context, key string) error {
	b.calls[key]++
	return b.drop(key)
}

func TestCollectorWithConcurrentReferences(t *testing.T) {
	dsn := os.Getenv("XH_TEST_DSN")
	if dsn == "" {
		t.Skip("set XH_TEST_DSN to a migrated, disposable MySQL database")
	}
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	prefix := fmt.Sprintf("gc%d", time.Now().UnixNano())
	insert := func(query string, args ...any) int64 {
		t.Helper()
		res, err := db.Exec(query, args...)
		if err != nil {
			t.Fatal(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	u := insert("INSERT INTO app_user(wx_appid,wx_openid,nickname) VALUES('gc',?,'家人')", prefix)
	h := insert("INSERT INTO household(name) VALUES('测试家')")
	insert("INSERT INTO household_member(household_id,user_id,display_name) VALUES(?,?,'家人')", h, u)
	add := func(kind string) string {
		key := "xh/photos/" + prefix + "-" + kind
		insert(`INSERT INTO image_upload(user_id,storage_bucket,object_key,read_url,mime_type,byte_size,
  created_at,expires_at,confirmed_at) VALUES(?,?,?,'https://test','image/jpeg',12,
  UTC_TIMESTAMP()-INTERVAL 3 DAY,UTC_TIMESTAMP()-INTERVAL 2 DAY,UTC_TIMESTAMP()-INTERVAL 2 DAY)`, u, prefix, key)
		return key
	}
	cover, note, history, avatar := add("recipe"), add("note"), add("history"), add("avatar")
	abandoned, pending, fresh, concurrent := add("abandoned"), add("pending"), add("fresh"), add("concurrent")
	insert("UPDATE image_upload SET confirmed_at=NULL WHERE object_key=?", pending)
	insert("UPDATE image_upload SET confirmed_at=UTC_TIMESTAMP(6) WHERE object_key=?", fresh)
	recipe := insert(`INSERT INTO recipe(household_id,name,category,difficulty,base_servings,cover_key,created_by,specialty_user_id)
 VALUES(?,'测试菜','荤菜','简单',2,?,?,?)`, h, cover, u, u)
	insert("UPDATE recipe SET archived_at=UTC_TIMESTAMP(6) WHERE id=?", recipe)
	insert("INSERT INTO note(household_id,author_id,title,cover_key,cover_ratio) VALUES(?,?,'测试',?,1)", h, u, note)
	insert("UPDATE app_user SET avatar_key=? WHERE id=?", avatar, u)
	meal := insert("INSERT INTO meal(household_id,service_date,target_at) VALUES(?,DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR),UTC_TIMESTAMP())", h)
	run := insert(`INSERT INTO cook_run(household_id,meal_id,request_id,started_by,stove_count,diners,started_at,target_at,planned_end_at,clock_anchor_at)
 VALUES(?,?,UUID_TO_BIN(UUID()),?,1,2,UTC_TIMESTAMP(),UTC_TIMESTAMP(),UTC_TIMESTAMP()+INTERVAL 1 HOUR,UTC_TIMESTAMP())`, h, meal, u)
	insert("INSERT INTO cook_run_dish(household_id,run_id,recipe_id,added_by,dish_name,cover_key,specialty_name,lane_no) VALUES(?,?,?,?,'测试',?,'家人',1)", h, run, recipe, u, history)
	writer, err := db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	if _, err = writer.Exec("INSERT INTO note(household_id,author_id,title,cover_key,cover_ratio) VALUES(?,?,'并发引用',?,1)", h, u, concurrent); err != nil {
		t.Fatal(err)
	}
	calls := map[string]int{}
	bucket := cleanupBucket{prefix, calls, func(key string) error {
		if key == abandoned {
			// The claim has committed but storage deletion is still in flight.
			if _, err := db.Exec("UPDATE cook_run_dish SET cover_key=? WHERE run_id=? AND recipe_id=?", key, run, recipe); err == nil {
				t.Error("accepted a new reference after claim")
			}
			if calls[key] == 1 {
				return errors.New("temporary storage failure")
			}
		}
		return nil
	}}
	n, err := photos.Collect(ctx, db, bucket, 24*time.Hour)
	if err == nil || n != 1 || len(calls) != 2 || calls[pending] != 1 || calls[abandoned] != 1 {
		t.Fatal(n, err, calls)
	}
	if err = writer.Commit(); err != nil {
		t.Fatal(err)
	}
	insert("UPDATE image_upload SET next_check_at=UTC_TIMESTAMP(6) WHERE object_key=?", abandoned)
	n, err = photos.Collect(ctx, db, bucket, 24*time.Hour)
	if err != nil || n != 1 || calls[abandoned] != 2 || len(calls) != 2 {
		t.Fatal(n, err, calls)
	}
	n, err = photos.Collect(ctx, db, bucket, 24*time.Hour)
	if err != nil || n != 0 || len(calls) != 2 || calls[pending] != 1 {
		t.Fatal(n, err, calls)
	}
}
