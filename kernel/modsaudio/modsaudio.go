// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package modsaudio 是 revlis3m mods 的系统声音采集：同时录制 Windows 的每个音频输出设备（WASAPI 环回），
// 使会议录音在通话软件使用非默认输出设备（如耳机）时也能听到对方。Electron 的环回只能听到默认输出设备。
package modsaudio

import (
	"encoding/binary"
	"math"
)

// Chunk 是一个输出设备的一段单声道声音。
type Chunk struct {
	Device  uint8     // 本次采集中该设备的编号
	Rate    uint32    // 采样率（设备混音格式）
	Samples []float32 // 单声道，-1..1
}

// Encode 编码为 WebSocket 二进制消息：设备编号（1 字节）、保留（3 字节）、采样率（uint32 小端），再接 float32 小端样本。
func (c Chunk) Encode() []byte {
	b := make([]byte, 8+4*len(c.Samples))
	b[0] = c.Device
	binary.LittleEndian.PutUint32(b[4:], c.Rate)
	for i, s := range c.Samples {
		binary.LittleEndian.PutUint32(b[8+4*i:], math.Float32bits(s))
	}
	return b
}

// sampleFormat 描述设备混音格式中的一帧。
type sampleFormat struct {
	channels   int
	blockAlign int
	bits       int
	float      bool
	rate       uint32
}

// appendMono 把一段交错的多声道帧混为单声道追加到 out；格式不支持时返回 false。
func appendMono(out []float32, data []byte, frames int, f sampleFormat) ([]float32, bool) {
	bytesPerSample := f.bits / 8
	if f.channels < 1 || bytesPerSample < 2 || f.blockAlign < f.channels*bytesPerSample || len(data) < frames*f.blockAlign {
		return out, false
	}
	if f.float && f.bits != 32 {
		return out, false
	}
	for i := 0; i < frames; i++ {
		frame := data[i*f.blockAlign:]
		var sum float32
		for ch := 0; ch < f.channels; ch++ {
			s := frame[ch*bytesPerSample:]
			switch {
			case f.float:
				sum += math.Float32frombits(binary.LittleEndian.Uint32(s))
			case f.bits == 16:
				sum += float32(int16(binary.LittleEndian.Uint16(s))) / 32768
			case f.bits == 24:
				v := int32(uint32(s[0])<<8|uint32(s[1])<<16|uint32(s[2])<<24) >> 8
				sum += float32(v) / 8388608
			case f.bits == 32:
				sum += float32(int32(binary.LittleEndian.Uint32(s))) / 2147483648
			default:
				return out, false
			}
		}
		out = append(out, sum/float32(f.channels))
	}
	return out, true
}
