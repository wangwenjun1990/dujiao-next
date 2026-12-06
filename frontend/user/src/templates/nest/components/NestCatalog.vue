<template>
  <section ref="rootRef" class="nest-catalog" :aria-label="t('nav.products')">
    <aside class="nest-panel nest-aside">
      <button type="button" class="nest-category-heading" :aria-expanded="railOpen" @click="railOpen = !railOpen">
        <span class="flex items-center gap-2"><LayoutGrid class="h-4 w-4" aria-hidden="true" />{{ selectedName || t('products.allCategories') }}</span>
        <ChevronDown class="h-4 w-4 lg:hidden" :class="{ 'rotate-180': railOpen }" aria-hidden="true" />
      </button>
      <nav class="nest-category-list" :class="{ 'nest-rail-open': railOpen }" :aria-label="t('products.categoryLabel')">
        <button type="button" class="nest-category" :class="{ 'is-active': selectedCategory === null }" :aria-pressed="selectedCategory === null" @click="pickCategory(null)">
          <Layers class="h-4 w-4 shrink-0" aria-hidden="true" /><span>{{ t('products.allCategories') }}</span>
        </button>
        <div v-for="group in categoryGroups" :key="group.id">
          <button type="button" class="nest-category" :class="{ 'is-active': activeGroup?.id === group.id }" :aria-pressed="activeGroup?.id === group.id" @click="pickCategory(group.id)">
            <img v-if="group.icon" :src="getImageUrl(group.icon)" alt="" loading="lazy" class="h-5 w-5 shrink-0 rounded-md object-cover" />
            <Folder v-else class="h-4 w-4 shrink-0" aria-hidden="true" />
            <span class="min-w-0 flex-1 break-words">{{ getLocalizedText(group.name) }}</span>
            <ChevronRight v-if="group.children.length" class="h-3 w-3 shrink-0" :class="{ 'rotate-90': activeGroup?.id === group.id }" aria-hidden="true" />
          </button>
          <div v-if="activeGroup?.id === group.id && group.children.length" class="nest-children">
            <button v-for="child in group.children" :key="child.id" type="button" class="nest-category" :class="{ 'is-active': selectedCategory === child.id }" :aria-pressed="selectedCategory === child.id" @click="pickCategory(child.id)">
              {{ getLocalizedText(child.name) }}
            </button>
          </div>
        </div>
      </nav>
      <div class="nest-aside-note"><Coffee class="h-5 w-5" aria-hidden="true" /><p>{{ t('nest.asideNote') }}</p></div>
    </aside>

    <div class="min-w-0">
      <div class="nest-catalog-toolbar">
        <div>
          <h2 class="text-xl font-bold tracking-tight">{{ selectedName || t('nest.catalogTitle') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground" aria-live="polite">{{ t('nest.productCount', { count: total }) }}</p>
        </div>
        <form class="nest-search" role="search" @submit.prevent="onSearch">
          <Search class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <input v-model="searchQuery" type="search" :placeholder="t('products.searchPlaceholder')" :aria-label="t('products.searchPlaceholder')" />
          <button v-if="searchQuery" type="button" :aria-label="t('products.clearFilters')" @click="clearSearch"><X class="h-4 w-4" /></button>
        </form>
      </div>

      <div v-if="loading" class="nest-product-grid" :class="{ 'nest-list': isList }" :aria-label="t('common.loading')" aria-busy="true">
        <div v-for="i in 6" :key="i" class="nest-panel h-[258px] p-5" aria-hidden="true">
          <div class="theme-skeleton h-12 w-12 rounded-xl"></div>
          <div class="theme-skeleton mt-5 h-4 w-4/5 rounded"></div>
          <div class="theme-skeleton mt-3 h-3 w-1/2 rounded"></div>
          <div class="theme-skeleton mt-10 h-8 w-full rounded"></div>
        </div>
      </div>
      <div v-else-if="products.length" class="nest-product-grid" :class="{ 'nest-list': isList }">
        <NestProductCard v-for="product in products" :key="product.id" :product="product" :row="isList" :category-name="getLocalizedText(categoryMap.get(product.category_id)?.name)" @quick-buy="openQuickBuy" />
      </div>
      <EmptyState v-else class="nest-panel" :icon="searchQuery || selectedCategory ? 'search' : 'package'" :title="searchQuery || selectedCategory ? t('products.emptyFiltered') : t('products.empty')" />

      <PaginationNav :current-page="currentPage" :total-pages="totalPages" :loading="loading" :scroll-top="false" compact @change-page="changePage" />
    </div>
    <ProductQuickBuy v-model:visible="quickBuyVisible" :product="quickBuyProduct" />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronDown, ChevronRight, Coffee, Folder, Layers, LayoutGrid, Search, X } from 'lucide-vue-next'
import { useProductList } from '../../../composables/useProductList'
import { useLocalized } from '../../../composables/useProduct'
import { useAppStore } from '../../../stores/app'
import { getImageUrl } from '../../../utils/image'
import PaginationNav from '../../../components/PaginationNav.vue'
import EmptyState from '../../../components/EmptyState.vue'
import ProductQuickBuy from '../../../components/ProductQuickBuy.vue'
import NestProductCard from './NestProductCard.vue'

const props = withDefaults(defineProps<{ homeRouteName?: string }>(), { homeRouteName: 'home' })
const emit = defineEmits<{ categoryName: [name: string] }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const appStore = useAppStore()
const isList = computed(() => appStore.config?.template_mode === 'list')
const rootRef = ref<HTMLElement | null>(null)
const { loading, products, selectedCategory, searchQuery, currentPage, totalPages, total, categoryGroups, categoryMap, selectCategory, changePage, clearSearch, onSearch, initialize, cleanup } = useProductList({
  pageSize: 24,
  homeRouteName: props.homeRouteName,
  getScrollTop: () => Math.max(0, (rootRef.value?.getBoundingClientRect().top ?? 0) + window.scrollY - 96),
})
const selectedName = computed(() => getLocalizedText(categoryMap.value.get(selectedCategory.value ?? 0)?.name))
const activeGroup = computed(() => categoryGroups.value.find(group => group.id === selectedCategory.value || group.children.some(child => child.id === selectedCategory.value)))
watch(selectedName, name => emit('categoryName', name), { immediate: true })
const railOpen = ref(false)
const pickCategory = (id: number | null) => {
  selectCategory(id)
  railOpen.value = !!categoryGroups.value.find(group => group.id === id)?.children.length
}
watch(activeGroup, group => {
  if (group?.children.length && selectedCategory.value === group.id) railOpen.value = true
})
const quickBuyProduct = ref<any>(null)
const quickBuyVisible = ref(false)
const openQuickBuy = (product: any) => {
  quickBuyProduct.value = product
  quickBuyVisible.value = true
}
onMounted(initialize)
onUnmounted(cleanup)
</script>

<style scoped>
.nest-catalog { display: grid; grid-template-columns: 210px minmax(0, 1fr); align-items: start; gap: 26px; scroll-margin-top: 100px; }
.nest-aside { position: sticky; top: 90px; padding: 16px 10px 10px; max-height: calc(100dvh - 110px); overflow-y: auto; }
.nest-category-heading { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 8px; padding: 6px 12px 18px; font-size: 13px; font-weight: 700; text-align: left; }
.nest-category-list { display: flex; flex-direction: column; gap: 5px; }
.nest-category { display: flex; align-items: center; gap: 10px; width: 100%; padding: 12px; border-radius: 11px; text-align: left; font-size: 13px; color: var(--ui-text-secondary); transition: background 180ms, color 180ms; }
.nest-category:hover { background: var(--ui-bg-soft); }
.nest-category.is-active { background: var(--ui-accent-soft); color: var(--ui-accent); font-weight: 650; }
.nest-children { margin: 4px 0 6px 21px; border-left: 1px solid var(--ui-border); padding-left: 8px; }
.nest-children .nest-category { padding: 9px 10px; font-size: 12px; }
.nest-aside-note { display: flex; align-items: start; gap: 10px; padding: 20px 12px 10px; margin-top: 18px; border-top: 1px dashed var(--ui-border); color: var(--ui-text-muted); }
.nest-aside-note svg { flex-shrink: 0; }
.nest-aside-note p { font-size: 11px; line-height: 1.8; }
.nest-catalog-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 16px; margin-bottom: 20px; min-height: 60px; }
.nest-search { display: flex; align-items: center; gap: 10px; width: 260px; padding: 12px 14px; border: 1px solid var(--ui-border); border-radius: 12px; background: var(--ui-bg-elevated); }
.nest-search:focus-within { border-color: var(--ui-accent); box-shadow: 0 0 0 3px var(--ui-accent-soft); }
.nest-search input { outline: none; min-width: 0; width: 100%; background: transparent; font-size: 13px; }
.nest-search input::-webkit-search-cancel-button { display: none; }
.nest-product-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; }
.nest-product-grid.nest-list { grid-template-columns: minmax(0, 1fr); }
@media (max-width: 1199px) { .nest-product-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 1023px) {
  .nest-catalog { grid-template-columns: minmax(0, 1fr); gap: 20px; }
  .nest-aside { position: static; max-height: none; padding: 8px; }
  .nest-category-heading { padding: 10px 12px; }
  .nest-category-list { display: none; }
  .nest-category-list.nest-rail-open { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); padding-top: 8px; margin-top: 6px; border-top: 1px solid var(--ui-border); }
  .nest-aside-note { display: none; }
}
@media (max-width: 639px) {
  .nest-catalog-toolbar { align-items: stretch; flex-direction: column; }
  .nest-search { width: 100%; }
  .nest-product-grid { grid-template-columns: minmax(0, 1fr); gap: 12px; }
}
</style>
