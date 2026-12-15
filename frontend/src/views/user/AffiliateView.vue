<template>
  <AppLayout>
    <div class="pt-affiliate-layout space-y-6">
      <div v-if="loading" class="flex justify-center py-12">
        <div
          class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
        ></div>
      </div>

      <template v-else-if="detail">
        <header class="referral-strip">
          <div>
            <span class="referral-kicker">// REFERRALS</span>
            <h2>{{ t('affiliate.title') }}</h2>
            <p>{{ t('affiliate.description') }}</p>
          </div>
          <div class="referral-rate">
            <span>{{ t('affiliate.stats.rebateRate') }}</span>
            <strong>{{ formattedRebateRate }}<small>%</small></strong>
          </div>
        </header>

        <dl class="referral-metrics">
          <div><dt>{{ t('affiliate.stats.invitedUsers') }}</dt><dd>{{ formatCount(detail.aff_count) }}</dd></div>
          <div><dt>{{ t('affiliate.stats.totalQuota') }}</dt><dd>{{ formatCurrency(detail.aff_history_quota) }}</dd></div>
          <div><dt>{{ t('affiliate.stats.availableQuota') }}</dt><dd>{{ formatCurrency(detail.aff_quota) }}</dd></div>
          <div><dt>{{ t('affiliate.stats.frozenQuota') }}</dt><dd>{{ formatCurrency(detail.aff_frozen_quota) }}</dd></div>
        </dl>

        <section class="card p-5">
          <span class="referral-kicker">// SHARE</span>
          <div class="mt-5 grid gap-4 md:grid-cols-2">
            <div class="space-y-2">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('affiliate.yourCode') }}</p>
              <div class="flex flex-col items-stretch gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900 sm:flex-row sm:items-center">
                <code class="min-w-0 break-all text-sm font-semibold text-gray-900 dark:text-white sm:flex-1 sm:truncate">{{ detail.aff_code }}</code>
                <button class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0" @click="copyCode">
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyCode') }}</span>
                </button>
              </div>
            </div>

            <div class="space-y-2">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('affiliate.inviteLink') }}</p>
              <div class="flex flex-col items-stretch gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900 sm:flex-row sm:items-center">
                <code class="min-w-0 break-all text-sm text-gray-700 dark:text-gray-300 sm:flex-1 sm:truncate">{{ inviteLink }}</code>
                <button class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0" @click="copyInviteLink">
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyLink') }}</span>
                </button>
              </div>
            </div>
          </div>

          <ol class="referral-rules">
            <li>
              {{ t(detail.admin_paid_enabled ? 'affiliate.paidAdmin' : 'affiliate.paid', { rate: formattedRebateRate }) }}
              {{ detail.freeze_hours ? t('affiliate.frozen', { hours: detail.freeze_hours }) : t('affiliate.auto') }}
            </li>
            <li v-if="detail.activity_reward">
              {{ t('affiliate.activity', { days: detail.login_days, amount: formatCurrency(detail.activity_reward) }) }}
            </li>
          </ol>
        </section>

        <section class="card p-5">
          <span class="referral-kicker">// INVITER</span>
          <p v-if="detail.inviter_id" role="status" class="mt-2 font-semibold">{{ t('affiliate.bound') }}</p>
          <p v-else-if="bindingExpired" role="status" class="mt-2 text-sm">{{ t('affiliate.expired') }}</p>
          <form v-else class="referral-bind" @submit.prevent="bindInviter">
            <div>
              <label class="font-semibold" for="referral-code">{{ t('affiliate.referralCode') }}</label>
              <p id="binding-notice" class="text-sm">
                {{ t('affiliate.permanence') }}
                <time v-if="detail.binding_deadline" class="block" :datetime="detail.binding_deadline">
                  {{ t('affiliate.deadline', { date: formatDateTime(detail.binding_deadline) }) }}
                </time>
              </p>
            </div>
            <input id="referral-code" v-model.trim="referralCode" class="input uppercase" required minlength="4"
              maxlength="32" pattern="[a-zA-Z0-9_\-]+" :placeholder="t('affiliate.enterCode')" aria-describedby="binding-notice" />
            <button type="submit" class="btn btn-primary" :disabled="binding || !referralCode">
              {{ t(binding ? 'affiliate.binding' : 'affiliate.bind') }}
            </button>
          </form>
        </section>

        <div v-if="detail.aff_quota > 0 || detail.aff_frozen_quota > 0" class="card p-6">
          <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('affiliate.transfer.title') }}</h3>
              <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.transfer.description') }}</p>
            </div>
            <button
              class="btn btn-primary"
              :disabled="transferring || detail.aff_quota <= 0"
              @click="transferQuota"
            >
              <Icon v-if="transferring" name="refresh" size="sm" class="animate-spin" />
              <Icon v-else name="dollar" size="sm" />
              <span>{{ transferring ? t('affiliate.transfer.transferring') : t('affiliate.transfer.button') }}</span>
            </button>
          </div>
          <p v-if="detail.aff_quota <= 0" class="mt-3 text-sm text-amber-600 dark:text-amber-400">
            {{ t('affiliate.transfer.empty') }}
          </p>
        </div>

        <div class="card p-6">
          <span class="referral-kicker">// RECORDS</span>
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('affiliate.invitees.title') }}</h3>
          <div v-if="detail.invitees.length === 0" class="mt-4 rounded-xl border border-dashed border-gray-300 p-6 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-dark-400">
            {{ t('affiliate.invitees.empty') }}
          </div>
          <div v-else class="mt-4 overflow-x-auto">
            <ul class="invitees-mobile">
              <li v-for="item in detail.invitees" :key="item.user_id">
                <div><strong>{{ item.email || item.username }}</strong><b>{{ formatCurrency(item.total_rebate) }}</b></div>
                <div v-if="detail.activity_reward">
                  <span>{{ t('affiliate.loginProgress', { count: item.login_days || 0, days: detail.login_days }) }}</span>
                  <span>{{ t(item.rewarded ? 'affiliate.rewarded' : item.spent ? 'affiliate.spent' : 'affiliate.waiting') }}</span>
                </div>
                <span v-if="item.created_at">{{ formatDateTime(item.created_at) }}</span>
              </li>
            </ul>
            <table class="hidden w-full min-w-[560px] text-left text-sm md:table">
              <thead>
                <tr class="border-b border-gray-200 text-gray-500 dark:border-dark-700 dark:text-dark-400">
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.email') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.username') }}</th>
                  <th v-if="detail.activity_reward" class="px-3 py-2 font-medium">{{ t('affiliate.progress') }}</th>
                  <th class="px-3 py-2 font-medium text-right">{{ t('affiliate.invitees.columns.rebate') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.joinedAt') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in detail.invitees"
                  :key="item.user_id"
                  class="border-b border-gray-100 last:border-b-0 dark:border-dark-800"
                >
                  <td class="px-3 py-3 text-gray-900 dark:text-white">{{ item.email || '-' }}</td>
                  <td class="px-3 py-3 text-gray-700 dark:text-gray-300">{{ item.username || '-' }}</td>
                  <td v-if="detail.activity_reward" class="px-3 py-3">
                    <b v-if="item.rewarded">{{ t('affiliate.rewarded') }}</b>
                    <template v-else>
                      {{ t('affiliate.loginProgress', { count: item.login_days || 0, days: detail.login_days }) }}
                      · {{ t(item.spent ? 'affiliate.spent' : 'affiliate.waiting') }}
                    </template>
                  </td>
                  <td class="px-3 py-3 text-right font-medium text-emerald-600 dark:text-emerald-400">{{ formatCurrency(item.total_rebate) }}</td>
                  <td class="px-3 py-3 text-gray-700 dark:text-gray-300">{{ formatDateTime(item.created_at) || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import userAPI from '@/api/user'
import type { UserAffiliateDetail } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { formatCurrency, formatDateTime } from '@/utils/format'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()

const loading = ref(true)
const transferring = ref(false)
const detail = ref<UserAffiliateDetail | null>(null)

const referralCode = ref('')
const binding = ref(false)
const bindingExpired = ref(false)
let expiryTimer: ReturnType<typeof setTimeout> | undefined

watch(detail, (profile) => {
  clearTimeout(expiryTimer)
  if (!profile?.binding_deadline || profile.inviter_id) return
  const remaining = Date.parse(profile.binding_deadline) - (profile.server_time ? Date.parse(profile.server_time) : Date.now())
  bindingExpired.value = !Number.isFinite(remaining) || remaining < 0
  if (!bindingExpired.value) {
    expiryTimer = setTimeout(() => { bindingExpired.value = true }, remaining + 1)
  }
})
onUnmounted(() => clearTimeout(expiryTimer))


async function bindInviter() {
  if (binding.value || bindingExpired.value || !detail.value || detail.value.inviter_id) return
  const code = referralCode.value.trim().toUpperCase()
  if (code === detail.value.aff_code.toUpperCase()) {
    appStore.showError(t('affiliate.selfCode'))
    return
  }
  binding.value = true
  try {
    await userAPI.bindAffiliate(code)
    referralCode.value = ''
    appStore.showSuccess(t('affiliate.bound'))
    await loadAffiliateDetail(true)
  } catch (error) {
    if (extractApiErrorCode(error) === 'AFFILIATE_BINDING_EXPIRED') {
      bindingExpired.value = true
    } else {
      appStore.showError(t('affiliate.invalid'))
    }
  } finally {
    binding.value = false
  }
}

const inviteLink = computed(() => {
  if (!detail.value) return ''
  if (typeof window === 'undefined') return `/register?aff=${encodeURIComponent(detail.value.aff_code)}`
  return `${window.location.origin}/register?aff=${encodeURIComponent(detail.value.aff_code)}`
})

// Rebate rate is a percentage in the range [0, 100]; backend already clamps it.
// We trim trailing zeros (e.g. 20.00 → "20", 12.50 → "12.5") for a cleaner UI.
const formattedRebateRate = computed(() => {
  const v = detail.value?.effective_rebate_rate_percent ?? 0
  const rounded = Math.round(v * 100) / 100
  return Number.isInteger(rounded) ? String(rounded) : rounded.toString()
})

function formatCount(value: number): string {
  return value.toLocaleString()
}

async function loadAffiliateDetail(silent = false): Promise<void> {
  if (!silent) {
    loading.value = true
  }
  try {
    detail.value = await userAPI.getAffiliateDetail()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.loadFailed')))
  } finally {
    if (!silent) {
      loading.value = false
    }
  }
}

async function copyCode(): Promise<void> {
  if (!detail.value?.aff_code) return
  await copyToClipboard(detail.value.aff_code, t('affiliate.codeCopied'))
}

async function copyInviteLink(): Promise<void> {
  if (!inviteLink.value) return
  await copyToClipboard(inviteLink.value, t('affiliate.linkCopied'))
}

async function transferQuota(): Promise<void> {
  if (!detail.value || detail.value.aff_quota <= 0 || transferring.value) return
  transferring.value = true
  try {
    const resp = await userAPI.transferAffiliateQuota()
    appStore.showSuccess(t('affiliate.transfer.success', { amount: formatCurrency(resp.transferred_quota) }))
    await Promise.all([
      loadAffiliateDetail(true),
      authStore.refreshUser().catch(() => undefined),
    ])
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.transferFailed')))
  } finally {
    transferring.value = false
  }
}

onMounted(() => {
  void loadAffiliateDetail()
})
</script>

<style scoped>
.pt-affiliate-layout { font-variant-numeric: tabular-nums; color: var(--ef-ink); }
.pt-affiliate-layout > .card { background: var(--ef-panel) !important; color: var(--ef-ink); }
.invitees-mobile li { display: grid; gap: 5px; padding: 12px 0; border-top: 1px solid var(--ef-rule); font-size: 13px; color: var(--ef-ink-2); }
.invitees-mobile li div { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 8px; overflow-wrap: anywhere; }
.invitees-mobile li div:first-child { font-size: 15px; color: var(--ef-ink); }
@media (min-width: 768px) { .invitees-mobile { display: none; } }
.referral-strip {
  display: flex; align-items: center; justify-content: space-between; gap: 24px; flex-wrap: wrap;
  padding: clamp(20px, 4vw, 40px); background: #161616; color: #fff;
}
.referral-strip h2 { margin: 6px 0; font-size: clamp(26px, 3vw, 40px); font-weight: 800; }
.referral-strip p { font-size: 14px; color: #ccc; }
.referral-kicker { font: 750 12px var(--ef-font-ui); font-stretch: 125%; letter-spacing: .14em; }
.referral-rate { display: grid; justify-items: end; border-left: 1px solid #555; padding-left: 8%; }
.referral-rate span { background: var(--ef-signal); color: #161616; padding: 3px 10px; font-size: 13px; font-weight: 700; }
.referral-rate strong { font: 700 clamp(50px, 6vw, 80px)/1.12 var(--ef-font-ui); font-stretch: 125%; }
.referral-rate small { font-size: .5em; }
.referral-metrics { margin-top: 0 !important; display: grid; grid-template-columns: repeat(4,minmax(0,1fr)); background: var(--ef-panel); }
.referral-metrics div { padding: 18px 20px; border: solid var(--ef-rule); border-width: 0 1px 1px 0; overflow-wrap: anywhere; }
.referral-metrics dt, .referral-bind p, .referral-rules { font-size: 14px; color: var(--ef-ink-2); }
.referral-metrics dd { font: 700 clamp(21px,2.5vw,32px) var(--ef-font-ui); margin-top: 5px; }
.referral-rules { margin-top: 20px; counter-reset: rule; }
.referral-rules li { display: flex; align-items: baseline; gap: 12px; padding: 10px 0; border-top: 1px solid var(--ef-rule); }
.referral-rules li::before { counter-increment: rule; content: counter(rule, decimal-leading-zero); font: 700 13px var(--ef-font-ui); }
.referral-bind { display: grid; margin-top: 10px; grid-template-columns: 1fr minmax(160px, 32%) auto; gap: 12px; align-items: center; }
.pt-affiliate-layout .btn { min-height: 44px; }
.pt-affiliate-layout :focus-visible { outline: 2px solid var(--ef-ink); outline-offset: 3px; }
@media (max-width: 760px) {
  .referral-metrics { grid-template-columns: repeat(2,minmax(0,1fr)); }
  .referral-metrics div { padding: 14px; }
  .referral-bind { grid-template-columns: 1fr; }
  .referral-rate { display: flex; justify-content: space-between; align-items: center; width: 100%; padding: 8px 0 0; border-left: none; border-top: 1px solid #555; }
  .referral-strip { gap: 14px; }
}
</style>
