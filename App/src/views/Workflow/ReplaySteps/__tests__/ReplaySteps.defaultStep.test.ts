import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { NodeStatus } from 'proto/workflow/workflow_pb'
import { useWorkflowCanvasStore } from '@/views/Workflow/Canvas/Workflow.Canvas.hooks'
import { useWorkflowStore } from '@/views/Workflow/Workflow.hooks'
import { useProcessListStore } from '@/views/Workflow/Process/Process.List.hooks'
import { useWorkflowCanvasControlButtonActions } from '@/views/Workflow/Canvas/ButtonActions/Workflow.Canvas.ButtonActions'
import { historyClicked } from '@/views/Workflow/Process/Process.List.helper'
import ReplaySteps from '../ReplaySteps.vue'

const { mockExecuteProcess, mockGetWorkflowHistory } = vi.hoisted(() => ({
  mockExecuteProcess: vi.fn(),
  mockGetWorkflowHistory: vi.fn(),
}))

vi.mock('@/views/Workflow/Canvas/Workflow.Canvas.api', () => ({
  createProcess: vi.fn(),
  updateProcess: vi.fn(),
  executeProcess: mockExecuteProcess,
  deleteProcess: vi.fn(),
}))

vi.mock('@/views/Workflow/Process/Process.List.api', () => ({
  getAllWorkflows: vi.fn(),
  listWorkflowRunHistory: vi.fn(),
  getWorkflowHistory: mockGetWorkflowHistory,
}))

vi.mock('@/components/Composable/UI/MonacoEditor', () => ({
  MonacoEditor: {
    name: 'MonacoEditor',
    template: '<div class="monaco-stub" />',
  },
}))

vi.mock('primevue/usetoast', () => ({
  useToast: () => ({ add: vi.fn() }),
}))

const createMockStream = () => {
  const handlers: Record<string, Array<(payload?: any) => void>> = {}
  return {
    on(event: string, cb: (payload?: any) => void) {
      handlers[event] = handlers[event] || []
      handlers[event].push(cb)
      return this
    },
    emit(event: string, payload?: any) {
      for (const cb of handlers[event] || []) {
        cb(payload)
      }
    },
  }
}

const createMockReplayResponse = (nodeid: string, status: NodeStatus, message: string) => ({
  getStatus: () => status,
  getNodeid: () => nodeid,
  getMessage: () => message,
  toObject: () => ({ nodeid, status, message, variablesMap: [] }),
})

describe('ReplaySteps default to last step on finished run', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('selects the last replay step when runProcess stream ends', async () => {
    const tabId = 'tab-run-last-step'
    const { tabs } = useWorkflowStore()
    tabs.value.push({ id: tabId, name: 'Test Flow', nodesList: [], edgesList: [] } as any)

    const stream = createMockStream()
    mockExecuteProcess.mockResolvedValue(stream)

    const { runProcess } = useWorkflowCanvasControlButtonActions({ id: tabId }, {})
    await runProcess()

    stream.emit('data', createMockReplayResponse('node-1', NodeStatus.COMPLETED, 'step 1 ok'))
    stream.emit('data', createMockReplayResponse('node-2', NodeStatus.INFO, 'step 2 info'))
    stream.emit('data', createMockReplayResponse('node-3', NodeStatus.FAILED, 'step 3 failed'))
    stream.emit('end')

    const store = useWorkflowCanvasStore(tabId)
    expect(store.showReplayData.value).toBe(true)
    expect(store.replayData.value).toHaveLength(3)
    expect(store.selectedReplayData.value).toBe(2)
    expect(store.effectiveNodeStatuses.value).toEqual({
      'node-1': 'success',
      'node-2': 'info',
      'node-3': 'error',
    })
  })

  it('defaults selectedReplayData to 0 when runProcess stream ends with 0 steps', async () => {
    const tabId = 'tab-run-empty-steps'
    const { tabs } = useWorkflowStore()
    tabs.value.push({ id: tabId, name: 'Empty Flow', nodesList: [], edgesList: [] } as any)

    const stream = createMockStream()
    mockExecuteProcess.mockResolvedValue(stream)

    const { runProcess } = useWorkflowCanvasControlButtonActions({ id: tabId }, {})
    await runProcess()
    stream.emit('end')

    const store = useWorkflowCanvasStore(tabId)
    expect(store.showReplayData.value).toBe(true)
    expect(store.replayData.value).toHaveLength(0)
    expect(store.selectedReplayData.value).toBe(0)
  })

  it('selects the last filtered replay step when opening a finished run from historyClicked', async () => {
    const workflowId = 'wf-history-last-step'
    const { tabs } = useWorkflowStore()
    tabs.value.push({ id: workflowId, name: 'History Flow', nodesList: [], edgesList: [] } as any)

    mockGetWorkflowHistory.mockResolvedValue({
      getDataList: () => [
        createMockReplayResponse('node-1', NodeStatus.RUNNING, ''),
        createMockReplayResponse('node-1', NodeStatus.COMPLETED, 'first done'),
        createMockReplayResponse('node-2', NodeStatus.FAILED, 'second failed'),
      ],
    })

    await historyClicked({ id: 'hist-1', workflowid: workflowId } as any)

    const store = useWorkflowCanvasStore(workflowId)
    expect(store.replayData.value).toHaveLength(2)
    expect(store.selectedReplayData.value).toBe(1)
    expect(store.showReplayData.value).toBe(true)
  })

  it('defaults selectedReplayData to 0 when historyClicked loads an empty run', async () => {
    const workflowId = 'wf-history-empty'
    const { processes } = useProcessListStore()
    processes.value.push({ id: workflowId, name: 'Empty History Flow', nodesList: [], edgesList: [] } as any)

    mockGetWorkflowHistory.mockResolvedValue({
      getDataList: () => [],
    })

    await historyClicked({ id: 'hist-empty', workflowid: workflowId } as any)

    const store = useWorkflowCanvasStore(workflowId)
    expect(store.replayData.value).toHaveLength(0)
    expect(store.selectedReplayData.value).toBe(0)
    expect(store.showReplayData.value).toBe(true)
  })

  it('selects and displays the last step when ReplaySteps mounts', async () => {
    const tabId = 'tab-replay-mount-last'
    const store = useWorkflowCanvasStore(tabId)
    store.replayData.value = [
      { nodeid: 'node-1', message: 'step 1 log', status: NodeStatus.COMPLETED } as any,
      { nodeid: 'node-2', message: 'step 2 log', status: NodeStatus.INFO } as any,
      { nodeid: 'node-3', message: 'step 3 final log', status: NodeStatus.FAILED } as any,
    ]
    store.selectedReplayData.value = 0

    const wrapper = mount(ReplaySteps, {
      props: { tabId },
      global: {
        stubs: {
          Teleport: true,
          Modal: true,
          MonacoEditor: true,
        },
      },
    })

    await nextTick()

    expect(store.selectedReplayData.value).toBe(2)
    const nodeInput = wrapper.find('.sidebar-input').element as HTMLInputElement
    const messageTextarea = wrapper.find('.sidebar-textarea').element as HTMLTextAreaElement
    expect(nodeInput.value).toBe('node-3')
    expect(messageTextarea.value).toBe('step 3 final log')
  })
})
