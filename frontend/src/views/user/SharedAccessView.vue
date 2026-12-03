<template>
  <AppLayout>
    <div class="space-y-6">
      <h1 class="text-2xl font-semibold">{{ t('sharedAccess.title') }}</h1>
      <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
      <div v-else-if="failed" class="space-y-3">
        <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('sharedAccess.loadFailed') }}</p>
        <button type="button" class="btn btn-secondary" @click="load">{{ t('sharedAccess.retry') }}</button>
      </div>
      <p v-else-if="!data?.api_keys.length && !data?.groups.length" class="card p-5 text-sm text-gray-500 dark:text-gray-400">
        {{ t('sharedAccess.empty') }}
      </p>
      <template v-else-if="data">
        <section v-if="data.api_keys.length" class="space-y-3">
          <h2 class="text-lg font-semibold">{{ t('sharedAccess.keys') }}</h2>
          <ul class="space-y-3">
            <li v-for="key in data.api_keys" :key="key.id" class="card space-y-3 p-4">
              <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="min-w-0">
                  <h3 class="break-all font-semibold">{{ key.name }} <span class="text-sm font-normal text-gray-500">#{{ key.id }}</span></h3>
                  <dl class="mt-2 flex flex-wrap gap-x-6 gap-y-2 text-sm">
                    <div>
                      <dt class="text-gray-500 dark:text-gray-400">{{ t('sharedAccess.today') }}</dt>
                      <dd class="font-medium tabular-nums">{{ formatUSD(key.today_cost) }}</dd>
                    </div>
                    <div>
                      <dt class="text-gray-500 dark:text-gray-400">{{ t('sharedAccess.last30Days') }}</dt>
                      <dd class="font-medium tabular-nums">{{ formatUSD(key.last_30_day_cost) }}</dd>
                    </div>
                  </dl>
                </div>
                <button type="button" class="btn btn-secondary btn-sm" :disabled="pendingKeys.has(key.id)" @click="toggleKey(key.id)">
                  {{ revealedKeys.has(key.id) ? t('sharedAccess.hideKey') : t('sharedAccess.revealKey') }}
                </button>
              </div>
              <div v-if="revealedKeys.has(key.id)" class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-gray-50 p-3 dark:bg-dark-700">
                <code class="min-w-0 break-all text-sm">{{ revealedKeys.get(key.id) }}</code>
                <button type="button" class="btn btn-secondary btn-sm" @click="copyKey(key.id)">{{ t('common.copy') }}</button>
              </div>
            </li>
          </ul>
        </section>

        <section v-if="data.groups.length" class="space-y-3">
          <h2 class="text-lg font-semibold">{{ t('sharedAccess.groups') }}</h2>
          <ul class="space-y-3">
            <li v-for="group in data.groups" :key="group.id" class="card">
              <div class="flex flex-wrap items-center justify-between gap-3 p-4">
                <div class="min-w-0">
                  <h3 class="break-all font-semibold">{{ group.name }}</h3>
                  <p class="text-sm text-gray-500 dark:text-gray-400">{{ group.platform }}</p>
                </div>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :aria-expanded="openGroup === group.id"
                  :disabled="resettingAccount !== null"
                  @click="openGroup = openGroup === group.id ? null : group.id"
                >
                  {{ openGroup === group.id ? t('sharedAccess.closeGroup') : t('sharedAccess.openGroup') }}
                </button>
              </div>
              <SharedGroupAccounts
                v-if="openGroup === group.id"
                v-model:resetting-account="resettingAccount"
                :group="group"
              />
            </li>
          </ul>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getSharedAccess, revealKey } from '@/api/sharedAccess'
import AppLayout from '@/components/layout/AppLayout.vue'
import SharedGroupAccounts from '@/components/user/shared-access/SharedGroupAccounts.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'

const { t, locale } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()
const lifetime = new AbortController()

const loading = ref(true)
const failed = ref(false)
const data = ref<Awaited<ReturnType<typeof getSharedAccess>>>()
const openGroup = ref<number | null>(null)
const resettingAccount = ref<number | null>(null)
const pendingKeys = ref(new Set<number>())
const revealedKeys = ref(new Map<number, string>())

function formatUSD(amount: number) {
  return new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', maximumFractionDigits: 6 }).format(amount)
}

async function load() {
  loading.value = true
  failed.value = false
  try {
    data.value = await getSharedAccess(lifetime.signal)
  } catch {
    if (!lifetime.signal.aborted) failed.value = true
  } finally {
    if (!lifetime.signal.aborted) loading.value = false
  }
}

async function toggleKey(id: number) {
  if (revealedKeys.value.delete(id) || pendingKeys.value.has(id)) return
  pendingKeys.value.add(id)
  try {
    const key = await revealKey(id, lifetime.signal)
    if (!lifetime.signal.aborted) revealedKeys.value.set(id, key)
  } catch {
    if (!lifetime.signal.aborted) appStore.showError(t('sharedAccess.keyFailed'))
  } finally {
    pendingKeys.value.delete(id)
  }
}

async function copyKey(id: number) {
  const value = revealedKeys.value.get(id)
  if (value) await copyToClipboard(value)
}

onMounted(load)
onUnmounted(() => {
  lifetime.abort()
  revealedKeys.value.clear()
})
</script>
