package handler

import (
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestQQChatCredentialBoundary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("production socket transport uses Linux")
	}
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "qq-chat"), 0700))
	listener, err := net.Listen("unix", filepath.Join(dir, "qq-chat", "admin.sock"))
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Config qqChatOptions `json:"config"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Config.Endpoint != "custom" || input.Config.BaseURL != "https://relay.example/v1" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"endpoint":"custom","base_url":"https://relay.example/v1","request_url":"https://relay.example/v1/chat/completions","enabled":true,"key_configured":true,"api_key":"never-echo","group":"private-group"}`))
	})}
	go func() { _ = server.Serve(listener) }()
	defer func() { _ = server.Close() }()
	h := NewQQWelfareHandler(service.NewQQWelfareService(&welfareHandlerRepo{}, nil, nil))
	router := gin.New()
	router.PUT("/chat", h.Chat)
	for _, tc := range []struct {
		body   string
		status int
	}{{`{"endpoint":"custom","base_url":"https://relay.example/v1","api_key":"never-echo"}`, 200}, {strings.Repeat("x", 20000), 400}} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("PUT", "/chat", strings.NewReader(tc.body)))
		require.Equal(t, tc.status, w.Code)
		require.NotContains(t, w.Body.String(), "never-echo")
		require.NotContains(t, w.Body.String(), "private-group")
		if tc.status == 200 {
			require.Contains(t, w.Body.String(), "https://relay.example/v1/chat/completions")
			require.Contains(t, w.Body.String(), `"key_configured":true`)
		}
	}
}
