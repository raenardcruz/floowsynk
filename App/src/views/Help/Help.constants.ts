import type { WikiArticle, WikiCategory } from './Help.types';

export const WIKI_CATEGORIES: WikiCategory[] = [
    'Getting Started',
    'Workflow Canvas',
    'Scripting & Expressions',
    'Connectors & Auth',
    'AI, RAG & MCP',
    'Troubleshooting'
];

export const WIKI_ARTICLES: WikiArticle[] = [
    {
        id: 'getting-started-dag',
        title: 'Getting Started with Floowsynk Workflows',
        category: 'Getting Started',
        summary: 'Understand the DAG execution model, triggers, parallel branches, and staging vs. production environments.',
        readTime: '3 min read',
        tags: ['dag', 'triggers', 'architecture', 'environments'],
        sections: [
            {
                heading: 'How Workflows Execute (DAG Model)',
                paragraphs: [
                    'Every Floowsynk workflow runs as a Directed Acyclic Graph (DAG). Execution starts at a Trigger node—such as a Webhook, Cron Schedule, or Manual Run—and flows downstream along connected edges.',
                    'When a node fans out to multiple edges, those branches execute in parallel. Downstream join nodes automatically wait for their required upstream inputs before running.'
                ],
                bullets: [
                    'Zero-allocation fast path for low-latency node handoffs',
                    'Built-in cycle detection prevents infinite graph loops',
                    'Async execution replay logs record every node input, output, and duration'
                ]
            },
            {
                heading: 'Staging vs. Production Isolation',
                paragraphs: [
                    'Use the environment switcher in the Workflow Studio top bar to toggle between Staging and Production. Each environment keeps its own webhook endpoints, variables, and execution history so you can test safely without affecting live traffic.'
                ],
                tip: 'Always test new triggers in Staging first and inspect the Replay Execution Drawer before promoting changes to Production.'
            }
        ]
    },
    {
        id: 'canvas-pin-data-and-replay',
        title: 'Canvas Editing, Pin Data & Live Replay',
        category: 'Workflow Canvas',
        summary: 'Speed up iteration with Pin Data, draggable variable pills, sticky notes, and step-by-step replay inspection.',
        readTime: '4 min read',
        tags: ['canvas', 'pin data', 'replay', 'notes'],
        sections: [
            {
                heading: 'Pin Data for Zero-Cost Debugging',
                paragraphs: [
                    'Instead of re-triggering external webhooks or paying for repeated API/LLM calls while building downstream logic, you can pin a node’s output directly in its inspector.',
                    'When a node has pinned data, subsequent test runs reuse the frozen JSON payload instantly so you can iterate on transformations and conditions.'
                ]
            },
            {
                heading: 'Organizing Complex Graphs',
                paragraphs: [
                    'Keep large workflows readable for your team using Sticky Notes and Visual Groups directly on the canvas.'
                ],
                bullets: [
                    'Add Sticky Notes to document business rules or edge cases next to nodes',
                    'Group related steps into labeled visual zones (e.g., Ingestion, Enrichment, Notification)',
                    'Open the Live Replay Drawer after any run to inspect exact per-node payloads and timings'
                ]
            }
        ]
    },
    {
        id: 'expressions-and-goja-js',
        title: 'Expressions & Sandboxed Goja JavaScript',
        category: 'Scripting & Expressions',
        summary: 'Reference upstream payloads with {{ $input }} templates or write custom JavaScript in the Goja Code node.',
        readTime: '4 min read',
        tags: ['javascript', 'goja', 'expressions', 'variables'],
        sections: [
            {
                heading: 'Template Expressions',
                paragraphs: [
                    'Any text or configuration field in a node can reference data from parent nodes or workflow variables using double-brace expressions. You can also drag variable pills from the inspector directly into fields.'
                ],
                code: {
                    language: 'text',
                    snippet: `// Access fields from the immediate parent node
{{ $input.user.email }}

// Access workflow environment variables
{{ $vars.API_BASE_URL }}/v1/orders/{{ $input.orderId }}`
                }
            },
            {
                heading: 'Sandboxed Goja Code Node',
                paragraphs: [
                    'For custom data shaping, filtering, or validation, use the Code node powered by the embedded Goja JavaScript engine. Scripts run in an isolated sandbox with a strict 5-second execution timeout.',
                    'Both $input and $vars are bound automatically, and any console.log() output is captured in the replay logs.'
                ],
                code: {
                    language: 'javascript',
                    snippet: `const items = Array.isArray($input.items) ? $input.items : [];
const highPriority = items.filter((item) => item.severity === 'CRITICAL');

console.log('Filtered critical items:', highPriority.length);

return {
  count: highPriority.length,
  items: highPriority
};`
                },
                tip: 'Always return a plain JSON-serializable object from your Code node so downstream nodes can reference its keys cleanly.'
            }
        ]
    },
    {
        id: 'connectors-and-credentials',
        title: 'Connectors, Credentials & SSRF Protection',
        category: 'Connectors & Auth',
        summary: 'Connect third-party APIs securely using encrypted credentials and built-in SSRF safeguards.',
        readTime: '3 min read',
        tags: ['connectors', 'credentials', 'auth', 'security'],
        sections: [
            {
                heading: 'Reusable Encrypted Credentials',
                paragraphs: [
                    'Manage API keys, bearer tokens, and OAuth secrets in the Connectors Hub rather than hardcoding them inside workflow nodes. Credentials are encrypted at rest and can be shared across workflows.'
                ],
                bullets: [
                    'Create credentials once and select them from any matching connector node',
                    'Separate Staging and Production secrets using environment-scoped variables',
                    'Rotate tokens in one place without editing individual workflows'
                ]
            },
            {
                heading: 'Automatic SSRF Protection',
                paragraphs: [
                    'Outbound HTTP and connector requests are validated against Server-Side Request Forgery (SSRF) rules. Requests targeting private/link-local metadata IPs (such as 169.254.169.254) are blocked automatically.'
                ]
            }
        ]
    },
    {
        id: 'rag-and-mcp-agents',
        title: 'RAG Knowledge Bases & MCP Integration',
        category: 'AI, RAG & MCP',
        summary: 'Index documents for semantic retrieval and expose or consume tools via the Model Context Protocol (MCP).',
        readTime: '3 min read',
        tags: ['rag', 'vectors', 'ai', 'mcp'],
        sections: [
            {
                heading: 'Vector Knowledge & Grounding',
                paragraphs: [
                    'Upload documentation or knowledge articles in the RAG Knowledge view. Floowsynk automatically chunks documents and indexes embeddings for low-latency similarity search.',
                    'In your workflow, query the RAG node with a user question and pass the retrieved context chunks into an LLM prompt using {{ $input.chunks }}.'
                ]
            },
            {
                heading: 'Model Context Protocol (MCP)',
                paragraphs: [
                    'Floowsynk supports MCP so AI agents can discover and invoke workflow tools with structured schemas, keeping human-in-the-loop approvals and execution logs intact.'
                ]
            }
        ]
    },
    {
        id: 'troubleshooting-guide',
        title: 'Common Issues & Troubleshooting',
        category: 'Troubleshooting',
        summary: 'Quick answers for webhook testing, expression evaluation, and node execution timeouts.',
        readTime: '3 min read',
        tags: ['faq', 'debugging', 'webhooks', 'timeouts'],
        sections: [
            {
                heading: 'Expression Evaluates to Empty or Undefined',
                paragraphs: [
                    'Verify that the upstream node has executed (or has Pin Data enabled) and check the exact key casing in the Replay Drawer. Nested fields require dot notation such as {{ $input.data.id }}.'
                ]
            },
            {
                heading: 'Code Node Timeout (5s Limit)',
                paragraphs: [
                    'The Goja sandbox enforces a 5-second timeout to protect worker health. If you are processing large arrays or making external calls, split heavy I/O into dedicated HTTP/Connector nodes rather than looping inside a single script.'
                ]
            },
            {
                heading: 'Webhook Not Triggering',
                paragraphs: [
                    'Confirm you are calling the URL matching your active environment (Staging vs. Production) and that the workflow is saved and enabled.'
                ]
            }
        ]
    }
];
