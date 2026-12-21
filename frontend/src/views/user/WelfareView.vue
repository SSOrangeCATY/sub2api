<template>
  <AppLayout>
    <div class="welfare-page welfare-center">
      <header class="welfare-section-head">
        <div>
          <span class="welfare-eyebrow">WELFARE CENTER</span>
          <h1>{{ t('qqWelfare.centerTitle') }}</h1>
        </div>
        <button
          v-if="!binding || verified"
          class="ef-btn"
          :disabled="refreshing || busy"
          :aria-busy="refreshing"
          @click="load()"
        >
          <Icon name="refresh" size="sm" aria-hidden="true" />
          {{ t('qqWelfare.refresh') }}
        </button>
      </header>
      <p v-if="error" role="alert" class="welfare-notice">{{ error }}</p>
      <p v-if="message" role="status" class="welfare-notice">{{ message }}</p>
      <p v-if="loading || (busy && !snapshot)" role="status">{{ t('qqWelfare.loading') }}</p>
      <ProfileQQWelfareCard v-else-if="binding && !verified" :initial-binding="binding" @verified="unlock" />
      <template v-else-if="snapshot">
        <section class="welfare-account" :class="{ 'is-long': snapshot.points >= 1000 }" :aria-label="t('qqWelfare.myPoints')">
          <div>
            <span class="welfare-balance-label">
              <Icon name="sparkles" aria-hidden="true" />
              {{ t('qqWelfare.myPoints') }}
            </span>
            <strong>
              {{ snapshot.points.toLocaleString(locale) }}
              <small>{{ t('qqWelfare.pointsUnit') }}</small>
            </strong>
          </div>
          <button class="ef-btn" :disabled="busy || refreshing || snapshot.checked_in" @click="checkIn">
            <Icon :name="snapshot.checked_in ? 'check' : 'calendar'" aria-hidden="true" />
            {{ t(snapshot.checked_in ? 'qqWelfare.checkedIn' : 'qqWelfare.checkIn') }}
          </button>
          <p>{{ t('qqWelfare.checkinHint') }}</p>
        </section>
        <div class="welfare-columns">
          <section class="welfare-panel" aria-labelledby="welfare-products">
            <div class="welfare-section-head">
              <h2 id="welfare-products">{{ t('qqWelfare.products') }}</h2>
              <label class="welfare-filter">
                <input v-model="availableOnly" type="checkbox" />
                {{ t('qqWelfare.availableOnly') }}
              </label>
            </div>
            <p>{{ t('qqWelfare.autoCredit') }}</p>
            <p v-if="!products.length" class="welfare-empty">
              {{ t(snapshot.products.length ? 'qqWelfare.noAvailable' : 'qqWelfare.emptyProducts') }}
            </p>
            <article v-for="product in products" :key="product.id" class="welfare-reward-row">
              <span class="welfare-gift"><Icon name="gift" size="lg" aria-hidden="true" /></span>
              <div>
                <h3>{{ product.title }}</h3>
                <p>
                  <b>${{ product.balance_value }}</b>
                  · {{ t('qqWelfare.stock') }} {{ product.stock }}
                </p>
                <p v-if="product.expires_at">
                  {{ t('qqWelfare.endsAt', { time: formatTime(product.expires_at) }) }}
                </p>
              </div>
              <div class="welfare-cost">
                <strong>{{ product.points_cost }} {{ t('qqWelfare.pointsUnit') }}</strong>
                <small v-if="!canBuy(product)">{{ reason(product) }}</small>
              </div>
              <button
                class="ef-btn"
                :disabled="busy || refreshing || !canBuy(product)"
                @click="selected = product"
              >
                {{ t('qqWelfare.exchange') }}
              </button>
            </article>
          </section>
          <div class="welfare-side">
            <section class="welfare-panel" aria-labelledby="welfare-coupon">
              <h2 id="welfare-coupon">{{ t('qqWelfare.coupons') }}</h2>
              <p>{{ t('qqWelfare.oncePerAccount') }}</p>
              <form class="welfare-claim-form" @submit.prevent="claim">
                <label class="sr-only" for="welfare-code">{{ t('qqWelfare.enterCode') }}</label>
                <input
                  id="welfare-code"
                  v-model="coupon"
                  type="text"
                  required
                  autocomplete="off"
                  :placeholder="t('qqWelfare.enterCode')"
                  :disabled="busy"
                  :aria-invalid="!!coupon && !validCode"
                  aria-describedby="welfare-code-help"
                />
                <button class="ef-btn go" :disabled="busy || refreshing || !validCode">
                  {{ t('qqWelfare.claim') }}
                </button>
              </form>
              <p id="welfare-code-help" :class="{ 'is-invalid': coupon && !validCode }">
                {{ t(coupon && !validCode ? 'qqWelfare.codeFormat' : 'qqWelfare.paidHint') }}
              </p>
              <div class="welfare-paid">
                {{ t('qqWelfare.paidBalanceTotal') }}
                <strong>${{ snapshot.paid_balance_total ?? 0 }}</strong>
              </div>
            </section>
            <section class="welfare-panel" aria-labelledby="welfare-qq">
              <div class="welfare-section-head">
                <h2 id="welfare-qq">{{ t('qqWelfare.group') }}</h2>
                <span class="welfare-tag is-current">{{ t('qqWelfare.verified') }}</span>
              </div>
              <button
                v-if="snapshot.group_number"
                class="welfare-copy"
                type="button"
                :aria-label="t('qqWelfare.copyGroup', { group: snapshot.group_number })"
                @click="copyToClipboard(snapshot.group_number)"
              >
                {{ snapshot.group_number }}
                <Icon name="copy" size="sm" aria-hidden="true" />
              </button>
              <p>{{ t('qqWelfare.botHint') }}</p>
            </section>
          </div>
        </div>
        <section class="welfare-panel" aria-labelledby="welfare-orders">
          <div class="welfare-section-head">
            <h2 id="welfare-orders">{{ t('qqWelfare.orders') }}</h2>
            <input
              v-if="snapshot.orders.length"
              v-model.trim="query"
              type="search"
              :placeholder="t('qqWelfare.findOrder')"
              :aria-label="t('qqWelfare.findOrder')"
            />
          </div>
          <p v-if="!orders.length" class="welfare-empty">
            {{ t(snapshot.orders.length ? 'qqWelfare.noMatch' : 'qqWelfare.emptyOrders') }}
          </p>
          <article v-for="order in orders.slice(0, visibleCount)" :key="order.id" class="welfare-order-row">
            <div>
              <h3>{{ order.title }}</h3>
              <p>{{ formatTime(order.created_at) }} · UTC+8</p>
              <details>
                <summary>{{ t('qqWelfare.receipt') }}</summary>
                <code>{{ order.id }}</code>
              </details>
            </div>
            <div>
              <strong>+${{ order.balance_value }}</strong>
              <p>
                {{
                  order.points_cost
                    ? t('qqWelfare.cost', { count: order.points_cost })
                    : t('qqWelfare.coupons')
                }}
              </p>
            </div>
          </article>
          <button v-if="orders.length > visibleCount" class="ef-btn" @click="visibleCount += 5">
            {{ t('qqWelfare.showMore') }}
          </button>
        </section>
      </template>
      <ConfirmDialog
        :show="!!selected"
        :title="t('qqWelfare.confirmExchange')"
        :message="selected?.title ?? ''"
        :confirm-text="t('qqWelfare.exchange')"
        :loading="busy"
        @confirm="exchange"
        @cancel="selected = null"
      >
        <dl v-if="selected && snapshot" class="welfare-receipt">
          <div>
            <dt>{{ t('qqWelfare.spent') }}</dt>
            <dd>{{ selected.points_cost }}</dd>
          </div>
          <div>
            <dt>{{ t('qqWelfare.after') }}</dt>
            <dd>{{ snapshot.points - selected.points_cost }}</dd>
          </div>
          <div>
            <dt>{{ t('qqWelfare.credited') }}</dt>
            <dd>+${{ selected.balance_value }}</dd>
          </div>
        </dl>
      </ConfirmDialog>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import AppLayout from '@/components/layout/AppLayout.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import ProfileQQWelfareCard from '@/components/user/profile/ProfileQQWelfareCard.vue'
