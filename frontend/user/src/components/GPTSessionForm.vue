<template>
  <form v-if="isSubmitted || (isGPTOrder && ['paid', 'fulfilling'].includes(order.status))" class="mb-5 rounded-xl border border-primary/30 bg-card p-5" @submit.prevent="submit">
    <h2 class="mb-2 text-lg font-semibold">{{ t('gptSession.title') }}</h2>
    <p v-if="!isSubmitted" class="mb-4 text-sm text-muted-foreground">{{ t('gptSession.description') }}</p>
    <p v-else-if="!submitting && !error" role="status" class="mb-4 text-sm text-muted-foreground">
      {{ t('gptSession.submittedHint') }}
    </p>
    <div v-if="!isSubmitted" class="mb-4 rounded-md bg-muted/50 p-3 text-sm">
      <a href="https://chatgpt.com/api/auth/session" target="_blank" rel="noopener noreferrer" class="font-semibold text-primary underline underline-offset-4">{{ t('gptSession.openChatGPT') }}</a>
      <p class="mt-1 text-muted-foreground">{{ t('gptSession.openChatGPTHint') }}</p>
    </div>
    <template v-if="!isSubmitted">
      <label class="mb-1 block text-sm font-medium" for="gpt-session-json">{{ t('gptSession.session') }}</label>
      <textarea id="gpt-session-json" v-model="sessionText" required rows="7" class="mb-4 w-full rounded-md border bg-background p-3 font-mono text-xs" autocomplete="off" />
    </template>
    <div v-if="error" class="mb-3 text-sm text-destructive">{{ error }}</div>
    <Button type="submit" :disabled="submitting || isSubmitted"
      :class="{ 'disabled:bg-gray-200 disabled:text-gray-700 disabled:opacity-100 dark:disabled:bg-gray-700 dark:disabled:text-gray-200': isSubmitted }">
      {{ submitting ? t('gptSession.submitting') : isSubmitted ? t('gptSession.submitted') : t('gptSession.submit') }}
    </Button>
  </form>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { guestOrderAPI, userOrderAPI } from '../api'
import { hasSubmittedGPTSession, isGPTSessionOrder } from '../utils/gptSessionOrder'
import { Button } from './ui/button'

const props = defineProps<{ order: any; guest?: boolean; guestAuth?: { email: string; order_password: string } }>()
const emit = defineEmits<{ submitted: [] }>()
const { t } = useI18n()
const sessionText = ref('')
const submitting = ref(false)
const submittedOrderNo = ref<string | null>(null)
const error = ref('')

const isGPTOrder = computed(() => isGPTSessionOrder(props.order))
const isSubmitted = computed(() =>
  (submittedOrderNo.value !== null && submittedOrderNo.value === props.order.order_no) ||
  hasSubmittedGPTSession(props.order)
)

const submit = async () => {
  if (submitting.value || isSubmitted.value) return
  error.value = ''
  let session: unknown
  try {
    session = JSON.parse(sessionText.value)
    if (!session || typeof session !== 'object' || Array.isArray(session)) throw new Error('invalid')
  } catch {
    error.value = t('gptSession.invalid')
    return
  }
  submitting.value = true
  try {
    const payload = { session_json: session }
    const orderNo = props.order.order_no
    if (props.guest) {
      await guestOrderAPI.submitGPTSession(orderNo, payload, props.guestAuth || { email: '', order_password: '' })
    } else {
      await userOrderAPI.submitGPTSession(orderNo, payload)
    }
    submittedOrderNo.value = orderNo
    sessionText.value = ''
  } catch {
    error.value = t('gptSession.failedOnce')
  } finally {
    submitting.value = false
    emit('submitted')
  }
}
</script>
