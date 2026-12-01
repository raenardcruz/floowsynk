import { ref, computed, effectScope } from 'vue'
import { useTab } from '@/views/Workflow/Workflow.hooks'
import { DenormalizeVueFlowObject } from '@/components/Composable/protoTransformers'
import { ReplayData, NodeStatus } from 'proto/workflow/workflow_pb'
import { useMouse, useManualRefHistory } from '@vueuse/core'
import type { Node, Edge } from '@vue-flow/core'
import { getCanvasElementId } from '@/views/Workflow/Nodes/FloowsynkNode.hooks'

// Global Refs
const isDragOver = ref(false)
const clipBoard = ref({
    nodes: [] as any[],
    edges: [] as any[],
})
const tabStores: Record<string, any> = {}
const { x, y, } = useMouse({ touch: false })
const hadOpenModalSidebar = ref(false)

/**
 * Maps a protobuf NodeStatus (numeric or string) to a canvas CSS status class.
 */
export const mapNodeStatusToClass = (status: NodeStatus | number | string | undefined): string => {
    switch (status) {
        case NodeStatus.RUNNING:
        case 'RUNNING':
        case 'running':
            return 'running'
        case NodeStatus.COMPLETED:
        case 'COMPLETED':
        case 'completed':
        case 'success':
            return 'success'
        case NodeStatus.FAILED:
        case 'FAILED':
        case 'failed':
        case 'error':
            return 'error'
        case NodeStatus.INFO:
        case 'INFO':
        case 'info':
            return 'info'
        default:
            return ''
    }
}

/**
 * Computes per-node status classes accumulated from replay step 0 through `stepIndex`.
 */
export const computeReplayStatusesAtStep = (
    steps: ReplayData.AsObject[],
    stepIndex: number
): Record<string, string> => {
    const statuses: Record<string, string> = {}
    if (!steps || steps.length === 0 || stepIndex < 0) {
        return statuses
    }
    const maxIndex = Math.min(stepIndex, steps.length - 1)
    for (let i = 0; i <= maxIndex; i++) {
        const step = steps[i] as any
        const nodeId = step?.nodeid || step?.nodeId
        if (!nodeId) continue
        const mapped = mapNodeStatusToClass(step?.status)
        if (mapped) {
            statuses[nodeId] = mapped
        }
    }
    return statuses
}

export const useWorkflowCanvasStore = (tabId: string) => {
    if (!tabStores[tabId]) {
        const scope = effectScope(true)
        tabStores[tabId] = scope.run(() => {
            const isRunning = ref(false)
            const nodeStatuses = ref<Record<string, string>>({})
            const replayData = ref<ReplayData.AsObject[]>([])
            const selectedReplayData = ref<number>(0)
            const replayFocusTrigger = ref<number>(0)
            const showReplayData = ref(false)
            const activeInspectorNodeId = ref<string | null>(null)
            const effectiveNodeStatuses = computed<Record<string, string>>(() =>
                showReplayData.value && replayData.value.length > 0
                    ? computeReplayStatusesAtStep(replayData.value, selectedReplayData.value)
                    : nodeStatuses.value
            )

            return {
                isRunning,
                nodeStatuses,
                effectiveNodeStatuses,
                replayData,
                selectedReplayData,
                replayFocusTrigger,
                showReplayData,
                activeInspectorNodeId,
                hadOpenModalSidebar,
            }
        })
    }

    return tabStores[tabId]
}
export const useWorkflowCanvasGlbalStore = () => {
    return {
        isDragOver,
        clipBoard,
        mouseX: x,
        mouseY: y,
    }
}
export const useWorkflowCanvasHooks = (tabId: string) => {
    const { tab } = useTab(tabId)
    const canvasId = computed(() => getCanvasElementId(tab.value.id || tabId))
    const node = computed({
        get: () => tab.value.nodesList.map((node: Object) => {
            const denormalizedNode = DenormalizeVueFlowObject(node);
            const style: Record<string, any> = { ...(denormalizedNode.style || {}) };
            if (denormalizedNode.dimensions?.width && !style.width) {
                style.width = `${denormalizedNode.dimensions.width}px`;
            }
            if (denormalizedNode.dimensions?.height && !style.height) {
                style.height = `${denormalizedNode.dimensions.height}px`;
            }
            return {
                ...denormalizedNode,
                position: denormalizedNode.position || { x: 0, y: 0 },
                style,
            } as Node<any, any, string>;
        }),
        set: (newNodes: any[]) => { 
            tab.value.nodesList = [...newNodes]
        }
    })
    const edge = computed({
        get: () => tab.value.edgesList.map((edge: Edge<any, any, string>) => DenormalizeVueFlowObject(edge)),
        set: (newEdges: any[]) => { 
            tab.value.edgesList = [...newEdges]
        }
    })
    const { commit, undo, redo, history } = useManualRefHistory(tab, { clone: true, capacity: 50 })

    return {
        tab,
        canvasId,
        node,
        edge,
        commit,
        undo,
        redo,
        history,
    }
}