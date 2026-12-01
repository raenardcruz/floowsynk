package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	proto "github.com/raenardcruz/floowsynk/CodeGen/go/workflow"
	DB "github.com/raenardcruz/floowsynk/Database"
	"github.com/raenardcruz/floowsynk/Server/crypto"
	m "github.com/raenardcruz/floowsynk/Server/matheval"
	"github.com/raenardcruz/floowsynk/Server/rag"
)

const (
	Info  = "info"
	Error = "error"
	Debug = "debug"
)

func (wp *WorkflowProcessor) DefaultNodeProcess(node *proto.Node) (string, error) {
	return "", nil
}

func (wp *WorkflowProcessor) SetVariableNodeProcess(node *proto.Node) (string, error) {
	name := node.Data.Name
	value := node.Data.Value
	defer func() {
		replayNode := CopyNode(node)
		replayNode.Data.Name = name
		replayNode.Data.Value = value
		wp.setVariable(*name, *value)
		wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, *value, fmt.Sprintf("Variable %s set to %v", *name, *value), true)
	}()
	return "", nil
}

func (wp *WorkflowProcessor) ConditionNodeProcess(node *proto.Node) (retVal string, err error) {
	expression := wp.populateTemplate(*node.Data.Expression, nil)
	defer func() {
		replayNode := CopyNode(node)
		replayNode.Data.Expression = &expression
		if err != nil {
			wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Condition %s failed: %v", expression, err), true)
		} else {
			wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, nil, fmt.Sprintf("Condition %s processed: %s", expression, retVal), true)
		}
	}()
	if expression == "" {
		return FALSE, errors.New("condition not found")
	}
	res, evalErr := m.EvaluateBoolean(expression)
	if evalErr != nil {
		err = evalErr
		return FALSE, err
	}
	if res {
		return TRUE, nil
	} else {
		return FALSE, nil
	}
}

func (wp *WorkflowProcessor) TextNodeProcess(node *proto.Node) (string, error) {
	text := wp.populateTemplate(*node.Data.Message, nil)
	varName := node.Data.Variable
	defer func() {
		replayNode := CopyNode(node)
		replayNode.Data.Message = &text
		replayNode.Data.Variable = varName
		wp.setVariable(*varName, text)
		wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, text, fmt.Sprintf("Text %s set to %s", *varName, text), true)
	}()
	return "", nil
}

func (wp *WorkflowProcessor) LoopNodeProcess(node *proto.Node) (string, error) {
	hasLoopHandles := wp.hasLoopOrDoneEdges(node.Id)
	loopHandle := ""
	if hasLoopHandles {
		loopHandle = "loop"
	}

	iteration := int32(0)
	if node.Data != nil && node.Data.Iteration != nil {
		iteration = *node.Data.Iteration
	}
	for i := 0; i < int(iteration); i++ {
		replayNode := CopyNode(node)
		tmpIteration := int32(i)
		replayNode.Data.Iteration = &tmpIteration
		wp.UpdateStatus(&replayNode, proto.NodeStatus_INFO, nil, fmt.Sprintf("Running Iteration %d of %d", i, iteration), true)
		if err := wp.nextProcess(node.Id, loopHandle); err != nil {
			wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error processing loop iteration %d: %v", i, err), true)
			return "", err
		}
	}
	wp.UpdateStatus(node, proto.NodeStatus_COMPLETED, nil, "Loop processed successfully", true)
	if hasLoopHandles {
		return "done", nil
	}
	return "", nil
}

