<template>
    <div class="settings-page">
        <div class="settings-header">
            <div class="settings-title-group">
                <h1>Platform Settings</h1>
                <p class="settings-subtitle">
                    Configure Antigravity SDK, Gemini models, and RAG Knowledge Base defaults.
                </p>
            </div>
            <div
                v-if="activeTab === 'antigravity'"
                class="settings-status-pill"
                :class="settings.hasKey || form.mode === 'local' ? 'settings-status-pill--ready' : 'settings-status-pill--missing'"
            >
                <span class="material-symbols-outlined" style="font-size: 18px;">
                    {{ settings.hasKey || form.mode === 'local' ? 'verified' : 'key_off' }}
                </span>
                <span>
                    {{
                        settings.hasKey
                            ? `API Key Active (${settings.maskedKey})`
                            : form.mode === 'local'
                              ? 'Local Agent Mode Active'
                              : 'API Key Not Configured'
                    }}
                </span>
            </div>
            <div
                v-else
                class="settings-status-pill settings-status-pill--ready"
            >
                <span class="material-symbols-outlined" style="font-size: 18px;">database</span>
                <span>RAG Evaluator: {{ ragEvaluatorSummary }}</span>
            </div>
        </div>

        <!-- Settings Navigation Tabs -->
        <div class="settings-tabs" role="tablist" aria-label="Settings sections">
            <button
                type="button"
                role="tab"
                class="settings-tab"
                :class="{ 'settings-tab--active': activeTab === 'antigravity' }"
                :aria-selected="activeTab === 'antigravity'"
                @click="setActiveTab('antigravity')"
            >
                <span class="material-symbols-outlined" style="font-size: 18px;">auto_awesome</span>
                <span>Antigravity SDK</span>
            </button>
            <button
                type="button"
                role="tab"
                class="settings-tab"
                :class="{ 'settings-tab--active': activeTab === 'rag' }"
                :aria-selected="activeTab === 'rag'"
                @click="setActiveTab('rag')"
            >
                <span class="material-symbols-outlined" style="font-size: 18px;">database</span>
                <span>RAG Configuration</span>
            </button>
        </div>

        <div v-if="activeTab === 'antigravity'" class="settings-grid">
            <!-- Left Main Configuration Card -->
            <div class="settings-card">
                <div class="card-section-header">
                    <div class="card-section-icon">
                        <span class="material-symbols-outlined">auto_awesome</span>
                    </div>
                    <div>
                        <h2 class="card-section-title">Antigravity SDK Configuration</h2>
                        <p class="card-section-caption">
                            Powers the Workflow Assistant Chat Bubble for process generation &amp; workflow debugging
                        </p>
                    </div>
                </div>

                <!-- Execution Mode Selector -->
                <div class="settings-field">
                    <label class="settings-label">
                        <span>Antigravity Agent Runtime Mode</span>
                    </label>
                    <div class="mode-selector">
                        <button
                            type="button"
                            class="mode-option"
                            :class="{ 'mode-option--active': form.mode === 'sdk' }"
                            @click="form.mode = 'sdk'"
                        >
                            <div class="mode-option-title">
                                <span class="material-symbols-outlined" style="font-size: 18px; color: #818cf8;">cloud</span>
                                <span>Antigravity Cloud SDK</span>
                            </div>
                            <div class="mode-option-desc">
                                Uses <code>LocalAgentConfig</code> with your Antigravity / Gemini API Key.
                            </div>
                        </button>
                        <button
                            type="button"
                            class="mode-option"
                            :class="{ 'mode-option--active': form.mode === 'local' }"
                            @click="form.mode = 'local'"
                        >
                            <div class="mode-option-title">
                                <span class="material-symbols-outlined" style="font-size: 18px; color: #34d399;">memory</span>
                                <span>Local Model Agent</span>
                            </div>
                            <div class="mode-option-desc">
                                Uses <code>LocalOpenAIAgentConfig</code> (Ollama / LM Studio / vLLM).
                            </div>
                        </button>
                    </div>
                </div>

                <!-- API Key Input -->
                <div class="settings-field">
                    <label class="settings-label" for="antigravity-api-key-input">
                        <span>Antigravity SDK API Key (<code>GEMINI_API_KEY</code>)</span>
                        <span v-if="settings.hasKey" class="key-badge">Saved: {{ settings.maskedKey }}</span>
                    </label>
                    <div class="key-input-group">
                        <input
                            id="antigravity-api-key-input"
                            class="settings-input"
                            :type="showKey ? 'text' : 'password'"
                            v-model="form.apiKey"
                            :disabled="isGuest"
                            :placeholder="settings.hasKey ? `Stored key (${settings.maskedKey}) — enter a new key to replace` : 'Paste your Antigravity / Gemini API Key (e.g. AIza...)'"
                        />
                        <button
                            type="button"
                            class="icon-btn"
                            @click="showKey = !showKey"
                            :title="showKey ? 'Hide API Key' : 'Show API Key'"
                        >
                            <span class="material-symbols-outlined">{{ showKey ? 'visibility_off' : 'visibility' }}</span>
                        </button>
                        <button
                            v-if="settings.hasKey && !isGuest"
                            type="button"
                            class="icon-btn icon-btn--danger"
                            @click="handleClearKey"
                            title="Remove stored API Key"
                        >
                            <span class="material-symbols-outlined">delete</span>
                        </button>
                    </div>
                    <span class="settings-hint">
                        Your API key is encrypted with AES-GCM on the Floowsynk server and injected into the Antigravity SDK runtime when generating or fixing workflows.
                    </span>
                </div>

                <!-- Model Selector -->
                <div class="settings-field">
                    <label class="settings-label" for="antigravity-model-select">
                        <span>Antigravity Agent Model</span>
                        <button
                            v-if="!isGuest"
                            type="button"
                            class="manage-models-toggle"
                            @click="showModelManager = !showModelManager"
                        >
                            <span class="material-symbols-outlined" style="font-size: 15px;">
                                {{ showModelManager ? 'expand_less' : 'tune' }}
                            </span>
                            <span>{{ showModelManager ? 'Hide Model Manager' : 'Manage Gemini Models' }}</span>
                        </button>
                    </label>
                    <select
                        id="antigravity-model-select"
                        class="settings-select"
                        v-model="form.model"
                        :disabled="isGuest"
                    >
                        <optgroup label="Google Antigravity / Gemini Cloud Models">
                            <option
                                v-for="m in geminiModels"
                                :key="m.id"
                                :value="m.id"
                            >
                                {{ m.name }}
                            </option>
                        </optgroup>
                        <optgroup label="Local Models (LocalOpenAIAgentConfig)">
                            <option value="gemma4:26b">Gemma 4 26B (gemma4:26b)</option>
                            <option value="gemma4">Gemma 4 (gemma4)</option>
                            <option value="llama3.1">Llama 3.1</option>
                            <option value="qwen2.5-coder">Qwen 2.5 Coder</option>
                        </optgroup>
                    </select>

                    <!-- Gemini Model Manager Panel -->
                    <div v-if="showModelManager && !isGuest" class="model-manager-panel">
                        <div class="model-manager-header">
                            <span class="model-manager-title">Manage Gemini Models</span>
                            <button
                                type="button"
                                class="model-reset-btn"
                                :disabled="isSavingModels"
                                @click="handleResetModels"
                                title="Restore default Gemini models"
                            >
                                <span class="material-symbols-outlined" style="font-size: 14px;">restart_alt</span>
                                <span>Reset Defaults</span>
                            </button>
                        </div>

                        <div class="model-list">
                            <div
                                v-for="(m, idx) in geminiModels"
                                :key="m.id"
                                class="model-list-item"
                            >
                                <template v-if="editingIndex === idx">
                                    <div class="model-edit-fields">
                                        <input
                                            class="settings-input settings-input--compact"
                                            type="text"
                                            v-model="editForm.id"
                                            placeholder="Model ID (e.g. gemini-2.5-flash)"
                                        />
                                        <input
                                            class="settings-input settings-input--compact"
                                            type="text"
                                            v-model="editForm.name"
                                            placeholder="Display Name"
                                        />
                                    </div>
                                    <div class="model-item-actions">
                                        <button
                                            type="button"
                                            class="icon-btn icon-btn--compact icon-btn--success"
                                            :disabled="isSavingModels"
                                            @click="saveEditModel(idx)"
                                            title="Save changes"
                                        >
                                            <span class="material-symbols-outlined" style="font-size: 16px;">check</span>
                                        </button>
                                        <button
                                            type="button"
                                            class="icon-btn icon-btn--compact"
                                            @click="cancelEditModel"
                                            title="Cancel"
                                        >
                                            <span class="material-symbols-outlined" style="font-size: 16px;">close</span>
                                        </button>
                                    </div>
                                </template>
                                <template v-else>
                                    <div class="model-item-info">
                                        <span class="model-item-name">{{ m.name }}</span>
                                        <code class="model-item-id">{{ m.id }}</code>
                                    </div>
                                    <div class="model-item-actions">
                                        <button
                                            type="button"
                                            class="icon-btn icon-btn--compact"
                                            :disabled="isSavingModels"
                                            @click="startEditModel(idx, m)"
                                            title="Modify model"
                                        >
                                            <span class="material-symbols-outlined" style="font-size: 16px;">edit</span>
                                        </button>
                                        <button
                                            type="button"
                                            class="icon-btn icon-btn--compact icon-btn--danger"
                                            :disabled="isSavingModels || geminiModels.length <= 1"
                                            @click="handleRemoveModel(idx)"
                                            :title="geminiModels.length <= 1 ? 'At least one Gemini model is required' : 'Remove model'"
                                        >
                                            <span class="material-symbols-outlined" style="font-size: 16px;">delete</span>
                                        </button>
                                    </div>
                                </template>
                            </div>
                        </div>

                        <div class="model-add-row">
                            <input
                                class="settings-input settings-input--compact"
                                type="text"
                                v-model="newModel.id"
                                placeholder="Model ID (e.g. gemini-3.0-flash)"
                                @keyup.enter="handleAddModel"
                            />
                            <input
                                class="settings-input settings-input--compact"
                                type="text"
                                v-model="newModel.name"
                                placeholder="Display Name (optional)"
                                @keyup.enter="handleAddModel"
                            />
                            <button
                                type="button"
                                class="btn-secondary btn-compact"
                                :disabled="isSavingModels || !newModel.id.trim()"
                                @click="handleAddModel"
                            >
                                <span class="material-symbols-outlined" style="font-size: 16px;">add</span>
                                <span>Add</span>
                            </button>
                        </div>
                    </div>
                </div>

                <!-- Local Server URL (when in Local Mode) -->
                <div class="settings-field" v-if="form.mode === 'local'">
                    <label class="settings-label" for="antigravity-local-url-input">
                        <span>Local OpenAI-Compatible Base URL</span>
                    </label>
                    <input
                        id="antigravity-local-url-input"
                        class="settings-input"
                        type="text"
                        v-model="form.localUrl"
                        :disabled="isGuest"
                        placeholder="http://localhost:11434/v1"
                    />
                    <span class="settings-hint">
                        Passed to <code>LocalOpenAIAgentConfig(base_url=...)</code> in the Antigravity SDK.
                    </span>
                </div>

                <div class="settings-actions">
                    <div style="display: flex; gap: 10px; flex-wrap: wrap;">
                        <button
                            type="button"
                            class="btn-secondary"
                            :disabled="isTesting || isGuest"
                            @click="handleTestConnection"
                        >
                            <span class="material-symbols-outlined" style="font-size: 18px;">bolt</span>
                            <span>{{ isTesting ? 'Testing...' : 'Test SDK Connection' }}</span>
                        </button>
                        <button
                            type="button"
                            class="btn-secondary"
                            @click="goToWorkflows"
                        >
                            <span class="material-symbols-outlined" style="font-size: 18px;">chat</span>
                            <span>Open Workflow AI Chat</span>
                        </button>
                    </div>

                    <button
                        type="button"
                        class="btn-primary"
                        :disabled="isSaving || isGuest"
                        @click="handleSaveSettings"
                    >
                        <span class="material-symbols-outlined" style="font-size: 18px;">save</span>
                        <span>{{ isSaving ? 'Saving...' : 'Save Antigravity Key' }}</span>
                    </button>
                </div>
            </div>

            <!-- Right Capabilities & SDK Status Card -->
            <div class="settings-card">
                <div class="card-section-header">
                    <div class="card-section-icon" style="background: linear-gradient(135deg, #0ea5e9, #6366f1);">
                        <span class="material-symbols-outlined">terminal</span>
                    </div>
                    <div>
                        <h2 class="card-section-title">How It Works</h2>
                        <p class="card-section-caption">Antigravity SDK Integration Overview</p>
                    </div>
                </div>

                <div class="info-list">
                    <div class="info-item">
                        <div class="info-item-title">
                            <span class="material-symbols-outlined" style="font-size: 17px; color: #60a5fa;">add_circle</span>
                            <span>1. Define Process &rarr; Create Workflow</span>
                        </div>
                        <div class="info-item-body">
                            Open the chat bubble on the <strong>Workflows</strong> page and describe your business process in plain English. Antigravity creates the full DAG with triggers, conditions, connectors, and edges.
                        </div>
                    </div>

                    <div class="info-item">
                        <div class="info-item-title">
                            <span class="material-symbols-outlined" style="font-size: 17px; color: #f472b6;">build_circle</span>
                            <span>2. Diagnose &amp; Fix Workflow Issues</span>
                        </div>
                        <div class="info-item-body">
                            While viewing any workflow on the canvas, ask the chat bubble to fix an issue. Antigravity inspects all nodes, edges, and failed replay logs and automatically repairs the workflow.
                        </div>
                    </div>

                    <div class="info-item">
                        <div class="info-item-title">
                            <span class="material-symbols-outlined" style="font-size: 17px; color: #34d399;">check_circle</span>
                            <span>Runtime Status</span>
                        </div>
                        <div class="info-item-body">
                            <div><strong>Engine:</strong> {{ settings.engineStatus }}</div>
                            <div><strong>Key Source:</strong> {{ settings.keySource }}</div>
                            <div v-if="settings.pythonVersion">
                                <strong>Python Host:</strong> v{{ settings.pythonVersion }}
                                ({{ settings.sdkInstalled ? 'google-antigravity wheel active' : 'Direct SDK bridge active' }})
                            </div>
                        </div>
                    </div>
                </div>

                <pre class="sdk-code-box">from google.antigravity import Agent, LocalAgentConfig

