package gemini

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/genai"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

const defaultModel = "gemini-3-flash-preview"

type Client struct {
	apiKey string
}

func NewClient(apiKey string) *Client {
	return &Client{apiKey: strings.TrimSpace(apiKey)}
}

func (c *Client) GenerateContent(ctx context.Context, history []domain.ChatMessage, systemInstruction string) (string, error) {
	if c.apiKey == "" {
		return "", errors.New("GEMINI_API_KEY not configured")
	}

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  c.apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return "", err
	}

	contents := make([]*genai.Content, 0, len(history))
	for _, msg := range history {
		role := genai.Role(genai.RoleUser)
		if msg.Role == "model" {
			role = genai.Role(genai.RoleModel)
		}
		contents = append(contents, genai.NewContentFromText(msg.Message, role))
	}

	temp := float32(0.7)
	cfg := &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText(systemInstruction, genai.RoleUser),
		Temperature:       &temp,
		MaxOutputTokens:   8192,
	}

	resp, err := client.Models.GenerateContent(ctx, defaultModel, contents, cfg)
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "429") || strings.Contains(msg, "quota") {
			return "Lo siento, el servicio de IA está saturado en este momento. Por favor intenta de nuevo en unos minutos.", nil
		}
		return "", err
	}

	if resp != nil {
		if text := strings.TrimSpace(resp.Text()); text != "" {
			return text, nil
		}
	}
	return "Lo siento, no pude generar una respuesta.", nil
}
