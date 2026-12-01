<template>
    <div class="agy-chat-wrapper">
        <!-- Expandable Chat Window -->
        <transition name="agy-pop">
            <div v-if="isOpen" class="agy-chat-panel">
                <!-- Header -->
                <div class="agy-panel-header">
                    <div class="agy-header-brand">
                        <div class="agy-brand-avatar">
                            <span class="material-symbols-outlined">auto_awesome</span>
                        </div>
                        <div>
                            <div class="agy-brand-title">Antigravity Workflow AI</div>
                            <div class="agy-brand-sub">
                                <span
                                    class="agy-status-dot"
                                    :class="
                                        isGuest
                                            ? 'agy-status-dot--unauth'
                                            : isLoading
                                              ? 'agy-status-dot--busy'
                                              : sdkSettings.hasKey || sdkSettings.mode === 'local'
                                                ? 'agy-status-dot--ok'
                                                : 'agy-status-dot--warn'
                                    "
                                ></span>
                                <span v-if="isGuest">
                                    Guest Mode &mdash; Not Authorized
                                </span>
                                <span v-else-if="isLoading">
                                    Running in background ({{ elapsedSeconds }}s)...
                                </span>
                                <span v-else>
                                    {{
                                        sdkSettings.hasKey
                                            ? `SDK Active (${sdkSettings.model})`
                                            : sdkSettings.mode === 'local'
                                              ? `Local Agent (${sdkSettings.model})`
                                              : 'API Key Required'
                                    }}
                                </span>
                            </div>
                        </div>
                    </div>
                    <div class="agy-header-actions">
                        <button
                            v-if="!isGuest"
                            type="button"
                            class="agy-icon-btn"
                            title="Configure Antigravity SDK Key in Settings"
                            @click="goToSettings"
                        >
                            <span class="material-symbols-outlined" style="font-size: 18px;">settings</span>
                        </button>
                        <button
                            v-if="!isGuest"
                            type="button"
                            class="agy-icon-btn"
                            title="Reset conversation"
                            @click="resetConversation"
                        >
                            <span class="material-symbols-outlined" style="font-size: 18px;">refresh</span>
                        </button>
                        <button
                            type="button"
                            class="agy-icon-btn"
                            title="Minimize chat"
                            @click="isOpen = false"
                        >
                            <span class="material-symbols-outlined" style="font-size: 19px;">close</span>
                        </button>
                    </div>
                </div>

                <!-- Context Bar -->
                <div class="agy-context-bar">
                    <div class="agy-context-target" :title="activeWorkflow ? activeWorkflow.name : 'Process Gallery'">
                        <span class="material-symbols-outlined" style="font-size: 15px;">
                            {{ activeWorkflow ? 'account_tree' : 'grid_view' }}
                        </span>
                        <span v-if="activeWorkflow">
                            {{ activeWorkflow.name || 'Untitled' }} ({{ activeWorkflow.nodesList?.length || 0 }} nodes)
                        </span>
                        <span v-else>Process Gallery &bull; New Workflow</span>
                    </div>

                    <div class="agy-context-controls">
                        <div v-if="activeWorkflow && !isGuest" class="agy-mode-toggle">
                            <button
                                type="button"
                                class="agy-mode-btn"
                                :class="{ 'agy-mode-btn--active': actionMode === 'fix' }"
                                @click="actionMode = 'fix'"
                                title="Inspect and fix or modify the open workflow"
                            >
                                Fix / Edit
                            </button>
                            <button
                                type="button"
                                class="agy-mode-btn"
                                :class="{ 'agy-mode-btn--active': actionMode === 'create' }"
                                @click="actionMode = 'create'"
                                title="Create a brand-new workflow tab"
                            >
                                Create New
                            </button>
                        </div>
                    </div>
                </div>

                <!-- Inline API Key Quick Setup Banner (shown when key is not yet configured) -->
                <div v-if="!isGuest && !sdkSettings.hasKey && sdkSettings.mode !== 'local'" class="agy-key-banner">
                    <div class="agy-key-banner-header">
                        <span style="display: flex; align-items: center; gap: 4px;">
                            <span class="material-symbols-outlined" style="font-size: 16px;">key</span>
                            <span>Set Antigravity SDK Key</span>
                        </span>
                        <a
                            href="/settings"
                            @click.prevent="goToSettings"
                            style="color: #4f46e5; text-decoration: underline; font-size: 0.73rem; font-weight: 600;"
                        >
                            Full Settings &rarr;
                        </a>
                    </div>
                    <div class="agy-key-banner-row">
                        <input
                            type="password"
                            class="agy-key-input"
                            v-model="inlineKey"
                            placeholder="Paste Antigravity / Gemini API key..."
                            @keydown.enter.prevent="saveInlineKey"
                        />
                        <button
                            type="button"
                            class="agy-key-save-btn"
                            :disabled="!inlineKey.trim() || isSavingKey"
                            @click="saveInlineKey"
                        >
                            {{ isSavingKey ? '...' : 'Save' }}
                        </button>
                    </div>
                </div>

                <!-- Chat Messages Stream -->
                <div class="agy-messages-container" ref="messagesContainerRef">
                    <div v-if="isGuest" class="agy-unauth-state" role="alert">
                        <div class="agy-unauth-icon">
                            <span class="material-symbols-outlined">lock</span>
                        </div>
                        <span class="agy-unauth-badge">Guest Mode</span>
                        <h3 class="agy-unauth-title">Not Authorized</h3>
                        <p class="agy-unauth-desc">
                            You are viewing in Guest Mode and are not authorized to use the Antigravity Workflow AI assistant.
                            Please sign in with an authorized account to create or repair workflows.
                        </p>
                        <button type="button" class="agy-unauth-signin-btn" @click="goToLogin">
                            <span class="material-symbols-outlined" style="font-size: 16px;">login</span>
                            <span>Sign In</span>
                        </button>
                    </div>

                    <template v-else>
                        <div
                            v-for="(msg, index) in messages"
                            :key="index"
                            class="agy-msg"
                            :class="msg.role === 'user' ? 'agy-msg--user' : 'agy-msg--assistant'"
                        >
                        <div class="agy-msg-bubble" :class="{ 'agy-msg-bubble--progress': msg.isProgress }">
                            <!-- A2UI Formatted Surface -->
                            <template v-if="msg.a2ui">
                                <A2UISurfaceRenderer
                                    :payload="msg.a2ui"
                                    :disabledActions="Boolean(msg.actionResolved)"
                                    @action="(name, ctx) => handleA2UIAction(index, name, ctx)"
                                />
                                <div v-if="msg.isProgress" class="agy-bg-elapsed">
                                    <span class="agy-bg-pulse-dot"></span>
                                    <span>Background task running &bull; {{ elapsedSeconds }}s elapsed</span>
                                </div>
                                <div v-else-if="msg.modelUsed || msg.elapsedSeconds" class="agy-msg-footer">
                                    <span v-if="msg.modelUsed">{{ msg.modelUsed }}</span>
                                    <span v-if="msg.elapsedSeconds">&bull; {{ msg.elapsedSeconds }}s</span>
                                </div>
                            </template>

                            <!-- Plain Text Fallback (for initial welcome / errors) -->
                            <template v-else>
                                <div>{{ msg.content }}</div>

                                <div v-if="msg.issuesFound && msg.issuesFound.length > 0" class="agy-detail-box">
                                    <div class="agy-detail-title" style="color: #d97706;">
                                        <span class="material-symbols-outlined" style="font-size: 14px;">bug_report</span>
                                        <span>Issues Diagnosed ({{ msg.issuesFound.length }})</span>
                                    </div>
                                    <ul class="agy-detail-list">
                                        <li v-for="(iss, iIdx) in msg.issuesFound" :key="iIdx">{{ iss }}</li>
                                    </ul>
                                </div>

                                <div v-if="msg.changes && msg.changes.length > 0" class="agy-detail-box">
                                    <div class="agy-detail-title" style="color: #15803d;">
                                        <span class="material-symbols-outlined" style="font-size: 14px;">check_circle</span>
                                        <span>{{ msg.action === 'fixed' ? 'Fixes Applied' : 'Workflow Steps Built' }} ({{ msg.changes.length }})</span>
                                    </div>
                                    <ul class="agy-detail-list">
                                        <li v-for="(ch, cIdx) in msg.changes" :key="cIdx">{{ ch }}</li>
                                    </ul>
                                </div>

                                <div v-if="msg.workflow" class="agy-workflow-card">
                                    <div class="agy-wf-info">
                                        <div class="agy-wf-name">{{ msg.workflow.name || 'Generated Workflow' }}</div>
                                        <div class="agy-wf-meta">
                                            {{ msg.workflow.nodesList?.length || 0 }} nodes &bull;
                                            {{ msg.workflow.edgesList?.length || 0 }} edges &bull;
                                            {{ msg.workflow.type || 'default' }}
                                        </div>
                                    </div>
                                    <button
                                        type="button"
                                        class="agy-apply-btn"
                                        @click="applyWorkflowToCanvas(msg.workflow, (msg.action === 'fixed' ? 'fixed' : 'created'))"
                                    >
                                        <span class="material-symbols-outlined" style="font-size: 15px;">
                                            {{ msg.action === 'fixed' ? 'build' : 'open_in_new' }}
                                        </span>
                                        <span>{{ msg.action === 'fixed' ? 'Re-Apply Fix' : 'Open in Canvas' }}</span>
                                    </button>
                                </div>
                            </template>
                        </div>
                    </div>
                    </template>
                </div>

                <!-- Context-Aware Quick Action Chips -->
                <div v-if="!isGuest" class="agy-quick-chips">
                    <template v-if="activeWorkflow && actionMode === 'fix'">
                        <button
                            type="button"
                            class="agy-chip"
                            :disabled="isLoading"
                            @click="runQuickPrompt('Diagnose and fix all issues, broken edges, or missing parameters on this workflow.', 'fix')"
                        >
                            <span>🔧 Fix workflow issues</span>
                        </button>
                        <button
                            type="button"
                            class="agy-chip"
                            :disabled="isLoading"
                            @click="runQuickPrompt('Add an audit logging node and connect any disconnected nodes in this workflow.', 'fix')"
                        >
                            <span>📋 Add audit logging</span>
                        </button>
                        <button
                            type="button"
                            class="agy-chip"
                            :disabled="isLoading"
                            @click="runQuickPrompt('Add a webhook JSON response node at the end of this workflow.', 'fix')"
                        >
                            <span>⚡ Add webhook response</span>
                        </button>
                        <button
                            type="button"
                            class="agy-chip"
                            :disabled="isLoading"
                            @click="runQuickPrompt('Add a sticky note documenting the architecture of this workflow.', 'fix')"
                        >
                            <span>📝 Add sticky note</span>
                        </button>
                    </template>
                    <template v-else>
                        <button
                            type="button"
                            class="agy-chip"
                            :disabled="isLoading"
                            @click="runQuickPrompt('Create a webhook workflow that validates incoming JSON with JavaScript code, checks a condition, sends a Slack notification, and returns a webhook response.', 'create')"
                        >
                            <span>🚀 Webhook + Condition + Slack</span>
                        </button>
                        <button
                            type="button"
                            class="agy-chip"
                            :disabled="isLoading"
                            @click="runQuickPrompt('Create a scheduled interval workflow that fetches data from an external REST API, transforms it with JavaScript code, and logs the output.', 'create')"
                        >
                            <span>⏱️ Scheduled REST API Sync</span>
                        </button>
                        <button
                            type="button"
                            class="agy-chip"
                            :disabled="isLoading"
                            @click="runQuickPrompt('Create a webhook workflow that queries AI RAG Knowledge Base, logs the answer, and returns a webhook response.', 'create')"
                        >
                            <span>🧠 AI RAG Assistant Workflow</span>
                        </button>
                    </template>
                </div>

                <!-- Input Composer -->
                <div class="agy-composer">
                    <textarea
                        class="agy-textarea"
                        v-model="promptInput"
                        :disabled="isLoading || isGuest"
                        :placeholder="
                            isGuest
                                ? 'Not authorized in Guest Mode — sign in to use Antigravity AI'
                                : isLoading
                                  ? 'Antigravity is working in the background...'
                                  : activeWorkflow && actionMode === 'fix'
                                    ? 'Ask Antigravity to fix an issue or update this workflow...'
                                    : 'Describe your process and Antigravity will create the workflow...'
                        "
                        rows="2"
                        @keydown.enter.exact.prevent="handleSend"
                    ></textarea>
                    <button
                        type="button"
                        class="agy-send-btn"
                        :disabled="!promptInput.trim() || isLoading || isGuest"
                        @click="handleSend"
                        title="Send to Antigravity SDK"
                    >
                        <span class="material-symbols-outlined" style="font-size: 19px;">send</span>
                    </button>
                </div>
            </div>
        </transition>

        <!-- Floating Chat Bubble Button -->
        <button
            v-if="!isOpen"
            type="button"
            class="agy-chat-launcher"
            :class="{ 'agy-chat-launcher--working': isLoading }"
            @click="openChatBubble"
            :title="
                isGuest
                    ? 'Antigravity AI — Not authorized in Guest Mode'
                    : isLoading
                      ? `Background task: ${activeBackgroundStageLabel}`
                      : 'Open Antigravity SDK Workflow Assistant'
            "
        >
            <span v-if="isLoading" class="agy-working-pill">
                <span class="material-symbols-outlined agy-working-spin">sync</span>
                <span>Working ({{ elapsedSeconds }}s)</span>
            </span>
            <span v-else-if="isGuest" class="agy-guest-lock-pill">
                <span class="material-symbols-outlined" style="font-size: 12px;">lock</span>
                <span>Guest</span>
            </span>
            <span v-else-if="failedStepsCount > 0" class="agy-error-alert-dot">
                {{ failedStepsCount }} Issue{{ failedStepsCount > 1 ? 's' : '' }}
            </span>
            <span class="material-symbols-outlined agy-launcher-icon">auto_awesome</span>
            <span>Antigravity AI</span>
        </button>
    </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import { useWorkflowStore } from '../Workflow.hooks'