config = LocalAgentConfig(
    system_instructions="Floowsynk Workflow Architect",
    tools=[get_floowsynk_node_types, validate_workflow],
)
async with Agent(config) as agent:
    res = await agent.chat(user_process_prompt)</pre>
            </div>
        </div>

        <!-- Tab 2: RAG Configuration -->
        <div v-else-if="activeTab === 'rag'" class="settings-grid">
            <!-- Left Main RAG Configuration Card -->
            <div class="settings-card">
                <div class="card-section-header">
                    <div class="card-section-icon" style="background: linear-gradient(135deg, #4f46e5, #0ea5e9);">
                        <span class="material-symbols-outlined">database</span>
                    </div>
                    <div>
                        <h2 class="card-section-title">RAG Connection Configuration</h2>
                        <p class="card-section-caption">
                            Centralized Ollama host, embedding model, chat model, and LLM RAG evaluator defaults
                        </p>
                    </div>
                </div>

                <!-- Provider Badge -->
                <div class="settings-field">
                    <label class="settings-label">
                        <span>Knowledge Connection Provider</span>
                    </label>
                    <div class="rag-provider-pill">
                        <span class="material-symbols-outlined" style="font-size: 18px; color: #4f46e5;">bolt</span>
                        <span>Ollama (Local / Self-hosted)</span>
                        <span class="rag-provider-tag">Default</span>
                    </div>
                    <span class="settings-hint">
                        Vector embeddings and local retrieval run on Ollama; RAG Connections created on the Knowledge Base page inherit these settings automatically.
                    </span>
                </div>

                <!-- Ollama Base URL + Model Scanner -->
                <div class="settings-field">
                    <label class="settings-label" for="rag-ollama-url-input">
                        <span>Ollama Base URL</span>
                        <button
                            v-if="!isGuest"
                            type="button"
                            class="manage-models-toggle"
                            :disabled="ragModelsLoading"
                            @click="loadInstalledRagModels(false)"
                        >
                            <span class="material-symbols-outlined" style="font-size: 15px;">
                                {{ ragModelsLoading ? 'sync' : 'refresh' }}
                            </span>
                            <span>{{ ragModelsLoading ? 'Scanning...' : 'Scan Local Models' }}</span>
                        </button>
                    </label>
                    <input
                        id="rag-ollama-url-input"
                        class="settings-input"
                        type="text"
                        v-model="ragForm.ollamaBaseUrl"
                        :disabled="isGuest"
                        placeholder="http://localhost:11434"
                        @blur="onRagUrlBlur"
                    />
                    <span class="settings-hint">
                        Default: <code>http://localhost:11434</code> (or <code>http://host.docker.internal:11434</code> for Docker deployments).
                    </span>
                </div>

                <!-- Model Detection Status Banner -->
                <div v-if="ragModelsLoading" class="rag-models-banner rag-models-banner--loading">
                    <span class="material-symbols-outlined" style="font-size: 16px;">sync</span>
                    <span>Querying locally installed Ollama models...</span>
                </div>
                <div v-else-if="ragInstalledModels.length > 0" class="rag-models-banner rag-models-banner--success">
                    <span class="material-symbols-outlined" style="font-size: 16px;">check_circle</span>
                    <span>
                        Found <strong>{{ ragInstalledModels.length }}</strong> local models
                        <span v-if="ragEmbeddingCount > 0">({{ ragEmbeddingCount }} embedding, {{ ragChatCount }} chat)</span>
                    </span>
                </div>
                <div v-else-if="ragModelsSearched" class="rag-models-banner rag-models-banner--warning">
                    <span class="material-symbols-outlined" style="font-size: 16px;">warning</span>
                    <span>Could not query local models from {{ ragForm.ollamaBaseUrl || 'Ollama' }}. Custom model inputs enabled.</span>
                </div>

                <!-- Embedding Model -->
                <div class="settings-field">
                    <label class="settings-label" for="rag-embedding-model-input">
                        <span>Embedding Model</span>
                        <button
                            v-if="ragInstalledModels.length > 0 && !isGuest"
                            type="button"
                            class="rag-mode-link"
                            @click="customEmbedMode = !customEmbedMode"
                        >
                            {{ customEmbedMode ? 'Pick from installed models' : 'Custom model name' }}
                        </button>
                    </label>
                    <select
                        v-if="!customEmbedMode && ragEmbeddingOptions.length > 0"
                        id="rag-embedding-model-input"
                        class="settings-select"
                        v-model="ragForm.embeddingModel"
                        :disabled="isGuest"
                    >
                        <option disabled value="">Select an installed embedding model...</option>
                        <option v-for="opt in ragEmbeddingOptions" :key="opt.value" :value="opt.value">
                            {{ opt.label }}
                        </option>
                    </select>
                    <input
                        v-else
                        id="rag-embedding-model-input"
                        class="settings-input"
                        type="text"
                        v-model="ragForm.embeddingModel"
                        :disabled="isGuest"
                        placeholder="e.g. nomic-embed-text"
                    />
                    <span class="settings-hint">
                        Ollama model used to generate vector embeddings for uploaded documents and queries.
                    </span>
                </div>

                <!-- Chat LLM Model -->
                <div class="settings-field">
                    <label class="settings-label" for="rag-chat-model-input">
                        <span>Local Ollama Chat Model</span>
                        <button
                            v-if="ragInstalledModels.length > 0 && !isGuest"
                            type="button"
                            class="rag-mode-link"
                            @click="customChatMode = !customChatMode"
                        >
                            {{ customChatMode ? 'Pick from installed models' : 'Custom model name' }}
                        </button>
                    </label>
                    <select
                        v-if="!customChatMode && ragChatOptions.length > 0"
                        id="rag-chat-model-input"
                        class="settings-select"
                        v-model="ragForm.chatModel"
                        :disabled="isGuest"
                    >
                        <option disabled value="">Select an installed chat model...</option>
                        <option v-for="opt in ragChatOptions" :key="opt.value" :value="opt.value">
                            {{ opt.label }}
                        </option>
                    </select>
                    <input
                        v-else
                        id="rag-chat-model-input"
                        class="settings-input"
                        type="text"
                        v-model="ragForm.chatModel"
                        :disabled="isGuest"
                        placeholder="e.g. gemma4"
                    />
                    <span class="settings-hint">
                        Used when the LLM RAG Evaluator is set to Default Ollama.
                    </span>
                </div>

                <!-- LLM RAG Evaluator / Summarizer -->
                <div class="settings-field">
                    <label class="settings-label" for="rag-evaluator-select">
                        <span>LLM RAG Evaluator / Summarizer</span>
                    </label>
                    <select
                        id="rag-evaluator-select"
                        class="settings-select"
                        v-model="ragForm.llmConnectionId"
                        :disabled="isGuest"
                    >
                        <option value="">Default Ollama (Local Chat Model)</option>
                        <option :value="SETTINGS_GEMINI_EVALUATOR_ID">
                            Gemini (Settings — {{ activeGeminiModel }})
                        </option>
                        <option v-for="c in llmConnections" :key="c.id" :value="c.id">
                            {{ formatConnectorOption(c) }}
                        </option>
                    </select>
                    <span class="settings-hint">
                        Choose which LLM evaluates retrieved RAG chunks and synthesizes the final response.
                    </span>

                    <!-- Active Gemini Evaluator Callout -->
                    <div v-if="isGeminiEvaluatorSelected" class="rag-gemini-callout">
                        <div class="rag-gemini-callout-header">
                            <div class="rag-gemini-callout-title">
                                <span class="material-symbols-outlined" style="font-size: 16px;">auto_awesome</span>
                                <span>Active Gemini Evaluator Model: <code>{{ activeGeminiModel }}</code></span>
                            </div>
                            <button
                                type="button"
                                class="rag-mode-link"
                                @click="setActiveTab('antigravity')"
                            >
                                Change Model &rarr;
                            </button>
                        </div>
                        <p class="rag-gemini-callout-desc">
                            Synced with the Gemini model selected in the <strong>Antigravity SDK</strong> tab.
                        </p>
                        <p
                            v-if="ragForm.llmConnectionId === SETTINGS_GEMINI_EVALUATOR_ID && !settings.hasKey && !ragSettings.hasAntigravityKey"
                            class="rag-gemini-callout-warn"
                        >
                            Note: Configure your Antigravity / Gemini API key in the Antigravity SDK tab before running Gemini RAG evaluations.
                        </p>
                    </div>
                </div>

                <div class="settings-actions">
                    <button
                        type="button"
                        class="btn-secondary"
                        @click="goToRag"
                    >
                        <span class="material-symbols-outlined" style="font-size: 18px;">database</span>
                        <span>Open RAG Knowledge</span>
                    </button>

                    <button
                        type="button"
                        class="btn-primary"
                        :disabled="isSavingRag || isGuest"
                        @click="handleSaveRagSettings"
                    >
                        <span class="material-symbols-outlined" style="font-size: 18px;">save</span>
                        <span>{{ isSavingRag ? 'Saving...' : 'Save RAG Settings' }}</span>
                    </button>
                </div>
            </div>

            <!-- Right Card: How RAG Configuration Works -->
            <div class="settings-card">
                <div class="card-section-header">
                    <div class="card-section-icon" style="background: linear-gradient(135deg, #0ea5e9, #6366f1);">
                        <span class="material-symbols-outlined">hub</span>
                    </div>
                    <div>
                        <h2 class="card-section-title">How RAG Configuration Works</h2>
                        <p class="card-section-caption">Centralized Vector Search &amp; LLM Evaluation</p>
                    </div>
                </div>

                <div class="info-list">
                    <div class="info-item">
                        <div class="info-item-title">
                            <span class="material-symbols-outlined" style="font-size: 17px; color: #60a5fa;">tune</span>
                            <span>1. Configure Once in Settings</span>
                        </div>
                        <div class="info-item-body">
                            Your Ollama host, embedding model, chat model, and LLM evaluator are managed centrally here instead of per connection.
                        </div>
                    </div>

                    <div class="info-item">
                        <div class="info-item-title">
                            <span class="material-symbols-outlined" style="font-size: 17px; color: #a855f7;">auto_awesome</span>
                            <span>2. Gemini Model Sync</span>
                        </div>
                        <div class="info-item-body">
                            When a Gemini evaluator is selected (via Settings Gemini or a Google Gemini connector), it automatically uses <code>{{ activeGeminiModel }}</code> from the Antigravity SDK tab.
                        </div>
                    </div>

                    <div class="info-item">
                        <div class="info-item-title">
                            <span class="material-symbols-outlined" style="font-size: 17px; color: #34d399;">check_circle</span>
                            <span>Effective Configuration</span>
                        </div>
                        <div class="info-item-body">
                            <div><strong>Ollama Host:</strong> {{ ragForm.ollamaBaseUrl || 'http://localhost:11434' }}</div>
                            <div><strong>Embedding Model:</strong> {{ ragForm.embeddingModel || 'nomic-embed-text' }}</div>
                            <div><strong>Chat Model:</strong> {{ ragForm.chatModel || 'gemma4' }}</div>
                            <div><strong>LLM Evaluator:</strong> {{ ragEvaluatorSummary }}</div>
                            <div><strong>Selected Gemini Model:</strong> {{ activeGeminiModel }}</div>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import {
    fetchAntigravitySettings,
    saveAntigravitySettings,
    testAntigravityConnection,
    fetchRagSettings,
    saveRagSettings,
    AntigravitySettings,
    RagSettings,
    GeminiModel,
    DEFAULT_GEMINI_MODELS,
    SETTINGS_GEMINI_EVALUATOR_ID,
} from './Settings.api'
import { fetchInstalledOllamaModels, type OllamaModelItem } from '@/views/Rag/Rag.api'
import { getConnections } from '@/views/Connectors/Connectors.api'

