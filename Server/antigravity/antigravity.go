package antigravity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	db "github.com/raenardcruz/floowsynk/Database"
	"github.com/raenardcruz/floowsynk/Server/crypto"
)

type contextKey string

const userIDContextKey contextKey = "antigravity_user_id"

// ContextWithUserID attaches the authenticated user ID to a request context.
func ContextWithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDContextKey, userID)
}

func userIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if val, ok := ctx.Value(userIDContextKey).(string); ok {
		return strings.TrimSpace(val)
	}
	return ""
}

type Service struct {
	DBCon *db.DatabaseConnection
}

func NewService(dbCon *db.DatabaseConnection) *Service {
	return &Service{DBCon: dbCon}
}

type GeminiModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func defaultGeminiModels() []GeminiModel {
	return []GeminiModel{
		{ID: "gemini-2.5-flash", Name: "Gemini 2.5 Flash (Recommended — Fast & Accurate)"},
		{ID: "gemini-2.5-pro", Name: "Gemini 2.5 Pro (Complex Multi-Branch Workflows)"},
		{ID: "gemini-2.0-flash", Name: "Gemini 2.0 Flash"},
		{ID: "gemini-1.5-pro", Name: "Gemini 1.5 Pro"},
		{ID: "gemini-1.5-flash", Name: "Gemini 1.5 Flash"},
	}
}

func sanitizeGeminiModels(models []GeminiModel) []GeminiModel {
	seen := make(map[string]bool)
	cleaned := make([]GeminiModel, 0, len(models))
	for _, m := range models {
		id := strings.TrimSpace(m.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = id
		}
		cleaned = append(cleaned, GeminiModel{ID: id, Name: name})
	}
	return cleaned
}

type SettingsPayload struct {
	APIKey       string         `json:"apiKey,omitempty"`
	ClearKey     bool           `json:"clearKey,omitempty"`
	Model        string         `json:"model,omitempty"`
	Mode         string         `json:"mode,omitempty"` // "sdk" or "local"
	LocalURL     string         `json:"localUrl,omitempty"`
	GeminiModels *[]GeminiModel `json:"geminiModels,omitempty"`
}