import { useWorkflowCanvasStore } from '../Canvas/Workflow.Canvas.hooks'
import { getSelectedEnvironment } from '@/components/Composable/constants'
import { useConnectorCatalog } from '@/views/Connectors/Connectors.api'
import { logout } from '@/views/Home/Home.helper'
import { NodeStatus } from 'proto/workflow/workflow_pb'
import {
    fetchAntigravitySettings,
    saveAntigravitySettings,
    sendAntigravityChatStream,
    AntigravitySettings,
    AntigravityChatMessage,
} from '@/views/Settings/Settings.api'
import A2UISurfaceRenderer from './A2UISurfaceRenderer.vue'
import type { A2UIPayload } from './a2ui.types'

const router = useRouter()
const toast = useToast()
const { activeTab, tabs } = useWorkflowStore()
const { fetchConnectorCatalog } = useConnectorCatalog()

const isGuest = computed(() => localStorage.getItem('sessionToken') === 'guest')
const isOpen = ref(false)
const isLoading = ref(false)
const isSavingKey = ref(false)
const inlineKey = ref('')
const promptInput = ref('')
const actionMode = ref<'create' | 'fix'>('create')
const messagesContainerRef = ref<HTMLElement | null>(null)
const elapsedSeconds = ref(0)
const activeBackgroundStageLabel = ref('Starting background task...')
let elapsedTimer: ReturnType<typeof setInterval> | null = null

