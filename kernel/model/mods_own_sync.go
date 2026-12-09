// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

package model

import "github.com/siyuan-note/siyuan/kernel/conf"

// mods：同步到自己的存储（WebDAV、S3、本地文件夹）不要求登录思源账号或付费，思源官方云端仍按订阅判断。
func canSyncToOwnStorage() bool {
	return true
}

// syncNeedsAccount 判断当前同步服务是否需要登录思源账号，只有思源官方云端需要。
func syncNeedsAccount(provider int) bool {
	return conf.ProviderSiYuan == provider
}
