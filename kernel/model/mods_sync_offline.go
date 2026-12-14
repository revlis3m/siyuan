// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

package model

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/siyuan-note/logging"
	"github.com/siyuan-note/siyuan/kernel/conf"
)

// mods：WebDAV 同步存储（会议电脑）关机或不在同一网络时，每台电脑都要能单独使用思源。
// 自动、启动和退出同步先用短时 TCP 连接确认存储在线，连不上就跳过，不等待同步超时；手动同步照常执行并提示错误。
const syncStorageDialTimeout = 3 * time.Second

var (
	dialSyncStorage = func(address string) error {
		connection, err := net.DialTimeout("tcp", address, syncStorageDialTimeout)
		if err != nil {
			return err
		}
		return connection.Close()
	}
	// 自动同步每隔几十秒检查一次，只在在线状态变化时写日志。
	syncStorageOffline atomic.Bool
)

// syncStorageAddress 返回 WebDAV 端点的 host:port；其他同步服务或无法解析的端点返回空字符串。
func syncStorageAddress(s *conf.Sync) string {
	if s == nil || s.Provider != conf.ProviderWebDAV || s.WebDAV == nil {
		return ""
	}
	endpoint, err := url.Parse(strings.TrimSpace(s.WebDAV.Endpoint))
	if err != nil || endpoint.Hostname() == "" {
		return ""
	}
	port := endpoint.Port()
	if port == "" {
		port = "80"
		if strings.EqualFold(endpoint.Scheme, "https") {
			port = "443"
		}
	}
	return net.JoinHostPort(endpoint.Hostname(), port)
}

// syncStorageUnreachable 判断 WebDAV 同步存储是否在限定时间内无法建立 TCP 连接。
func syncStorageUnreachable(s *conf.Sync) bool {
	address := syncStorageAddress(s)
	if address == "" {
		return false
	}
	err := dialSyncStorage(address)
	offline := err != nil
	if syncStorageOffline.Swap(offline) != offline {
		if offline {
			logging.LogWarnf("sync storage [%s] is unreachable, skip automatic sync until it is reachable: %s", address, err)
		} else {
			logging.LogInfof("sync storage [%s] is reachable again", address)
		}
	}
	return offline
}

// exitSyncFailedOffline 判断退出同步失败时同步存储是否已离线。数据都在本机，内核照常退出，下次连上存储时再同步；
// 用户取消或其他错误仍按原流程留在退出确认中。
func exitSyncFailedOffline(ctx context.Context, err error, s *conf.Sync) bool {
	if err == nil || ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return false
	}
	return syncStorageUnreachable(s)
}
