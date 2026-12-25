<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{
  options: { id: number; label: string; price: string; selected: boolean; disabled: boolean }[]
  disabled: boolean
}>()
const emit = defineEmits<{ select: [id: number] }>()
const { t } = useI18n()
</script>

<template>
  <fieldset v-if="options.length" :disabled="disabled" class="mb-5 space-y-2">
    <legend class="mb-2 text-sm font-semibold">{{ t('checkout.gptRegion') }}</legend>
    <label v-for="option in options" :key="option.id"
      class="flex items-center gap-2 rounded-lg border p-3 text-sm"
      :class="[option.selected ? 'border-primary bg-secondary' : 'border-border', option.disabled ? 'opacity-50' : 'cursor-pointer']">
      <input type="radio" name="gpt-sku" :checked="option.selected" :disabled="option.disabled" @change="emit('select', option.id)" />
      <span class="flex-1">{{ option.label }}</span>
      <span class="font-medium tabular-nums">{{ option.disabled ? t('cart.stockOut') : option.price }}</span>
    </label>
  </fieldset>
</template>
