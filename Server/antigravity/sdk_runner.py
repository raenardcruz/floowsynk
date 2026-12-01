#!/usr/bin/env python3
"""
Antigravity Python SDK Runner for Floowsynk Workflow Generation & Repair.
Uses `google.antigravity` (`Agent`, `LocalAgentConfig`, `LocalOpenAIAgentConfig`)
to create new Floowsynk workflows from natural language process descriptions or
diagnose and fix issues in existing workflows.
"""

import asyncio
import inspect
import json
import os
import re
import sys


NODE_CATALOG_REFERENCE = """
Floowsynk Node Types Catalog & Rules (All template variables MUST use Go template dot-prefix syntax like {{.n}}, {{.input}}, {{.output}}):
1. Trigger / Start Nodes (always id="0", draggable=false, inputsList=[], outputsList=["output"]):
   - defaultnode (workflow.type="default"): Manual trigger. data={}
   - webhook (workflow.type="webhook"): HTTP Webhook trigger. data={"value": ""}
   - interval (workflow.type="interval"): Scheduled cron/interval trigger. data={"type": "minutes", "interval": 5}
   - events (workflow.type="events"): Event trigger. data={"name": "order.created"}

2. Action & Logic Nodes (inputsList=["input"], outputsList=["output"] unless condition or loop/done):
   - setVariable: Static literal assignment ONLY (does NOT evaluate {{...}} templates!). data={"name": "varName", "value": "literal_value"}
   - text: Dynamic Go template interpolation into variable. data={"message": "Hello {{.input}}", "variable": "greeting"}
   - math: Evaluate arithmetic expression (+ - * / % only). data={"expression": "{{.amount}} * 1.15", "variable": "total"}
   - condition: Branching condition (outputsList=["True", "False"]). Use Go matheval syntax: ==, !=, <, >, <=, >=, &&, ||, ! and DOUBLE QUOTES for strings (NEVER single quotes, NEVER === or =). data={"expression": "\\"{{.status}}\\" == \\"paid\\""}
   - code: Sandboxed JavaScript (Goja). Available: $input, $vars, $node, console.log, top-level return. No fetch/require. data={"value": "const data = $input || {};\\nreturn { ...data, processed: true };", "variable": "code_output"}
   - api: Custom external REST API HTTP request (for GET, payload MUST be ""). data={"url": "https://api.example.com/items", "method": "POST", "payload": "{\\"data\\": \\"{{.input}}\\"}", "variable": "api_response"}
   - connector: 3rd-party integration. MUST use configured connection UUID in listvar, exact template action ID in type, and JSON payload matching action required fields. data={"listvar": "<connection-uuid>", "type": "post_message", "payload": "{\\"channel\\": \\"#general\\", \\"message\\": \\"{{.output}}\\" }", "variable": "connector_response"}
   - rag: AI RAG Vector Search. data={"ragconnectionid": "", "ragprompt": "{{.input}}", "ragtopk": 3, "ragsystemprompt": "", "ragoutputvar": "rag_output"}
   - loop: Fixed count loop (outputsList=["loop", "done"] if post-loop nodes exist, else ["output"]). data={"iteration": 3}
   - foreach: Iterate list variable (listvar MUST be bare variable name without {{...}}). data={"listvar": "items_list"}
   - while: Conditional loop using Go matheval syntax (double quotes for strings). data={"expression": "{{.count}} < 5", "limit": 100}
   - getGuid: Generate UUID into variable. data={"variable": "request_id"}
   - list: Define static list into variable. data={"variable": "items_list", "list": {"type": 0, "stringitemsList": ["item1", "item2"]}}
   - count: Count items in list variable (listvariable MUST be bare variable name). data={"listvariable": "items_list", "variable": "item_count"}
   - map: Transform list items with template (listvariable MUST be bare name; use {{.value}} for primitives or {{.field}} for objects, NEVER {{.current}}). data={"listvariable": "items_list", "template": "{{.value}}", "variable": "mapped_list"}
   - replace: Regex/string replacement. data={"text": "{{.input}}", "pattern": "foo", "replacetext": "bar", "variable": "replaced_text"}
   - findAll: Regex extract all matches. data={"text": "{{.input}}", "pattern": "[0-9]+", "variable": "matches"}
   - log: Write execution audit log message. data={"message": "Processed step: {{.output}}"}
   - response: Return HTTP webhook response payload (ONLY valid in webhook workflows). data={"message": "{\\"status\\": \\"ok\\", \\"result\\": {{toJSON .output}}}"}
   - subprocess: Invoke another workflow by ID. data={"subprocessid": "<workflow-id>"}
   - stickyNote: Canvas documentation note (inputsList=[], outputsList=[]). data={"name": "Architecture Note", "message": "Workflow overview...", "template": "#fef08a"}
"""


