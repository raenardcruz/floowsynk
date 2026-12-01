<template>
    <template v-if="nodeDef">
        <!-- Column -->
        <div v-if="componentType === 'Column'" class="a2ui-column">
            <A2UINodeRenderer
                v-for="childId in explicitChildren"
                :key="childId"
                :nodeId="childId"
                :componentMap="componentMap"
                :dataModel="dataModel"
                :disabledActions="disabledActions"
                @action="(name, ctx) => $emit('action', name, ctx)"
            />
        </div>

        <!-- Row -->
        <div
            v-else-if="componentType === 'Row'"
            class="a2ui-row"
            :class="{
                'a2ui-row--between': componentProps.justify === 'between',
                'a2ui-row--end': componentProps.justify === 'end',
                'a2ui-row--center': componentProps.align === 'center',
                'a2ui-row--wrap': componentProps.wrap,
            }"
        >
            <A2UINodeRenderer
                v-for="childId in explicitChildren"
                :key="childId"
                :nodeId="childId"
                :componentMap="componentMap"
                :dataModel="dataModel"
                :disabledActions="disabledActions"
                @action="(name, ctx) => $emit('action', name, ctx)"
            />
        </div>

        <!-- Card -->
        <div
            v-else-if="componentType === 'Card'"
            class="a2ui-card"
            :class="`a2ui-card--${componentProps.variant || 'default'}`"
        >
            <A2UINodeRenderer
                v-if="componentProps.child"
                :nodeId="componentProps.child"
                :componentMap="componentMap"
                :dataModel="dataModel"
                :disabledActions="disabledActions"
                @action="(name, ctx) => $emit('action', name, ctx)"
            />
            <A2UINodeRenderer
                v-for="childId in explicitChildren"
                :key="childId"
                :nodeId="childId"
                :componentMap="componentMap"
                :dataModel="dataModel"
                :disabledActions="disabledActions"
                @action="(name, ctx) => $emit('action', name, ctx)"
            />
        </div>

        <!-- Text -->
        <div
            v-else-if="componentType === 'Text'"
            class="a2ui-text"
            :class="`a2ui-text--${componentProps.usageHint || 'body'}`"
            v-html="formattedTextHtml"
        ></div>

        <!-- Icon -->
        <span
            v-else-if="componentType === 'Icon'"
            class="material-symbols-outlined a2ui-icon"
            :class="{ 'a2ui-icon--spin': Boolean(componentProps.spin) }"
        >
            {{ resolveBoundValue(componentProps.name) || 'auto_awesome' }}
        </span>

        <!-- Badge -->
        <span
            v-else-if="componentType === 'Badge'"
            class="a2ui-badge"
            :class="`a2ui-badge--${componentProps.variant || 'neutral'}`"
        >
            {{ resolveBoundValue(componentProps.label) }}
        </span>

        <!-- Divider -->
        <hr v-else-if="componentType === 'Divider'" class="a2ui-divider" />

        <!-- List -->
        <ul
            v-else-if="componentType === 'List'"
            class="a2ui-list"
            :class="`a2ui-list--${componentProps.variant || 'bullet'}`"
        >
            <li
                v-for="(item, idx) in resolvedListItems"
                :key="idx"
                class="a2ui-list-item"
            >
                <span
                    v-if="componentProps.variant === 'check'"
                    class="material-symbols-outlined a2ui-list-bullet a2ui-list-bullet--check"
                >
                    check_circle
                </span>
                <span
                    v-else-if="componentProps.variant === 'issue'"
                    class="material-symbols-outlined a2ui-list-bullet a2ui-list-bullet--issue"
                >
                    warning
                </span>
                <span v-else class="a2ui-list-dot">&bull;</span>
                <span class="a2ui-list-text" v-html="formatSafeInline(String(item))"></span>
            </li>
        </ul>

        <!-- ProgressList -->
        <div v-else-if="componentType === 'ProgressList'" class="a2ui-progress-list">
            <div
                v-for="(step, idx) in resolvedProgressSteps"
                :key="step.stage || idx"
                class="a2ui-progress-step"
                :class="`a2ui-progress-step--${step.status || 'pending'}`"
            >
                <span
                    class="material-symbols-outlined a2ui-progress-icon"
                    :class="{ 'a2ui-icon--spin': step.status === 'running' }"
                >
                    {{
                        step.status === 'done'
                            ? 'check_circle'
                            : step.status === 'running'
                              ? 'sync'
                              : step.status === 'error'
                                ? 'error'
                                : 'radio_button_unchecked'
                    }}
                </span>
                <span class="a2ui-progress-label">{{ step.label }}</span>
            </div>
        </div>

        <!-- Button -->
        <button
            v-else-if="componentType === 'Button'"
            type="button"
            class="a2ui-btn"
            :class="`a2ui-btn--${componentProps.variant || 'primary'}`"
            :disabled="disabledActions"
            @click="onButtonClick"
        >
            <A2UINodeRenderer
                v-if="componentProps.child"
                :nodeId="componentProps.child"
                :componentMap="componentMap"
                :dataModel="dataModel"
                :disabledActions="disabledActions"
                @action="(name, ctx) => $emit('action', name, ctx)"
            />
        </button>
    </template>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { A2UIComponent, AntigravityProgressStep } from './a2ui.types'

