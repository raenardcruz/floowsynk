<template>
    <div v-if="rootId && componentMap[rootId]" class="a2ui-surface">
        <A2UINodeRenderer
            :nodeId="rootId"
            :componentMap="componentMap"
            :dataModel="dataModel"
            :disabledActions="disabledActions"
            @action="(name, ctx) => $emit('action', name, ctx)"
        />
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { A2UIComponent, A2UIPayload } from './a2ui.types'
import A2UINodeRenderer from './A2UINodeRenderer.vue'

const props = defineProps<{
    payload: A2UIPayload
    disabledActions?: boolean
}>()

defineEmits<{
    (e: 'action', name: string, context: Record<string, any>): void
}>()

const surfaceState = computed(() => {
    const componentMap: Record<string, A2UIComponent> = {}
    const dataModel: Record<string, any> = {}
    let rootId = ''

    const msgs = props.payload?.messages || []
    for (const msg of msgs) {
        if (msg.surfaceUpdate?.components) {
            for (const comp of msg.surfaceUpdate.components) {
                if (comp?.id) {
                    componentMap[comp.id] = comp
                }
            }
        }
        if (msg.dataModelUpdate?.contents) {
            const path = msg.dataModelUpdate.path
            if (!path || path === '/') {
                Object.assign(dataModel, msg.dataModelUpdate.contents)
            } else {
                const clean = path.startsWith('/') ? path.slice(1) : path
                const segs = clean.split('/')
                let curr = dataModel
                for (let i = 0; i < segs.length - 1; i++) {
                    if (!curr[segs[i]] || typeof curr[segs[i]] !== 'object') {
                        curr[segs[i]] = {}
                    }
                    curr = curr[segs[i]]
                }
                curr[segs[segs.length - 1]] = msg.dataModelUpdate.contents
            }
        }
        if (msg.beginRendering?.root) {
            rootId = msg.beginRendering.root
        }
    }

    return { componentMap, dataModel, rootId }
})

const componentMap = computed(() => surfaceState.value.componentMap)
const dataModel = computed(() => surfaceState.value.dataModel)
const rootId = computed(() => surfaceState.value.rootId)
</script>
