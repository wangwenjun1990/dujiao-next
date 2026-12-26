<script setup lang="ts">
import { MultiSelect } from '@/components/ui/multi-select'
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Pencil, Plus, Wallet, Trash2 } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type { AdminGPTCard, AdminGPTCardPendingReservation } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import TableSkeleton from '@/components/TableSkeleton.vue'
import { confirmAction } from '@/utils/confirm'
import { notifyError, notifySuccess } from '@/utils/notify'

const { t } = useI18n()
const regionLabel = (code: string) => t('admin.products.form.gptRegion' + code)
const regionOptions = computed(() => ['PH', 'CL', 'US', 'EG'].map(value => ({ value, label: regionLabel(value) })))
const cards = ref<AdminGPTCard[]>([])
const pendingReservations = ref<AdminGPTCardPendingReservation[]>([])
const reconcileAmounts = reactive<Record<number, string>>({})
const loading = ref(true)
const saving = ref(false)
const exchangeRate = ref('')
const safetyReserve = ref('')
const exchangeRateSaving = ref(false)
const showModal = ref(false)
const editing = ref<AdminGPTCard | null>(null)
const balanceEditing = ref<AdminGPTCard | null>(null)
const balanceValue = ref('')
const form = reactive({
  name: '',
  number: '',
  exp_month: '',
  exp_year: '',
  cvc: '',
  max_uses: 1,
  enabled: true,
  sort_order: 0,
  supported_regions: [] as string[],
})

const resetForm = () => Object.assign(form, {
  name: '',
  number: '',
  exp_month: '',
  exp_year: '',
  cvc: '',
  max_uses: 1,
  enabled: true,
  sort_order: 0,
  supported_regions: [],
})

const loadCards = async () => {
  loading.value = true
  try {
    const response = await adminAPI.getGPTCards()
    cards.value = Array.isArray(response.data?.data) ? response.data.data as AdminGPTCard[] : []
  } catch (error: any) {
    notifyError(error?.response?.data?.message || error?.message)
  } finally {
    loading.value = false
  }
}

const loadExchangeRate = async () => {
  try {
    const response = await adminAPI.getGPTCardExchangeRate()
    safetyReserve.value = String(response.data?.data?.safety_reserve_usdt ?? '')
    exchangeRate.value = String(response.data?.data?.cny_per_usdt || '')
  } catch (error: any) {
    notifyError(error?.response?.data?.message || error?.message)
  }
}

const saveExchangeRate = async () => {
  const value = Number(exchangeRate.value)
  if (!Number.isFinite(value) || value <= 0 || !safetyReserve.value.trim() || !Number.isFinite(Number(safetyReserve.value)) || Number(safetyReserve.value) < 0) {
    notifyError(t('gptCardExchangeRate.validation'))
    return
  }
  exchangeRateSaving.value = true
  try {
    await adminAPI.updateGPTCardExchangeRate(exchangeRate.value.trim(), safetyReserve.value.trim())
    notifySuccess(t('gptCardExchangeRate.saveSuccess'))
    await loadExchangeRate()
  } catch (error: any) {
    notifyError(error?.response?.data?.message || error?.message)
  } finally {
    exchangeRateSaving.value = false
  }
}

const loadPendingReservations = async () => {
  try {
    const response = await adminAPI.getPendingGPTCardReservations()
    pendingReservations.value = Array.isArray(response.data?.data) ? response.data.data as AdminGPTCardPendingReservation[] : []
    pendingReservations.value.forEach((reservation) => {
      reconcileAmounts[reservation.procurement_order_id] ??= reservation.expected_charge_usdt
    })
  } catch (error: any) {
    notifyError(error?.response?.data?.message || error?.message)
  }
}

const openCreate = () => {
  editing.value = null
  resetForm()
  showModal.value = true
}