import { qqWelfare, type WelfareBinding, type WelfareProduct, type WelfareSnapshot } from '@/api/qqWelfare'
import { useAuthStore } from '@/stores/auth'
import { extractApiErrorMessage } from '@/utils/apiError'
import '@/styles/endfield/qq-welfare.css'
const { t, locale } = useI18n()
const auth = useAuthStore()
const { copyToClipboard } = useClipboard()
const binding = ref<WelfareBinding | null>(null)
const query = ref(''),
  visibleCount = ref(5),
  availableOnly = ref(false)
watch(query, () => {
  visibleCount.value = 5
})
const loading = ref(true),
  busy = ref(false),
  verified = ref(false),
  error = ref(''),
  message = ref(''),
  coupon = ref('')
const refreshing = ref(false)
const snapshot = ref<WelfareSnapshot | null>(null),
  selected = ref<WelfareProduct | null>(null)
const normalizedCode = computed(() => coupon.value.trim().toUpperCase())
const validCode = computed(() => /^[a-zA-Z0-9_-]{3,32}$/.test(coupon.value.trim()))
const now = ref(Date.now())
const soldOut = (item: WelfareProduct) => item.stock <= 0 || item.enabled === false
const expired = (item: WelfareProduct) => !!item.expires_at && Date.parse(item.expires_at) <= now.value
function canBuy(item: WelfareProduct) {
  return !soldOut(item) && !expired(item) && (snapshot.value?.points ?? 0) >= item.points_cost
}
function reason(item: WelfareProduct) {
  if (expired(item)) return t('qqWelfare.ended')
  if (soldOut(item)) return t('qqWelfare.soldOut')
  return t('qqWelfare.shortBy', { count: item.points_cost - (snapshot.value?.points ?? 0) })
}
const products = computed(() =>
  (snapshot.value?.products ?? []).filter((p) => !availableOnly.value || canBuy(p))
)
const orders = computed(() =>
  (snapshot.value?.orders ?? []).filter((o) =>
    [o.title, o.id].some((text) => text.toLowerCase().includes(query.value.toLowerCase()))
  )
)
const RETURN_REFRESH_MS = 60_000
let active = true,
  hasLoaded = false,
  lastRefreshedAt = 0,
  loadedDay = ''
