<template>
  <div class="nest-container pb-14 pt-24">
    <AnnouncementBanner v-if="appStore.config?.announcement" class="mb-5" :announcement="appStore.config.announcement" />
    <h1 class="sr-only">{{ t('nav.products') }}</h1>
    <NestCatalog home-route-name="products" @category-name="seoCategoryName = $event" />
  </div>
</template>

<script setup lang="ts">
import AnnouncementBanner from '../../components/AnnouncementBanner.vue'
import { useAppStore } from '../../stores/app'
import { ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { usePageSeo } from '../../composables/usePageSeo'
import NestCatalog from './components/NestCatalog.vue'

const appStore = useAppStore()
const { t } = useI18n()
const route = useRoute()
const seoCategoryName = ref('')
usePageSeo({
  canonicalPath: () => route.path,
  title: () => seoCategoryName.value || t('nav.products'),
})
</script>