const route = useRoute()
const router = useRouter()
const toast = useToast()
const isGuest = computed(() => localStorage.getItem('sessionToken') === 'guest')

const activeTab = ref<'antigravity' | 'rag'>(route.query.tab === 'rag' ? 'rag' : 'antigravity')

const showKey = ref(false)
const isSaving = ref(false)
const isTesting = ref(false)
const showModelManager = ref(false)
const isSavingModels = ref(false)

const geminiModels = ref<GeminiModel[]>([...DEFAULT_GEMINI_MODELS])
const newModel = reactive({ id: '', name: '' })
const editingIndex = ref<number | null>(null)
const editForm = reactive({ id: '', name: '' })

const settings = ref<AntigravitySettings>({
    hasKey: false,
    maskedKey: '',
    keySource: 'none',
    model: 'gemini-2.5-flash',
    mode: 'sdk',
    localUrl: 'http://localhost:11434/v1',
    geminiModels: [...DEFAULT_GEMINI_MODELS],
    sdkInstalled: false,
    pythonVersion: '',
    engineStatus: 'Loading...',
})

const form = reactive({
    apiKey: '',
    model: 'gemini-2.5-flash',
    mode: 'sdk' as 'sdk' | 'local',
    localUrl: 'http://localhost:11434/v1',
})