// Persist an unresolved request across refreshes so retrying cannot purchase twice.
const pendingKey = (payload: string) => `welfare-request:${auth.user?.id}:${payload}`
function requestID(action: string, target: string) {
  const payload = `${action}:${target}`
  const pending = sessionStorage.getItem(pendingKey(payload))
  if (pending) {
    try {
      const data = JSON.parse(pending)
      if (data.payload === payload) return data.id as string
    } catch {
      /* replace corrupt local state */
    }
  }
  const id = crypto.randomUUID()
  sessionStorage.setItem(pendingKey(payload), JSON.stringify({ payload, id }))
  return id
}
async function load(silent = false) {
  if (!active || refreshing.value || busy.value) return
  loading.value = !hasLoaded
  refreshing.value = true
  if (!silent) {
    error.value = ''
    message.value = ''
  }
  const requestedDay = beijingDay(new Date())
  try {
    const status = await qqWelfare.binding()
    if (!active) return
    binding.value = status
    verified.value = status.verified && status.ready
    now.value = Date.now()
    if (verified.value) {
      const result = await qqWelfare.center()
      if (!active) return
      if (!result.snapshot) throw new Error(t('qqWelfare.failure'))
      snapshot.value = result.snapshot
    } else {
      snapshot.value = null
      selected.value = null
    }
    loadedDay = requestedDay
    lastRefreshedAt = Date.now()
  } catch (err) {
    if (active && !silent) error.value = extractApiErrorMessage(err) || t('qqWelfare.failure')
  } finally {
    if (active) {
      hasLoaded = true
      loading.value = false
      refreshing.value = false
    }
  }
}
async function unlock() {
  if (!verified.value) await load()
}
async function perform(action: 'checkin' | 'exchange' | 'claim', target = '', version = 0) {
  if (!active || busy.value || refreshing.value) return
  busy.value = true
  error.value = ''
  message.value = ''
  try {
    const id = action === 'checkin' ? '' : requestID(action, target)
    const result = await qqWelfare.action(
      action,
      id,
      action === 'claim' ? target : '',
      action === 'exchange' ? Number(target) : 0,
      version
    )
    if (action !== 'checkin') sessionStorage.removeItem(pendingKey(`${action}:${target}`))
    message.value = result.message
    selected.value = null
    if (action === 'claim') coupon.value = ''
    snapshot.value = null
    try {
      const updated = await qqWelfare.center()
      if (!updated.snapshot) throw new Error()
      snapshot.value = updated.snapshot
      loadedDay = beijingDay(new Date())
      lastRefreshedAt = Date.now()
      if (action !== 'checkin') await auth.refreshUser()
    } catch {
      error.value = t('qqWelfare.refreshFailed')
    }
  } catch (err) {
    selected.value = null
    error.value = extractApiErrorMessage(err) || t('qqWelfare.failure')
  } finally {
    busy.value = false
  }
}
const checkIn = () => perform('checkin')
const exchange = () =>
  selected.value && perform('exchange', String(selected.value.id), selected.value.version)
const claim = () => validCode.value && perform('claim', normalizedCode.value)
const formatTime = (value: string) =>
  new Intl.DateTimeFormat(locale.value, {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: 'Asia/Shanghai'
  }).format(new Date(value))
const beijingDay = (date: Date) =>
  new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit'
  }).format(date)
let dayTimer: ReturnType<typeof setInterval> | undefined
function refreshOnReturn() {
  if (!active || document.hidden || !verified.value || busy.value || refreshing.value || selected.value)
    return
  if (beijingDay(new Date()) !== loadedDay || Date.now() - lastRefreshedAt >= RETURN_REFRESH_MS)
    void load(true)
}
onMounted(() => {
  void load()
  window.addEventListener('focus', refreshOnReturn)
  document.addEventListener('visibilitychange', refreshOnReturn)
  dayTimer = setInterval(() => {
    now.value = Date.now()
    if (beijingDay(new Date()) !== loadedDay) refreshOnReturn()
  }, 30000)
})
onUnmounted(() => {
  active = false
  window.removeEventListener('focus', refreshOnReturn)
  document.removeEventListener('visibilitychange', refreshOnReturn)
  clearInterval(dayTimer)
})
</script>
