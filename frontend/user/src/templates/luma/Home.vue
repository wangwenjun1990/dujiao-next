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
      <div class="luma-visual" aria-hidden="true">
        <div class="luma-sky"></div>
        <div class="luma-moon"><span></span></div>
        <div class="luma-stars luma-stars-one"></div>
        <div class="luma-stars luma-stars-two"></div>
        <div class="luma-mountain luma-mountain-back"></div>
        <div class="luma-mountain luma-mountain-front"></div>
        <div class="luma-water"></div>
        <div class="luma-water-glow"></div>
        <div class="luma-visual-caption"><Sparkles /><span>quietly<br />in motion</span></div>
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
.luma-visual { position: absolute; right: 3%; top: 50%; width: min(38vw, 390px); height: 300px; overflow: hidden; border-radius: 28px; background: linear-gradient(180deg, #17253a 0%, #111a2c 55%, #0d1521 100%); box-shadow: 0 25px 70px #00000045; transform: translateY(-50%); }
.luma-sky { position: absolute; inset: 0; background: radial-gradient(circle at 67% 25%, #8df4d020 0, transparent 25%), linear-gradient(150deg, transparent 40%, #a879ff12 75%, transparent); }
.luma-moon { position: absolute; top: 37px; right: 74px; width: 82px; height: 82px; border-radius: 50%; background: #dffcf2; box-shadow: 0 0 34px #b6ffe76e, 0 0 90px #8df4d026; }
.luma-moon::after { position: absolute; inset: 8px -4px 2px 9px; border-radius: 50%; background: #17253a; content: ''; }
.luma-moon span { position: absolute; z-index: 1; top: 22px; left: 22px; width: 8px; height: 8px; border-radius: 50%; background: #b5e7d4; box-shadow: 19px 22px 0 2px #b5e7d433, 35px 4px 0 1px #b5e7d433; }
.luma-stars { position: absolute; width: 2px; height: 2px; border-radius: 50%; background: #d8fff3; box-shadow: 28px 20px #d8fff3, 70px -8px #d8fff3, 106px 34px #b695ff, 143px 2px #d8fff3, 194px 39px #d8fff3, 239px 8px #b695ff, 276px 48px #d8fff3; opacity: .8; }
.luma-stars-one { top: 53px; left: 34px; }.luma-stars-two { top: 115px; left: 18px; transform: scale(.7); opacity: .5; }
.luma-mountain { position: absolute; right: -8%; bottom: 58px; width: 118%; height: 150px; clip-path: polygon(0 100%, 15% 59%, 26% 76%, 42% 28%, 54% 61%, 67% 42%, 78% 72%, 91% 48%, 100% 76%, 100% 100%); }
.luma-mountain-back { background: linear-gradient(150deg, #30405b, #1d2940); opacity: .8; transform: scale(1.03); }
.luma-mountain-front { bottom: 32px; height: 128px; background: linear-gradient(150deg, #172337, #0b1320); }
.luma-water { position: absolute; right: -10%; bottom: -1px; left: -10%; height: 72px; background: linear-gradient(180deg, #132337cc, #0b131f); clip-path: polygon(0 30%, 16% 22%, 31% 35%, 48% 20%, 64% 32%, 81% 18%, 100% 28%, 100% 100%, 0 100%); }
.luma-water-glow { position: absolute; right: 66px; bottom: 24px; width: 83px; height: 34px; border-radius: 50%; background: #8df4d026; filter: blur(9px); }
.luma-visual-caption { position: absolute; bottom: 25px; left: 25px; display: flex; align-items: center; gap: 8px; color: #d8e9e5; font: 600 9px/1.35 ui-monospace, SFMono-Regular, Menlo, monospace; letter-spacing: .12em; text-transform: uppercase; }
.luma-visual-caption svg { width: 17px; height: 17px; color: var(--ui-accent); filter: drop-shadow(0 0 8px #8df4d080); }
.luma-hero-glow { position: absolute; width: 240px; height: 240px; border-radius: 50%; filter: blur(60px); opacity: .28; }
.luma-hero-glow-one { right: 16%; top: 9%; background: #8df4d0; }
.luma-hero-glow-two { right: 3%; bottom: -28%; background: #a879ff; }
.luma-trust-strip { display: flex; justify-content: center; flex-wrap: wrap; gap: 22px 54px; padding: 26px 0 46px; color: #8999ad; }
.luma-trust-strip span { display: inline-flex; align-items: center; gap: 8px; font-size: 12px; }
.luma-products-section { padding-top: 12px; }
.luma-section-heading { display: flex; align-items: end; justify-content: space-between; gap: 20px; margin-bottom: 24px; }
.luma-section-heading h2 { margin-top: 8px; color: #f4f8fc; font-size: clamp(28px, 4vw, 44px); letter-spacing: -.055em; }
.luma-section-heading > p { max-width: 330px; color: #8290a3; font-size: 13px; line-height: 1.7; text-align: right; }
@media (max-width: 800px) { .luma-hero { min-height: 520px; } .luma-hero-copy { max-width: 100%; padding: 42px 28px; align-self: start; } .luma-visual { right: -3%; top: auto; bottom: -7%; width: 290px; height: 220px; border-radius: 22px; transform: none; } .luma-moon { top: 29px; right: 55px; width: 62px; height: 62px; } .luma-mountain { bottom: 42px; height: 112px; } .luma-mountain-front { bottom: 24px; height: 98px; } .luma-water { height: 54px; } .luma-visual-caption { bottom: 18px; left: 18px; } .luma-section-heading { align-items: start; flex-direction: column; } .luma-section-heading > p { text-align: left; } }
@media (max-width: 500px) { .luma-home { padding-inline: 16px; } .luma-hero { border-radius: 24px; } .luma-hero h1 { font-size: 50px; } .luma-trust-strip { justify-content: flex-start; gap: 14px 22px; padding-bottom: 34px; } }
</style>