// RAG Configuration state
const ragSettings = ref<RagSettings>({
    ollamaBaseUrl: 'http://localhost:11434',
    embeddingModel: 'nomic-embed-text',
    chatModel: 'gemma4',
    llmConnectionId: '',
    geminiModel: 'gemini-2.5-flash',
    hasAntigravityKey: false,
})

const ragForm = reactive({
    ollamaBaseUrl: 'http://localhost:11434',
    embeddingModel: 'nomic-embed-text',
    chatModel: 'gemma4',
    llmConnectionId: '',
})

const isSavingRag = ref(false)
const ragInstalledModels = ref<OllamaModelItem[]>([])
const ragModelsLoading = ref(false)
const ragModelsSearched = ref(false)
const customEmbedMode = ref(false)
const customChatMode = ref(false)
let lastQueriedRagUrl = ''

const availableConnections = ref<any[]>([])

const llmConnections = computed(() => {
    return availableConnections.value.filter((c) =>
        ['google_gemini', 'ollama', 'openai', 'anthropic'].includes((c.connectorid || c.connectorId || '').toLowerCase())
    )
})

const activeGeminiModel = computed(() => {
    const selected = (form.model || '').trim()
    if (
        selected &&
        (selected.toLowerCase().includes('gemini') || geminiModels.value.some((m) => m.id === selected))
    ) {
        return selected
    }
    return geminiModels.value[0]?.id || ragSettings.value.geminiModel || 'gemini-2.5-flash'
})

