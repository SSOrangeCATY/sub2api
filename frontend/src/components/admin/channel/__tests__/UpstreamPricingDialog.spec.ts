import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import UpstreamPricingDialog from '../UpstreamPricingDialog.vue'

const api = vi.hoisted(() => ({
  upstreamPricing: vi.fn(),
  refreshUpstreamPricing: vi.fn(),
  saveUpstreamPricing: vi.fn()
}))

vi.mock('@/api/admin', () => ({ adminAPI: { channels: api } }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key })
}))

const base = {
  id: 11, name: 'Local', platform: 'openai', account_count: 2, matched_count: 2,
  local_rate: 1.5, reason: 'unmatched', current_id: 0, target_id: 0, auto_id: 0
}
const state = {
  version: 3,
  enabled: false,
  refresh_required: false,
  mappings: {},
  catalog: [
    { id: 32, platform: 'openai', name: 'Source', rate: 0.08, prices: [
      { models: ['sample-token'], billing_mode: 'token', input_price: 0.00000064, cache_read_price: 0, intervals: [] }
    ] },
    { id: 45, platform: 'gemini', name: 'Other platform', rate: 1, prices: [] }
  ],
  groups: [
    base,
    { ...base, id: 12, name: 'Mixed', matched_count: 1, reason: 'mixed' },
    { ...base, id: 13, name: 'Manual', manual_channel: true, reason: 'manual' }
  ]
}

function openDialog() {
  return mount(UpstreamPricingDialog, {
    global: {
      stubs: {
        BaseDialog: { template: '<section><slot/><slot name="footer"/></section>' }
      }
    }
  })
}

describe('Upstream pricing', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.upstreamPricing.mockResolvedValue(state)
  })

  it('previews prices, protects mixed and manual groups and saves a platform-scoped mapping', async () => {
    const wrapper = openDialog()
    await flushPromises()
    expect(wrapper.text()).toContain('$0.64')
    expect(wrapper.text()).toContain('$0')
    expect(wrapper.text()).toContain('upstream.mixed')
    expect(wrapper.text()).toContain('upstream.manual')
    expect(wrapper.find('select[aria-label="Mixed"]').exists()).toBe(false)
    expect(wrapper.find('select[aria-label="Manual"]').exists()).toBe(false)
    const select = wrapper.get('select[aria-label="Local"]')
    expect(select.text()).not.toContain('Other platform')
    await select.setValue(32)
    await wrapper.get('[role="switch"]').trigger('click')
    api.saveUpstreamPricing.mockResolvedValue({ ...state, enabled: true, mappings: { 11: 32 } })
    await wrapper.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(api.saveUpstreamPricing).toHaveBeenCalledWith({
      enabled: true, version: 3, mappings: { 11: 32, 12: 0, 13: 0 }
    })
    expect(wrapper.emitted('changed')).toHaveLength(1)
    expect(wrapper.get('.btn-primary').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('requires fresh prices for activation and keeps draft selections while refreshing the preview', async () => {
    api.upstreamPricing.mockResolvedValueOnce({ ...state, refresh_required: true })
    const wrapper = openDialog()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('upstream.stale')
    expect(wrapper.get('[role="switch"]').attributes('disabled')).toBeDefined()
    await wrapper.get('select[aria-label="Local"]').setValue(32)
    api.refreshUpstreamPricing.mockResolvedValueOnce(state)
    await wrapper.get('button.btn-secondary').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="switch"]').attributes('disabled')).toBeUndefined()
    expect((wrapper.get('select[aria-label="Local"]').element as HTMLSelectElement).value).toBe('32')
    expect(api.saveUpstreamPricing).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps the last preview on upstream failure without enabling billing', async () => {
    const wrapper = openDialog()
    await flushPromises()
    api.refreshUpstreamPricing.mockResolvedValue({ ...state, failed: true })
    await wrapper.get('button.btn-secondary').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('upstream.failed')
    expect(wrapper.text()).toContain('sample-token')
    expect(api.saveUpstreamPricing).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
