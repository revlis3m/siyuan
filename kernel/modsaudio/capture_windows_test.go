// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build windows

package modsaudio

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"
)

// 手动测试：MODSAUDIO_LIVE=1 时录制 5 秒每个输出设备并打印各设备收到的样本数与峰值。
func TestCaptureLive(t *testing.T) {
	if os.Getenv("MODSAUDIO_LIVE") == "" {
		t.Skip("set MODSAUDIO_LIVE=1 on Windows")
	}
	ids, err := renderDevices()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d output devices", len(ids))
	var mu sync.Mutex
	counts, peaks, rates := map[uint8]int{}, map[uint8]float32{}, map[uint8]uint32{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = Capture(ctx, func(c Chunk) {
		mu.Lock()
		defer mu.Unlock()
		counts[c.Device] += len(c.Samples)
		rates[c.Device] = c.Rate
		for _, s := range c.Samples {
			if s < 0 {
				s = -s
			}
			if s > peaks[c.Device] {
				peaks[c.Device] = s
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	for d, n := range counts {
		t.Logf("device %d: %d samples at %d Hz, peak %.3f", d, n, rates[d], peaks[d])
	}
}
