package antigravity

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	db "github.com/raenardcruz/floowsynk/Database"
	"github.com/raenardcruz/floowsynk/Server/matheval"
	"github.com/raenardcruz/floowsynk/Server/workflow"
)

// FloowsynkNodeRulesPrompt returns the authoritative Floowsynk node rules,
// execution semantics, and node-selection decision matrix for the AI architect.
func FloowsynkNodeRulesPrompt() string {
	return `FLOOWSYNK NODE RULES & USE-CASE DECISION MATRIX (STRICTLY ENFORCED):

1. TRIGGER / START NODES (MUST be id="0", draggable=false, inputsList=[], outputsList=["output"]):
   - defaultnode (workflow.type="default"): Manual / on-demand process. data={}
   - webhook (workflow.type="webhook"): Triggered by HTTP POST webhook. data={"value": ""} (optional secret). Provides {{.input}}, {{.webhook_body}}, {{.webhook_headers}}, {{.webhook_query}}.
   - interval (workflow.type="interval"): Scheduled recurring job. data={"type": "seconds"|"minutes"|"hours"|"days", "interval": <int>, "weeks": {"type": 2, "boolitemsList": [true,true,true,true,true,true,true]}}.
   - events (workflow.type="events"): Event-driven trigger. data={"name": "<event.name>"}.

2. VARIABLE & DATA NODES (When to use which):
   - setVariable: Use ONLY for assigning STATIC LITERAL values (e.g. "active", "0", "https://...").
     * CRITICAL RULE: setVariable does NOT evaluate {{...}} Go templates! NEVER put {{.var}} in setVariable.data.value — use "text" or "code" instead when interpolating variables.
     * Schema: data={"name": "var_name", "value": "static_literal"}
   - text: Use for DYNAMIC string formatting & Go template interpolation (e.g. building messages, JSON strings, prompts from {{.input}} or variables).
     * Schema: data={"message": "Hello {{.name}}, total={{.total}}", "variable": "formatted_msg"}
     * Supports {{toJSON .var}} to serialize objects/arrays.
   - math: Use ONLY for pure arithmetic (+, -, *, /, %) via Go AST math evaluator.
     * Schema: data={"expression": "{{.price}} * 1.15", "variable": "total_price"}
     * No JS functions (Math.round, etc.) and no boolean operators (<, ==).
   - getGuid: Generate a unique UUID/GUID string into a variable.
     * Schema: data={"variable": "request_id"}
   - list: Define a static list of strings/ints/bools/key-values.
     * Schema: data={"variable": "items_list", "list": {"type": 0, "stringitemsList": ["a", "b"]}}
   - count: Count elements in an existing list variable.
     * CRITICAL RULE: "listvariable" MUST be a BARE variable name (e.g. "items_list"), NEVER "{{.items_list}}".
     * Schema: data={"listvariable": "items_list", "variable": "item_count"}
   - map: Transform each item in a list variable using a template.
     * CRITICAL RULE: "listvariable" MUST be a BARE variable name (no {{...}}).
     * CRITICAL RULE: Inside "template", primitive items (string/number/bool) bind to {{.value}}, object items bind to {{.fieldName}}, KeyValue items bind to {{.key}} and {{.value}}. NEVER use {{.current}}!
     * Schema: data={"listvariable": "items_list", "template": "Item: {{.value}}", "variable": "mapped_items"}
   - replace: Regex/string replacement on text.
     * Schema: data={"text": "{{.input}}", "pattern": "foo", "replacetext": "bar", "variable": "cleaned_text"}
   - findAll: Extract all regex matches as a list.
     * Schema: data={"text": "{{.input}}", "pattern": "[0-9]+", "variable": "matches"}

3. CONTROL FLOW NODES:
   - condition: Branching if/else gate.
     * MUST have "outputsList": ["True", "False"] and outgoing edges with "sourceHandle": "True" or "sourceHandle": "False".
     * CRITICAL EXPRESSION RULES (parsed by Go matheval):
       - Use ONLY ==, !=, <, >, <=, >=, &&, ||, !
       - Use DOUBLE QUOTES for string comparisons: "\"{{.status}}\" == \"paid\"" (escaped in JSON) — NEVER single quotes ('paid')!
       - NEVER use ===, !==, or single =.
     * Schema: data={"expression": "{{.amount}} > 100"} or data={"expression": "\"{{.status}}\" == \"paid\""}
   - loop: Fixed iteration count loop.
     * Schema: data={"iteration": 3}
     * If there are nodes inside the loop body AND nodes after the loop finishes, set "outputsList": ["loop", "done"] and connect body via "sourceHandle": "loop" and post-loop via "sourceHandle": "done". Otherwise use "outputsList": ["output"].
   - foreach: Iterate over a list variable of primitives (strings, numbers, bools, KeyValue). Current item is placed in {{.output}}. (For arrays of JSON objects, prefer a "code" node).
     * CRITICAL RULE: "listvar" MUST be a BARE variable name (e.g. "items_list"), NEVER "{{.items_list}}".
     * Supports ["loop", "done"] handles (same as loop) or ["output"].
     * Schema: data={"listvar": "items_list"}
   - while: Conditional loop using the same Go matheval boolean syntax as "condition".
     * Supports ["loop", "done"] handles (same as loop) or ["output"].
     * Schema: data={"expression": "{{.count}} < 5", "limit": 50}

4. JAVASCRIPT CODE NODE:
   - code: Sandboxed ES6 JavaScript (Goja).
     * Use for complex JSON restructuring, filtering/sorting arrays of objects, multi-field validation, date/time logic, or anything utility nodes cannot express cleanly. Do NOT use "code" when a single simple utility node (e.g. math, text, getGuid, replace) is clearer.
     * Available globals: $input / input (previous node output, auto-parsed JSON), $vars / variables (all workflow variables), $node, console.log(...). Top-level "return <value>;" is supported.
     * NO fetch(), require(), import, or setTimeout() in Goja! Use "api" or "connector" for HTTP/external calls.
     * Schema: data={"value": "const data = $input || {};\nreturn { ...data, valid: true };", "variable": "code_output"}

5. CONNECTIVITY, AI & OUTPUT NODES:
   - connector: 3rd-party integration. ALWAYS prefer "connector" over "api" when a built-in connector matches the service (Slack, GitHub, Gmail, Stripe, Linear, Notion, etc.)!
     * MUST reference an existing configured connection UUID in "data.listvar", an exact template action ID in "data.type", and a JSON object string matching that action's required fields in "data.payload".
     * Schema: data={"listvar": "<connection-uuid>", "type": "<action_id>", "payload": "{\"key\": \"value\"}", "variable": "conn_res"}
   - api: Custom external HTTP/REST API call (when no built-in connector applies or user declined connector setup).
     * For GET requests, "payload" MUST be "" (empty string).
     * Automatically sets {{.api.status}}, {{.api.body}}, {{.api.headers}}, and {{.<variable>}}.
     * Schema: data={"url": "https://api.example.com/items", "method": "POST", "payload": "{\"item\": \"{{.input}}\"}", "variable": "api_res"}
   - rag: AI RAG Vector Knowledge Base query (ONLY for querying uploaded knowledge base documents / Ollama RAG).
     * Schema: data={"ragconnectionid": "<rag-conn-id-or-empty>", "ragprompt": "{{.input}}", "ragtopk": 3, "ragsystemprompt": "", "ragoutputvar": "rag_output"}
   - log: Audit / debug logging (persisted in Replay Data).
     * Schema: data={"message": "Completed step: {{.output}}"}
   - response: Return synchronous HTTP response payload.
     * CRITICAL RULE: ONLY use "response" in workflows whose start node "0" is "webhook" (workflow.type="webhook").
     * Schema: data={"message": "{\"status\": \"ok\", \"data\": {{toJSON .output}}}"}
   - subprocess: Invoke another saved workflow by ID. data={"subprocessid": "<workflow-id>"}
   - stickyNote / visualGroup: Optional documentation / visual grouping (inputsList=[], outputsList=[], no edges).`
}

