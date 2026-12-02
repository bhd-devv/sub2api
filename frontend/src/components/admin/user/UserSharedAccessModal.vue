<template>
  <BaseDialog
    :show="true"
    :title="t('sharedAccess.adminTitle', { email: user.email })"
    width="wide"
    :close-on-escape="!saving"
    :close-on-click-outside="!saving"
    :show-close-button="!saving"
    @close="$emit('close')"
  >
    <p v-if="loading" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <div v-else-if="loadFailed" class="space-y-2">
      <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('sharedAccess.loadFailed') }}</p>
      <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('sharedAccess.retry') }}</button>
    </div>
    <fieldset v-else :disabled="saving" class="space-y-5">
      <section class="space-y-3">
        <h4 class="font-semibold">{{ t('sharedAccess.keys') }}</h4>
        <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('sharedAccess.keyGrantHint') }}</p>
        <ul v-if="selectedKeys.length" class="flex flex-wrap gap-2">
          <li v-for="key in selectedKeys" :key="key.id">
            <button
              type="button"
              class="btn btn-secondary btn-sm max-w-full whitespace-normal break-all text-start"
              :aria-label="t('sharedAccess.removeKey', { name: key.name, id: key.id })"
              @click="toggleKey(key)"
            >
              {{ keyLabel(key) }} <Icon name="x" size="sm" />
            </button>
          </li>
        </ul>
        <form class="flex gap-2" @submit.prevent="searchKeys">
          <input v-model="keySearch" :aria-label="t('sharedAccess.searchKeys')" :placeholder="t('sharedAccess.searchKeys')" class="input min-w-0" maxlength="100" />
          <button type="submit" class="btn btn-secondary">{{ t('common.search') }}</button>
        </form>

        <p v-if="loadingKeys" role="status" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
        <div v-else-if="keysFailed" class="space-y-2">
          <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('sharedAccess.loadFailed') }}</p>
          <button type="button" class="btn btn-secondary btn-sm" @click="loadKeys">{{ t('sharedAccess.retry') }}</button>
        </div>
        <p v-else-if="!keys.length" class="text-sm text-gray-500">{{ t('sharedAccess.noMatches') }}</p>
        <ul v-else class="max-h-48 divide-y overflow-y-auto rounded-lg border border-gray-200 dark:divide-dark-600 dark:border-dark-600">
          <li v-for="key in keys" :key="key.id">
            <label class="flex cursor-pointer items-start gap-3 px-3 py-2 text-sm">
              <input type="checkbox" class="mt-0.5 rounded" :checked="selectedKeys.some(item => item.id === key.id)" @change="toggleKey(key)" />
              <span class="min-w-0 break-all">{{ keyLabel(key) }}</span>
            </label>
          </li>
        </ul>
        <Pagination
          v-if="keyTotal > pageSize && !keysFailed"
          :page="keyPage"
          :page-size="pageSize"
          :total="keyTotal"
          :show-page-size-selector="false"
          @update:page="changePage"
        />
      </section>

      <section class="space-y-3">
        <h4 class="font-semibold">{{ t('sharedAccess.groups') }}</h4>
        <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('sharedAccess.groupGrantHint') }}</p>
        <input v-model="groupSearch" :aria-label="t('sharedAccess.searchGroups')" :placeholder="t('sharedAccess.searchGroups')" class="input" />
        <p v-if="!visibleGroups.length" class="text-sm text-gray-500">{{ t('sharedAccess.noMatches') }}</p>
        <ul v-else class="max-h-48 divide-y overflow-y-auto rounded-lg border border-gray-200 dark:divide-dark-600 dark:border-dark-600">
          <li v-for="group in visibleGroups" :key="group.id">
            <label class="flex cursor-pointer items-start gap-3 px-3 py-2 text-sm">
              <input v-model="selectedGroupIDs" type="checkbox" :value="group.id" class="mt-0.5 rounded" />
              <span class="min-w-0 break-all">{{ group.name }} · {{ group.platform }} · #{{ group.id }}</span>
            </label>
          </li>
        </ul>
      </section>
    </fieldset>

    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" :disabled="saving" @click="$emit('close')">{{ t('common.cancel') }}</button>
        <button type="button" class="btn btn-primary" :disabled="loading || loadFailed || saving" @click="save">
          {{ saving ? t('common.loading') : t('common.save') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getAllIncludingInactive } from '@/api/admin/groups'
import { getGrants, listKeyChoices, saveGrants, type SharedGroup, type SharedKey } from '@/api/sharedAccess'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import type { AdminUser } from '@/types'

const props = defineProps<{ user: AdminUser }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const lifetime = new AbortController()
let keyRequest: AbortController | undefined

const pageSize = 20
const loading = ref(true)
const loadFailed = ref(false)
const saving = ref(false)
const keys = ref<SharedKey[]>([])
const selectedKeys = ref<SharedKey[]>([])
const selectedGroupIDs = ref<number[]>([])
const groups = ref<SharedGroup[]>([])
const keySearch = ref('')
const activeKeySearch = ref('')
const groupSearch = ref('')
const keyPage = ref(1)
const keyTotal = ref(0)
const loadingKeys = ref(false)
const keysFailed = ref(false)

const visibleGroups = computed(() => {
  const query = groupSearch.value.trim().toLowerCase()
  return groups.value.filter(group =>
    selectedGroupIDs.value.includes(group.id) || `${group.name} ${group.platform} ${group.id}`.toLowerCase().includes(query)
  )
})

function keyLabel(key: SharedKey) {
  return [key.name, key.owner_email, `#${key.id}`].filter(Boolean).join(' · ')
}

function toggleKey(key: SharedKey) {
  if (selectedKeys.value.some(item => item.id === key.id)) {
    selectedKeys.value = selectedKeys.value.filter(item => item.id !== key.id)
  } else {
    selectedKeys.value = [...selectedKeys.value, key]
  }
}

async function load() {
  loading.value = true
  loadFailed.value = false
  try {
    const [grants, availableGroups] = await Promise.all([
      getGrants(props.user.id, lifetime.signal),
      getAllIncludingInactive(),
    ])
    if (lifetime.signal.aborted) return
    selectedKeys.value = grants.api_keys
    selectedGroupIDs.value = grants.groups.map(group => group.id)
    groups.value = availableGroups
    void loadKeys()
  } catch {
    if (!lifetime.signal.aborted) loadFailed.value = true
  } finally {
    if (!lifetime.signal.aborted) loading.value = false
  }
}

async function loadKeys() {
  keyRequest?.abort()
  const request = new AbortController()
  keyRequest = request
  loadingKeys.value = true
  keysFailed.value = false
  try {
    const result = await listKeyChoices(props.user.id, activeKeySearch.value, keyPage.value, request.signal)
    if (request.signal.aborted) return
    keys.value = result.items
    keyTotal.value = result.total
  } catch {
    if (!request.signal.aborted) keysFailed.value = true
  } finally {
    if (!request.signal.aborted) loadingKeys.value = false
  }
}

function searchKeys() {
  activeKeySearch.value = keySearch.value.trim()
  changePage(1)
}

function changePage(page: number) {
  keyPage.value = page
  void loadKeys()
}

async function save() {
  if (saving.value || loading.value || loadFailed.value) return
  saving.value = true
  try {
    await saveGrants(props.user.id, selectedKeys.value.map(key => key.id), selectedGroupIDs.value)
    appStore.showSuccess(t('sharedAccess.saved'))
    emit('close')
  } catch {
    appStore.showError(t('sharedAccess.saveFailed'))
  } finally {
    saving.value = false
  }
}

onMounted(load)
onUnmounted(() => {
  lifetime.abort()
  keyRequest?.abort()
})
</script>
