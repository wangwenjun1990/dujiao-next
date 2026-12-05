import test from 'node:test'
import assert from 'node:assert/strict'
import type { RedemptionView } from '../src/api/redemptionTypes.ts'
import { canConfirmRedemption, canRetryRedemption, shouldPollRedemption, validRedemptionCredential } from '../src/utils/redemptionState.ts'

const base: RedemptionView = { index: 0, stage: 'confirm', can_submit: true, account: { account: 'buyer@example.invalid', plan_label: 'Free', subscription_status_label: 'Free' } }

test('activation requires the exact checked Session and an active order', () => {
  const session = '{"accessToken":"test"}'
  assert.equal(canConfirmRedemption(base, session, session), true)
  assert.equal(canConfirmRedemption(base, session + ' ', session), false)
  assert.equal(canConfirmRedemption(base, '', ''), false)
  assert.equal(canConfirmRedemption({ ...base, can_submit: false }, session, session), false)
  assert.equal(canConfirmRedemption({ ...base, stage: 'submitting' }, session, session), false)
})

test('only an explicit provider permission permits a new attempt after a final result', () => {
  for (const status of ['failed', 'already_active', 'canceled']) {
    const view: RedemptionView = { ...base, stage: 'complete', progress: { order_no: 'RC1', status, message: '', progress_percent: 0, can_retry: false } }
    assert.equal(canRetryRedemption(view), false)
    assert.equal(canRetryRedemption({ ...view, progress: { ...view.progress!, can_retry: undefined as any } }), false)
    assert.equal(canRetryRedemption({ ...view, progress: { ...view.progress!, can_retry: true } }), true)
    assert.equal(canRetryRedemption({ ...view, can_submit: false, progress: { ...view.progress!, can_retry: true } }), false)
  }
})

test('poll accepted and unknown submissions, and stop on every documented terminal result', () => {
  assert.equal(shouldPollRedemption({ ...base, stage: 'submitting' }), true)
  for (const status of ['pending', 'processing']) assert.equal(shouldPollRedemption({ ...base, stage: 'progress', progress: { order_no: 'RC1', status, message: '', progress_percent: 0, can_retry: false } }), true)
  for (const status of ['succeeded', 'failed', 'already_active', 'canceled']) assert.equal(shouldPollRedemption({ ...base, stage: 'progress', progress: { order_no: 'RC1', status, message: '', progress_percent: 100, can_retry: false } }), false)
  assert.equal(shouldPollRedemption(base), false)
})

test('Session limits count UTF-8 bytes and reject malformed or non-object data', () => {
  assert.equal(validRedemptionCredential('{"accessToken":"test"}'), true)
  for (const raw of ['', 'null', '[]', '"token"', '{"accessToken":']) assert.equal(validRedemptionCredential(raw), false)
  assert.equal(validRedemptionCredential(JSON.stringify({ token: '中'.repeat(22000) })), false)
})
