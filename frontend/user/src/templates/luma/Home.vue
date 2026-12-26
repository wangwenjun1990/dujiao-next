<template>
  <div class="luma-home nest-container pb-16 pt-24">
    <section class="luma-hero">
      <div class="luma-hero-copy">
        <p class="luma-kicker"><span></span>{{ brandSiteName }}</p>
        <h1><span>{{ t('luma.ai') }}</span> {{ t('luma.subscription') }}</h1>
        <p class="luma-hero-description">{{ t('luma.description') }}</p>
        <div class="luma-actions">
          <button type="button" class="nest-button" @click="browseProducts">
            {{ t('luma.choosePlan') }}<ArrowRight class="h-4 w-4" aria-hidden="true" />
          </button>
          <RouterLink to="/guest/orders" class="luma-secondary">
            <ClipboardList class="h-4 w-4" aria-hidden="true" />{{ t('navbar.guestOrders') }}
          </RouterLink>
        </div>
      </div>
    </section>

    <section class="luma-trust-strip" :aria-label="t('nav.products')">
      <span><ShoppingBag class="h-4 w-4" aria-hidden="true" />{{ t('nest.selfService') }}</span>
      <span><ClipboardCheck class="h-4 w-4" aria-hidden="true" />{{ t('nest.orderTracking') }}</span>
      <span><PackageCheck class="h-4 w-4" aria-hidden="true" />{{ t('nest.digitalDelivery') }}</span>
    </section>

    <AnnouncementModal
      v-if="activeAnnouncement"
      :announcement="activeAnnouncement"
      :visible="announcementVisible"
      @update:visible="announcementVisible = $event"
    />

    <section id="luma-products" class="luma-products-section">
      <div class="luma-section-heading">
        <div>
          <p class="luma-kicker">{{ t('nav.products') }}</p>
          <h2>{{ t('nest.catalogTitle') }}</h2>
        </div>
        <p>{{ brandDescription }}</p>
      </div>
      <NestCatalog @category-name="seoCategoryName = $event" />
    </section>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ClipboardCheck, ClipboardList, PackageCheck, ShoppingBag } from 'lucide-vue-next'
import AnnouncementModal from '../../components/AnnouncementModal.vue'
import NestCatalog from '../nest/components/NestCatalog.vue'
import { useAppStore } from '../../stores/app'
import { useFooterConfig } from '../../composables/useFooterConfig'
import { useAnnouncement, type HomeAnnouncement } from '../../composables/useAnnouncement'
import { usePageSeo } from '../../composables/usePageSeo'
import { useRoute } from 'vue-router'

const { t } = useI18n()
const appStore = useAppStore()
const route = useRoute()
const { brandSiteName, brandDescription } = useFooterConfig()
const { shouldShow } = useAnnouncement()
const activeAnnouncement = ref<HomeAnnouncement | null>(null)
const announcementVisible = ref(false)
const seoCategoryName = ref('')

usePageSeo({ canonicalPath: () => route.path })

const browseProducts = () => {
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  document.getElementById('luma-products')?.scrollIntoView({ behavior: reducedMotion ? 'instant' : 'smooth' })
}

const showAnnouncementIfNeeded = () => {
  const announcement = appStore.config?.announcement as HomeAnnouncement | undefined
  if (announcement && shouldShow(announcement)) {
    activeAnnouncement.value = announcement
    announcementVisible.value = true
  }
}

onMounted(async () => {
  await appStore.loadConfig()
  showAnnouncementIfNeeded()
})
</script>

<style scoped>
.luma-home { position: relative; }
.luma-hero {
  display: flex;
  align-items: center;
  min-height: clamp(330px, 32vw, 380px);
  padding: 44px clamp(32px, 5vw, 60px);
  border: 1px solid #ffffff14;
  border-radius: 30px;
  background: #060e1b url('./assets/dawn.webp') center / cover no-repeat;
  box-shadow: 0 20px 56px #0003;
}
.luma-hero-copy { max-width: 54%; overflow-wrap: anywhere; }
.luma-kicker { display: flex; align-items: center; gap: 9px; color: var(--ui-accent); font-size: 11px; font-weight: 700; letter-spacing: .18em; text-transform: uppercase; }
.luma-kicker span { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--ui-accent); box-shadow: 0 0 14px #8df4d0a6; }
.luma-hero .luma-kicker { font-size: 13px; }
.luma-hero h1 {
  margin-top: 18px;
  color: #f6fbff;
  font-size: clamp(42px, 5.6vw, 70px);
  font-weight: 750;
  line-height: 1.14;
  letter-spacing: -.04em;
}
.luma-hero h1 span { color: var(--ui-accent); }
.luma-hero h1:lang(en) { font-size: clamp(34px, 4.6vw, 58px); }
.luma-hero-description { margin-top: 16px; color: #c0cede; font-size: 16px; line-height: 1.65; text-wrap: balance; }
.luma-actions { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 30px; }
.luma-actions > * { min-height: 46px; padding: 10px 22px; }
.luma-secondary {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border: 1px solid #ffffff38;
  border-radius: 999px;
  background: #0c1728ad;
  color: #e1eaf5;
  font-size: 14px;
  transition: background 180ms, border-color 180ms;
}
.luma-secondary:hover { border-color: #8df4d080; background: #142c35; }
.luma-trust-strip { display: flex; justify-content: center; flex-wrap: wrap; gap: 22px 54px; padding: 26px 0 46px; color: #8999ad; }
.luma-trust-strip span { display: inline-flex; align-items: center; gap: 8px; font-size: 12px; }
.luma-products-section { padding-top: 12px; scroll-margin-top: 80px; }
.luma-section-heading { display: flex; align-items: end; justify-content: space-between; gap: 20px; margin-bottom: 24px; }
.luma-section-heading h2 { margin-top: 8px; color: #f4f8fc; font-size: clamp(28px, 4vw, 44px); letter-spacing: -.055em; }
.luma-section-heading > p { max-width: 330px; color: #8290a3; font-size: 13px; line-height: 1.7; text-align: right; }
@media (max-width: 800px) {
  .luma-actions > * { padding-inline: 15px; }
  .luma-section-heading { align-items: start; flex-direction: column; }
  .luma-section-heading > p { text-align: left; }
}
@media (max-width: 699px) {
  .luma-hero {
    align-items: start;
    min-height: 400px;
    padding: 32px clamp(20px, 6vw, 36px) 176px;
    border-radius: 24px;
    background-image: url('./assets/dawn-mobile.webp');
    background-position: 70% 70%;
  }
  .luma-hero-copy { max-width: 100%; }
  .luma-hero h1 { margin-top: 14px; font-size: clamp(38px, 11vw, 54px); }
  .luma-hero h1:lang(en) { font-size: clamp(28px, 8.4vw, 46px); }
  .luma-hero-description { margin-top: 12px; font-size: 14px; }
  .luma-actions { gap: 10px; margin-top: 22px; }
  .luma-actions > * { min-height: 44px; }
}
@media (max-width: 500px) {
  .luma-home { padding-inline: 16px; }
  .luma-trust-strip { justify-content: flex-start; gap: 14px 22px; padding-bottom: 34px; }
}
@media (max-width: 379px) {
  .luma-actions > * { gap: 5px; padding-inline: 11px; font-size: 13px; }
  .luma-actions:lang(en) svg { display: none; }
}
</style>
