package antigravity

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	db "github.com/raenardcruz/floowsynk/Database"
	"github.com/raenardcruz/floowsynk/Server/crypto"
)

func assertValidA2UIPayload(t *testing.T, payload *A2UIPayload) {
	t.Helper()
	if payload == nil {
		t.Fatalf("expected non-nil A2UIPayload")
	}
	if payload.Version == "" {
		t.Fatalf("expected non-empty A2UI version")
	}
	hasSurfaceUpdate := false
	hasDataModel := false
	hasBegin := false
	rootID := ""
	compMap := make(map[string]A2UIComponent)

	for _, msg := range payload.Messages {
		if msg.SurfaceUpdate != nil {
			hasSurfaceUpdate = true
			for _, c := range msg.SurfaceUpdate.Components {
				if c.ID == "" {
					t.Fatalf("found A2UI component with empty ID")
				}
				compMap[c.ID] = c
			}
		}
		if msg.DataModelUpdate != nil {
			hasDataModel = true
		}
		if msg.BeginRendering != nil {
			hasBegin = true
			rootID = msg.BeginRendering.Root
		}
	}
	if !hasSurfaceUpdate || !hasDataModel || !hasBegin {
		t.Fatalf("A2UIPayload missing required messages: surfaceUpdate=%v dataModelUpdate=%v beginRendering=%v", hasSurfaceUpdate, hasDataModel, hasBegin)
	}
	if rootID == "" || compMap[rootID].ID == "" {
		t.Fatalf("A2UI beginRendering root %q not found in componentMap", rootID)
	}

	// Verify no dangling child references
	for _, c := range compMap {
		for _, props := range c.Component {
			pm, ok := props.(map[string]interface{})
			if !ok {
				continue
			}
			if childID, okC := pm["child"].(string); okC && childID != "" {
				if _, exists := compMap[childID]; !exists {
					t.Fatalf("A2UI component %q references missing child %q", c.ID, childID)
				}
			}
			if ch, okCh := pm["children"].(map[string]interface{}); okCh {
				if list, okL := ch["explicitList"].([]string); okL {
					for _, cid := range list {
						if _, exists := compMap[cid]; !exists {
							t.Fatalf("A2UI component %q references missing explicitList child %q", c.ID, cid)
						}
					}
				}
			}
		}
	}
}

