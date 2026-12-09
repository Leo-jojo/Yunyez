package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func buildWAV(sampleRate uint32, channels, bitDepth uint16, pcm []byte) []byte {
	fmtChunk := make([]byte, 16)
	binary.LittleEndian.PutUint16(fmtChunk[0:2], 1) // PCM
	binary.LittleEndian.PutUint16(fmtChunk[2:4], channels)
	binary.LittleEndian.PutUint32(fmtChunk[4:8], sampleRate)
	byteRate := sampleRate * uint32(channels) * uint32(bitDepth) / 8
	binary.LittleEndian.PutUint32(fmtChunk[8:12], byteRate)
	binary.LittleEndian.PutUint16(fmtChunk[12:14], channels*bitDepth/8)
	binary.LittleEndian.PutUint16(fmtChunk[14:16], bitDepth)

	var body []byte
	body = append(body, []byte("WAVE")...)
	body = append(body, []byte("fmt ")...)
	size := make([]byte, 4)
	binary.LittleEndian.PutUint32(size, uint32(len(fmtChunk)))
	body = append(body, size...)
	body = append(body, fmtChunk...)
	body = append(body, []byte("data")...)
	binary.LittleEndian.PutUint32(size, uint32(len(pcm)))
	body = append(body, size...)
	body = append(body, pcm...)

	out := append([]byte("RIFF"), make([]byte, 4)...)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(body)))
	return append(out, body...)
}

func writeTempWAV(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in.wav")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write wav: %v", err)
	}
	return path
}

func TestReadWAV(t *testing.T) {
	pcm := []byte{1, 2, 3, 4}
	path := writeTempWAV(t, buildWAV(16000, 1, 16, pcm))

	got, err := readWAV(path)
	if err != nil {
		t.Fatalf("readWAV: %v", err)
	}
	if string(got.PCM) != string(pcm) {
		t.Errorf("PCM = %v，want %v", got.PCM, pcm)
	}
	if got.SampleRate != 16000 || got.Channels != 1 || got.BitDepth != 16 {
		t.Errorf("元数据不符合预期：%+v", got)
	}
}

func TestReadWAVRejectsWrongFormat(t *testing.T) {
	path := writeTempWAV(t, buildWAV(44100, 1, 16, []byte{1, 2}))
	if _, err := readWAV(path); err == nil {
		t.Fatal("44.1kHz 应被拒绝")
	}

	path = writeTempWAV(t, buildWAV(16000, 2, 16, []byte{1, 2, 3, 4}))
	if _, err := readWAV(path); err == nil {
		t.Fatal("双声道应被拒绝")
	}
}

func TestReadWAVRejectsNonWAV(t *testing.T) {
	path := writeTempWAV(t, []byte("not a wav"))
	if _, err := readWAV(path); err == nil {
		t.Fatal("非 WAV 应被拒绝")
	}
}