def get_floowsynk_node_types() -> str:
    """Returns the complete catalog of Floowsynk workflow node types, handles, rules, and data schemas."""
    return NODE_CATALOG_REFERENCE


def validate_floowsynk_workflow(workflow_json: str) -> str:
    """Validates a Floowsynk workflow JSON object for required start node, valid node types, node rules, and connected edges."""
    try:
        wf = json.loads(workflow_json)
    except Exception as exc:
        return f"Invalid JSON: {exc}"

    nodes = wf.get("nodesList") or wf.get("nodes") or []
    edges = wf.get("edgesList") or wf.get("edges") or []
    if not nodes:
        return "Error: Workflow has no nodes in nodesList."

    node_by_id = {str(n.get("id")): n for n in nodes}
    issues = []
    if "0" not in node_by_id:
        issues.append("Missing start node with id='0'.")

    wf_type = wf.get("type") or "default"

    for edge in edges:
        src = str(edge.get("source", ""))
        tgt = str(edge.get("target", ""))
        if src not in node_by_id:
            issues.append(f"Edge source '{src}' does not exist in nodesList.")
        if tgt not in node_by_id:
            issues.append(f"Edge target '{tgt}' does not exist in nodesList.")
        src_node = node_by_id.get(src)
        if src_node and (src_node.get("nodetype") or src_node.get("nodeType")) == "condition":
            sh = edge.get("sourceHandle") or edge.get("sourcehandle") or ""
            if sh not in ("True", "False"):
                issues.append(f"Edge from condition node '{src}' has invalid sourceHandle '{sh}' (must be 'True' or 'False').")

    template_keywords = {
        "if", "else", "end", "range", "with", "define", "template", "block",
        "nil", "true", "false", "toJSON", "toJson", "and", "call", "html",
        "index", "js", "len", "not", "or", "print", "printf", "println",
        "urlquery", "eq", "ne", "lt", "le", "gt", "ge",
    }
    for node in nodes:
        nid = node.get("id")
        nt = node.get("nodetype") or node.get("nodeType") or ""
        if nt in ("code", "stickyNote", "visualGroup"):
            continue
        data = node.get("data") or {}
        if not isinstance(data, dict):
            continue

        if nt == "setVariable" and "{{" in str(data.get("value") or ""):
            issues.append(f"Node '{nid}' uses setVariable with template syntax; use 'text' node instead.")

        if nt in ("condition", "while"):
            expr_val = str(data.get("expression") or "")
            if "===" in expr_val or "!==" in expr_val:
                issues.append(f"Node '{nid}' expression '{expr_val}' uses JS '===' / '!==' instead of Go '==' / '!='.")
            if re.search(r"'[^']+'", expr_val):
                issues.append(f"Node '{nid}' expression '{expr_val}' uses single quotes; matheval requires double quotes.")

        if nt == "foreach" and "{{" in str(data.get("listvar") or ""):
            issues.append(f"ForEach node '{nid}' listvar must be a bare variable name without '{{{{...}}}}'.")
        if nt in ("count", "map") and "{{" in str(data.get("listvariable") or ""):
            issues.append(f"{nt} node '{nid}' listvariable must be a bare variable name without '{{{{...}}}}'.")
        if nt == "map" and "current" in str(data.get("template") or ""):
            if re.search(r"\{\{\s*\.?current\s*\}\}", str(data.get("template") or "")):
                issues.append(f"Map node '{nid}' template uses unsupported '{{{{.current}}}}'; use '{{{{.value}}}}' or item field.")
        if nt == "response" and wf_type != "webhook":
            issues.append(f"Response node '{nid}' can only be used in webhook workflows.")

        for field_val in data.values():
            if not isinstance(field_val, str) or "{{" not in field_val:
                continue
            for expr in re.findall(r"\{\{(.*?)\}\}", field_val):
                token = expr.strip().lstrip("-").strip().split()[0] if expr.strip() else ""
                if (
                    token
                    and not token.startswith((".", "$", '"', "'", "`", "(", "+", "-"))
                    and not token[0].isdigit()
                    and token not in template_keywords
                    and re.match(r"^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$", token)
                ):
                    issues.append(
                        f"Node '{nid}' uses '{{{{{token}}}}}' without leading dot; must be '{{{{.{token}}}}}'."
                    )

    if issues:
        return "Validation issues found: " + "; ".join(issues)
    return "Workflow structure is valid."