func (wp *WorkflowProcessor) ForEachNodeProcess(node *proto.Node) (string, error) {
	hasLoopHandles := wp.hasLoopOrDoneEdges(node.Id)
	loopHandle := ""
	if hasLoopHandles {
		loopHandle = "loop"
	}

	if node.Data == nil || node.Data.Listvar == nil {
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, "List variable is missing", true)
		return "", errors.New("list variable is missing")
	}
	listvar := node.Data.Listvar
	listitems, _ := wp.getVariable(*listvar)

	items, ok := listitems.([]interface{})
	if !ok {
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, "List variable is not a valid List", true)
		return "", errors.New("list variable is not a valid List")
	}

	for _, item := range items {
		switch v := item.(type) {
		case string, float64, bool, KeyValue:
			replayNode := CopyNode(node)
			replayNode.Data.Listvar = listvar
			wp.UpdateStatus(&replayNode, proto.NodeStatus_INFO, v, fmt.Sprintf("Processing item %v in Foreach Loop", v), true)
			wp.setVariable(OUTPUT, v)
			if err := wp.nextProcess(node.Id, loopHandle); err != nil {
				wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error processing item %v: %v", v, err), true)
				return "", err
			}
		default:
			wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, "Invalid item type in List", true)
			return "", errors.New("invalid item type in List")
		}
	}

	wp.UpdateStatus(node, proto.NodeStatus_COMPLETED, nil, fmt.Sprintf("Foreach Loop completed for variable %s", *listvar), true)
	if hasLoopHandles {
		return "done", nil
	}
	return "", nil
}

func (wp *WorkflowProcessor) WhileNodeProcess(node *proto.Node) (string, error) {
	hasLoopHandles := wp.hasLoopOrDoneEdges(node.Id)
	loopHandle := ""
	if hasLoopHandles {
		loopHandle = "loop"
	}

	if node.Data == nil || node.Data.Expression == nil || node.Data.Limit == nil {
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, "While node data missing", true)
		return "", errors.New("while node data missing")
	}
	expression := wp.populateTemplate(*node.Data.Expression, nil)
	replayNode := CopyNode(node)
	replayNode.Data.Expression = &expression
	limit := int(*node.Data.Limit)
	cur := 0
	res, err := m.EvaluateBoolean(expression)
	if err != nil {
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error evaluating while condition '%s': %v", expression, err), true)
		return "", err
	}
	for res && cur < limit {
		iteration := int32(cur)
		replayNode.Data.Iteration = &iteration
		wp.UpdateStatus(&replayNode, proto.NodeStatus_INFO, nil, fmt.Sprintf("While Loop iteration %d with condition '%s'", cur, expression), true)
		if err := wp.nextProcess(node.Id, loopHandle); err != nil {
			wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error during While Loop iteration %d: %v", cur, err), true)
			return "", err
		}
		expression = wp.populateTemplate(*node.Data.Expression, nil)
		res, err = m.EvaluateBoolean(expression)
		if err != nil {
			wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error re-evaluating while condition '%s': %v", expression, err), true)
			return "", err
		}
		cur++
	}
	wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, nil, "While Loop completed successfully", true)
	if hasLoopHandles {
		return "done", nil
	}
	return "", nil
}

func (wp *WorkflowProcessor) ListNodeProcess(node *proto.Node) (string, error) {
	nodeDataArray := node.Data.List
	varName := *node.Data.Variable
	listItems := make([]interface{}, 0)
	defer func() {
		wp.setVariable(varName, listItems)
		wp.UpdateStatus(node, proto.NodeStatus_COMPLETED, listItems, fmt.Sprintf("List %s was populated", varName), true)
	}()
	switch nodeDataArray.Type {
	case proto.ArrayDataType_KEYVALUE:
		for _, item := range nodeDataArray.KeyValueItems {
			listItems = append(listItems, KeyValue{Key: item.Key, Value: item.Value})
		}
	case proto.ArrayDataType_STRING:
		for _, item := range nodeDataArray.StringItems {
			listItems = append(listItems, item)
		}
	case proto.ArrayDataType_INT:
		for _, item := range nodeDataArray.IntItems {
			listItems = append(listItems, item)
		}
	case proto.ArrayDataType_BOOL:
		for _, item := range nodeDataArray.BoolItems {
			listItems = append(listItems, item)
		}
	default:
		listItems = make([]interface{}, 0)
	}
	return "", nil
}

