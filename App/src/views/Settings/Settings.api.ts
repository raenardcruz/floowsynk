import { getRestUrl } from '@/components/Composable/constants'
import type {
    A2UIPayload,
    AntigravityProgressEvent,
    AntigravityProgressStep,
    CreatedConnectionInfo,
    MissingConnectorInfo,
} from '@/views/Workflow/ChatBubble/a2ui.types'

export const LOCAL_ANTIGRAVITY_KEY_STORAGE = 'floowsynk_antigravity_api_key'
export const LOCAL_ANTIGRAVITY_MODEL_STORAGE = 'floowsynk_antigravity_model'
export const LOCAL_ANTIGRAVITY_MODE_STORAGE = 'floowsynk_antigravity_mode'
export const LOCAL_ANTIGRAVITY_LOCAL_URL_STORAGE = 'floowsynk_antigravity_local_url'
export const LOCAL_ANTIGRAVITY_MODELS_STORAGE = 'floowsynk_antigravity_gemini_models'
export const LOCAL_RAG_SETTINGS_STORAGE = 'floowsynk_rag_settings'
export const SETTINGS_GEMINI_EVALUATOR_ID = 'settings_gemini'

export interface RagSettings {
    ollamaBaseUrl: string
    embeddingModel: string
    chatModel: string
    llmConnectionId: string
    geminiModel: string
    hasAntigravityKey: boolean
}

export interface SaveRagSettingsPayload {
    ollamaBaseUrl?: string
    embeddingModel?: string
    chatModel?: string
    llmConnectionId?: string
}

export interface GeminiModel {
    id: string
    name: string
}

export const DEFAULT_GEMINI_MODELS: GeminiModel[] = [
    { id: 'gemini-2.5-flash', name: 'Gemini 2.5 Flash (Recommended — Fast & Accurate)' },
    { id: 'gemini-2.5-pro', name: 'Gemini 2.5 Pro (Complex Multi-Branch Workflows)' },
    { id: 'gemini-2.0-flash', name: 'Gemini 2.0 Flash' },
    { id: 'gemini-1.5-pro', name: 'Gemini 1.5 Pro' },
    { id: 'gemini-1.5-flash', name: 'Gemini 1.5 Flash' },
]

export interface AntigravitySettings {
    hasKey: boolean
    maskedKey: string
    keySource: string
    model: string
    mode: 'sdk' | 'local'
    localUrl: string
    geminiModels?: GeminiModel[]
    sdkInstalled: boolean
    pythonVersion: string
    engineStatus: string
}

export interface SaveAntigravitySettingsPayload {
    apiKey?: string
    clearKey?: boolean
    model?: string
    mode?: 'sdk' | 'local'
    localUrl?: string
    geminiModels?: GeminiModel[]
}

export interface AntigravityChatMessage {
    role: 'user' | 'assistant'
    content: string
    action?: 'created' | 'fixed' | 'message' | 'setup_connectors'
    changes?: string[]
    issuesFound?: string[]
    workflow?: any
    engineUsed?: string
    modelUsed?: string
    timestamp?: string
    missingConnectors?: MissingConnectorInfo[]
    createdConnections?: CreatedConnectionInfo[]
    progressSteps?: AntigravityProgressStep[]
    a2ui?: A2UIPayload
    isProgress?: boolean
    actionResolved?: boolean
    elapsedSeconds?: number
}

export interface AntigravityChatRequest {
    message: string
    action?: 'auto' | 'create' | 'fix' | 'chat'
    currentWorkflow?: any
    replayErrors?: any[]
    history?: { role: string; content: string }[]
    environment?: string
    apiKey?: string
    setupEmptyConnectors?: string[]
    declinedConnectors?: string[]
}

export interface AntigravityChatResponse {
    reply: string
    action: 'created' | 'fixed' | 'message' | 'setup_connectors'
    changes?: string[]
    issuesFound?: string[]
    workflow?: any
    engineUsed: string
    modelUsed: string
    requiresKey?: boolean
    error?: string
    missingConnectors?: MissingConnectorInfo[]
    createdConnections?: CreatedConnectionInfo[]
    progressSteps?: AntigravityProgressStep[]
    a2ui?: A2UIPayload
}

const getAuthHeaders = (): Record<string, string> => {
    const token = localStorage.getItem('sessionToken') || ''
    const localKey = localStorage.getItem(LOCAL_ANTIGRAVITY_KEY_STORAGE) || ''
    const headers: Record<string, string> = {
        'Content-Type': 'application/json',
    }
    if (token) {
        headers['Authorization'] = `Bearer ${token}`
    }
    if (localKey) {
        headers['X-Antigravity-Key'] = localKey
    }
    return headers
}

const maskLocalKey = (key: string): string => {
    const clean = key.trim()
    if (!clean) return ''
    if (clean.length <= 8) return '••••••••'
    return `${clean.slice(0, 4)}••••••••${clean.slice(-4)}`
}

