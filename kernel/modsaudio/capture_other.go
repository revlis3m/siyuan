// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package modsaudio

import (
	"context"
	"errors"
)

// Supported 表示本系统能否采集每个输出设备的声音（仅 Windows）。
const Supported = false

// Capture 在 Windows 以外不可用。
func Capture(ctx context.Context, out func(Chunk)) error {
	return errors.New("system audio capture is only available on Windows")
}
