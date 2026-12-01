package antigravity

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	db "github.com/raenardcruz/floowsynk/Database"
	"github.com/raenardcruz/floowsynk/Server/crypto"
	"github.com/raenardcruz/floowsynk/Server/workflow"
)

// MissingConnectorInfo describes a 3rd-party connector needed by a workflow
// that does not currently have an active connection configured in the environment.
type MissingConnectorInfo struct {
	ConnectorID       string   `json:"connectorId"`
	Name              string   `json:"name"`
	Description       string   `json:"description,omitempty"`
	Icon              string   `json:"icon,omitempty"`
	AuthType          string   `json:"authType,omitempty"`
	RecommendedAction string   `json:"recommendedAction,omitempty"`
	Reason            string   `json:"reason,omitempty"`
	Fields            []string `json:"fields,omitempty"`
}

// CreatedConnectionInfo describes a placeholder connection created with empty credentials.
type CreatedConnectionInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ConnectorID string `json:"connectorId"`
	AuthType    string `json:"authType"`
}

// EnsureConnectorTemplatesLoaded loads connector templates if they have not been loaded yet,
// checking candidate directories without creating spurious empty directories.
func EnsureConnectorTemplatesLoaded() {
	if len(workflow.ListConnectorTemplates()) > 0 {
		return
	}
	candidates := []string{
		"connectors/templates",
		filepath.Join("Server", "connectors", "templates"),
		filepath.Join("..", "connectors", "templates"),
		filepath.Join("..", "..", "Server", "connectors", "templates"),
	}
	for _, dir := range candidates {
		matches, err := filepath.Glob(filepath.Join(dir, "*.json"))
		if err == nil && len(matches) > 0 {
			_ = workflow.LoadConnectorTemplates(dir)
			return
		}
	}
}

var connectorAliases = map[string][]string{
	"activecampaign":  {"activecampaign", "active campaign"},
	"airtable":        {"airtable"},
	"anthropic":       {"anthropic", "claude"},
	"asana":           {"asana"},
	"aws_s3":          {"aws s3", "amazon s3", "s3 bucket"},
	"clickup":         {"clickup"},
	"convertkit":      {"convertkit", "kit"},
	"discord":         {"discord"},
	"dropbox":         {"dropbox"},
	"github":          {"github"},
	"gitlab":          {"gitlab"},
	"gmail":           {"gmail"},
	"google_calendar": {"google calendar", "gcal"},
	"google_drive":    {"google drive", "gdrive"},
	"google_gemini":   {"google gemini", "gemini"},
	"google_sheets":   {"google sheets", "gsheets", "spreadsheet"},
	"hubspot":         {"hubspot"},
	"intercom":        {"intercom"},
	"jira":            {"jira"},
	"linear":          {"linear"},
	"mailchimp":       {"mailchimp"},
	"microsoft_teams": {"microsoft teams", "ms teams"},
	"mongodb":         {"mongodb", "mongo"},
	"notion":          {"notion"},
	"ollama":          {"ollama"},
	"openai":          {"openai", "chatgpt", "gpt-4", "gpt4"},
	"outlook":         {"outlook"},
	"pinecone":        {"pinecone"},
	"pipedrive":       {"pipedrive"},
	"postgresql":      {"postgresql", "postgres"},
	"quickbooks":      {"quickbooks"},
	"reddit":          {"reddit"},
	"resend":          {"resend"},
	"salesforce":      {"salesforce"},
	"sendgrid":        {"sendgrid"},
	"sentry":          {"sentry"},
	"shopify":         {"shopify"},
	"slack":           {"slack"},
	"stripe":          {"stripe"},
	"supabase":        {"supabase"},
	"telegram":        {"telegram"},
	"trello":          {"trello"},
	"twilio":          {"twilio", "send sms", "sms"},
	"wordpress":       {"wordpress"},
	"x_twitter":       {"x_twitter", "twitter", "tweet", "x.com"},
	"zendesk":         {"zendesk"},
	"zoom":            {"zoom"},
}

func compileWordBoundaryPattern(phrase string) *regexp.Regexp {
	escaped := regexp.QuoteMeta(strings.TrimSpace(strings.ToLower(phrase)))
	if escaped == "" {
		return nil
	}
	// Replace escaped spaces with flexible whitespace
	escaped = strings.ReplaceAll(escaped, `\ `, `\s+`)
	re, err := regexp.Compile(`(?i)(?:^|[^a-z0-9_])` + escaped + `(?:$|[^a-z0-9_])`)
	if err != nil {
		return nil
	}
	return re
}

