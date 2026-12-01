package antigravity

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// A2UIPayload follows the Google A2UI (v0.8) declarative UI envelope using
// surfaceUpdate, dataModelUpdate, and beginRendering messages.
type A2UIPayload struct {
	Version  string        `json:"version"`
	Messages []A2UIMessage `json:"messages"`
}

type A2UIMessage struct {
	SurfaceUpdate   *A2UISurfaceUpdate   `json:"surfaceUpdate,omitempty"`
	DataModelUpdate *A2UIDataModelUpdate `json:"dataModelUpdate,omitempty"`
	BeginRendering  *A2UIBeginRendering  `json:"beginRendering,omitempty"`
}

type A2UISurfaceUpdate struct {
	SurfaceID  string          `json:"surfaceId"`
	Components []A2UIComponent `json:"components"`
}

type A2UIComponent struct {
	ID        string                 `json:"id"`
	Component map[string]interface{} `json:"component"`
}

type A2UIDataModelUpdate struct {
	SurfaceID string                 `json:"surfaceId"`
	Path      string                 `json:"path,omitempty"`
	Contents  map[string]interface{} `json:"contents"`
}

type A2UIBeginRendering struct {
	SurfaceID string `json:"surfaceId"`
	Root      string `json:"root"`
}

// ProgressStep tracks an individual stage of background AI workflow processing.
type ProgressStep struct {
	Stage  string `json:"stage"`
	Label  string `json:"label"`
	Status string `json:"status"` // "pending" | "running" | "done" | "error"
}

// ProgressEvent is streamed over SSE while AI workflow generation/repair runs in the background.
type ProgressEvent struct {
	Stage     string         `json:"stage"`
	Label     string         `json:"label"`
	Detail    string         `json:"detail,omitempty"`
	Status    string         `json:"status"`
	Timestamp string         `json:"timestamp"`
	Steps     []ProgressStep `json:"steps"`
	A2UI      *A2UIPayload   `json:"a2ui,omitempty"`
}

func a2uiTextLiteral(s string) map[string]interface{} {
	return map[string]interface{}{"literalString": s}
}

func a2uiPathRef(path string) map[string]interface{} {
	return map[string]interface{}{"path": path}
}

// BuildProgressA2UI generates an A2UI surface showing live background progress steps.
func BuildProgressA2UI(surfaceID string, steps []ProgressStep, headline string) *A2UIPayload {
	if surfaceID == "" {
		surfaceID = "agy-progress-" + uuid.NewString()[:8]
	}
	if strings.TrimSpace(headline) == "" {
		headline = "Working in the background..."
	}

	components := []A2UIComponent{
		{
			ID: "root",
			Component: map[string]interface{}{
				"Card": map[string]interface{}{
					"variant": "info",
					"child":   "progress_col",
				},
			},
		},
		{
			ID: "progress_col",
			Component: map[string]interface{}{
				"Column": map[string]interface{}{
					"children": map[string]interface{}{
						"explicitList": []string{"progress_header", "progress_detail", "progress_steps"},
					},
				},
			},
		},
		{
			ID: "progress_header",
			Component: map[string]interface{}{
				"Row": map[string]interface{}{
					"justify": "between",
					"align":   "center",
					"children": map[string]interface{}{
						"explicitList": []string{"progress_title_row", "progress_badge"},
					},
				},
			},
		},
		{
			ID: "progress_title_row",
			Component: map[string]interface{}{
				"Row": map[string]interface{}{
					"align": "center",
					"children": map[string]interface{}{
						"explicitList": []string{"progress_icon", "progress_title"},
					},
				},
			},
		},
		{
			ID: "progress_icon",
			Component: map[string]interface{}{
				"Icon": map[string]interface{}{
					"name": a2uiTextLiteral("sync"),
					"spin": true,
				},
			},
		},
		{
			ID: "progress_title",
			Component: map[string]interface{}{
				"Text": map[string]interface{}{
					"text":      a2uiTextLiteral("Antigravity Background Task"),
					"usageHint": "h3",
				},
			},
		},
		{
			ID: "progress_badge",
			Component: map[string]interface{}{
				"Badge": map[string]interface{}{
					"label":   a2uiTextLiteral("In Progress"),
					"variant": "info",
				},
			},
		},
		{
			ID: "progress_detail",
			Component: map[string]interface{}{
				"Text": map[string]interface{}{
					"text":      a2uiPathRef("/headline"),
					"usageHint": "caption",
				},
			},
		},
		{
			ID: "progress_steps",
			Component: map[string]interface{}{
				"ProgressList": map[string]interface{}{
					"steps": a2uiPathRef("/steps"),
				},
			},
		},
	}

	stepItems := make([]map[string]interface{}, 0, len(steps))
	for _, st := range steps {
		stepItems = append(stepItems, map[string]interface{}{
			"stage":  st.Stage,
			"label":  st.Label,
			"status": st.Status,
		})
	}

	return &A2UIPayload{
		Version: "v0.8",
		Messages: []A2UIMessage{
			{
				SurfaceUpdate: &A2UISurfaceUpdate{
					SurfaceID:  surfaceID,
					Components: components,
				},
			},
			{
				DataModelUpdate: &A2UIDataModelUpdate{
					SurfaceID: surfaceID,
					Contents: map[string]interface{}{
						"headline": headline,
						"steps":    stepItems,
					},
				},
			},
			{
				BeginRendering: &A2UIBeginRendering{
					SurfaceID: surfaceID,
					Root:      "root",
				},
			},
		},
	}
}

