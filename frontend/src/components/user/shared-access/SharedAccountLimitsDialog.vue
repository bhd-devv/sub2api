<template>
  <BaseDialog
    :show="true"
    :title="t('sharedAccess.limitsTitle', { name: account.name })"
    :close-on-escape="!resetting"
    :close-on-click-outside="!resetting"
    :show-close-button="!resetting"
    @close="$emit('close')"
  >
    <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <div v-else-if="failed" class="space-y-2">
      <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('sharedAccess.loadFailed') }}</p>
      <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('sharedAccess.retry') }}</button>
    </div>
    <div v-else-if="limits" class="space-y-4">
      <ul v-if="limits.windows.length" class="divide-y divide-gray-100 dark:divide-dark-600">
        <li v-for="window in limits.windows" :key="`${window.unit}:${window.name}`" class="flex flex-wrap items-start justify-between gap-2 py-3 text-sm">
          <div>
            <p class="font-medium">{{ te(`sharedAccess.windows.${window.name}`) ? t(`sharedAccess.windows.${window.name}`) : window.name }}</p>
            <p v-if="window.resets_at" class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('sharedAccess.resetsAt', { date: formatDateTime(window.resets_at) }) }}
            </p>
          </div>
          <p class="tabular-nums">{{ formatWindow(window) }}</p>
        </li>
      </ul>
      <p v-else class="text-sm text-gray-500 dark:text-gray-400">
        {{ t(limits.usage_available ? 'sharedAccess.noLimits' : 'sharedAccess.limitsUnavailable') }}
      </p>
      <p v-if="limits.reset_credits > 0" class="text-sm text-gray-500 dark:text-gray-400">
        {{ t('sharedAccess.resetCredits', { count: limits.reset_credits }) }}
      </p>
      <div v-if="limits.local_reset || limits.reset_credits > 0" class="flex flex-wrap gap-2">
        <button v-if="limits.local_reset" type="button" class="btn btn-secondary" :disabled="resetting" @click="confirmKind = 'local'">
          {{ t('sharedAccess.resetLocal') }}
        </button>
        <button v-if="limits.reset_credits > 0" type="button" class="btn btn-secondary" :disabled="resetting || upstreamUnconfirmed" @click="confirmKind = 'upstream'">
          {{ t('sharedAccess.resetProvider') }}
        </button>
      </div>
    </div>
    <p v-if="resetting" role="status" class="mt-3 text-sm text-gray-500">{{ t('sharedAccess.resetting') }}</p>
    <p v-if="resetMessage" role="status" class="mt-3 text-sm">{{ resetMessage }}</p>
  </BaseDialog>

  <ConfirmDialog
    :show="confirmKind !== null"
    :title="t('sharedAccess.resetTitle')"
    :message="t(confirmKind === 'upstream' ? 'sharedAccess.confirmProvider' : 'sharedAccess.confirmLocal', { name: account.name })"
    danger
    @confirm="reset"
    @cancel="confirmKind = null"
  />
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getLimits, resetLimit, type SharedAccount, type SharedAccountLimits, type SharedQuotaWindow, type SharedResetKind,
} from '@/api/sharedAccess'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ groupId: number; account: SharedAccount }>()
defineEmits<{ close: [] }>()
const { t, te, locale } = useI18n()
const lifetime = new AbortController()

const limits = ref<SharedAccountLimits>()
const loading = ref(true)
const failed = ref(false)
const resetting = ref(false)
const upstreamUnconfirmed = ref(false)
const resetMessage = ref('')
const confirmKind = ref<SharedResetKind | null>(null)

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
  if (!kind || resetting.value) return
  resetting.value = true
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
    if (!lifetime.signal.aborted) resetting.value = false
  }
}

onMounted(load)
onUnmounted(() => lifetime.abort())
</script>