func (wp *WorkflowProcessor) ApiNodeProcess(node *proto.Node) (string, error) {
	url := ""
	if node.Data != nil && node.Data.Url != nil {
		url = wp.populateTemplate(*node.Data.Url, nil)
	}
	method := "GET"
	if node.Data != nil && node.Data.Method != nil {
		if m := strings.TrimSpace(*node.Data.Method); m != "" {
			method = m
		}
	}
	headers := make([]*proto.KeyValue, 0)
	if node.Data != nil && node.Data.Headers != nil {
		for _, h := range node.Data.Headers.KeyValueItems {
			if h == nil {
				continue
			}
			headers = append(headers, &proto.KeyValue{
				Key:   wp.populateTemplate(h.Key, nil),
				Value: wp.populateTemplate(h.Value, nil),
			})
		}
	}
	payloadStr := ""
	if node.Data != nil && node.Data.Payload != nil {
		payloadStr = wp.populateTemplate(*node.Data.Payload, nil)
	}
	variable := ""
	if node.Data != nil && node.Data.Variable != nil {
		variable = strings.TrimSpace(*node.Data.Variable)
	}
	var payload interface{}
	if payloadStr != "" && !strings.EqualFold(method, "GET") {
		if err := json.Unmarshal([]byte(payloadStr), &payload); err != nil {
			payload = payloadStr
		}
	}
	response, err := wp.makeRequest(url, method, headers, payload)
	replayNode := CopyNode(node)
	if replayNode.Data != nil {
		replayNode.Data.Url = &url
		replayNode.Data.Payload = &payloadStr
	}
	if err != nil {
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error processing API %s: %v", url, err), true)
		return "", err
	}
	if variable != "" {
		wp.setVariable(variable, response)
	}
	if response == nil {
		wp.setVariable(OUTPUT, "")
		if node.Id != "" {
			wp.setVariable(fmt.Sprintf("node_%s", node.Id), nil)
		}
	} else {
		wp.setVariable(OUTPUT, response)
	}
	wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, response, fmt.Sprintf("API %s processed successfully", url), true)
	return "", nil
}

func (wp *WorkflowProcessor) LogNodeProcess(node *proto.Node) (string, error) {
	message := wp.populateTemplate(*node.Data.Message, nil)
	defer func() {
		replayNode := CopyNode(node)
		replayNode.Data.Message = &message
		wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, nil, message, true)
	}()
	return "", nil
}

func (wp *WorkflowProcessor) GuidNodeProcess(node *proto.Node) (string, error) {
	varName := node.Data.Variable
	newGuid := generateGUID()
	defer func() {
		wp.UpdateStatus(node, proto.NodeStatus_COMPLETED, newGuid, fmt.Sprintf("GUID %s generated", newGuid), true)
	}()
	wp.setVariable(*varName, newGuid)
	return "", nil
}

func (wp *WorkflowProcessor) MathNodeProcess(node *proto.Node) (string, error) {
	expression := wp.populateTemplate(*node.Data.Expression, nil)
	varName := node.Data.Variable
	res, err := m.EvaluateNumeric(expression)
	replayNode := CopyNode(node)
	replayNode.Data.Expression = &expression
	if err != nil {
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error processing Math %s: %v", expression, err), true)
		return "", err
	}
	wp.setVariable(*varName, res)
	wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, res, fmt.Sprintf("Math %s processed successfully with a value of %f", expression, res), true)
	return "", nil
}

func (wp *WorkflowProcessor) CountNodeProcess(node *proto.Node) (string, error) {
	varName := node.Data.Variable
	listVar := node.Data.ListVariable
	count := 0
	listVarValue, ok := wp.getVariable(*listVar)
	if listSlice, isSlice := listVarValue.([]interface{}); ok && isSlice {
		count = count + len(listSlice)
	} else {
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, "List variable not found or is not a valid List", true)
		return "", errors.New("list variable not found or is not a valid List")
	}
	wp.setVariable(*varName, count)
	wp.UpdateStatus(node, proto.NodeStatus_COMPLETED, count, fmt.Sprintf("Count %s processed successfully with a value of %d", *varName, count), true)
	return "", nil
}

