package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// The local ChatLuna worker owns credentials. Never relay its raw response or errors.
type qqChatOptions struct {
	Endpoint       string  `json:"endpoint"`
	BaseURL        string  `json:"base_url"`
	Enabled        bool    `json:"enabled"`
	DirectCommands bool    `json:"direct_commands"`
	Model          string  `json:"model"`
	Nickname       string  `json:"nickname"`
	Persona        string  `json:"persona"`
	Trigger        string  `json:"trigger"`
	Temperature    float64 `json:"temperature"`
	MaxTokens      int     `json:"max_tokens"`
	Cooldown       int     `json:"cooldown"`
	History        int     `json:"history"`
	Memory         bool    `json:"memory"`
	MemoryDays     int     `json:"memory_days"`
	MemoryLimit    int     `json:"memory_limit"`
	StatusCooldown int     `json:"status_cooldown"`
}

func (h *QQWelfareHandler) Chat(c *gin.Context) {
	if !welfareFullAdmin(c) {
		return
	}
	c.Header("Cache-Control", "no-store")
	var input struct {
		qqChatOptions
		APIKey    string `json:"api_key,omitempty"`
		RemoveKey bool   `json:"remove_key,omitempty"`
		Revision  int64  `json:"revision"`
	}
	if c.Request.Method == http.MethodPut {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
		if err := c.ShouldBindJSON(&input); err != nil {
			response.BadRequest(c, "聊天配置格式错误。")
			return
		}
	}
	group, err := h.svc.ChatGroup(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	payload, err := json.Marshal(map[string]any{"group": group, "config": input})
	if err != nil {
		response.BadRequest(c, "聊天配置格式错误。")
		return
	}
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "/app/data"
	}
	socket := filepath.Join(dir, "qq-chat", "admin.sock")
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{
		DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	req, err := http.NewRequestWithContext(c.Request.Context(), c.Request.Method, "http://localhost/config", bytes.NewReader(payload))
	if err != nil {
		response.InternalError(c, "聊天服务暂不可用。")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		response.InternalError(c, "聊天服务暂不可用。")
		return
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusConflict {
		response.Error(c, 409, "配置已更新，请重新加载。")
		return
	}
	if res.StatusCode != http.StatusOK {
		response.BadRequest(c, "请检查群连接、API 端点、密钥和聊天参数。")
		return
	}
	var output struct {
		qqChatOptions
		RequestURL    string `json:"request_url"`
		KeyConfigured bool   `json:"key_configured"`
		Revision      int64  `json:"revision"`
		Ready         bool   `json:"ready"`
		GroupMatched  bool   `json:"group_matched"`
		ReceivedPlain bool   `json:"received_plain"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&output) != nil {
		response.InternalError(c, "聊天服务暂不可用。")
		return
	}
	response.Success(c, output)
}
