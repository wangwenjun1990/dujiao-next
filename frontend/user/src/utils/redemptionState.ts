import type { RedemptionView } from '../api/redemptionTypes.ts'

export function isRedemptionTerminal(status?: string): boolean {
  return ['succeeded', 'failed', 'already_active', 'canceled'].includes(status || '')
}

export function shouldPollRedemption(view?: RedemptionView): boolean {
  return !!view && ['submitting', 'progress'].includes(view.stage) && !isRedemptionTerminal(view.progress?.status)
}

export function canRetryRedemption(view?: RedemptionView): boolean {
  return !!view && isRedemptionTerminal(view.progress?.status) && view.progress?.status !== 'succeeded' && view.progress?.can_retry === true && view.can_submit
}

export function canConfirmRedemption(view: RedemptionView | undefined, credential: string, checked: string): boolean {
  return !!view && view.stage === 'confirm' && !!view.account && view.can_submit && credential !== '' && credential === checked
}

export function validRedemptionCredential(value: string): boolean {
  if (!value || new TextEncoder().encode(value).length > 65536) return false
  try {
    const parsed = JSON.parse(value)
    return parsed !== null && typeof parsed === 'object' && !Array.isArray(parsed)
  } catch { return false }
}
