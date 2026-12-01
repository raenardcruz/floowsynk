package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	db "github.com/raenardcruz/floowsynk/Database"
)

func TestListRagModelsHandler_MethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/rag/models", nil)
	rec := httptest.NewRecorder()

	listRagModelsHandler(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status %d, got %d", http.StatusMethodNotAllowed, rec.Code)
	}
}

func TestListRagModelsHandler_Success(t *testing.T) {
	// Create mock Ollama server
	mockOllama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"models": [
				{
					"name": "gemma4:e2b-mlx",
					"model": "gemma4:e2b-mlx",
					"size": 7476595162,
					"details": { "family": "safetensors", "parameter_size": "7b" },
					"capabilities": ["completion", "vision"]
				},
				{
					"name": "embeddinggemma-2:latest",
					"model": "embeddinggemma-2:latest",
					"size": 1325205612,
					"details": { "family": "safetensors", "parameter_size": "2b" },
					"capabilities": ["embedding"]
				}
			]
		}`))
	}))
	defer mockOllama.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/rag/models?url="+mockOllama.URL, nil)
	rec := httptest.NewRecorder()

	listRagModelsHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d. Body: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var resp struct {
		Success bool `json:"success"`
		Models  []struct {
			Name        string `json:"name"`
			IsEmbedding bool   `json:"isEmbedding"`
			IsChat      bool   `json:"isChat"`
		} `json:"models"`
		BaseURL string `json:"baseUrl"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !resp.Success {
		t.Errorf("expected success: true, got false")
	}

	if len(resp.Models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(resp.Models))
	}

	if resp.Models[0].Name != "gemma4:e2b-mlx" || !resp.Models[0].IsChat || resp.Models[0].IsEmbedding {
		t.Errorf("unexpected model 0: %+v", resp.Models[0])
	}

	if resp.Models[1].Name != "embeddinggemma-2:latest" || !resp.Models[1].IsEmbedding {
		t.Errorf("unexpected model 1: %+v", resp.Models[1])
	}
}

func TestListRagModelsHandler_UnreachableURL(t *testing.T) {
	// Point to an invalid unreachable address
	req := httptest.NewRequest(http.MethodGet, "/api/rag/models?url=http://127.0.0.1:59999", nil)
	rec := httptest.NewRecorder()

	listRagModelsHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200 with success: false on unreachable URL, got %d", rec.Code)
	}

	var resp struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
		Models  []any  `json:"models"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.Success {
		t.Errorf("expected success: false for unreachable URL, got true")
	}
	if len(resp.Models) != 0 {
		t.Errorf("expected 0 models, got %d", len(resp.Models))
	}
}

func TestHandleRagSettings(t *testing.T) {
	origDB := DBCon
	testDB := &db.DatabaseConnection{}
	DBCon = testDB
	defer func() {
		for _, k := range []string{
			db.SettingAntigravityModel,
			db.SettingRagOllamaBaseURL,
			db.SettingRagEmbeddingModel,
			db.SettingRagChatModel,
			db.SettingRagLLMConnectionID,
		} {
			_ = testDB.DeleteSetting(k)
		}
		DBCon = origDB
	}()

	_ = testDB.SetSetting(db.SettingAntigravityModel, "gemini-2.5-pro")

	// GET defaults
	getReq := httptest.NewRequest(http.MethodGet, "/api/settings/rag", nil)
	getRec := httptest.NewRecorder()
	handleRagSettings(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET expected 200, got %d: %s", getRec.Code, getRec.Body.String())
	}

	var getBody struct {
		GeminiModel    string `json:"geminiModel"`
		EmbeddingModel string `json:"embeddingModel"`
		ChatModel      string `json:"chatModel"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getBody); err != nil {
		t.Fatalf("GET decode failed: %v", err)
	}
	if getBody.GeminiModel != "gemini-2.5-pro" {
		t.Errorf("expected geminiModel gemini-2.5-pro, got %q", getBody.GeminiModel)
	}

	// POST update
	payload := `{"ollamaBaseUrl":"http://127.0.0.1:11434","embeddingModel":"nomic-embed-text","chatModel":"gemma4:26b","llmConnectionId":"settings_gemini"}`
	postReq := httptest.NewRequest(http.MethodPost, "/api/settings/rag", bytes.NewBufferString(payload))
	postRec := httptest.NewRecorder()
	handleRagSettings(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST expected 200, got %d: %s", postRec.Code, postRec.Body.String())
	}

	var postBody struct {
		OllamaBaseURL   string `json:"ollamaBaseUrl"`
		ChatModel       string `json:"chatModel"`
		LLMConnectionID string `json:"llmConnectionId"`
	}
	if err := json.Unmarshal(postRec.Body.Bytes(), &postBody); err != nil {
		t.Fatalf("POST decode failed: %v", err)
	}
	if postBody.OllamaBaseURL != "http://127.0.0.1:11434" || postBody.ChatModel != "gemma4:26b" || postBody.LLMConnectionID != "settings_gemini" {
		t.Errorf("unexpected POST response: %+v", postBody)
	}

	// Unsupported method
	delReq := httptest.NewRequest(http.MethodDelete, "/api/settings/rag", nil)
	delRec := httptest.NewRecorder()
	handleRagSettings(delRec, delReq)
	if delRec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE expected 405, got %d", delRec.Code)
	}
}
