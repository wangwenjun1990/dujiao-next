<template>
  <section v-if="views.length || loadError" class="mb-5 space-y-4 rounded-2xl border bg-card p-5 text-foreground md:p-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-lg font-bold">{{ t('redemption.title') }}</h2>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('redemption.deliveryHint') }}</p>
        <p class="mt-1 font-mono text-xs text-muted-foreground">{{ orderNo }}</p>
      </div>
      <select v-if="views.length > 1" v-model.number="selected" :disabled="busy" :aria-label="t('redemption.voucher')" class="rounded-lg border bg-background px-3 py-2 text-sm">
        <option v-for="item in views" :key="item.index" :value="item.index">{{ t('redemption.voucherNumber', { number: item.index + 1 }) }}</option>
      </select>
    </div>

    <div v-if="loadError" role="alert" class="space-y-2 text-sm text-destructive">
      <p>{{ loadError }}</p>
      <Button variant="outline" size="sm" :disabled="busy" @click="load">{{ t('redemption.refresh') }}</Button>
    </div>

    <template v-if="view">
      <div v-if="view.plan" class="flex flex-wrap gap-x-6 gap-y-2 rounded-xl bg-secondary/50 p-4 text-sm">
        <p>{{ t('redemption.target') }}：<strong>{{ view.plan.name }}</strong></p>
        <p>{{ t('redemption.region') }}：{{ view.plan.region_name || view.plan.region_code }}</p>
      </div>

      <Button v-if="view.stage === 'available'" :disabled="busy || !view.can_submit" @click="act('start')">{{ t('redemption.activate') }}</Button>

      <form v-if="showCredential" class="space-y-3" @submit.prevent="act('check')">
        <p class="text-sm text-muted-foreground">{{ t('redemption.sessionHint') }}</p>
        <a v-if="view.credential_url" :href="view.credential_url" target="_blank" rel="noopener noreferrer" class="inline-block text-sm font-semibold text-primary underline">{{ t('redemption.openSession') }}</a>
        <label :for="inputId" class="block text-sm font-semibold">{{ t('redemption.sessionLabel') }}</label>
        <Textarea :id="inputId" v-model="credential" :disabled="busy" rows="5" autocomplete="off" autocapitalize="off" :spellcheck="false" :placeholder="t('redemption.sessionPlaceholder')" />
        <Button type="submit" :disabled="busy || !credential || !view.can_submit">{{ t('redemption.check') }}</Button>
        <Button type="button" variant="ghost" :disabled="busy || !view.can_submit" @click="act('start')">{{ t('redemption.restart') }}</Button>
      </form>

      <div v-if="canConfirm" class="space-y-4 rounded-xl border p-4">
        <h3 class="font-semibold">{{ t('redemption.confirmTitle') }}</h3>
        <dl class="grid gap-2 text-sm sm:grid-cols-2">
          <div><dt class="text-muted-foreground">{{ t('redemption.account') }}</dt><dd class="break-all font-semibold">{{ view.account?.account }}</dd></div>
          <div><dt class="text-muted-foreground">{{ t('redemption.current') }}</dt><dd>{{ view.account?.plan_label }} · {{ view.account?.subscription_status_label }}</dd></div>
          <div><dt class="text-muted-foreground">{{ t('redemption.target') }}</dt><dd>{{ view.plan?.name }}</dd></div>
          <div><dt class="text-muted-foreground">{{ t('redemption.region') }}</dt><dd>{{ view.plan?.region_name || view.plan?.region_code }}</dd></div>
        </dl>
        <p class="text-sm text-muted-foreground">{{ t('redemption.confirmHint') }}</p>
        <div class="flex flex-wrap gap-2">
          <Button :disabled="busy" @click="act('submit')">{{ t('redemption.confirm') }}</Button>
          <Button variant="outline" :disabled="busy" @click="changeAccount">{{ t('redemption.changeAccount') }}</Button>
        </div>
      </div>

      <div v-if="view.stage === 'submitting' || view.progress" aria-live="polite" class="space-y-3 rounded-xl bg-secondary/40 p-4">
        <h3 class="font-semibold" :class="view.progress?.status === 'succeeded' ? 'text-green-600' : ''">{{ progressTitle }}</h3>
        <p v-if="view.progress?.message" class="whitespace-pre-wrap text-sm">{{ view.progress.message }}</p>
        <p v-if="view.progress?.order_no" class="font-mono text-xs text-muted-foreground">{{ view.progress.order_no }}</p>
        <progress v-if="shouldPollRedemption(view)" class="h-2 w-full" :value="view.progress?.progress_percent || 0" max="100" :aria-label="t('redemption.progress')" />
        <ol v-if="view.progress?.steps?.length" class="space-y-1 text-sm text-muted-foreground">
          <li v-for="step in view.progress.steps" :key="step.index">{{ step.index }}. {{ step.label }} <span v-if="step.status === 'done'">✓</span></li>
        </ol>
        <p v-if="view.stage === 'complete' && view.progress?.status !== 'succeeded'" class="text-sm text-muted-foreground">{{ t('redemption.resultHint') }}</p>
        <Button variant="outline" size="sm" :disabled="busy" @click="refresh()">{{ t('redemption.refresh') }}</Button>
        <Button v-if="canRetryRedemption(view)" :disabled="busy" @click="act('start')">{{ t('redemption.retry') }}</Button>
      </div>

      <form v-if="view.stage === 'submitting'" class="space-y-3" @submit.prevent="act('submit')">
        <p class="text-sm text-muted-foreground">{{ t('redemption.recoverHint') }}</p>
        <label :for="inputId" class="block text-sm font-semibold">{{ t('redemption.sessionLabel') }}</label>
        <Textarea :id="inputId" v-model="credential" :disabled="busy" autocomplete="off" :spellcheck="false" rows="4" />
        <Button variant="outline" :disabled="busy || !credential || !view.can_submit" type="submit">{{ t('redemption.recover') }}</Button>
      </form>
      <p v-if="!view.can_submit" class="text-sm text-muted-foreground">{{ t('redemption.unavailable') }}</p>
      <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
      <p v-if="busy" role="status" class="text-sm text-muted-foreground">{{ t('redemption.working') }}</p>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { redemptionAPI } from '@/api/order'
