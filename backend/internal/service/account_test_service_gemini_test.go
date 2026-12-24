//go:build unit

package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/geminicli"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCreateGeminiTestPayload_ImageModel(t *testing.T) {
	t.Parallel()

	payload := createGeminiTestPayload("gemini-2.5-flash-image", "draw a tiny robot")

	var parsed struct {
		Contents []struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"contents"`
		GenerationConfig struct {
			ResponseModalities []string `json:"responseModalities"`
			ImageConfig        struct {
				AspectRatio string `json:"aspectRatio"`
			} `json:"imageConfig"`
		} `json:"generationConfig"`
	}

	require.NoError(t, json.Unmarshal(payload, &parsed))
	require.Len(t, parsed.Contents, 1)
	require.Len(t, parsed.Contents[0].Parts, 1)
	require.Equal(t, "draw a tiny robot", parsed.Contents[0].Parts[0].Text)
	require.Equal(t, []string{"TEXT", "IMAGE"}, parsed.GenerationConfig.ResponseModalities)
	require.Equal(t, "1:1", parsed.GenerationConfig.ImageConfig.AspectRatio)
}

func TestProcessGeminiStream_EmitsImageEvent(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	ctx, recorder := newTestContext()
	svc := &AccountTestService{}

	stream := strings.NewReader("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"},{\"inlineData\":{\"mimeType\":\"image/png\",\"data\":\"QUJD\"}}]}}]}\n\ndata: [DONE]\n\n")

	err := svc.processGeminiStream(ctx, stream, true)
	require.NoError(t, err)

	body := recorder.Body.String()
	require.Contains(t, body, "\"type\":\"content\"")
	require.Contains(t, body, "\"text\":\"ok\"")
	require.Contains(t, body, "\"type\":\"image\"")
	require.Contains(t, body, "\"image_url\":\"data:image/png;base64,QUJD\"")
	require.Contains(t, body, "\"mime_type\":\"image/png\"")
}

func TestGeminiDefaultTestModel(t *testing.T) {
	t.Parallel()

	googleOne := &Account{Platform: PlatformGemini, Type: AccountTypeOAuth, Credentials: map[string]any{"oauth_type": "google_one"}}
	require.Equal(t, geminicli.GoogleOneModels[0].ID, geminiDefaultTestModel(googleOne))
	require.Contains(t, googleOne.GetModelMapping(), geminiDefaultTestModel(googleOne))

	apiKey := &Account{Platform: PlatformGemini, Type: AccountTypeAPIKey}
	require.Equal(t, geminicli.DefaultTestModel, geminiDefaultTestModel(apiKey))
}

func TestNanoBananaImageTestPayload(t *testing.T) {
	payload := string(createGeminiTestPayload("gemini-nano-banana-3", ""))
	require.Contains(t, payload, `"responseModalities":["TEXT","IMAGE"]`)
	require.Contains(t, payload, defaultGeminiImageTestPrompt)
}

func TestProcessGeminiStream_RequiresImageOnlyForImageTests(t *testing.T) {
	const text = `data: {"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}` + "\n"
	for _, input := range []string{"", text, text + "data: [DONE]\n", text + `data: {"candidates":[{"finishReason":"STOP"}]}`} {
		svc := &AccountTestService{}
		ctx, recorder := newTestContext()
		require.Error(t, svc.processGeminiStream(ctx, strings.NewReader(input), true))
		require.Contains(t, recorder.Body.String(), "returned no image")
		require.NotContains(t, recorder.Body.String(), `"success":true`)
		ctx, recorder = newTestContext()
		require.NoError(t, svc.processGeminiStream(ctx, strings.NewReader(input), false))
		require.Contains(t, recorder.Body.String(), `"success":true`)
	}
}