// BuildResponseA2UI formats any Antigravity ChatResponse into a spec-compliant
// A2UI v0.8 payload for rich rendering in the chat UI.
func BuildResponseA2UI(resp *ChatResponse, originalPrompt string, requestedAction string) *A2UIPayload {
	if resp == nil {
		return nil
	}
	surfaceID := "agy-resp-" + uuid.NewString()[:8]
	components := make([]A2UIComponent, 0)
	rootChildren := make([]string, 0)
	dataModel := map[string]interface{}{
		"summary":        resp.Reply,
		"originalPrompt": originalPrompt,
		"originalAction": requestedAction,
	}

	switch resp.Action {
	case "setup_connectors":
		// Header
		components = append(components,
			A2UIComponent{
				ID: "hdr_row",
				Component: map[string]interface{}{
					"Row": map[string]interface{}{
						"justify": "between",
						"align":   "center",
						"children": map[string]interface{}{
							"explicitList": []string{"hdr_left", "hdr_badge"},
						},
					},
				},
			},
			A2UIComponent{
				ID: "hdr_left",
				Component: map[string]interface{}{
					"Row": map[string]interface{}{
						"align": "center",
						"children": map[string]interface{}{
							"explicitList": []string{"hdr_icon", "hdr_title"},
						},
					},
				},
			},
			A2UIComponent{
				ID: "hdr_icon",
				Component: map[string]interface{}{
					"Icon": map[string]interface{}{"name": a2uiTextLiteral("cable")},
				},
			},
			A2UIComponent{
				ID: "hdr_title",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text":      a2uiTextLiteral("Connector Setup Recommended"),
						"usageHint": "h3",
					},
				},
			},
			A2UIComponent{
				ID: "hdr_badge",
				Component: map[string]interface{}{
					"Badge": map[string]interface{}{
						"label":   a2uiTextLiteral("Setup Needed"),
						"variant": "warning",
					},
				},
			},
			A2UIComponent{
				ID: "summary_txt",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text":      a2uiPathRef("/summary"),
						"usageHint": "body",
					},
				},
			},
		)
		rootChildren = append(rootChildren, "hdr_row", "summary_txt")

		connectorIDs := make([]string, 0, len(resp.MissingConnectors))
		connectorLines := make([]string, 0, len(resp.MissingConnectors))
		for _, mc := range resp.MissingConnectors {
			connectorIDs = append(connectorIDs, mc.ConnectorID)
			line := fmt.Sprintf("**%s** (`%s`, auth: `%s`)", mc.Name, mc.ConnectorID, mc.AuthType)
			if mc.RecommendedAction != "" {
				line += fmt.Sprintf(" — Action: `%s`", mc.RecommendedAction)
			}
			if mc.Reason != "" {
				line += fmt.Sprintf(" (%s)", mc.Reason)
			}
			connectorLines = append(connectorLines, line)
		}
		dataModel["connectorIds"] = connectorIDs
		dataModel["missingConnectorLines"] = connectorLines

		components = append(components,
			A2UIComponent{
				ID: "missing_card",
				Component: map[string]interface{}{
					"Card": map[string]interface{}{
						"variant": "warning",
						"child":   "missing_card_col",
					},
				},
			},
			A2UIComponent{
				ID: "missing_card_col",
				Component: map[string]interface{}{
					"Column": map[string]interface{}{
						"children": map[string]interface{}{
							"explicitList": []string{"missing_card_hdr", "missing_card_list", "missing_card_note"},
						},
					},
				},
			},
			A2UIComponent{
				ID: "missing_card_hdr",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text":      a2uiTextLiteral("Unconfigured Connectors Detected"),
						"usageHint": "h3",
					},
				},
			},
			A2UIComponent{
				ID: "missing_card_list",
				Component: map[string]interface{}{
					"List": map[string]interface{}{
						"items":   a2uiPathRef("/missingConnectorLines"),
						"variant": "bullet",
					},
				},
			},
			A2UIComponent{
				ID: "missing_card_note",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text":      a2uiTextLiteral("Setting up with empty values creates a placeholder connection you can configure with real credentials later in **Connectors**."),
						"usageHint": "caption",
					},
				},
			},
			A2UIComponent{
				ID: "actions_row",
				Component: map[string]interface{}{
					"Row": map[string]interface{}{
						"wrap": true,
						"children": map[string]interface{}{
							"explicitList": []string{"btn_setup_empty", "btn_use_api"},
						},
					},
				},
			},
			A2UIComponent{
				ID: "btn_setup_empty_lbl",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text": a2uiTextLiteral("Set Up Empty & Build Workflow"),
					},
				},
			},
			A2UIComponent{
				ID: "btn_setup_empty",
				Component: map[string]interface{}{
					"Button": map[string]interface{}{
						"child":   "btn_setup_empty_lbl",
						"variant": "primary",
						"action": map[string]interface{}{
							"name": "setup_empty_connectors",
							"context": []map[string]interface{}{
								{"key": "connectorIds", "value": a2uiPathRef("/connectorIds")},
								{"key": "originalPrompt", "value": a2uiPathRef("/originalPrompt")},
								{"key": "originalAction", "value": a2uiPathRef("/originalAction")},
							},
						},
					},
				},
			},
			A2UIComponent{
				ID: "btn_use_api_lbl",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text": a2uiTextLiteral("Use REST API Instead"),
					},
				},
			},
			A2UIComponent{
				ID: "btn_use_api",
				Component: map[string]interface{}{
					"Button": map[string]interface{}{
						"child":   "btn_use_api_lbl",
						"variant": "secondary",
						"action": map[string]interface{}{
							"name": "use_api_fallback",
							"context": []map[string]interface{}{
								{"key": "connectorIds", "value": a2uiPathRef("/connectorIds")},
								{"key": "originalPrompt", "value": a2uiPathRef("/originalPrompt")},
								{"key": "originalAction", "value": a2uiPathRef("/originalAction")},
							},
						},
					},
				},
			},
		)
		rootChildren = append(rootChildren, "missing_card", "actions_row")

	case "created", "fixed":
		isFixed := resp.Action == "fixed"
		titleText := "Workflow Created"
		iconName := "auto_awesome"
		badgeVariant := "success"
		if isFixed {
			titleText = "Workflow Diagnosed & Repaired"
			iconName = "build_circle"
			badgeVariant = "info"
		}

		components = append(components,
			A2UIComponent{
				ID: "hdr_row",
				Component: map[string]interface{}{
					"Row": map[string]interface{}{
						"justify": "between",
						"align":   "center",
						"wrap":    true,
						"children": map[string]interface{}{
							"explicitList": []string{"hdr_left", "hdr_badges"},
						},
					},
				},
			},
			A2UIComponent{
				ID: "hdr_left",
				Component: map[string]interface{}{
					"Row": map[string]interface{}{
						"align": "center",
						"children": map[string]interface{}{
							"explicitList": []string{"hdr_icon", "hdr_title"},
						},
					},
				},
			},
			A2UIComponent{
				ID: "hdr_icon",
				Component: map[string]interface{}{
					"Icon": map[string]interface{}{"name": a2uiTextLiteral(iconName)},
				},
			},
			A2UIComponent{
				ID: "hdr_title",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text":      a2uiTextLiteral(titleText),
						"usageHint": "h3",
					},
				},
			},
			A2UIComponent{
				ID: "hdr_badges",
				Component: map[string]interface{}{
					"Row": map[string]interface{}{
						"align": "center",
						"children": map[string]interface{}{
							"explicitList": []string{"hdr_status_badge"},
						},
					},
				},
			},
			A2UIComponent{
				ID: "hdr_status_badge",
				Component: map[string]interface{}{
					"Badge": map[string]interface{}{
						"label":   a2uiTextLiteral(strings.ToUpper(resp.Action)),
						"variant": badgeVariant,
					},
				},
			},
			A2UIComponent{
				ID: "summary_txt",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text":      a2uiPathRef("/summary"),
						"usageHint": "body",
					},
				},
			},
		)
		rootChildren = append(rootChildren, "hdr_row", "summary_txt")

		// Placeholder connectors created notice
		if len(resp.CreatedConnections) > 0 {
			connLines := make([]string, 0, len(resp.CreatedConnections))
			for _, cc := range resp.CreatedConnections {
				connLines = append(connLines, fmt.Sprintf("**%s** (`%s`) — created with empty credentials", cc.Name, cc.ConnectorID))
			}
			dataModel["createdConnections"] = connLines
			components = append(components,
				A2UIComponent{
					ID: "created_conns_card",
					Component: map[string]interface{}{
						"Card": map[string]interface{}{
							"variant": "info",
							"child":   "created_conns_col",
						},
					},
				},
				A2UIComponent{
					ID: "created_conns_col",
					Component: map[string]interface{}{
						"Column": map[string]interface{}{
							"children": map[string]interface{}{
								"explicitList": []string{"created_conns_hdr", "created_conns_list", "created_conns_note"},
							},
						},
					},
				},
				A2UIComponent{
					ID: "created_conns_hdr",
					Component: map[string]interface{}{
						"Text": map[string]interface{}{
							"text":      a2uiTextLiteral("Placeholder Connections Ready"),
							"usageHint": "h3",
						},
					},
				},
				A2UIComponent{
					ID: "created_conns_list",
					Component: map[string]interface{}{
						"List": map[string]interface{}{
							"items":   a2uiPathRef("/createdConnections"),
							"variant": "bullet",
						},
					},
				},
				A2UIComponent{
					ID: "created_conns_note",
					Component: map[string]interface{}{
						"Text": map[string]interface{}{
							"text":      a2uiTextLiteral("Add your real API key / OAuth token in **Connectors** before running in production."),
							"usageHint": "caption",
						},
					},
				},
			)
			rootChildren = append(rootChildren, "created_conns_card")
		}

		// Issues diagnosed card
		if len(resp.IssuesFound) > 0 {
			dataModel["issuesFound"] = resp.IssuesFound
			components = append(components,
				A2UIComponent{
					ID: "issues_card",
					Component: map[string]interface{}{
						"Card": map[string]interface{}{
							"variant": "warning",
							"child":   "issues_col",
						},
					},
				},
				A2UIComponent{
					ID: "issues_col",
					Component: map[string]interface{}{
						"Column": map[string]interface{}{
							"children": map[string]interface{}{
								"explicitList": []string{"issues_hdr", "issues_list"},
							},
						},
					},
				},
				A2UIComponent{
					ID: "issues_hdr",
					Component: map[string]interface{}{
						"Text": map[string]interface{}{
							"text":      a2uiTextLiteral(fmt.Sprintf("Issues Diagnosed (%d)", len(resp.IssuesFound))),
							"usageHint": "h3",
						},
					},
				},
				A2UIComponent{
					ID: "issues_list",
					Component: map[string]interface{}{
						"List": map[string]interface{}{
							"items":   a2uiPathRef("/issuesFound"),
							"variant": "issue",
						},
					},
				},
			)
			rootChildren = append(rootChildren, "issues_card")
		}

		// Changes / steps card
		if len(resp.Changes) > 0 {
			dataModel["changes"] = resp.Changes
			changesTitle := fmt.Sprintf("Workflow Steps Built (%d)", len(resp.Changes))
			if isFixed {
				changesTitle = fmt.Sprintf("Fixes Applied (%d)", len(resp.Changes))
			}
			components = append(components,
				A2UIComponent{
					ID: "changes_card",
					Component: map[string]interface{}{
						"Card": map[string]interface{}{
							"variant": "success",
							"child":   "changes_col",
						},
					},
				},
				A2UIComponent{
					ID: "changes_col",
					Component: map[string]interface{}{
						"Column": map[string]interface{}{
							"children": map[string]interface{}{
								"explicitList": []string{"changes_hdr", "changes_list"},
							},
						},
					},
				},
				A2UIComponent{
					ID: "changes_hdr",
					Component: map[string]interface{}{
						"Text": map[string]interface{}{
							"text":      a2uiTextLiteral(changesTitle),
							"usageHint": "h3",
						},
					},
				},
				A2UIComponent{
					ID: "changes_list",
					Component: map[string]interface{}{
						"List": map[string]interface{}{
							"items":   a2uiPathRef("/changes"),
							"variant": "check",
						},
					},
				},
			)
			rootChildren = append(rootChildren, "changes_card")
		}

		// Workflow summary & Apply button card
		if resp.Workflow != nil {
			wfName := strVal(resp.Workflow, "name")
			if wfName == "" {
				wfName = "Generated Workflow"
			}
			wfType := strVal(resp.Workflow, "type")
			if wfType == "" {
				wfType = "default"
			}
			wfNodes := extractMapSlice(resp.Workflow["nodesList"])
			wfEdges := extractMapSlice(resp.Workflow["edgesList"])

			pipelineNames := make([]string, 0, len(wfNodes))
			for _, n := range wfNodes {
				nt := strVal(n, "nodetype")
				if nt == "stickyNote" || nt == "visualGroup" {
					continue
				}
				lbl := strVal(n, "label")
				if lbl == "" {
					lbl = nt
				}
				pipelineNames = append(pipelineNames, lbl)
				if len(pipelineNames) >= 6 {
					break
				}
			}
			pipelinePreview := strings.Join(pipelineNames, " → ")
			if len(wfNodes) > 6 {
				pipelinePreview += " → …"
			}

			dataModel["workflowName"] = wfName
			dataModel["workflowMeta"] = fmt.Sprintf("%d nodes • %d edges • trigger: %s", len(wfNodes), len(wfEdges), wfType)
			dataModel["workflowPipeline"] = pipelinePreview

			btnText := "Open in Canvas"
			if isFixed {
				btnText = "Re-Apply Fix"
			}

			components = append(components,
				A2UIComponent{
					ID: "wf_card",
					Component: map[string]interface{}{
						"Card": map[string]interface{}{
							"variant": "workflow",
							"child":   "wf_card_col",
						},
					},
				},
				A2UIComponent{
					ID: "wf_card_col",
					Component: map[string]interface{}{
						"Column": map[string]interface{}{
							"children": map[string]interface{}{
								"explicitList": []string{"wf_top_row", "wf_pipeline_txt"},
							},
						},
					},
				},
				A2UIComponent{
					ID: "wf_top_row",
					Component: map[string]interface{}{
						"Row": map[string]interface{}{
							"justify": "between",
							"align":   "center",
							"children": map[string]interface{}{
								"explicitList": []string{"wf_info_col", "wf_apply_btn"},
							},
						},
					},
				},
				A2UIComponent{
					ID: "wf_info_col",
					Component: map[string]interface{}{
						"Column": map[string]interface{}{
							"children": map[string]interface{}{
								"explicitList": []string{"wf_name_txt", "wf_meta_txt"},
							},
						},
					},
				},
				A2UIComponent{
					ID: "wf_name_txt",
					Component: map[string]interface{}{
						"Text": map[string]interface{}{
							"text":      a2uiPathRef("/workflowName"),
							"usageHint": "h3",
						},
					},
				},
				A2UIComponent{
					ID: "wf_meta_txt",
					Component: map[string]interface{}{
						"Text": map[string]interface{}{
							"text":      a2uiPathRef("/workflowMeta"),
							"usageHint": "caption",
						},
					},
				},
				A2UIComponent{
					ID: "wf_apply_btn_lbl",
					Component: map[string]interface{}{
						"Text": map[string]interface{}{
							"text": a2uiTextLiteral(btnText),
						},
					},
				},
				A2UIComponent{
					ID: "wf_apply_btn",
					Component: map[string]interface{}{
						"Button": map[string]interface{}{
							"child":   "wf_apply_btn_lbl",
							"variant": "primary",
							"action": map[string]interface{}{
								"name": "apply_workflow",
							},
						},
					},
				},
				A2UIComponent{
					ID: "wf_pipeline_txt",
					Component: map[string]interface{}{
						"Text": map[string]interface{}{
							"text":      a2uiPathRef("/workflowPipeline"),
							"usageHint": "code",
						},
					},
				},
			)
			rootChildren = append(rootChildren, "wf_card")
		}

	default: // "message"
		components = append(components,
			A2UIComponent{
				ID: "hdr_row",
				Component: map[string]interface{}{
					"Row": map[string]interface{}{
						"align": "center",
						"children": map[string]interface{}{
							"explicitList": []string{"hdr_icon", "hdr_title"},
						},
					},
				},
			},
			A2UIComponent{
				ID: "hdr_icon",
				Component: map[string]interface{}{
					"Icon": map[string]interface{}{"name": a2uiTextLiteral("smart_toy")},
				},
			},
			A2UIComponent{
				ID: "hdr_title",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text":      a2uiTextLiteral("Antigravity Assistant"),
						"usageHint": "h3",
					},
				},
			},
			A2UIComponent{
				ID: "summary_txt",
				Component: map[string]interface{}{
					"Text": map[string]interface{}{
						"text":      a2uiPathRef("/summary"),
						"usageHint": "body",
					},
				},
			},
		)
		rootChildren = append(rootChildren, "hdr_row", "summary_txt")

		if len(resp.IssuesFound) > 0 {
			dataModel["issuesFound"] = resp.IssuesFound
			components = append(components,
				A2UIComponent{
					ID: "issues_card",
					Component: map[string]interface{}{
						"Card": map[string]interface{}{
							"variant": "warning",
							"child":   "issues_list",
						},
					},
				},
				A2UIComponent{
					ID: "issues_list",
					Component: map[string]interface{}{
						"List": map[string]interface{}{
							"items":   a2uiPathRef("/issuesFound"),
							"variant": "issue",
						},
					},
				},
			)
			rootChildren = append(rootChildren, "issues_card")
		}
		if len(resp.Changes) > 0 {
			dataModel["changes"] = resp.Changes
			components = append(components,
				A2UIComponent{
					ID: "changes_card",
					Component: map[string]interface{}{
						"Card": map[string]interface{}{
							"variant": "info",
							"child":   "changes_list",
						},
					},
				},
				A2UIComponent{
					ID: "changes_list",
					Component: map[string]interface{}{
						"List": map[string]interface{}{
							"items":   a2uiPathRef("/changes"),
							"variant": "bullet",
						},
					},
				},
			)
			rootChildren = append(rootChildren, "changes_card")
		}
	}

	rootCol := A2UIComponent{
		ID: "root",
		Component: map[string]interface{}{
			"Column": map[string]interface{}{
				"children": map[string]interface{}{
					"explicitList": rootChildren,
				},
			},
		},
	}
	components = append([]A2UIComponent{rootCol}, components...)

	return &A2UIPayload{
		Version: "v0.8",
		Messages: []A2UIMessage{
			{
				SurfaceUpdate: &A2UISurfaceUpdate{
					SurfaceID:  surfaceID,
					Components: components,
				},
			},
			{
				DataModelUpdate: &A2UIDataModelUpdate{
					SurfaceID: surfaceID,
					Contents:  dataModel,
				},
			},
			{
				BeginRendering: &A2UIBeginRendering{
					SurfaceID: surfaceID,
					Root:      "root",
				},
			},
		},
	}
}
