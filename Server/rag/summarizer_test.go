package rag

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	DB "github.com/raenardcruz/floowsynk/Database"
)

func TestGenerateGeminiContent(t *testing.T) {
	// Mock Gemini generateContent endpoint
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKey := r.Header.Get("x-goog-api-key")
		if apiKey != "test-gemini-key" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"message":"API key not valid"}}`))
			return
		}

		var req struct {
			Contents []struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"contents"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"candidates": []map[string]interface{}{
				{
					"content": map[string]interface{}{
						"parts": []map[string]interface{}{
							{"text": "Summary from Gemini based on retrieved context."},
						},
					},
				},
			},
		})
	}))
	defer server.Close()

	t.Run("valid mock call", func(t *testing.T) {
		// Test standard payload serialization & response parsing logic
		type Part struct {
			Text string `json:"text"`
		}
		type Content struct {
			Parts []Part `json:"parts"`
		}
		type RequestBody struct {
			Contents []Content `json:"contents"`
		}

		payload := RequestBody{
			Contents: []Content{
				{Parts: []Part{{Text: "Summarize this context"}}},
			},
		}
		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal failed: %v", err)
		}

		req, _ := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(string(bodyBytes)))
		req.Header.Set("x-goog-api-key", "test-gemini-key")
		client := &http.Client{}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()

		var res struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if len(res.Candidates) == 0 || res.Candidates[0].Content.Parts[0].Text != "Summary from Gemini based on retrieved context." {
			t.Errorf("unexpected gemini answer: %v", res)
		}
	})

	t.Run("missing api key", func(t *testing.T) {
		_, err := GenerateGeminiContent("", "gemini-1.5-flash", "system prompt", "user query")
		if err == nil {
			t.Errorf("expected error when API key is missing")
		}
	})
}

func TestSummarizeWithConnectionFallback(t *testing.T) {
	// Mock Ollama chat server for default fallback
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/chat" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"model": "gemma4",
				"message": map[string]interface{}{
					"role":    "assistant",
					"content": "Default Ollama RAG summary",
				},
				"done": true,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	ans, err := SummarizeWithConnection(nil, "staging", "", server.URL, "gemma4", "sys", "query")
	if err != nil {
		t.Fatalf("unexpected error from default Ollama: %v", err)
	}
	if ans != "Default Ollama RAG summary" {
		t.Errorf("unexpected answer: %s", ans)
	}
}

func cleanupSettingsKeys(db *DB.DatabaseConnection) {
	keys := []string{
		DB.SettingAntigravityAPIKey,
		DB.SettingAntigravityModel,
		DB.SettingAntigravityGeminiModels,
		DB.SettingRagOllamaBaseURL,
		DB.SettingRagEmbeddingModel,
		DB.SettingRagChatModel,
		DB.SettingRagLLMConnectionID,
	}
	for _, k := range keys {
		_ = db.DeleteSetting(k)
	}
}

func TestResolveSelectedGeminiModel(t *testing.T) {
	db := &DB.DatabaseConnection{}
	cleanupSettingsKeys(db)
	defer cleanupSettingsKeys(db)

	if got := ResolveSelectedGeminiModel(db); got != DefaultGeminiModel {
		t.Fatalf("expected default %q, got %q", DefaultGeminiModel, got)
	}

	_ = db.SetSetting(DB.SettingAntigravityModel, "gemini-2.5-pro")
	if got := ResolveSelectedGeminiModel(db); got != "gemini-2.5-pro" {
		t.Fatalf("expected selected gemini-2.5-pro, got %q", got)
	}

	// Custom model listed in SettingAntigravityGeminiModels without "gemini" substring
	customList, _ := json.Marshal([]map[string]string{
		{"id": "custom-eval-v1", "name": "Custom Eval"},
	})
	_ = db.SetSetting(DB.SettingAntigravityGeminiModels, string(customList))
	_ = db.SetSetting(DB.SettingAntigravityModel, "custom-eval-v1")
	if got := ResolveSelectedGeminiModel(db); got != "custom-eval-v1" {
		t.Fatalf("expected custom-eval-v1, got %q", got)
	}

	// Local model selected in Antigravity should fall back to first configured Gemini model
	_ = db.SetSetting(DB.SettingAntigravityModel, "gemma4:26b")
	if got := ResolveSelectedGeminiModel(db); got != "custom-eval-v1" {
		t.Fatalf("expected fallback to first configured Gemini model custom-eval-v1, got %q", got)
	}
}

func TestSummarizeWithConnection_SettingsGeminiUsesSelectedModel(t *testing.T) {
	db := &DB.DatabaseConnection{}
	cleanupSettingsKeys(db)
	defer cleanupSettingsKeys(db)

	var requestedPath string
	var requestedKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath = r.URL.Path
		requestedKey = r.Header.Get("x-goog-api-key")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"candidates": []map[string]interface{}{
				{
					"content": map[string]interface{}{
						"parts": []map[string]interface{}{
							{"text": "Gemini evaluator answer"},
						},
					},
				},
			},
		})
	}))
	defer server.Close()

	origBase := geminiAPIBaseURL
	geminiAPIBaseURL = server.URL
	defer func() { geminiAPIBaseURL = origBase }()

	_ = db.SetSetting(DB.SettingAntigravityAPIKey, "my-secret-gemini-key")
	_ = db.SetSetting(DB.SettingAntigravityModel, "gemini-2.5-pro")

	ans, err := SummarizeWithConnection(db, "staging", SettingsGeminiEvaluatorID, "http://localhost:11434", "gemma4", "sys", "user prompt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ans != "Gemini evaluator answer" {
		t.Fatalf("unexpected answer: %q", ans)
	}
	if requestedPath != "/v1beta/models/gemini-2.5-pro:generateContent" {
		t.Fatalf("expected Gemini model path /v1beta/models/gemini-2.5-pro:generateContent, got %q", requestedPath)
	}
	if requestedKey != "my-secret-gemini-key" {
		t.Fatalf("expected x-goog-api-key header, got %q", requestedKey)
	}
}

func TestRagSettings_SaveAndResolveEffectiveConnection(t *testing.T) {
	db := &DB.DatabaseConnection{}
	cleanupSettingsKeys(db)
	defer cleanupSettingsKeys(db)

	url := "http://127.0.0.1:11434"
	embed := "embeddinggemma-2:latest"
	chat := "gemma4:26b"
	evalID := SettingsGeminiEvaluatorID

	saved, err := SaveRagSettings(db, SaveRagSettingsPayload{
		OllamaBaseURL:   &url,
		EmbeddingModel:  &embed,
		ChatModel:       &chat,
		LLMConnectionID: &evalID,
	})
	if err != nil {
		t.Fatalf("SaveRagSettings failed: %v", err)
	}
	if saved.OllamaBaseURL != url || saved.EmbeddingModel != embed || saved.ChatModel != chat || saved.LLMConnectionID != SettingsGeminiEvaluatorID {
		t.Fatalf("unexpected saved settings: %+v", saved)
	}

	effective := ResolveEffectiveRagConnection(db, DB.RagConnection{
		ID:              "rag-1",
		Name:            "KB",
		OllamaBaseURL:   "http://old-host:11434",
		EmbeddingModel:  "old-embed",
		ChatModel:       "old-chat",
		LLMConnectionID: "",
	})
	if effective.OllamaBaseURL != url || effective.EmbeddingModel != embed || effective.ChatModel != chat || effective.LLMConnectionID != SettingsGeminiEvaluatorID {
		t.Fatalf("unexpected effective connection: %+v", effective)
	}

	// Clearing LLMConnectionID back to "" (Default Ollama) must also propagate
	emptyEval := ""
	saved2, err := SaveRagSettings(db, SaveRagSettingsPayload{
		LLMConnectionID: &emptyEval,
	})
	if err != nil {
		t.Fatalf("SaveRagSettings clear evaluator failed: %v", err)
	}
	if saved2.LLMConnectionID != "" {
		t.Fatalf("expected cleared LLMConnectionID, got %q", saved2.LLMConnectionID)
	}

	effective2 := ResolveEffectiveRagConnection(db, DB.RagConnection{
		ID:              "rag-1",
		LLMConnectionID: "stale-id",
	})
	if effective2.LLMConnectionID != "" {
		t.Fatalf("expected effective LLMConnectionID to be cleared, got %q", effective2.LLMConnectionID)
	}
}
