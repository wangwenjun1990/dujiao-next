<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminUpstreamRequestLog } from '@/api/types'
import ListPagination from '@/components/ListPagination.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { notifyError } from '@/utils/notify'

const { locale } = useI18n()
const copy = () => {
  if (locale.value === 'zh-CN') return { title: '上游请求记录', subtitle: '记录保留 7 天；请求和响应中的凭据字段已脱敏。', search: '请求 ID', connection: '连接 ID', status: 'HTTP 状态', apply: '查询', clear: '重置', time: '时间', upstream: '上游连接', card: '支付卡号', method: '方法', url: '请求地址', duration: '耗时', attempt: '尝试', detail: '请求 ID / 详情', request: '请求', response: '响应', error: '错误', empty: '暂无记录', loadFailed: '加载上游请求记录失败' }
  if (locale.value === 'zh-TW') return { title: '上游請求記錄', subtitle: '記錄保留 7 天；請求和回應中的憑證欄位已遮蔽。', search: '請求 ID', connection: '連線 ID', status: 'HTTP 狀態', apply: '查詢', clear: '重設', time: '時間', upstream: '上游連線', card: '支付卡號', method: '方法', url: '請求位址', duration: '耗時', attempt: '嘗試', detail: '請求 ID / 詳情', request: '請求', response: '回應', error: '錯誤', empty: '暫無記錄', loadFailed: '載入上游請求記錄失敗' }
  return { title: 'Upstream Request Logs', subtitle: 'Records are retained for 7 days. Credential fields are redacted.', search: 'Request ID', connection: 'Connection ID', status: 'HTTP status', apply: 'Search', clear: 'Reset', time: 'Time', upstream: 'Connection', card: 'Payment card number', method: 'Method', url: 'URL', duration: 'Duration', attempt: 'Attempt', detail: 'Request ID / details', request: 'Request', response: 'Response', error: 'Error', empty: 'No records', loadFailed: 'Failed to load upstream request logs' }
}
const rows = ref<AdminUpstreamRequestLog[]>([])
const loading = ref(false)
const filters = reactive({ request_id: '', connection_id: '', status: '' })
const pagination = reactive({ page: 1, page_size: 20, total: 0, total_page: 1 })
const expanded = ref<number | null>(null)

async function load() {
  loading.value = true
  try {
    const params = Object.fromEntries(Object.entries({ ...filters, page: pagination.page, page_size: pagination.page_size }).filter(([, value]) => value !== ''))
    const result = await adminAPI.getUpstreamRequestLogs(params)
    const payload = result.data
    rows.value = payload?.data ?? []
    pagination.total = payload?.pagination?.total ?? 0
    pagination.total_page = payload?.pagination?.total_page ?? 1
  } catch { notifyError(copy().loadFailed) } finally { loading.value = false }
}
function reset() { filters.request_id = ''; filters.connection_id = ''; filters.status = ''; pagination.page = 1; void load() }
function changePage(page: number) { pagination.page = page; void load() }
function changePageSize(pageSize: number) { pagination.page = 1; pagination.page_size = pageSize; void load() }
function pretty(value: string) { try { return JSON.stringify(JSON.parse(value || '{}'), null, 2) } catch { return value || '-' } }
onMounted(load)
</script>

<template>
  <div class="space-y-5 p-4 md:p-6">
    <div><h1 class="text-2xl font-semibold">{{ copy().title }}</h1><p class="mt-1 text-sm text-muted-foreground">{{ copy().subtitle }}</p></div>
    <div class="flex flex-wrap gap-2">
      <Input v-model="filters.request_id" class="w-52" :placeholder="copy().search" @keyup.enter="pagination.page = 1; load()" />
      <Input v-model="filters.connection_id" class="w-36" type="number" :placeholder="copy().connection" @keyup.enter="pagination.page = 1; load()" />
      <Input v-model="filters.status" class="w-36" type="number" :placeholder="copy().status" @keyup.enter="pagination.page = 1; load()" />
      <Button @click="pagination.page = 1; load()">{{ copy().apply }}</Button><Button variant="outline" @click="reset">{{ copy().clear }}</Button>
    </div>
    <div class="overflow-x-auto rounded-md border">
      <Table>
        <TableHeader><TableRow><TableHead>{{ copy().time }}</TableHead><TableHead>{{ copy().upstream }}</TableHead><TableHead>{{ copy().card }}</TableHead><TableHead>{{ copy().method }}</TableHead><TableHead>{{ copy().url }}</TableHead><TableHead>{{ copy().status }}</TableHead><TableHead>{{ copy().duration }}</TableHead><TableHead>{{ copy().attempt }}</TableHead><TableHead>{{ copy().detail }}</TableHead></TableRow></TableHeader>
        <TableBody>
          <TableRow v-if="loading"><TableCell colspan="9" class="text-center">…</TableCell></TableRow>
          <TableRow v-else-if="!rows.length"><TableCell colspan="9" class="text-center text-muted-foreground">{{ copy().empty }}</TableCell></TableRow>
          <template v-for="row in rows" :key="row.id">
            <TableRow>
              <TableCell class="whitespace-nowrap">{{ new Date(row.created_at).toLocaleString() }}</TableCell>
              <TableCell>{{ row.connection_name }} (#{{ row.connection_id }})</TableCell>
              <TableCell class="font-mono">{{ row.merchant_card_id ? `#${row.merchant_card_id} ••••${row.merchant_card_last4}` : '-' }}</TableCell>
              <TableCell>{{ row.method }}</TableCell><TableCell class="max-w-64 truncate font-mono text-xs" :title="row.url">{{ row.url }}</TableCell>
              <TableCell>{{ row.status_code || '-' }}</TableCell><TableCell>{{ row.duration_ms }} ms</TableCell><TableCell>{{ row.attempt }}</TableCell>
              <TableCell><Button size="sm" variant="ghost" @click="expanded = expanded === row.id ? null : row.id">{{ row.request_id }}</Button></TableCell>
            </TableRow>
            <TableRow v-if="expanded === row.id"><TableCell colspan="9"><div class="grid gap-3 lg:grid-cols-2"><div><div class="mb-1 font-medium">{{ copy().request }}</div><pre class="max-h-96 overflow-auto rounded bg-muted p-3 text-xs">{{ pretty(row.request_headers) }}
{{ pretty(row.request_body) }}</pre></div><div><div class="mb-1 font-medium">{{ copy().response }} <span v-if="row.error" class="text-destructive">{{ copy().error }}: {{ row.error }}</span></div><pre class="max-h-96 overflow-auto rounded bg-muted p-3 text-xs">{{ pretty(row.response_headers) }}
{{ pretty(row.response_body) }}</pre></div></div></TableCell></TableRow>
          </template>
        </TableBody>
      </Table>
    </div>
    <ListPagination :page="pagination.page" :page-size="pagination.page_size" :total="pagination.total" :total-page="pagination.total_page" @change-page="changePage" @change-page-size="changePageSize" />
  </div>
</template>
