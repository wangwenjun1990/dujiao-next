<template>
  <div class="nest-home nest-container pb-14 pt-24">
    <template v-if="route.name === 'home'">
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
          <h1>{{ t('nest.heroTitle') }}<br /><span>{{ t('nest.heroAccent') }}</span></h1>
          <p class="nest-hero-description">{{ t('nest.heroDescription') }}</p>
          <div class="mt-6 flex flex-wrap items-center gap-3">
            <button type="button" class="nest-button" @click="browseProducts">{{ t('nest.browse') }}<ArrowRight class="h-4 w-4" aria-hidden="true" /></button>
            <RouterLink to="/guest/orders" class="nest-hero-secondary"><ClipboardList class="h-4 w-4" aria-hidden="true" />{{ t('navbar.guestOrders') }}</RouterLink>
          </div>
        </div>
        <div class="nest-hero-art" aria-hidden="true">
          <svg viewBox="0 0 380 300" fill="none" xmlns="http://www.w3.org/2000/svg">
            <ellipse cx="201" cy="264" rx="123" ry="13" fill="#7895B5" opacity=".13" />
            <path d="M31 85l7-17 7 17 17 7-17 7-7 17-7-17-17-7 17-7Z" fill="#91AED5" />
            <path d="m326 204 4-10 4 10 10 4-10 4-4 10-4-10-10-4 10-4Z" fill="#E1B071" />
            <circle cx="321" cy="66" r="21" fill="#BACEEA" />
            <ellipse cx="321" cy="66" rx="34" ry="8" stroke="#7395C2" stroke-width="3" transform="rotate(-24 321 66)" />
            <g transform="rotate(9 188 145)">
              <rect x="78" y="28" width="225" height="233" rx="18" fill="#7895B5" opacity=".15" transform="translate(7 8)" />
              <rect x="78" y="28" width="225" height="233" rx="18" fill="#FDFCF8" />
              <rect x="88" y="38" width="205" height="213" rx="12" stroke="#A6BCD6" stroke-width="2" stroke-dasharray="4 6" />
              <rect x="101" y="51" width="179" height="168" rx="9" fill="#DBE8F7" />
              <circle cx="242" cy="84" r="11" fill="#F7E6BA" />
              <path d="M101 188c37-30 64-30 91-5 31-27 59-23 88 4v23a9 9 0 0 1-9 9H110a9 9 0 0 1-9-9v-22Z" fill="#B5CBE5" />
              <path d="M141 218c-5-22 3-46 17-55h64c17 10 26 35 20 55H141Z" fill="#F8FAFD" stroke="#607D9E" stroke-width="3" />
              <path d="m149 120-3-39 31 20m47 0 29-20-4 41" fill="#FBF8F0" stroke="#607D9E" stroke-width="3" stroke-linejoin="round" />
              <ellipse cx="196" cy="137" rx="61" ry="49" fill="#FBF8F0" stroke="#607D9E" stroke-width="3" />
              <path d="m155 105 1-12 13 9m61 0 12-9-1 14" fill="#E6BBAA" />
              <path d="M167 134c3-6 8-6 11 0m36 0c3-6 8-6 11 0" stroke="#4C6685" stroke-width="3" stroke-linecap="round" />
              <path d="m191 143 5 4 5-4m-5 5v5m0 0c-4 4-9 4-12 0m12 0c4 4 9 4 12 0" stroke="#4C6685" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" />
              <ellipse cx="164" cy="148" rx="8" ry="4" fill="#EBC9B9" />
              <ellipse cx="228" cy="148" rx="8" ry="4" fill="#EBC9B9" />
              <path d="m145 143-16-3m16 11-16 3m118-11 16-3m-16 11 16 3" stroke="#7893AF" stroke-width="2" stroke-linecap="round" />
              <path d="M163 179c16 8 49 8 65-1" stroke="#8EABCC" stroke-width="7" stroke-linecap="round" />
              <rect x="178" y="191" width="36" height="23" rx="6" fill="#D5E4F4" />
              <path d="m190 204 4 4 7-8" stroke="#6489B7" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
              <path d="M149 235h83" stroke="#B2C6DD" stroke-width="4" stroke-linecap="round" />
            </g>
            <path d="M60 213c19-7 29-3 33 8" stroke="#91AED5" stroke-width="3" stroke-linecap="round" stroke-dasharray="4 6" />
            <circle cx="64" cy="161" r="4" fill="#E1B071" /><circle cx="308" cy="143" r="4" fill="#91AED5" />
          </svg>
        </div>
      </section>

      <div class="nest-service-strip">
        <span><ShoppingBag class="h-4 w-4" aria-hidden="true" />{{ t('nest.selfService') }}</span>
        <span><ClipboardCheck class="h-4 w-4" aria-hidden="true" />{{ t('nest.orderTracking') }}</span>
        <span><PackageCheck class="h-4 w-4" aria-hidden="true" />{{ t('nest.digitalDelivery') }}</span>
      </div>
    </template>

    <AnnouncementBanner v-if="appStore.config?.announcement" class="mb-7" :announcement="appStore.config.announcement" />
    <NestCatalog id="nest-products" @category-name="seoCategoryName = $event" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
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
onMounted(loadBanners)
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