const sdkSettings = ref<AntigravitySettings>({
    hasKey: false,
    maskedKey: '',
    keySource: 'none',
    model: 'gemini-2.5-flash',
    mode: 'sdk',
    localUrl: 'http://localhost:11434/v1',
    sdkInstalled: false,
    pythonVersion: '',
    engineStatus: 'Antigravity SDK Ready',
})

const activeWorkflow = computed(() => {
    if (!activeTab.value || activeTab.value === 'main') return null
    return tabs.value.find(t => t.id === activeTab.value) || null
})

watch(
    () => activeTab.value,
    (newTab) => {
        if (newTab && newTab !== 'main') {
            actionMode.value = 'fix'
        } else {
            actionMode.value = 'create'
        }
    },
    { immediate: true }
)

const effectiveAction = computed<'create' | 'fix'>(() => {
    if (!activeWorkflow.value) return 'create'
    return actionMode.value
})

const activeReplayErrors = computed(() => {
    if (!activeWorkflow.value) return []
    const store = useWorkflowCanvasStore(activeWorkflow.value.id)
    const errors: any[] = []
    if (store?.replayData?.value) {
        for (const item of store.replayData.value) {
            if (item.status === NodeStatus.FAILED || String(item.status).toLowerCase() === 'failed' || String(item.status) === '3') {
                errors.push({
                    nodeid: item.nodeid || (item as any).nodeId,
                    message: item.message,
                    status: 'FAILED',
                })
            }
        }
    }
    if (store?.nodeStatuses?.value) {
        for (const [nodeId, st] of Object.entries(store.nodeStatuses.value)) {
            if (st === 'error' && !errors.some(e => e.nodeid === nodeId)) {
                errors.push({
                    nodeid: nodeId,
                    message: 'Node marked in error state during execution',
                    status: 'FAILED',
                })
            }
        }
    }
    return errors
})

