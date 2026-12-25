interface GPTSessionOrderItem {
  manual_form_schema_snapshot?: { gpt_api?: unknown } | null
  sku_snapshot?: { local_stock?: unknown } | null
}

interface GPTSessionOrder {
  items?: GPTSessionOrderItem[] | null
  children?: GPTSessionOrder[] | null
  gpt_session_submitted?: boolean
}

export const isGPTSessionOrder = (value: unknown): boolean => {
  if (!value || typeof value !== 'object') return false

  const order = value as GPTSessionOrder
  const orders = [order, ...(Array.isArray(order.children) ? order.children : [])]
  return orders.some(candidate =>
    candidate && Array.isArray(candidate.items) && candidate.items.some(item =>
      item?.manual_form_schema_snapshot?.gpt_api === true || item?.sku_snapshot?.local_stock === true,
    ),
  )
}

export const hasSubmittedGPTSession = (value: unknown): boolean => {
  if (!value || typeof value !== 'object') return false

  const order = value as GPTSessionOrder
  return order.gpt_session_submitted === true ||
    (Array.isArray(order.children) && order.children.some(child => hasSubmittedGPTSession(child)))
}
