import { GraphNode } from '@vue-flow/core'
import { Ref, computed, watch } from 'vue'
import { useWorkflowCanvasStore, mapNodeStatusToClass } from '@/views/Workflow/Canvas/Workflow.Canvas.hooks'

export const getCanvasElementId = (tabId: string): string => {
    const sanitized = (tabId || 'floowsynk').replace(/[^a-zA-Z0-9_-]/g, '-')
    return `canvas-${sanitized}`
}

export const useFloowsynkNodeHooks = (tabId: string) => {
    const canvasId = getCanvasElementId(tabId)

    return {
        canvasId
    }
}

export const useFloowsynkNodeWatchers = (tabId: string, node: GraphNode<any, any, string>, show: Ref<boolean>) => {
    const { effectiveNodeStatuses, selectedReplayData, replayData, showReplayData } = useWorkflowCanvasStore(tabId)
    watch(() => node.selected, (value) => {
        if (!value) {
            show.value = false
        }
    })
    
    watch(() => node.dragging, (value) => {
        if (value) {
            show.value = false
        }
    })
    const nodestatus = computed(() => {
        if (node.id === '0') {
            return ''
        }
        return effectiveNodeStatuses.value[node.id] || ''
    })
    const isReplayNodeSelected = computed(() => {
        if (!showReplayData.value) return false
        const replayNode = replayData.value[selectedReplayData.value] as any
        const replayNodeId = replayNode?.nodeid || replayNode?.nodeId || ''
        return replayNodeId !== '' && replayNodeId === node.id
    })

    const selectedReplayStepNumber = computed(() => selectedReplayData.value + 1)

    const selectedReplayStepStatus = computed(() => {
        if (!isReplayNodeSelected.value) return ''
        const replayNode = replayData.value[selectedReplayData.value] as any
        return mapNodeStatusToClass(replayNode?.status)
    })

    const selectedReplayStepStatusLabel = computed(() => {
        switch (selectedReplayStepStatus.value) {
            case 'success':
                return 'SUCCESS'
            case 'error':
                return 'FAILED'
            case 'info':
                return 'INFO'
            case 'running':
                return 'RUNNING'
            default:
                return ''
        }
    })

    const selectedReplayStepStatusIcon = computed(() => {
        switch (selectedReplayStepStatus.value) {
            case 'success':
                return 'check_circle'
            case 'error':
                return 'error'
            case 'info':
                return 'info'
            case 'running':
                return 'sync'
            default:
                return 'visibility'
        }
    })

    return {
        nodestatus,
        isReplayNodeSelected,
        selectedReplayStepNumber,
        selectedReplayStepStatus,
        selectedReplayStepStatusLabel,
        selectedReplayStepStatusIcon,
    }
}