package logging

import (
	"fmt"
	"maps"
	"os"
	"runtime"
	"strings"

	"github.com/sirupsen/logrus"
)

// Configure keeps application logs on stdout, including when run in an IDE.
func Configure(logger *logrus.Logger, env string) {
	logger.SetOutput(os.Stdout)
	logger.SetReportCaller(true)
	if env == "production" {
		logger.SetFormatter(&logrus.JSONFormatter{FieldMap: logrus.FieldMap{
			logrus.FieldKeyTime: "@timestamp", logrus.FieldKeyMsg: "message",
		}})
		return
	}
	logger.SetFormatter(&consoleFormatter{TextFormatter: logrus.TextFormatter{
		DisableColors: true, FullTimestamp: true,
		TimestampFormat: "2006-01-02 15:04:05.000 -07:00",
		CallerPrettyfier: func(frame *runtime.Frame) (string, string) {
			return "", fmt.Sprintf("%s:%d", frame.File, frame.Line)
		},
	}})
}

type consoleFormatter struct{ logrus.TextFormatter }

func (f *consoleFormatter) Format(entry *logrus.Entry) ([]byte, error) {
	stack, _ := entry.Data["stack"].(string)
	if stack == "" {
		return f.TextFormatter.Format(entry)
	}
	// Keep all request fields on the header line and expand only the trusted stack.
	copy := *entry
	copy.Data = maps.Clone(entry.Data)
	delete(copy.Data, "stack")
	line, err := f.TextFormatter.Format(&copy)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(line, "%s\n", strings.TrimRight(stack, "\n")), nil
}
