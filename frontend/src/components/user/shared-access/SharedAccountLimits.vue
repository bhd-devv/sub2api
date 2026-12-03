<template>
  <div class="min-w-0 space-y-3">
    <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <div v-else-if="failed" class="space-y-2">
      <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('sharedAccess.limitsUnavailable') }}</p>
      <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('sharedAccess.retry') }}</button>
    </div>
    <div v-else-if="limits" class="space-y-4">
      <ul v-if="quotaWindows.length" class="space-y-3">
        <li v-for="window in quotaWindows" :key="window.key" class="space-y-1">
          <div class="flex flex-wrap items-baseline justify-between gap-x-3 text-sm">
            <span class="break-words font-medium">{{ window.label }}</span>
            <span class="tabular-nums text-gray-600 dark:text-gray-300">{{ window.amountUsed }}</span>
          </div>
          <div
            v-if="window.percent !== null"
            role="meter"
            :aria-label="window.label"
            :aria-valuenow="window.percent"
            :aria-valuetext="window.amountUsed"
            aria-valuemin="0"
            aria-valuemax="100"
            class="h-1.5 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600"
          >
            <div class="h-full rounded-full bg-primary-600 dark:bg-primary-400" :style="{ width: `${window.percent}%` }"></div>
          </div>
          <p v-if="window.resetsAt" class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('sharedAccess.resetsAt', { date: formatDateTime(window.resetsAt) }) }}
          </p>
        </li>
      </ul>
      <p v-else class="text-sm text-gray-500 dark:text-gray-400">
        {{ t(limits.usage_available ? 'sharedAccess.noLimits' : 'sharedAccess.limitsUnavailable') }}
      </p>
      <p v-if="limits.reset_credits > 0" class="text-sm text-gray-500 dark:text-gray-400">
        {{ t('sharedAccess.resetCredits', { count: limits.reset_credits }) }}
      </p>
      <div v-if="limits.local_reset || limits.reset_credits > 0" class="flex flex-wrap gap-2">
        <button v-if="limits.local_reset" type="button" class="btn btn-secondary btn-sm" :disabled="resettingAccount !== null" @click="confirmKind = 'local'">
          {{ t('sharedAccess.resetLocal') }}
        </button>
        <button v-if="limits.reset_credits > 0" type="button" class="btn btn-secondary btn-sm" :disabled="resettingAccount !== null || upstreamUnconfirmed" @click="confirmKind = 'upstream'">
          {{ t('sharedAccess.resetProvider') }}
        </button>
      </div>
    </div>
    <p v-if="resettingAccount === account.id" role="status" class="text-sm text-gray-500">{{ t('sharedAccess.resetting') }}</p>
    <p v-if="resetMessage" role="status" class="text-sm">{{ resetMessage }}</p>
  </div>

  <ConfirmDialog
    v-if="limits?.local_reset || (limits?.reset_credits ?? 0) > 0"
    :show="confirmKind !== null"
    :title="t('sharedAccess.resetTitle')"
    :message="t(confirmKind === 'upstream' ? 'sharedAccess.confirmProvider' : 'sharedAccess.confirmLocal', { name: account.name })"
    danger
    @confirm="reset"
    @cancel="confirmKind = null"
  />
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getLimits, resetLimit, type SharedAccount, type SharedAccountLimits, type SharedQuotaWindow, type SharedResetKind,
} from '@/api/sharedAccess'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ groupId: number; account: SharedAccount }>()
const resettingAccount = defineModel<number | null>('resettingAccount', { required: true })
const { t, te, locale } = useI18n()
const lifetime = new AbortController()

const limits = ref<SharedAccountLimits>()
const loading = ref(true)
const failed = ref(false)
const upstreamUnconfirmed = ref(false)
const resetMessage = ref('')
const confirmKind = ref<SharedResetKind | null>(null)

const quotaWindows = computed(() => (limits.value?.windows ?? []).map(window => {
  const labelKey = `sharedAccess.windows.${window.name}`
  const percent = window.limit > 0 ? Math.min(100, Math.max(0, window.used / window.limit * 100)) : null
  return {
    key: `${window.unit}:${window.name}`,
    label: te(labelKey) ? t(labelKey) : window.name,
    amountUsed: t('sharedAccess.quotaUsed', { amount: formatWindow(window) }),
    percent,
    resetsAt: window.resets_at,
  }
}))

function formatWindow(window: SharedQuotaWindow) {
  const number = new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2 })
  if (window.unit === 'percent') return `${number.format(window.used)}%`
  if (window.unit === 'usd') {
    const usd = new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', maximumFractionDigits: 6 })
    return `${usd.format(window.used)} / ${usd.format(window.limit)}`
  }
  return t(`sharedAccess.units.${window.unit}`, { used: number.format(window.used), limit: number.format(window.limit) })
}

async function load() {
  loading.value = true
  failed.value = false
  try {
    limits.value = await getLimits(props.groupId, props.account.id, lifetime.signal)
  } catch {
    if (!lifetime.signal.aborted) failed.value = true
  } finally {
    if (!lifetime.signal.aborted) loading.value = false
  }
}

async function reset() {
  const kind = confirmKind.value
  confirmKind.value = null
  if (!kind || resettingAccount.value !== null) return
  resettingAccount.value = props.account.id
  resetMessage.value = ''
  try {
    const result = await resetLimit(props.groupId, props.account.id, kind)
    if (lifetime.signal.aborted) return
    upstreamUnconfirmed.value = kind === 'upstream' && result.outcome === 'unknown'
    resetMessage.value = t(result.warning ? 'sharedAccess.resetWarning' : `sharedAccess.results.${result.outcome}`)
    await load()
  } catch {
    if (!lifetime.signal.aborted) {
      upstreamUnconfirmed.value = kind === 'upstream'
      resetMessage.value = t('sharedAccess.resetFailed')
    }
  } finally {
    if (!lifetime.signal.aborted) resettingAccount.value = null
  }
}

onMounted(load)
onUnmounted(() => lifetime.abort())
</script>
