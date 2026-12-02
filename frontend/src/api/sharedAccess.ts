import { apiClient } from './client'
import type { PaginatedResponse } from '@/types'

export interface SharedKey {
  id: number
  name: string
  status: string
  owner_email?: string
}

interface SharedKeySpending extends SharedKey {
  today_cost: number
  last_30_day_cost: number
}

export interface SharedGroup {
  id: number
  name: string
  platform: string
}

export interface SharedAccount {
  id: number
  name: string
  platform: string
}

export interface SharedQuotaWindow {
  name: string
  unit: 'usd' | 'percent' | 'requests' | 'tokens'
  used: number
  limit: number
  resets_at?: string
}

export interface SharedAccountLimits {
  windows: SharedQuotaWindow[]
  local_reset: boolean
  reset_credits: number
  usage_available: boolean
}

export type SharedResetKind = 'local' | 'upstream'

interface SharedResetResult {
  outcome: 'reset' | 'unknown' | 'already_used' | 'not_limited' | 'cooldown' | 'ineligible'
  warning?: boolean
}

const userPath = '/user/shared-access'
const adminPath = (id: number) => `/admin/users/${id}/shared-access`
const groupPath = (id: number) => `${userPath}/groups/${id}/accounts`

export async function getGrants(id: number, signal: AbortSignal) {
  const { data } = await apiClient.get<{ api_keys: SharedKey[]; groups: SharedGroup[] }>(adminPath(id), { signal })
  return data
}

export async function listKeyChoices(id: number, search: string, page: number, signal: AbortSignal) {
  const { data } = await apiClient.get<PaginatedResponse<SharedKey>>(`${adminPath(id)}/keys`, {
    params: { page, search },
    signal,
  })
  return data
}

export async function saveGrants(id: number, apiKeyIDs: number[], groupIDs: number[]) {
  await apiClient.put(adminPath(id), { api_key_ids: apiKeyIDs, group_ids: groupIDs })
}

export async function getSharedAccess(signal: AbortSignal) {
  const { data } = await apiClient.get<{ api_keys: SharedKeySpending[]; groups: SharedGroup[] }>(userPath, { signal })
  return data
}

export async function revealKey(id: number, signal: AbortSignal) {
  const { data } = await apiClient.get<{ key: string }>(`${userPath}/keys/${id}`, { signal })
  return data.key
}

export async function listAccounts(group: number, page: number, signal: AbortSignal) {
  const { data } = await apiClient.get<PaginatedResponse<SharedAccount>>(groupPath(group), {
    params: { page },
    signal,
  })
  return data
}

export async function getLimits(group: number, account: number, signal: AbortSignal) {
  const { data } = await apiClient.get<SharedAccountLimits>(`${groupPath(group)}/${account}/limits`, { signal })
  return data
}

export async function resetLimit(group: number, account: number, kind: SharedResetKind) {
  const { data } = await apiClient.post<SharedResetResult>(`${groupPath(group)}/${account}/reset`, { kind }, {
    timeout: 90000,
    headers: { 'Idempotency-Key': globalThis.crypto.randomUUID() },
  })
  return data
}
