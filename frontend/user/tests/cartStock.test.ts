import test from 'node:test'
import assert from 'node:assert/strict'
import { createPinia } from 'pinia'
import { useCartStore, type CartItem } from '../src/stores/cart.ts'
import { resolveSkuAvailableStock } from '../src/utils/publicStock.ts'

for (const stock of [-1, 0, 7]) {
  test(`auto stock ${stock} survives loading, adding and updating cart items`, (t) => {
    const item: CartItem = {
      productId: 1,
      skuId: 2,
      slug: 'chatgpt-plus',
      title: { 'zh-CN': 'ChatGPT Plus' },
      priceAmount: '100.00',
      quantity: 1,
      fulfillmentType: 'auto',
      skuAutoStockAvailable: stock,
      skuUpstreamStock: stock,
    }
    const values = new Map([['cart_items', JSON.stringify([item])]])
    const original = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: {
        getItem: (key: string) => values.get(key) ?? null,
        setItem: (key: string, value: string) => values.set(key, value),
      },
    })
    t.after(() => {
      if (original) {
        Object.defineProperty(globalThis, 'localStorage', original)
      } else {
        Reflect.deleteProperty(globalThis, 'localStorage')
      }
    })

    const cart = useCartStore(createPinia())
    assert.equal(cart.items[0]?.skuAutoStockAvailable, stock)

    cart.clear()
    cart.addItem(item)
    assert.equal(cart.items[0]?.skuAutoStockAvailable, stock)
    cart.addItem(item)
    assert.equal(cart.items[0]?.quantity, 2)
    assert.equal(cart.items[0]?.skuAutoStockAvailable, stock)

    cart.patchItem(1, 2, { skuAutoStockAvailable: 0 })
    assert.equal(cart.items[0]?.skuAutoStockAvailable, 0)
    cart.patchItem(1, 2, { skuAutoStockAvailable: stock })
    assert.equal(cart.items[0]?.skuAutoStockAvailable, stock)
    assert.equal(JSON.parse(values.get('cart_items')!)[0].skuAutoStockAvailable, stock)

    const reloaded = useCartStore(createPinia())
    assert.equal(reloaded.items[0]?.skuAutoStockAvailable, stock)
    assert.equal(resolveSkuAvailableStock(
      { fulfillment_type: reloaded.items[0]?.fulfillmentType },
      { auto_stock_available: reloaded.items[0]?.skuAutoStockAvailable },
    ), stock === -1 ? null : stock)
  })
}