var (
	reTripleEq         = regexp.MustCompile(`===`)
	reTripleNeq        = regexp.MustCompile(`!==`)
	reSingleEq         = regexp.MustCompile(`(^|[^=!<>])=([^=]|$)`)
	reSingleQuotedLit  = regexp.MustCompile(`'([^'\\]*(?:\\.[^'\\]*)*)'`)
	reQuotedTemplate   = regexp.MustCompile(`"[^"]*\{\{.*?\}\}[^"]*"`)
	reTemplateCurrent  = regexp.MustCompile(`\{\{\s*\.?current\s*\}\}`)
	reDoubleDot        = regexp.MustCompile(`\{\{\.\.+`)
)

// fixBooleanExpression normalizes condition/while boolean expressions so they
// are compatible with Go text/template and matheval.EvaluateBoolean (go/parser).
func fixBooleanExpression(expr string) (string, []string) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return expr, nil
	}
	fixes := make([]string, 0)
	cur := trimmed

	// 1. Ensure leading dot on template variables
	if norm, changed := normalizeTemplateVariables(cur); changed {
		cur = norm
		fixes = append(fixes, "added leading '.' to template variables")
	}

	// 2. Replace JS strict equality === / !==
	if reTripleEq.MatchString(cur) {
		cur = reTripleEq.ReplaceAllString(cur, "==")
		fixes = append(fixes, "replaced '===' with '=='")
	}
	if reTripleNeq.MatchString(cur) {
		cur = reTripleNeq.ReplaceAllString(cur, "!=")
		fixes = append(fixes, "replaced '!==' with '!='")
	}

	// 3. Replace single '=' assignment with '=='
	for reSingleEq.MatchString(cur) {
		next := reSingleEq.ReplaceAllString(cur, "${1}==${2}")
		if next == cur {
			break
		}
		cur = next
		fixes = append(fixes, "replaced '=' with '=='")
	}

	// 4. Replace single-quoted string literals ('paid') with double-quoted ("paid")
	// Note: process segments outside {{...}} so Go template syntax inside {{...}} isn't altered unexpectedly
	replacedSingleQuotes := false
	var out strings.Builder
	lastIdx := 0
	for _, loc := range reTemplateBlock.FindAllStringIndex(cur, -1) {
		outside := cur[lastIdx:loc[0]]
		if reSingleQuotedLit.MatchString(outside) {
			replacedSingleQuotes = true
			outside = reSingleQuotedLit.ReplaceAllString(outside, `"$1"`)
		}
		out.WriteString(outside)
		out.WriteString(cur[loc[0]:loc[1]])
		lastIdx = loc[1]
	}
	tail := cur[lastIdx:]
	if reSingleQuotedLit.MatchString(tail) {
		replacedSingleQuotes = true
		tail = reSingleQuotedLit.ReplaceAllString(tail, `"$1"`)
	}
	out.WriteString(tail)
	if replacedSingleQuotes {
		cur = out.String()
		fixes = append(fixes, "converted single-quoted string literals to double quotes for matheval")
	}

	return cur, fixes
}