func (wp *WorkflowProcessor) MapNodeProcess(node *proto.Node) (string, error) {
	mappedList := make([]any, 0)
	listVar := node.Data.ListVariable
	variable := node.Data.Variable
	templateStr := node.Data.Template
	listVarValue, ok := wp.getVariable(*listVar)

	if !ok {
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, "List variable not found or is not a valid List", true)
		return "", errors.New("list variable not found or is not a valid List")
	}

	switch items := listVarValue.(type) {
	case []any:
		for _, item := range items {
			var itemMap map[string]any
			switch v := item.(type) {
			case string:
				if err := json.Unmarshal([]byte(v), &itemMap); err != nil {
					itemMap = map[string]any{"value": v}
				}
			case map[string]any:
				itemMap = v
			case float64, bool:
				itemMap = map[string]any{"value": v}
			case KeyValue:
				itemMap = map[string]any{"key": v.Key, "value": v.Value}
			default:
				wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, "invalid item type", true)
				return "", fmt.Errorf("invalid item type")
			}
			mappedItemStr := wp.populateTemplate(*templateStr, itemMap)
			var mappedItem any
			if err := json.Unmarshal([]byte(mappedItemStr), &mappedItem); err != nil {
				mappedItem = mappedItemStr
			}
			mappedList = append(mappedList, mappedItem)
		}
	default:
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, "List variable is not a valid List", true)
		return "", errors.New("list variable is not a valid List")
	}

	wp.setVariable(*variable, mappedList)
	replayNode := CopyNode(node)
	replayNode.Data.ListVariable = listVar
	replayNode.Data.Variable = variable
	replayNode.Data.Template = templateStr
	mappedListJSON, _ := json.MarshalIndent(mappedList, "", "  ")
	mappedListStr := string(mappedListJSON)
	replayNode.Data.Text = &mappedListStr
	wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, mappedList, fmt.Sprintf("Map %s processed successfully with a value of %v", *variable, mappedList), true)
	return "", nil
}

func (wp *WorkflowProcessor) ReplaceNodeProcess(node *proto.Node) (string, error) {
	text := wp.populateTemplate(*node.Data.Text, nil)
	pattern := wp.populateTemplate(*node.Data.Pattern, nil)
	replaceText := wp.populateTemplate(*node.Data.ReplaceText, nil)
	varName := node.Data.Variable
	newText, err := RegexReplaceAll(text, pattern, replaceText)
	if err != nil {
		replayNode := CopyNode(node)
		replayNode.Data.Text = &text
		replayNode.Data.Pattern = &pattern
		replayNode.Data.ReplaceText = &replaceText
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Invalid regex pattern '%s': %v", pattern, err), true)
		return "", err
	}
	defer func() {
		replayNode := CopyNode(node)
		replayNode.Data.Text = &text
		replayNode.Data.Pattern = &pattern
		replayNode.Data.ReplaceText = &replaceText
		wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, newText, fmt.Sprintf("Replace %s processed successfully with a value of %s", *varName, newText), true)
	}()
	wp.setVariable(*varName, newText)
	return "", nil
}

func (wp *WorkflowProcessor) FindAllNodeProcess(node *proto.Node) (string, error) {
	text := wp.populateTemplate(*node.Data.Text, nil)
	pattern := wp.populateTemplate(*node.Data.Pattern, nil)
	varName := node.Data.Variable
	re, err := regexp.Compile(pattern)
	if err != nil {
		replayNode := CopyNode(node)
		replayNode.Data.Text = &text
		replayNode.Data.Pattern = &pattern
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Invalid regex pattern '%s': %v", pattern, err), true)
		return "", err
	}
	matches := re.FindAllString(text, -1)
	defer func() {
		replayNode := CopyNode(node)
		replayNode.Data.Text = &text
		replayNode.Data.Pattern = &pattern
		wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, matches, fmt.Sprintf("FindAll %s processed successfully with a value of %v", *varName, matches), true)
	}()
	wp.setVariable(*varName, matches)
	return "", nil
}