const openEdit = async (card: AdminGPTCard) => {
	let detail = card
	try {
		const response = await adminAPI.getGPTCard(card.id)
		if (response.data?.data) detail = response.data.data as AdminGPTCard
	} catch (error: any) {
		notifyError(error?.response?.data?.message || error?.message)
		return
	}
	editing.value = detail
  resetForm()
  Object.assign(form, {
		name: detail.name,
		max_uses: detail.max_uses,
		enabled: detail.enabled,
		sort_order: detail.sort_order,
		supported_regions: [...(detail.supported_regions || [])],
  })
  showModal.value = true
}

const closeModal = () => {
  showModal.value = false
  editing.value = null
  resetForm()
}

const validCredentials = () => {
  const anyCredential = Boolean(form.number.trim() || form.exp_month.trim() || form.exp_year.trim() || form.cvc.trim())
  if (!editing.value || anyCredential) {
    if (!form.number.trim() || !form.exp_month.trim() || !form.exp_year.trim() || !form.cvc.trim()) {
      notifyError(t('gptCards.validation.number'))
      return false
    }
  }
  const month = Number(form.exp_month)
  if (form.exp_month && (!Number.isInteger(month) || month < 1 || month > 12)) {
    notifyError(t('gptCards.validation.month'))
    return false
  }
  if (form.exp_year && (!/^(?:\d{2}|\d{4})$/.test(form.exp_year.trim()))) {
    notifyError(t('gptCards.validation.year'))
    return false
  }
  if (form.cvc && !/^\d{3,4}$/.test(form.cvc.trim())) {
    notifyError(t('gptCards.validation.cvc'))
    return false
  }
  return true
}

const saveCard = async () => {
  if (!form.name.trim()) {
    notifyError(t('gptCards.validation.name'))
    return
  }
  if (!Number.isInteger(Number(form.max_uses)) || Number(form.max_uses) <= 0) {
    notifyError(t('gptCards.validation.maxUses'))
    return
  }
  if (!form.supported_regions.length) {
    notifyError(t('admin.products.form.gptRegionPlaceholder'))
    return
  }
  if (!validCredentials()) return

  saving.value = true
  try {
    const payload: Record<string, unknown> = {
      name: form.name.trim(),
      max_uses: Number(form.max_uses),
      enabled: form.enabled,
      sort_order: Number(form.sort_order) || 0,
      supported_regions: [...form.supported_regions],
    }
    if (form.number.trim()) {
      payload.number = form.number.trim()
      payload.exp_month = form.exp_month.trim()
      payload.exp_year = form.exp_year.trim()
      payload.cvc = form.cvc.trim()
    }
    if (editing.value) {
      await adminAPI.updateGPTCard(editing.value.id, payload)
    } else {
      await adminAPI.createGPTCard(payload)
    }
    closeModal()
    await loadCards()
    notifySuccess(t('gptCards.saveSuccess'))
  } catch (error: any) {
    notifyError(error?.response?.data?.message || error?.message)
  } finally {
    saving.value = false
  }
}

const toggleCard = async (card: AdminGPTCard, enabled: boolean) => {
  const previous = !enabled
  try {
    await adminAPI.updateGPTCard(card.id, {
      name: card.name,
      max_uses: card.max_uses,
      enabled,
      sort_order: card.sort_order,
    })
    await loadCards()
  } catch (error: any) {
    card.enabled = previous
    notifyError(error?.response?.data?.message || error?.message)
  }
}

