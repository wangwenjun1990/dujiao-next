<template>
  <div class="nest-home nest-container pb-14 pt-24">
    <AnnouncementBanner v-if="appStore.config?.announcement" class="mb-5" :announcement="appStore.config.announcement" />
    <h1 v-if="!isMint" class="sr-only">{{ t('nav.products') }}</h1>
    <template v-if="isMint && route.name === 'home'">
      <section v-if="bannerLoading" class="nest-hero theme-skeleton" aria-hidden="true"></section>
      <section v-else-if="bannerCount" class="nest-hero nest-configured-hero" @touchstart.passive="onBannerTouchStart" @touchend.passive="onBannerTouchEnd">
        <img v-if="heroImage" :key="heroImage" :src="heroImage" :alt="heroTitle" class="nest-banner-image" />
        <div class="nest-banner-scrim" aria-hidden="true"></div>
        <div class="nest-hero-copy">
          <p class="nest-eyebrow">{{ brandSiteName }}</p>
          <h1>{{ heroTitle }}</h1>
          <p class="nest-hero-description">{{ heroSubtitle }}</p>
          <button type="button" class="nest-button mt-6" @click="goToHeroLink">{{ heroPrimaryButtonText }}<ArrowRight class="h-4 w-4" aria-hidden="true" /></button>
        </div>
        <div v-if="bannerCount > 1" class="nest-banner-dots">
          <button v-for="(_, index) in banners" :key="index" type="button" :aria-label="t('nest.bannerSlide', { number: index + 1 })" :aria-pressed="index === currentBannerIndex" :class="{ 'is-active': index === currentBannerIndex }" @click="selectHeroBanner(index)"></button>
        </div>
      </section>
      <section v-else class="nest-hero">
        <div class="nest-hero-copy">
          <p class="nest-eyebrow"><span></span>{{ t('nest.welcome', { name: brandSiteName }) }}</p>
          <h1>{{ t('mint.heroTitle') }}<br /><span>{{ t('mint.heroAccent') }}</span></h1>
          <p class="nest-hero-description">{{ t('mint.heroDescription') }}</p>
          <div class="mt-6 flex flex-wrap items-center gap-3">
            <button type="button" class="nest-button" @click="browseProducts">{{ t('nav.products') }}<ArrowRight class="h-4 w-4" aria-hidden="true" /></button>
            <RouterLink to="/guest/orders" class="nest-hero-secondary"><ClipboardList class="h-4 w-4" aria-hidden="true" />{{ t('navbar.guestOrders') }}</RouterLink>
          </div>
        </div>
        <div class="nest-hero-art" aria-hidden="true">
          <MintArtwork />
        </div>
      </section>

      <div class="nest-service-strip">
        <span><ShoppingBag class="h-4 w-4" aria-hidden="true" />{{ t('nest.selfService') }}</span>
        <span><ClipboardCheck class="h-4 w-4" aria-hidden="true" />{{ t('nest.orderTracking') }}</span>
        <span><PackageCheck class="h-4 w-4" aria-hidden="true" />{{ t('nest.digitalDelivery') }}</span>
      </div>
    </template>

    <NestCatalog id="nest-products" @category-name="seoCategoryName = $event" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { getActiveTemplate } from '../registry'
import MintArtwork from './components/MintArtwork.vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ClipboardCheck, ClipboardList, PackageCheck, ShoppingBag } from 'lucide-vue-next'
import { useAppStore } from '../../stores/app'
import { useFooterConfig } from '../../composables/useFooterConfig'
import { useBannerCarousel } from '../../composables/useBannerCarousel'
import { usePageSeo } from '../../composables/usePageSeo'
import AnnouncementBanner from '../../components/AnnouncementBanner.vue'
import NestCatalog from './components/NestCatalog.vue'

