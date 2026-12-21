import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ProfileQQWelfareCard from '../ProfileQQWelfareCard.vue'
const api=vi.hoisted(()=>({binding:vi.fn(),bindingCode:vi.fn()}))
vi.mock('@/api/qqWelfare',()=>({qqWelfare:api}))
vi.mock('vue-i18n',()=>({useI18n:()=>({t:(key:string)=>key})}))
vi.mock('@/composables/useClipboard',()=>({useClipboard:()=>({copyToClipboard:vi.fn()})}))
describe('QQ account verification',()=>{
 beforeEach(()=>{vi.clearAllMocks()})
 it('gates code creation until an administrator connects the group',async()=>{
  api.binding.mockResolvedValue({ready:false,verified:false,group_number:'487375322'})
  const wrapper=mount(ProfileQQWelfareCard);await flushPromises()
  expect(wrapper.text()).toContain('qqWelfare.unavailable')
  expect(wrapper.findAll('button').some(b=>b.text()==='qqWelfare.generate')).toBe(false)
  expect(api.bindingCode).not.toHaveBeenCalled();wrapper.unmount()
 })
 it('shows a single-use command and stops offering generation after verification',async()=>{
  api.binding.mockResolvedValue({ready:true,verified:false,group_number:'487375322'})
  api.bindingCode.mockResolvedValue({code:'PRIVATE_VERIFICATION',expires_in:600})
  const wrapper=mount(ProfileQQWelfareCard);await flushPromises()
  await wrapper.findAll('button').find(b=>b.text()==='qqWelfare.generate')!.trigger('click');await flushPromises()
  expect(wrapper.find('code').text()).toContain('PRIVATE_VERIFICATION')
  api.binding.mockResolvedValue({ready:true,verified:true,group_number:'487375322'})
  await wrapper.findAll('button').find(b=>b.text()==='qqWelfare.refresh')!.trigger('click');await flushPromises()
  expect(wrapper.text()).not.toContain('PRIVATE_VERIFICATION')
  expect(wrapper.text()).toContain('qqWelfare.bindingDone');wrapper.unmount()
 })
 it('uses the parent binding and clears expired commands', async () => {
  vi.useFakeTimers()
  api.bindingCode.mockResolvedValue({code:'PRIVATE', expires_in:2})
  const wrapper=mount(ProfileQQWelfareCard,{props:{initialBinding:{ready:true,verified:false,group_number:'123456'}}})
  try {
   expect(api.binding).not.toHaveBeenCalled()
   await wrapper.get('.ef-btn.go').trigger('click'); await flushPromises()
   expect(wrapper.get('code').text()).toContain('PRIVATE')
   await vi.advanceTimersByTimeAsync(2000)
   expect(wrapper.find('code').exists()).toBe(false)
   expect(wrapper.text()).toContain('qqWelfare.expired')
  } finally { wrapper.unmount(); vi.useRealTimers() }
 })
 it('polls only during verification and stops when the group changes', async () => {
  vi.useFakeTimers()
  api.bindingCode.mockResolvedValue({ code:'GROUP_ONE', expires_in:600 })
  api.binding.mockResolvedValue({ready:true,verified:false,group_number:'999999'})
  const wrapper=mount(ProfileQQWelfareCard,{props:{initialBinding:{ready:true,verified:false,group_number:'123456'}}})
  try {
   await wrapper.get('.ef-btn.go').trigger('click'); await flushPromises()
   await vi.advanceTimersByTimeAsync(5000)
   expect(wrapper.find('code').exists()).toBe(false)
   expect(wrapper.text()).toContain('999999')
   await vi.advanceTimersByTimeAsync(5000)
   expect(api.binding).toHaveBeenCalledOnce()
  } finally { wrapper.unmount(); vi.useRealTimers() }
 })
})
