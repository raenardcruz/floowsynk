package rag

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	DB "github.com/raenardcruz/floowsynk/Database"
	"github.com/raenardcruz/floowsynk/Server/crypto"
)

const (
	// SettingsGeminiEvaluatorID routes RAG evaluation/summarization to the Antigravity Gemini model & key from Settings.
	SettingsGeminiEvaluatorID = "settings_gemini"

	DefaultGeminiModel    = "gemini-2.5-flash"
	DefaultEmbeddingModel = "nomic-embed-text"
	DefaultChatModel      = "gemma4"
)

// RagSettings holds the centralized RAG connection & evaluator settings stored in Settings.
type RagSettings struct {
	OllamaBaseURL     string `json:"ollamaBaseUrl"`
	EmbeddingModel    string `json:"embeddingModel"`
	ChatModel         string `json:"chatModel"`
	LLMConnectionID   string `json:"llmConnectionId"`
	GeminiModel       string `json:"geminiModel"`
	HasAntigravityKey bool   `json:"hasAntigravityKey"`
}

// SaveRagSettingsPayload updates centralized RAG settings. Pointer fields allow clearing llmConnectionId back to "".
type SaveRagSettingsPayload struct {
	OllamaBaseURL   *string `json:"ollamaBaseUrl,omitempty"`
	EmbeddingModel  *string `json:"embeddingModel,omitempty"`
	ChatModel       *string `json:"chatModel,omitempty"`
	LLMConnectionID *string `json:"llmConnectionId,omitempty"`
}

type geminiModelItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ResolveSelectedGeminiModel returns the active Gemini model selected in Settings,
// falling back to the first configured Gemini model if the active Antigravity model is a local Ollama model.
func ResolveSelectedGeminiModel(db *DB.DatabaseConnection) string {
	if db == nil {
		return DefaultGeminiModel
	}

	var configuredModels []geminiModelItem
	if rawModels, err := db.GetSetting(DB.SettingAntigravityGeminiModels); err == nil && strings.TrimSpace(rawModels) != "" {
		_ = json.Unmarshal([]byte(rawModels), &configuredModels)
	}

	if selected, err := db.GetSetting(DB.SettingAntigravityModel); err == nil {
		selected = strings.TrimSpace(selected)
		if selected != "" {
			if strings.Contains(strings.ToLower(selected), "gemini") {
				return selected
			}
			for _, m := range configuredModels {
				if strings.TrimSpace(m.ID) == selected {
					return selected
				}
			}
		}
	}

	for _, m := range configuredModels {
		if id := strings.TrimSpace(m.ID); id != "" {
			return id
		}
	}

	return DefaultGeminiModel
}

// ResolveSettingsGeminiAPIKey resolves the Antigravity / Gemini API key configured in Settings or environment.
func ResolveSettingsGeminiAPIKey(db *DB.DatabaseConnection) string {
	if db != nil {
		if enc, err := db.GetSetting(DB.SettingAntigravityAPIKey); err == nil && strings.TrimSpace(enc) != "" {
			if dec, errDec := crypto.Decrypt(enc); errDec == nil && strings.TrimSpace(dec) != "" {
				return strings.TrimSpace(dec)
			}
			return strings.TrimSpace(enc)
		}
	}
	if envKey := strings.TrimSpace(os.Getenv("ANTIGRAVITY_API_KEY")); envKey != "" {
		return envKey
	}
	if envKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); envKey != "" {
		return envKey
	}
	return ""
}

// GetRagSettings reads the centralized RAG defaults along with the active Gemini model from Settings.
func GetRagSettings(db *DB.DatabaseConnection) RagSettings {
	ollamaBaseURL := NormalizeOllamaURL("")
	embeddingModel := DefaultEmbeddingModel
	chatModel := DefaultChatModel
	llmConnectionID := ""

	if db != nil {
		if v, err := db.GetSetting(DB.SettingRagOllamaBaseURL); err == nil && strings.TrimSpace(v) != "" {
			ollamaBaseURL = NormalizeOllamaURL(v)
		}
		if v, err := db.GetSetting(DB.SettingRagEmbeddingModel); err == nil && strings.TrimSpace(v) != "" {
			embeddingModel = strings.TrimSpace(v)
		}
		if v, err := db.GetSetting(DB.SettingRagChatModel); err == nil && strings.TrimSpace(v) != "" {
			chatModel = strings.TrimSpace(v)
		}
		if v, ok := db.GetSettingWithPresence(DB.SettingRagLLMConnectionID); ok {
			llmConnectionID = strings.TrimSpace(v)
		}
	}

	return RagSettings{
		OllamaBaseURL:     ollamaBaseURL,
		EmbeddingModel:    embeddingModel,
		ChatModel:         chatModel,
		LLMConnectionID:   llmConnectionID,
		GeminiModel:       ResolveSelectedGeminiModel(db),
		HasAntigravityKey: ResolveSettingsGeminiAPIKey(db) != "",
	}
}