defineOptions({
    name: 'A2UINodeRenderer',
})

const props = defineProps<{
    nodeId: string
    componentMap: Record<string, A2UIComponent>
    dataModel: Record<string, any>
    disabledActions?: boolean
}>()

const emit = defineEmits<{
    (e: 'action', name: string, context: Record<string, any>): void
}>()

const nodeDef = computed(() => props.componentMap[props.nodeId])

const componentType = computed(() => {
    const comp = nodeDef.value?.component
    if (!comp || typeof comp !== 'object') return ''
    const keys = Object.keys(comp)
    return keys.length > 0 ? keys[0] : ''
})

const componentProps = computed<Record<string, any>>(() => {
    const comp = nodeDef.value?.component
    const t = componentType.value
    if (!comp || !t) return {}
    return comp[t] || {}
})

const explicitChildren = computed<string[]>(() => {
    const list = componentProps.value?.children?.explicitList
    return Array.isArray(list) ? list : []
})

const resolveJsonPointer = (pointer: string): any => {
    if (!pointer) return undefined
    const clean = pointer.startsWith('/') ? pointer.slice(1) : pointer
    if (!clean) return props.dataModel
    const segments = clean.split('/').map(s => s.replace(/~1/g, '/').replace(/~0/g, '~'))
    let curr: any = props.dataModel
    for (const seg of segments) {
        if (curr == null || typeof curr !== 'object') return undefined
        curr = curr[seg]
    }
    return curr
}

const resolveBoundValue = (val: any): any => {
    if (val == null) return ''
    if (typeof val !== 'object') return val
    if (val.literalString !== undefined) return val.literalString
    if (val.literalNumber !== undefined) return val.literalNumber
    if (val.literalBoolean !== undefined) return val.literalBoolean
    const ptr = val.path ?? val['@path']
    if (typeof ptr === 'string') {
        const resolved = resolveJsonPointer(ptr)
        return resolved !== undefined ? resolved : ''
    }
    return ''
}

const escapeHtml = (input: string): string => {
    return input
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;')
}

const formatSafeInline = (raw: string): string => {
    const escaped = escapeHtml(raw)
    return escaped
        .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
        .replace(/`([^`]+)`/g, '<code class="a2ui-inline-code">$1</code>')
        .replace(/\n/g, '<br />')
}

const formattedTextHtml = computed(() => {
    const resolved = resolveBoundValue(componentProps.value.text)
    const str = resolved == null ? '' : String(resolved)
    if (componentProps.value.usageHint === 'code') {
        return escapeHtml(str)
    }
    return formatSafeInline(str)
})

const resolvedListItems = computed<any[]>(() => {
    const raw = resolveBoundValue(componentProps.value.items)
    return Array.isArray(raw) ? raw : []
})

const resolvedProgressSteps = computed<AntigravityProgressStep[]>(() => {
    const raw = resolveBoundValue(componentProps.value.steps)
    return Array.isArray(raw) ? raw : []
})

const onButtonClick = () => {
    if (props.disabledActions) return
    const act = componentProps.value?.action
    if (!act || !act.name) return
    const resolvedCtx: Record<string, any> = {}
    if (Array.isArray(act.context)) {
        for (const entry of act.context) {
            if (entry && entry.key) {
                resolvedCtx[entry.key] = resolveBoundValue(entry.value)
            }
        }
    }
    emit('action', act.name, resolvedCtx)
}
</script>