func (wp *WorkflowProcessor) SubProcessNodeProcess(node *proto.Node) (string, error) {
	subProcessId := node.Data.SubProcessId
	if wp.Depth > 10 {
		err := fmt.Errorf("subprocess execution depth limit exceeded (max 10)")
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, err.Error(), true)
		return "", err
	}

	workflow, err := wp.DBcon.GetWorkflow(*subProcessId)
	if err != nil {
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error retrieving SubProcess %s: %v", *subProcessId, err), true)
		return "", err
	}
	subVars := make(map[string]interface{})
	wp.VariablesMu.RLock()
	for k, v := range wp.ProcessVariables {
		subVars[k] = v
	}
	wp.VariablesMu.RUnlock()

	subProcessor := &WorkflowProcessor{
		Stream:           wp.Stream,
		Workflow:         workflow,
		ProcessVariables: subVars,
		DBcon:            wp.DBcon,
		Depth:            wp.Depth + 1,
	}
	wp.UpdateStatus(node, proto.NodeStatus_INFO, nil, fmt.Sprintf("SubProcess %s is running (depth %d)", *subProcessId, subProcessor.Depth), true)
	
	if err := subProcessor.Process("0"); err != nil {
		wp.UpdateStatus(node, proto.NodeStatus_FAILED, nil, fmt.Sprintf("SubProcess %s failed: %v", *subProcessId, err), true)
		return "", err
	}

	subProcessor.VariablesMu.RLock()
	for key, value := range subProcessor.ProcessVariables {
		wp.setVariable(key, value)
	}
	subProcessor.VariablesMu.RUnlock()
	wp.UpdateStatus(node, proto.NodeStatus_COMPLETED, nil, fmt.Sprintf("SubProcess %s completed successfully", *subProcessId), true)
	return "", nil
}

func (wp *WorkflowProcessor) ResponseNodeProcess(node *proto.Node) (string, error) {
	text := ""
	if node.Data != nil && node.Data.Message != nil {
		text = wp.populateTemplate(*node.Data.Message, nil)
	}
	defer func() {
		replayNode := CopyNode(node)
		replayNode.Data.Message = &text
		wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, text, "Response sent: "+text, true)
	}()
	if wp.ResponseChan != nil {
		select {
		case wp.ResponseChan <- text:
		default:
			// avoid blocking if channel is already full or closed
		}
	}
	return "", nil
}