const selectedConnector = computed(() => {
    const id = ragForm.llmConnectionId
    if (!id || id === SETTINGS_GEMINI_EVALUATOR_ID) return null
    return availableConnections.value.find((c) => c.id === id) || null
})

const isGeminiEvaluatorSelected = computed(() => {
    if (ragForm.llmConnectionId === SETTINGS_GEMINI_EVALUATOR_ID) return true
    const conn = selectedConnector.value
    if (!conn) return false
    return (conn.connectorid || conn.connectorId || '').toLowerCase() === 'google_gemini'
})

const ragEvaluatorSummary = computed(() => {
    const id = ragForm.llmConnectionId
    if (!id) {
        return `Ollama (${ragForm.chatModel || 'gemma4'})`
    }
    if (id === SETTINGS_GEMINI_EVALUATOR_ID) {
        return `Gemini (${activeGeminiModel.value})`
    }
    const conn = selectedConnector.value
    if (conn) {
        const typeId = (conn.connectorid || conn.connectorId || '').toLowerCase()
        if (typeId === 'google_gemini') {
            return `${conn.name} (${activeGeminiModel.value})`
        }
        return `${conn.name} (${conn.connectorid || conn.connectorId})`
    }
    return id
})

const formatConnectorOption = (conn: any) => {
    const typeId = (conn.connectorid || conn.connectorId || '').toLowerCase()
    if (typeId === 'google_gemini') {
        return `${conn.name} (google_gemini — uses ${activeGeminiModel.value})`
    }
    return `${conn.name} (${conn.connectorid || conn.connectorId})`
}

