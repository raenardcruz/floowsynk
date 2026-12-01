import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { reactive } from 'vue'
import Settings from '../Settings.vue'

const routeMock = reactive({ query: {} as Record<string, any> })
const replaceMock = vi.fn((loc: any) => {
    routeMock.query = { ...(loc?.query || {}) }
})
const pushMock = vi.fn()
const addToastMock = vi.fn()

const saveRagSettingsMock = vi.fn().mockResolvedValue({
    ollamaBaseUrl: 'http://localhost:11434',
    embeddingModel: 'nomic-embed-text',
    chatModel: 'gemma4',
    llmConnectionId: 'settings_gemini',
    geminiModel: 'gemini-2.5-pro',
    hasAntigravityKey: true,
})

vi.mock('vue-router', () => ({
    useRoute: () => routeMock,
    useRouter: () => ({
        replace: replaceMock,
        push: pushMock,
    }),
}))

vi.mock('primevue/usetoast', () => ({
    useToast: () => ({ add: addToastMock }),
}))

vi.mock('../Settings.api', async (importOriginal) => {
    const actual = await importOriginal<typeof import('../Settings.api')>()
    return {
        ...actual,
        fetchAntigravitySettings: vi.fn().mockResolvedValue({
            hasKey: true,
            maskedKey: 'AIza••••••••1234',
            keySource: 'database',
            model: 'gemini-2.5-pro',
            mode: 'sdk',
            localUrl: 'http://localhost:11434/v1',
            geminiModels: actual.DEFAULT_GEMINI_MODELS,
            sdkInstalled: false,
            pythonVersion: '',
            engineStatus: 'Antigravity Cloud SDK Ready',
        }),
        saveAntigravitySettings: vi.fn(),
        testAntigravityConnection: vi.fn(),
        fetchRagSettings: vi.fn().mockResolvedValue({
            ollamaBaseUrl: 'http://localhost:11434',
            embeddingModel: 'nomic-embed-text',
            chatModel: 'gemma4',
            llmConnectionId: 'settings_gemini',
            geminiModel: 'gemini-2.5-pro',
            hasAntigravityKey: true,
        }),
        saveRagSettings: (...args: any[]) => saveRagSettingsMock(...args),
    }
})

vi.mock('@/views/Rag/Rag.api', () => ({
    fetchInstalledOllamaModels: vi.fn().mockResolvedValue({ models: [], source: 'none' }),
}))

vi.mock('@/views/Connectors/Connectors.api', () => ({
    getConnections: vi.fn().mockResolvedValue({
        toObject: () => ({ connectionsList: [] }),
    }),
}))

describe('Settings tabs and RAG Configuration', () => {
    const store = new Map<string, string>()
    const localStorageMock = {
        getItem: (key: string) => (store.has(key) ? store.get(key)! : null),
        setItem: (key: string, value: string) => {
            store.set(key, String(value))
        },
        removeItem: (key: string) => {
            store.delete(key)
        },
        clear: () => {
            store.clear()
        },
    }

    beforeEach(() => {
        vi.stubGlobal('localStorage', localStorageMock)
        store.clear()
        routeMock.query = {}
        vi.clearAllMocks()
    })

    afterEach(() => {
        store.clear()
        vi.unstubAllGlobals()
    })

    it('renders Antigravity SDK and RAG Configuration tabs and switches cleanly', async () => {
        const wrapper = mount(Settings)
        await flushPromises()

        const tabs = wrapper.findAll('[role="tab"]')
        expect(tabs.length).toBe(2)
        expect(tabs[0].text()).toContain('Antigravity SDK')
        expect(tabs[1].text()).toContain('RAG Configuration')
        expect(wrapper.text()).toContain('Antigravity SDK Configuration')

        await tabs[1].trigger('click')
        await flushPromises()

        expect(replaceMock).toHaveBeenCalledWith({ query: { tab: 'rag' } })
        expect(wrapper.text()).toContain('RAG Connection Configuration')
        expect(wrapper.text()).toContain('Active Gemini Evaluator Model:')
        expect(wrapper.text()).toContain('gemini-2.5-pro')
    })

    it('opens RAG Configuration tab directly from ?tab=rag and saves RAG settings', async () => {
        routeMock.query = { tab: 'rag' }

        const wrapper = mount(Settings)
        await flushPromises()

        expect(wrapper.text()).toContain('RAG Connection Configuration')

        const saveBtn = wrapper.findAll('button.btn-primary').find((b) => b.text().includes('Save RAG Settings'))
        expect(saveBtn).toBeTruthy()
        await saveBtn!.trigger('click')
        await flushPromises()

        expect(saveRagSettingsMock).toHaveBeenCalledWith({
            ollamaBaseUrl: 'http://localhost:11434',
            embeddingModel: 'nomic-embed-text',
            chatModel: 'gemma4',
            llmConnectionId: 'settings_gemini',
        })
    })
})