func (wp *WorkflowProcessor) ConnectorNodeProcess(node *proto.Node) (string, error) {
	replayNode := CopyNode(node)
	if node.Data == nil || node.Data.Listvar == nil || node.Data.Type == nil || node.Data.Variable == nil {
		err := errors.New("connector node missing required parameters (connectionId, actionId, output variable)")
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, err.Error(), true)
		return "", err
	}

	connectionID := *node.Data.Listvar
	actionID := *node.Data.Type
	outputVar := *node.Data.Variable
	payloadInputStr := ""
	if node.Data.Payload != nil {
		payloadInputStr = wp.populateTemplate(*node.Data.Payload, nil)
	}

	// 1. Fetch connection
	conn, err := wp.DBcon.GetConnection(connectionID)
	if err != nil {
		err = fmt.Errorf("connection %s not found: %v", connectionID, err)
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, err.Error(), true)
		return "", err
	}

	// 2. Fetch template
	template, ok := GetConnectorTemplate(conn.ConnectorID)
	if !ok {
		err = fmt.Errorf("connector template %s not found", conn.ConnectorID)
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, err.Error(), true)
		return "", err
	}

	// Find the action template
	var action ActionTemplate
	found := false
	for _, a := range template.Actions {
		if a.ID == actionID {
			action = a
			found = true
			break
		}
	}
	if !found {
		err = fmt.Errorf("action %s not found in connector %s", actionID, conn.ConnectorID)
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, err.Error(), true)
		return "", err
	}

	// 3. Decrypt credentials
	var creds map[string]interface{}
	decryptedCreds, err := crypto.Decrypt(conn.Credentials)
	if err != nil {
		err = fmt.Errorf("failed to decrypt connection credentials: %v", err)
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, err.Error(), true)
		return "", err
	}
	if err := json.Unmarshal([]byte(decryptedCreds), &creds); err != nil {
		err = fmt.Errorf("failed to parse connection credentials: %v", err)
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, err.Error(), true)
		return "", err
	}

	// OAuth2 validation and token refresh logic
	if conn.AuthType == "oauth2" {
		createdAtVal, _ := creds["created_at"].(float64)
		expiresInVal, _ := creds["expires_in"].(float64)
		if createdAtVal == 0 {
			if n, ok := creds["created_at"].(int64); ok {
				createdAtVal = float64(n)
			}
		}
		if expiresInVal == 0 {
			if n, ok := creds["expires_in"].(int64); ok {
				expiresInVal = float64(n)
			}
		}
		if createdAtVal > 0 && expiresInVal > 0 {
			expiryTime := time.Unix(int64(createdAtVal)+int64(expiresInVal), 0)
			if time.Now().After(expiryTime) {
				refreshToken, _ := creds["refresh_token"].(string)
				if refreshToken != "" {
					acquired, lockErr := DB.SetCacheNX(context.Background(), "oauth:lock:"+conn.ID, "1", 15*time.Second)
					if lockErr != nil || !acquired {
						// Lock held by another concurrent worker: wait briefly and retry fetching updated connection
						for i := 0; i < 3; i++ {
							time.Sleep(500 * time.Millisecond)
							if refreshedConn, err := wp.DBcon.GetConnection(connectionID); err == nil {
								conn = refreshedConn
								if dec, err := crypto.Decrypt(conn.Credentials); err == nil {
									var newCreds map[string]interface{}
									if json.Unmarshal([]byte(dec), &newCreds) == nil {
										creds = newCreds
										newCreated, _ := creds["created_at"].(float64)
										newExpires, _ := creds["expires_in"].(float64)
										if newCreated > 0 && newExpires > 0 && time.Now().Before(time.Unix(int64(newCreated)+int64(newExpires), 0)) {
											break
										}
									}
								}
							}
						}
					} else {
						defer DB.DeleteCache(context.Background(), "oauth:lock:"+conn.ID)

						clientID, _ := creds["client_id"].(string)
						clientSecret, _ := creds["client_secret"].(string)
						if clientID == "" || clientSecret == "" {
							fallbackClientID, fallbackClientSecret := getConnectorCredentials(conn.ConnectorID)
							if clientID == "" {
								clientID = fallbackClientID
							}
							if clientSecret == "" {
								clientSecret = fallbackClientSecret
							}
						}
						data := url.Values{}
						data.Set("client_id", clientID)
						data.Set("client_secret", clientSecret)
						data.Set("refresh_token", refreshToken)
						data.Set("grant_type", "refresh_token")

						client := NewSafeHTTPClient(30 * time.Second)
						resp, err := client.PostForm(template.OAuthConfig.TokenURL, data)
						if err == nil && resp.StatusCode == http.StatusOK {
							defer resp.Body.Close()
							bodyBytes, _ := ioutil.ReadAll(resp.Body)
							var parsed map[string]interface{}
							if json.Unmarshal(bodyBytes, &parsed) == nil {
								parsed["client_id"] = clientID
								parsed["client_secret"] = clientSecret
								parsed["created_at"] = time.Now().Unix()
								if _, ok := parsed["refresh_token"]; !ok {
									parsed["refresh_token"] = refreshToken
								}
								creds = parsed
								bytes, _ := json.Marshal(creds)
								encrypted, _ := crypto.Encrypt(string(bytes))
								conn.Credentials = encrypted
								conn.UpdatedAt = time.Now()
								wp.DBcon.SaveConnection(&conn)
							}
						}
					}
				}
			}
		}
	}

	// 4. Resolve template variables in payload/path
	var inputs map[string]interface{}
	if payloadInputStr != "" {
		json.Unmarshal([]byte(payloadInputStr), &inputs)
	}

	path := action.Path
	payloadStr := action.PayloadTemplate

	for k, v := range inputs {
		var valStr string
		switch val := v.(type) {
		case string:
			valStr = val
		case map[string]interface{}, []interface{}, []map[string]interface{}:
			bytes, err := json.Marshal(val)
			if err == nil {
				valStr = string(bytes)
			} else {
				valStr = fmt.Sprintf("%v", v)
			}
		default:
			valStr = fmt.Sprintf("%v", v)
		}
		path = strings.ReplaceAll(path, "{{"+k+"}}", valStr)
		payloadStr = strings.ReplaceAll(payloadStr, "{{"+k+"}}", valStr)
	}

	baseURL := template.BaseURL
	if customBase, ok := creds["base_url"].(string); ok && strings.TrimSpace(customBase) != "" {
		baseURL = strings.TrimRight(strings.TrimSpace(customBase), "/")
	} else if customBase, ok := creds["baseUrl"].(string); ok && strings.TrimSpace(customBase) != "" {
		baseURL = strings.TrimRight(strings.TrimSpace(customBase), "/")
	}

	urlStr := baseURL + path
	method := action.Method

	// Prepare request headers
	headers := make([]*proto.KeyValue, 0)
	for k, v := range action.Headers {
		for ck, cv := range creds {
			if strVal, ok := cv.(string); ok {
				v = strings.ReplaceAll(v, "{{"+ck+"}}", strVal)
			}
		}
		headers = append(headers, &proto.KeyValue{
			Key:   k,
			Value: v,
		})
	}

	// Add auth header if credentials contain token/key
	tokenVal := ""
	for _, key := range []string{"access_token", "api_key", "pat", "api_token", "token", "auth_token", "bot_token"} {
		if val, ok := creds[key].(string); ok && val != "" {
			tokenVal = val
			break
		}
	}
	if tokenVal != "" {
		if conn.ConnectorID == "google_gemini" {
			headers = append(headers, &proto.KeyValue{
				Key:   "x-goog-api-key",
				Value: tokenVal,
			})
			if !strings.Contains(urlStr, "key=") {
				sep := "?"
				if strings.Contains(urlStr, "?") {
					sep = "&"
				}
				urlStr += sep + "key=" + url.QueryEscape(tokenVal)
			}
		} else {
			headers = append(headers, &proto.KeyValue{
				Key:   "Authorization",
				Value: "Bearer " + tokenVal,
			})
		}
	}

	var payloadObj interface{}
	if payloadStr != "" {
		json.Unmarshal([]byte(payloadStr), &payloadObj)
	}

	response, err := wp.makeRequest(urlStr, method, headers, payloadObj)
	replayNode = CopyNode(node)
	replayNode.Data.Url = &urlStr
	replayNode.Data.Payload = &payloadStr

	if err != nil {
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Error processing Connector %s: %v", urlStr, err), true)
		return "", err
	}

	transformedResponse := TransformConnectorResponse(conn.ConnectorID, actionID, response)

	var finalResponse interface{} = transformedResponse
	switch r := transformedResponse.(type) {
	case map[string]interface{}, []interface{}, []map[string]interface{}:
		if bytes, err := json.Marshal(r); err == nil {
			finalResponse = string(bytes)
		}
	}

	defer func() {
		wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, finalResponse, fmt.Sprintf("Connector action %s executed successfully", actionID), true)
	}()
	wp.setVariable(outputVar, finalResponse)
	return "", nil
}

