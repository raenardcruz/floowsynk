import { useProcessListStore } from './Process.List.hooks'
import { getAllWorkflows, listWorkflowRunHistory, getWorkflowHistory } from './Process.List.api'
import { useWorkflowStore } from '@/views/Workflow/Workflow.hooks'
import { newProcess } from '@/views/Workflow/Workflow.factory'
import { startNodes } from '@/views/Workflow/Nodes/FloowsynkNode.contants'
import { Workflow, WorkflowHistory, NodeStatus } from 'proto/workflow/workflow_pb'
import { useWorkflowCanvasStore, mapNodeStatusToClass } from '../Canvas/Workflow.Canvas.hooks'
import { getRestUrl } from '@/components/Composable/constants'

export const initWorkflows = async () => {
    const { processes, history } = useProcessListStore()
    processes.value = []
    history.value = []
    const [ respHistory, respProcesses ] = await Promise.all([ listWorkflowRunHistory(), getAllWorkflows(10, 0) ])
    
    const workflows: Workflow[] = respProcesses.getWorkflowsList() || []
    workflows.forEach((process: Workflow) => {
        const p = process.toObject()
        processes.value.push({ isnew: false, ...p })
    })

    const historyList: WorkflowHistory[] = respHistory.getHistoryList() || []
    const sorted = historyList
        .map((data: WorkflowHistory) => data.toObject())
        .sort((a, b) => new Date(b.rundate).getTime() - new Date(a.rundate).getTime())
    history.value = sorted
}

export const clearHistoryAction = async () => {
    const token = localStorage.getItem("sessionToken") || ''
    if (token === 'guest') {
        return
    }
    try {
        const res = await fetch(`${getRestUrl()}/api/history/clear`, {
            method: 'POST',
            headers: {
                'Authorization': token,
            },
        })
        if (res.ok) {
            const { history } = useProcessListStore()
            history.value = []
        } else {
            console.error('Failed to clear run history:', await res.text())
        }
    } catch (err) {
        console.error('Failed to clear run history:', err)
    }
}

export const cardClicked = (e: MouseEvent, process: Workflow.AsObject) => {
    const { tabs, activeTab } = useWorkflowStore()
    if (!tabs.value.some(existingTab => existingTab.id === process.id)) {
        tabs.value.push(process)
    }
    if (e.ctrlKey) return
    activeTab.value = process.id
}

export const createProcess = () => {
    if (localStorage.getItem('sessionToken') === 'guest') {
        return
    }
    const { tabs, activeTab } = useWorkflowStore()
    let newProc = newProcess()
    if (newProc.nodesList) {
        newProc.nodesList.push(startNodes["defaultnode"])
    }
    tabs.value.push(newProc)
    activeTab.value = newProc.id
}

export const historyClicked = async (historyItem: WorkflowHistory.AsObject) => {
    const { tabs, activeTab } = useWorkflowStore()
    const { processes } = useProcessListStore()
    if (!tabs.value.some(existingTab => existingTab.id === historyItem.workflowid)) {
        tabs.value.push(processes.value.find(process => process.id === historyItem.workflowid) as Workflow.AsObject)
    }
    activeTab.value = historyItem.workflowid
    const { replayData, selectedReplayData, showReplayData, isRunning, nodeStatuses } = useWorkflowCanvasStore(historyItem.workflowid)
    isRunning.value = true
    nodeStatuses.value = {}
    replayData.value = []
    selectedReplayData.value = 0
    showReplayData.value = false
    const resp = await getWorkflowHistory(historyItem.id)
    const dataList = resp.getDataList() || []
    for (const response of dataList) {
        const nodeId = response.getNodeid()
        if (nodeId) {
            const mappedStatus = mapNodeStatusToClass(response.getStatus())
            if (mappedStatus) {
                nodeStatuses.value[nodeId] = mappedStatus
            }
        }
        if (response.getMessage() || response.getStatus() !== NodeStatus.RUNNING) {
            replayData.value.push(response.toObject())
        }
    }
    selectedReplayData.value = Math.max(0, replayData.value.length - 1)
    showReplayData.value = true
}