// Package rec 把会话的上下行 PCM 落盘，用于排障与回放。
//
// 目录结构：<dir>/<session_id>/<turn_id>_<in|out>.pcm（裸 s16le，采样率见会话配置）。
// 写入是追加式的，同一 turn 的音频按到达顺序拼接。
package rec

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Recorder 是会话录音器。
type Recorder struct {
	dir    string
	mu     sync.Mutex
	files  map[string]*os.File
	closed bool
}

// New 创建（并确保）录制目录。
func New(dir string) (*Recorder, error) {
	if dir == "" {
		return nil, fmt.Errorf("rec: dir 不能为空")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("rec: create dir %s: %w", dir, err)
	}
	return &Recorder{dir: dir, files: make(map[string]*os.File)}, nil
}

// Write 追加一段 PCM。kind 只能是 in 或 out。
func (r *Recorder) Write(sessionID, turnID, kind string, pcm []byte) error {
	if len(pcm) == 0 {
		return nil
	}
	if kind != "in" && kind != "out" {
		return fmt.Errorf("rec: kind 必须是 in 或 out，当前 %q", kind)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("rec: recorder 已关闭")
	}

	key := safe(sessionID) + "/" + safe(turnID) + "_" + kind
	f, ok := r.files[key]
	if !ok {
		path := r.Path(sessionID, turnID, kind)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("rec: create dir: %w", err)
		}
		var err error
		f, err = os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return fmt.Errorf("rec: open %s: %w", path, err)
		}
		r.files[key] = f
	}
	if _, err := f.Write(pcm); err != nil {
		return fmt.Errorf("rec: write %s: %w", key, err)
	}
	return nil
}

// Path 返回某段录音的路径（用于测试与排障）。
func (r *Recorder) Path(sessionID, turnID, kind string) string {
	return filepath.Join(r.dir, safe(sessionID), safe(turnID)+"_"+kind+".pcm")
}

// Close 关闭所有文件，幂等。
func (r *Recorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	var first error
	for _, f := range r.files {
		if err := f.Close(); err != nil && first == nil {
			first = err
		}
	}
	r.files = make(map[string]*os.File)
	return first
}

// safe 把任意 ID 收敛为安全的路径片段，避免目录穿越。
func safe(s string) string {
	if s == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			b.WriteRune(c)
		case c == '-', c == '_', c == '.':
			b.WriteRune(c)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}