const ragEmbeddingCount = computed(() => ragInstalledModels.value.filter((m) => m.isEmbedding).length)
const ragChatCount = computed(() => ragInstalledModels.value.filter((m) => m.isChat).length)

const formatModelSize = (bytes?: number) => {
    if (!bytes) return ''
    const gb = bytes / (1024 * 1024 * 1024)
    if (gb >= 1) return ` (${gb.toFixed(1)} GB)`
    const mb = bytes / (1024 * 1024)
    return ` (${mb.toFixed(0)} MB)`
}

const ragEmbeddingOptions = computed(() => {
    if (ragInstalledModels.value.length === 0) return []
    const embedModels = ragInstalledModels.value.filter((m) => m.isEmbedding)
    const otherModels = ragInstalledModels.value.filter((m) => !m.isEmbedding)
    const items = [
        ...embedModels.map((m) => ({
            label: `${m.name} [Embedding]${formatModelSize(m.size)}`,
            value: m.name,
        })),
        ...otherModels.map((m) => ({
            label: `${m.name}${formatModelSize(m.size)}`,
            value: m.name,
        })),
    ]
    if (ragForm.embeddingModel && !items.some((i) => i.value === ragForm.embeddingModel)) {
        items.unshift({
            label: `${ragForm.embeddingModel} (Current)`,
            value: ragForm.embeddingModel,
        })
    }
    return items
})

const ragChatOptions = computed(() => {
    if (ragInstalledModels.value.length === 0) return []
    const chatModels = ragInstalledModels.value.filter((m) => m.isChat)
    const otherModels = ragInstalledModels.value.filter((m) => !m.isChat)
    const items = [
        ...chatModels.map((m) => ({
            label: `${m.name}${m.parameterSize ? ` (${m.parameterSize})` : ''}${formatModelSize(m.size)}`,
            value: m.name,
        })),
        ...otherModels.map((m) => ({
            label: `${m.name}${formatModelSize(m.size)}`,
            value: m.name,
        })),
    ]
    if (ragForm.chatModel && !items.some((i) => i.value === ragForm.chatModel)) {
        items.unshift({
            label: `${ragForm.chatModel} (Current)`,
            value: ragForm.chatModel,
        })
    }
    return items
})