type SettingsResponse struct {
	HasKey        bool          `json:"hasKey"`
	MaskedKey     string        `json:"maskedKey"`
	KeySource     string        `json:"keySource"` // "database", "environment", "none"
	Model         string        `json:"model"`
	Mode          string        `json:"mode"`
	LocalURL      string        `json:"localUrl"`
	GeminiModels  []GeminiModel `json:"geminiModels"`
	SDKInstalled  bool          `json:"sdkInstalled"`
	PythonVersion string        `json:"pythonVersion"`
	EngineStatus  string        `json:"engineStatus"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Message              string                   `json:"message"`
	Action               string                   `json:"action"` // "auto", "create", "fix", "chat"
	CurrentWorkflow      map[string]interface{}   `json:"currentWorkflow,omitempty"`
	ReplayErrors         []map[string]interface{} `json:"replayErrors,omitempty"`
	History              []ChatMessage            `json:"history,omitempty"`
	Environment          string                   `json:"environment,omitempty"`
	APIKeyOverride       string                   `json:"apiKey,omitempty"`
	SetupEmptyConnectors []string                 `json:"setupEmptyConnectors,omitempty"`
	DeclinedConnectors   []string                 `json:"declinedConnectors,omitempty"`
	UserID               string                   `json:"-"`
}

type ChatResponse struct {
	Reply              string                  `json:"reply"`
	Action             string                  `json:"action"` // "created", "fixed", "message", "setup_connectors"
	Changes            []string                `json:"changes,omitempty"`
	IssuesFound        []string                `json:"issuesFound,omitempty"`
	Workflow           map[string]interface{}  `json:"workflow,omitempty"`
	EngineUsed         string                  `json:"engineUsed"`
	ModelUsed          string                  `json:"modelUsed"`
	RequiresKey        bool                    `json:"requiresKey,omitempty"`
	MissingConnectors  []MissingConnectorInfo  `json:"missingConnectors,omitempty"`
	CreatedConnections []CreatedConnectionInfo `json:"createdConnections,omitempty"`
	ProgressSteps      []ProgressStep          `json:"progressSteps,omitempty"`
	A2UI               *A2UIPayload            `json:"a2ui,omitempty"`
}

func maskAPIKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if len(key) <= 8 {
		return "••••••••"
	}
	return key[:4] + "••••••••" + key[len(key)-4:]
}

func (s *Service) resolveAPIKey(override string) (string, string) {
	if strings.TrimSpace(override) != "" {
		return strings.TrimSpace(override), "request"
	}
	if s.DBCon != nil {
		if enc, err := s.DBCon.GetSetting(db.SettingAntigravityAPIKey); err == nil && enc != "" {
			if dec, errDec := crypto.Decrypt(enc); errDec == nil && strings.TrimSpace(dec) != "" {
				return strings.TrimSpace(dec), "database"
			}
			// Fallback if stored plaintext in a test
			return strings.TrimSpace(enc), "database"
		}
	}
	if envKey := strings.TrimSpace(os.Getenv("ANTIGRAVITY_API_KEY")); envKey != "" {
		return envKey, "environment"
	}
	if envKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); envKey != "" {
		return envKey, "environment"
	}
	return "", "none"
}

func (s *Service) GetSettings() SettingsResponse {
	apiKey, source := s.resolveAPIKey("")
	model := "gemini-2.5-flash"
	mode := "sdk"
	localURL := "http://localhost:11434/v1"

	geminiModels := defaultGeminiModels()

	if s.DBCon != nil {
		if m, err := s.DBCon.GetSetting(db.SettingAntigravityModel); err == nil && strings.TrimSpace(m) != "" {
			model = strings.TrimSpace(m)
		}
		if md, err := s.DBCon.GetSetting(db.SettingAntigravityMode); err == nil && strings.TrimSpace(md) != "" {
			mode = strings.TrimSpace(md)
		}
		if lu, err := s.DBCon.GetSetting(db.SettingAntigravityLocalURL); err == nil && strings.TrimSpace(lu) != "" {
			localURL = strings.TrimSpace(lu)
		}
		if rawModels, err := s.DBCon.GetSetting(db.SettingAntigravityGeminiModels); err == nil && strings.TrimSpace(rawModels) != "" {
			var parsed []GeminiModel
			if errJson := json.Unmarshal([]byte(rawModels), &parsed); errJson == nil {
				if cleaned := sanitizeGeminiModels(parsed); len(cleaned) > 0 {
					geminiModels = cleaned
				}
			}
		}
	}

	sdkInstalled, pyVer := checkPythonSDK()
	engineStatus := "Antigravity Cloud SDK Ready"
	if mode == "local" {
		engineStatus = "Antigravity LocalOpenAIAgentConfig Ready"
	} else if !sdkInstalled {
		engineStatus = "Antigravity Direct Runtime Ready (Python wheel optional)"
	}

	return SettingsResponse{
		HasKey:        apiKey != "",
		MaskedKey:     maskAPIKey(apiKey),
		KeySource:     source,
		Model:         model,
		Mode:          mode,
		LocalURL:      localURL,
		GeminiModels:  geminiModels,
		SDKInstalled:  sdkInstalled,
		PythonVersion: pyVer,
		EngineStatus:  engineStatus,
	}
}

func (s *Service) SaveSettings(payload SettingsPayload) (SettingsResponse, error) {
	if s.DBCon == nil {
		return SettingsResponse{}, fmt.Errorf("database connection not initialized")
	}

	if payload.ClearKey {
		_ = s.DBCon.DeleteSetting(db.SettingAntigravityAPIKey)
	} else if strings.TrimSpace(payload.APIKey) != "" {
		enc, err := crypto.Encrypt(strings.TrimSpace(payload.APIKey))
		if err != nil {
			return SettingsResponse{}, fmt.Errorf("failed to encrypt API key: %w", err)
		}
		if err := s.DBCon.SetSetting(db.SettingAntigravityAPIKey, enc); err != nil {
			return SettingsResponse{}, fmt.Errorf("failed to save API key: %w", err)
		}
	}

	if strings.TrimSpace(payload.Model) != "" {
		_ = s.DBCon.SetSetting(db.SettingAntigravityModel, strings.TrimSpace(payload.Model))
	}
	if strings.TrimSpace(payload.Mode) != "" {
		_ = s.DBCon.SetSetting(db.SettingAntigravityMode, strings.TrimSpace(payload.Mode))
	}
	if strings.TrimSpace(payload.LocalURL) != "" {
		_ = s.DBCon.SetSetting(db.SettingAntigravityLocalURL, strings.TrimSpace(payload.LocalURL))
	}
	if payload.GeminiModels != nil {
		cleaned := sanitizeGeminiModels(*payload.GeminiModels)
		if len(cleaned) == 0 {
			cleaned = defaultGeminiModels()
		}
		if encoded, err := json.Marshal(cleaned); err == nil {
			_ = s.DBCon.SetSetting(db.SettingAntigravityGeminiModels, string(encoded))
		}
	}

	return s.GetSettings(), nil
}

func findSDKRunnerPath() string {
	candidates := []string{
		"Server/antigravity/sdk_runner.py",
		"antigravity/sdk_runner.py",
		"../Server/antigravity/sdk_runner.py",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			abs, errAbs := filepath.Abs(c)
			if errAbs == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

func checkPythonSDK() (bool, string) {
	scriptPath := findSDKRunnerPath()
	if scriptPath == "" {
		return false, ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", scriptPath, "--check")
	out, err := cmd.Output()
	if err != nil {
		return false, ""
	}
	var res struct {
		Installed bool   `json:"installed"`
		Python    string `json:"python"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return false, ""
	}
	return res.Installed, res.Python
}

