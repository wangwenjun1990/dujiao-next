import test from 'node:test'
import assert from 'node:assert/strict'
import { hasSubmittedGPTSession, isGPTSessionOrder } from '../src/utils/gptSessionOrder.ts'

test('detects GPT orders from the current manual form schema snapshot', () => {
  assert.equal(isGPTSessionOrder({ items: [{ manual_form_schema_snapshot: { gpt_api: true } }] }), true)
})

test('detects GPT orders from the local stock snapshot used by earlier orders', () => {
  assert.equal(isGPTSessionOrder({ items: [{ sku_snapshot: { local_stock: true } }] }), true)
})

test('detects GPT markers on child orders', () => {
  assert.equal(isGPTSessionOrder({ items: [], children: [{ items: [{ sku_snapshot: { local_stock: true } }] }] }), true)
})

test('does not classify regular upstream or malformed orders as GPT orders', () => {
  assert.equal(isGPTSessionOrder({ items: [{ fulfillment_type: 'upstream', sku_snapshot: { local_stock: false } }] }), false)
  assert.equal(isGPTSessionOrder(null), false)
  assert.equal(isGPTSessionOrder({ children: [null] }), false)
})

test('detects GPT session submission on the order or a child after refresh', () => {
  assert.equal(hasSubmittedGPTSession({ gpt_session_submitted: true }), true)
  assert.equal(hasSubmittedGPTSession({ children: [{ gpt_session_submitted: true }] }), true)
  assert.equal(hasSubmittedGPTSession({ children: [{ children: [{ gpt_session_submitted: true }] }] }), true)
  assert.equal(hasSubmittedGPTSession({ gpt_session_submitted: false, children: [] }), false)
})
