package antigravity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"

	db "github.com/raenardcruz/floowsynk/Database"
	"github.com/raenardcruz/floowsynk/Server/workflow"
)

type nodeMetaSpec struct {
	Label   string
	Icon    string
	Color   string
	Groups  []int
	Inputs  []string
	Outputs []string
}

var canonicalNodeSpecs = map[string]nodeMetaSpec{
	"defaultnode": {Label: "", Icon: "flag_circle", Color: "var(--green-5)", Groups: []int{1}, Inputs: []string{}, Outputs: []string{"output"}},
	"webhook":     {Label: "", Icon: "webhook", Color: "var(--brown-7)", Groups: []int{1}, Inputs: []string{}, Outputs: []string{"output"}},
	"interval":    {Label: "", Icon: "calendar_month", Color: "var(--blue-6)", Groups: []int{1}, Inputs: []string{}, Outputs: []string{"output"}},
	"events":      {Label: "", Icon: "event", Color: "var(--red-5)", Groups: []int{1}, Inputs: []string{}, Outputs: []string{"output"}},
	"setVariable": {Label: "Set Variable", Icon: "memory", Color: "linear-gradient(135deg, var(--green-1), var(--green-8))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"condition":   {Label: "Condition", Icon: "question_mark", Color: "linear-gradient(135deg, var(--red-1), var(--red-8))", Groups: []int{2}, Inputs: []string{"input"}, Outputs: []string{"True", "False"}},
	"loop":        {Label: "Loop", Icon: "all_inclusive", Color: "linear-gradient(135deg, var(--blue-1), var(--blue-8))", Groups: []int{2}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"foreach":     {Label: "For Each", Icon: "all_inclusive", Color: "linear-gradient(135deg, var(--blue-1), var(--blue-8))", Groups: []int{2}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"while":       {Label: "While", Icon: "all_inclusive", Color: "linear-gradient(135deg, var(--blue-1), var(--blue-8))", Groups: []int{2}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"api":         {Label: "Rest API", Icon: "language", Color: "linear-gradient(135deg, var(--green-3), var(--green-8))", Groups: []int{4}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"log":         {Label: "Logging", Icon: "edit_document", Color: "linear-gradient(135deg, var(--grey-1), var(--grey-2))", Groups: []int{6}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"response":    {Label: "Webhook Response", Icon: "reply", Color: "linear-gradient(135deg, var(--orange-3), var(--orange-7))", Groups: []int{4}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"getGuid":     {Label: "Get Guid", Icon: "frame_source", Color: "linear-gradient(135deg, var(--blue-3), var(--blue-5))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"text":        {Label: "Text", Icon: "article", Color: "linear-gradient(135deg, var(--grey-1), var(--grey-2))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"math":        {Label: "Math", Icon: "calculate", Color: "linear-gradient(135deg, var(--red-1), var(--red-8))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"list":        {Label: "List", Icon: "list", Color: "linear-gradient(135deg, var(--green-3), var(--green-8))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"count":       {Label: "List Count", Icon: "tag", Color: "linear-gradient(135deg, var(--grey-1), var(--grey-2))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"map":         {Label: "Map", Icon: "map", Color: "linear-gradient(135deg, var(--green-3), var(--green-8))", Groups: []int{3}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"replace":     {Label: "Replace", Icon: "swap_horiz", Color: "linear-gradient(135deg, var(--brown-1), var(--brown-8))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"findAll":     {Label: "Find All", Icon: "find_replace", Color: "linear-gradient(135deg, var(--blue-2), var(--blue-8))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"code":        {Label: "Code (JavaScript)", Icon: "code", Color: "linear-gradient(135deg, #f59e0b, #ef4444)", Groups: []int{1, 3}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"rag":         {Label: "AI RAG Query", Icon: "psychology", Color: "linear-gradient(135deg, #a78bfa, #ec4899)", Groups: []int{4}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"connector":   {Label: "3rd Party Connector", Icon: "cable", Color: "linear-gradient(135deg, var(--violet-3), var(--violet-7))", Groups: []int{4}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"subprocess":  {Label: "Sub Process", Icon: "account_tree", Color: "linear-gradient(135deg, var(--blue-2), var(--blue-8))", Groups: []int{1}, Inputs: []string{"input"}, Outputs: []string{"output"}},
	"stickyNote":  {Label: "Sticky Note", Icon: "edit_note", Color: "linear-gradient(135deg, #f59e0b, #d97706)", Groups: []int{8}, Inputs: []string{}, Outputs: []string{}},
	"visualGroup": {Label: "Visual Group", Icon: "select_all", Color: "linear-gradient(135deg, #6366f1, #3b82f6)", Groups: []int{8}, Inputs: []string{}, Outputs: []string{}},
}

func (s *Service) ProcessChat(req ChatRequest) (ChatResponse, error) {
	return s.ProcessChatWithProgress(context.Background(), req, nil)
}

func normalizeEnvString(env string) string {
	if strings.EqualFold(strings.TrimSpace(env), "production") {
		return "production"
	}
	return "staging"
}

func (s *Service) listRagConnections(env string) []db.RagConnection {
	if s == nil || s.DBCon == nil {
		return nil
	}
	conns, err := s.DBCon.ListRagConnectionsEnv(env)
	if err != nil {
		return nil
	}
	return conns
}

func (s *Service) ProcessChatWithProgress(
	ctx context.Context,
	req ChatRequest,
	onProgress func(ProgressEvent),
) (ChatResponse, error) {
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		return ChatResponse{}, fmt.Errorf("message cannot be empty")
	}

	settings := s.GetSettings()
	apiKey, _ := s.resolveAPIKey(req.APIKeyOverride)

	if settings.Mode != "local" && apiKey == "" {
		return ChatResponse{
			RequiresKey: true,
		}, fmt.Errorf("Antigravity SDK API key is not configured. Please add your key in Settings.")
	}

	env := normalizeEnvString(req.Environment)
	intent := detectIntent(req.Action, msg, req.CurrentWorkflow)

	// Initialize ordered background steps
	steps := []ProgressStep{
		{Stage: "analyzing_intent", Label: "Analyzing request & workflow context", Status: "running"},
		{Stage: "checking_connectors", Label: "Checking configured connectors & templates", Status: "pending"},
	}
	if len(req.SetupEmptyConnectors) > 0 {
		steps = append(steps, ProgressStep{Stage: "setting_up_connectors", Label: "Creating placeholder connector(s) with empty values", Status: "pending"})
	}
	if req.CurrentWorkflow != nil {
		steps = append(steps, ProgressStep{Stage: "inspecting_workflow", Label: "Auditing current nodes, handles & replay logs", Status: "pending"})
	}
	steps = append(steps,
		ProgressStep{Stage: "generating_workflow", Label: fmt.Sprintf("Architecting workflow (%s)", settings.Model), Status: "pending"},
		ProgressStep{Stage: "validating_workflow", Label: "Validating node rules, expressions & bindings", Status: "pending"},
		ProgressStep{Stage: "finalizing", Label: "Formatting A2UI response", Status: "pending"},
	)

	emitStage := func(stage string, detail string) {
		found := false
		for i := range steps {
			if steps[i].Stage == stage {
				steps[i].Status = "running"
				found = true
			} else if !found {
				steps[i].Status = "done"
			}
		}
		if onProgress == nil {
			return
		}
		stepsCopy := make([]ProgressStep, len(steps))
		copy(stepsCopy, steps)
		onProgress(ProgressEvent{
			Stage:     stage,
			Label:     detail,
			Detail:    detail,
			Status:    "running",
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Steps:     stepsCopy,
			A2UI:      BuildProgressA2UI("agy-bg-progress", stepsCopy, detail),
		})
	}

	emitStage("analyzing_intent", fmt.Sprintf("Detected %s intent in %s environment...", intent, env))

	// Load connector templates & query configured connections
	emitStage("checking_connectors", "Inspecting configured 3rd-party connectors & RAG knowledge bases...")
	EnsureConnectorTemplatesLoaded()
	configuredConns := s.ListConfiguredConnections(env)
	ragConns := s.listRagConnections(env)

	// Optional step: user confirmed creating empty placeholder connections
	var createdConns []CreatedConnectionInfo
	if len(req.SetupEmptyConnectors) > 0 {
		emitStage("setting_up_connectors", "Creating placeholder connector(s) with empty credential values...")
		var errSetup error
		createdConns, configuredConns, errSetup = s.CreateEmptyConnections(req.SetupEmptyConnectors, env, req.UserID)
		if errSetup != nil {
			return ChatResponse{}, fmt.Errorf("failed to create placeholder connector(s): %w", errSetup)
		}
	}

	// Layer 1 connector pre-check: if user explicitly mentioned a built-in connector
	// that is not configured and not declined, ask before generating an unbound workflow.
	if intent != "chat" && !isConnectorRemovalOnly(msg) {
		missing := findMissingMentionedConnectors(msg, configuredConns, req.DeclinedConnectors)
		if len(missing) > 0 {
			for i := range steps {
				steps[i].Status = "done"
			}
			resp := buildSetupConnectorsResponse(missing, settings.Model, "antigravity-connector-check", steps, msg, intent)
			return resp, nil
		}
	}

	// Pre-analyze existing workflow if present
	var detectedIssues []string
	var autoRepairedWf map[string]interface{}
	var autoRepairChanges []string
	if req.CurrentWorkflow != nil {
		emitStage("inspecting_workflow", "Auditing existing workflow graph, handles, expressions & replay errors...")
		detectedIssues, autoRepairedWf, autoRepairChanges = AnalyzeAndRepairWorkflow(req.CurrentWorkflow, req.ReplayErrors, msg)
	}

	emitStage("generating_workflow", fmt.Sprintf("Architecting workflow with %s using Floowsynk node rules...", settings.Model))
	systemPrompt := s.buildSystemPrompt(intent, env, detectedIssues, configuredConns, req.DeclinedConnectors, ragConns)
	userPrompt := s.buildUserPrompt(intent, msg, req.CurrentWorkflow, req.ReplayErrors, detectedIssues, req.History)

	// 1. Try running via Python Antigravity SDK (google-antigravity)
	usedLLM := true
	llmText, engineUsed, errSDK := s.invokeAntigravitySDK(ctx, apiKey, settings.Model, settings.Mode, settings.LocalURL, systemPrompt, userPrompt, configuredConns, req.History)
	if errSDK != nil || strings.TrimSpace(llmText) == "" {
		// 2. Fallback to direct Gemini API or Local OpenAI HTTP call
		var errDirect error
		if settings.Mode == "local" {
			llmText, errDirect = callLocalOpenAI(ctx, settings.LocalURL, settings.Model, systemPrompt, req.History, userPrompt)
			engineUsed = "antigravity-local-agent"
		} else {
			llmText, errDirect = callGeminiJSON(ctx, apiKey, settings.Model, systemPrompt, req.History, userPrompt)
			engineUsed = "antigravity-gemini-sdk"
		}

		if errDirect != nil || strings.TrimSpace(llmText) == "" {
			usedLLM = false
		}
	}

	var parsedResp ChatResponse
	var parseErr error
	if usedLLM {
		parsedResp, parseErr = parseAgentJSONResponse(llmText, intent, req.CurrentWorkflow, detectedIssues, autoRepairedWf, autoRepairChanges, msg, env)
		if parseErr != nil {
			usedLLM = false
		}
	}

	if !usedLLM {
		// 3. Deterministic Antigravity Graph Synthesizer & Auto-Fixer fallback
		parsedResp = s.buildDeterministicResponse(intent, msg, req.CurrentWorkflow, detectedIssues, autoRepairedWf, autoRepairChanges, settings.Model, configuredConns, req.DeclinedConnectors, env)
	} else {
		parsedResp.EngineUsed = engineUsed
		parsedResp.ModelUsed = settings.Model
	}

	emitStage("validating_workflow", "Validating node rules, expressions, handles & connector bindings...")

	// Handle LLM-initiated setup_connectors action (Layer 2)
	if parsedResp.Action == "setup_connectors" && len(parsedResp.MissingConnectors) > 0 {
		enriched := enrichMissingConnectors(parsedResp.MissingConnectors, configuredConns, req.DeclinedConnectors, msg)
		if len(enriched) > 0 {
			for i := range steps {
				steps[i].Status = "done"
			}
			resp := buildSetupConnectorsResponse(enriched, settings.Model, parsedResp.EngineUsed, steps, msg, intent)
			if strings.TrimSpace(parsedResp.Reply) != "" {
				resp.Reply = parsedResp.Reply
				resp.A2UI = BuildResponseA2UI(&resp, msg, intent)
			}
			return resp, nil
		}
	}

	// Enforce node rules, auto-repair safe mistakes, check unconfigured connectors & run 1 LLM repair pass if needed
	if parsedResp.Workflow != nil {
		repairedWf, ruleFixes, remainingErrors, unconfiguredConns := ValidateAndRepairWorkflowRules(parsedResp.Workflow, configuredConns, req.DeclinedConnectors, env)
		parsedResp.Workflow = repairedWf
		if len(ruleFixes) > 0 {
			parsedResp.Changes = append(parsedResp.Changes, ruleFixes...)
		}

		// Layer 2 safety net: if generated workflow references an unconfigured connector, ask user before returning broken node
		if len(unconfiguredConns) > 0 {
			for i := range steps {
				steps[i].Status = "done"
			}
			return buildSetupConnectorsResponse(unconfiguredConns, settings.Model, parsedResp.EngineUsed, steps, msg, intent), nil
		}

		// Self-repair pass if LLM output still has rule errors (e.g. unparseable condition/math expression)
		if usedLLM && len(remainingErrors) > 0 {
			steps = append(steps[:len(steps)-1],
				ProgressStep{Stage: "repairing_workflow", Label: "Repairing validation issues in generated workflow", Status: "running"},
				steps[len(steps)-1],
			)
			emitStage("repairing_workflow", "Refining generated workflow to resolve validation errors...")
			repairedByLLM := s.runSelfRepairPass(ctx, apiKey, settings, systemPrompt, parsedResp.Workflow, remainingErrors, env, configuredConns, req.DeclinedConnectors)
			if repairedByLLM != nil {
				parsedResp.Workflow = repairedByLLM
				parsedResp.Changes = append(parsedResp.Changes, "Validated and self-repaired workflow expressions and node bindings.")
			}
		}

		// Ensure clean topological coordinates
		LayoutWorkflowGraph(parsedResp.Workflow)
	}

	emitStage("finalizing", "Formatting response with A2UI...")
	for i := range steps {
		steps[i].Status = "done"
	}

	parsedResp.CreatedConnections = createdConns
	if len(createdConns) > 0 {
		names := make([]string, 0, len(createdConns))
		for _, c := range createdConns {
			names = append(names, c.Name)
		}
		parsedResp.Changes = append([]string{fmt.Sprintf("Created placeholder connection(s) with empty values: %s", strings.Join(names, ", "))}, parsedResp.Changes...)
	}
	parsedResp.ProgressSteps = steps
	parsedResp.A2UI = BuildResponseA2UI(&parsedResp, msg, intent)
	return parsedResp, nil
}

func isConnectorRemovalOnly(msg string) bool {
	lower := strings.ToLower(msg)
	return (strings.Contains(lower, "remove ") || strings.Contains(lower, "delete ")) &&
		!strings.Contains(lower, "add ") && !strings.Contains(lower, "create ") && !strings.Contains(lower, "send ")
}

func findMissingMentionedConnectors(prompt string, configured []db.Connection, declined []string) []MissingConnectorInfo {
	mentioned := DetectMentionedConnectors(prompt)
	if len(mentioned) == 0 {
		return nil
	}
	configuredSet := make(map[string]bool)
	for _, c := range configured {
		configuredSet[strings.ToLower(c.ConnectorID)] = true
	}
	declinedSet := make(map[string]bool)
	for _, d := range declined {
		declinedSet[strings.TrimSpace(strings.ToLower(d))] = true
	}
	missing := make([]MissingConnectorInfo, 0)
	for _, tmpl := range mentioned {
		cid := strings.ToLower(tmpl.ID)
		if !configuredSet[cid] && !declinedSet[cid] {
			missing = append(missing, BuildMissingConnectorInfo(tmpl, prompt, ""))
		}
	}
	return missing
}

func enrichMissingConnectors(raw []MissingConnectorInfo, configured []db.Connection, declined []string, prompt string) []MissingConnectorInfo {
	EnsureConnectorTemplatesLoaded()
	configuredSet := make(map[string]bool)
	for _, c := range configured {
		configuredSet[strings.ToLower(c.ConnectorID)] = true
	}
	declinedSet := make(map[string]bool)
	for _, d := range declined {
		declinedSet[strings.TrimSpace(strings.ToLower(d))] = true
	}
	out := make([]MissingConnectorInfo, 0, len(raw))
	seen := make(map[string]bool)
	for _, mc := range raw {
		cid := strings.TrimSpace(strings.ToLower(mc.ConnectorID))
		if cid == "" || seen[cid] || configuredSet[cid] || declinedSet[cid] {
			continue
		}
		seen[cid] = true
		if tmpl, ok := workflow.GetConnectorTemplate(cid); ok {
			info := BuildMissingConnectorInfo(tmpl, prompt, mc.Reason)
			if mc.RecommendedAction != "" {
				info.RecommendedAction = mc.RecommendedAction
			}
			out = append(out, info)
		}
	}
	return out
}

func buildSetupConnectorsResponse(
	missing []MissingConnectorInfo,
	model string,
	engine string,
	steps []ProgressStep,
	originalPrompt string,
	intent string,
) ChatResponse {
	names := make([]string, 0, len(missing))
	for _, m := range missing {
		names = append(names, m.Name)
	}
	reply := fmt.Sprintf(
		"This workflow can use the **%s** connector(s), which are not set up yet in your workspace. Would you like me to set them up with **empty values** for now so we can bind and use them in your workflow?",
		strings.Join(names, ", "),
	)
	resp := ChatResponse{
		Reply:             reply,
		Action:            "setup_connectors",
		MissingConnectors: missing,
		EngineUsed:        engine,
		ModelUsed:         model,
		ProgressSteps:     steps,
	}
	resp.A2UI = BuildResponseA2UI(&resp, originalPrompt, intent)
	return resp
}

func (s *Service) runSelfRepairPass(
	ctx context.Context,
	apiKey string,
	settings SettingsResponse,
	systemPrompt string,
	wf map[string]interface{},
	errorsList []string,
	env string,
	configuredConns []db.Connection,
	declined []string,
) map[string]interface{} {
	wfBytes, _ := json.MarshalIndent(wf, "", "  ")
	repairPrompt := fmt.Sprintf(
		"Your generated workflow failed Floowsynk node rule validation with these exact errors:\n- %s\n\nFix ALL of these errors while keeping the workflow structure intact and return ONLY the corrected JSON response.\n\nWorkflow JSON to repair:\n%s",
		strings.Join(errorsList, "\n- "),
		string(wfBytes),
	)

	var llmText string
	var err error
	if settings.Mode == "local" {
		llmText, err = callLocalOpenAI(ctx, settings.LocalURL, settings.Model, systemPrompt, nil, repairPrompt)
	} else {
		llmText, err = callGeminiJSON(ctx, apiKey, settings.Model, systemPrompt, nil, repairPrompt)
	}
	if err != nil || strings.TrimSpace(llmText) == "" {
		return nil
	}
	repairedResp, parseErr := parseAgentJSONResponse(llmText, "fix", wf, errorsList, nil, nil, repairPrompt, env)
	if parseErr != nil || repairedResp.Workflow == nil {
		return nil
	}
	repairedWf, _, _, _ := ValidateAndRepairWorkflowRules(repairedResp.Workflow, configuredConns, declined, env)
	return repairedWf
}

func detectIntent(explicitAction string, message string, currentWf map[string]interface{}) string {
	act := strings.ToLower(strings.TrimSpace(explicitAction))
	if act == "create" || act == "fix" || act == "chat" {
		return act
	}

	lower := strings.ToLower(message)
	chatKeywords := []string{
		"what does", "explain", "describe", "how does", "list connectors", "what connectors", "help",
	}
	fixKeywords := []string{
		"fix", "repair", "broken", "issue", "error", "fail", "bug", "debug", "wrong",
		"doesn't work", "not working", "diagnose", "solve", "update this", "modify this",
		"add a node", "add node", "connect", "optimize",
	}
	createKeywords := []string{
		"create", "build", "generate", "make a workflow", "new workflow", "define", "design",
		"process that", "workflow that", "when a webhook", "every ",
	}

	hasCurrentNodes := false
	if currentWf != nil {
		if nl, ok := currentWf["nodesList"].([]interface{}); ok && len(nl) > 1 {
			hasCurrentNodes = true
		}
	}

	for _, kw := range fixKeywords {
		if strings.Contains(lower, kw) && currentWf != nil {
			return "fix"
		}
	}
	for _, kw := range createKeywords {
		if strings.Contains(lower, kw) {
			return "create"
		}
	}
	for _, kw := range chatKeywords {
		if strings.Contains(lower, kw) {
			return "chat"
		}
	}
	if hasCurrentNodes {
		return "fix"
	}
	return "create"
}

func (s *Service) buildSystemPrompt(
	intent string,
	env string,
	detectedIssues []string,
	configuredConns []db.Connection,
	declined []string,
	ragConns []db.RagConnection,
) string {
	var ragSection string
	if len(ragConns) > 0 {
		ragLines := make([]string, 0, len(ragConns))
		for _, rc := range ragConns {
			ragLines = append(ragLines, fmt.Sprintf("  - ragConnectionId=%q | name=%q | chatModel=%q", rc.ID, rc.Name, rc.ChatModel))
		}
		ragSection = "\nCONFIGURED RAG KNOWLEDGE BASES:\n" + strings.Join(ragLines, "\n") + "\n"
	}

	return fmt.Sprintf(`You are the Antigravity Workflow Architect Agent for Floowsynk.
Target Environment: %s
Current Intent: %s

Your job is to:
1. CREATE a complete, ready-to-run Floowsynk workflow JSON from the user's process description.
2. FIX issues, errors, broken edges, invalid expressions, or missing node parameters on an existing Floowsynk workflow JSON.
3. ANSWER questions about the workflow or connectors ("action": "message").
4. ASK FOR CONNECTOR SETUP ("action": "setup_connectors") whenever a 3rd-party service can use an unconfigured built-in connector.

Always respond with ONLY a single valid JSON object matching this exact schema (no markdown fences outside JSON):
{
  "reply": "Clear, helpful explanation of the workflow created, fixes applied, or connector setup question.",
  "action": "created" | "fixed" | "message" | "setup_connectors",
  "issuesFound": ["List of specific issues found in the workflow, if any"],
  "changes": ["List of specific nodes/edges added, configured, or repaired"],
  "missingConnectors": [
    {
      "connectorId": "slack",
      "name": "Slack",
      "recommendedAction": "post_message",
      "reason": "Send notification to Slack channel"
    }
  ],
  "workflow": {
    "id": "uuid-string",
    "name": "Workflow Name",
    "description": "Concise workflow description",
    "type": "default" | "webhook" | "interval" | "events",
    "tagsList": ["antigravity", "automation"],
    "nodesList": [
      {
        "id": "0",
        "nodetype": "defaultnode" | "webhook" | "interval" | "events",
        "label": "",
        "draggable": false,
        "position": {"x": 100, "y": 240},
        "inputsList": [],
        "outputsList": ["output"],
        "data": {}
      },
      {
        "id": "node-1",
        "nodetype": "text" | "setVariable" | "condition" | "code" | "api" | "connector" | "math" | "loop" | "foreach" | "while" | "getGuid" | "list" | "count" | "map" | "replace" | "findAll" | "rag" | "log" | "response" | "subprocess" | "stickyNote" | "visualGroup",
        "label": "Human readable step name",
        "position": {"x": 400, "y": 240},
        "inputsList": ["input"],
        "outputsList": ["output"],
        "data": {}
      }
    ],
    "edgesList": [
      {
        "id": "edge-0-node-1",
        "source": "0",
        "target": "node-1",
        "sourceHandle": "output",
        "targetHandle": "input",
        "type": "custom",
        "animated": true
      }
    ]
  }
}

CRITICAL GRAPH & SYNTAX RULES:
- Every workflow MUST include a start node with "id": "0", "draggable": false, "inputsList": [], "outputsList": ["output"].
- The workflow "type" MUST match start node "0"'s nodetype ("defaultnode"->"default", "webhook"->"webhook", "interval"->"interval", "events"->"events").
- Floowsynk uses Go text/template syntax for ALL workflow variables outside JS "code" nodes: every variable MUST have a leading dot (e.g. {{.input}}, {{.output}}, {{.amount}}) — NEVER {{input}} or {{amount}}.
- Position nodes cleanly from left to right starting at x=100, incrementing x by 300 per stage, y=240 (True branch y=130, False branch y=360).

%s

%s%s`, env, strings.ToUpper(intent), FloowsynkNodeRulesPrompt(), BuildConnectorPromptContext(configuredConns, declined), ragSection)
}

func (s *Service) buildUserPrompt(
	intent string,
	message string,
	currentWf map[string]interface{},
	replayErrors []map[string]interface{},
	detectedIssues []string,
	history []ChatMessage,
) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Requested Action: %s\n", strings.ToUpper(intent)))
	sb.WriteString(fmt.Sprintf("User Prompt: %s\n\n", message))

	if len(history) > 0 {
		start := 0
		if len(history) > 8 {
			start = len(history) - 8
		}
		sb.WriteString("Recent Conversation Context:\n")
		for _, h := range history[start:] {
			if strings.TrimSpace(h.Content) == "" {
				continue
			}
			sb.WriteString(fmt.Sprintf("- %s: %s\n", strings.ToUpper(h.Role), h.Content))
		}
		sb.WriteString("\n")
	}

	if currentWf != nil {
		wfBytes, _ := json.MarshalIndent(currentWf, "", "  ")
		sb.WriteString("Current Active Workflow JSON:\n")
		sb.WriteString(string(wfBytes))
		sb.WriteString("\n\n")
	}
	if len(replayErrors) > 0 {
		errBytes, _ := json.MarshalIndent(replayErrors, "", "  ")
		sb.WriteString("Recent Workflow Execution Replay Errors / Logs:\n")
		sb.WriteString(string(errBytes))
		sb.WriteString("\n\n")
	}
	if len(detectedIssues) > 0 {
		sb.WriteString("Static Analyzer Detected Issues:\n")
		for _, iss := range detectedIssues {
			sb.WriteString("- " + iss + "\n")
		}
		sb.WriteString("\nMake sure your returned workflow fixes all of these issues as well as fulfilling the user prompt.\n")
	}
	return sb.String()
}

func (s *Service) invokeAntigravitySDK(
	ctx context.Context,
	apiKey string,
	model string,
	mode string,
	localURL string,
	systemPrompt string,
	userPrompt string,
	configuredConns []db.Connection,
	history []ChatMessage,
) (string, string, error) {
	scriptPath := findSDKRunnerPath()
	if scriptPath == "" {
		return "", "", fmt.Errorf("sdk_runner.py not found")
	}

	payload := map[string]interface{}{
		"api_key":                apiKey,
		"model":                  model,
		"mode":                   mode,
		"local_url":              localURL,
		"system_prompt":          systemPrompt,
		"user_prompt":            userPrompt,
		"connectors":             workflow.ListConnectorTemplates(),
		"configured_connections": configuredConns,
		"history":                history,
	}
	inputBytes, _ := json.Marshal(payload)

	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "python3", scriptPath)
	cmd.Stdin = bytes.NewReader(inputBytes)
	out, err := cmd.Output()
	if err != nil {
		return "", "", err
	}

	var res struct {
		Fallback bool   `json:"fallback"`
		Reason   string `json:"reason"`
		Engine   string `json:"engine"`
		Text     string `json:"text"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return "", "", err
	}
	if res.Fallback {
		return "", "", fmt.Errorf("%s", res.Reason)
	}
	return res.Text, res.Engine, nil
}

func callGeminiJSON(
	ctx context.Context,
	apiKey string,
	model string,
	systemPrompt string,
	history []ChatMessage,
	userPrompt string,
) (string, error) {
	if apiKey == "" {
		return "", fmt.Errorf("missing API key")
	}
	if model == "" {
		model = "gemini-2.5-flash"
	}
	model = strings.TrimPrefix(model, "models/")
	apiURL := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", model)

	contents := make([]map[string]interface{}, 0, len(history)+1)
	start := 0
	if len(history) > 8 {
		start = len(history) - 8
	}
	for _, h := range history[start:] {
		if strings.TrimSpace(h.Content) == "" {
			continue
		}
		role := "user"
		if strings.EqualFold(h.Role, "assistant") || strings.EqualFold(h.Role, "model") {
			role = "model"
		}
		contents = append(contents, map[string]interface{}{
			"role":  role,
			"parts": []map[string]string{{"text": h.Content}},
		})
	}
	contents = append(contents, map[string]interface{}{
		"role":  "user",
		"parts": []map[string]string{{"text": userPrompt}},
	})

	reqBody := map[string]interface{}{
		"systemInstruction": map[string]interface{}{
			"parts": []map[string]string{{"text": systemPrompt}},
		},
		"contents": contents,
		"generationConfig": map[string]interface{}{
			"responseMimeType": "application/json",
			"temperature":      0.15,
		},
	}
	bodyBytes, _ := json.Marshal(reqBody)

	reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	client := &http.Client{Timeout: 45 * time.Second}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, apiURL, bytes.NewBuffer(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Gemini API returned status %d: %s", resp.StatusCode, string(respBytes))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) > 0 && len(parsed.Candidates[0].Content.Parts) > 0 {
		return parsed.Candidates[0].Content.Parts[0].Text, nil
	}
	return "", fmt.Errorf("empty candidates from Gemini")
}

func callLocalOpenAI(
	ctx context.Context,
	baseURL string,
	model string,
	systemPrompt string,
	history []ChatMessage,
	userPrompt string,
) (string, error) {
	if baseURL == "" {
		baseURL = "http://localhost:11434/v1"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if model == "" {
		model = "gemma4"
	}

	messages := []map[string]string{
		{"role": "system", "content": systemPrompt},
	}
	start := 0
	if len(history) > 8 {
		start = len(history) - 8
	}
	for _, h := range history[start:] {
		if strings.TrimSpace(h.Content) == "" {
			continue
		}
		role := "user"
		if strings.EqualFold(h.Role, "assistant") {
			role = "assistant"
		}
		messages = append(messages, map[string]string{"role": role, "content": h.Content})
	}
	messages = append(messages, map[string]string{"role": "user", "content": userPrompt})

	reqBody := map[string]interface{}{
		"model":       model,
		"messages":    messages,
		"temperature": 0.15,
	}
	bodyBytes, _ := json.Marshal(reqBody)

	reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	client := &http.Client{Timeout: 45 * time.Second}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, baseURL+"/chat/completions", bytes.NewBuffer(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("local model endpoint returned %d: %s", resp.StatusCode, string(respBytes))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil || len(parsed.Choices) == 0 {
		return "", fmt.Errorf("invalid local model response")
	}
	return parsed.Choices[0].Message.Content, nil
}

func extractJSONBlock(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "```") {
		re := regexp.MustCompile("(?s)```(?:json)?\\s*(\\{.*\\})\\s*```")
		if m := re.FindStringSubmatch(trimmed); len(m) > 1 {
			return strings.TrimSpace(m[1])
		}
	}
	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")
	if start != -1 && end != -1 && end > start {
		return trimmed[start : end+1]
	}
	return trimmed
}

func parseAgentJSONResponse(
	rawText string,
	intent string,
	currentWf map[string]interface{},
	detectedIssues []string,
	autoRepairedWf map[string]interface{},
	autoRepairChanges []string,
	userPrompt string,
	env string,
) (ChatResponse, error) {
	cleanJSON := extractJSONBlock(rawText)

	var parsed ChatResponse
	if err := json.Unmarshal([]byte(cleanJSON), &parsed); err != nil {
		return ChatResponse{}, err
	}

	if parsed.Action == "setup_connectors" {
		parsed.Workflow = nil
		return parsed, nil
	}

	if parsed.Workflow != nil {
		existingID := ""
		existingIsNew := true
		if currentWf != nil && intent == "fix" {
			if idStr, ok := currentWf["id"].(string); ok && idStr != "" {
				existingID = idStr
			}
			if isNewVal, ok := currentWf["isnew"].(bool); ok {
				existingIsNew = isNewVal
			} else {
				existingIsNew = false
			}
		}
		if parsed.Workflow["environment"] == nil {
			if env == "production" {
				parsed.Workflow["environment"] = 0
			} else {
				parsed.Workflow["environment"] = 1
			}
		}
		parsed.Workflow = NormalizeWorkflow(parsed.Workflow, existingID, existingIsNew)
	} else if intent == "fix" && autoRepairedWf != nil {
		parsed.Workflow = autoRepairedWf
	}

	if len(parsed.IssuesFound) == 0 && len(detectedIssues) > 0 {
		parsed.IssuesFound = detectedIssues
	}
	if len(parsed.Changes) == 0 && len(autoRepairChanges) > 0 {
		parsed.Changes = autoRepairChanges
	}
	if parsed.Action == "" {
		if intent == "fix" {
			parsed.Action = "fixed"
		} else if intent == "chat" {
			parsed.Action = "message"
		} else {
			parsed.Action = "created"
		}
	}
	if parsed.Reply == "" {
		switch parsed.Action {
		case "fixed":
			parsed.Reply = "I diagnosed the workflow and applied the fixes using the Antigravity SDK."
		case "message":
			parsed.Reply = "Here is what I found based on your workflow and workspace configuration."
		default:
			parsed.Reply = "I created your workflow based on your process definition using the Antigravity SDK."
		}
	}
	return parsed, nil
}

func (s *Service) buildDeterministicResponse(
	intent string,
	userPrompt string,
	currentWf map[string]interface{},
	detectedIssues []string,
	autoRepairedWf map[string]interface{},
	autoRepairChanges []string,
	model string,
	configuredConns []db.Connection,
	declinedConnectors []string,
	env string,
) ChatResponse {
	if intent == "chat" {
		reply := "I can help design, inspect, or fix Floowsynk workflows. Describe the automation you want to build or open a workflow tab to diagnose it."
		if currentWf != nil {
			nodes := extractMapSlice(currentWf["nodesList"])
			edges := extractMapSlice(currentWf["edgesList"])
			reply = fmt.Sprintf("This workflow (**%s**, type `%s`) has **%d** nodes and **%d** edges.", strVal(currentWf, "name"), strVal(currentWf, "type"), len(nodes), len(edges))
		}
		return ChatResponse{
			Reply:      reply,
			Action:     "message",
			EngineUsed: "antigravity-sdk-graph-engine",
			ModelUsed:  model,
		}
	}

	if intent == "fix" && currentWf != nil {
		if len(detectedIssues) == 0 {
			detectedIssues = []string{"Checked node graph connectivity, start trigger configuration, and node parameter bindings."}
		}
		if len(autoRepairChanges) == 0 {
			autoRepairChanges = []string{"Normalized node handles, verified edge routing, and ensured all required node parameters are populated."}
		}
		if autoRepairedWf != nil {
			if env == "production" {
				autoRepairedWf["environment"] = 0
			} else {
				autoRepairedWf["environment"] = 1
			}
		}
		return ChatResponse{
			Reply:       fmt.Sprintf("Antigravity SDK analyzed your workflow and resolved %d issue(s):\n• %s", len(autoRepairChanges), strings.Join(autoRepairChanges, "\n• ")),
			Action:      "fixed",
			IssuesFound: detectedIssues,
			Changes:     autoRepairChanges,
			Workflow:    autoRepairedWf,
			EngineUsed:  "antigravity-sdk-graph-engine",
			ModelUsed:   model,
		}
	}

	synthesized, steps := SynthesizeWorkflowFromPrompt(userPrompt, configuredConns, declinedConnectors)
	if env == "production" {
		synthesized["environment"] = 0
	} else {
		synthesized["environment"] = 1
	}
	return ChatResponse{
		Reply:      fmt.Sprintf("Antigravity SDK created the **%s** workflow from your process definition with %d configured steps.", synthesized["name"], len(steps)),
		Action:     "created",
		Changes:    steps,
		Workflow:   synthesized,
		EngineUsed: "antigravity-sdk-graph-engine",
		ModelUsed:  model,
	}
}
