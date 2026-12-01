package workflow

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	proto "github.com/raenardcruz/floowsynk/CodeGen/go/workflow"
)

func TestApiNodeProcess_PopulatesVariablesOutputAndTemplate(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_NETWORKS", "true")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id": 25, "name": "pikachu"}`))
	}))
	defer server.Close()

	url := server.URL
	method := "GET"
	apiVar := " pokeapi_res "
	textMsg := `{"status": {{.api.status}}, "pokemon": "{{.parsed.pokemon}}", "data": {{toJSON .pokeapi_res}}}`
	textVar := "final_json"

	wp := &WorkflowProcessor{
		Workflow: &proto.Workflow{
			Id: "api-template-wf",
			Nodes: []*proto.Node{
				{Id: "0", Nodetype: "defaultnode"},
				{
					Id:       "api-1",
					Nodetype: "api",
					Data: &proto.NodeData{
						Url:      &url,
						Method:   &method,
						Variable: &apiVar,
					},
				},
				{
					Id:       "text-1",
					Nodetype: "text",
					Data: &proto.NodeData{
						Message:  &textMsg,
						Variable: &textVar,
					},
				},
			},
			Edges: []*proto.Edge{
				{Id: "e1", Source: "0", Target: "api-1"},
				{Id: "e2", Source: "api-1", Target: "text-1"},
			},
		},
		ProcessVariables: map[string]interface{}{
			"parsed": map[string]interface{}{
				"pokemon": "pikachu",
			},
		},
	}

	if err := wp.StartWorkflow(); err != nil {
		t.Fatalf("StartWorkflow failed: %v", err)
	}

	// Verify custom trimmed variable
	pokeapiVal, ok := wp.ProcessVariables["pokeapi_res"].(map[string]interface{})
	if !ok || pokeapiVal["name"] != "pikachu" {
		t.Fatalf("expected pokeapi_res to be parsed JSON with name=pikachu, got %#v", wp.ProcessVariables["pokeapi_res"])
	}

	// Verify node output variable was recorded and flowed to downstream input
	nodeOut, ok := wp.ProcessVariables["node_api-1"].(map[string]interface{})
	if !ok || nodeOut["name"] != "pikachu" {
		t.Fatalf("expected node_api-1 to equal API response, got %#v", wp.ProcessVariables["node_api-1"])
	}
	inVal, ok := wp.ProcessVariables[INPUT].(map[string]interface{})
	if !ok || inVal["name"] != "pikachu" {
		t.Fatalf("expected downstream input to receive API output, got %#v", wp.ProcessVariables[INPUT])
	}

	// Verify both legacy flat key and nested api object
	if wp.ProcessVariables["api.status"] != http.StatusOK {
		t.Fatalf("expected api.status 200, got %#v", wp.ProcessVariables["api.status"])
	}
	apiObj, ok := wp.ProcessVariables["api"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected nested api map, got %T", wp.ProcessVariables["api"])
	}
	if apiObj["status"] != http.StatusOK {
		t.Fatalf("expected api.status 200 in nested map, got %#v", apiObj["status"])
	}
	if _, hasHeaders := apiObj["headers"]; !hasHeaders {
		t.Fatalf("expected api.headers in nested map")
	}
	if _, hasLength := apiObj["length"]; !hasLength {
		t.Fatalf("expected api.length in nested map")
	}
	if bodyMap, ok := apiObj["body"].(map[string]interface{}); !ok || bodyMap["name"] != "pikachu" {
		t.Fatalf("expected api.body to contain pikachu, got %#v", apiObj["body"])
	}

	// Verify downstream template rendered valid JSON
	rendered, ok := wp.ProcessVariables["final_json"].(string)
	if !ok {
		t.Fatalf("expected final_json string, got %T", wp.ProcessVariables["final_json"])
	}
	var parsedOut map[string]interface{}
	if err := json.Unmarshal([]byte(rendered), &parsedOut); err != nil {
		t.Fatalf("expected valid rendered JSON, got %q (err: %v)", rendered, err)
	}
	if parsedOut["status"] != float64(200) {
		t.Fatalf("expected status 200 in rendered JSON, got %#v", parsedOut["status"])
	}
	if parsedOut["pokemon"] != "pikachu" {
		t.Fatalf("expected pokemon pikachu in rendered JSON, got %#v", parsedOut["pokemon"])
	}
	dataObj, ok := parsedOut["data"].(map[string]interface{})
	if !ok || dataObj["name"] != "pikachu" {
		t.Fatalf("expected data.name=pikachu in rendered JSON, got %#v", parsedOut["data"])
	}
	if wp.ProcessVariables[OUTPUT] != rendered {
		t.Fatalf("expected final OUTPUT to match rendered text, got %#v", wp.ProcessVariables[OUTPUT])
	}
}

func TestApiNodeProcess_NullJSONResponseClearsStaleOutput(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_NETWORKS", "true")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`null`))
	}))
	defer server.Close()

	url := server.URL
	method := "GET"
	wp := &WorkflowProcessor{
		Workflow: &proto.Workflow{
			Id: "api-null-wf",
			Nodes: []*proto.Node{
				{
					Id:       "api-null",
					Nodetype: "api",
					Data: &proto.NodeData{
						Url:    &url,
						Method: &method,
					},
				},
			},
		},
		ProcessVariables: map[string]interface{}{
			OUTPUT: "stale",
		},
	}

	if err := wp.Process("api-null"); err != nil {
		t.Fatalf("Process failed: %v", err)
	}
	if wp.ProcessVariables["api.status"] != http.StatusOK {
		t.Fatalf("expected api.status 200, got %#v", wp.ProcessVariables["api.status"])
	}
	if wp.ProcessVariables[OUTPUT] != "" {
		t.Fatalf("expected stale output to be cleared to empty string, got %#v", wp.ProcessVariables[OUTPUT])
	}
}

func TestApiNodeProcess_CodeNodeAccessesApiNestedObject(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_NETWORKS", "true")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"name": "pikachu"}`))
	}))
	defer server.Close()

	url := server.URL
	method := "GET"
	script := `return { status: $vars.api.status, name: $vars.api.body.name, fromInput: $input.name };`
	codeVar := "code_out"

	wp := &WorkflowProcessor{
		Workflow: &proto.Workflow{
			Id: "api-code-wf",
			Nodes: []*proto.Node{
				{Id: "0", Nodetype: "defaultnode"},
				{
					Id:       "api-1",
					Nodetype: "api",
					Data: &proto.NodeData{
						Url:    &url,
						Method: &method,
					},
				},
				{
					Id:       "code-1",
					Nodetype: "code",
					Data: &proto.NodeData{
						Value:    &script,
						Variable: &codeVar,
					},
				},
			},
			Edges: []*proto.Edge{
				{Id: "e1", Source: "0", Target: "api-1"},
				{Id: "e2", Source: "api-1", Target: "code-1"},
			},
		},
		ProcessVariables: make(map[string]interface{}),
	}

	if err := wp.StartWorkflow(); err != nil {
		t.Fatalf("StartWorkflow failed: %v", err)
	}

	res, ok := wp.ProcessVariables["code_out"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected map from code node, got %T", wp.ProcessVariables["code_out"])
	}
	if res["status"] != int64(200) && res["status"] != float64(200) && res["status"] != 200 {
		t.Fatalf("expected status 200, got %#v (%T)", res["status"], res["status"])
	}
	if res["name"] != "pikachu" {
		t.Fatalf("expected name pikachu, got %#v", res["name"])
	}
	if res["fromInput"] != "pikachu" {
		t.Fatalf("expected fromInput pikachu, got %#v", res["fromInput"])
	}
}

func TestPopulateTemplate_DottedKeysExpansionAndNoMutation(t *testing.T) {
	apiMap := map[string]interface{}{
		"status": 200,
	}
	wp := &WorkflowProcessor{
		ProcessVariables: map[string]interface{}{
			"custom.nested": "hello",
			"api":           apiMap,
			"api.extra":     "extra_val",
		},
	}

	res := wp.populateTemplate("{{.custom.nested}}-{{.api.status}}-{{.api.extra}}", nil)
	if res != "hello-200-extra_val" {
		t.Fatalf("unexpected template result: %q", res)
	}
	if _, mutated := apiMap["extra"]; mutated {
		t.Fatalf("expected backing api map in ProcessVariables not to be mutated")
	}

	// Concurrent execution safety
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got := wp.populateTemplate("{{.custom.nested}}-{{.api.status}}-{{.api.extra}}", nil)
			if got != "hello-200-extra_val" {
				t.Errorf("concurrent populateTemplate mismatch: %q", got)
			}
		}()
	}
	wg.Wait()
}