const { t } = useI18n()
const isMint = computed(() => getActiveTemplate() === 'mint')
const route = useRoute()
const appStore = useAppStore()
const { brandSiteName } = useFooterConfig()
const { banners, bannerLoading, bannerCount, currentBannerIndex, heroImage, heroTitle, heroSubtitle, heroPrimaryButtonText, loadBanners, goToHeroLink, selectHeroBanner, onBannerTouchStart, onBannerTouchEnd, stopHeroAutoPlay } = useBannerCarousel()
const seoCategoryName = ref('')
usePageSeo({
  canonicalPath: () => route.path,
  title: () => route.name === 'home' ? undefined : seoCategoryName.value || t('nav.products'),
})
const browseProducts = () => document.getElementById('nest-products')?.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
onMounted(() => {
  if (isMint.value) void loadBanners()
})
onUnmounted(stopHeroAutoPlay)
</script>

<style scoped>
.nest-hero { position: relative; display: flex; align-items: center; justify-content: space-between; min-height: 326px; overflow: hidden; border: 1px solid var(--ui-border); border-radius: 24px; background-color: var(--nest-hero-bg); background-image: linear-gradient(var(--nest-grid) 1px, transparent 1px), linear-gradient(90deg, var(--nest-grid) 1px, transparent 1px); background-size: 24px 24px; }
.nest-hero-copy { position: relative; z-index: 1; padding: 40px 48px; min-width: 0; max-width: 65%; }
.nest-eyebrow { display: flex; align-items: center; gap: 8px; font-size: 11px; font-weight: 600; letter-spacing: 1.5px; color: var(--ui-text-secondary); }
.nest-eyebrow span { width: 6px; height: 6px; border-radius: 50%; background: #7c9eaf; }
.nest-hero h1 { font-size: clamp(28px, 3.2vw, 43px); line-height: 1.4; letter-spacing: -1.2px; font-weight: 750; margin-top: 18px; overflow-wrap: anywhere; }
.nest-hero h1 span { color: var(--ui-accent); }
.nest-hero-description { max-width: 420px; margin-top: 14px; font-size: 13px; line-height: 1.9; color: var(--ui-text-secondary); }
.nest-hero-secondary { display: inline-flex; align-items: center; gap: 6px; padding: 10px 12px; font-size: 12px; color: var(--ui-text-secondary); }
.nest-hero-secondary:hover { color: var(--ui-accent); }
.nest-hero-art { width: 37%; max-width: 380px; flex-shrink: 0; margin-right: 28px; }
.nest-hero-art svg { width: 100%; }
.nest-service-strip { display: flex; justify-content: center; flex-wrap: wrap; gap: 20px 54px; margin: 22px 0 32px; color: var(--ui-text-muted); }
.nest-service-strip span { display: inline-flex; align-items: center; gap: 8px; font-size: 12px; }
.nest-configured-hero { color: white; background: #344b65; }
.nest-configured-hero .nest-eyebrow, .nest-configured-hero .nest-hero-description { color: #e4edfa; }
.nest-banner-image, .nest-banner-scrim { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.nest-banner-scrim { background: linear-gradient(90deg, #1b304de6, #1b304d66 70%, #1b304d26); }
.nest-banner-dots { position: absolute; bottom: 18px; right: 28px; z-index: 2; display: flex; gap: 3px; }
.nest-banner-dots button { display: flex; align-items: center; justify-content: center; width: 28px; height: 28px; }
.nest-banner-dots button::after { content: ''; width: 6px; height: 6px; border-radius: 6px; background: #ffffff70; }
.nest-banner-dots button.is-active::after { width: 22px; background: white; }
@media (max-width: 767px) {
  .nest-hero { min-height: 290px; }
  .nest-hero-copy { padding: 28px; max-width: 70%; }
  .nest-hero-art { margin-right: 0; width: 34%; }
  .nest-eyebrow { font-size: 10px; letter-spacing: 0; }
  .nest-service-strip { gap: 12px 22px; }
}
@media (max-width: 479px) {
  .nest-hero { align-items: stretch; flex-direction: column; }
  .nest-hero-copy { max-width: 100%; padding: 28px 24px 12px; }
  .nest-hero-art { align-self: flex-end; width: 160px; margin: -6px 16px 0 0; }
  .nest-hero h1 { font-size: 30px; }
  .nest-configured-hero .nest-hero-copy { padding-bottom: 48px; }
  .nest-service-strip { gap: 12px 18px; margin-block: 20px 28px; }
  .nest-service-strip span { gap: 5px; font-size: 10px; }
}
</style>
