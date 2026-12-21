<template>
  <AppLayout>
    <div class="welfare-page welfare-admin">
      <header class="welfare-section-head">
        <div>
          <span class="welfare-eyebrow">QQ BOT</span>
          <h1>{{ t('qqWelfare.adminTitle') }}</h1>
          <p>{{ t('qqWelfare.adminDescription') }}</p>
        </div>
        <button class="ef-btn" type="button" :disabled="busy || loading" @click="load">
          {{ t('qqWelfare.refresh') }}
        </button>
      </header>
      <p v-if="error" class="welfare-notice" role="alert">{{ error }}</p>
      <p v-if="success" role="status" class="welfare-notice">{{ success }}</p>
      <p v-if="loading">{{ t('qqWelfare.loading') }}</p>
      <template v-if="data">
        <div class="welfare-metrics">
          <div>
            <label>{{ t('qqWelfare.accounts') }}</label>
            <strong>{{ data.verified_accounts }}</strong>
          </div>
          <div>
            <label>{{ t('qqWelfare.productCount') }}</label>
            <strong>{{ data.products.length }}</strong>
          </div>
          <div>
            <label>{{ t('qqWelfare.lastEvent') }}</label>
            <strong class="is-time">{{ formatTime(data.config.last_bot_seen_at) }}</strong>
          </div>
        </div>
        <section class="welfare-panel">
          <div class="welfare-section-head">
            <h2>{{ t('qqWelfare.configTitle') }}</h2>
            <div class="welfare-actions">
              <span class="welfare-tag" :class="{ 'is-current': data.config.enabled }">
                {{ t(data.config.enabled ? 'qqWelfare.enabledState' : 'qqWelfare.disabledState') }}
              </span>
              <span class="welfare-tag" :class="{ 'is-current': data.config.group_open_id }">
                {{ t(data.config.group_open_id ? 'qqWelfare.groupLinked' : 'qqWelfare.groupUnlinked') }}
              </span>
            </div>
          </div>
          <form @submit.prevent="saveConfig">
            <div class="welfare-fields">
              <label>
                {{ t('qqWelfare.group') }}
                <input
                  v-model.trim="groupNumber"
                  required
                  inputmode="numeric"
                  pattern="[0-9]{5,16}"
                  maxlength="16"
                />
              </label>
              <label class="welfare-check">
                <input v-model="enabled" type="checkbox" />
                {{ t('qqWelfare.enabled') }}
              </label>
              <label class="welfare-check">
                <input v-model="requireQQForAPI" type="checkbox" />
                {{ t('qqWelfare.requireQQForAPI') }}
              </label>
            </div>
            <p>{{ t('qqWelfare.apiGateHint') }}</p>
            <button class="ef-btn go" :disabled="busy" type="submit">{{ t('qqWelfare.saveConfig') }}</button>
            <button
              class="ef-btn"
              :disabled="busy || loading || !data.config.group_number || configChanged || !!groupCode"
              type="button"
              @click="generateGroupCode"
            >
              {{ t('qqWelfare.bindGroup') }}
            </button>
          </form>
          <p>{{ t(configChanged ? 'qqWelfare.saveGroup' : 'qqWelfare.groupHint') }}</p>
          <p v-if="expired" role="status">{{ t('qqWelfare.expired') }}</p>
          <div v-if="groupCode && !configChanged" class="welfare-code-box">
            <code>{{ groupCommand }}</code>
            <p role="timer">{{ t('qqWelfare.remaining', { time: countdown }) }}</p>
            <button class="ef-btn" type="button" @click="copyToClipboard(groupCommand)">
              {{ t('qqWelfare.copy') }}
            </button>
          </div>
        </section>
        <QQChatPanel />
        <div class="welfare-tools">
          <nav class="welfare-tabs" role="tablist" :aria-label="t('qqWelfare.adminTitle')">
            <button
              v-for="key in tabs"
              :id="`welfare-tab-${key}`"
              :key="key"
              class="ef-btn"
              type="button"
              role="tab"
              :tabindex="tab === key ? 0 : -1"
              @keydown="navigateTab($event, key)"
              :aria-selected="tab === key"
              :aria-controls="`welfare-panel-${key}`"
              @click="switchTab(key)"
            >
              {{ t(`qqWelfare.${key}`) }}
            </button>
          </nav>
          <input
            v-model.trim="query"
            type="search"
            :aria-label="t('qqWelfare.searchAdmin')"
            :placeholder="t('qqWelfare.searchAdmin')"
          />
        </div>
        <p>{{ t('qqWelfare.timeHint') }}</p>
        <section
          v-if="tab === 'products'"
          id="welfare-panel-products"
          role="tabpanel"
          aria-labelledby="welfare-tab-products"
        >
          <div class="welfare-section-head">
            <p>{{ t('qqWelfare.rewardHint') }}</p>
            <button class="ef-btn go" type="button" :disabled="busy" @click="product = emptyProduct()">
              {{ t('qqWelfare.newProduct') }}
            </button>
          </div>
          <form v-if="product" class="welfare-panel" @submit.prevent="saveProduct">
            <h3>{{ t(product.id ? 'qqWelfare.edit' : 'qqWelfare.newProduct') }}</h3>
            <div class="welfare-fields">
              <label>
                {{ t('qqWelfare.title') }}
                <input v-model.trim="product.title" required maxlength="80" />
              </label>
              <label>
                {{ t('qqWelfare.points') }}
                <input
                  v-model.number="product.points_cost"
                  required
                  type="number"
                  min="1"
                  max="1000000"
                  step="1"
                />
              </label>
              <label>
                {{ t('qqWelfare.value') }}
                <input
                  v-model.number="product.balance_value"
                  required
                  type="number"
                  min="0.00000001"
                  max="10000"
                  step="0.00000001"
                />
              </label>
              <label>
                {{ t('qqWelfare.stock') }}
                <input v-model.number="product.stock" required type="number" min="0" max="1000000" step="1" />
              </label>
              <label>
                {{ t('qqWelfare.expiry') }}
                <input v-model="expiry" type="datetime-local" />
              </label>
              <label class="welfare-check">
                <input v-model="product.enabled" type="checkbox" />
                {{ t('qqWelfare.publish') }}
              </label>
            </div>
            <button class="ef-btn go" :disabled="busy" type="submit">{{ t('qqWelfare.save') }}</button>
            <button class="ef-btn" :disabled="busy" type="button" @click="product = null">
              {{ t('qqWelfare.cancel') }}
            </button>
          </form>
          <div class="welfare-table-scroll">
            <table class="welfare-table">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>{{ t('qqWelfare.title') }}</th>
                  <th>{{ t('qqWelfare.points') }}</th>
                  <th>{{ t('qqWelfare.value') }}</th>
                  <th>{{ t('qqWelfare.stock') }}</th>
                  <th>{{ t('qqWelfare.status') }}</th>
                  <th>{{ t('qqWelfare.edit') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="p in products" :key="p.id">
                  <td data-label="ID">
                    <div>{{ p.id }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.title')">
                    <div>{{ p.title }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.points')">
                    <div>{{ p.points_cost }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.value')">
                    <div>${{ p.balance_value }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.stock')">
                    <div>{{ p.stock }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.status')">
                    <div>
                      <span class="welfare-tag" :class="{ 'is-current': state(p) === 'available' }">
                        {{ t('qqWelfare.' + state(p)) }}
                      </span>
                    </div>
                  </td>
                  <td :data-label="t('qqWelfare.edit')">
                    <div>
                      <button class="ef-btn" type="button" :disabled="busy" @click="editProduct(p)">
                        {{ t('qqWelfare.edit') }}
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="!products.length" class="welfare-empty">
            {{ t(data.products.length ? 'qqWelfare.noMatch' : 'qqWelfare.emptyProducts') }}
          </p>
        </section>
        <section
          v-if="tab === 'coupons'"
          id="welfare-panel-coupons"
          role="tabpanel"
          aria-labelledby="welfare-tab-coupons"
        >
          <div class="welfare-section-head">
            <p>{{ t('qqWelfare.couponHint') }}</p>
            <button class="ef-btn go" type="button" :disabled="busy" @click="coupon = emptyCoupon()">
              {{ t('qqWelfare.newCoupon') }}
            </button>
          </div>
          <form v-if="coupon" class="welfare-panel" @submit.prevent="saveCoupon">
            <h3>{{ t(coupon.id ? 'qqWelfare.edit' : 'qqWelfare.newCoupon') }}</h3>
            <div class="welfare-fields">
              <label>
                {{ t('qqWelfare.code') }}
                <input
                  v-model.trim="coupon.code"
                  required
                  pattern="[A-Za-z0-9_\-]{3,32}"
                  maxlength="32"
                  :readonly="!!coupon.id"
                />
              </label>
              <label>
                {{ t('qqWelfare.title') }}
                <input v-model.trim="coupon.title" required maxlength="80" />
              </label>
              <label>
                {{ t('qqWelfare.value') }}
                <input
                  v-model.number="coupon.balance_value"
                  required
                  type="number"
                  min="0.00000001"
                  max="10000"
                  step="0.00000001"
                />
              </label>
              <label>
                {{ t('qqWelfare.minPaidBalance') }}
                <input
                  v-model.number="coupon.min_paid_balance"
                  required
                  type="number"
                  min="0"
                  max="100000000"
                  step="0.00000001"
                />
              </label>
              <label>
                {{ t('qqWelfare.maxClaims') }}
                <input
                  v-model.number="coupon.max_claims"
                  required
                  type="number"
                  min="0"
                  max="1000000"
                  step="1"
                />
              </label>
              <label>
                {{ t('qqWelfare.expiry') }}
                <input v-model="expiry" type="datetime-local" />
              </label>
              <label class="welfare-check">
                <input v-model="coupon.enabled" type="checkbox" />
                {{ t('qqWelfare.publish') }}
              </label>
            </div>
            <p v-if="coupon.id">{{ t('qqWelfare.couponImmutable') }}</p>
            <button class="ef-btn go" :disabled="busy" type="submit">{{ t('qqWelfare.save') }}</button>
            <button class="ef-btn" :disabled="busy" type="button" @click="coupon = null">
              {{ t('qqWelfare.cancel') }}
            </button>
          </form>
          <div class="welfare-table-scroll">
            <table class="welfare-table">
              <thead>
                <tr>
                  <th>{{ t('qqWelfare.code') }}</th>
                  <th>{{ t('qqWelfare.title') }}</th>
                  <th>{{ t('qqWelfare.value') }}</th>
                  <th>{{ t('qqWelfare.minPaidLabel') }}</th>
                  <th>{{ t('qqWelfare.claimed') }}</th>
                  <th>{{ t('qqWelfare.status') }}</th>
                  <th>{{ t('qqWelfare.edit') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="p in coupons" :key="p.id">
                  <td :data-label="t('qqWelfare.code')">
                    <div>
                      <button
                        type="button"
                        class="welfare-copy"
                        :aria-label="t('qqWelfare.copiedCode') + ' ' + p.code"
                        @click="copyToClipboard(p.code)"
                      >
                        <code>{{ p.code }}</code>
                        <Icon name="copy" size="sm" aria-hidden="true" />
                      </button>
                    </div>
                  </td>
                  <td :data-label="t('qqWelfare.title')">
                    <div>{{ p.title }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.value')">
                    <div>${{ p.balance_value }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.minPaidLabel')">
                    <div>${{ p.min_paid_balance }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.claimed')">
                    <div>{{ p.claimed }} / {{ p.max_claims || '∞' }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.status')">
                    <div>
                      <span class="welfare-tag" :class="{ 'is-current': state(p) === 'available' }">
                        {{ t('qqWelfare.' + state(p)) }}
                      </span>
                    </div>
                  </td>
                  <td :data-label="t('qqWelfare.edit')">
                    <div>
                      <button class="ef-btn" :disabled="busy" type="button" @click="editCoupon(p)">
                        {{ t('qqWelfare.edit') }}
                      </button>
                      <button
                        class="ef-btn"
                        :disabled="busy || claimsLoading"
                        type="button"
                        @click="openClaims(p)"
                      >
                        {{ t('qqWelfare.claimDetails') }}
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="!coupons.length" class="welfare-empty">
            {{ t(data.coupons.length ? 'qqWelfare.noMatch' : 'qqWelfare.emptyCoupons') }}
          </p>
        </section>
        <section
          v-if="selectedCoupon && tab === 'coupons'"
          class="welfare-panel welfare-claims"
          tabindex="-1"
          :aria-label="t('qqWelfare.claimDetails')"
        >
          <div class="welfare-section-head">
            <h3>{{ t('qqWelfare.claimDetails') }} · {{ selectedCoupon.code }}</h3>
            <button class="ef-btn" type="button" @click="selectedCoupon = null">
              {{ t('qqWelfare.close') }}
            </button>
          </div>
          <p>
            {{ selectedCoupon.title }} · {{ t('qqWelfare.minPaidBalance') }} ${{
              selectedCoupon.min_paid_balance
            }}
            · {{ t('qqWelfare.claimed') }} {{ claims?.total ?? '—' }}
          </p>
          <p v-if="claimsLoading">{{ t('qqWelfare.loading') }}</p>
          <div v-else-if="claims" class="welfare-table-scroll">
            <table class="welfare-table">
              <thead>
                <tr>
                  <th>{{ t('qqWelfare.user') }}</th>
                  <th>{{ t('qqWelfare.value') }}</th>
                  <th>{{ t('qqWelfare.time') }}</th>
                  <th>{{ t('qqWelfare.receipt') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="o in claims.orders" :key="o.id">
                  <td :data-label="t('qqWelfare.user')">
                    <div>
                      <strong>{{ o.username || o.email || `#${o.user_id}` }}</strong>
                      <div v-if="o.username && o.email">{{ o.email }}</div>
                      <small>#{{ o.user_id }}</small>
                    </div>
                  </td>
                  <td :data-label="t('qqWelfare.value')">
                    <div>${{ o.balance_value }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.time')">
                    <div>{{ formatTime(o.created_at) }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.receipt')">
                    <div>
                      <code>{{ o.id }}</code>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
            <p v-if="!claims.orders.length">{{ t('qqWelfare.emptyOrders') }}</p>
          </div>
          <div class="welfare-section-head">
            <button
              class="ef-btn"
              type="button"
              :disabled="claimsLoading || claimsPage <= 1"
              @click="loadClaims(claimsPage - 1)"
            >
              {{ t('qqWelfare.previous') }}
            </button>
            <span>{{ claimsPage }}</span>
            <button
              class="ef-btn"
              type="button"
              :disabled="claimsLoading || !claims || claimsPage * 20 >= claims.total"
              @click="loadClaims(claimsPage + 1)"
            >
              {{ t('qqWelfare.next') }}
            </button>
          </div>
        </section>
        <section
          v-if="tab === 'orders'"
          id="welfare-panel-orders"
          role="tabpanel"
          aria-labelledby="welfare-tab-orders"
        >
          <div class="welfare-table-scroll">
            <table class="welfare-table">
              <thead>
                <tr>
                  <th>{{ t('qqWelfare.receipt') }}</th>
                  <th>{{ t('qqWelfare.user') }}</th>
                  <th>{{ t('qqWelfare.title') }}</th>
                  <th>{{ t('qqWelfare.spent') }}</th>
                  <th>{{ t('qqWelfare.value') }}</th>
                  <th>{{ t('qqWelfare.time') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="o in orders" :key="o.id">
                  <td :data-label="t('qqWelfare.receipt')">
                    <div>
                      <code>{{ o.id }}</code>
                    </div>
                  </td>
                  <td :data-label="t('qqWelfare.user')">
                    <div>
                      <strong>{{ o.username || o.email || `#${o.user_id}` }}</strong>
                      <div v-if="o.username && o.email">{{ o.email }}</div>
                      <small>#{{ o.user_id }}</small>
                    </div>
                  </td>
                  <td :data-label="t('qqWelfare.title')">
                    <div>{{ o.title }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.spent')">
                    <div>{{ o.points_cost }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.value')">
                    <div>${{ o.balance_value }}</div>
                  </td>
                  <td :data-label="t('qqWelfare.time')">
                    <div>{{ formatTime(o.created_at) }}</div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="!orders.length" class="welfare-empty">
            {{ t(data.orders.length ? 'qqWelfare.noMatch' : 'qqWelfare.emptyOrders') }}
          </p>
        </section>
        <p>{{ t('qqWelfare.commandHint') }}</p>
      </template>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import QQChatPanel from "./QQChatPanel.vue"
import { computed, nextTick, ref, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useWelfareCode } from '@/composables/useWelfareCode'
import AppLayout from '@/components/layout/AppLayout.vue'
import {
  qqWelfare,
  type WelfareAdmin,
  type WelfareProduct,
  type WelfareCoupon,
  type WelfareCouponClaims
} from '@/api/qqWelfare'
import { useClipboard } from '@/composables/useClipboard'
import { extractApiErrorMessage } from '@/utils/apiError'
import '@/styles/endfield/qq-welfare.css'
const { t } = useI18n(),
  { copyToClipboard } = useClipboard()
const data = ref<WelfareAdmin | null>(null),
  busy = ref(false),
  loading = ref(true),
  error = ref(''),
  success = ref('')
const requireQQForAPI = ref(false)
const selectedCoupon = ref<WelfareCoupon | null>(null),
  claims = ref<WelfareCouponClaims | null>(null),
  claimsPage = ref(1),
  claimsLoading = ref(false)
const enabled = ref(true),
  groupNumber = ref(''),
  expiry = ref('')
const tabs = ['products', 'coupons', 'orders'] as const
const tab = ref<(typeof tabs)[number]>('products')
const product = ref<WelfareProduct | null>(null),
  coupon = ref<WelfareCoupon | null>(null)
const { code: groupCode, expired, countdown, start, clear } = useWelfareCode()
const configChanged = computed(() => groupNumber.value !== data.value?.config.group_number)
const query = ref('')
function matches(...fields: (string | number | undefined)[]) {
  return fields.some((value) =>
    String(value ?? '')
      .toLowerCase()
      .includes(query.value.toLowerCase())
  )
}
const products = computed(() => data.value?.products.filter((p) => matches(p.id, p.title)) ?? [])
const coupons = computed(() => data.value?.coupons.filter((c) => matches(c.id, c.title, c.code)) ?? [])
const orders = computed(
  () =>
    data.value?.orders.filter((o) => matches(o.id, o.title, o.user_id, o.username, o.email, o.coupon_code)) ??
    []
)
const now = ref(Date.now())
let timer: ReturnType<typeof setInterval>
onMounted(() => {
  timer = setInterval(() => {
    now.value = Date.now()
  }, 30000)
})
onUnmounted(() => clearInterval(timer))
function state(item: WelfareProduct | WelfareCoupon) {
  if (!item.enabled) return 'offline'
  if (item.expires_at && Date.parse(item.expires_at) <= now.value) return 'ended'
  if ('stock' in item) return item.stock > 0 ? 'available' : 'soldOut'
  return item.max_claims && item.claimed >= item.max_claims ? 'claimLimit' : 'available'
}
function navigateTab(event: KeyboardEvent, key: (typeof tabs)[number]) {
  const i = tabs.indexOf(key)
  const targets: Record<string, number> = {
    ArrowLeft: (i + tabs.length - 1) % tabs.length,
    ArrowRight: (i + 1) % tabs.length,
    Home: 0,
    End: tabs.length - 1
  }
  const index = targets[event.key]
  if (index === undefined) return
  const target = tabs[index]
  if (!target) return
  event.preventDefault()
  switchTab(target)
  document.getElementById(`welfare-tab-${target}`)?.focus()
}
function switchTab(key: (typeof tabs)[number]) {
  if (tab.value === key) return
  tab.value = key
  product.value = null
  coupon.value = null
  selectedCoupon.value = null
  query.value = ''
}
const groupCommand = computed(() => `${t('qqWelfare.groupCommand')} ${groupCode.value}`)
const formatTime = (value: string | null) =>
  value
    ? new Date(value).toLocaleString(undefined, { timeZone: 'Asia/Shanghai', hour12: false })
    : t('qqWelfare.never')
const localDate = (value: string | null) =>
  value
    ? new Date(new Date(value).getTime() - new Date(value).getTimezoneOffset() * 60000)
        .toISOString()
        .slice(0, 16)
    : ''
function emptyProduct(): WelfareProduct {
  focusEditor()
  expiry.value = ''
  return {
    id: 0,
    version: 0,
    title: '',
    points_cost: 1,
    balance_value: 0,
    stock: 0,
    enabled: false,
    expires_at: null
  }
}
function emptyCoupon(): WelfareCoupon {
  focusEditor()
  expiry.value = ''
  return {
    id: 0,
    code: '',
    title: '',
    balance_value: 0,
    min_paid_balance: 0,
    max_claims: 0,
    claimed: 0,
    enabled: false,
    expires_at: null
  }
}
function focusEditor() {
  void nextTick(() =>
    document
      .querySelector<HTMLInputElement>('.welfare-admin form.welfare-panel input:not([readonly])')
      ?.focus()
  )
}
function editProduct(p: WelfareProduct) {
  focusEditor()
  product.value = { ...p }
  expiry.value = localDate(p.expires_at)
}
function editCoupon(p: WelfareCoupon) {
  focusEditor()
  coupon.value = { ...p }
  expiry.value = localDate(p.expires_at)
}
async function load() {
  loading.value = true
  error.value = ''
  try {
    const updated = await qqWelfare.admin()
    if (
      data.value?.config.group_number !== updated.config.group_number ||
      data.value?.config.group_open_id !== updated.config.group_open_id
    )
      clear()
    data.value = updated
    enabled.value = data.value.config.enabled
    groupNumber.value = data.value.config.group_number
    requireQQForAPI.value = !!data.value.config.require_qq_for_api
  } catch (err) {
    error.value = extractApiErrorMessage(err) || t('qqWelfare.failure')
  } finally {
    loading.value = false
  }
}
async function run(action: () => Promise<unknown>) {
  busy.value = true
  error.value = ''
  success.value = ''
  try {
    await action()
    success.value = t('qqWelfare.saved')
    await load()
  } catch (err) {
    error.value = extractApiErrorMessage(err) || t('qqWelfare.failure')
  } finally {
    busy.value = false
  }
}
async function saveConfig() {
  if (
    data.value?.config.group_open_id &&
    groupNumber.value !== data.value.config.group_number &&
    !window.confirm(t('qqWelfare.groupChanged'))
  )
    return
  await run(async () => {
    await qqWelfare.config(enabled.value, groupNumber.value, requireQQForAPI.value)
    clear()
  })
}
async function generateGroupCode() {
  if (busy.value || configChanged.value || groupCode.value) return
  busy.value = true
  error.value = ''
  success.value = ''
  try {
    start(await qqWelfare.groupCode())
  } catch (err) {
    error.value = extractApiErrorMessage(err) || t('qqWelfare.failure')
  } finally {
    busy.value = false
  }
}
async function saveProduct() {
  if (!product.value) return
  const item = { ...product.value, expires_at: expiry.value ? new Date(expiry.value).toISOString() : null }
  await run(async () => {
    await qqWelfare.product(item)
    product.value = null
  })
}
async function saveCoupon() {
  if (!coupon.value) return
  const item = { ...coupon.value, expires_at: expiry.value ? new Date(expiry.value).toISOString() : null }
  await run(async () => {
    await qqWelfare.coupon(item)
    coupon.value = null
  })
}
async function openClaims(p: WelfareCoupon) {
  selectedCoupon.value = { ...p }
  claims.value = null
  claimsPage.value = 1
  await nextTick()
  document.querySelector<HTMLElement>('.welfare-claims')?.focus()
  await loadClaims(1)
}
async function loadClaims(page: number) {
  if (!selectedCoupon.value) return
  const id = selectedCoupon.value.id
  claimsLoading.value = true
  error.value = ''
  try {
    const result = await qqWelfare.couponClaims(id, page)
    if (selectedCoupon.value?.id === id) {
      claims.value = result
      claimsPage.value = page
    }
  } catch (err) {
    error.value = extractApiErrorMessage(err) || t('qqWelfare.failure')
  } finally {
    claimsLoading.value = false
  }
}
onMounted(load)
</script>