const loadInstalledRagModels = async (autoSelect = false) => {
    ragModelsLoading.value = true
    ragModelsSearched.value = true
    try {
        const res = await fetchInstalledOllamaModels(ragForm.ollamaBaseUrl)
        ragInstalledModels.value = res.models
        lastQueriedRagUrl = ragForm.ollamaBaseUrl.trim()

        if (res.models.length > 0) {
            if (autoSelect || !ragForm.embeddingModel || !ragForm.chatModel) {
                const bestEmbed = res.models.find((m) => m.isEmbedding) || res.models[0]
                if (bestEmbed && (autoSelect || !ragForm.embeddingModel)) {
                    ragForm.embeddingModel = bestEmbed.name
                }
                const bestChat = res.models.find((m) => m.isChat) || res.models[0]
                if (bestChat && (autoSelect || !ragForm.chatModel)) {
                    ragForm.chatModel = bestChat.name
                }
            }
            customEmbedMode.value = false
            customChatMode.value = false
        } else {
            customEmbedMode.value = true
            customChatMode.value = true
        }
    } catch (err) {
        console.warn('Error fetching installed Ollama models in Settings:', err)
        customEmbedMode.value = true
        customChatMode.value = true
    } finally {
        ragModelsLoading.value = false
    }
}

const onRagUrlBlur = () => {
    const url = ragForm.ollamaBaseUrl.trim()
    if (url && url !== lastQueriedRagUrl) {
        loadInstalledRagModels(false)
    }
}

const setActiveTab = (tab: 'antigravity' | 'rag') => {
    activeTab.value = tab
    if (route.query.tab !== tab) {
        router.replace({ query: { ...route.query, tab } })
    }
    if (tab === 'rag' && !ragModelsSearched.value) {
        loadInstalledRagModels(false)
    }
}

watch(
    () => route.query.tab,
    (tabQuery) => {
        const nextTab = tabQuery === 'rag' ? 'rag' : 'antigravity'
        if (activeTab.value !== nextTab) {
            activeTab.value = nextTab
            if (nextTab === 'rag' && !ragModelsSearched.value) {
                loadInstalledRagModels(false)
            }
        }
    }
)

const loadSettings = async () => {
    const data = await fetchAntigravitySettings()
    settings.value = data
    if (data.geminiModels && data.geminiModels.length > 0) {
        geminiModels.value = data.geminiModels.map((m) => ({ ...m }))
    }
    form.model = data.model || geminiModels.value[0]?.id || 'gemini-2.5-flash'
    form.mode = data.mode || 'sdk'
    form.localUrl = data.localUrl || 'http://localhost:11434/v1'
}

const loadRagConfig = async () => {
    const [ragData, conns] = await Promise.all([
        fetchRagSettings(),
        getConnections().then((res) => res.toObject().connectionsList || []).catch(() => []),
    ])
    ragSettings.value = ragData
    ragForm.ollamaBaseUrl = ragData.ollamaBaseUrl || 'http://localhost:11434'
    ragForm.embeddingModel = ragData.embeddingModel || 'nomic-embed-text'
    ragForm.chatModel = ragData.chatModel || 'gemma4'
    ragForm.llmConnectionId = ragData.llmConnectionId || ''
    availableConnections.value = conns
}

const handleSaveRagSettings = async () => {
    if (isGuest.value) return
    isSavingRag.value = true
    try {
        const updated = await saveRagSettings({
            ollamaBaseUrl: ragForm.ollamaBaseUrl.trim() || 'http://localhost:11434',
            embeddingModel: ragForm.embeddingModel.trim() || 'nomic-embed-text',
            chatModel: ragForm.chatModel.trim() || 'gemma4',
            llmConnectionId: ragForm.llmConnectionId,
        })
        ragSettings.value = updated
        ragForm.ollamaBaseUrl = updated.ollamaBaseUrl
        ragForm.embeddingModel = updated.embeddingModel
        ragForm.chatModel = updated.chatModel
        ragForm.llmConnectionId = updated.llmConnectionId || ''
        toast.add({
            severity: 'success',
            summary: 'RAG Settings Saved',
            detail: `Saved Ollama host (${updated.ollamaBaseUrl}) and evaluator (${ragEvaluatorSummary.value}).`,
            life: 3500,
        })
    } catch (err: any) {
        toast.add({
            severity: 'error',
            summary: 'Save Failed',
            detail: err.message || 'Could not save RAG settings',
            life: 4500,
        })
    } finally {
        isSavingRag.value = false
    }
}

const persistGeminiModels = async (updatedList: GeminiModel[], summary: string, detail: string) => {
    if (isGuest.value) return
    isSavingModels.value = true
    try {
        // Ensure form.model stays valid if it was a Gemini model that got renamed/removed
        const localIds = new Set(['gemma4:26b', 'gemma4', 'llama3.1', 'qwen2.5-coder'])
        let nextSelectedModel = form.model
        if (!localIds.has(nextSelectedModel) && !updatedList.some((m) => m.id === nextSelectedModel)) {
            nextSelectedModel = updatedList[0]?.id || 'gemini-2.5-flash'
            form.model = nextSelectedModel
        }

        const updated = await saveAntigravitySettings({
            geminiModels: updatedList,
            model: nextSelectedModel,
        })
        settings.value = updated
        if (updated.geminiModels && updated.geminiModels.length > 0) {
            geminiModels.value = updated.geminiModels.map((m) => ({ ...m }))
        }
        ragSettings.value = await fetchRagSettings()
        toast.add({
            severity: 'success',
            summary,
            detail,
            life: 3000,
        })
    } catch (err: any) {
        toast.add({
            severity: 'error',
            summary: 'Update Failed',
            detail: err.message || 'Could not update Gemini models',
            life: 4000,
        })
    } finally {
        isSavingModels.value = false
    }
}

