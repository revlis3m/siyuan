// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

package modsaudio

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestAppendMonoMixesChannels(t *testing.T) {
	data := make([]byte, 8)
	binary.LittleEndian.PutUint16(data[0:], uint16(16384))  // 左 0.5
	binary.LittleEndian.PutUint16(data[2:], uint16(0))      // 右 0
	binary.LittleEndian.PutUint16(data[4:], uint16(0x8000)) // 左 -1
	binary.LittleEndian.PutUint16(data[6:], uint16(0x8000)) // 右 -1
	out, ok := appendMono(nil, data, 2, sampleFormat{channels: 2, blockAlign: 4, bits: 16})
	if !ok || len(out) != 2 || out[0] != 0.25 || out[1] != -1 {
		t.Fatalf("got %v %v", out, ok)
	}
	f := make([]byte, 8)
	binary.LittleEndian.PutUint32(f[0:], math.Float32bits(0.5))
	binary.LittleEndian.PutUint32(f[4:], math.Float32bits(0.25))
	out, ok = appendMono(nil, f, 1, sampleFormat{channels: 2, blockAlign: 8, bits: 32, float: true})
	if !ok || out[0] != 0.375 {
		t.Fatalf("float got %v %v", out, ok)
	}
	if _, ok = appendMono(nil, data, 2, sampleFormat{channels: 2, blockAlign: 4, bits: 8}); ok {
		t.Fatal("8-bit should be refused")
	}
}

func TestChunkEncode(t *testing.T) {
	b := Chunk{Device: 3, Rate: 48000, Samples: []float32{0.5}}.Encode()
	if len(b) != 12 || b[0] != 3 || binary.LittleEndian.Uint32(b[4:]) != 48000 || math.Float32frombits(binary.LittleEndian.Uint32(b[8:])) != 0.5 {
		t.Fatalf("got %v", b)
	}
}
