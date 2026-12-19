package gemini

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGenerateNailDesignSendsPlanConfigAndReadsImage(t *testing.T) {
	want := []byte("generated-image")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models/gemini-nano-banana-3:generateContent" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "test-key" {
			t.Errorf("missing api key header")
		}
		raw, _ := io.ReadAll(r.Body)
		var req generateRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		if got := req.GenerationConfig.ImageConfig.ImageSize; got != "1K" {
			t.Errorf("imageSize = %s", got)
		}
		if got := req.GenerationConfig.ThinkingConfig.ThinkingLevel; got != "MINIMAL" {
			t.Errorf("thinkingLevel = %s", got)
		}
		if len(req.GenerationConfig.ResponseModalities) != 1 || req.GenerationConfig.ResponseModalities[0] != "IMAGE" {
			t.Errorf("responseModalities = %#v", req.GenerationConfig.ResponseModalities)
		}
		if strings.Contains(string(raw), "maxOutputTokens") {
			t.Error("maxOutputTokens must be omitted")
		}
		if !strings.Contains(string(raw), `"inline_data"`) {
			t.Error("hand photo must be sent as inline_data")
		}
		if len(req.Contents) != 1 || len(req.Contents[0].Parts) != 2 {
			t.Fatalf("expected text + image parts, got %#v", req.Contents)
		}
		if req.Contents[0].Parts[1].InlineData == nil || req.Contents[0].Parts[1].InlineData.Data == "" {
			t.Fatal("missing hand photo")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{{
				"finishReason": "STOP",
				"content": map[string]any{
					"parts": []map[string]any{
						{"thought": true, "text": "planning"},
						{"inlineData": map[string]string{"mimeType": "image/png", "data": base64.StdEncoding.EncodeToString(want)}},
					},
				},
			}},
		})
	}))
	defer srv.Close()

	client := NewClient("test-key", "", srv.URL)
	img, err := client.GenerateNailDesign(context.Background(), "uñas rojas", Photo{Bytes: []byte("hand-photo"), MIMEType: "image/jpeg"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(img.Bytes) != string(want) || img.MIMEType != "image/png" {
		t.Fatalf("got mime=%s bytes=%q", img.MIMEType, img.Bytes)
	}
}

func TestGenerateNailDesignProviderError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"message": "API key not valid", "status": "UNAUTHENTICATED"},
		})
	}))
	defer srv.Close()

	client := NewClient("bad-key", "", srv.URL)
	_, err := client.GenerateNailDesign(context.Background(), "uñas rojas", Photo{Bytes: []byte("hand-photo"), MIMEType: "image/jpeg"}, nil)
	if err == nil || !strings.Contains(err.Error(), "API key not valid") {
		t.Fatalf("expected provider error, got %v", err)
	}
}
