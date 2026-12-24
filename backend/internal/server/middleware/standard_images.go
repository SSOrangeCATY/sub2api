package middleware

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Dedicated image groups accept only requests whose quality is checked before
// dispatch. In particular, a Responses tool or a deferred batch has different
// parameter semantics and cannot safely share this flat per-image price.
func allowStandardImageEndpoint(c *gin.Context) bool {
	path := strings.TrimPrefix(c.FullPath(), "/v1/")
	path = strings.TrimPrefix(path, "/")
	switch c.Request.Method {
	case http.MethodGet:
		switch path {
		case "models", "models/:model", "usage", "images/tasks/:task_id":
			return true
		}
	case http.MethodPost:
		switch path {
		case "images/generations", "images/edits", "images/generations/async", "images/edits/async":
			return true
		}
	}
	return false
}

func rejectImageTier(c *gin.Context, message string) {
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
	MarkIngressRejected(c, IngressRejectModelNotAllowed)
	groupModelAllowlistErrorWriter(c)(c, http.StatusBadRequest, message)
	c.Abort()
}

func standardImageField(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "quality", "complexity", "image_quality", "imagequality", "effort", "reasoning_effort", "reasoningeffort", "reasoning", "tools":
		return true
	}
	return false
}

func standardImageValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "low", "medium", "standard", "auto":
		return true
	}
	return false
}

func standardImageParameters(contentType string, body []byte) bool {
	media, params, err := mime.ParseMediaType(contentType)
	if err == nil && media == "multipart/form-data" {
		return standardImageForm(body, params["boundary"])
	}
	// ForEach inspects every occurrence, including case variants and escaped
	// JSON keys. Do not inspect prompt text or decode base64 image payloads.
	obj := gjson.ParseBytes(body)
	if !obj.IsObject() {
		return false
	}
	valid := true
	obj.ForEach(func(key, value gjson.Result) bool {
		if standardImageField(key.String()) {
			valid = value.Type == gjson.String && standardImageValue(value.String())
		}
		return valid
	})
	return valid
}

func standardImageForm(body []byte, boundary string) bool {
	r := multipart.NewReader(bytes.NewReader(body), boundary)
	for {
		p, err := r.NextPart()
		if err == io.EOF {
			return true
		}
		if err != nil {
			return false
		}
		if !standardImageField(p.FormName()) {
			continue
		}
		value, err := io.ReadAll(io.LimitReader(p, 65))
		if err != nil || len(value) > 64 || p.FileName() != "" || !standardImageValue(string(value)) {
			return false
		}
	}
}
