<template>
  <div class="nest-scope" :class="{ 'mint-scope': mint }">
    <Navbar />
    <main class="min-w-0 flex-1 pb-14 lg:pb-0"><slot /></main>
    <Footer />
    <BackToTop />
    <MobileBottomNav />
  </div>
</template>

<script setup lang="ts">
import { watchEffect } from 'vue'
import Navbar from '../../../components/Navbar.vue'
import Footer from '../../../components/Footer.vue'
import BackToTop from '../../../components/BackToTop.vue'
import MobileBottomNav from '../../../components/MobileBottomNav.vue'
import '../styles/nest.css'
import '../styles/mint.css'

const props = defineProps<{ mint: boolean }>()
// Teleport 到 body 的购买弹窗、语言菜单也使用当前模板的令牌。
watchEffect((cleanup) => {
  document.body.classList.add('nest-tokens')
  document.body.classList.toggle('mint-tokens', props.mint)
  cleanup(() => document.body.classList.remove('nest-tokens', 'mint-tokens'))
})
</script>