async def run_antigravity_agent(payload: dict) -> dict:
    api_key = (payload.get("api_key") or "").strip()
    model = (payload.get("model") or "gemini-2.5-flash").strip()
    mode = (payload.get("mode") or "sdk").strip()
    local_url = (payload.get("local_url") or "http://localhost:11434/v1").strip()
    system_prompt = payload.get("system_prompt") or ""
    user_prompt = payload.get("user_prompt") or ""
    connectors = payload.get("connectors") or []
    configured_connections = payload.get("configured_connections") or []

    if api_key:
        os.environ["GEMINI_API_KEY"] = api_key
        os.environ["GOOGLE_API_KEY"] = api_key

    def get_floowsynk_connectors() -> str:
        """Returns configured connections and available 3rd-party connector templates in Floowsynk."""
        return json.dumps(
            {
                "configured_connections": configured_connections,
                "connector_templates": connectors,
            },
            indent=2,
        )

    try:
        from google.antigravity import Agent, LocalAgentConfig
    except ImportError as exc:
        return {
            "fallback": True,
            "reason": f"google-antigravity SDK package not installed ({exc})",
        }

    try:
        tools = [
            get_floowsynk_node_types,
            get_floowsynk_connectors,
            validate_floowsynk_workflow,
        ]
        if mode == "local":
            from google.antigravity import LocalOpenAIAgentConfig
            config = LocalOpenAIAgentConfig(
                model=model or "gemma4:26b",
                base_url=local_url,
                system_instructions=system_prompt,
                tools=tools,
            ).lightweight()
        else:
            config_kwargs = {
                "system_instructions": system_prompt,
                "tools": tools,
            }
            try:
                sig = inspect.signature(LocalAgentConfig)
                if "model" in sig.parameters and model:
                    config_kwargs["model"] = model
            except Exception:
                pass
            config = LocalAgentConfig(**config_kwargs)

        async with Agent(config) as agent:
            response = await agent.chat(user_prompt)
            text = await response.text()
            return {
                "fallback": False,
                "engine": "google-antigravity-sdk",
                "text": text,
            }
    except Exception as exc:
        return {
            "fallback": True,
            "reason": f"Antigravity SDK execution error: {exc}",
        }


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--check":
        try:
            import google.antigravity  # noqa: F401
            print(json.dumps({"installed": True, "python": sys.version.split()[0]}))
        except ImportError:
            print(json.dumps({"installed": False, "python": sys.version.split()[0]}))
        return

    raw_input = sys.stdin.read()
    if not raw_input.strip():
        print(json.dumps({"fallback": True, "reason": "Empty stdin payload"}))
        return

    try:
        payload = json.loads(raw_input)
    except Exception as exc:
        print(json.dumps({"fallback": True, "reason": f"Invalid JSON stdin: {exc}"}))
        return

    result = asyncio.run(run_antigravity_agent(payload))
    print(json.dumps(result))


if __name__ == "__main__":
    main()
