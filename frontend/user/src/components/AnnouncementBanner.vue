<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DOMPurify from 'dompurify'
import { AlertTriangle, CheckCircle2, Info, Megaphone } from 'lucide-vue-next'
import { useLocalized } from '../composables/useProduct'
import type { HomeAnnouncement } from '../composables/useAnnouncement'
import { processHtmlForDisplay } from '../utils/content'

const props = defineProps<{
  announcement: HomeAnnouncement
}>()

const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const title = computed(() => getLocalizedText(props.announcement.title))
const sanitizedContent = computed(() => {
  const raw = getLocalizedText(props.announcement.content)
  return DOMPurify.sanitize(processHtmlForDisplay(String(raw || '')), {
    ALLOWED_TAGS: ['p', 'br', 'strong', 'em', 'u', 's', 'code', 'pre', 'blockquote', 'ul', 'ol', 'li', 'a', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'span', 'div', 'img', 'hr', 'table', 'thead', 'tbody', 'tr', 'td', 'th', 'colgroup', 'col'],
    ALLOWED_ATTR: ['href', 'target', 'rel', 'src', 'alt', 'title', 'style', 'colspan', 'rowspan', 'width'],
    ALLOW_DATA_ATTR: false,
    ALLOWED_URI_REGEXP: /^(?:https?:|mailto:|tel:|#|\/(?!\/))/i,
  })
})

const typeStyle = computed(() => {
  switch (props.announcement.type) {
    case 'warning':
      return { icon: AlertTriangle, iconWrap: 'bg-warning-soft text-warning', border: 'border-warning/25' }
    case 'info':
      return { icon: Info, iconWrap: 'bg-info-soft text-info', border: 'border-info/25' }
    case 'success':
      return { icon: CheckCircle2, iconWrap: 'bg-success-soft text-success', border: 'border-success/25' }
    default:
      return { icon: Megaphone, iconWrap: 'bg-primary-soft text-primary', border: 'border-primary/20' }
  }
})
</script>

<template>
  <section :aria-label="title || t('nav.notice')">
    <div class="rounded-2xl border bg-card p-4 text-card-foreground sm:p-5" :class="typeStyle.border">
      <div class="flex items-start gap-3 sm:gap-4">
        <div class="flex size-9 shrink-0 items-center justify-center rounded-xl sm:size-10" :class="typeStyle.iconWrap">
          <component :is="typeStyle.icon" class="size-5" aria-hidden="true" />
        </div>
        <div class="min-w-0 flex-1">
          <h2 v-if="title" class="break-words text-base font-semibold leading-7 text-foreground">{{ title }}</h2>
          <div
            class="theme-prose prose prose-sm max-w-none overflow-x-auto break-words dark:prose-invert [&>:first-child]:mt-0 [&>:last-child]:mb-0"
            :class="title && 'mt-2'"
            v-html="sanitizedContent"
          ></div>
        </div>
      </div>
    </div>
  </section>
</template>