func TestAntigravitySettingsAndKeyEncryption(t *testing.T) {
	crypto.SetKey("HGD86teHeCb3Gl7Q")
	dbCon := &db.DatabaseConnection{}
	svc := NewService(dbCon)

	_ = dbCon.DeleteSetting(db.SettingAntigravityAPIKey)

	initial := svc.GetSettings()
	if initial.HasKey {
		t.Fatalf("expected HasKey=false initially, got true")
	}

	bodyBytes, _ := json.Marshal(SettingsPayload{
		APIKey: "AIzaSyTestAntigravitySDKKey12345",
		Model:  "gemini-2.5-pro",
		Mode:   "sdk",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/settings/antigravity", bytes.NewReader(bodyBytes))
	w := httptest.NewRecorder()
	svc.HandleSettings(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var saved SettingsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil {
		t.Fatalf("failed to decode SettingsResponse: %v", err)
	}
	if !saved.HasKey {
		t.Fatalf("expected HasKey=true after saving key")
	}
	if saved.MaskedKey != "AIza••••••••2345" {
		t.Fatalf("unexpected masked key: %s", saved.MaskedKey)
	}
	if saved.Model != "gemini-2.5-pro" {
		t.Fatalf("expected model gemini-2.5-pro, got %s", saved.Model)
	}

	clearBytes, _ := json.Marshal(SettingsPayload{ClearKey: true})
	reqClear := httptest.NewRequest(http.MethodPost, "/api/settings/antigravity", bytes.NewReader(clearBytes))
	wClear := httptest.NewRecorder()
	svc.HandleSettings(wClear, reqClear)
	if wClear.Code != http.StatusOK {
		t.Fatalf("expected status 200 on clear, got %d", wClear.Code)
	}
	afterClear := svc.GetSettings()
	if afterClear.HasKey {
		t.Fatalf("expected HasKey=false after clearing key")
	}
}

func TestAntigravityCreateWorkflowAndEmptyConnectorSetupFlow(t *testing.T) {
	crypto.SetKey("HGD86teHeCb3Gl7Q")
	db.ResetInMemoryConnections()
	dbCon := &db.DatabaseConnection{}
	svc := NewService(dbCon)

	// Require key when none configured
	_, err := svc.ProcessChat(ChatRequest{
		Message: "Create a webhook workflow that checks condition and sends Slack notification",
		Action:  "create",
	})
	if err == nil {
		t.Fatalf("expected error when no API key is configured")
	}

	_, _ = svc.SaveSettings(SettingsPayload{
		APIKey: "agy_test_key_987654321",
		Model:  "gemini-2.5-flash",
		Mode:   "sdk",
	})

	prompt := "Create a webhook workflow that transforms payload with JavaScript code, checks a condition, sends a Slack alert, and returns a webhook response."

	// Step 1: Slack is unconfigured -> should ask user to set up Slack with empty values
	askResp, err := svc.ProcessChat(ChatRequest{
		Message:     prompt,
		Action:      "create",
		Environment: "staging",
	})
	if err != nil {
		t.Fatalf("ProcessChat setup prompt failed: %v", err)
	}
	if askResp.Action != "setup_connectors" {
		t.Fatalf("expected action 'setup_connectors' when Slack is unconfigured, got '%s'", askResp.Action)
	}
	if len(askResp.MissingConnectors) != 1 || askResp.MissingConnectors[0].ConnectorID != "slack" {
		t.Fatalf("expected missing connector 'slack', got %+v", askResp.MissingConnectors)
	}
	assertValidA2UIPayload(t, askResp.A2UI)

	// Step 2: User confirms empty connector setup -> creates placeholder Slack connection & generates bound workflow
	resp, err := svc.ProcessChat(ChatRequest{
		Message:              prompt,
		Action:               "create",
		Environment:          "staging",
		SetupEmptyConnectors: []string{"slack"},
	})
	if err != nil {
		t.Fatalf("ProcessChat create with SetupEmptyConnectors failed: %v", err)
	}
	if resp.Action != "created" {
		t.Fatalf("expected action 'created', got '%s'", resp.Action)
	}
	if len(resp.CreatedConnections) != 1 || resp.CreatedConnections[0].ConnectorID != "slack" {
		t.Fatalf("expected 1 created placeholder connection for slack, got %+v", resp.CreatedConnections)
	}
	if resp.Workflow == nil {
		t.Fatalf("expected synthesized workflow in response")
	}
	if resp.Workflow["type"] != "webhook" {
		t.Fatalf("expected workflow type 'webhook', got '%v'", resp.Workflow["type"])
	}
	assertValidA2UIPayload(t, resp.A2UI)

	nodes := extractMapSlice(resp.Workflow["nodesList"])
	edges := extractMapSlice(resp.Workflow["edgesList"])
	if len(nodes) < 4 {
		t.Fatalf("expected at least 4 nodes in generated workflow, got %d", len(nodes))
	}
	if len(edges) < 3 {
		t.Fatalf("expected at least 3 edges in generated workflow, got %d", len(edges))
	}
	if strVal(nodes[0], "id") != "0" {
		t.Fatalf("expected start node id='0', got '%s'", strVal(nodes[0], "id"))
	}

	// Verify Slack connector node is bound to the created connection UUID with valid action & payload
	foundSlackNode := false
	for _, n := range nodes {
		if strVal(n, "nodetype") == "connector" {
			foundSlackNode = true
			data := n["data"].(map[string]interface{})
			if strVal(data, "listvar") != resp.CreatedConnections[0].ID {
				t.Fatalf("expected connector node listvar=%q, got %q", resp.CreatedConnections[0].ID, strVal(data, "listvar"))
			}
			if strVal(data, "type") != "post_message" {
				t.Fatalf("expected Slack connector action 'post_message', got %q", strVal(data, "type"))
			}
			var payloadObj map[string]interface{}
			if err := json.Unmarshal([]byte(strVal(data, "payload")), &payloadObj); err != nil {
				t.Fatalf("expected valid JSON payload on Slack connector node, got %q: %v", strVal(data, "payload"), err)
			}
			if payloadObj["channel"] == nil || payloadObj["message"] == nil {
				t.Fatalf("expected Slack payload to include 'channel' and 'message', got %+v", payloadObj)
			}
		}
	}
	if !foundSlackNode {
		t.Fatalf("expected a 'connector' node in the generated workflow")
	}
}

func TestDeclinedConnectorFallsBackToApiNode(t *testing.T) {
	crypto.SetKey("HGD86teHeCb3Gl7Q")
	db.ResetInMemoryConnections()
	dbCon := &db.DatabaseConnection{}
	svc := NewService(dbCon)
	_, _ = svc.SaveSettings(SettingsPayload{
		APIKey: "agy_test_key_987654321",
		Model:  "gemini-2.5-flash",
		Mode:   "sdk",
	})

	resp, err := svc.ProcessChat(ChatRequest{
		Message:            "Create a webhook workflow that sends a Slack notification and returns a response.",
		Action:             "create",
		Environment:        "staging",
		DeclinedConnectors: []string{"slack"},
	})
	if err != nil {
		t.Fatalf("ProcessChat failed: %v", err)
	}
	if resp.Action != "created" {
		t.Fatalf("expected action 'created' when connector declined, got %q", resp.Action)
	}
	nodes := extractMapSlice(resp.Workflow["nodesList"])
	hasAPI := false
	for _, n := range nodes {
		nt := strVal(n, "nodetype")
		if nt == "connector" {
			t.Fatalf("did not expect connector node when Slack was declined")
		}
		if nt == "api" {
			hasAPI = true
		}
	}
	if !hasAPI {
		t.Fatalf("expected fallback 'api' node when Slack connector was declined")
	}
}

func TestAntigravityFixBrokenWorkflow(t *testing.T) {
	crypto.SetKey("HGD86teHeCb3Gl7Q")
	dbCon := &db.DatabaseConnection{}
	svc := NewService(dbCon)
	_, _ = svc.SaveSettings(SettingsPayload{
		APIKey: "agy_test_key_987654321",
		Model:  "gemini-2.5-flash",
		Mode:   "sdk",
	})

	brokenWorkflow := map[string]interface{}{
		"id":   "wf-broken-1",
		"name": "Broken Order Processor",
		"type": "webhook",
		"nodesList": []map[string]interface{}{
			{
				"id":       "cond-1",
				"nodetype": "condition",
				"label":    "Check Status",
				"data": map[string]interface{}{
					"expression": "{{status}} = 'paid'",
				},
			},
			{
				"id":       "code-1",
				"nodetype": "code",
				"label":    "Process Order",
				"data": map[string]interface{}{
					"value": "while(true) {}",
				},
			},
			{
				"id":       "log-orphan",
				"nodetype": "log",
				"label":    "Orphan Log",
				"data":     map[string]interface{}{},
			},
		},
		"edgesList": []map[string]interface{}{
			{
				"id":           "e1",
				"source":       "cond-1",
				"target":       "code-1",
				"sourceHandle": "output", // invalid for condition node!
				"targetHandle": "input",
			},
		},
	}

	resp, err := svc.ProcessChat(ChatRequest{
		Message:         "Fix all the issues on this workflow",
		Action:          "fix",
		CurrentWorkflow: brokenWorkflow,
		ReplayErrors: []map[string]interface{}{
			{"nodeid": "cond-1", "message": "Condition evaluation error"},
		},
	})
	if err != nil {
		t.Fatalf("ProcessChat fix failed: %v", err)
	}
	if resp.Action != "fixed" {
		t.Fatalf("expected action 'fixed', got '%s'", resp.Action)
	}
	if len(resp.IssuesFound) < 3 {
		t.Fatalf("expected at least 3 diagnosed issues, got %d: %v", len(resp.IssuesFound), resp.IssuesFound)
	}
	if len(resp.Changes) < 3 {
		t.Fatalf("expected at least 3 applied changes, got %d: %v", len(resp.Changes), resp.Changes)
	}
	assertValidA2UIPayload(t, resp.A2UI)

	fixedNodes := extractMapSlice(resp.Workflow["nodesList"])
	fixedEdges := extractMapSlice(resp.Workflow["edgesList"])

	hasStart := false
	for _, n := range fixedNodes {
		if strVal(n, "id") == "0" {
			hasStart = true
		}
		if strVal(n, "id") == "cond-1" {
			data := n["data"].(map[string]interface{})
			wantExpr := `{{.status}} == "paid"`
			if strVal(data, "expression") != wantExpr {
				t.Fatalf("expected condition expression to be fixed to %q, got %q", wantExpr, strVal(data, "expression"))
			}
		}
		if strVal(n, "id") == "code-1" {
			data := n["data"].(map[string]interface{})
			if bytes.Contains([]byte(strVal(data, "value")), []byte("while(true)")) {
				t.Fatalf("expected infinite loop while(true) to be removed from code-1")
			}
		}
	}
	if !hasStart {
		t.Fatalf("expected fixed workflow to contain start node id='0'")
	}
	if len(fixedEdges) < 2 {
		t.Fatalf("expected orphan nodes to be connected in fixedEdges, got %d edges", len(fixedEdges))
	}
}

func TestNodeRulesValidationAndAutoRepair(t *testing.T) {
	raw := map[string]interface{}{
		"id":   "wf-rules-test",
		"name": "Rule Validator Test",
		"type": "webhook",
		"nodesList": []map[string]interface{}{
			{"id": "0", "nodetype": "webhook"},
			{
				"id":       "n1",
				"nodetype": "setVariable",
				"label":    "Dynamic Greeting",
				"data":     map[string]interface{}{"name": "greeting", "value": "Hi {{input}}"},
			},
			{
				"id":       "n2",
				"nodetype": "condition",
				"label":    "Check Tier",
				"data":     map[string]interface{}{"expression": "\"{{tier}}\" === 'pro'"},
			},
			{
				"id":       "n3",
				"nodetype": "map",
				"label":    "Format Items",
				"data":     map[string]interface{}{"listvariable": "{{.items}}", "template": "{{.current}}", "variable": "out_items"},
			},
			{
				"id":       "n4",
				"nodetype": "api",
				"label":    "GET Items",
				"data":     map[string]interface{}{"url": "https://example.com/items", "method": "GET", "payload": "{\"unused\":1}", "variable": "items_res"},
			},
		},
		"edgesList": []map[string]interface{}{
			{"id": "e1", "source": "0", "target": "n1", "sourceHandle": "output", "targetHandle": "input"},
			{"id": "e2", "source": "n1", "target": "n2", "sourceHandle": "output", "targetHandle": "input"},
			{"id": "e3", "source": "n2", "target": "n3", "sourceHandle": "True", "targetHandle": "input"},
			{"id": "e4", "source": "n2", "target": "n4", "sourceHandle": "False", "targetHandle": "input"},
		},
	}

	norm := NormalizeWorkflow(raw, "wf-rules-test", true)
	repaired, fixes, remainingErrors, _ := ValidateAndRepairWorkflowRules(norm, nil, nil, "staging")
	LayoutWorkflowGraph(repaired)

	if len(remainingErrors) > 0 {
		t.Fatalf("expected 0 remaining errors after auto-repair, got: %v", remainingErrors)
	}
	if len(fixes) < 4 {
		t.Fatalf("expected at least 4 auto-fixes, got %d: %v", len(fixes), fixes)
	}
	if repaired["environment"] != 1 {
		t.Fatalf("expected staging environment=1, got %v", repaired["environment"])
	}

	nodes := extractMapSlice(repaired["nodesList"])
	seenCoords := make(map[string]bool)
	for _, n := range nodes {
		id := strVal(n, "id")
		data := n["data"].(map[string]interface{})
		pos := n["position"].(map[string]interface{})
		coordKey := strings.TrimSpace(
			func() string {
				b, _ := json.Marshal(pos)
				return string(b)
			}(),
		)
		if seenCoords[coordKey] {
			t.Fatalf("overlapping node position detected at %s", coordKey)
		}
		seenCoords[coordKey] = true

		switch id {
		case "n1":
			if strVal(n, "nodetype") != "text" {
				t.Fatalf("expected setVariable with template to convert to 'text', got %q", strVal(n, "nodetype"))
			}
			if strVal(data, "message") != "Hi {{.input}}" {
				t.Fatalf("expected text message 'Hi {{.input}}', got %q", strVal(data, "message"))
			}
		case "n2":
			want := `"{{.tier}}" == "pro"`
			if strVal(data, "expression") != want {
				t.Fatalf("expected condition expression %q, got %q", want, strVal(data, "expression"))
			}
		case "n3":
			if strVal(data, "listvariable") != "items" {
				t.Fatalf("expected bare listvariable 'items', got %q", strVal(data, "listvariable"))
			}
			if strVal(data, "template") != "{{.value}}" {
				t.Fatalf("expected map template '{{.value}}', got %q", strVal(data, "template"))
			}
		case "n4":
			if strVal(data, "payload") != "" {
				t.Fatalf("expected GET api payload to be empty, got %q", strVal(data, "payload"))
			}
		}
	}
}

func TestHandleChatStreamSSE(t *testing.T) {
	crypto.SetKey("HGD86teHeCb3Gl7Q")
	db.ResetInMemoryConnections()
	dbCon := &db.DatabaseConnection{}
	svc := NewService(dbCon)
	_, _ = svc.SaveSettings(SettingsPayload{
		APIKey: "agy_test_key_987654321",
		Model:  "gemini-2.5-flash",
		Mode:   "sdk",
	})

	reqBody, _ := json.Marshal(ChatRequest{
		Message:     "Create a scheduled workflow that transforms data with JavaScript code and logs output.",
		Action:      "create",
		Environment: "staging",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/antigravity/chat/stream", bytes.NewReader(reqBody))
	w := httptest.NewRecorder()
	svc.HandleChatStream(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream Content-Type, got %q", ct)
	}
	body := w.Body.String()
	if !strings.Contains(body, "event: progress") {
		t.Fatalf("expected SSE stream to contain 'event: progress', got:\n%s", body)
	}
	if !strings.Contains(body, "event: result") {
		t.Fatalf("expected SSE stream to contain 'event: result', got:\n%s", body)
	}
}

func TestAntigravityGeminiModelsManagement(t *testing.T) {
	dbCon := &db.DatabaseConnection{}
	svc := NewService(dbCon)
	_ = dbCon.DeleteSetting(db.SettingAntigravityGeminiModels)

	initial := svc.GetSettings()
	if len(initial.GeminiModels) != 5 {
		t.Fatalf("expected 5 default Gemini models, got %d", len(initial.GeminiModels))
	}

	customModels := []GeminiModel{
		{ID: "gemini-3.0-flash", Name: "Gemini 3.0 Flash"},
		{ID: "gemini-2.5-pro", Name: "Gemini 2.5 Pro Custom"},
		{ID: "gemini-3.0-flash", Name: "Duplicate should be ignored"},
		{ID: "  ", Name: "Empty ID should be ignored"},
	}

	updated, err := svc.SaveSettings(SettingsPayload{
		GeminiModels: &customModels,
		Model:        "gemini-3.0-flash",
	})
	if err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	if len(updated.GeminiModels) != 2 {
		t.Fatalf("expected 2 sanitized Gemini models, got %d", len(updated.GeminiModels))
	}
	if updated.GeminiModels[0].ID != "gemini-3.0-flash" || updated.GeminiModels[1].Name != "Gemini 2.5 Pro Custom" {
		t.Fatalf("unexpected saved GeminiModels: %+v", updated.GeminiModels)
	}
	if updated.Model != "gemini-3.0-flash" {
		t.Fatalf("expected selected model gemini-3.0-flash, got %s", updated.Model)
	}
}

func TestNormalizeTemplateVariables(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		changed bool
	}{
		{"{{n}}", "{{.n}}", true},
		{"Hello {{ n }}!", "Hello {{ .n }}!", true},
		{"{{.n}}", "{{.n}}", false},
		{"{{user.name}}", "{{.user.name}}", true},
		{"{{.user.name}}", "{{.user.name}}", false},
		{"{{toJSON items}}", "{{toJSON .items}}", true},
		{"{{toJSON .items}}", "{{toJSON .items}}", false},
		{"{{if eq status \"paid\"}}ok{{end}}", "{{if eq .status \"paid\"}}ok{{end}}", true},
		{"{{$x := .n}}{{$x}}", "{{$x := .n}}{{$x}}", false},
		{"{{- n -}}", "{{- .n -}}", true},
		{"{{.n | toJSON}}", "{{.n | toJSON}}", false},
	}

	for _, tc := range cases {
		got, changed := normalizeTemplateVariables(tc.in)
		if got != tc.want || changed != tc.changed {
			t.Fatalf("normalizeTemplateVariables(%q) = (%q, %v), want (%q, %v)", tc.in, got, changed, tc.want, tc.changed)
		}
	}
}

func TestNormalizeWorkflowPrefixesTemplateVariables(t *testing.T) {
	raw := map[string]interface{}{
		"name": "Var Dot Test",
		"type": "default",
		"nodesList": []map[string]interface{}{
			{
				"id":       "0",
				"nodetype": "defaultnode",
			},
			{
				"id":       "node-1",
				"nodetype": "math",
				"data": map[string]interface{}{
					"expression": "{{n}} + 1",
					"variable":   "next_n",
				},
			},
			{
				"id":       "node-2",
				"nodetype": "text",
				"data": map[string]interface{}{
					"message":  "Value: {{next_n}} and {{.existing}}",
					"variable": "msg",
				},
			},
			{
				"id":       "node-3",
				"nodetype": "code",
				"data": map[string]interface{}{
					"value":    "return { raw: '{{n}}' };",
					"variable": "code_out",
				},
			},
		},
	}

	norm := NormalizeWorkflow(raw, "", true)
	nodes := extractMapSlice(norm["nodesList"])
	for _, n := range nodes {
		id := strVal(n, "id")
		data := n["data"].(map[string]interface{})
		switch id {
		case "node-1":
			if got := strVal(data, "expression"); got != "{{.n}} + 1" {
				t.Fatalf("math expression = %q, want %q", got, "{{.n}} + 1")
			}
		case "node-2":
			if got := strVal(data, "message"); got != "Value: {{.next_n}} and {{.existing}}" {
				t.Fatalf("text message = %q, want %q", got, "Value: {{.next_n}} and {{.existing}}")
			}
		case "node-3":
			if got := strVal(data, "value"); got != "return { raw: '{{n}}' };" {
				t.Fatalf("code value should not be altered, got %q", got)
			}
		}
	}
}