func getConnectorCredentials(connectorID string) (string, string) {
	prefix := strings.ToUpper(connectorID)
	clientID := os.Getenv(prefix + "_CLIENT_ID")
	clientSecret := os.Getenv(prefix + "_CLIENT_SECRET")
	if clientID == "" {
		clientID = "mock_client_id"
	}
	if clientSecret == "" {
		clientSecret = "mock_client_secret"
	}
	return clientID, clientSecret
}

func (wp *WorkflowProcessor) RagNodeProcess(node *proto.Node) (string, error) {
	if node.Data == nil {
		return "", errors.New("node data is nil")
	}

	ragConnID := strings.TrimSpace(node.Data.GetRagConnectionId())
	promptRaw := node.Data.GetRagPrompt()
	topK := node.Data.GetRagTopK()
	systemPromptRaw := node.Data.GetRagSystemPrompt()
	outputVar := strings.TrimSpace(node.Data.GetRagOutputVar())

	if outputVar == "" {
		outputVar = "rag_output"
	}
	if topK <= 0 {
		topK = 3
	}

	prompt := wp.populateTemplate(promptRaw, nil)
	systemPrompt := wp.populateTemplate(systemPromptRaw, nil)

	if strings.TrimSpace(prompt) == "" {
		if inVal, ok := wp.ProcessVariables[INPUT].(string); ok && strings.TrimSpace(inVal) != "" {
			prompt = inVal
		}
	}

	env := DB.ResolveEnvName(wp.Workflow.Environment)

	if ragConnID == "" {
		// Fallback: If only one RAG connection exists in this environment, auto-bind to it
		if conns, err := wp.DBcon.ListRagConnectionsEnv(env); err == nil && len(conns) == 1 {
			ragConnID = conns[0].ID
			log.Printf("[RAG] Node %s had no ragConnectionId configured; defaulting to sole connection '%s' (%s)", node.Id, conns[0].Name, conns[0].ID)
		} else {
			replayNode := CopyNode(node)
			errMsg := "RAG Connection is not configured. Please open the workflow editor, select the AI RAG Query node, and choose a RAG Knowledge Base in the sidebar."
			wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, errMsg, true)
			return "", errors.New(errMsg)
		}
	}

	ragConn, err := wp.DBcon.GetRagConnectionEnv(ragConnID, env)
	if err != nil {
		replayNode := CopyNode(node)
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("Failed to get RAG Connection %s: %v", ragConnID, err), true)
		return "", fmt.Errorf("failed to get RAG Connection: %w", err)
	}

	ragLlmConnID := strings.TrimSpace(node.Data.GetRagLlmConnectionId())
	answer, sources, err := rag.PerformRAGQuery(&wp.DBcon, env, ragConn, prompt, int(topK), systemPrompt, ragLlmConnID)
	replayNode := CopyNode(node)
	if replayNode.Data != nil {
		replayNode.Data.RagPrompt = &prompt
	}

	if err != nil {
		wp.UpdateStatus(&replayNode, proto.NodeStatus_FAILED, nil, fmt.Sprintf("RAG Execution Failed: %v", err), true)
		return "", err
	}

	var sourceSummary []string
	for _, s := range sources {
		sourceSummary = append(sourceSummary, fmt.Sprintf("[%s (score: %.2f)]", s.DocumentName, s.Score))
	}
	summaryMsg := fmt.Sprintf("RAG query executed. Context retrieved from: %s", strings.Join(sourceSummary, ", "))

	wp.setVariable(outputVar, answer)
	wp.UpdateStatus(&replayNode, proto.NodeStatus_COMPLETED, answer, summaryMsg, true)
	return "", nil
}