// SaveRagSettings persists centralized RAG configuration to AppSetting.
func SaveRagSettings(db *DB.DatabaseConnection, payload SaveRagSettingsPayload) (RagSettings, error) {
	if db == nil {
		return RagSettings{}, fmt.Errorf("database connection not initialized")
	}

	if payload.OllamaBaseURL != nil {
		normalized := NormalizeOllamaURL(*payload.OllamaBaseURL)
		if err := db.SetSetting(DB.SettingRagOllamaBaseURL, normalized); err != nil {
			return RagSettings{}, fmt.Errorf("failed to save Ollama base URL: %w", err)
		}
	} else if existing, ok := db.GetSettingWithPresence(DB.SettingRagOllamaBaseURL); !ok || strings.TrimSpace(existing) == "" {
		if err := db.SetSetting(DB.SettingRagOllamaBaseURL, NormalizeOllamaURL("")); err != nil {
			return RagSettings{}, fmt.Errorf("failed to initialize Ollama base URL: %w", err)
		}
	}

	if payload.EmbeddingModel != nil && strings.TrimSpace(*payload.EmbeddingModel) != "" {
		if err := db.SetSetting(DB.SettingRagEmbeddingModel, strings.TrimSpace(*payload.EmbeddingModel)); err != nil {
			return RagSettings{}, fmt.Errorf("failed to save embedding model: %w", err)
		}
	}

	if payload.ChatModel != nil && strings.TrimSpace(*payload.ChatModel) != "" {
		if err := db.SetSetting(DB.SettingRagChatModel, strings.TrimSpace(*payload.ChatModel)); err != nil {
			return RagSettings{}, fmt.Errorf("failed to save chat model: %w", err)
		}
	}

	if payload.LLMConnectionID != nil {
		if err := db.SetSetting(DB.SettingRagLLMConnectionID, strings.TrimSpace(*payload.LLMConnectionID)); err != nil {
			return RagSettings{}, fmt.Errorf("failed to save LLM evaluator connection: %w", err)
		}
	}

	return GetRagSettings(db), nil
}

// ResolveEffectiveRagConnection merges centralized RAG Settings onto a RagConnection record.
// When RAG Settings have been configured, they serve as the centralized source of truth.
func ResolveEffectiveRagConnection(db *DB.DatabaseConnection, ragConn DB.RagConnection) DB.RagConnection {
	if db != nil {
		if savedURL, ok := db.GetSettingWithPresence(DB.SettingRagOllamaBaseURL); ok && strings.TrimSpace(savedURL) != "" {
			ragConn.OllamaBaseURL = NormalizeOllamaURL(savedURL)
			if v, err := db.GetSetting(DB.SettingRagEmbeddingModel); err == nil && strings.TrimSpace(v) != "" {
				ragConn.EmbeddingModel = strings.TrimSpace(v)
			}
			if v, err := db.GetSetting(DB.SettingRagChatModel); err == nil && strings.TrimSpace(v) != "" {
				ragConn.ChatModel = strings.TrimSpace(v)
			}
			if v, okLLM := db.GetSettingWithPresence(DB.SettingRagLLMConnectionID); okLLM {
				ragConn.LLMConnectionID = strings.TrimSpace(v)
			}
		} else {
			if v, err := db.GetSetting(DB.SettingRagEmbeddingModel); err == nil && strings.TrimSpace(v) != "" {
				ragConn.EmbeddingModel = strings.TrimSpace(v)
			}
			if v, err := db.GetSetting(DB.SettingRagChatModel); err == nil && strings.TrimSpace(v) != "" {
				ragConn.ChatModel = strings.TrimSpace(v)
			}
			if v, okLLM := db.GetSettingWithPresence(DB.SettingRagLLMConnectionID); okLLM {
				ragConn.LLMConnectionID = strings.TrimSpace(v)
			}
		}
	}

	ragConn.OllamaBaseURL = NormalizeOllamaURL(ragConn.OllamaBaseURL)
	if strings.TrimSpace(ragConn.EmbeddingModel) == "" {
		ragConn.EmbeddingModel = DefaultEmbeddingModel
	}
	if strings.TrimSpace(ragConn.ChatModel) == "" {
		ragConn.ChatModel = DefaultChatModel
	}

	return ragConn
}
