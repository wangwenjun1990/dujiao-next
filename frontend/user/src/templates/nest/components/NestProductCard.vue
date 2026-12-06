<template>
  <article class="nest-panel nest-product" :class="{ 'nest-product-row': row }">
    <div class="nest-product-top">
      <RouterLink :to="`/products/${product.slug}`" class="nest-product-icon" :aria-label="title">
        <img v-if="imageSrc" :src="imageSrc" alt="" loading="lazy" @error="imageIndex++" />
        <span v-else :style="{ background: `hsl(${hue} 60% 92%)`, color: `hsl(${hue} 40% 35%)` }">{{ monogram }}</span>
      </RouterLink>
      <span class="nest-stock" :class="{ 'text-warning': product.stock_status === 'low_stock' }">
        <span class="nest-stock-dot" :class="soldOut ? 'bg-muted-foreground' : 'bg-success'"></span>
        {{ getStockStatusLabel(product) }}
      </span>
    </div>
    <div class="nest-product-info">
      <RouterLink :to="`/products/${product.slug}`" class="nest-product-title">{{ title }}</RouterLink>
      <div class="nest-product-tags">
        <span>{{ getFulfillmentTypeLabel(product.fulfillment_type) }}</span>
        <span v-if="deal" class="nest-deal">{{ deal }}</span>
        <span v-else-if="categoryName">{{ categoryName }}</span>
      </div>
    </div>
    <div class="nest-product-bottom">
      <div class="min-w-0">
        <div class="nest-price" :aria-label="t('products.priceAria', { price: formatPrice(price, siteCurrency) })">
          <span>{{ formatPrice(price, '') }}</span><small>{{ siteCurrency }}</small>
        </div>
        <div v-if="discounted" class="text-xs text-muted-foreground line-through">{{ formatPrice(product.price_amount, siteCurrency) }}</div>
      </div>
      <button type="button" class="nest-button nest-buy" :disabled="soldOut" :aria-label="t('products.quickBuyAria', { title })" @click="$emit('quickBuy', product)">
        {{ soldOut ? t('quickBuy.soldOut') : t('quickBuy.buyNow') }}
        <ArrowUpRight v-if="!soldOut" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      </button>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight } from 'lucide-vue-next'
import { useLocalized, useProductLabels } from '../../../composables/useProduct'
import { getFirstImageUrl, getImageUrl, placeholderHue } from '../../../utils/image'

const props = defineProps<{ product: any; categoryName?: string; row?: boolean }>()
defineEmits<{ quickBuy: [product: any] }>()
const { t } = useI18n()
const { getLocalizedText, formatPrice, siteCurrency } = useLocalized()
const { getStockStatusLabel, getFulfillmentTypeLabel, isSoldOut, getCardExclusivePrice, hasPromotionPrice, getPromotionPriceAmount, hasWholesalePrices, hasPromotionRules } = useProductLabels()
const title = computed(() => getLocalizedText(props.product.title))
const soldOut = computed(() => isSoldOut(props.product))
const exclusivePrice = computed(() => getCardExclusivePrice(props.product))
const discounted = computed(() => exclusivePrice.value !== null || hasPromotionPrice(props.product))
const price = computed(() => exclusivePrice.value ?? (hasPromotionPrice(props.product) ? getPromotionPriceAmount(props.product) : props.product.price_amount))
const deal = computed(() => {
  if (exclusivePrice.value !== null) return t('products.memberPriceTag')
  if (hasPromotionPrice(props.product)) return t('products.promotionTag')
  if (hasWholesalePrices(props.product)) return t('products.wholesaleTag')
  if (hasPromotionRules(props.product)) return t('products.promotionBadge')
  return ''
})
const monogram = computed(() => Array.from(title.value.trim())[0] ?? '')
const hue = computed(() => placeholderHue(props.product.id))
const imageCandidates = computed(() => [getFirstImageUrl(props.product.images), getImageUrl(props.product.category?.icon || '')].filter(Boolean))
const imageIndex = ref(0)
const imageSrc = computed(() => imageCandidates.value[imageIndex.value] || '')
watch(imageCandidates, () => { imageIndex.value = 0 })
</script>

<style scoped>
.nest-product { min-width: 0; padding: 22px; display: flex; flex-direction: column; transition: border-color 180ms, box-shadow 180ms, transform 180ms; }
.nest-product-top { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.nest-product-icon { display: block; width: 46px; height: 46px; flex-shrink: 0; }
.nest-product-icon img, .nest-product-icon span { display: grid; width: 100%; height: 100%; place-items: center; object-fit: cover; border-radius: 13px; font-size: 23px; font-weight: 700; }
.nest-stock { display: inline-flex; align-items: center; gap: 5px; font-size: 11px; color: var(--ui-text-muted); }
.nest-stock-dot { width: 5px; height: 5px; border-radius: 50%; flex-shrink: 0; }
.nest-product-info { flex: 1; margin-block: 18px 24px; }
.nest-product-title { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; min-height: 48px; font-size: 15px; font-weight: 650; line-height: 24px; overflow-wrap: anywhere; transition: color 180ms; }
.nest-product-title:hover { color: var(--ui-accent); }
.nest-product-tags { display: flex; flex-wrap: wrap; gap: 5px; margin-top: 10px; }
.nest-product-tags span { border-radius: 5px; background: var(--ui-bg-soft); color: var(--ui-text-secondary); padding: 3px 7px; font-size: 10px; }
.nest-product-tags .nest-deal { background: var(--ui-accent-soft); color: var(--ui-accent); }
.nest-product-bottom { display: flex; align-items: center; justify-content: space-between; gap: 8px; border-top: 1px dashed var(--ui-border); padding-top: 16px; }
.nest-price { display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px; color: var(--ui-price-primary); font-weight: 750; font-variant-numeric: tabular-nums; font-size: 23px; letter-spacing: -0.8px; overflow-wrap: anywhere; }
.nest-price small { font-size: 10px; font-weight: 500; letter-spacing: 0; }
.nest-buy { min-height: 34px; flex-shrink: 0; gap: 4px; padding: 7px 10px; font-size: 12px; border-radius: 9px; }
@media (hover: hover) { .nest-product:hover { border-color: var(--ui-border-strong); box-shadow: var(--ui-shadow-2); transform: translateY(-3px); } }
@media (min-width: 640px) {
  .nest-product-row { flex-direction: row; align-items: center; gap: 22px; padding: 18px 22px; }
  .nest-product-row .nest-product-top { flex-direction: column; gap: 6px; }
  .nest-product-row .nest-product-info { margin: 0; min-width: 0; }
  .nest-product-row .nest-product-title { min-height: 0; }
  .nest-product-row .nest-product-bottom { border-top: 0; padding: 0; gap: 22px; }
}
@media (max-width: 639px) { .nest-product { padding: 18px; } }
</style>
