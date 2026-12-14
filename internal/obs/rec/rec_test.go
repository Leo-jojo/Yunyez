package rec

import (
	"bytes"
	"os"
	"testing"
)

func TestWriteAndRead(t *testing.T) {
	dir := t.TempDir()
	r, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := r.Write("s-1", "turn-1", "in", []byte{1, 2, 3}); err != nil {
		t.Fatalf("Write in: %v", err)
	}
	if err := r.Write("s-1", "turn-1", "in", []byte{4, 5}); err != nil {
		t.Fatalf("Write in 2: %v", err)
	}
	if err := r.Write("s-1", "turn-1", "out", []byte{9, 9}); err != nil {
		t.Fatalf("Write out: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	got, err := os.ReadFile(r.Path("s-1", "turn-1", "in"))
	if err != nil {
		t.Fatalf("read in: %v", err)
	}
	if !bytes.Equal(got, []byte{1, 2, 3, 4, 5}) {
		t.Fatalf("in 内容 = %v，want [1 2 3 4 5]", got)
	}
	got, err = os.ReadFile(r.Path("s-1", "turn-1", "out"))
	if err != nil {
		t.Fatalf("read out: %v", err)
	}
	if !bytes.Equal(got, []byte{9, 9}) {
		t.Fatalf("out 内容 = %v，want [9 9]", got)
	}
}

func TestSafePath(t *testing.T) {
	dir := t.TempDir()
	r, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()

	if err := r.Write("../../etc", "turn/1", "in", []byte{1}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	path := r.Path("../../etc", "turn/1", "in")
	if want := r.Path(".._.._etc", "turn_1", "in"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("文件应存在：%v", err)
	}
}

func TestValidation(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()

	if err := r.Write("s", "t", "side", []byte{1}); err == nil {
		t.Error("非法 kind 应报错")
	}
	if err := r.Write("s", "t", "in", nil); err != nil {
		t.Errorf("空 PCM 应忽略，实际 %v", err)
	}
	if _, err := New(""); err == nil {
		t.Error("空目录应报错")
	}

	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := r.Write("s", "t", "in", []byte{1}); err == nil {
		t.Error("关闭后写入应报错")
	}
	if err := r.Close(); err != nil {
		t.Errorf("重复 Close 应幂等，实际 %v", err)
	}
}