const failedStepsCount = computed(() => activeReplayErrors.value.length)

const buildWelcomeA2UI = (text: string): A2UIPayload => ({
    version: 'v0.8',
    messages: [
        {
            surfaceUpdate: {
                surfaceId: 'agy-welcome',
                components: [
                    {
                        id: 'root',
                        component: {
                            Column: { children: { explicitList: ['hdr', 'body'] } },
                        },
                    },
                    {
                        id: 'hdr',
                        component: {
                            Row: {
                                align: 'center',
                                children: { explicitList: ['icon', 'title'] },
                            },
                        },
                    },
                    {
                        id: 'icon',
                        component: { Icon: { name: { literalString: 'auto_awesome' } } },
                    },
                    {
                        id: 'title',
                        component: {
                            Text: {
                                text: { literalString: 'Antigravity Workflow Architect' },
                                usageHint: 'h3',
                            },
                        },
                    },
                    {
                        id: 'body',
                        component: {
                            Text: {
                                text: { path: '/summary' },
                                usageHint: 'body',
                            },
                        },
                    },
                ],
            },
        },
        {
            dataModelUpdate: {
                surfaceId: 'agy-welcome',
                contents: { summary: text },
            },
        },
        {
            beginRendering: {
                surfaceId: 'agy-welcome',
                root: 'root',
            },
        },
    ],
})

