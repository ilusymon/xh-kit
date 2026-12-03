package logging_test

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"xh_kit/backend/internal/logging"
)

func TestConsoleAndProductionLogs(t *testing.T) {
	for _, env := range []string{"development", "production"} {
		t.Run(env, func(t *testing.T) {
			logger := logrus.New()
			logging.Configure(logger, env)
			if logger.Out != os.Stdout {
				t.Fatal("application logs must use stdout to avoid IDE stderr coloring")
			}
			var output bytes.Buffer
			logger.SetOutput(&output)
			const stack = "goroutine 1 [running]:\nexample.handler()\n\texample.go:42\n"
			at := time.Date(2026, 12, 3, 18, 9, 50, 123000000, time.FixedZone("CST", 8*60*60))
			entry := logger.WithTime(at).WithFields(logrus.Fields{"trace_id": "trace-test", "stack": stack})
			entry.Error("request failed")
			log := output.String()
			if !strings.Contains(log, "logging_test.go:") || !strings.Contains(log, "trace-test") {
				t.Fatalf("missing source location or trace ID: %s", log)
			}
			if env == "production" {
				var entry map[string]any
				if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
					t.Fatal(err)
				}
				if entry["message"] != "request failed" || entry["level"] != "error" || entry["stack"] != stack || entry["@timestamp"] == nil || strings.Count(log, "\n") != 1 {
					t.Fatalf("production logs must preserve structured single-line JSON: %s", log)
				}
			} else if !strings.Contains(log, "2026-12-03 18:09:50.123 +08:00") || !strings.Contains(log, "\n"+stack) || strings.Contains(log, `\n`) || strings.Contains(log, "\x1b[") || !strings.Contains(strings.SplitN(log, "\n", 2)[0], "trace-test") {
				t.Fatalf("console logs must show timestamps and multiline stacks without ANSI escapes: %s", log)
			}
			if entry.Data["stack"] != stack {
				t.Fatal("formatting must preserve reusable log entry fields")
			}
			output.Reset()
			logger.WithField("error", "upstream\nmisleading log").Info("ordinary request")
			if strings.Count(output.String(), "\n") != 1 {
				t.Fatalf("ordinary fields must remain escaped on one line: %s", output.String())
			}
		})
	}
}
