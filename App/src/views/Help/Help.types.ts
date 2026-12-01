export type WikiCategory =
    | 'Getting Started'
    | 'Workflow Canvas'
    | 'Scripting & Expressions'
    | 'Connectors & Auth'
    | 'AI, RAG & MCP'
    | 'Troubleshooting';

export interface WikiSection {
    heading: string;
    paragraphs: string[];
    bullets?: string[];
    code?: {
        language: string;
        snippet: string;
    };
    tip?: string;
}

export interface WikiArticle {
    id: string;
    title: string;
    category: WikiCategory;
    summary: string;
    readTime: string;
    tags: string[];
    sections: WikiSection[];
}