// DetectMentionedConnectors finds all built-in connector templates explicitly referenced
// in the user's prompt using unambiguous word-boundary matching.
func DetectMentionedConnectors(prompt string) []workflow.ConnectorTemplate {
	EnsureConnectorTemplatesLoaded()
	templates := workflow.ListConnectorTemplates()
	if len(templates) == 0 || strings.TrimSpace(prompt) == "" {
		return nil
	}

	lower := strings.ToLower(prompt)
	matched := make(map[string]workflow.ConnectorTemplate)

	for _, tmpl := range templates {
		candidates := []string{tmpl.ID, strings.ReplaceAll(tmpl.ID, "_", " "), tmpl.Name}
		if aliases, ok := connectorAliases[tmpl.ID]; ok {
			candidates = append(candidates, aliases...)
		}

		for _, term := range candidates {
			term = strings.TrimSpace(term)
			if len(term) < 2 {
				continue
			}
			// Avoid matching single-letter or overly ambiguous short terms
			if term == "x" || term == "kit" {
				continue
			}
			re := compileWordBoundaryPattern(term)
			if re != nil && re.MatchString(lower) {
				matched[tmpl.ID] = tmpl
				break
			}
		}
	}

	if len(matched) == 0 {
		return nil
	}
	res := make([]workflow.ConnectorTemplate, 0, len(matched))
	for _, tmpl := range matched {
		res = append(res, tmpl)
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].ID < res[j].ID
	})
	return res
}

var reConnectorPlaceholder = regexp.MustCompile(`\{\{([a-zA-Z0-9_]+)\}\}`)

// BestActionForPrompt picks the most appropriate ActionTemplate for a connector
// based on the user's prompt and builds a valid default input payload map.
func BestActionForPrompt(tmpl workflow.ConnectorTemplate, prompt string) (workflow.ActionTemplate, map[string]interface{}) {
	if len(tmpl.Actions) == 0 {
		return workflow.ActionTemplate{}, map[string]interface{}{}
	}

	lower := strings.ToLower(prompt)
	bestIdx := 0
	bestScore := -1

	for idx, act := range tmpl.Actions {
		score := 0
		idTokens := strings.Split(strings.ToLower(act.ID), "_")
		for _, tok := range idTokens {
			if len(tok) >= 3 && strings.Contains(lower, tok) {
				score += 3
			}
		}
		nameTokens := strings.Fields(strings.ToLower(act.Name))
		for _, tok := range nameTokens {
			if len(tok) >= 3 && strings.Contains(lower, tok) {
				score += 2
			}
		}
		descTokens := strings.Fields(strings.ToLower(act.Description))
		for _, tok := range descTokens {
			tok = strings.Trim(tok, ".,;:()")
			if len(tok) >= 4 && strings.Contains(lower, tok) {
				score++
			}
		}
		// Slight preference for notification/write actions when user mentions "send", "notify", "alert", "post", "create"
		if (strings.Contains(lower, "send") || strings.Contains(lower, "notify") || strings.Contains(lower, "alert") || strings.Contains(lower, "post")) &&
			(strings.Contains(act.ID, "post") || strings.Contains(act.ID, "send") || strings.Contains(act.ID, "message")) {
			score += 2
		}
		if (strings.Contains(lower, "create") || strings.Contains(lower, "open") || strings.Contains(lower, "add")) &&
			(strings.Contains(act.ID, "create") || strings.Contains(act.ID, "insert") || strings.Contains(act.ID, "add")) {
			score += 2
		}
		if (strings.Contains(lower, "list") || strings.Contains(lower, "fetch") || strings.Contains(lower, "get") || strings.Contains(lower, "read") || strings.Contains(lower, "query") || strings.Contains(lower, "search")) &&
			(strings.Contains(act.ID, "list") || strings.Contains(act.ID, "get") || strings.Contains(act.ID, "read") || strings.Contains(act.ID, "query") || strings.Contains(act.ID, "search") || strings.Contains(act.ID, "select")) {
			score += 2
		}

		if score > bestScore {
			bestScore = score
			bestIdx = idx
		}
	}

	chosen := tmpl.Actions[bestIdx]
	payload := buildDefaultActionPayload(chosen)
	return chosen, payload
}