const buildInitialProgressA2UI = (headline: string): A2UIPayload => ({
    version: 'v0.8',
    messages: [
        {
            surfaceUpdate: {
                surfaceId: 'agy-bg-init',
                components: [
                    {
                        id: 'root',
                        component: { Card: { variant: 'info', child: 'col' } },
                    },
                    {
                        id: 'col',
                        component: {
                            Column: { children: { explicitList: ['hdr', 'detail', 'steps'] } },
                        },
                    },
                    {
                        id: 'hdr',
                        component: {
                            Row: {
                                justify: 'between',
                                align: 'center',
                                children: { explicitList: ['title_row', 'badge'] },
                            },
                        },
                    },
                    {
                        id: 'title_row',
                        component: {
                            Row: {
                                align: 'center',
                                children: { explicitList: ['spin_icon', 'title_txt'] },
                            },
                        },
                    },
                    {
                        id: 'spin_icon',
                        component: { Icon: { name: { literalString: 'sync' }, spin: true } },
                    },
                    {
                        id: 'title_txt',
                        component: {
                            Text: {
                                text: { literalString: 'Antigravity Background Task' },
                                usageHint: 'h3',
                            },
                        },
                    },
                    {
                        id: 'badge',
                        component: {
                            Badge: {
                                label: { literalString: 'In Progress' },
                                variant: 'info',
                            },
                        },
                    },
                    {
                        id: 'detail',
                        component: {
                            Text: {
                                text: { path: '/headline' },
                                usageHint: 'caption',
                            },
                        },
                    },
                    {
                        id: 'steps',
                        component: {
                            ProgressList: { steps: { path: '/steps' } },
                        },
                    },
                ],
            },
        },
        {
            dataModelUpdate: {
                surfaceId: 'agy-bg-init',
                contents: {
                    headline,
                    steps: [
                        { stage: 'analyzing_intent', label: 'Analyzing request & workflow context', status: 'running' },
                        { stage: 'checking_connectors', label: 'Checking configured connectors & templates', status: 'pending' },
                        { stage: 'generating_workflow', label: 'Architecting workflow using node rules', status: 'pending' },
                        { stage: 'validating_workflow', label: 'Validating expressions, handles & bindings', status: 'pending' },
                    ],
                },
            },
        },
        {
            beginRendering: {
                surfaceId: 'agy-bg-init',
                root: 'root',
            },
        },
    ],
})

