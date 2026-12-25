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
    <div class="announcement-card rounded-2xl border bg-card px-4 py-4 text-card-foreground sm:px-6 sm:py-5" :class="typeStyle.border">
      <div class="announcement-pattern" aria-hidden="true"></div>
      <svg class="announcement-art" viewBox="0 0 280 210" fill="none" aria-hidden="true" focusable="false">
        <ellipse cx="148" cy="181" rx="96" ry="11" fill="currentColor" opacity=".07" />
        <circle cx="146" cy="104" r="79" stroke="currentColor" opacity=".12" />
        <circle cx="146" cy="104" r="96" stroke="currentColor" opacity=".12" stroke-dasharray="2 7" />
        <g transform="rotate(-9 140 107)">
          <rect x="62" y="71" width="161" height="106" rx="15" fill="var(--ui-bg-soft)" stroke="currentColor" stroke-opacity=".3" />
          <path d="m66 79 69 53a13 13 0 0 0 16 0l68-53M66 169l50-43m103 43-49-43" stroke="currentColor" stroke-opacity=".35" stroke-width="1.5" />
          <rect x="81" y="37" width="125" height="91" rx="12" fill="var(--ui-bg-elevated)" stroke="currentColor" stroke-opacity=".4" stroke-width="1.5" />
          <rect x="96" y="52" width="29" height="29" rx="9" fill="currentColor" opacity=".12" />
          <path d="m103 67 5 5 10-12" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" />
          <path d="M136 59h51m-51 13h33M97 94h89m-89 12h62" stroke="currentColor" stroke-opacity=".3" stroke-width="4" stroke-linecap="round" />
          <path d="m66 81 69 51a13 13 0 0 0 16 0l68-51v82a11 11 0 0 1-11 11H77a11 11 0 0 1-11-11Z" fill="var(--ui-bg-soft)" />
          <path d="m66 81 69 51a13 13 0 0 0 16 0l68-51M66 169l50-43m103 43-49-43" stroke="currentColor" stroke-opacity=".3" stroke-width="1.5" />
        </g>
        <circle cx="216" cy="139" r="22" fill="var(--ui-bg-elevated)" stroke="currentColor" stroke-opacity=".3" />
        <path d="m206 139 7 7 13-14" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
        <path d="M42 54q2 13 14 15-12 2-14 15-2-13-14-15 12-2 14-15Zm192-24q1 8 9 10-8 1-9 10-2-9-10-10 8-2 10-10Z" fill="currentColor" opacity=".45" />
        <circle cx="242" cy="103" r="3" fill="currentColor" opacity=".4" />
        <circle cx="40" cy="142" r="3" fill="currentColor" opacity=".25" />
      </svg>
      <div class="announcement-body relative flex items-start gap-3 sm:gap-4">
        <div class="flex size-9 shrink-0 items-center justify-center rounded-xl ring-1 ring-current/10 sm:size-10" :class="typeStyle.iconWrap">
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

<style scoped>
.announcement-card {
  position: relative;
  isolation: isolate;
  overflow: hidden;
  box-shadow: 0 4px 18px color-mix(in srgb, var(--ui-accent) 4%, transparent);
}
.announcement-pattern {
  position: absolute;
  z-index: -1;
  inset: 0;
  pointer-events: none;
  background: radial-gradient(ellipse at 100% 0%, color-mix(in srgb, var(--ui-accent) 10%, transparent), transparent 65%),
    radial-gradient(ellipse at 0% 100%, color-mix(in srgb, var(--ui-accent) 4%, transparent), transparent 55%);
}
.announcement-art {
  display: none;
  position: absolute;
  width: 250px;
  height: 188px;
  right: 28px;
  top: 50%;
  transform: translateY(-50%);
  color: var(--ui-accent);
  opacity: .75;
  pointer-events: none;
}
@media (min-width: 768px) {
  .announcement-card { min-height: 170px; }
  .announcement-body { padding-right: 270px; }
  .announcement-art { display: block; }
}
</style>