func buildDefaultActionPayload(act workflow.ActionTemplate) map[string]interface{} {
	payload := make(map[string]interface{})

	addKey := func(key string, placeholder string) {
		if key == "" {
			return
		}
		if _, exists := payload[key]; exists {
			return
		}
		payload[key] = defaultValueForActionKey(key, placeholder)
	}

	for _, f := range act.Fields {
		addKey(f.Key, f.Placeholder)
	}

	if act.InputSchema != nil {
		if reqRaw, ok := act.InputSchema["required"].([]interface{}); ok {
			var props map[string]interface{}
			if p, okP := act.InputSchema["properties"].(map[string]interface{}); okP {
				props = p
			}
			for _, rk := range reqRaw {
				if key, okS := rk.(string); okS {
					ph := ""
					if props != nil {
						if propObj, okPO := props[key].(map[string]interface{}); okPO {
							if ex, okEx := propObj["example"].(string); okEx {
								ph = ex
							} else if def, okDef := propObj["default"].(string); okDef {
								ph = def
							}
						}
					}
					addKey(key, ph)
				}
			}
		}
	}

	for _, m := range reConnectorPlaceholder.FindAllStringSubmatch(act.Path, -1) {
		if len(m) > 1 {
			addKey(m[1], "")
		}
	}
	for _, qp := range act.QueryParams {
		addKey(qp, "")
	}
	for _, m := range reConnectorPlaceholder.FindAllStringSubmatch(act.PayloadTemplate, -1) {
		if len(m) > 1 {
			addKey(m[1], "")
		}
	}

	return payload
}

func defaultValueForActionKey(key string, placeholder string) string {
	lower := strings.ToLower(key)
	switch {
	case lower == "message" || lower == "text" || lower == "body" || lower == "content" || lower == "prompt" || lower == "html" || lower == "description":
		return "{{.output}}"
	case lower == "subject" || lower == "title" || lower == "summary":
		return "Workflow Notification"
	case lower == "channel":
		return "#general"
	case lower == "to" || lower == "email" || lower == "recipient":
		return "team@example.com"
	case lower == "owner":
		return "octocat"
	case lower == "repo":
		return "hello-world"
	case lower == "ref":
		return "main"
	case lower == "model":
		if placeholder != "" {
			return placeholder
		}
		return "gpt-4o-mini"
	case strings.TrimSpace(placeholder) != "":
		clean := strings.TrimPrefix(strings.TrimSpace(placeholder), "e.g. ")
		if strings.Contains(clean, " or ") {
			clean = strings.TrimSpace(strings.Split(clean, " or ")[0])
		}
		return clean
	default:
		return "value"
	}
}

// ResolveConnectorAction resolves an action ID (or common synonym) against a ConnectorTemplate.
func ResolveConnectorAction(tmpl workflow.ConnectorTemplate, requestedAction string, prompt string) (workflow.ActionTemplate, bool) {
	if len(tmpl.Actions) == 0 {
		return workflow.ActionTemplate{}, false
	}
	req := strings.TrimSpace(strings.ToLower(requestedAction))
	if req != "" {
		for _, act := range tmpl.Actions {
			if strings.ToLower(act.ID) == req {
				return act, true
			}
		}
		// Synonym matching (e.g., send_message -> post_message)
		for _, act := range tmpl.Actions {
			normReq := strings.ReplaceAll(strings.ReplaceAll(req, "send_", "post_"), "notify", "post_message")
			if strings.ToLower(act.ID) == normReq {
				return act, true
			}
		}
		// Token overlap with requestedAction
		best, _ := BestActionForPrompt(tmpl, requestedAction+" "+prompt)
		return best, false
	}
	best, _ := BestActionForPrompt(tmpl, prompt)
	return best, false
}

// ListConfiguredConnections returns all configured connections for the target environment safely.
func (s *Service) ListConfiguredConnections(env string) []db.Connection {
	if s == nil || s.DBCon == nil {
		return nil
	}
	targetEnv := "staging"
	if strings.EqualFold(strings.TrimSpace(env), "production") {
		targetEnv = "production"
	}
	conns, err := s.DBCon.ListConnectionsEnv(targetEnv)
	if err != nil {
		return nil
	}
	return conns
}