const getLocalGeminiModels = (): GeminiModel[] => {
    try {
        const raw = localStorage.getItem(LOCAL_ANTIGRAVITY_MODELS_STORAGE)
        if (raw) {
            const parsed = JSON.parse(raw)
            if (Array.isArray(parsed) && parsed.length > 0) {
                return parsed
            }
        }
    } catch {
        // ignore malformed local storage
    }
    return [...DEFAULT_GEMINI_MODELS]
}

export const fetchAntigravitySettings = async (): Promise<AntigravitySettings> => {
    const localKey = localStorage.getItem(LOCAL_ANTIGRAVITY_KEY_STORAGE) || ''
    const localModel = localStorage.getItem(LOCAL_ANTIGRAVITY_MODEL_STORAGE) || 'gemini-2.5-flash'
    const localMode = (localStorage.getItem(LOCAL_ANTIGRAVITY_MODE_STORAGE) as 'sdk' | 'local') || 'sdk'
    const localUrl = localStorage.getItem(LOCAL_ANTIGRAVITY_LOCAL_URL_STORAGE) || 'http://localhost:11434/v1'
    const localModels = getLocalGeminiModels()

    try {
        const res = await fetch(`${getRestUrl()}/api/settings/antigravity`, {
            method: 'GET',
            headers: getAuthHeaders(),
        })
        if (res.ok) {
            const data: AntigravitySettings = await res.json()
            if (!data.hasKey && localKey) {
                data.hasKey = true
                data.maskedKey = maskLocalKey(localKey)
                data.keySource = 'browser'
            }
            if (!data.geminiModels || data.geminiModels.length === 0) {
                data.geminiModels = localModels
            } else {
                localStorage.setItem(LOCAL_ANTIGRAVITY_MODELS_STORAGE, JSON.stringify(data.geminiModels))
            }
            return data
        }
    } catch (err) {
        console.warn('Failed to fetch Antigravity settings from server, using local fallback:', err)
    }

    return {
        hasKey: Boolean(localKey),
        maskedKey: maskLocalKey(localKey),
        keySource: localKey ? 'browser' : 'none',
        model: localModel,
        mode: localMode,
        localUrl,
        geminiModels: localModels,
        sdkInstalled: false,
        pythonVersion: '',
        engineStatus: 'Antigravity SDK Ready',
    }
}

export const saveAntigravitySettings = async (
    payload: SaveAntigravitySettingsPayload
): Promise<AntigravitySettings> => {
    if (payload.clearKey) {
        localStorage.removeItem(LOCAL_ANTIGRAVITY_KEY_STORAGE)
    } else if (payload.apiKey && payload.apiKey.trim()) {
        localStorage.setItem(LOCAL_ANTIGRAVITY_KEY_STORAGE, payload.apiKey.trim())
    }
    if (payload.model) {
        localStorage.setItem(LOCAL_ANTIGRAVITY_MODEL_STORAGE, payload.model)
    }
    if (payload.mode) {
        localStorage.setItem(LOCAL_ANTIGRAVITY_MODE_STORAGE, payload.mode)
    }
    if (payload.localUrl) {
        localStorage.setItem(LOCAL_ANTIGRAVITY_LOCAL_URL_STORAGE, payload.localUrl)
    }
    if (payload.geminiModels) {
        localStorage.setItem(LOCAL_ANTIGRAVITY_MODELS_STORAGE, JSON.stringify(payload.geminiModels))
    }

    const res = await fetch(`${getRestUrl()}/api/settings/antigravity`, {
        method: 'POST',
        headers: getAuthHeaders(),
        body: JSON.stringify(payload),
    })

    if (!res.ok) {
        const text = await res.text()
        throw new Error(text || 'Failed to save Antigravity SDK settings')
    }
    return await res.json()
}

export const testAntigravityConnection = async (
    payload: SaveAntigravitySettingsPayload
): Promise<{ success: boolean; message: string; mode?: string; model?: string }> => {
    const res = await fetch(`${getRestUrl()}/api/antigravity/test`, {
        method: 'POST',
        headers: getAuthHeaders(),
        body: JSON.stringify(payload),
    })
    const data = await res.json()
    if (!res.ok) {
        throw new Error(data.message || data.error || 'Connection test failed')
    }
    return data
}

export const sendAntigravityChat = async (
    req: AntigravityChatRequest
): Promise<AntigravityChatResponse> => {
    const localKey = localStorage.getItem(LOCAL_ANTIGRAVITY_KEY_STORAGE) || ''
    const payload: AntigravityChatRequest = {
        ...req,
        apiKey: req.apiKey || localKey || undefined,
    }

    const res = await fetch(`${getRestUrl()}/api/antigravity/chat`, {
        method: 'POST',
        headers: getAuthHeaders(),
        body: JSON.stringify(payload),
    })

    const data = await res.json()
    if (!res.ok) {
        const err: any = new Error(data.error || 'Antigravity SDK request failed')
        err.requiresKey = Boolean(data.requiresKey)
        throw err
    }
    return data
}