const messages = ref<AntigravityChatMessage[]>([
    {
        role: 'assistant',
        content:
            'Hi! I am your Antigravity SDK Workflow Assistant. Describe any process to generate a complete workflow, or open an existing workflow tab and ask me to diagnose and fix issues.',
        a2ui: buildWelcomeA2UI(
            'Hi! I am your Antigravity SDK Workflow Assistant. Describe any process to generate a complete workflow, or open an existing workflow tab and ask me to diagnose and fix issues.'
        ),
    },
])

const scrollToBottom = async () => {
    await nextTick()
    if (messagesContainerRef.value) {
        messagesContainerRef.value.scrollTop = messagesContainerRef.value.scrollHeight
    }
}

const refreshSettings = async () => {
    if (isGuest.value) return
    sdkSettings.value = await fetchAntigravitySettings()
}

const openChatBubble = async () => {
    isOpen.value = true
    if (!isGuest.value) {
        await refreshSettings()
    }
    await scrollToBottom()
}

const goToSettings = () => {
    router.push('/settings')
}

const goToLogin = () => {
    logout()
}

const resetConversation = () => {
    const resetText =
        'Conversation reset. Describe a process for Antigravity SDK to create a workflow, or ask me to fix an issue on your active workflow!'
    messages.value = [
        {
            role: 'assistant',
            content: resetText,
            a2ui: buildWelcomeA2UI(resetText),
        },
    ]
}

const saveInlineKey = async () => {
    if (isGuest.value || !inlineKey.value.trim()) return
    isSavingKey.value = true
    try {
        sdkSettings.value = await saveAntigravitySettings({
            apiKey: inlineKey.value.trim(),
        })
        inlineKey.value = ''
        toast.add({
            severity: 'success',
            summary: 'Antigravity Key Saved',
            detail: 'Your Antigravity SDK API key is now active.',
            life: 3000,
        })
    } catch (err: any) {
        toast.add({
            severity: 'error',
            summary: 'Failed to Save Key',
            detail: err.message || 'Could not save API key',
            life: 4000,
        })
    } finally {
        isSavingKey.value = false
    }
}

const applyWorkflowToCanvas = (wfObj: any, action: 'created' | 'fixed' | 'message' | 'setup_connectors') => {
    if (!wfObj) return
    const cloned = JSON.parse(JSON.stringify(wfObj))

    if (action === 'fixed' && activeWorkflow.value) {
        const idx = tabs.value.findIndex(t => t.id === activeWorkflow.value!.id)
        if (idx !== -1) {
            const current = tabs.value[idx]
            current.name = cloned.name || current.name
            current.description = cloned.description || current.description
            current.type = cloned.type || current.type
            current.nodesList = Array.isArray(cloned.nodesList) ? cloned.nodesList : current.nodesList
            current.edgesList = Array.isArray(cloned.edgesList) ? cloned.edgesList : current.edgesList

            const store = useWorkflowCanvasStore(current.id)
            if (store?.nodeStatuses?.value) {
                store.nodeStatuses.value = {}
            }
            toast.add({
                severity: 'success',
                summary: 'Workflow Fixed by Antigravity',
                detail: `Applied fixes to "${current.name}".`,
                life: 3500,
            })
            return
        }
    }

    const existingIdx = tabs.value.findIndex(t => t.id === cloned.id)
    if (existingIdx !== -1) {
        tabs.value[existingIdx] = cloned
    } else {
        tabs.value.push(cloned)
    }
    activeTab.value = cloned.id
    actionMode.value = 'fix'
    toast.add({
        severity: 'success',
        summary: 'Workflow Created by Antigravity',
        detail: `Opened "${cloned.name}" on the canvas.`,
        life: 3500,
    })
}

const startElapsedTimer = () => {
    stopElapsedTimer()
    elapsedSeconds.value = 0
    elapsedTimer = setInterval(() => {
        elapsedSeconds.value += 1
    }, 1000)
}

const stopElapsedTimer = () => {
    if (elapsedTimer) {
        clearInterval(elapsedTimer)
        elapsedTimer = null
    }
}

