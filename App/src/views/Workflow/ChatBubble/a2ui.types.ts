export interface A2UIBoundValue {
    literalString?: string
    literalNumber?: number
    literalBoolean?: boolean
    path?: string
    '@path'?: string
}

export interface A2UIActionContextEntry {
    key: string
    value: A2UIBoundValue | any
}

export interface A2UIAction {
    name: string
    context?: A2UIActionContextEntry[]
}

export interface A2UIComponent {
    id: string
    component: Record<string, any>
}

export interface A2UISurfaceUpdate {
    surfaceId: string
    components: A2UIComponent[]
}

export interface A2UIDataModelUpdate {
    surfaceId: string
    path?: string
    contents: Record<string, any>
}

export interface A2UIBeginRendering {
    surfaceId: string
    root: string
}

export interface A2UIMessage {
    surfaceUpdate?: A2UISurfaceUpdate
    dataModelUpdate?: A2UIDataModelUpdate
    beginRendering?: A2UIBeginRendering
}

export interface A2UIPayload {
    version: string
    messages: A2UIMessage[]
}

export interface AntigravityProgressStep {
    stage: string
    label: string
    status: 'pending' | 'running' | 'done' | 'error'
}

export interface AntigravityProgressEvent {
    stage: string
    label: string
    detail?: string
    status: string
    timestamp: string
    steps: AntigravityProgressStep[]
    a2ui?: A2UIPayload
}

export interface MissingConnectorInfo {
    connectorId: string
    name: string
    description?: string
    icon?: string
    authType?: string
    recommendedAction?: string
    reason?: string
    fields?: string[]
}

export interface CreatedConnectionInfo {
    id: string
    name: string
    connectorId: string
    authType: string
}
