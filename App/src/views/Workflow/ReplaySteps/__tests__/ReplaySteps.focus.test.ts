import { describe, it, expect, vi, beforeEach } from 'vitest'
import { ref } from 'vue'
import { NodeStatus } from 'proto/workflow/workflow_pb'
import { StepSelected } from '../ReplaySteps.helper'
import { useWorkflowCanvasStore } from '@/views/Workflow/Canvas/Workflow.Canvas.hooks'
import { useWorkflowCanvasVueFlowEvents } from '@/views/Workflow/Canvas/VueFlowEvents/Workflow.Canvas.VueFlowEvents'
import { useFloowsynkNodeWatchers } from '@/views/Workflow/Nodes/FloowsynkNode.hooks'
import { useCustomEdgeHooks } from '@/views/Workflow/Edges/CustomEdge.hooks'

const mockTab = ref({
  id: 'tab-replay-test',
  nodesList: [
    { id: 'node-1', position: { x: 100, y: 200 }, dimensions: { width: 220, height: 80 } },
    { id: 'node-2', position: { x: 500, y: 300 }, dimensions: { width: 240, height: 100 } },
  ],
  edgesList: [],
})

vi.mock('@/views/Workflow', () => ({
  useWorkflowStore: () => ({ activeTab: ref('tab-replay-test') }),
}))

vi.mock('@/views/Workflow/Workflow.hooks', () => ({
  useTab: () => ({
    tab: mockTab,
    setActiveTabToNext: vi.fn(),
    setActiveTabToPrevious: vi.fn(),
  }),
}))

vi.mock('@/views/Workflow/Sidebar/Canvas/Workflow.Sidebar.Canvas.hooks', () => ({
  useSidebarCanvasStore: () => ({ draggedNode: ref(null) }),
}))

vi.mock('@/views/Workflow/Canvas/ButtonActions/Workflow.Canvas.ButtonActions', () => ({
  useWorkflowCanvasControlButtonActions: () => ({
    saveProcess: vi.fn(),
    exitRunMode: vi.fn(),
    runProcess: vi.fn(),
    removeProcess: vi.fn(),
    resetTransform: vi.fn(),
  }),
}))

vi.mock('@/views/Workflow/Workflow.helpers', () => ({
  closeTabById: vi.fn(),
}))