export interface AntigravityStreamCallbacks {
    onProgress?: (event: AntigravityProgressEvent) => void
    onResult?: (response: AntigravityChatResponse) => void
    onError?: (err: Error & { requiresKey?: boolean }) => void
}

export const sendAntigravityChatStream = async (
    req: AntigravityChatRequest,
    callbacks: AntigravityStreamCallbacks
): Promise<AntigravityChatResponse> => {
    const localKey = localStorage.getItem(LOCAL_ANTIGRAVITY_KEY_STORAGE) || ''
    const payload: AntigravityChatRequest = {
        ...req,
        apiKey: req.apiKey || localKey || undefined,
    }

    const res = await fetch(`${getRestUrl()}/api/antigravity/chat/stream`, {
        method: 'POST',
        headers: getAuthHeaders(),
        body: JSON.stringify(payload),
    })

    const contentType = res.headers.get('content-type') || ''
    if (!res.ok) {
        let errData: any = {}
        try {
            errData = await res.json()
        } catch {
            // ignore non-json error body
        }
        const err: any = new Error(errData.error || `Antigravity SDK request failed (${res.status})`)
        err.requiresKey = Boolean(errData.requiresKey)
        callbacks.onError?.(err)
        throw err
    }

    if (!contentType.includes('text/event-stream') || !res.body) {
        const data: AntigravityChatResponse = await res.json()
        callbacks.onResult?.(data)
        return data
    }

    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    let finalResult: AntigravityChatResponse | null = null

    const dispatchBlock = (block: string) => {
        const lines = block.split('\n')
        let eventName = 'message'
        const dataLines: string[] = []
        for (const rawLine of lines) {
            const line = rawLine.replace(/\r$/, '')
            if (line.startsWith('event:')) {
                eventName = line.slice(6).trim()
            } else if (line.startsWith('data:')) {
                dataLines.push(line.slice(5).trim())
            }
        }
        if (dataLines.length === 0) return
        const rawData = dataLines.join('\n')
        let parsed: any
        try {
            parsed = JSON.parse(rawData)
        } catch {
            return
        }

        if (eventName === 'progress') {
            callbacks.onProgress?.(parsed as AntigravityProgressEvent)
        } else if (eventName === 'result') {
            finalResult = parsed as AntigravityChatResponse
            callbacks.onResult?.(finalResult)
        } else if (eventName === 'error') {
            const err: any = new Error(parsed.error || 'Antigravity SDK error')
            err.requiresKey = Boolean(parsed.requiresKey)
            callbacks.onError?.(err)
            throw err
        }
    }

    while (true) {
        const { value, done } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        let idx: number
        while ((idx = buffer.indexOf('\n\n')) !== -1) {
            const block = buffer.slice(0, idx)
            buffer = buffer.slice(idx + 2)
            if (block.trim()) {
                dispatchBlock(block)
            }
        }
    }
    if (buffer.trim()) {
        dispatchBlock(buffer)
    }

    if (!finalResult) {
        throw new Error('Stream ended before receiving final workflow result')
    }
    return finalResult
}

const DEFAULT_RAG_SETTINGS: RagSettings = {
    ollamaBaseUrl: 'http://localhost:11434',
    embeddingModel: 'nomic-embed-text',
    chatModel: 'gemma4',
    llmConnectionId: '',
    geminiModel: 'gemini-2.5-flash',
    hasAntigravityKey: false,
}

const readCachedRagSettings = (): RagSettings => {
    try {
        const raw = localStorage.getItem(LOCAL_RAG_SETTINGS_STORAGE)
        if (raw) {
            const parsed = JSON.parse(raw)
            if (parsed && typeof parsed === 'object') {
                return {
                    ...DEFAULT_RAG_SETTINGS,
                    ...parsed,
                }
            }
        }
    } catch {
        // ignore malformed local storage
    }
    return { ...DEFAULT_RAG_SETTINGS }
}

export const fetchRagSettings = async (): Promise<RagSettings> => {
    const cached = readCachedRagSettings()
    try {
        const res = await fetch(`${getRestUrl()}/api/settings/rag`, {
            method: 'GET',
            headers: getAuthHeaders(),
        })
        if (res.ok) {
            const data: RagSettings = await res.json()
            localStorage.setItem(LOCAL_RAG_SETTINGS_STORAGE, JSON.stringify(data))
            return data
        }
    } catch (err) {
        console.warn('Failed to fetch RAG settings from server, using local fallback:', err)
    }
    return cached
}

export const saveRagSettings = async (
    payload: SaveRagSettingsPayload
): Promise<RagSettings> => {
    const res = await fetch(`${getRestUrl()}/api/settings/rag`, {
        method: 'POST',
        headers: getAuthHeaders(),
        body: JSON.stringify(payload),
    })

    if (!res.ok) {
        const text = await res.text()
        throw new Error(text || 'Failed to save RAG settings')
    }
    const data: RagSettings = await res.json()
    localStorage.setItem(LOCAL_RAG_SETTINGS_STORAGE, JSON.stringify(data))
    return data
}
