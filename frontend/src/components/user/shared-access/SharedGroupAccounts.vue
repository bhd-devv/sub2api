<template>
  <div class="space-y-3 border-t border-gray-200 p-4 dark:border-dark-700">
    <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <div v-else-if="failed" class="space-y-2">
      <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('sharedAccess.loadFailed') }}</p>
      <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('sharedAccess.retry') }}</button>
    </div>
    <p v-else-if="!accounts.length" class="text-sm text-gray-500">{{ t('sharedAccess.noAccounts') }}</p>
    <ul v-else class="divide-y divide-gray-100 dark:divide-dark-600">
      <li
        v-for="account in accounts"
        :key="account.id"
        class="grid gap-3 py-4 first:pt-0 last:pb-0 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)] sm:gap-6"
      >
        <div class="min-w-0">
          <p class="break-all text-sm font-medium">{{ account.name }}</p>
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ account.platform }}</p>
        </div>
        <SharedAccountLimits
          v-model:resetting-account="resettingAccount"
          :group-id="group.id"
          :account="account"
        />
      </li>
    </ul>
    <fieldset v-if="total > pageSize && !failed" :disabled="resettingAccount !== null">
      <Pagination
        :page="page"
        :page-size="pageSize"
        :total="total"
        :show-page-size-selector="false"
        @update:page="changePage"
      />
    </fieldset>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listAccounts, type SharedAccount, type SharedGroup } from '@/api/sharedAccess'
import Pagination from '@/components/common/Pagination.vue'
import SharedAccountLimits from './SharedAccountLimits.vue'

const props = defineProps<{ group: SharedGroup }>()
const resettingAccount = defineModel<number | null>('resettingAccount', { required: true })
const { t } = useI18n()
const pageSize = 20
const page = ref(1)
const total = ref(0)
const accounts = ref<SharedAccount[]>([])
const loading = ref(true)
const failed = ref(false)
let pending: AbortController | undefined

async function load() {
  pending?.abort()
  const request = new AbortController()
  pending = request
  loading.value = true
  failed.value = false
  try {
    const result = await listAccounts(props.group.id, page.value, request.signal)
    if (request.signal.aborted) return
    accounts.value = result.items
    total.value = result.total
  } catch {
    if (!request.signal.aborted) failed.value = true
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

function changePage(value: number) {
  page.value = value
  void load()
}

onMounted(load)
onUnmounted(() => pending?.abort())
</script>