func substituteTemplatesForDryRun(expr string, numericFallback string) string {
	// First replace quoted template strings like "{{.status}}" with "sample"
	s := reQuotedTemplate.ReplaceAllString(expr, `"sample"`)
	// Then replace remaining bare {{...}} with numericFallback (e.g. "1")
	s = reTemplateBlock.ReplaceAllString(s, numericFallback)
	return s
}

func dryRunValidateBooleanExpr(expr string) error {
	if strings.TrimSpace(expr) == "" {
		return fmt.Errorf("empty boolean expression")
	}
	testExpr := substituteTemplatesForDryRun(expr, "1")
	_, err := matheval.EvaluateBoolean(testExpr)
	if err != nil {
		// Retry treating bare {{.var}} as identifier/string if comparison was against a string literal
		testExprIdent := reQuotedTemplate.ReplaceAllString(expr, `"sample"`)
		testExprIdent = reTemplateBlock.ReplaceAllString(testExprIdent, `"sample"`)
		if _, err2 := matheval.EvaluateBoolean(testExprIdent); err2 == nil {
			return nil
		}
		return err
	}
	return nil
}

func dryRunValidateNumericExpr(expr string) error {
	if strings.TrimSpace(expr) == "" {
		return fmt.Errorf("empty math expression")
	}
	testExpr := substituteTemplatesForDryRun(expr, "2")
	_, err := matheval.EvaluateNumeric(testExpr)
	return err
}

