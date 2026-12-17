package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"

	"google.golang.org/genai"

	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

const (
	DefaultPrimaryModel  = "gemini-3.5-flash-lite"
	DefaultFallbackModel = "gemini-3.1-flash-lite"
	maxOutputTokens      = 2048
)

type Client struct {
	apiKey        string
	primaryModel  string
	fallbackModel string

	mu     sync.Mutex
	sdkCli *genai.Client
}

func NewClient(apiKey, primaryModel, fallbackModel string) *Client {
	pm := strings.TrimSpace(primaryModel)
	if pm == "" {
		pm = DefaultPrimaryModel
	}
	fm := strings.TrimSpace(fallbackModel)
	if fm == "" {
		fm = DefaultFallbackModel
	}
	return &Client{
		apiKey:        strings.TrimSpace(apiKey),
		primaryModel:  pm,
		fallbackModel: fm,
	}
}

func (c *Client) PrimaryModel() string {
	return c.primaryModel
}

func (c *Client) getSDKClient(ctx context.Context) (*genai.Client, error) {
	if c.apiKey == "" {
		return nil, errors.New("GEMINI_API_KEY not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sdkCli != nil {
		return c.sdkCli, nil
	}
	cli, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  c.apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, err
	}
	c.sdkCli = cli
	return cli, nil
}

func chatResponseSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"ownProfileRequested": {Type: genai.TypeBoolean, Description: "True solo si quien escribe pide analizar su propia cuenta en vez del perfil visitado, o comparar ambos. Pedir un ejercicio sin solicitar datos personales no cuenta."},
			"practice": {
				Type: genai.TypeObject, Description: "Solo si pide ejercicios concretos. Hereda filtros en continuaciones. Cero indica límite no solicitado.",
				Properties: map[string]*genai.Schema{
					"tags":             {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
					"anyTag":           {Type: genai.TypeBoolean},
					"minRating":        {Type: genai.TypeInteger},
					"maxRating":        {Type: genai.TypeInteger},
					"count":            {Type: genai.TypeInteger},
					"includeResources": {Type: genai.TypeBoolean, Description: "Solo true si el último mensaje pide explícitamente material educativo además del ejercicio."},
				},
				Required: []string{"tags", "anyTag", "minRating", "maxRating", "count", "includeResources"},
			},
			"resources": {Type: genai.TypeArray, Description: "Identificadores del catálogo educativo", Items: &genai.Schema{Type: genai.TypeString}},
			"reply": {
				Type:        genai.TypeString,
				Description: "Respuesta en español usando Markdown limpio y conciso.",
			},
			"suggestions": {
				Type:        genai.TypeArray,
				Description: "Exactamente 3 preguntas u opciones cortas (máximo 55 caracteres cada una) que el usuario puede pulsar para continuar la conversación.",
				Items: &genai.Schema{
					Type: genai.TypeString,
				},
			},
		},
		Required: []string{"reply", "suggestions"},
	}
}

func (c *Client) GenerateChatReply(ctx context.Context, history []domain.ChatMessage, systemInstruction string) (domain.ChatReply, error) {
	cli, err := c.getSDKClient(ctx)
	if err != nil {
		return domain.ChatReply{}, err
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
		MaxOutputTokens:   maxOutputTokens,
		ResponseMIMEType:  "application/json",
		ResponseSchema:    chatResponseSchema(),
	}

	models := []string{c.primaryModel}
	if c.fallbackModel != "" && c.fallbackModel != c.primaryModel {
		models = append(models, c.fallbackModel)
	}

	var lastErr error
	for idx, model := range models {
		resp, callErr := cli.Models.GenerateContent(ctx, model, contents, cfg)
		if callErr == nil && resp != nil {
			raw := strings.TrimSpace(resp.Text())
			if raw != "" {
				return parseStructuredChatResponse(raw), nil
			}
		}
		lastErr = callErr
		if idx < len(models)-1 && callErr != nil {
			slog.Warn("Gemini primary model failed, trying fallback", "primary", model, "fallback", models[idx+1], "error", callErr)
		}
	}

	if lastErr != nil {
		msg := strings.ToLower(lastErr.Error())
		if strings.Contains(msg, "429") || strings.Contains(msg, "quota") || strings.Contains(msg, "resource_exhausted") {
			return domain.ChatReply{
				Reply:       "El servicio de IA alcanzó su límite temporal de peticiones. Por favor intenta nuevamente en unos minutos.",
				Suggestions: []string{},
			}, nil
		}
		return domain.ChatReply{}, lastErr
	}

	return domain.ChatReply{
		Reply:       "Lo siento, no pude generar una respuesta en este momento.",
		Suggestions: []string{},
	}, nil
}

func parseStructuredChatResponse(raw string) domain.ChatReply {
	cleaned := strings.TrimSpace(raw)
	if strings.HasPrefix(cleaned, "```") {
		if firstNL := strings.IndexByte(cleaned, '\n'); firstNL >= 0 {
			cleaned = cleaned[firstNL+1:]
		}
		cleaned = strings.TrimSuffix(strings.TrimSpace(cleaned), "```")
		cleaned = strings.TrimSpace(cleaned)
	}

	var parsed domain.ChatReply
	if err := json.Unmarshal([]byte(cleaned), &parsed); err == nil && (parsed.OwnProfileRequested || strings.TrimSpace(parsed.Reply) != "" || parsed.Practice != nil || len(parsed.Resources) > 0) {
		valid := make([]string, 0, 3)
		for _, s := range parsed.Suggestions {
			s = strings.TrimSpace(s)
			if s != "" && len(valid) < 3 {
				valid = append(valid, s)
			}
		}
		parsed.Reply = strings.TrimSpace(parsed.Reply)
		parsed.Suggestions = valid
		return parsed
	}

	if strings.HasPrefix(cleaned, "{") {
		return domain.ChatReply{Reply: "No pude interpretar la respuesta. ¿Puedes reformular tu pregunta?"}
	}
	return domain.ChatReply{
		Reply:       strings.TrimSpace(raw),
		Suggestions: []string{},
	}
}
