export interface RedemptionView {
  index: number
  stage: 'available' | 'credential' | 'confirm' | 'submitting' | 'progress' | 'complete'
  can_submit: boolean
  credential_url?: string
  plan?: { name: string; platform_code: string; region_name: string; region_code: string }
  account?: { account: string; plan_label: string; subscription_status_label: string }
  progress?: {
    order_no: string
    status: string
    message: string
    progress_percent: number
    can_retry: boolean
    steps?: { index: number; label: string; status: string }[]
  }
}