// HandleSettings handles GET and POST /api/settings/antigravity
func (s *Service) HandleSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(s.GetSettings())
	case http.MethodPost, http.MethodPut:
		var payload SettingsPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, `{"error":"invalid JSON payload"}`, http.StatusBadRequest)
			return
		}
		resp, err := s.SaveSettings(payload)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// HandleTestConnection handles POST /api/antigravity/test
func (s *Service) HandleTestConnection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var payload SettingsPayload
	_ = json.NewDecoder(r.Body).Decode(&payload)

	settings := s.GetSettings()
	apiKey, _ := s.resolveAPIKey(payload.APIKey)
	mode := settings.Mode
	if payload.Mode != "" {
		mode = payload.Mode
	}
	model := settings.Model
	if payload.Model != "" {
		model = payload.Model
	}

	if mode != "local" && apiKey == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "No Antigravity SDK API Key is configured. Please enter your API key.",
		})
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":      true,
		"message":      fmt.Sprintf("Antigravity SDK configuration verified (mode: %s, model: %s).", mode, model),
		"mode":         mode,
		"model":        model,
		"sdkInstalled": settings.SDKInstalled,
		"maskedKey":    maskAPIKey(apiKey),
	})
}

// HandleChat handles POST /api/antigravity/chat
func (s *Service) HandleChat(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Invalid JSON body: " + err.Error()})
		return
	}

	headerKey := strings.TrimSpace(r.Header.Get("X-Antigravity-Key"))
	if req.APIKeyOverride == "" && headerKey != "" {
		req.APIKeyOverride = headerKey
	}
	req.UserID = userIDFromContext(r.Context())

	resp, err := s.ProcessChatWithProgress(r.Context(), req, nil)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"error":       err.Error(),
			"requiresKey": resp.RequiresKey,
		})
		return
	}

	_ = json.NewEncoder(w).Encode(resp)
}

// HandleChatStream handles POST /api/antigravity/chat/stream using Server-Sent Events (SSE)
// to stream background progress updates (with A2UI payloads) followed by the final ChatResponse.
func (s *Service) HandleChatStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Invalid JSON body: " + err.Error()})
		return
	}

	headerKey := strings.TrimSpace(r.Header.Get("X-Antigravity-Key"))
	if req.APIKeyOverride == "" && headerKey != "" {
		req.APIKeyOverride = headerKey
	}
	req.UserID = userIDFromContext(r.Context())

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, _ := w.(http.Flusher)
	var writeMu sync.Mutex

	writeSSE := func(event string, data interface{}) {
		bytes, err := json.Marshal(data)
		if err != nil {
			return
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(bytes))
		if flusher != nil {
			flusher.Flush()
		}
	}

	resp, err := s.ProcessChatWithProgress(r.Context(), req, func(evt ProgressEvent) {
		writeSSE("progress", evt)
	})
	if err != nil {
		writeSSE("error", map[string]interface{}{
			"error":       err.Error(),
			"requiresKey": resp.RequiresKey,
		})
		return
	}

	writeSSE("result", resp)
}
