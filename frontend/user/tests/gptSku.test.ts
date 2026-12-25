import test from 'node:test'
import assert from 'node:assert/strict'
import { formatSkuSpecValues } from '../src/utils/sku.ts'

test('regional SKU shows the localized label, region and currency', () => {
  const spec = { plan_id: 'plus', region_code: 'PH', currency: 'PHP', 'zh-CN': '月付' }
  assert.equal(formatSkuSpecValues(spec, 'zh-CN'), '月付 · 菲律宾 · PHP')
  assert.equal(formatSkuSpecValues({ plan_id: 'plus', region_code: 'EG', currency: 'EGP' }, 'en-US'), 'plus · Egypt · EGP')
})

test('ordinary localized SKU display is unchanged', () => {
  assert.equal(formatSkuSpecValues({ 'zh-CN': '规格', 'en-US': 'Size' }, 'en-US'), 'Size')
})