const executeChatRequest = async (opts: {
    message: string
    action: 'create' | 'fix' | 'auto' | 'chat'
    setupEmptyConnectors?: string[]
    declinedConnectors?: string[]
}) => {
    isLoading.value = true
    const initialHeadline =
        opts.setupEmptyConnectors && opts.setupEmptyConnectors.length > 0
            ? 'Setting up placeholder connector(s) and architecting your workflow...'
            : opts.action === 'fix'
              ? 'Inspecting nodes, handles, expressions & replay logs...'
              : 'Analyzing request & architecting your workflow...'
    activeBackgroundStageLabel.value = initialHeadline
    startElapsedTimer()

    const progressIndex = messages.value.length
    messages.value.push({
        role: 'assistant',
        content: initialHeadline,
        isProgress: true,
        a2ui: buildInitialProgressA2UI(initialHeadline),
    })
    await scrollToBottom()

    try {
        const historyPayload = messages.value
            .slice(0, progressIndex)
            .filter(m => !m.isProgress)
            .slice(-8)
            .map(m => ({ role: m.role, content: m.content }))

        const resp = await sendAntigravityChatStream(
            {
                message: opts.message,
                action: opts.action,
                currentWorkflow: activeWorkflow.value ? JSON.parse(JSON.stringify(activeWorkflow.value)) : undefined,
                replayErrors: activeReplayErrors.value,
                history: historyPayload,
                environment: getSelectedEnvironment(),
                setupEmptyConnectors: opts.setupEmptyConnectors,
                declinedConnectors: opts.declinedConnectors,
            },
            {
                onProgress: (evt) => {
                    activeBackgroundStageLabel.value = evt.label || activeBackgroundStageLabel.value
                    const targetMsg = messages.value[progressIndex]
                    if (targetMsg && targetMsg.isProgress) {
                        targetMsg.content = evt.label
                        targetMsg.progressSteps = evt.steps
                        if (evt.a2ui) {
                            targetMsg.a2ui = evt.a2ui
                        }
                    }
                    scrollToBottom()
                },
            }
        )

        const duration = elapsedSeconds.value
        messages.value[progressIndex] = {
            role: 'assistant',
            content: resp.reply,
            action: resp.action,
            changes: resp.changes,
            issuesFound: resp.issuesFound,
            workflow: resp.workflow,
            engineUsed: resp.engineUsed,
            modelUsed: resp.modelUsed,
            missingConnectors: resp.missingConnectors,
            createdConnections: resp.createdConnections,
            progressSteps: resp.progressSteps,
            a2ui: resp.a2ui,
            isProgress: false,
            elapsedSeconds: duration,
        }

        if (resp.createdConnections && resp.createdConnections.length > 0) {
            await fetchConnectorCatalog(true)
            toast.add({
                severity: 'info',
                summary: 'Placeholder Connector(s) Created',
                detail: `Created ${resp.createdConnections.map(c => c.name).join(', ')} with empty values. Configure credentials in Connectors before production use.`,
                life: 5000,
            })
        }

        if (resp.workflow) {
            applyWorkflowToCanvas(resp.workflow, resp.action)
        }
    } catch (err: any) {
        if (err.requiresKey) {
            await refreshSettings()
        }
        messages.value[progressIndex] = {
            role: 'assistant',
            content: err.message || 'Antigravity SDK encountered an error processing your request.',
            isProgress: false,
        }
    } finally {
        stopElapsedTimer()
        isLoading.value = false
        await scrollToBottom()
    }
}

