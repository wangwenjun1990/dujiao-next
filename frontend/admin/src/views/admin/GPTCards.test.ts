import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { adminAPI } from '@/api/admin'
import i18n from '@/i18n'
import GPTCards from './GPTCards.vue'

vi.mock('@/utils/notify', () => ({ notifyError: vi.fn(), notifySuccess: vi.fn() }))
vi.mock('@/utils/confirm', () => ({ confirmAction: vi.fn() }))
vi.mock('@/api/admin', () => {
  const card = { id: 1, name: 'Test', supported_regions: ['PH', 'US'], enabled: true, max_uses: 2, sort_order: 0 }
  return { adminAPI: {
    getGPTCards: async () => ({ data: { data: [{ ...card }] } }),
    getGPTCard: async () => ({ data: { data: { ...card, number: '', exp_month: '', exp_year: '', cvc: '' } } }),
    getPendingGPTCardReservations: async () => ({ data: { data: [] } }),
    getGPTCardExchangeRate: async () => ({ data: { data: {} } }),
    updateGPTCard: vi.fn(async (_id: number, input: { enabled: boolean }) => { card.enabled = input.enabled }),
  } }
})

it('shows the saved state in the editor and persists changes from both switches', async () => {
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp(GPTCards).use(i18n)
  try {
    app.mount(root)
    const rowSwitch = () => root.querySelector<HTMLButtonElement>('[role="switch"]')!
    await vi.waitFor(() => expect(rowSwitch()?.getAttribute('aria-checked')).toBe('true'))
    expect(root.textContent).not.toContain('gptCardBalance.')
    const edit = [...root.querySelectorAll('button')].find(b => b.textContent?.trim() === i18n.global.t('admin.common.edit'))
    edit!.click()
    const editSwitch = () => document.querySelector<HTMLButtonElement>('[role="dialog"] [role="switch"]')!
    await vi.waitFor(() => expect(editSwitch()?.getAttribute('aria-checked')).toBe('true'))
    editSwitch().click()
    await nextTick()
    expect(editSwitch().getAttribute('aria-checked')).toBe('false')
    editSwitch().closest('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() => expect(rowSwitch().getAttribute('aria-checked')).toBe('false'))
    expect(adminAPI.updateGPTCard).toHaveBeenCalledWith(1, expect.objectContaining({ enabled: false, supported_regions: ['PH', 'US'] }))
    rowSwitch().click()
    await vi.waitFor(() => expect(adminAPI.updateGPTCard).toHaveBeenCalledWith(1, expect.objectContaining({ enabled: true })))
    expect(rowSwitch().getAttribute('aria-checked')).toBe('true')
  } finally {
    app.unmount()
    root.remove()
  }
})