const deleteCard = async (card: AdminGPTCard) => {
  const confirmed = await confirmAction({
    description: t('gptCards.deleteConfirm', { name: card.name }),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!confirmed) return
  try {
    await adminAPI.deleteGPTCard(card.id)
    await loadCards()
    notifySuccess(t('gptCards.deleteSuccess'))
  } catch (error: any) {
    notifyError(error?.response?.data?.message || error?.message)
  }
}

const saveBalance = async () => {
  if (!balanceEditing.value || !/^\d+(\.\d{1,2})?$/.test(balanceValue.value.trim())) return
  saving.value = true
  try {
    await adminAPI.updateGPTCardBalance(balanceEditing.value.id, balanceValue.value.trim())
    balanceEditing.value = null
    await loadCards()
    notifySuccess(t('gptCardBalance.saved'))
  } catch (error: any) {
    notifyError(error?.response?.data?.message || error?.message)
  } finally {
    saving.value = false
  }
}

const reconcileReservation = async (reservation: AdminGPTCardPendingReservation, charged: boolean) => {
  const actualAmount = reconcileAmounts[reservation.procurement_order_id]?.trim() || ''
  if (charged && (!/^\d+(\.\d{1,2})?$/.test(actualAmount) || Number(actualAmount) <= 0)) return
  if (!charged) {
    const confirmed = await confirmAction({
      description: t('gptCardBalance.releaseConfirm', { id: reservation.procurement_order_id }),
      confirmText: t('gptCardBalance.notCharged'),
    })
    if (!confirmed) return
  }
  saving.value = true
  try {
    await adminAPI.reconcileGPTCardReservation(reservation.procurement_order_id, charged, charged ? actualAmount : undefined)
    await Promise.all([loadCards(), loadPendingReservations()])
    notifySuccess(t('gptCardBalance.reconciled'))
  } catch (error: any) {
    notifyError(error?.response?.data?.message || error?.message)
  } finally {
    saving.value = false
  }
}

onMounted(() => { void loadCards(); void loadPendingReservations(); void loadExchangeRate() })
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div>
        <h1 class="text-2xl font-semibold">{{ t('gptCards.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('gptCards.description') }}</p>
      </div>
      <Button class="w-full sm:w-auto" @click="openCreate">
        <Plus class="mr-2 size-4" />
        {{ t('gptCards.add') }}
      </Button>
    </div>

    <section class="rounded-xl border border-border bg-card p-4">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 class="font-semibold">{{ t('gptCardExchangeRate.title') }}</h2>
          <p class="mt-1 text-sm text-muted-foreground">{{ t('gptCardExchangeRate.hint') }}</p>
        </div>
        <div class="flex items-end gap-2">
          <div>
            <label class="mb-1 block text-xs text-muted-foreground">{{ t('gptCardExchangeRate.label') }}</label>
            <Input v-model="exchangeRate" class="w-40" inputmode="decimal" placeholder="7.20" />
          </div>
          <div>
            <label class="mb-1 block text-xs text-muted-foreground">{{ t('gptCardExchangeRate.reserve') }}</label>
            <Input v-model="safetyReserve" class="w-32" inputmode="decimal" />
          </div>
          <Button :disabled="exchangeRateSaving"  @click="saveExchangeRate">{{ t('gptCardExchangeRate.save') }}</Button>
        </div>
      </div>
    </section>

    <div class="overflow-x-auto rounded-xl border border-border bg-card">
      <Table class="min-w-[720px]">
        <TableHeader class="border-b border-border bg-muted/40 text-xs uppercase text-muted-foreground">
          <TableRow>
            <TableHead class="px-6 py-3">{{ t('gptCards.columns.name') }}</TableHead>
            <TableHead class="px-6 py-3">{{ t('gptCards.columns.card') }}</TableHead>
            <TableHead class="px-6 py-3">{{ t('gptCards.columns.usage') }}</TableHead>
            <TableHead class="px-6 py-3">{{ t('gptCardBalance.balance') }}</TableHead>
            <TableHead class="px-6 py-3">{{ t('gptCards.columns.status') }}</TableHead>
            <TableHead class="px-6 py-3 text-right">{{ t('gptCards.columns.actions') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody class="divide-y divide-border">
          <TableRow v-if="loading">
            <TableCell :colspan="6" class="p-0"><TableSkeleton :columns="6" :rows="4" /></TableCell>
          </TableRow>
          <TableRow v-else-if="cards.length === 0">
            <TableCell :colspan="6" class="px-6 py-8 text-center text-muted-foreground">{{ t('gptCards.empty') }}</TableCell>
          </TableRow>
          <TableRow v-for="card in cards" :key="card.id" class="hover:bg-muted/30">
            <TableCell class="px-6 py-4 font-medium">{{ card.name }}</TableCell>
            <TableCell class="px-6 py-4 font-mono text-sm">{{ card.masked || '••••' }}</TableCell>
            <TableCell class="px-6 py-4">{{ card.used_count }} / {{ card.max_uses }}</TableCell>
            <TableCell class="px-6 py-4 font-mono text-xs">{{ card.balance_usdt }} / {{ card.available_balance_usdt }} USDT</TableCell>
            <TableCell class="px-6 py-4">
              <div class="flex items-center gap-2">
                <Switch v-model="card.enabled" :disabled="!card.enabled && !card.supported_regions?.length" @update:model-value="(value: boolean) => toggleCard(card, value)" />
                <span class="text-sm">{{ card.enabled ? t('gptCards.enabled') : t('gptCards.disabled') }}</span>
              </div>
              <p v-if="!card.enabled && card.disabled_reason" class="mt-1 text-xs text-destructive">{{ card.disabled_reason }}</p>
              <p class="mt-1 text-xs text-muted-foreground">{{ (card.supported_regions || []).map(regionLabel).join('、') || t('admin.products.form.gptRegionPlaceholder') }}</p>
            </TableCell>
            <TableCell class="px-6 py-4">
              <div class="flex justify-end gap-2">
                <Button size="sm" variant="outline" @click="balanceEditing = card; balanceValue = card.balance_usdt">
                  <Wallet class="mr-1.5 size-3.5" />{{ t('gptCardBalance.update') }}
                </Button>
                <Button size="sm" variant="outline" @click="openEdit(card)">
                  <Pencil class="mr-1.5 size-3.5" />
                  {{ t('admin.common.edit') }}
                </Button>
                <Button size="sm" variant="destructive" @click="deleteCard(card)">
                  <Trash2 class="size-3.5" />
                </Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <section class="space-y-3 rounded-xl border border-amber-500/40 bg-card p-4">
      <div>
        <h2 class="font-semibold">{{ t('gptCardBalance.pendingTitle') }}</h2>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('gptCardBalance.pendingHint') }}</p>
      </div>
      <p v-if="pendingReservations.length === 0" class="text-sm text-muted-foreground">{{ t('gptCardBalance.pendingEmpty') }}</p>
      <div v-for="reservation in pendingReservations" :key="reservation.procurement_order_id" class="grid gap-3 rounded-lg border p-3 lg:grid-cols-[1fr_1fr_1fr_auto_auto] lg:items-end">
        <div class="text-sm">
          <div class="font-medium">{{ t('gptCardBalance.order') }} #{{ reservation.procurement_order_id }}</div>
          <div class="text-muted-foreground">{{ t('gptCardBalance.card') }} #{{ reservation.card_id }} · {{ t('gptCardBalance.reserved') }} {{ reservation.reserved_amount_usdt }} USDT</div>
        </div>
        <div class="text-sm text-muted-foreground">{{ t('gptCardBalance.expected') }} {{ reservation.expected_charge_usdt }} USDT</div>
        <div>
          <label class="mb-1 block text-xs text-muted-foreground">{{ t('gptCardBalance.actual') }}</label>
          <Input v-model="reconcileAmounts[reservation.procurement_order_id]" inputmode="decimal" />
        </div>
        <Button size="sm" :disabled="saving" @click="reconcileReservation(reservation, true)">{{ t('gptCardBalance.charged') }}</Button>
        <Button size="sm" variant="outline" :disabled="saving" @click="reconcileReservation(reservation, false)">{{ t('gptCardBalance.notCharged') }}</Button>
      </div>
    </section>

    <Dialog v-model:open="showModal">
      <DialogContent class="w-[calc(100vw-1rem)] max-w-xl">
        <DialogHeader>
          <DialogTitle>{{ editing ? t('gptCards.edit') : t('gptCards.add') }}</DialogTitle>
        </DialogHeader>
        <form class="space-y-4" @submit.prevent="saveCard">
          <div>
            <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.name') }}</label>
            <Input v-model="form.name" required maxlength="100" autocomplete="off" />
          </div>
          <div v-if="!editing" class="grid gap-4 sm:grid-cols-2">
            <div class="sm:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.number') }}</label>
              <Input v-model="form.number" required inputmode="numeric" autocomplete="cc-number" />
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.month') }}</label>
              <Input v-model="form.exp_month" required inputmode="numeric" autocomplete="cc-exp-month" maxlength="2" />
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.year') }}</label>
              <Input v-model="form.exp_year" required inputmode="numeric" autocomplete="cc-exp-year" maxlength="4" />
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.cvc') }}</label>
              <Input v-model="form.cvc" required type="password" inputmode="numeric" autocomplete="cc-csc" maxlength="4" />
            </div>
          </div>
          <template v-else-if="!editing.credentials_locked">
            <p class="text-sm text-muted-foreground">{{ t('gptCards.hints.replace') }}</p>
            <div class="grid gap-4 sm:grid-cols-2">
              <div class="sm:col-span-2">
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.number') }}</label>
                <Input v-model="form.number" inputmode="numeric" autocomplete="cc-number" />
              </div>
              <div>
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.month') }}</label>
                <Input v-model="form.exp_month" inputmode="numeric" autocomplete="cc-exp-month" maxlength="2" />
              </div>
              <div>
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.year') }}</label>
                <Input v-model="form.exp_year" inputmode="numeric" autocomplete="cc-exp-year" maxlength="4" />
              </div>
              <div>
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.cvc') }}</label>
                <Input v-model="form.cvc" type="password" inputmode="numeric" autocomplete="cc-csc" maxlength="4" />
              </div>
            </div>
          </template>
          <div v-if="editing" class="rounded-md border bg-muted/30 p-3 text-sm text-muted-foreground">
            <div>{{ editing.masked || t('gptCards.fields.number') }}</div>
            <div class="mt-1">{{ t('gptCards.fields.month') }} / {{ t('gptCards.fields.year') }}: {{ editing.exp_month || '—' }} / {{ editing.exp_year || '—' }}</div>
            <div class="mt-1">{{ t('gptCards.hints.replace') }}</div>
          </div>
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.maxUses') }}</label>
              <Input v-model.number="form.max_uses" required type="number" min="1" step="1" />
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('gptCards.fields.sortOrder') }}</label>
              <Input v-model.number="form.sort_order" type="number" step="1" />
            </div>
          </div>
          <div>
            <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('admin.products.form.gptRegion') }}</label>
            <MultiSelect :model-value="form.supported_regions" :options="regionOptions"
              :placeholder="t('admin.products.form.gptRegionPlaceholder')"
              @update:model-value="form.supported_regions = $event.map(String)" />
          </div>
          <div v-if="editing" class="flex items-center gap-3">
            <Switch v-model="form.enabled" />
            <span class="text-sm">{{ form.enabled ? t('gptCards.enabled') : t('gptCards.disabled') }}</span>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" :disabled="saving" @click="closeModal">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="saving">{{ saving ? '…' : t('admin.common.save') }}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
    <Dialog :open="Boolean(balanceEditing)" @update:open="(open: boolean) => { if (!open) balanceEditing = null }">
      <DialogContent class="max-w-md">
        <DialogHeader><DialogTitle>{{ t('gptCardBalance.update') }}</DialogTitle></DialogHeader>
        <form class="space-y-4" @submit.prevent="saveBalance">
          <p class="text-sm text-muted-foreground">{{ t('gptCardBalance.hint') }}</p>
          <Input v-model="balanceValue" inputmode="decimal" required />
          <DialogFooter>
            <Button type="button" variant="outline" @click="balanceEditing = null">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="saving">{{ t('admin.common.save') }}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  </div>
</template>
