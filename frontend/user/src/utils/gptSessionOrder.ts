interface GPTSessionOrderItem {
  manual_form_schema_snapshot?: { gpt_api?: unknown } | null
  sku_snapshot?: { plan_id?: unknown } | null
}

interface GPTSessionOrder {
  status?: string
  items?: GPTSessionOrderItem[] | null
  children?: GPTSessionOrder[] | null
  gpt_session_submitted?: boolean
}

export interface GPTSessionProgress {
  expected: number
  fulfilled: number
  current: GPTSessionOrder | null
  waiting: boolean
  completed: boolean
}

const isFulfilled = (order: GPTSessionOrder): boolean =>
  order.status === 'delivered' || order.status === 'completed'

const taskOrders = (value: unknown): GPTSessionOrder[] => {
  if (!value || typeof value !== 'object') return []
  const order = value as GPTSessionOrder
  return Array.isArray(order.children) && order.children.length > 0
    ? order.children
    : [order]
}

export const isGPTSessionOrder = (value: unknown): boolean => {
  if (!value || typeof value !== 'object') return false

  const order = value as GPTSessionOrder
  const orders = [order, ...(Array.isArray(order.children) ? order.children : [])]
  return orders.some(candidate =>
    candidate && Array.isArray(candidate.items) && candidate.items.some(item =>
      item?.manual_form_schema_snapshot?.gpt_api === true || typeof item?.sku_snapshot?.plan_id === 'string',
    ),
  )
}

export const hasSubmittedGPTSession = (value: unknown): boolean => {
  if (!value || typeof value !== 'object') return false

  const order = value as GPTSessionOrder
  return order.gpt_session_submitted === true ||
    (Array.isArray(order.children) && order.children.some(child => hasSubmittedGPTSession(child)))
}

export const getGPTSessionProgress = (value: unknown): GPTSessionProgress => {
  const orders = taskOrders(value)
  const gptOrders = orders.filter(order =>
    Array.isArray(order.items) && order.items.some(item =>
      item?.manual_form_schema_snapshot?.gpt_api === true || typeof item?.sku_snapshot?.plan_id === 'string',
    ),
  )
  const fulfilled = gptOrders.filter(isFulfilled).length
  const current = gptOrders.find(order => !isFulfilled(order)) || null
  return {
    expected: gptOrders.length,
    fulfilled,
    current,
    waiting: current !== null && current.gpt_session_submitted === true && current.status !== 'paid',
    completed: gptOrders.length > 0 && fulfilled === gptOrders.length,
  }
}