const handleAddModel = async () => {
    const id = newModel.id.trim()
    if (!id) return
    if (geminiModels.value.some((m) => m.id.toLowerCase() === id.toLowerCase())) {
        toast.add({
            severity: 'warn',
            summary: 'Duplicate Model',
            detail: `Model "${id}" already exists in the list.`,
            life: 3000,
        })
        return
    }
    const name = newModel.name.trim() || id
    const updatedList = [...geminiModels.value, { id, name }]
    newModel.id = ''
    newModel.name = ''
    await persistGeminiModels(updatedList, 'Model Added', `Added "${name}" (${id}).`)
}

const startEditModel = (idx: number, m: GeminiModel) => {
    editingIndex.value = idx
    editForm.id = m.id
    editForm.name = m.name
}

const cancelEditModel = () => {
    editingIndex.value = null
    editForm.id = ''
    editForm.name = ''
}

const saveEditModel = async (idx: number) => {
    const id = editForm.id.trim()
    const name = editForm.name.trim() || id
    if (!id) {
        toast.add({
            severity: 'warn',
            summary: 'Invalid Model ID',
            detail: 'Model ID cannot be empty.',
            life: 3000,
        })
        return
    }
    const duplicate = geminiModels.value.some((m, i) => i !== idx && m.id.toLowerCase() === id.toLowerCase())
    if (duplicate) {
        toast.add({
            severity: 'warn',
            summary: 'Duplicate Model',
            detail: `Another model already uses ID "${id}".`,
            life: 3000,
        })
        return
    }
    const previousId = geminiModels.value[idx]?.id
    const updatedList = geminiModels.value.map((m, i) => (i === idx ? { id, name } : m))
    if (form.model === previousId) {
        form.model = id
    }
    editingIndex.value = null
    await persistGeminiModels(updatedList, 'Model Updated', `Updated "${name}" (${id}).`)
}

const handleRemoveModel = async (idx: number) => {
    if (geminiModels.value.length <= 1) return
    const target = geminiModels.value[idx]
    const updatedList = geminiModels.value.filter((_, i) => i !== idx)
    if (editingIndex.value === idx) {
        cancelEditModel()
    }
    await persistGeminiModels(updatedList, 'Model Removed', `Removed "${target.name}".`)
}

const handleResetModels = async () => {
    cancelEditModel()
    const defaults = DEFAULT_GEMINI_MODELS.map((m) => ({ ...m }))
    await persistGeminiModels(defaults, 'Models Reset', 'Restored default Gemini models.')
}

const handleSaveSettings = async () => {
    if (isGuest.value) return
    isSaving.value = true
    try {
        const updated = await saveAntigravitySettings({
            apiKey: form.apiKey.trim() || undefined,
            model: form.model,
            mode: form.mode,
            localUrl: form.localUrl,
        })
        settings.value = updated
        form.apiKey = ''
        ragSettings.value = await fetchRagSettings()
        toast.add({
            severity: 'success',
            summary: 'Antigravity Settings Saved',
            detail: updated.hasKey
                ? `API key (${updated.maskedKey}) and model (${updated.model}) saved.`
                : `Configuration saved (${updated.mode} mode).`,
            life: 3500,
        })
    } catch (err: any) {
        toast.add({
            severity: 'error',
            summary: 'Save Failed',
            detail: err.message || 'Could not save Antigravity settings',
            life: 4500,
        })
    } finally {
        isSaving.value = false
    }
}

const handleClearKey = async () => {
    if (isGuest.value) return
    isSaving.value = true
    try {
        const updated = await saveAntigravitySettings({
            clearKey: true,
            model: form.model,
            mode: form.mode,
            localUrl: form.localUrl,
        })
        settings.value = updated
        form.apiKey = ''
        ragSettings.value = await fetchRagSettings()
        toast.add({
            severity: 'info',
            summary: 'API Key Cleared',
            detail: 'Stored Antigravity SDK key has been removed.',
            life: 3000,
        })
    } catch (err: any) {
        toast.add({
            severity: 'error',
            summary: 'Error',
            detail: err.message || 'Failed to clear API key',
            life: 4000,
        })
    } finally {
        isSaving.value = false
    }
}

const handleTestConnection = async () => {
    isTesting.value = true
    try {
        const res = await testAntigravityConnection({
            apiKey: form.apiKey.trim() || undefined,
            model: form.model,
            mode: form.mode,
            localUrl: form.localUrl,
        })
        toast.add({
            severity: 'success',
            summary: 'Antigravity SDK Ready',
            detail: res.message,
            life: 4000,
        })
    } catch (err: any) {
        toast.add({
            severity: 'warn',
            summary: 'Verification Notice',
            detail: err.message || 'Please enter a valid Antigravity SDK key first.',
            life: 4500,
        })
    } finally {
        isTesting.value = false
    }
}

const goToWorkflows = () => {
    router.push('/workflow')
}

const goToRag = () => {
    router.push('/rag')
}

onMounted(async () => {
    await Promise.all([loadSettings(), loadRagConfig()])
    if (activeTab.value === 'rag') {
        loadInstalledRagModels(false)
    }
})
</script>

<style scoped src="./Settings.styles.css"></style>
