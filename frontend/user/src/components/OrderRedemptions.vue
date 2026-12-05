<template>
  <VoucherRedemption
    v-for="leaf in leaves"
    :key="leaf.order_no"
    :order-no="leaf.order_no"
    :guest-auth="guestAuth"
  />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import VoucherRedemption from './VoucherRedemption.vue'

interface OrderSource {
  order_no: string
  fulfillment?: unknown
  children?: OrderSource[]
}
const props = defineProps<{ order: OrderSource; guestAuth?: { email: string; order_password: string } }>()
const leaves = computed(() => {
  const orders = props.order.children?.length ? props.order.children : [props.order]
  return orders.filter(order => !!order.fulfillment)
})
</script>