describe('ReplaySteps zoom & node indicator', () => {
  const tabId = 'tab-replay-test'

  beforeEach(() => {
    const store = useWorkflowCanvasStore(tabId)
    store.showReplayData.value = true
    store.selectedReplayData.value = 0
    store.replayData.value = [
      { nodeid: 'node-1', message: 'step 1', status: 1 } as any,
      { nodeId: 'node-2', message: 'step 2', status: 1 } as any,
    ]
  })

  it('centers and zooms on the target node when a step is clicked (including step 0)', async () => {
    const setCenter = vi.fn()
    const findNode = vi.fn((id: string) => {
      if (id === 'node-1') return { id: 'node-1', computedPosition: { x: 100, y: 200 }, dimensions: { width: 220, height: 80 } }
      if (id === 'node-2') return { id: 'node-2', computedPosition: { x: 500, y: 300 }, dimensions: { width: 240, height: 100 } }
      return undefined
    })

    useWorkflowCanvasVueFlowEvents({ id: tabId }, { setCenter, findNode })

    // Clicking step 0 even when selectedReplayData is already 0 should still zoom
    StepSelected(tabId, 0)
    await Promise.resolve()
    expect(setCenter).toHaveBeenCalledWith(210, 240, { zoom: 1, duration: 300 })

    // Clicking step 1 with camelCase nodeId should zoom to node-2 center
    StepSelected(tabId, 1)
    await Promise.resolve()
    expect(setCenter).toHaveBeenCalledWith(620, 350, { zoom: 1, duration: 300 })
  })

  it('marks only the currently viewed replay step node as selected with step number', () => {
    const showSidebar = ref(false)
    const node1Watchers = useFloowsynkNodeWatchers(tabId, { id: 'node-1', selected: false, dragging: false } as any, showSidebar)
    const node2Watchers = useFloowsynkNodeWatchers(tabId, { id: 'node-2', selected: false, dragging: false } as any, showSidebar)

    expect(node1Watchers.isReplayNodeSelected.value).toBe(true)
    expect(node1Watchers.selectedReplayStepNumber.value).toBe(1)
    expect(node2Watchers.isReplayNodeSelected.value).toBe(false)

    StepSelected(tabId, 1)
    expect(node1Watchers.isReplayNodeSelected.value).toBe(false)
    expect(node2Watchers.isReplayNodeSelected.value).toBe(true)
    expect(node2Watchers.selectedReplayStepNumber.value).toBe(2)

    const store = useWorkflowCanvasStore(tabId)
    store.showReplayData.value = false
    expect(node2Watchers.isReplayNodeSelected.value).toBe(false)
  })

  it('shows time-machine node statuses up to the selected replay step and rewinds cleanly', () => {
    const store = useWorkflowCanvasStore(tabId)
    store.isRunning.value = true
    store.showReplayData.value = true
    store.nodeStatuses.value = { 'node-1': 'success', 'node-2': 'error', 'node-3': 'error' }
    store.replayData.value = [
      { nodeid: 'node-1', message: 'step 1 ok', status: NodeStatus.COMPLETED } as any,
      { nodeid: 'node-2', message: 'step 2 info', status: NodeStatus.INFO } as any,
      { nodeid: 'node-1', message: 'step 3 loop fail', status: NodeStatus.FAILED } as any,
      { nodeid: 'node-3', message: 'step 4 failed', status: NodeStatus.FAILED } as any,
    ]
    store.selectedReplayData.value = 0

    const showSidebar = ref(false)
    const node1 = useFloowsynkNodeWatchers(tabId, { id: 'node-1', selected: false, dragging: false } as any, showSidebar)
    const node2 = useFloowsynkNodeWatchers(tabId, { id: 'node-2', selected: false, dragging: false } as any, showSidebar)
    const node3 = useFloowsynkNodeWatchers(tabId, { id: 'node-3', selected: false, dragging: false } as any, showSidebar)

    // Step 0: only node-1 has executed (success); future nodes are unhighlighted
    expect(node1.nodestatus.value).toBe('success')
    expect(node2.nodestatus.value).toBe('')
    expect(node3.nodestatus.value).toBe('')

    // Step 1: node-2 is now info
    StepSelected(tabId, 1)
    expect(node1.nodestatus.value).toBe('success')
    expect(node2.nodestatus.value).toBe('info')
    expect(node3.nodestatus.value).toBe('')

    // Step 2: node-1 re-executed and failed; node-3 still unexecuted
    StepSelected(tabId, 2)
    expect(node1.nodestatus.value).toBe('error')
    expect(node2.nodestatus.value).toBe('info')
    expect(node3.nodestatus.value).toBe('')

    // Step 3: node-3 failed
    StepSelected(tabId, 3)
    expect(node1.nodestatus.value).toBe('error')
    expect(node2.nodestatus.value).toBe('info')
    expect(node3.nodestatus.value).toBe('error')

    // Rewind back to step 0: node-1 returns to success, node-2 and node-3 clear
    StepSelected(tabId, 0)
    expect(node1.nodestatus.value).toBe('success')
    expect(node2.nodestatus.value).toBe('')
    expect(node3.nodestatus.value).toBe('')
  })

  it('exposes active replay step badge status metadata only for the selected node', () => {
    const store = useWorkflowCanvasStore(tabId)
    store.showReplayData.value = true
    store.replayData.value = [
      { nodeid: 'node-1', message: 'ok', status: NodeStatus.COMPLETED } as any,
      { nodeid: 'node-2', message: 'info', status: NodeStatus.INFO } as any,
      { nodeid: 'node-2', message: 'fail', status: NodeStatus.FAILED } as any,
    ]
    store.selectedReplayData.value = 0

    const showSidebar = ref(false)
    const node1 = useFloowsynkNodeWatchers(tabId, { id: 'node-1', selected: false, dragging: false } as any, showSidebar)
    const node2 = useFloowsynkNodeWatchers(tabId, { id: 'node-2', selected: false, dragging: false } as any, showSidebar)

    expect(node1.selectedReplayStepStatus.value).toBe('success')
    expect(node1.selectedReplayStepStatusLabel.value).toBe('SUCCESS')
    expect(node1.selectedReplayStepStatusIcon.value).toBe('check_circle')
    expect(node2.selectedReplayStepStatus.value).toBe('')
    expect(node2.selectedReplayStepStatusLabel.value).toBe('')
    expect(node2.selectedReplayStepStatusIcon.value).toBe('visibility')

    StepSelected(tabId, 1)
    expect(node1.selectedReplayStepStatus.value).toBe('')
    expect(node2.selectedReplayStepStatus.value).toBe('info')
    expect(node2.selectedReplayStepStatusLabel.value).toBe('INFO')
    expect(node2.selectedReplayStepStatusIcon.value).toBe('info')

    StepSelected(tabId, 2)
    expect(node2.selectedReplayStepStatus.value).toBe('error')
    expect(node2.selectedReplayStepStatusLabel.value).toBe('FAILED')
    expect(node2.selectedReplayStepStatusIcon.value).toBe('error')
  })

  it('returns empty nodestatus for start node 0', () => {
    const store = useWorkflowCanvasStore(tabId)
    store.showReplayData.value = true
    store.replayData.value = [{ nodeid: '0', message: 'start', status: NodeStatus.COMPLETED } as any]
    store.selectedReplayData.value = 0

    const node0 = useFloowsynkNodeWatchers(tabId, { id: '0', selected: false, dragging: false } as any, ref(false))
    expect(node0.nodestatus.value).toBe('')
  })

  it('falls back to live nodeStatuses when showReplayData is false', () => {
    const store = useWorkflowCanvasStore(tabId)
    store.showReplayData.value = false
    store.nodeStatuses.value = { 'node-1': 'running', 'node-2': 'success' }

    const showSidebar = ref(false)
    const node1 = useFloowsynkNodeWatchers(tabId, { id: 'node-1', selected: false, dragging: false } as any, showSidebar)
    const node2 = useFloowsynkNodeWatchers(tabId, { id: 'node-2', selected: false, dragging: false } as any, showSidebar)

    expect(node1.nodestatus.value).toBe('running')
    expect(node2.nodestatus.value).toBe('success')
  })

  it('highlights edges progressively during replay and dims them on rewind', () => {
    const store = useWorkflowCanvasStore(tabId)
    store.isRunning.value = true
    store.showReplayData.value = true
    store.replayData.value = [
      { nodeid: 'node-1', message: 'step 1', status: NodeStatus.COMPLETED } as any,
      { nodeid: 'node-2', message: 'step 2', status: NodeStatus.COMPLETED } as any,
    ]
    store.selectedReplayData.value = 0

    const baseEdgeProps = {
      sourceX: 0,
      sourceY: 0,
      targetX: 100,
      targetY: 100,
      sourcePosition: 'right',
      targetPosition: 'left',
      tabId,
    }

    const startToNode1 = useCustomEdgeHooks({ ...baseEdgeProps, id: 'e0-1', source: '0', target: 'node-1' })
    const node1ToNode2 = useCustomEdgeHooks({ ...baseEdgeProps, id: 'e1-2', source: 'node-1', target: 'node-2' })

    // At step 0: 0 -> node-1 is executed, node-1 -> node-2 is not yet executed
    expect(startToNode1.edgeStyling.value.stroke).toBe('black')
    expect(startToNode1.edgeStyling.value.strokeWidth).toBe(2)
    expect(node1ToNode2.edgeStyling.value.stroke).toBe('grey')
    expect(node1ToNode2.edgeStyling.value.strokeWidth).toBe(1)

    // At step 1: node-1 -> node-2 becomes executed
    StepSelected(tabId, 1)
    expect(node1ToNode2.edgeStyling.value.stroke).toBe('black')
    expect(node1ToNode2.edgeStyling.value.strokeWidth).toBe(2)

    // Rewind back to step 0: node-1 -> node-2 dims again
    StepSelected(tabId, 0)
    expect(node1ToNode2.edgeStyling.value.stroke).toBe('grey')
    expect(node1ToNode2.edgeStyling.value.strokeWidth).toBe(1)
  })
})
