import { useWorkflowCanvasStore } from '@/views/Workflow/Canvas/Workflow.Canvas.hooks'

export const StepSelected = (tabId: string, index: number) => {
    const { selectedReplayData, replayFocusTrigger } = useWorkflowCanvasStore(tabId)
    selectedReplayData.value = index
    replayFocusTrigger.value++
}