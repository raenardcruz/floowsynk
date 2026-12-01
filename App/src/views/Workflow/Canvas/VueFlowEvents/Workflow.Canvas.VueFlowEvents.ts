import { useWorkflowCanvasHooks, useWorkflowCanvasStore, useWorkflowCanvasGlbalStore } from '../Workflow.Canvas.hooks'
import { WorkflowCanvasProps } from '../Workflow.Canvas.types'
import { useWorkflowStore } from '@/views/Workflow'
import { generateUUID } from '@/components/Composable/Utilities'
import { useWorkflowCanvasKeyboardActions } from '../KeyboardActions/Workflow.Canvas.KeyboardActions'
import { useSidebarCanvasStore } from '@/views/Workflow/Sidebar/Canvas/Workflow.Sidebar.Canvas.hooks'
import { watch } from 'vue'
import { onKeyStroke, useCloned } from '@vueuse/core'
import { useWorkflowCanvasControlButtonActions } from '../ButtonActions/Workflow.Canvas.ButtonActions'
import { closeTabById } from '@/views/Workflow/Workflow.helpers'
import { useTab } from '@/views/Workflow/Workflow.hooks'

const { draggedNode } = useSidebarCanvasStore()

export const useWorkflowCanvasVueFlowEvents = (props: WorkflowCanvasProps, vueFlowInstance: any) => {
  const { saveProcess, exitRunMode, runProcess, removeProcess, resetTransform } = useWorkflowCanvasControlButtonActions(props, vueFlowInstance)
  const { activeTab } = useWorkflowStore()
  const { commit, undo, redo } = useWorkflowCanvasHooks(props.id)
  const { tab, setActiveTabToNext, setActiveTabToPrevious } = useTab(props.id)
  const {
    selectedReplayData,
    replayFocusTrigger,
    replayData,
    isRunning,
    showReplayData,
    hadOpenModalSidebar,
  } = useWorkflowCanvasStore(props.id)
  const { isDragOver, } = useWorkflowCanvasGlbalStore()

  // Method: On Connect Edge
  const onConnectEdge = (edge: any) => {
    if (isRunning.value) return
    if (activeTab.value != tab.value.id) return
    edge.type = "custom"
    edge.animated = true
    edge.tabId = tab.value.id
    if (tab.value.edgesList) {
      const edgeExists = tab.value.edgesList.some(e => e.source === edge.source && e.target === edge.target)
      if (!edgeExists) {
        tab.value.edgesList.push(edge)
      }
    } else {
      throw new Error(`Tab edges not found for id ${tab.value.id}`)
    }
  }
  // Method: On Node Drag End
  const onDragOver = (event: DragEvent) => {
    event.preventDefault()
    isDragOver.value = true
  }
  // Method: On drag Leave
  const onDragLeave = () => {
    isDragOver.value = false
  }
  // Method: On Drop
  const onDrop = (event: any) => {
    if (isRunning.value) return
    const { screenToFlowCoordinate } = vueFlowInstance
    const newNode: any = useCloned(draggedNode).cloned
    const x = event.clientX
    const y = event.clientY
    if (isNaN(x) || isNaN(y)) {
      return
    }
    const position = screenToFlowCoordinate({ x, y })
    if (newNode) {
      newNode.value.position = position
      newNode.value.id = generateUUID()
      if (!newNode.value.id) {
        throw new Error("Failed to generate node ID")
      }
    } else {
      throw new Error("Dragged node is null")
    }
    if (tab.value.nodesList) {
      tab.value.nodesList.push(newNode.value)
      commit()
    } else {
      throw new Error("Tab nodes not found")
    }
  }

  onKeyStroke((e) => {
    if (activeTab.value != tab.value.id) return
    const {
      getSelectedNodes,
      getSelectedEdges,
      addSelectedNodes } = vueFlowInstance
    const {
      copy,
      paste
    } = useWorkflowCanvasKeyboardActions(props, vueFlowInstance)
    if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) {
      return
    }
    // Select All
    if (e.ctrlKey && e.key.toLocaleLowerCase() === 'a') {
      e.preventDefault()
      if (tab.value.nodesList) {
        addSelectedNodes(tab.value.nodesList.filter(f => f.id != "1") as any)
      } else {
        throw new Error(`Tab nodes not found for id ${tab.value.id}`)
      }
    }
    // Copy
    else if (e.ctrlKey && e.key.toLocaleLowerCase() === 'c') {
      copy(getSelectedNodes, getSelectedEdges)
    }
    // Paste
    else if (e.ctrlKey && e.key.toLocaleLowerCase() === 'v') {
      if (isRunning.value) return
      paste()
      commit()
    }
    // Undo
    else if (e.ctrlKey && e.key.toLocaleLowerCase() === 'z') {
      undo()
    }
    // Redo
    else if (e.ctrlKey && e.key.toLocaleLowerCase() === 'y') {
      redo()
    }
    // Delete
    else if (e.key === 'Delete' || e.key === 'Backspace') {
      if (isRunning.value) return
      e.preventDefault()
      if (tab.value.nodesList) {
        const nodesToDelete = getSelectedNodes.value.filter((node: any) => node.id !== '0')
        tab.value.nodesList = tab.value.nodesList.filter((node: any) => !nodesToDelete.includes(node))
      } else {
        throw new Error(`Tab nodes not found for id ${tab.value.id}`)
      }
    }
    // Save Process
    else if (e.ctrlKey && e.key.toLocaleLowerCase() === 's') {
      e.preventDefault()
      saveProcess()
    }
    // Exit Run Mode 
    else if (e.key === 'Escape') {
      if (isRunning.value) {
        exitRunMode()
        return
      } else if (hadOpenModalSidebar.value) {
        return
      } else {
        closeTabById(activeTab.value)
      }
    }
    // Run
    else if (e.ctrlKey && e.key.toLocaleLowerCase() === 'enter') {
      if (isRunning.value) return
      runProcess()
    }
    // Reset Transform
    else if (e.ctrlKey && e.key.toLocaleLowerCase() === ' ') {
      resetTransform()
    }
    // Remove Process
    else if (e.ctrlKey && e.key.toLocaleLowerCase() === 'x') {
      if (isRunning.value) return
      removeProcess()
    }
    // Previous Replay Data
    else if (e.key === 'ArrowUp') {
      if (showReplayData.value)
        if (selectedReplayData.value > 0)
          selectedReplayData.value--
    }
    // Next Replay Data
    else if (e.key === 'ArrowDown') {
      if (showReplayData.value)
        if (selectedReplayData.value < replayData.value.length - 1)
          selectedReplayData.value++
    } else if (e.key === 'ArrowLeft') {
      setTimeout(() => setActiveTabToPrevious(), 10)
    } else if (e.key === 'ArrowRight') {
      setTimeout(() => setActiveTabToNext(), 10)
    }
  }, { dedupe: true })

  const focusReplayStep = (stepIndex: number) => {
    if (!showReplayData.value) return
    if (stepIndex < 0 || stepIndex >= replayData.value.length) return

    const step = replayData.value[stepIndex] as any
    const nodeId = step?.nodeid || step?.nodeId
    if (!nodeId) return

    const graphNode = vueFlowInstance.findNode?.(nodeId)
    const fallbackNode = tab.value.nodesList?.find((n: any) => n.id === nodeId)
    const targetNode = graphNode || fallbackNode
    if (!targetNode) {
      console.warn(`Node with ID ${nodeId} not found`)
      return
    }

    const posX = graphNode?.computedPosition?.x ?? targetNode.position?.x ?? 0
    const posY = graphNode?.computedPosition?.y ?? targetNode.position?.y ?? 0
    const width = graphNode?.dimensions?.width || Number(targetNode.dimensions?.width) || 210
    const height = graphNode?.dimensions?.height || Number(targetNode.dimensions?.height) || 70

    if (typeof vueFlowInstance.setCenter === 'function') {
      const currentZoom = vueFlowInstance.getViewport?.()?.zoom ?? 1
      const targetZoom = Math.min(Math.max(currentZoom, 0.85), 1.1)
      vueFlowInstance.setCenter(posX + width / 2, posY + height / 2, {
        zoom: targetZoom,
        duration: 300,
      })
    } else if (typeof vueFlowInstance.fitView === 'function') {
      vueFlowInstance.fitView({
        nodes: [nodeId],
        padding: 1.5,
        maxZoom: 1.1,
        duration: 300,
      })
    }
  }

  watch([selectedReplayData, replayFocusTrigger], ([newValue]) => {
    focusReplayStep(newValue)
  })

  return {
    onConnectEdge,
    onDragOver,
    onDragLeave,
    onDrop,
    commit
  }
}