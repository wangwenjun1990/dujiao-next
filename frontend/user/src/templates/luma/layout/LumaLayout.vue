<template>
  <div class="nest-scope luma-scope">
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
import '../../nest/styles/nest.css'
import '../styles/luma.css'

watchEffect((cleanup) => {
  document.body.classList.add('luma-tokens')
  cleanup(() => document.body.classList.remove('luma-tokens'))
})
</script>
