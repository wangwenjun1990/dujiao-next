<template>
  <div class="luma-home nest-container pb-16 pt-24">
    <section class="luma-hero">
      <div class="luma-hero-glow luma-hero-glow-one" aria-hidden="true"></div>
      <div class="luma-hero-glow luma-hero-glow-two" aria-hidden="true"></div>
      <div class="luma-hero-copy">
        <p class="luma-kicker"><span></span>{{ brandSiteName }}</p>
        <h1>{{ heroTitle }}</h1>
        <p class="luma-hero-description">{{ heroDescription }}</p>
        <div class="mt-7 flex flex-wrap gap-3">
          <button type="button" class="nest-button" @click="browseProducts">{{ t('nav.products') }}<ArrowRight class="h-4 w-4" aria-hidden="true" /></button>
          <RouterLink to="/guest/orders" class="luma-secondary"><ClipboardList class="h-4 w-4" aria-hidden="true" />{{ t('navbar.guestOrders') }}</RouterLink>
        </div>
      </div>
      <div class="luma-orbit" aria-hidden="true">
        <div class="luma-orbit-ring luma-orbit-ring-one"></div>
        <div class="luma-orbit-ring luma-orbit-ring-two"></div>
        <div class="luma-orbit-core"><Sparkles class="h-8 w-8" /></div>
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
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ClipboardCheck, ClipboardList, PackageCheck, ShoppingBag, Sparkles } from 'lucide-vue-next'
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
const heroTitle = computed(() => brandSiteName.value)
const heroDescription = computed(() => brandDescription.value || t('home.latest.description'))

usePageSeo({ canonicalPath: () => route.path })

const browseProducts = () => document.getElementById('luma-products')?.scrollIntoView({ behavior: 'smooth' })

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
.luma-hero { position: relative; display: flex; min-height: 430px; align-items: center; overflow: hidden; border: 1px solid #ffffff12; border-radius: 30px; background: radial-gradient(circle at 75% 15%, #24483f 0, transparent 34%), linear-gradient(135deg, #17212d 0%, #10161f 58%, #0c1117 100%); box-shadow: 0 24px 90px #00000045; }
.luma-hero-copy { position: relative; z-index: 2; max-width: 650px; padding: 62px 68px; }
.luma-kicker { display: flex; align-items: center; gap: 9px; color: var(--ui-accent); font-size: 11px; font-weight: 700; letter-spacing: .18em; text-transform: uppercase; }
.luma-kicker span { width: 7px; height: 7px; border-radius: 999px; background: var(--ui-accent); box-shadow: 0 0 18px var(--ui-accent); }
.luma-hero h1 { max-width: 10ch; margin-top: 20px; color: #f6fbff; font-size: clamp(42px, 7vw, 78px); font-weight: 760; letter-spacing: -.075em; line-height: .98; }
.luma-hero-description { max-width: 480px; margin-top: 22px; color: #aab7c8; font-size: 15px; line-height: 1.8; }
.luma-secondary { display: inline-flex; min-height: 42px; align-items: center; gap: 8px; border: 1px solid #ffffff1c; border-radius: 999px; padding: 10px 17px; color: #c5d0de; font-size: 14px; transition: background 180ms, border-color 180ms; }
.luma-secondary:hover { border-color: #8df4d055; background: #8df4d012; }
.luma-orbit { position: absolute; right: 4%; top: 50%; width: min(42vw, 430px); aspect-ratio: 1; transform: translateY(-50%); }
.luma-orbit-ring { position: absolute; inset: 10%; border: 1px solid #8df4d035; border-radius: 50%; transform: rotate(-24deg) skewX(-12deg); }
.luma-orbit-ring-one { box-shadow: 0 0 80px #8df4d012 inset, 0 0 50px #8df4d012; }
.luma-orbit-ring-two { inset: 22%; transform: rotate(34deg) skewX(18deg); border-color: #b695ff40; }
.luma-orbit-core { position: absolute; left: 50%; top: 50%; display: grid; width: 90px; height: 90px; place-items: center; border: 1px solid #ffffff38; border-radius: 28px; background: linear-gradient(145deg, #8df4d0, #b695ff); color: #10161f; box-shadow: 0 0 70px #8df4d070; transform: translate(-50%, -50%) rotate(12deg); }
.luma-hero-glow { position: absolute; width: 240px; height: 240px; border-radius: 50%; filter: blur(60px); opacity: .28; }
.luma-hero-glow-one { right: 16%; top: 9%; background: #8df4d0; }
.luma-hero-glow-two { right: 3%; bottom: -28%; background: #a879ff; }
.luma-trust-strip { display: flex; justify-content: center; flex-wrap: wrap; gap: 22px 54px; padding: 26px 0 46px; color: #8999ad; }
.luma-trust-strip span { display: inline-flex; align-items: center; gap: 8px; font-size: 12px; }
.luma-products-section { padding-top: 12px; }
.luma-section-heading { display: flex; align-items: end; justify-content: space-between; gap: 20px; margin-bottom: 24px; }
.luma-section-heading h2 { margin-top: 8px; color: #f4f8fc; font-size: clamp(28px, 4vw, 44px); letter-spacing: -.055em; }
.luma-section-heading > p { max-width: 330px; color: #8290a3; font-size: 13px; line-height: 1.7; text-align: right; }
@media (max-width: 800px) { .luma-hero { min-height: 520px; } .luma-hero-copy { max-width: 100%; padding: 42px 28px; align-self: start; } .luma-orbit { right: -10%; top: auto; bottom: -16%; width: 320px; transform: none; } .luma-section-heading { align-items: start; flex-direction: column; } .luma-section-heading > p { text-align: left; } }
@media (max-width: 500px) { .luma-home { padding-inline: 16px; } .luma-hero { border-radius: 24px; } .luma-hero h1 { font-size: 50px; } .luma-trust-strip { justify-content: flex-start; gap: 14px 22px; padding-bottom: 34px; } }
</style>
