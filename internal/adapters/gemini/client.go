package gemini

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	DefaultModel   = "gemini-nano-banana-3"
	DefaultBaseURL = "https://generativelanguage.googleapis.com/v1beta"
	imageSize      = "1K"
	thinkingLevel  = "MINIMAL"
)

type Client struct {
	apiKey  string
	model   string
	baseURL string
	http    *http.Client
}

type Image struct {
	Bytes    []byte
	MIMEType string
}

func NewClient(apiKey, model, baseURL string) *Client {
	if model == "" {
		model = DefaultModel
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		apiKey:  apiKey,
		model:   model,
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *Client) Model() string { return c.model }

type Photo struct {
	Bytes    []byte
	MIMEType string
}

func (c *Client) GenerateNailDesign(ctx context.Context, prompt string, hand Photo, reference *Photo) (*Image, error) {
	if c == nil || c.apiKey == "" {
		return nil, fmt.Errorf("gemini api key missing")
	}
	if hand.MIMEType == "" {
		hand.MIMEType = "image/jpeg"
	}
	parts := []requestPart{
		{Text: nailPrompt(prompt, reference != nil && len(reference.Bytes) > 0)},
		{InlineData: &requestInlineData{MIMEType: hand.MIMEType, Data: base64.StdEncoding.EncodeToString(hand.Bytes)}},
	}
	if reference != nil && len(reference.Bytes) > 0 {
		mime := reference.MIMEType
		if mime == "" {
			mime = "image/jpeg"
		}
		parts = append(parts, requestPart{InlineData: &requestInlineData{MIMEType: mime, Data: base64.StdEncoding.EncodeToString(reference.Bytes)}})
	}
	body, err := json.Marshal(generateRequest{
		Contents: []content{{
			Role:  "user",
			Parts: parts,
		}},
		GenerationConfig: generationConfig{
			ResponseModalities: []string{"IMAGE"},
			ImageConfig:        imageConfig{ImageSize: imageSize},
			ThinkingConfig:     thinkingConfig{ThinkingLevel: thinkingLevel},
		},
	})
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/models/%s:generateContent", c.baseURL, c.model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.apiKey)

	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini request: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	if err != nil {
		return nil, fmt.Errorf("gemini response: %w", err)
	}

	var parsed generateResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("gemini decode: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("gemini: %s", parsed.Error.Message)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("gemini http %d", res.StatusCode)
	}
	if parsed.PromptFeedback != nil && parsed.PromptFeedback.BlockReason != "" {
		return nil, fmt.Errorf("gemini blocked: %s", parsed.PromptFeedback.BlockReason)
	}
	if len(parsed.Candidates) == 0 {
		return nil, fmt.Errorf("gemini returned no candidates")
	}
	for _, p := range parsed.Candidates[0].Content.Parts {
		data, mime := p.imagePayload()
		if p.Thought || data == "" {
			continue
		}
		img, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return nil, fmt.Errorf("gemini image decode: %w", err)
		}
		if mime == "" {
			mime = "image/jpeg"
		}
		return &Image{Bytes: img, MIMEType: mime}, nil
	}
	reason := parsed.Candidates[0].FinishReason
	if reason == "" {
		reason = "no image"
	}
	return nil, fmt.Errorf("gemini returned no image (%s)", reason)
}

func nailPrompt(userPrompt string, hasReference bool) string {
	prompt := "Edit the first attached photo of a person's hands. Keep the same hands, skin, pose, camera angle, and background. Change only the fingernails according to this request: " + strings.TrimSpace(userPrompt) + "."
	if hasReference {
		prompt += " Use the second attached image as the nail-design reference."
	}
	return prompt + " Return a single photorealistic image of those same hands with the new nail design."
}

type generateRequest struct {
	Contents         []content        `json:"contents"`
	GenerationConfig generationConfig `json:"generationConfig"`
}

type content struct {
	Role  string        `json:"role,omitempty"`
	Parts []requestPart `json:"parts"`
}

type requestPart struct {
	Text       string             `json:"text,omitempty"`
	InlineData *requestInlineData `json:"inline_data,omitempty"`
}

type requestInlineData struct {
	MIMEType string `json:"mime_type"`
	Data     string `json:"data"`
}

type responsePart struct {
	Text            string              `json:"text,omitempty"`
	Thought         bool                `json:"thought,omitempty"`
	InlineData      *responseInlineData `json:"inlineData,omitempty"`
	InlineDataSnake *responseInlineData `json:"inline_data,omitempty"`
}

type responseInlineData struct {
	MIMEType      string `json:"mimeType"`
	MIMETypeSnake string `json:"mime_type"`
	Data          string `json:"data"`
}

func (p responsePart) imagePayload() (string, string) {
	blob := p.InlineData
	if blob == nil {
		blob = p.InlineDataSnake
	}
	if blob == nil {
		return "", ""
	}
	mime := blob.MIMEType
	if mime == "" {
		mime = blob.MIMETypeSnake
	}
	return blob.Data, mime
}

type generationConfig struct {
	ResponseModalities []string       `json:"responseModalities"`
	ImageConfig        imageConfig    `json:"imageConfig"`
	ThinkingConfig     thinkingConfig `json:"thinkingConfig"`
}

type imageConfig struct {
	ImageSize string `json:"imageSize"`
}

type thinkingConfig struct {
	ThinkingLevel string `json:"thinkingLevel"`
}

type generateResponse struct {
	Candidates []struct {
		FinishReason string `json:"finishReason"`
		Content      struct {
			Parts []responsePart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Error *struct {
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}
