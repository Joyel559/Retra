package logx

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Level string
	JSON  bool
}

type Logger struct {
	level string
	json  bool
	mu    sync.Mutex
}

func New(cfg Config) *Logger {
	lvl := strings.ToLower(cfg.Level)
	if lvl == "" {
		lvl = "info"
	}
	return &Logger{level: lvl, json: cfg.JSON}
}

func (l *Logger) InfoContext(_ context.Context, msg string, kv ...interface{}) {
	l.log("info", msg, kv...)
}
func (l *Logger) WarnContext(_ context.Context, msg string, kv ...interface{}) {
	l.log("warn", msg, kv...)
}
func (l *Logger) ErrorContext(_ context.Context, msg string, kv ...interface{}) {
	l.log("error", msg, kv...)
}
func (l *Logger) Error(msg string, kv ...interface{}) { l.log("error", msg, kv...) }

func (l *Logger) log(level, msg string, kv ...interface{}) {
	if !l.enabled(level) {
		return
	}
	fields := map[string]interface{}{
		"ts":    time.Now().UTC().Format(time.RFC3339Nano),
		"level": level,
		"msg":   msg,
	}
	for i := 0; i+1 < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			continue
		}
		fields[k] = kv[i+1]
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.json {
		b, _ := json.Marshal(fields)
		fmt.Fprintln(os.Stdout, string(b))
		return
	}
	fmt.Fprintf(os.Stdout, "%s %-5s %s", fields["ts"], strings.ToUpper(level), msg)
	for i := 0; i+1 < len(kv); i += 2 {
		fmt.Fprintf(os.Stdout, " %v=%v", kv[i], kv[i+1])
	}
	fmt.Fprintln(os.Stdout)
}

func (l *Logger) enabled(level string) bool {
	order := map[string]int{"debug": 1, "info": 2, "warn": 3, "error": 4}
	want := order[strings.ToLower(l.level)]
	if want == 0 {
		want = 2
	}
	got := order[strings.ToLower(level)]
	if got == 0 {
		got = 2
	}
	return got >= want
}
