package middleware

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStandardImagesOnly(t *testing.T) {
	key := allowlistAPIKey(true, "gpt-image-2")
	key.Group.Platform = "openai"
	key.Group.ModelAllowlist.StandardImagesOnly = true
	r, _ := newGroupModelAllowlistTestRouter(key, "/v1")
	accept := func(c *gin.Context) { c.Status(http.StatusOK) }
	for _, path := range []string{"/images/generations", "/v1/images/generations", "/v1/images/edits/async", "/v1/images/batches"} {
		r.POST(path, accept)
	}
	r.GET("/v1/responses", accept)
	r.GET("/v1/images/tasks/:task_id", accept)
	for _, path := range []string{"/images/generations", "/v1/images/generations", "/v1/images/edits", "/v1/images/edits/async"} {
		for _, body := range []string{
			`{"quality":" HIGH "}`, `{"quality":"medium","QUALITY":"xhigh"}`, `{"qual\u0069ty":"max"}`,
			`{"complexity":"xHigh"}`, `{"quality":123}`, `{"reasoning_effort":"high"}`, `{"reasoning":{"effort":"high"}}`,
		} {
			require.Equal(t, 400, doJSON(t, r, "POST", path, body).Code, path+" "+body)
		}
		for _, body := range []string{`{"model":"gpt-image-2","prompt":"high tide"}`, `{"quality":"medium","complexity":"low"}`} {
			require.Equal(t, 200, doJSON(t, r, "POST", path, body).Code)
		}
		require.Equal(t, 404, doJSON(t, r, "POST", path, `{"model":"different"}`).Code)
		require.Equal(t, 404, doJSON(t, r, "POST", path, `{"model":"gpt-image-2-high"}`).Code)
	}
	for _, path := range []string{"/v1/images/batches", "/v1/responses", "/v1/chat/completions", "/v1/messages"} {
		require.Equal(t, 400, doJSON(t, r, "POST", path, `{}`).Code)
	}
	require.Equal(t, 400, doJSON(t, r, "GET", "/v1/responses", "").Code)
	require.Equal(t, 200, doJSON(t, r, "GET", "/v1/images/tasks/demo", "").Code)
	require.Equal(t, 200, doJSON(t, r, "GET", "/v1/models/gpt-image-2", "").Code)
	key.Group.ModelAllowlist.StandardImagesOnly = false
	require.Equal(t, 200, doJSON(t, r, "POST", "/v1/images/generations", `{"quality":"high"}`).Code)
}

func TestStandardImagesOnlyMultipart(t *testing.T) {
	key := allowlistAPIKey(true, "gpt-image-2")
	key.Group.ModelAllowlist.StandardImagesOnly = true
	r, _ := newGroupModelAllowlistTestRouter(key, "/v1")
	for _, test := range []struct {
		field, value string
		status       int
	}{
		{"quality", "medium", 200}, {"QUALITY", "high", 400}, {"complexity", " MAX ", 400}, {"quality", "xhigh", 400},
	} {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		require.NoError(t, w.WriteField("model", "gpt-image-2"))
		_, err := w.CreateFormFile("image", "input.png")
		require.NoError(t, err)
		require.NoError(t, w.WriteField(test.field, test.value))
		require.NoError(t, w.WriteField("complexity", "low"))
		require.NoError(t, w.Close())
		req := httptest.NewRequest("POST", "/v1/images/edits", &b)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		require.Equal(t, test.status, rr.Code)
	}
}
