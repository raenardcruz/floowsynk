import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { ref } from 'vue'
import AntigravityChatBubble from '../AntigravityChatBubble.vue'

const pushMock = vi.fn()
const addToastMock = vi.fn()
const fetchAntigravitySettingsMock = vi.fn().mockResolvedValue({
    hasKey: false,
    maskedKey: '',
    keySource: 'none',
    model: 'gemini-2.5-flash',
    mode: 'sdk',
    localUrl: 'http://localhost:11434/v1',
    sdkInstalled: false,
    pythonVersion: '',
    engineStatus: 'Ready',
})
const sendAntigravityChatStreamMock = vi.fn()

vi.mock('vue-router', () => ({
    useRouter: () => ({ push: pushMock }),
}))

vi.mock('primevue/usetoast', () => ({
    useToast: () => ({ add: addToastMock }),
}))

vi.mock('../../Workflow.hooks', () => ({
    useWorkflowStore: () => ({
        activeTab: ref('main'),
        tabs: ref([]),
    }),
}))

vi.mock('../../Canvas/Workflow.Canvas.hooks', () => ({
    useWorkflowCanvasStore: () => ({
        replayData: ref([]),
        nodeStatuses: ref({}),
    }),
}))

vi.mock('@/views/Connectors/Connectors.api', () => ({
    useConnectorCatalog: () => ({
        fetchConnectorCatalog: vi.fn(),
    }),
}))

vi.mock('@/views/Home/Home.helper', () => ({
    logout: vi.fn(),
}))

vi.mock('@/views/Settings/Settings.api', () => ({
    fetchAntigravitySettings: () => fetchAntigravitySettingsMock(),
    saveAntigravitySettings: vi.fn(),
    sendAntigravityChatStream: (...args: any[]) => sendAntigravityChatStreamMock(...args),
}))

describe('AntigravityChatBubble Guest Mode authorization', () => {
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
        vi.clearAllMocks()
    })

    afterEach(() => {
        store.clear()
        vi.unstubAllGlobals()
    })

    it('shows Not Authorized state in chat bubble when in Guest Mode', async () => {
        localStorage.setItem('sessionToken', 'guest')

        const wrapper = mount(AntigravityChatBubble)
        await flushPromises()

        // Open the floating chat bubble
        await wrapper.find('.agy-chat-launcher').trigger('click')
        await flushPromises()

        expect(wrapper.find('.agy-unauth-state').exists()).toBe(true)
        expect(wrapper.text()).toContain('Not Authorized')
        expect(wrapper.text()).toContain('Guest Mode')
        expect(wrapper.find('.agy-key-banner').exists()).toBe(false)
        expect(wrapper.find('.agy-quick-chips').exists()).toBe(false)

        const textarea = wrapper.find('textarea.agy-textarea')
        expect((textarea.element as HTMLTextAreaElement).disabled).toBe(true)
        expect(textarea.attributes('placeholder')).toContain('Not authorized in Guest Mode')

        const sendBtn = wrapper.find('button.agy-send-btn')
        expect((sendBtn.element as HTMLButtonElement).disabled).toBe(true)
        expect(fetchAntigravitySettingsMock).not.toHaveBeenCalled()
        expect(sendAntigravityChatStreamMock).not.toHaveBeenCalled()
    })

    it('shows normal chat assistant when authenticated', async () => {
        localStorage.setItem('sessionToken', 'valid-user-token')

        const wrapper = mount(AntigravityChatBubble)
        await flushPromises()

        await wrapper.find('.agy-chat-launcher').trigger('click')
        await flushPromises()

        expect(wrapper.find('.agy-unauth-state').exists()).toBe(false)
        expect(wrapper.find('.agy-quick-chips').exists()).toBe(true)
        expect(fetchAntigravitySettingsMock).toHaveBeenCalled()
    })
})