func stripTemplateBracesToVarName(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "{{") || !strings.HasSuffix(trimmed, "}}") {
		return trimmed, false
	}
	inner := strings.TrimSpace(trimmed[2 : len(trimmed)-2])
	inner = strings.TrimPrefix(inner, ".")
	inner = strings.TrimSpace(inner)
	if inner == "" {
		return trimmed, false
	}
	return inner, true
}

func inferConnectorFromNode(node map[string]interface{}) (workflow.ConnectorTemplate, bool) {
	EnsureConnectorTemplatesLoaded()
	data, _ := node["data"].(map[string]interface{})
	candidates := []string{
		strVal(data, "listvar"),
		strVal(node, "label"),
		strVal(data, "type"),
		strVal(data, "variable"),
	}
	joined := strings.Join(candidates, " ")
	if tmpls := DetectMentionedConnectors(joined); len(tmpls) > 0 {
		return tmpls[0], true
	}
	// Direct template ID check on listvar
	if data != nil {
		lv := strings.TrimSpace(strVal(data, "listvar"))
		if tmpl, ok := workflow.GetConnectorTemplate(lv); ok {
			return tmpl, true
		}
	}
	return workflow.ConnectorTemplate{}, false
}

// ValidateAndRepairWorkflowRules enforces Floowsynk's runtime node rules and
// repairs common LLM mistakes (setVariable with templates, single quotes in condition,
// {{.current}} in map, braced listvar in foreach/count/map, GET payload, connector bindings).
func ValidateAndRepairWorkflowRules(
	wf map[string]interface{},
	configuredConns []db.Connection,
	declinedConnectors []string,
	targetEnv string,
) (map[string]interface{}, []string, []string, []MissingConnectorInfo) {
	out := cloneMap(wf)
	autoFixes := make([]string, 0)
	remainingErrors := make([]string, 0)
	unconfigured := make([]MissingConnectorInfo, 0)
	seenMissing := make(map[string]bool)

	declinedSet := make(map[string]bool)
	for _, d := range declinedConnectors {
		declinedSet[strings.TrimSpace(strings.ToLower(d))] = true
	}

	// Build connection lookup maps
	connByID := make(map[string]db.Connection)
	connsByConnectorID := make(map[string][]db.Connection)
	for _, c := range configuredConns {
		connByID[c.ID] = c
		connsByConnectorID[strings.ToLower(c.ConnectorID)] = append(connsByConnectorID[strings.ToLower(c.ConnectorID)], c)
	}

	// Enforce environment enum (PRODUCTION=0, STAGING=1)
	wantEnv := 1
	if strings.EqualFold(strings.TrimSpace(targetEnv), "production") {
		wantEnv = 0
	}
	out["environment"] = wantEnv

	nodes := extractMapSlice(out["nodesList"])
	edges := extractMapSlice(out["edgesList"])
	wfType := strVal(out, "type")

	// Track which loop/foreach/while nodes use loop/done outgoing edges
	loopNodeHandles := make(map[string]bool)
	for _, e := range edges {
		sh := strVal(e, "sourceHandle", "sourcehandle")
		if sh == "loop" || sh == "done" {
			loopNodeHandles[strVal(e, "source")] = true
		}
	}

	for _, n := range nodes {
		id := strVal(n, "id")
		nt := strVal(n, "nodetype")
		lbl := strVal(n, "label")
		if lbl == "" {
			lbl = nt
		}
		data, ok := n["data"].(map[string]interface{})
		if !ok || data == nil {
			data = make(map[string]interface{})
			n["data"] = data
		}

		switch nt {
		case "setVariable":
			val := strVal(data, "value")
			varName := strVal(data, "name")
			if strings.Contains(val, "{{") {
				// Convert to text node because setVariable does NOT evaluate templates!
				if fixed, changed := normalizeTemplateVariables(val); changed {
					val = fixed
				}
				if varName == "" {
					varName = "text_output"
				}
				n["nodetype"] = "text"
				if spec, okSpec := canonicalNodeSpecs["text"]; okSpec {
					n["icon"] = map[string]interface{}{"name": spec.Icon, "color": spec.Color}
					n["groupList"] = spec.Groups
					n["inputsList"] = spec.Inputs
					n["outputsList"] = spec.Outputs
				}
				n["data"] = map[string]interface{}{
					"message":  val,
					"variable": varName,
				}
				autoFixes = append(autoFixes, fmt.Sprintf("Converted node '%s' (%s) from setVariable to Text node because setVariable does not evaluate Go templates.", lbl, id))
			}

		case "condition":
			expr := strVal(data, "expression")
			fixedExpr, fixes := fixBooleanExpression(expr)
			if len(fixes) > 0 {
				data["expression"] = fixedExpr
				expr = fixedExpr
				autoFixes = append(autoFixes, fmt.Sprintf("Normalized Condition node '%s' (%s) expression: %s.", lbl, id, strings.Join(fixes, ", ")))
			}
			if err := dryRunValidateBooleanExpr(expr); err != nil {
				remainingErrors = append(remainingErrors, fmt.Sprintf("Condition node '%s' (%s) has invalid boolean expression %q: %v (must use Go matheval operators ==, !=, <, >, <=, >=, &&, ||, ! and double quotes for strings).", lbl, id, expr, err))
			}

		case "while":
			expr := strVal(data, "expression")
			fixedExpr, fixes := fixBooleanExpression(expr)
			if len(fixes) > 0 {
				data["expression"] = fixedExpr
				expr = fixedExpr
				autoFixes = append(autoFixes, fmt.Sprintf("Normalized While node '%s' (%s) expression: %s.", lbl, id, strings.Join(fixes, ", ")))
			}
			if err := dryRunValidateBooleanExpr(expr); err != nil {
				remainingErrors = append(remainingErrors, fmt.Sprintf("While node '%s' (%s) has invalid boolean expression %q: %v.", lbl, id, expr, err))
			}
			if loopNodeHandles[id] {
				n["outputsList"] = []string{"loop", "done"}
			}

		case "loop":
			if loopNodeHandles[id] {
				n["outputsList"] = []string{"loop", "done"}
			}

		case "foreach":
			lv := strVal(data, "listvar")
			if stripped, changed := stripTemplateBracesToVarName(lv); changed {
				data["listvar"] = stripped
				autoFixes = append(autoFixes, fmt.Sprintf("Stripped template braces from ForEach node '%s' (%s) listvar -> %q.", lbl, id, stripped))
			}
			if strVal(data, "listvar") == "" {
				remainingErrors = append(remainingErrors, fmt.Sprintf("ForEach node '%s' (%s) is missing bare list variable name in data.listvar.", lbl, id))
			}
			if loopNodeHandles[id] {
				n["outputsList"] = []string{"loop", "done"}
			}

		case "count":
			lv := strVal(data, "listvariable")
			if stripped, changed := stripTemplateBracesToVarName(lv); changed {
				data["listvariable"] = stripped
				autoFixes = append(autoFixes, fmt.Sprintf("Stripped template braces from List Count node '%s' (%s) listvariable -> %q.", lbl, id, stripped))
			}

		case "map":
			lv := strVal(data, "listvariable")
			if stripped, changed := stripTemplateBracesToVarName(lv); changed {
				data["listvariable"] = stripped
				autoFixes = append(autoFixes, fmt.Sprintf("Stripped template braces from Map node '%s' (%s) listvariable -> %q.", lbl, id, stripped))
			}
			tmplStr := strVal(data, "template")
			if reTemplateCurrent.MatchString(tmplStr) {
				data["template"] = reTemplateCurrent.ReplaceAllString(tmplStr, "{{.value}}")
				autoFixes = append(autoFixes, fmt.Sprintf("Replaced deprecated {{.current}} with {{.value}} in Map node '%s' (%s).", lbl, id))
			}

		case "math":
			expr := strVal(data, "expression")
			if norm, changed := normalizeTemplateVariables(expr); changed {
				data["expression"] = norm
				expr = norm
			}
			if err := dryRunValidateNumericExpr(expr); err != nil {
				remainingErrors = append(remainingErrors, fmt.Sprintf("Math node '%s' (%s) has invalid arithmetic expression %q: %v (must use numeric operators + - * / %% only).", lbl, id, expr, err))
			}

		case "api":
			method := strings.ToUpper(strVal(data, "method"))
			if method == "" {
				method = "GET"
				data["method"] = method
			}
			if method == "GET" && strVal(data, "payload") != "" {
				data["payload"] = ""
				autoFixes = append(autoFixes, fmt.Sprintf("Cleared request payload on GET Rest API node '%s' (%s).", lbl, id))
			}

		case "response":
			if wfType != "webhook" {
				remainingErrors = append(remainingErrors, fmt.Sprintf("Webhook Response node '%s' (%s) should only be used in webhook-triggered workflows (current workflow type is %q).", lbl, id, wfType))
			}

		case "connector":
			listvar := strVal(data, "listvar")
			actionType := strVal(data, "type")
			conn, isValidConn := connByID[listvar]

			// If listvar is a connector ID or name (instead of UUID), resolve to a configured connection UUID
			if !isValidConn && listvar != "" {
				if conns, okC := connsByConnectorID[strings.ToLower(listvar)]; okC && len(conns) > 0 {
					conn = conns[0]
					isValidConn = true
					data["listvar"] = conn.ID
					autoFixes = append(autoFixes, fmt.Sprintf("Bound Connector node '%s' (%s) to configured connection %q (%s).", lbl, id, conn.Name, conn.ID))
				}
			}

			// If still unbound, try inferring connector template from label/type/variable
			if !isValidConn {
				if tmpl, foundTmpl := inferConnectorFromNode(n); foundTmpl {
					if conns, okC := connsByConnectorID[strings.ToLower(tmpl.ID)]; okC && len(conns) > 0 {
						conn = conns[0]
						isValidConn = true
						data["listvar"] = conn.ID
						autoFixes = append(autoFixes, fmt.Sprintf("Auto-bound Connector node '%s' (%s) to configured %s connection %q.", lbl, id, tmpl.Name, conn.Name))
					} else if !declinedSet[strings.ToLower(tmpl.ID)] && !seenMissing[tmpl.ID] {
						seenMissing[tmpl.ID] = true
						unconfigured = append(unconfigured, BuildMissingConnectorInfo(tmpl, lbl+" "+actionType, fmt.Sprintf("Required by node '%s'", lbl)))
					}
				} else {
					remainingErrors = append(remainingErrors, fmt.Sprintf("Connector node '%s' (%s) has no configured connection bound in data.listvar.", lbl, id))
				}
			}

			// Validate actionType and payload against template when bound
			if isValidConn {
				EnsureConnectorTemplatesLoaded()
				if tmpl, okT := workflow.GetConnectorTemplate(conn.ConnectorID); okT && len(tmpl.Actions) > 0 {
					resolvedAct, exact := ResolveConnectorAction(tmpl, actionType, lbl)
					if !exact {
						data["type"] = resolvedAct.ID
						autoFixes = append(autoFixes, fmt.Sprintf("Updated Connector node '%s' (%s) action to valid %s action %q.", lbl, id, tmpl.Name, resolvedAct.ID))
					}
					// Ensure payload is valid JSON and includes required action keys
					defaultPayload := buildDefaultActionPayload(resolvedAct)
					payloadMap := make(map[string]interface{})
					rawPayload := strVal(data, "payload")
					if rawPayload != "" {
						if err := json.Unmarshal([]byte(rawPayload), &payloadMap); err != nil {
							payloadMap = make(map[string]interface{})
						}
					}
					merged := false
					for k, v := range defaultPayload {
						if _, exists := payloadMap[k]; !exists {
							payloadMap[k] = v
							merged = true
						}
					}
					if merged || rawPayload == "" {
						if encoded, err := json.Marshal(payloadMap); err == nil {
							data["payload"] = string(encoded)
							if rawPayload != string(encoded) {
								autoFixes = append(autoFixes, fmt.Sprintf("Populated required action payload fields for %s (%s) on node '%s'.", tmpl.Name, resolvedAct.ID, lbl))
							}
						}
					}
				}
			}
		}

		// Re-run template dot-prefix normalization after any node conversions
		finalType := strVal(n, "nodetype")
		if fixedFields := normalizeNodeTemplateData(finalType, data); len(fixedFields) > 0 {
			autoFixes = append(autoFixes, fmt.Sprintf("Prefixed template variable(s) with '.' on %s node '%s' (%s).", finalType, lbl, strings.Join(fixedFields, ", ")))
		}
		if reDoubleDot.MatchString(fmt.Sprint(data)) {
			for _, f := range templateFieldsByNodeType[finalType] {
				if sv, okS := data[f].(string); okS && reDoubleDot.MatchString(sv) {
					data[f] = reDoubleDot.ReplaceAllString(sv, "{{.")
				}
			}
		}
	}

	out["nodesList"] = nodes
	out["edgesList"] = edges
	return out, autoFixes, remainingErrors, unconfigured
}

