package log

import (
	"bytes"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func TestJSONOutputCarriesFields(t *testing.T) {
	var buf bytes.Buffer
	l, err := NewWithWriter(Config{Level: "debug", JSON: true}, &buf)
	if err != nil {
		t.Fatalf("NewWithWriter: %v", err)
	}
	l.Info("hello", zap.String("session_id", "s-1"))
	if err := l.Sync(); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	got := buf.String()
	for _, want := range []string{`"session_id":"s-1"`, `"level":"info"`, `"msg":"hello"`} {
		if !strings.Contains(got, want) {
			t.Errorf("日志缺少 %s，实际：%s", want, got)
		}
	}
}

func TestLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	l, err := NewWithWriter(Config{Level: "warn", JSON: true}, &buf)
	if err != nil {
		t.Fatalf("NewWithWriter: %v", err)
	}
	l.Info("should be dropped")
	l.Warn("should be kept")
	_ = l.Sync()

	got := buf.String()
	if strings.Contains(got, "should be dropped") {
		t.Errorf("info 级别不应输出：%s", got)
	}
	if !strings.Contains(got, "should be kept") {
		t.Errorf("warn 级别应输出：%s", got)
	}
}

func TestParseLevelRejectsUnknown(t *testing.T) {
	if _, err := ParseLevel("verbose"); err == nil {
		t.Fatal("期望报错，实际通过")
	}
}