import type { RedemptionView } from '@/api/redemptionTypes'
import { canConfirmRedemption, canRetryRedemption, shouldPollRedemption, validRedemptionCredential } from '@/utils/redemptionState'

const props = defineProps<{ orderNo: string; guestAuth?: { email: string; order_password: string } }>()
const { t } = useI18n()
const inputId = useId()
const views = ref<RedemptionView[]>([])
const selected = ref(0)
const view = computed(() => views.value.find(item => item.index === selected.value))
const credential = ref('')
const checkedCredential = ref('')
const busy = ref(false)
const error = ref('')
const loadError = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let stopped = false
let pollErrors = 0
const canConfirm = computed(() => canConfirmRedemption(view.value, credential.value, checkedCredential.value))
const showCredential = computed(() => !!view.value && ['credential', 'confirm'].includes(view.value.stage) && !canConfirm.value)
const progressTitle = computed(() => {
  const status = view.value?.progress?.status
  if (status && ['succeeded', 'failed', 'already_active', 'canceled'].includes(status)) return t(`redemption.status.${status}`)
  return t(view.value?.stage === 'submitting' ? 'redemption.unknown' : 'redemption.processing')
})

function clearTimer() { if (timer) clearTimeout(timer); timer = undefined }
function schedule() {
  clearTimer()
  if (!stopped && pollErrors < 3 && shouldPollRedemption(view.value)) timer = setTimeout(() => refresh(false), 2000)
}
function update(next: RedemptionView) {
  const index = views.value.findIndex(item => item.index === next.index)
  if (index >= 0) views.value[index] = next
}
async function load() {
  try {
    const result = await redemptionAPI.list(props.orderNo, props.guestAuth)
    if (stopped) return
    const firstLoad = views.value.length === 0
    views.value = result.data.data
    loadError.value = ''
    if (firstLoad || !views.value.some(item => item.index === selected.value)) {
      selected.value = views.value.find(shouldPollRedemption)?.index ?? views.value[0]?.index ?? 0
    }
    schedule()
  } catch (err) { if (!stopped) loadError.value = (err as Error).message }
}
async function refresh(manual = true) {
  if (!view.value || busy.value || stopped) return
  clearTimer()
  busy.value = true
  if (manual) { error.value = ''; pollErrors = 0 }
  try {
    const result = await redemptionAPI.execute(props.orderNo, selected.value, 'status', '', props.guestAuth)
    if (!stopped) { update(result.data.data); error.value = ''; pollErrors = 0 }
  } catch (err) { if (!stopped) { error.value = (err as Error).message; pollErrors++ } }
  finally { busy.value = false; schedule() }
}
async function act(action: 'start' | 'check' | 'submit') {
  if (busy.value || !view.value) return
  if (action !== 'start' && !validRedemptionCredential(credential.value)) { error.value = t('redemption.invalidSession'); return }
  if (action === 'submit' && view.value.stage !== 'submitting' && !canConfirm.value) return
  clearTimer()
  busy.value = true
  error.value = ''
  pollErrors = 0
  const originalCredential = credential.value
  try {
    const result = await redemptionAPI.execute(props.orderNo, selected.value, action, originalCredential, props.guestAuth)
    if (stopped) return
    update(result.data.data)
    if (action === 'check') checkedCredential.value = originalCredential
    if (action === 'start' || action === 'submit') { credential.value = ''; checkedCredential.value = '' }
  } catch (err) {
    if (!stopped) {
      error.value = (err as Error).message
      if (action === 'check') checkedCredential.value = ''
      // Reload the durable claim after an uncertain response. Never auto-submit.
      if (action === 'submit') await load()
    }
  } finally { busy.value = false; schedule() }
}
function changeAccount() { checkedCredential.value = ''; credential.value = ''; error.value = '' }
watch(selected, () => { changeAccount(); pollErrors = 0; schedule() })
watch(() => props.orderNo, () => { clearTimer(); views.value = []; changeAccount(); void load() }, { immediate: true })
onBeforeUnmount(() => { stopped = true; clearTimer(); credential.value = ''; checkedCredential.value = '' })
</script>
