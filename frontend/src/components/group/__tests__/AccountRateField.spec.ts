import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AccountRateField from '../AccountRateField.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('AccountRateField', () => {
  it('shows fixed and percentage previews using the same base', async () => {
    const view = mount(AccountRateField, { props: { mode: 'fixed', count: 2, base: 2, markup: 0.25, rate: 1 } })
    expect(view.get('output').text()).toContain('2.25×')
    await view.setProps({ mode: 'percent', markup: 15 })
    expect(view.get('output').text()).toContain('2.3×')
    expect(view.emitted('update:rate')?.at(-1)).toEqual([2.3])
  })

  it('keeps the last price visible while a group is mixed', () => {
    const view = mount(AccountRateField, { props: { mode: 'fixed', count: 2, base: null, markup: 0.25, rate: 2.25 } })
    expect(view.get('option[value="percent"]').attributes('disabled')).toBeDefined()
    expect(view.get('input').attributes('disabled')).toBeDefined()
    expect(view.text()).toContain('2.25×')
    expect(view.get('option[value="manual"]').attributes('disabled')).toBeUndefined()
  })
})
