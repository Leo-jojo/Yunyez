package main

import (
	"encoding/binary"
	"fmt"
	"os"
)

// wavData 是从 WAV 文件解析出的 PCM 与元数据。
type wavData struct {
	PCM        []byte
	SampleRate int
	Channels   int
	BitDepth   int
}

// readWAV 读取 PCM16 WAV；只接受 M1 约定的 16k/16bit/单声道。
func readWAV(path string) (wavData, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return wavData{}, fmt.Errorf("read %s: %w", path, err)
	}
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return wavData{}, fmt.Errorf("%s 不是 WAV 文件", path)
	}

	var (
		format     uint16
		channels   uint16
		sampleRate uint32
		bitDepth   uint16
		pcm        []byte
	)

	pos := 12
	for pos+8 <= len(raw) {
		id := string(raw[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		if size < 0 || pos+size > len(raw) {
			size = len(raw) - pos
		}
		chunk := raw[pos : pos+size]

		switch id {
		case "fmt ":
			if len(chunk) < 16 {
				return wavData{}, fmt.Errorf("fmt 块过短")
			}
			format = binary.LittleEndian.Uint16(chunk[0:2])
			channels = binary.LittleEndian.Uint16(chunk[2:4])
			sampleRate = binary.LittleEndian.Uint32(chunk[4:8])
			bitDepth = binary.LittleEndian.Uint16(chunk[14:16])
		case "data":
			pcm = chunk
		}

		pos += size
		if size%2 == 1 {
			pos++ // chunk 对齐填充
		}
	}

	if format != 1 {
		return wavData{}, fmt.Errorf("只支持 PCM（format=1），当前 %d", format)
	}
	if channels != 1 || sampleRate != 16000 || bitDepth != 16 {
		return wavData{}, fmt.Errorf("只支持 16kHz/16bit/单声道，当前 %dHz/%dbit/%dch", sampleRate, bitDepth, channels)
	}
	if len(pcm) == 0 {
		return wavData{}, fmt.Errorf("WAV 没有 data 块")
	}
	return wavData{PCM: pcm, SampleRate: int(sampleRate), Channels: int(channels), BitDepth: int(bitDepth)}, nil
}
