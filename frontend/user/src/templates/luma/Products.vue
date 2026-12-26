<template>
  <div class="nest-container pb-14 pt-24">
    <h1 class="sr-only">{{ t('nav.products') }}</h1>
    <NestCatalog home-route-name="products" @category-name="seoCategoryName = $event" />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { usePageSeo } from '../../composables/usePageSeo'
import NestCatalog from '../nest/components/NestCatalog.vue'

const { t } = useI18n()
const route = useRoute()
const seoCategoryName = ref('')
usePageSeo({ canonicalPath: () => route.path, title: () => seoCategoryName.value || t('nav.products') })
</script>