const handleA2UIAction = async (msgIndex: number, actionName: string, ctx: Record<string, any>) => {
    if (isGuest.value) return
    const msg = messages.value[msgIndex]
    if (!msg) return

    if (actionName === 'apply_workflow') {
        if (msg.workflow) {
            applyWorkflowToCanvas(msg.workflow, msg.action || 'created')
        }
        return
    }

    if (isLoading.value || msg.actionResolved) return

    if (actionName === 'setup_empty_connectors') {
        msg.actionResolved = true
        const connectorIds = Array.isArray(ctx.connectorIds)
            ? ctx.connectorIds
            : (msg.missingConnectors || []).map(c => c.connectorId)
        const originalPrompt = String(ctx.originalPrompt || findLastUserPromptBefore(msgIndex) || '')
        const originalAction = (ctx.originalAction as 'create' | 'fix') || effectiveAction.value

        messages.value.push({
            role: 'user',
            content: 'Yes, set up the connector(s) with empty values for now and build the workflow.',
        })
        await scrollToBottom()

        await executeChatRequest({
            message: originalPrompt,
            action: originalAction,
            setupEmptyConnectors: connectorIds,
        })
        return
    }

    if (actionName === 'use_api_fallback') {
        msg.actionResolved = true
        const connectorIds = Array.isArray(ctx.connectorIds)
            ? ctx.connectorIds
            : (msg.missingConnectors || []).map(c => c.connectorId)
        const originalPrompt = String(ctx.originalPrompt || findLastUserPromptBefore(msgIndex) || '')
        const originalAction = (ctx.originalAction as 'create' | 'fix') || effectiveAction.value

        messages.value.push({
            role: 'user',
            content: 'No thanks, use standard REST API nodes instead.',
        })
        await scrollToBottom()

        await executeChatRequest({
            message: originalPrompt,
            action: originalAction,
            declinedConnectors: connectorIds,
        })
    }
}

const findLastUserPromptBefore = (index: number): string => {
    for (let i = index - 1; i >= 0; i--) {
        if (messages.value[i].role === 'user' && messages.value[i].content.trim()) {
            return messages.value[i].content
        }
    }
    return ''
}

const findPendingSetupMessageIndex = (): number => {
    for (let i = messages.value.length - 1; i >= 0; i--) {
        const m = messages.value[i]
        if (m.role === 'assistant' && !m.isProgress) {
            if (m.action === 'setup_connectors' && !m.actionResolved && m.missingConnectors && m.missingConnectors.length > 0) {
                return i
            }
            return -1
        }
    }
    return -1
}

const isAffirmativeReply = (text: string): boolean => {
    const clean = text.toLowerCase().trim().replace(/[.!,?]+$/g, '')
    return ['yes', 'yeah', 'yep', 'sure', 'ok', 'okay', 'please', 'go ahead', 'do it', 'set it up', 'setup', 'use empty', 'empty values'].includes(clean)
}

const isNegativeReply = (text: string): boolean => {
    const clean = text.toLowerCase().trim().replace(/[.!,?]+$/g, '')
    return ['no', 'nope', 'skip', 'cancel', 'no thanks', 'use api', 'rest api', 'dont', "don't"].includes(clean)
}

const runQuickPrompt = (promptText: string, mode: 'create' | 'fix') => {
    if (isGuest.value) return
    actionMode.value = mode
    promptInput.value = promptText
    handleSend()
}

const handleSend = async () => {
    if (isGuest.value) return
    const text = promptInput.value.trim()
    if (!text || isLoading.value) return

    promptInput.value = ''

    // Check if the user is replying yes/no to a pending connector setup prompt
    const pendingIdx = findPendingSetupMessageIndex()
    if (pendingIdx !== -1) {
        const pendingMsg = messages.value[pendingIdx]
        const connectorIds = (pendingMsg.missingConnectors || []).map(c => c.connectorId)
        const originalPrompt = findLastUserPromptBefore(pendingIdx) || text

        if (isAffirmativeReply(text)) {
            pendingMsg.actionResolved = true
            messages.value.push({ role: 'user', content: text })
            await scrollToBottom()
            await executeChatRequest({
                message: originalPrompt,
                action: effectiveAction.value,
                setupEmptyConnectors: connectorIds,
            })
            return
        }
        if (isNegativeReply(text)) {
            pendingMsg.actionResolved = true
            messages.value.push({ role: 'user', content: text })
            await scrollToBottom()
            await executeChatRequest({
                message: originalPrompt,
                action: effectiveAction.value,
                declinedConnectors: connectorIds,
            })
            return
        }
    }

    messages.value.push({
        role: 'user',
        content: text,
    })
    await scrollToBottom()

    await executeChatRequest({
        message: text,
        action: effectiveAction.value,
    })
}

onMounted(() => {
    refreshSettings()
})

onUnmounted(() => {
    stopElapsedTimer()
})
</script>

<style scoped src="./AntigravityChatBubble.styles.css"></style>
