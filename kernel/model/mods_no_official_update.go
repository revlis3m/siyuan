// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

package model

// revlis3m mods：官方安装包会把 mods 版本替换为官方版本，因此 mods 构建从不下载或安装它；
// 桌面端改由 mods 自更新（app/electron/startup/modsUpdate.ts）从 GitHub 或会议电脑获取更新。
// 新版本通知仍按原样显示。
func modsSkipOfficialInstallPkg() bool {
	return true
}
