// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/siyuan-note/logging"
	"github.com/siyuan-note/siyuan/kernel/model"
	"github.com/siyuan-note/siyuan/kernel/modsaudio"
	"github.com/siyuan-note/siyuan/kernel/util"
)

// revlis3m mods：会议录音用的系统声音。/ws/mods/system-audio 以二进制消息推送每个输出设备的声音
// （格式见 modsaudio.Chunk.Encode），客户端关闭连接即停止录制。只接受本机且已认证的管理员请求：
// 远程客户端（包括经反向代理）不能收听这台电脑的声音。
var modsSystemAudioUpgrader = websocket.Upgrader{
	CheckOrigin: util.IsSessionOriginAllowedRequest,
}

func serveModsSystemAudio(ginServer *gin.Engine) {
	ginServer.GET("/ws/mods/system-audio", model.CheckAuth, model.CheckAdminRole, func(c *gin.Context) {
		if !isLocalWebSocketRequest(c.Request) || !isLocalHostHeader(c.Request.Host) {
			c.Status(http.StatusForbidden)
			return
		}
		if !modsaudio.Supported {
			c.Status(http.StatusNotImplemented)
			return
		}
		conn, err := modsSystemAudioUpgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		chunks := make(chan []byte, 256)
		go func() {
			for {
				if _, _, readErr := conn.ReadMessage(); readErr != nil {
					cancel()
					return
				}
			}
		}()
		go func() {
			captureErr := modsaudio.Capture(ctx, func(chunk modsaudio.Chunk) {
				select {
				case chunks <- chunk.Encode():
				default: // 客户端跟不上时丢弃，不阻塞采集
				}
			})
			if captureErr != nil {
				logging.LogWarnf("system audio capture failed: %s", captureErr)
			}
			cancel()
		}()
		logging.LogInfof("system audio capture started")
		for {
			select {
			case <-ctx.Done():
				logging.LogInfof("system audio capture stopped")
				return
			case b := <-chunks:
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if err = conn.WriteMessage(websocket.BinaryMessage, b); err != nil {
					return
				}
			}
		}
	})
}
