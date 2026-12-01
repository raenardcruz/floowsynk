package antigravity

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	db "github.com/raenardcruz/floowsynk/Database"
)

var (
	reTemplateBlock   = regexp.MustCompile(`\{\{(.*?)\}\}`)
	reIdentPath       = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z_][a-zA-Z0-9_]*)*$`)
	goTemplateBuiltins = map[string]bool{
		"if": true, "else": true, "end": true, "range": true, "with": true,
		"define": true, "template": true, "block": true, "nil": true, "true": true, "false": true,
		"toJSON": true, "toJson": true, "and": true, "call": true, "html": true,
		"index": true, "js": true, "len": true, "not": true, "or": true,
		"print": true, "printf": true, "println": true, "urlquery": true,
		"eq": true, "ne": true, "lt": true, "le": true, "gt": true, "ge": true,
	}
)

// normalizeTemplateVariables ensures bare Go template variable references inside {{...}}
// (e.g. {{n}}, {{input}}, {{user.name}}) are prefixed with a dot ({{.n}}, {{.input}}, {{.user.name}}).
func normalizeTemplateVariables(s string) (string, bool) {
	if !strings.Contains(s, "{{") {
		return s, false
	}
	changed := false
	out := reTemplateBlock.ReplaceAllStringFunc(s, func(match string) string {
		inner := match[2 : len(match)-2]
		fixedInner, innerChanged := normalizeTemplateExpr(inner)
		if innerChanged {
			changed = true
			return "{{" + fixedInner + "}}"
		}
		return match
	})
	return out, changed
}

func normalizeTemplateExpr(inner string) (string, bool) {
	var b strings.Builder
	changed := false
	n := len(inner)
	i := 0
	for i < n {
		ch := inner[i]
		// Preserve whitespace
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			b.WriteByte(ch)
			i++
			continue
		}
		// Preserve quoted string/char/raw literals
		if ch == '"' || ch == '\'' || ch == '`' {
			quote := ch
			b.WriteByte(ch)
			i++
			for i < n {
				c := inner[i]
				b.WriteByte(c)
				i++
				if c == '\\' && quote != '`' && i < n {
					b.WriteByte(inner[i])
					i++
					continue
				}
				if c == quote {
					break
				}
			}
			continue
		}
		// Preserve delimiters and operators
		if ch == '(' || ch == ')' || ch == '|' {
			b.WriteByte(ch)
			i++
			continue
		}
		// Read token until whitespace or delimiter
		start := i
		for i < n {
			c := inner[i]
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '(' || c == ')' || c == '|' {
				break
			}
			i++
		}
		tok := inner[start:i]
		if !strings.HasPrefix(tok, ".") && !strings.HasPrefix(tok, "$") && !goTemplateBuiltins[tok] && reIdentPath.MatchString(tok) {
			b.WriteByte('.')
			changed = true
		}
		b.WriteString(tok)
	}
	return b.String(), changed
}

// templateFieldsByNodeType lists the data fields per nodetype that are evaluated as Go templates.
var templateFieldsByNodeType = map[string][]string{
	"setVariable": {"value"},
	"condition":   {"expression"},
	"while":       {"expression"},
	"math":        {"expression"},
	"text":        {"message"},
	"log":         {"message"},
	"response":    {"message"},
	"api":         {"url", "payload"},
	"connector":   {"payload"},
	"map":         {"template"},
	"replace":     {"text", "pattern", "replacetext"},
	"findAll":     {"text", "pattern"},
	"rag":         {"ragprompt", "ragsystemprompt"},
}

func normalizeNodeTemplateData(nodetype string, data map[string]interface{}) []string {
	fields, ok := templateFieldsByNodeType[nodetype]
	if !ok || data == nil {
		return nil
	}
	var fixedFields []string
	for _, f := range fields {
		if raw, exists := data[f]; exists {
			if s, okStr := raw.(string); okStr {
				if fixed, changed := normalizeTemplateVariables(s); changed {
					data[f] = fixed
					fixedFields = append(fixedFields, f)
				}
			}
		}
	}
	return fixedFields
}

func cloneMap(src map[string]interface{}) map[string]interface{} {
	if src == nil {
		return make(map[string]interface{})
	}
	b, err := json.Marshal(src)
	if err != nil {
		return make(map[string]interface{})
	}
	var dst map[string]interface{}
	_ = json.Unmarshal(b, &dst)
	if dst == nil {
		dst = make(map[string]interface{})
	}
	return dst
}

func extractMapSlice(raw interface{}) []map[string]interface{} {
	out := make([]map[string]interface{}, 0)
	if raw == nil {
		return out
	}
	switch arr := raw.(type) {
	case []interface{}:
		for _, item := range arr {
			if m, ok := item.(map[string]interface{}); ok {
				out = append(out, m)
			}
		}
	case []map[string]interface{}:
		out = append(out, arr...)
	}
	return out
}