// LayoutWorkflowGraph computes clean, non-overlapping left-to-right topological positions
// for all flow nodes, placing True/False and loop/done branches cleanly without overlap.
func LayoutWorkflowGraph(wf map[string]interface{}) {
	nodes := extractMapSlice(wf["nodesList"])
	edges := extractMapSlice(wf["edgesList"])
	if len(nodes) == 0 {
		return
	}

	nodeMap := make(map[string]map[string]interface{})
	for _, n := range nodes {
		nodeMap[strVal(n, "id")] = n
	}

	type outEdge struct {
		target string
		handle string
	}
	adj := make(map[string][]outEdge)
	for _, e := range edges {
		src := strVal(e, "source")
		tgt := strVal(e, "target")
		sh := strVal(e, "sourceHandle", "sourcehandle")
		if src != "" && tgt != "" {
			adj[src] = append(adj[src], outEdge{target: tgt, handle: sh})
		}
	}

	// BFS layer & branch offset calculation from start node "0"
	layer := make(map[string]int)
	yHint := make(map[string]int)
	visited := make(map[string]bool)

	queue := []string{}
	if _, ok := nodeMap["0"]; ok {
		layer["0"] = 0
		yHint["0"] = 240
		visited["0"] = true
		queue = append(queue, "0")
	}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		currLayer := layer[curr]
		currY := yHint[curr]

		outs := adj[curr]
		for i, oe := range outs {
			if visited[oe.target] {
				continue
			}
			visited[oe.target] = true
			layer[oe.target] = currLayer + 1

			nextY := currY
			switch {
			case strings.EqualFold(oe.handle, "True"):
				nextY = currY - 110
			case strings.EqualFold(oe.handle, "False"):
				nextY = currY + 120
			case oe.handle == "loop":
				nextY = currY + 120
			case oe.handle == "done":
				nextY = currY - 40
			case len(outs) > 1:
				nextY = currY + (i*150 - ((len(outs) - 1) * 75))
			}
			if nextY < 100 {
				nextY = 100
			}
			yHint[oe.target] = nextY
			queue = append(queue, oe.target)
		}
	}

	// Place any unvisited flow nodes after the last layer
	maxLayer := 0
	for _, l := range layer {
		if l > maxLayer {
			maxLayer = l
		}
	}
	stickyX := 100
	for _, n := range nodes {
		id := strVal(n, "id")
		nt := strVal(n, "nodetype")
		if nt == "stickyNote" || nt == "visualGroup" {
			n["position"] = map[string]interface{}{"x": stickyX, "y": 20}
			stickyX += 300
			continue
		}
		if !visited[id] {
			maxLayer++
			layer[id] = maxLayer
			yHint[id] = 240
		}
	}

	// Group flow nodes by layer and resolve vertical collisions
	byLayer := make(map[int][]map[string]interface{})
	for _, n := range nodes {
		nt := strVal(n, "nodetype")
		if nt == "stickyNote" || nt == "visualGroup" {
			continue
		}
		id := strVal(n, "id")
		l := layer[id]
		byLayer[l] = append(byLayer[l], n)
	}

	for l, group := range byLayer {
		x := 100 + l*300
		// Keep relative ordering by yHint
		for i := 0; i < len(group); i++ {
			for j := i + 1; j < len(group); j++ {
				yi := yHint[strVal(group[i], "id")]
				yj := yHint[strVal(group[j], "id")]
				if yj < yi {
					group[i], group[j] = group[j], group[i]
				}
			}
		}
		prevY := -1000
		for _, n := range group {
			y := yHint[strVal(n, "id")]
			if prevY != -1000 && y-prevY < 160 {
				y = prevY + 160
			}
			n["position"] = map[string]interface{}{
				"x": x,
				"y": y,
			}
			prevY = y
		}
	}
}
