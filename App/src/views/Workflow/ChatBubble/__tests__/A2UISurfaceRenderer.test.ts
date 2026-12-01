import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import A2UISurfaceRenderer from '../A2UISurfaceRenderer.vue'
import type { A2UIPayload } from '../a2ui.types'

describe('A2UISurfaceRenderer', () => {
    it('renders declarative A2UI surfaceUpdate, dataModelUpdate, and emits actions with resolved context', async () => {
        const payload: A2UIPayload = {
            version: 'v0.8',
            messages: [
                {
                    surfaceUpdate: {
                        surfaceId: 'test-surface',
                        components: [
                            {
                                id: 'root',
                                component: {
                                    Column: {
                                        children: {
                                            explicitList: ['hdr', 'summary', 'card_box', 'progress_box', 'btn_action'],
                                        },
                                    },
                                },
                            },
                            {
                                id: 'hdr',
                                component: {
                                    Row: {
                                        justify: 'between',
                                        align: 'center',
                                        children: { explicitList: ['title_txt', 'status_badge'] },
                                    },
                                },
                            },
                            {
                                id: 'title_txt',
                                component: {
                                    Text: { text: { literalString: 'Connector Setup' }, usageHint: 'h3' },
                                },
                            },
                            {
                                id: 'status_badge',
                                component: {
                                    Badge: { label: { literalString: 'Setup Needed' }, variant: 'warning' },
                                },
                            },
                            {
                                id: 'summary',
                                component: {
                                    Text: { text: { path: '/summary' }, usageHint: 'body' },
                                },
                            },
                            {
                                id: 'card_box',
                                component: {
                                    Card: { variant: 'info', child: 'items_list' },
                                },
                            },
                            {
                                id: 'items_list',
                                component: {
                                    List: { items: { path: '/items' }, variant: 'check' },
                                },
                            },
                            {
                                id: 'progress_box',
                                component: {
                                    ProgressList: { steps: { path: '/steps' } },
                                },
                            },
                            {
                                id: 'btn_lbl',
                                component: {
                                    Text: { text: { literalString: 'Set Up Empty' } },
                                },
                            },
                            {
                                id: 'btn_action',
                                component: {
                                    Button: {
                                        child: 'btn_lbl',
                                        variant: 'primary',
                                        action: {
                                            name: 'setup_empty_connectors',
                                            context: [
                                                { key: 'connectorIds', value: { path: '/connectorIds' } },
                                                { key: 'originalPrompt', value: { path: '/originalPrompt' } },
                                            ],
                                        },
                                    },
                                },
                            },
                        ],
                    },
                },
                {
                    dataModelUpdate: {
                        surfaceId: 'test-surface',
                        contents: {
                            summary: 'Set up **Slack** with <script>alert(1)</script> safe escaping and `post_message`.',
                            items: ['Configured **Webhook** trigger', 'Bound `slack` node'],
                            steps: [
                                { stage: 'analyze', label: 'Analyzing intent', status: 'done' },
                                { stage: 'build', label: 'Building workflow', status: 'running' },
                            ],
                            connectorIds: ['slack'],
                            originalPrompt: 'Send a Slack alert',
                        },
                    },
                },
                {
                    beginRendering: {
                        surfaceId: 'test-surface',
                        root: 'root',
                    },
                },
            ],
        }

        const wrapper = mount(A2UISurfaceRenderer, {
            props: { payload },
        })

        expect(wrapper.text()).toContain('Connector Setup')
        expect(wrapper.text()).toContain('Setup Needed')
        expect(wrapper.text()).toContain('Analyzing intent')
        expect(wrapper.text()).toContain('Building workflow')
        expect(wrapper.html()).toContain('<strong>Slack</strong>')
        expect(wrapper.html()).toContain('<code class="a2ui-inline-code">post_message</code>')
        // Ensure raw HTML script tags are escaped, not injected
        expect(wrapper.html()).not.toContain('<script>')
        expect(wrapper.html()).toContain('&lt;script&gt;alert(1)&lt;/script&gt;')

        await wrapper.find('button.a2ui-btn').trigger('click')
        const emitted = wrapper.emitted('action')
        expect(emitted).toBeTruthy()
        expect(emitted![0]).toEqual([
            'setup_empty_connectors',
            {
                connectorIds: ['slack'],
                originalPrompt: 'Send a Slack alert',
            },
        ])
    })

    it('disables buttons when disabledActions is true', async () => {
        const payload: A2UIPayload = {
            version: 'v0.8',
            messages: [
                {
                    surfaceUpdate: {
                        surfaceId: 'btn-test',
                        components: [
                            { id: 'lbl', component: { Text: { text: { literalString: 'Confirm' } } } },
                            {
                                id: 'btn',
                                component: {
                                    Button: {
                                        child: 'lbl',
                                        action: { name: 'confirm_action' },
                                    },
                                },
                            },
                        ],
                    },
                },
                { dataModelUpdate: { surfaceId: 'btn-test', contents: {} } },
                { beginRendering: { surfaceId: 'btn-test', root: 'btn' } },
            ],
        }

        const wrapper = mount(A2UISurfaceRenderer, {
            props: { payload, disabledActions: true },
        })

        const btn = wrapper.find('button.a2ui-btn')
        expect((btn.element as HTMLButtonElement).disabled).toBe(true)
        await btn.trigger('click')
        expect(wrapper.emitted('action')).toBeFalsy()
    })
})