func strVal(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, okStr := v.(string); okStr && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// NormalizeWorkflow guarantees that a workflow JSON object conforms to Floowsynk's
// Vue Flow & Protobuf schema (start node id="0", canonical icons, handles, positions, and custom edges).
func NormalizeWorkflow(wf map[string]interface{}, preserveID string, isNew bool) map[string]interface{} {
	out := cloneMap(wf)

	wfID := preserveID
	if wfID == "" {
		wfID = strVal(out, "id")
	}
	if wfID == "" {
		wfID = uuid.NewString()
	}
	out["id"] = wfID

	name := strVal(out, "name")
	if name == "" {
		name = "Antigravity Generated Workflow"
	}
	out["name"] = name

	desc := strVal(out, "description")
	if desc == "" {
		desc = "Automated workflow created and verified by Antigravity SDK"
	}
	out["description"] = desc

	rawNodes := extractMapSlice(out["nodesList"])
	if len(rawNodes) == 0 {
		rawNodes = extractMapSlice(out["nodes"])
	}
	rawEdges := extractMapSlice(out["edgesList"])
	if len(rawEdges) == 0 {
		rawEdges = extractMapSlice(out["edges"])
	}

	// Ensure start node id="0" exists
	hasStartNode := false
	startNodeType := "defaultnode"
	wfType := strVal(out, "type")
	switch wfType {
	case "webhook":
		startNodeType = "webhook"
	case "interval":
		startNodeType = "interval"
	case "events":
		startNodeType = "events"
	}

	for _, n := range rawNodes {
		id := strVal(n, "id")
		nt := strVal(n, "nodetype", "nodeType")
		if id == "0" || nt == "defaultnode" || nt == "webhook" || nt == "interval" || nt == "events" {
			n["id"] = "0"
			hasStartNode = true
			if nt != "" {
				startNodeType = nt
			}
			break
		}
	}

	if !hasStartNode {
		startNode := map[string]interface{}{
			"id":          "0",
			"nodetype":    startNodeType,
			"label":       "",
			"draggable":   false,
			"position":    map[string]interface{}{"x": 100, "y": 220},
			"inputsList":  []string{},
			"outputsList": []string{"output"},
			"data":        map[string]interface{}{},
		}
		rawNodes = append([]map[string]interface{}{startNode}, rawNodes...)
	}

	switch startNodeType {
	case "webhook":
		out["type"] = "webhook"
	case "interval":
		out["type"] = "interval"
	case "events":
		out["type"] = "events"
	default:
		out["type"] = "default"
	}

	// Normalize every node
	normalizedNodes := make([]map[string]interface{}, 0, len(rawNodes))
	nodeByID := make(map[string]map[string]interface{})

	for idx, n := range rawNodes {
		id := strVal(n, "id")
		if id == "" {
			id = fmt.Sprintf("node-%d", idx+1)
		}
		n["id"] = id

		nt := strVal(n, "nodetype", "nodeType")
		if nt == "" {
			if id == "0" {
				nt = startNodeType
			} else {
				nt = "log"
			}
		}
		spec, exists := canonicalNodeSpecs[nt]
		if !exists {
			nt = "code"
			spec = canonicalNodeSpecs[nt]
		}
		n["nodetype"] = nt

		if id == "0" {
			n["draggable"] = false
			n["label"] = ""
		} else {
			lbl := strVal(n, "label")
			if lbl == "" {
				lbl = spec.Label
			}
			n["label"] = lbl
		}

		n["icon"] = map[string]interface{}{
			"name":  spec.Icon,
			"color": spec.Color,
		}
		n["groupList"] = spec.Groups
		n["inputsList"] = spec.Inputs
		n["outputsList"] = spec.Outputs

		// Ensure position
		pos, okPos := n["position"].(map[string]interface{})
		if !okPos || pos == nil {
			pos = map[string]interface{}{
				"x": 100 + idx*280,
				"y": 220,
			}
		} else {
			xVal, hasX := pos["x"]
			yVal, hasY := pos["y"]
			if !hasX || xVal == nil {
				pos["x"] = 100 + idx*280
			}
			if !hasY || yVal == nil {
				pos["y"] = 220
			}
		}
		n["position"] = pos

		// Ensure data object
		data, okData := n["data"].(map[string]interface{})
		if !okData || data == nil {
			data = make(map[string]interface{})
		}
		ensureDefaultNodeData(nt, data, idx)
		normalizeNodeTemplateData(nt, data)
		n["data"] = data

		if nt == "stickyNote" && n["dimensions"] == nil {
			n["dimensions"] = map[string]interface{}{"width": 240, "height": 180}
		} else if nt == "visualGroup" && n["dimensions"] == nil {
			n["dimensions"] = map[string]interface{}{"width": 380, "height": 240}
		}

		normalizedNodes = append(normalizedNodes, n)
		nodeByID[id] = n
	}

	// Normalize edges
	normalizedEdges := make([]map[string]interface{}, 0, len(rawEdges))
	seenEdges := make(map[string]bool)

	for idx, e := range rawEdges {
		src := strVal(e, "source")
		tgt := strVal(e, "target")
		if src == "" || tgt == "" || src == tgt {
			continue
		}
		srcNode, srcOk := nodeByID[src]
		tgtNode, tgtOk := nodeByID[tgt]
		if !srcOk || !tgtOk {
			continue
		}
		// Sticky notes & visual groups don't have handles
		srcType := strVal(srcNode, "nodetype")
		tgtType := strVal(tgtNode, "nodetype")
		if srcType == "stickyNote" || srcType == "visualGroup" || tgtType == "stickyNote" || tgtType == "visualGroup" {
			continue
		}

		srcHandle := strVal(e, "sourceHandle", "sourcehandle")
		if srcType == "condition" {
			if !strings.EqualFold(srcHandle, "True") && !strings.EqualFold(srcHandle, "False") {
				srcHandle = "True"
			} else if strings.EqualFold(srcHandle, "True") {
				srcHandle = "True"
			} else {
				srcHandle = "False"
			}
		} else if srcType == "loop" || srcType == "foreach" || srcType == "while" {
			if strings.EqualFold(srcHandle, "loop") {
				srcHandle = "loop"
			} else if strings.EqualFold(srcHandle, "done") {
				srcHandle = "done"
			} else {
				srcHandle = "output"
			}
		} else if srcHandle == "" || srcHandle == "True" || srcHandle == "False" {
			srcHandle = "output"
		}

		tgtHandle := strVal(e, "targetHandle", "targethandle")
		if tgtHandle == "" {
			tgtHandle = "input"
		}

		edgeKey := fmt.Sprintf("%s:%s->%s:%s", src, srcHandle, tgt, tgtHandle)
		if seenEdges[edgeKey] {
			continue
		}
		seenEdges[edgeKey] = true

		edgeID := strVal(e, "id")
		if edgeID == "" {
			edgeID = fmt.Sprintf("edge-%s-%s-%d", src, tgt, idx+1)
		}

		normalizedEdges = append(normalizedEdges, map[string]interface{}{
			"id":           edgeID,
			"source":       src,
			"target":       tgt,
			"sourceHandle": srcHandle,
			"targetHandle": tgtHandle,
			"type":         "custom",
			"animated":     true,
			"tabId":        wfID,
		})
	}

	// If there are action nodes but no edges at all, chain them sequentially from node "0"
	if len(normalizedEdges) == 0 && len(normalizedNodes) > 1 {
		prevID := "0"
		prevType := startNodeType
		for _, n := range normalizedNodes {
			currID := strVal(n, "id")
			currType := strVal(n, "nodetype")
			if currID == "0" || currType == "stickyNote" || currType == "visualGroup" {
				continue
			}
			srcHandle := "output"
			if prevType == "condition" {
				srcHandle = "True"
			}
			normalizedEdges = append(normalizedEdges, map[string]interface{}{
				"id":           fmt.Sprintf("edge-%s-%s", prevID, currID),
				"source":       prevID,
				"target":       currID,
				"sourceHandle": srcHandle,
				"targetHandle": "input",
				"type":         "custom",
				"animated":     true,
				"tabId":        wfID,
			})
			prevID = currID
			prevType = currType
		}
	}

	// If any loop/foreach/while node uses "loop" or "done" handles, reflect that in outputsList
	loopHandlesUsed := make(map[string]bool)
	for _, e := range normalizedEdges {
		sh := strVal(e, "sourceHandle")
		if sh == "loop" || sh == "done" {
			loopHandlesUsed[strVal(e, "source")] = true
		}
	}
	for _, n := range normalizedNodes {
		if loopHandlesUsed[strVal(n, "id")] {
			nt := strVal(n, "nodetype")
			if nt == "loop" || nt == "foreach" || nt == "while" {
				n["outputsList"] = []string{"loop", "done"}
			}
		}
	}

	out["nodesList"] = normalizedNodes
	out["edgesList"] = normalizedEdges
	delete(out, "nodes")
	delete(out, "edges")

	if out["tagsList"] == nil {
		out["tagsList"] = []string{"antigravity", "ai-workflow"}
	}
	nowISO := time.Now().UTC().Format(time.RFC3339)
	if strVal(out, "createdat") == "" {
		out["createdat"] = nowISO
	}
	out["updatedat"] = nowISO
	if strVal(out, "createdby") == "" {
		out["createdby"] = "antigravity"
	}
	out["updatedby"] = "antigravity"
	out["isnew"] = isNew
	if out["environment"] == nil {
		out["environment"] = 1 // Environment.STAGING
	}

	return out
}

func ensureDefaultNodeData(nodetype string, data map[string]interface{}, idx int) {
	switch nodetype {
	case "interval":
		if strVal(data, "type") == "" {
			data["type"] = "minutes"
		}
		if data["interval"] == nil {
			data["interval"] = 5
		}
		if data["weeks"] == nil {
			data["weeks"] = map[string]interface{}{
				"type":          2,
				"boolitemsList": []bool{true, true, true, true, true, true, true},
			}
		}
	case "webhook":
		if data["value"] == nil {
			data["value"] = ""
		}
	case "events":
		if strVal(data, "name") == "" {
			data["name"] = "workflow.triggered"
		}
	case "setVariable":
		if strVal(data, "name") == "" {
			data["name"] = fmt.Sprintf("var_%d", idx)
		}
		if data["value"] == nil || strVal(data, "value") == "" {
			data["value"] = "initial_value"
		}
	case "condition":
		if strVal(data, "expression") == "" {
			data["expression"] = "1 == 1"
		}
	case "text":
		if strVal(data, "message") == "" {
			data["message"] = "Processed output: {{.input}}"
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "formatted_text"
		}
	case "math":
		if strVal(data, "expression") == "" {
			data["expression"] = "10 + 5"
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "math_result"
		}
	case "code":
		if strVal(data, "value") == "" {
			data["value"] = "// Process $input and return output\nconst data = $input || {};\nreturn {\n  input: data,\n  processedAt: new Date().toISOString()\n};"
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "code_output"
		}
	case "api":
		if strVal(data, "url") == "" {
			data["url"] = "https://httpbin.org/post"
		}
		if strVal(data, "method") == "" {
			data["method"] = "POST"
		}
		if data["headers"] == nil {
			data["headers"] = map[string]interface{}{
				"type": 3,
				"keyvalueitemsList": []map[string]string{
					{"key": "Content-Type", "value": "application/json"},
				},
			}
		}
		if data["payload"] == nil {
			if strings.EqualFold(strVal(data, "method"), "GET") {
				data["payload"] = ""
			} else {
				data["payload"] = "{\"data\": \"{{.input}}\"}"
			}
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "api_response"
		}
	case "log":
		if strVal(data, "message") == "" {
			data["message"] = "Workflow step executed with output: {{.output}}"
		}
	case "response":
		if strVal(data, "message") == "" {
			data["message"] = "{\"status\": \"success\", \"output\": \"{{.output}}\"}"
		}
	case "getGuid":
		if strVal(data, "variable") == "" {
			data["variable"] = "generated_guid"
		}
	case "loop":
		if data["iteration"] == nil {
			data["iteration"] = 3
		}
	case "foreach":
		if strVal(data, "listvar") == "" {
			data["listvar"] = "items_list"
		}
	case "while":
		if strVal(data, "expression") == "" {
			data["expression"] = "1 == 0"
		}
		if data["limit"] == nil {
			data["limit"] = 10
		}
	case "list":
		if strVal(data, "variable") == "" {
			data["variable"] = "items_list"
		}
		if data["list"] == nil {
			data["list"] = map[string]interface{}{
				"type":            0,
				"stringitemsList": []string{"item_1", "item_2", "item_3"},
			}
		}
	case "count":
		if strVal(data, "listvariable") == "" {
			data["listvariable"] = "items_list"
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "items_count"
		}
	case "map":
		if strVal(data, "listvariable") == "" {
			data["listvariable"] = "items_list"
		}
		if strVal(data, "template") == "" {
			data["template"] = "{{.value}}"
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "mapped_items"
		}
	case "replace":
		if strVal(data, "text") == "" {
			data["text"] = "{{.input}}"
		}
		if strVal(data, "pattern") == "" {
			data["pattern"] = "old"
		}
		if data["replacetext"] == nil {
			data["replacetext"] = "new"
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "replaced_output"
		}
	case "findAll":
		if strVal(data, "text") == "" {
			data["text"] = "{{.input}}"
		}
		if strVal(data, "pattern") == "" {
			data["pattern"] = "[a-zA-Z0-9]+"
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "matched_items"
		}
	case "rag":
		if strVal(data, "ragprompt") == "" {
			data["ragprompt"] = "{{.input}}"
		}
		if data["ragtopk"] == nil {
			data["ragtopk"] = 3
		}
		if strVal(data, "ragoutputvar") == "" {
			data["ragoutputvar"] = "rag_output"
		}
	case "connector":
		if strVal(data, "payload") == "" {
			data["payload"] = "{}"
		}
		if strVal(data, "variable") == "" {
			data["variable"] = "connector_response"
		}
	case "stickyNote":
		if strVal(data, "name") == "" {
			data["name"] = "Workflow Notes"
		}
		if strVal(data, "message") == "" {
			data["message"] = "Documented by Antigravity SDK."
		}
		if strVal(data, "template") == "" {
			data["template"] = "#fef08a"
		}
	}
}

// AnalyzeAndRepairWorkflow inspects an existing workflow + execution replay errors,
// identifies structural and runtime bugs, and returns a repaired copy of the workflow.
func AnalyzeAndRepairWorkflow(
	currentWf map[string]interface{},
	replayErrors []map[string]interface{},
	userMsg string,
) ([]string, map[string]interface{}, []string) {
	wf := cloneMap(currentWf)
	issues := make([]string, 0)
	changes := make([]string, 0)

	rawNodes := extractMapSlice(wf["nodesList"])
	if len(rawNodes) == 0 {
		rawNodes = extractMapSlice(wf["nodes"])
	}
	rawEdges := extractMapSlice(wf["edgesList"])
	if len(rawEdges) == 0 {
		rawEdges = extractMapSlice(wf["edges"])
	}

	// Record any execution replay failures first
	failedNodeIDs := make(map[string]string)
	for _, re := range replayErrors {
		nid := strVal(re, "nodeid", "nodeId")
		msg := strVal(re, "message")
		if nid != "" {
			failedNodeIDs[nid] = msg
			issues = append(issues, fmt.Sprintf("Node '%s' failed during execution: %s", nid, msg))
		}
	}

	// 1. Check start node
	hasStart := false
	for _, n := range rawNodes {
		if strVal(n, "id") == "0" {
			hasStart = true
			break
		}
	}
	if !hasStart {
		issues = append(issues, "Workflow is missing a Start Trigger node (id='0').")
		changes = append(changes, "Added Start Trigger node (id='0') at the entry point of the workflow.")
	}

	// 2. Inspect each node for configuration errors
	nodeIDs := make(map[string]map[string]interface{})
	lastNodeID := "0"
	maxX := 100

	for idx, n := range rawNodes {
		id := strVal(n, "id")
		if id == "" {
			id = fmt.Sprintf("node-%d", idx+1)
			n["id"] = id
		}
		nodeIDs[id] = n
		nt := strVal(n, "nodetype", "nodeType")
		lbl := strVal(n, "label")
		if lbl == "" {
			lbl = nt
		}

		if pos, ok := n["position"].(map[string]interface{}); ok {
			if xf, okF := pos["x"].(float64); okF && int(xf) > maxX {
				maxX = int(xf)
			}
		}

		data, ok := n["data"].(map[string]interface{})
		if !ok || data == nil {
			data = make(map[string]interface{})
			n["data"] = data
		}

		switch nt {
		case "condition":
			expr := strVal(data, "expression")
			if expr == "" {
				issues = append(issues, fmt.Sprintf("Condition node '%s' (%s) has an empty expression.", lbl, id))
				data["expression"] = "1 == 1"
				changes = append(changes, fmt.Sprintf("Configured valid boolean expression on Condition node '%s'.", lbl))
			} else {
				fixedExpr, exprFixes := fixBooleanExpression(expr)
				if len(exprFixes) > 0 {
					issues = append(issues, fmt.Sprintf("Condition node '%s' (%s) had invalid expression syntax in '%s' (%s).", lbl, id, expr, strings.Join(exprFixes, ", ")))
					data["expression"] = fixedExpr
					changes = append(changes, fmt.Sprintf("Fixed Condition node '%s' expression to '%s'.", lbl, fixedExpr))
				}
			}

		case "while":
			expr := strVal(data, "expression")
			if expr == "" {
				issues = append(issues, fmt.Sprintf("While node '%s' (%s) has an empty expression.", lbl, id))
				data["expression"] = "1 == 0"
				changes = append(changes, fmt.Sprintf("Configured valid boolean expression on While node '%s'.", lbl))
			} else {
				fixedExpr, exprFixes := fixBooleanExpression(expr)
				if len(exprFixes) > 0 {
					issues = append(issues, fmt.Sprintf("While node '%s' (%s) had invalid expression syntax in '%s' (%s).", lbl, id, expr, strings.Join(exprFixes, ", ")))
					data["expression"] = fixedExpr
					changes = append(changes, fmt.Sprintf("Fixed While node '%s' expression to '%s'.", lbl, fixedExpr))
				}
			}

		case "setVariable":
			if strVal(data, "name") == "" {
				issues = append(issues, fmt.Sprintf("Set Variable node '%s' (%s) is missing a variable name.", lbl, id))
				data["name"] = fmt.Sprintf("var_%d", idx)
				changes = append(changes, fmt.Sprintf("Set variable name '%v' on node '%s'.", data["name"], lbl))
			}
			val := strVal(data, "value")
			if val == "" {
				issues = append(issues, fmt.Sprintf("Set Variable node '%s' (%s) has an empty value.", lbl, id))
				data["value"] = "initial_value"
				changes = append(changes, fmt.Sprintf("Assigned static default value on Set Variable node '%s'.", lbl))
			} else if strings.Contains(val, "{{") {
				varName := strVal(data, "name")
				issues = append(issues, fmt.Sprintf("Set Variable node '%s' (%s) uses template syntax '%s', which setVariable does not evaluate.", lbl, id, val))
				n["nodetype"] = "text"
				n["data"] = map[string]interface{}{
					"message":  val,
					"variable": varName,
				}
				nt = "text"
				data = n["data"].(map[string]interface{})
				changes = append(changes, fmt.Sprintf("Converted Set Variable node '%s' to a Text node so Go templates evaluate properly.", lbl))
			}

		case "math":
			expr := strVal(data, "expression")
			if expr == "" {
				issues = append(issues, fmt.Sprintf("Math node '%s' (%s) has an empty arithmetic expression.", lbl, id))
				data["expression"] = "10 + 5"
				changes = append(changes, fmt.Sprintf("Populated arithmetic expression on Math node '%s'.", lbl))
			}
			if strVal(data, "variable") == "" {
				issues = append(issues, fmt.Sprintf("Math node '%s' (%s) is missing an output variable name.", lbl, id))
				data["variable"] = "math_result"
				changes = append(changes, fmt.Sprintf("Set output variable 'math_result' on Math node '%s'.", lbl))
			}

		case "text":
			if strVal(data, "message") == "" {
				issues = append(issues, fmt.Sprintf("Text node '%s' (%s) has an empty message template.", lbl, id))
				data["message"] = "Processed: {{.input}}"
				changes = append(changes, fmt.Sprintf("Set message template on Text node '%s'.", lbl))
			}
			if strVal(data, "variable") == "" {
				issues = append(issues, fmt.Sprintf("Text node '%s' (%s) is missing an output variable name.", lbl, id))
				data["variable"] = "text_output"
				changes = append(changes, fmt.Sprintf("Set output variable 'text_output' on Text node '%s'.", lbl))
			}

		case "code":
			codeVal := strVal(data, "value")
			if codeVal == "" {
				issues = append(issues, fmt.Sprintf("Code node '%s' (%s) has empty JavaScript source.", lbl, id))
				data["value"] = "const data = $input || {};\nreturn { ...data, processed: true };"
				changes = append(changes, fmt.Sprintf("Added safe JavaScript handler in Code node '%s'.", lbl))
			} else if strings.Contains(codeVal, "while(true)") || strings.Contains(codeVal, "while (true)") {
				issues = append(issues, fmt.Sprintf("Code node '%s' (%s) contains an infinite loop 'while(true)' causing timeout.", lbl, id))
				data["value"] = "// Repaired infinite loop by Antigravity SDK\nconst data = $input || {};\nreturn { ...data, status: 'repaired' };"
				changes = append(changes, fmt.Sprintf("Removed infinite loop 'while(true)' in Code node '%s'.", lbl))
			}
			if strVal(data, "variable") == "" {
				data["variable"] = "code_output"
				changes = append(changes, fmt.Sprintf("Set output variable 'code_output' on Code node '%s'.", lbl))
			}

		case "api":
			urlStr := strVal(data, "url")
			if urlStr == "" {
				issues = append(issues, fmt.Sprintf("REST API node '%s' (%s) is missing a target URL.", lbl, id))
				data["url"] = "https://httpbin.org/get"
				changes = append(changes, fmt.Sprintf("Configured valid endpoint URL on REST API node '%s'.", lbl))
			} else if !strings.HasPrefix(urlStr, "http://") && !strings.HasPrefix(urlStr, "https://") && !strings.HasPrefix(urlStr, "{{") {
				issues = append(issues, fmt.Sprintf("REST API node '%s' (%s) URL '%s' is missing 'https://' scheme.", lbl, id, urlStr))
				data["url"] = "https://" + urlStr
				changes = append(changes, fmt.Sprintf("Added 'https://' scheme to REST API node '%s' URL.", lbl))
			}
			if strVal(data, "variable") == "" {
				data["variable"] = "api_response"
				changes = append(changes, fmt.Sprintf("Set output variable 'api_response' on REST API node '%s'.", lbl))
			}
			if strings.EqualFold(strVal(data, "method"), "GET") && strVal(data, "payload") != "" {
				data["payload"] = ""
				changes = append(changes, fmt.Sprintf("Cleared body payload on GET REST API node '%s'.", lbl))
			}

		case "foreach":
			lv := strVal(data, "listvar")
			if lv == "" {
				issues = append(issues, fmt.Sprintf("ForEach node '%s' (%s) is missing the 'listvar' list variable binding.", lbl, id))
				data["listvar"] = "items_list"
				changes = append(changes, fmt.Sprintf("Bound list variable 'items_list' on ForEach node '%s'.", lbl))
			} else if stripped, changed := stripTemplateBracesToVarName(lv); changed {
				issues = append(issues, fmt.Sprintf("ForEach node '%s' (%s) listvar '%s' must be a bare variable name without {{...}}.", lbl, id, lv))
				data["listvar"] = stripped
				changes = append(changes, fmt.Sprintf("Stripped template braces from ForEach node '%s' listvar -> '%s'.", lbl, stripped))
			}

		case "count":
			lv := strVal(data, "listvariable")
			if stripped, changed := stripTemplateBracesToVarName(lv); changed {
				issues = append(issues, fmt.Sprintf("Count node '%s' (%s) listvariable '%s' must be a bare variable name.", lbl, id, lv))
				data["listvariable"] = stripped
				changes = append(changes, fmt.Sprintf("Stripped template braces from Count node '%s' listvariable -> '%s'.", lbl, stripped))
			}

		case "map":
			lv := strVal(data, "listvariable")
			if stripped, changed := stripTemplateBracesToVarName(lv); changed {
				issues = append(issues, fmt.Sprintf("Map node '%s' (%s) listvariable '%s' must be a bare variable name.", lbl, id, lv))
				data["listvariable"] = stripped
				changes = append(changes, fmt.Sprintf("Stripped template braces from Map node '%s' listvariable -> '%s'.", lbl, stripped))
			}
			tmplStr := strVal(data, "template")
			if reTemplateCurrent.MatchString(tmplStr) {
				issues = append(issues, fmt.Sprintf("Map node '%s' (%s) used unsupported {{.current}} variable (must use {{.value}} or item field).", lbl, id))
				data["template"] = reTemplateCurrent.ReplaceAllString(tmplStr, "{{.value}}")
				changes = append(changes, fmt.Sprintf("Replaced {{.current}} with {{.value}} on Map node '%s'.", lbl))
			}

		case "log":
			if strVal(data, "message") == "" {
				issues = append(issues, fmt.Sprintf("Log node '%s' (%s) has an empty log message.", lbl, id))
				data["message"] = "Workflow execution step log: {{.output}}"
				changes = append(changes, fmt.Sprintf("Added log message template to Log node '%s'.", lbl))
			}

		case "response":
			if strVal(data, "message") == "" {
				issues = append(issues, fmt.Sprintf("Response node '%s' (%s) has an empty response payload.", lbl, id))
				data["message"] = "{\"status\": \"ok\", \"data\": \"{{.output}}\"}"
				changes = append(changes, fmt.Sprintf("Added JSON response template to Response node '%s'.", lbl))
			}
		}

		if fixedFields := normalizeNodeTemplateData(nt, data); len(fixedFields) > 0 {
			issues = append(issues, fmt.Sprintf("Node '%s' (%s) referenced template variable(s) without leading '.' in %s (must use {{.var}}).", lbl, id, strings.Join(fixedFields, ", ")))
			changes = append(changes, fmt.Sprintf("Added leading '.' to template variable(s) on node '%s' (%s).", lbl, strings.Join(fixedFields, ", ")))
		}

		if id != "0" && nt != "stickyNote" && nt != "visualGroup" {
			lastNodeID = id
		}
	}

	// 3. Check edges for invalid condition sourceHandle or disconnected nodes
	incomingCount := make(map[string]int)
	for _, e := range rawEdges {
		src := strVal(e, "source")
		tgt := strVal(e, "target")
		if tgt != "" {
			incomingCount[tgt]++
		}
		if srcNode, ok := nodeIDs[src]; ok {
			if strVal(srcNode, "nodetype") == "condition" {
				sh := strVal(e, "sourceHandle", "sourcehandle")
				if sh != "True" && sh != "False" {
					issues = append(issues, fmt.Sprintf("Outgoing edge from Condition node '%s' to '%s' had invalid sourceHandle '%s' (must be 'True' or 'False').", src, tgt, sh))
					e["sourceHandle"] = "True"
					changes = append(changes, fmt.Sprintf("Fixed edge sourceHandle from Condition node '%s' to 'True'.", src))
				}
			}
		}
	}

	// Connect any orphan action nodes
	prevConnectableID := "0"
	for _, n := range rawNodes {
		id := strVal(n, "id")
		nt := strVal(n, "nodetype", "nodeType")
		if id == "0" || nt == "stickyNote" || nt == "visualGroup" {
			continue
		}
		if incomingCount[id] == 0 {
			lbl := strVal(n, "label")
			if lbl == "" {
				lbl = nt
			}
			issues = append(issues, fmt.Sprintf("Node '%s' (%s) was disconnected with no incoming edge.", lbl, id))
			srcHandle := "output"
			if prevNode, ok := nodeIDs[prevConnectableID]; ok && strVal(prevNode, "nodetype") == "condition" {
				srcHandle = "True"
			}
			rawEdges = append(rawEdges, map[string]interface{}{
				"id":           fmt.Sprintf("edge-%s-%s", prevConnectableID, id),
				"source":       prevConnectableID,
				"target":       id,
				"sourceHandle": srcHandle,
				"targetHandle": "input",
				"type":         "custom",
				"animated":     true,
			})
			changes = append(changes, fmt.Sprintf("Connected orphan node '%s' (%s) to '%s'.", lbl, id, prevConnectableID))
		}
		prevConnectableID = id
	}

	// 4. Honor user request to add a node while fixing/updating the workflow
	lowerMsg := strings.ToLower(userMsg)
	if strings.Contains(lowerMsg, "add") && (strings.Contains(lowerMsg, "log") || strings.Contains(lowerMsg, "logging")) {
		newID := "node-log-" + uuid.NewString()[:6]
		rawNodes = append(rawNodes, map[string]interface{}{
			"id":       newID,
			"nodetype": "log",
			"label":    "Audit Log",
			"position": map[string]interface{}{"x": maxX + 280, "y": 220},
			"data":     map[string]interface{}{"message": "Workflow step output: {{.output}}"},
		})
		rawEdges = append(rawEdges, map[string]interface{}{
			"id":           fmt.Sprintf("edge-%s-%s", lastNodeID, newID),
			"source":       lastNodeID,
			"target":       newID,
			"sourceHandle": "output",
			"targetHandle": "input",
			"type":         "custom",
			"animated":     true,
		})
		changes = append(changes, "Added and connected an Audit Log node at the end of the workflow.")
	} else if strings.Contains(lowerMsg, "add") && strings.Contains(lowerMsg, "response") {
		newID := "node-resp-" + uuid.NewString()[:6]
		rawNodes = append(rawNodes, map[string]interface{}{
			"id":       newID,
			"nodetype": "response",
			"label":    "Webhook Response",
			"position": map[string]interface{}{"x": maxX + 280, "y": 220},
			"data":     map[string]interface{}{"message": "{\"status\": \"ok\", \"result\": \"{{.output}}\"}"},
		})
		rawEdges = append(rawEdges, map[string]interface{}{
			"id":           fmt.Sprintf("edge-%s-%s", lastNodeID, newID),
			"source":       lastNodeID,
			"target":       newID,
			"sourceHandle": "output",
			"targetHandle": "input",
			"type":         "custom",
			"animated":     true,
		})
		changes = append(changes, "Added and connected a Webhook Response node.")
	} else if strings.Contains(lowerMsg, "sticky") || strings.Contains(lowerMsg, "note") || strings.Contains(lowerMsg, "document") {
		newID := "node-note-" + uuid.NewString()[:6]
		rawNodes = append(rawNodes, map[string]interface{}{
			"id":         newID,
			"nodetype":   "stickyNote",
			"label":      "Sticky Note",
			"position":   map[string]interface{}{"x": 100, "y": 20},
			"dimensions": map[string]interface{}{"width": 280, "height": 150},
			"data": map[string]interface{}{
				"name":     "Architecture Documentation",
				"message":  "Workflow audited and documented by Antigravity SDK.",
				"template": "#fef08a",
			},
		})
		changes = append(changes, "Added a Sticky Note with workflow documentation.")
	}

	wf["nodesList"] = rawNodes
	wf["edgesList"] = rawEdges

	existingID := strVal(wf, "id")
	isNew := false
	if v, ok := wf["isnew"].(bool); ok {
		isNew = v
	}
	normalized := NormalizeWorkflow(wf, existingID, isNew)
	return issues, normalized, changes
}

// SynthesizeWorkflowFromPrompt builds a complete Floowsynk workflow DAG from a user's
// natural language process description when running in local/offline graph engine mode.
func SynthesizeWorkflowFromPrompt(prompt string, configuredConns []db.Connection, declinedConnectors []string) (map[string]interface{}, []string) {
	lower := strings.ToLower(prompt)
	wfID := uuid.NewString()
	steps := make([]string, 0)

	// 1. Determine trigger type
	startType := "defaultnode"
	wfType := "default"
	startData := map[string]interface{}{}
	if strings.Contains(lower, "webhook") || strings.Contains(lower, "http") || strings.Contains(lower, "endpoint") || strings.Contains(lower, "request") {
		startType = "webhook"
		wfType = "webhook"
		startData = map[string]interface{}{"value": ""}
		steps = append(steps, "Configured HTTP Webhook Trigger node (id='0')")
	} else if strings.Contains(lower, "schedule") || strings.Contains(lower, "interval") || strings.Contains(lower, "every ") || strings.Contains(lower, "cron") || strings.Contains(lower, "daily") || strings.Contains(lower, "hourly") {
		startType = "interval"
		wfType = "interval"
		startData = map[string]interface{}{
			"type":     "minutes",
			"interval": 15,
			"weeks": map[string]interface{}{
				"type":          2,
				"boolitemsList": []bool{true, true, true, true, true, true, true},
			},
		}
		steps = append(steps, "Configured Scheduled Interval Trigger node (every 15 minutes)")
	} else if strings.Contains(lower, "event") {
		startType = "events"
		wfType = "events"
		startData = map[string]interface{}{"name": "process.event"}
		steps = append(steps, "Configured Event Trigger node (id='0')")
	} else {
		steps = append(steps, "Configured Manual Start Trigger node (id='0')")
	}

	nodes := []map[string]interface{}{
		{
			"id":          "0",
			"nodetype":    startType,
			"label":       "",
			"draggable":   false,
			"position":    map[string]interface{}{"x": 100, "y": 240},
			"inputsList":  []string{},
			"outputsList": []string{"output"},
			"data":        startData,
		},
	}
	edges := make([]map[string]interface{}, 0)

	xPos := 400
	prevID := "0"
	nodeIdx := 1

	addLinearNode := func(nodetype string, label string, data map[string]interface{}, stepDesc string) string {
		id := fmt.Sprintf("node-%d", nodeIdx)
		nodeIdx++
		nodes = append(nodes, map[string]interface{}{
			"id":       id,
			"nodetype": nodetype,
			"label":    label,
			"position": map[string]interface{}{"x": xPos, "y": 240},
			"data":     data,
		})
		edges = append(edges, map[string]interface{}{
			"id":           fmt.Sprintf("edge-%s-%s", prevID, id),
			"source":       prevID,
			"target":       id,
			"sourceHandle": "output",
			"targetHandle": "input",
			"type":         "custom",
			"animated":     true,
		})
		xPos += 300
		prevID = id
		steps = append(steps, stepDesc)
		return id
	}

	// Add initial GUID or Text capture (use 'text' instead of 'setVariable' for dynamic {{.input}} templates)
	if strings.Contains(lower, "uuid") || strings.Contains(lower, "guid") {
		addLinearNode("getGuid", "Generate Request ID", map[string]interface{}{
			"variable": "request_id",
		}, "Added Get Guid node to generate unique 'request_id'")
	} else {
		addLinearNode("text", "Capture Input Payload", map[string]interface{}{
			"message":  "{{.input}}",
			"variable": "payload_data",
		}, "Added Text node to format initial '{{.input}}' into 'payload_data'")
	}

	// Check for JavaScript / Transformation / Parsing
	if strings.Contains(lower, "transform") || strings.Contains(lower, "javascript") || strings.Contains(lower, "code") || strings.Contains(lower, "script") || strings.Contains(lower, "parse") || strings.Contains(lower, "validate") || strings.Contains(lower, "process") {
		addLinearNode("code", "Transform & Validate Data", map[string]interface{}{
			"value":    "// Transform and validate incoming payload\nconst payload = $input || {};\nreturn {\n  ...payload,\n  validated: true,\n  processedAt: new Date().toISOString()\n};",
			"variable": "transformed_data",
		}, "Added JavaScript Code node to validate and transform payload")
	}

	// Check for Math calculation
	if strings.Contains(lower, "calculate") || strings.Contains(lower, "multiply") || strings.Contains(lower, "discount") || strings.Contains(lower, "tax") || strings.Contains(lower, "sum") {
		addLinearNode("math", "Compute Numeric Value", map[string]interface{}{
			"expression": "{{.amount}} * 1.1",
			"variable":   "calculated_total",
		}, "Added Math node to evaluate arithmetic expression")
	}

	// Check for RAG / AI / Knowledge Base
	if strings.Contains(lower, "rag") || strings.Contains(lower, "knowledge") || strings.Contains(lower, "document") || strings.Contains(lower, "summarize") {
		addLinearNode("rag", "AI RAG Knowledge Query", map[string]interface{}{
			"ragconnectionid": "",
			"ragprompt":       "{{.input}}",
			"ragtopk":         3,
			"ragsystemprompt": "Answer concisely based on the retrieved context.",
			"ragoutputvar":    "rag_answer",
		}, "Added AI RAG Query node to retrieve and summarize knowledge base context")
	}

	// Check for REST API call
	if strings.Contains(lower, "api") || strings.Contains(lower, "fetch") || strings.Contains(lower, "external") || strings.Contains(lower, "endpoint") {
		method := "GET"
		payload := ""
		if strings.Contains(lower, "post") || strings.Contains(lower, "send") || strings.Contains(lower, "submit") || strings.Contains(lower, "create") {
			method = "POST"
			payload = "{\"input\": \"{{.output}}\"}"
		}
		addLinearNode("api", "Call External REST API", map[string]interface{}{
			"url":      "https://httpbin.org/" + strings.ToLower(method),
			"method":   method,
			"payload":  payload,
			"variable": "api_response",
		}, fmt.Sprintf("Added REST API (%s) node to communicate with external service", method))
	}

	// Check for 3rd-party Connectors using real templates and configured connections
	mentionedConns := DetectMentionedConnectors(prompt)
	declinedSet := make(map[string]bool)
	for _, d := range declinedConnectors {
		declinedSet[strings.TrimSpace(strings.ToLower(d))] = true
	}
	connByConnectorID := make(map[string]db.Connection)
	for _, c := range configuredConns {
		if _, ok := connByConnectorID[c.ConnectorID]; !ok {
			connByConnectorID[c.ConnectorID] = c
		}
	}

	for _, tmpl := range mentionedConns {
		bestAct, payloadMap := BestActionForPrompt(tmpl, prompt)
		if declinedSet[strings.ToLower(tmpl.ID)] {
			// User explicitly opted out of connector setup -> use REST API node
			apiMethod := bestAct.Method
			if apiMethod == "" {
				apiMethod = "POST"
			}
			apiURL := strings.TrimRight(tmpl.BaseURL, "/") + bestAct.Path
			if apiURL == "" {
				apiURL = "https://httpbin.org/post"
			}
			payloadStr := ""
			if apiMethod != "GET" {
				if b, err := json.Marshal(payloadMap); err == nil {
					payloadStr = string(b)
				}
			}
			addLinearNode("api", fmt.Sprintf("%s REST API", tmpl.Name), map[string]interface{}{
				"url":      apiURL,
				"method":   apiMethod,
				"payload":  payloadStr,
				"variable": tmpl.ID + "_api_response",
			}, fmt.Sprintf("Added REST API (%s) node for %s", apiMethod, tmpl.Name))
			continue
		}

		if conn, ok := connByConnectorID[tmpl.ID]; ok {
			payloadStr := "{}"
			if b, err := json.Marshal(payloadMap); err == nil {
				payloadStr = string(b)
			}
			actLabel := bestAct.Name
			if actLabel == "" {
				actLabel = "Integration"
			}
			addLinearNode("connector", fmt.Sprintf("%s: %s", tmpl.Name, actLabel), map[string]interface{}{
				"listvar":  conn.ID,
				"type":     bestAct.ID,
				"payload":  payloadStr,
				"variable": tmpl.ID + "_response",
			}, fmt.Sprintf("Added %s 3rd-Party Connector node (%s)", tmpl.Name, bestAct.ID))
		}
	}

	// Check for Condition branching
	if strings.Contains(lower, "if ") || strings.Contains(lower, "condition") || strings.Contains(lower, "check") || strings.Contains(lower, "when ") || strings.Contains(lower, "branch") || strings.Contains(lower, ">") || strings.Contains(lower, "<") {
		condID := fmt.Sprintf("node-%d", nodeIdx)
		nodeIdx++
		nodes = append(nodes, map[string]interface{}{
			"id":          condID,
			"nodetype":    "condition",
			"label":       "Evaluate Condition",
			"position":    map[string]interface{}{"x": xPos, "y": 240},
			"outputsList": []string{"True", "False"},
			"data": map[string]interface{}{
				"expression": "1 == 1",
			},
		})
		edges = append(edges, map[string]interface{}{
			"id":           fmt.Sprintf("edge-%s-%s", prevID, condID),
			"source":       prevID,
			"target":       condID,
			"sourceHandle": "output",
			"targetHandle": "input",
			"type":         "custom",
			"animated":     true,
		})
		xPos += 300

		trueID := fmt.Sprintf("node-%d", nodeIdx)
		nodeIdx++
		nodes = append(nodes, map[string]interface{}{
			"id":       trueID,
			"nodetype": "log",
			"label":    "On Condition True",
			"position": map[string]interface{}{"x": xPos, "y": 130},
			"data": map[string]interface{}{
				"message": "Condition matched (True): {{.output}}",
			},
		})
		edges = append(edges, map[string]interface{}{
			"id":           fmt.Sprintf("edge-%s-%s-true", condID, trueID),
			"source":       condID,
			"target":       trueID,
			"sourceHandle": "True",
			"targetHandle": "input",
			"type":         "custom",
			"animated":     true,
		})

		falseID := fmt.Sprintf("node-%d", nodeIdx)
		nodeIdx++
		nodes = append(nodes, map[string]interface{}{
			"id":       falseID,
			"nodetype": "log",
			"label":    "On Condition False",
			"position": map[string]interface{}{"x": xPos, "y": 360},
			"data": map[string]interface{}{
				"message": "Condition did not match (False): {{.output}}",
			},
		})
		edges = append(edges, map[string]interface{}{
			"id":           fmt.Sprintf("edge-%s-%s-false", condID, falseID),
			"source":       condID,
			"target":       falseID,
			"sourceHandle": "False",
			"targetHandle": "input",
			"type":         "custom",
			"animated":     true,
		})
		xPos += 300
		prevID = trueID
		steps = append(steps, "Added Condition branching node with True and False execution paths")
	} else {
		addLinearNode("log", "Log Execution Result", map[string]interface{}{
			"message": "Workflow processed successfully: {{.output}}",
		}, "Added Logging node for replay audit visibility")
	}

	// Only add Webhook Response node in webhook-triggered workflows
	if wfType == "webhook" {
		addLinearNode("response", "Return Webhook Response", map[string]interface{}{
			"message": "{\"status\": \"success\", \"result\": {{toJSON .output}}}",
		}, "Added Webhook Response node to return structured JSON payload")
	}

	// Derive clean title from prompt
	title := strings.TrimSpace(prompt)
	if len(title) > 48 {
		title = title[:48] + "..."
	}
	if title == "" {
		title = "Antigravity Automated Process"
	} else {
		title = strings.ToUpper(title[:1]) + title[1:]
	}

	rawWf := map[string]interface{}{
		"id":          wfID,
		"name":        title,
		"description": prompt,
		"type":        wfType,
		"tagsList":    []string{"antigravity", wfType},
		"nodesList":   nodes,
		"edgesList":   edges,
	}

	norm := NormalizeWorkflow(rawWf, wfID, true)
	LayoutWorkflowGraph(norm)
	return norm, steps
}