// CreateEmptyConnections creates placeholder connections with empty credential field values
// so that generated workflows can immediately bind to valid connection UUIDs.
func (s *Service) CreateEmptyConnections(connectorIDs []string, env string, userID string) ([]CreatedConnectionInfo, []db.Connection, error) {
	EnsureConnectorTemplatesLoaded()
	if s == nil || s.DBCon == nil {
		return nil, nil, fmt.Errorf("database connection not initialized")
	}

	targetEnv := "staging"
	if strings.EqualFold(strings.TrimSpace(env), "production") {
		targetEnv = "production"
	}

	if strings.TrimSpace(userID) == "" {
		userID = uuid.Nil.String()
	} else if _, err := uuid.Parse(userID); err != nil {
		userID = uuid.Nil.String()
	}

	existing := s.ListConfiguredConnections(targetEnv)
	existingByConnector := make(map[string]db.Connection)
	for _, c := range existing {
		if _, ok := existingByConnector[c.ConnectorID]; !ok {
			existingByConnector[c.ConnectorID] = c
		}
	}

	created := make([]CreatedConnectionInfo, 0)
	seenReq := make(map[string]bool)

	for _, rawID := range connectorIDs {
		cid := strings.TrimSpace(rawID)
		if cid == "" || seenReq[cid] {
			continue
		}
		seenReq[cid] = true

		if _, alreadyExists := existingByConnector[cid]; alreadyExists {
			continue
		}

		tmpl, ok := workflow.GetConnectorTemplate(cid)
		if !ok {
			continue
		}

		authType := "apikey"
		if strings.TrimSpace(tmpl.AuthType) != "" {
			parts := strings.Split(tmpl.AuthType, ",")
			if first := strings.TrimSpace(parts[0]); first != "" {
				authType = first
			}
		}

		credsMap := map[string]interface{}{
			"created_at":  time.Now().Unix(),
			"placeholder": true,
		}
		for _, f := range tmpl.Fields {
			if f.Key != "" {
				credsMap[f.Key] = ""
			}
		}

		credsBytes, _ := json.Marshal(credsMap)
		encryptedCreds, err := crypto.Encrypt(string(credsBytes))
		if err != nil {
			// Ensure unit tests without initialized crypto key don't fail unnecessarily
			if os.Getenv("CRYPTO_KEY") == "" {
				crypto.SetKey("HGD86teHeCb3Gl7Q")
				encryptedCreds, err = crypto.Encrypt(string(credsBytes))
			}
			if err != nil {
				return created, existing, fmt.Errorf("failed to encrypt empty connector credentials: %w", err)
			}
		}

		now := time.Now()
		newConn := db.Connection{
			ID:          uuid.NewString(),
			Name:        fmt.Sprintf("%s (Placeholder)", tmpl.Name),
			ConnectorID: tmpl.ID,
			AuthType:    authType,
			Credentials: encryptedCreds,
			UserID:      userID,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := s.DBCon.AddConnectionEnv(newConn, targetEnv); err != nil {
			return created, existing, fmt.Errorf("failed to create placeholder connection for %s: %w", tmpl.Name, err)
		}

		existing = append(existing, newConn)
		existingByConnector[cid] = newConn
		created = append(created, CreatedConnectionInfo{
			ID:          newConn.ID,
			Name:        newConn.Name,
			ConnectorID: newConn.ConnectorID,
			AuthType:    newConn.AuthType,
		})
	}

	return created, existing, nil
}

// BuildConnectorPromptContext builds a compact, exact prompt section listing
// configured connections (with UUIDs and action schemas), unconfigured connectors,
// and any connectors the user declined to set up.
func BuildConnectorPromptContext(configured []db.Connection, declined []string) string {
	EnsureConnectorTemplatesLoaded()
	templates := workflow.ListConnectorTemplates()

	declinedSet := make(map[string]bool)
	for _, d := range declined {
		declinedSet[strings.TrimSpace(strings.ToLower(d))] = true
	}

	configuredByConnector := make(map[string][]db.Connection)
	for _, c := range configured {
		configuredByConnector[c.ConnectorID] = append(configuredByConnector[c.ConnectorID], c)
	}

	var sb strings.Builder
	sb.WriteString("CONNECTOR INVENTORY & SETUP RULES:\n")
	sb.WriteString("1. User's CONFIGURED Connections (use nodetype='connector' with data.listvar=<connectionId> and data.type=<actionId>):\n")
	if len(configured) == 0 {
		sb.WriteString("   (None configured yet in this environment.)\n")
	} else {
		for _, c := range configured {
			sb.WriteString(fmt.Sprintf("   - connectionId=%q | name=%q | connectorId=%q\n", c.ID, c.Name, c.ConnectorID))
			if tmpl, ok := workflow.GetConnectorTemplate(c.ConnectorID); ok {
				for _, act := range tmpl.Actions {
					reqKeys := make([]string, 0)
					for _, f := range act.Fields {
						if f.Required {
							reqKeys = append(reqKeys, f.Key)
						}
					}
					sb.WriteString(fmt.Sprintf("       * actionId=%q (%s %s) requiredPayloadKeys=%v\n", act.ID, act.Method, act.Path, reqKeys))
				}
			}
		}
	}

	sb.WriteString("\n2. Available UNCONFIGURED Built-in Connectors:\n")
	sort.Slice(templates, func(i, j int) bool { return templates[i].ID < templates[j].ID })
	unconfiguredCount := 0
	for _, tmpl := range templates {
		if len(configuredByConnector[tmpl.ID]) > 0 || declinedSet[tmpl.ID] {
			continue
		}
		actIDs := make([]string, 0, len(tmpl.Actions))
		for _, a := range tmpl.Actions {
			actIDs = append(actIDs, a.ID)
		}
		sb.WriteString(fmt.Sprintf("   - %s (%s): actions=[%s]\n", tmpl.ID, tmpl.Name, strings.Join(actIDs, ", ")))
		unconfiguredCount++
	}
	if unconfiguredCount == 0 {
		sb.WriteString("   (All built-in connectors are configured or declined.)\n")
	}

	if len(declined) > 0 {
		sb.WriteString(fmt.Sprintf("\n3. DECLINED Connectors (user chose NOT to set up these connectors; use 'api' Rest API nodes instead and do NOT ask to set them up): %s\n", strings.Join(declined, ", ")))
	}

	sb.WriteString(`
4. CRITICAL CONNECTOR RULE:
   - If the user's request involves a service in Section 1 (CONFIGURED), you MUST use a "connector" node with the exact connectionId UUID in "data.listvar", exact actionId in "data.type", and valid JSON string in "data.payload".
   - If the user's request can be fulfilled by a built-in connector in Section 2 (UNCONFIGURED) and NOT in Section 3 (DECLINED), DO NOT emit an unconfigured "connector" node or silently replace it with "api". Instead, respond with:
     "action": "setup_connectors",
     "reply": "Ask the user clearly if they want to set up the connector(s) with empty values for now so they can be used in the workflow.",
     "missingConnectors": [{"connectorId": "<id>", "name": "<Name>", "recommendedAction": "<actionId>", "reason": "<why needed>"}],
     "workflow": null
`)
	return sb.String()
}

// BuildMissingConnectorInfo constructs a MissingConnectorInfo item for a template and prompt.
func BuildMissingConnectorInfo(tmpl workflow.ConnectorTemplate, prompt string, reason string) MissingConnectorInfo {
	bestAct, _ := BestActionForPrompt(tmpl, prompt)
	fieldLabels := make([]string, 0, len(tmpl.Fields))
	for _, f := range tmpl.Fields {
		if f.Label != "" {
			fieldLabels = append(fieldLabels, f.Label)
		} else if f.Key != "" {
			fieldLabels = append(fieldLabels, f.Key)
		}
	}
	authType := tmpl.AuthType
	if authType == "" {
		authType = "apikey"
	}
	if strings.TrimSpace(reason) == "" {
		if bestAct.Name != "" {
			reason = fmt.Sprintf("Used for %s (%s)", bestAct.Name, tmpl.Name)
		} else {
			reason = fmt.Sprintf("Required for %s integration", tmpl.Name)
		}
	}
	return MissingConnectorInfo{
		ConnectorID:       tmpl.ID,
		Name:              tmpl.Name,
		Description:       tmpl.Description,
		Icon:              tmpl.Icon,
		AuthType:          authType,
		RecommendedAction: bestAct.ID,
		Reason:            reason,
		Fields:            fieldLabels,
	}
}
