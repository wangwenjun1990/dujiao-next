<template>
  <div class="nest-scope">
    <Navbar />
    <main class="min-w-0 flex-1 pb-14 lg:pb-0"><slot /></main>
    <Footer />
    <BackToTop />
    <MobileBottomNav />
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import Navbar from '../../../components/Navbar.vue'
import Footer from '../../../components/Footer.vue'
import BackToTop from '../../../components/BackToTop.vue'
import MobileBottomNav from '../../../components/MobileBottomNav.vue'
import '../styles/nest.css'

// Teleport 到 body 的购买弹窗、语言菜单也使用当前模板的令牌。
onMounted(() => document.body.classList.add('nest-tokens'))
onUnmounted(() => document.body.classList.remove('nest-tokens'))
</script>
