<template>
  <section class="welfare-panel welfare-verification" aria-labelledby="qq-welfare-title">
    <div class="welfare-section-head">
      <h2 id="qq-welfare-title">{{ t('qqWelfare.bindingTitle') }}</h2>
      <span v-if="status" class="welfare-tag" :class="{ 'is-current': status.verified }">
        {{ t(status.verified ? 'qqWelfare.verified' : 'qqWelfare.notVerified') }}
      </span>
    </div>
    <p v-if="status?.require_qq_for_api" class="welfare-notice">{{ t('qqWelfare.requireQQForAPI') }}</p>
    <p v-if="error" role="alert" class="welfare-notice">{{ error }}</p>
    <p v-if="loading" role="status">{{ t('qqWelfare.loading') }}</p>
    <template v-else-if="status">
      <p v-if="status.verified">{{ t('qqWelfare.bindingDone') }}</p>
      <p v-else-if="!status.ready" class="welfare-notice">{{ t('qqWelfare.unavailable') }}</p>
      <template v-else>
        <p>{{ t('qqWelfare.bindingDescription') }}</p>
        <ol class="welfare-steps">
          <li>
            {{ t('qqWelfare.join') }}
            <button
              class="welfare-copy"
              type="button"
              :aria-label="t('qqWelfare.copyGroup', { group: status.group_number })"
              @click="copyToClipboard(status.group_number)"
            >
              {{ status.group_number }}
              <Icon name="copy" size="sm" aria-hidden="true" />
            </button>
          </li>
          <li>
            {{ t('qqWelfare.generateHint') }}
            <button v-if="!code" class="ef-btn go" type="button" :disabled="busy" @click="generate">
              {{ t('qqWelfare.generate') }}
            </button>
            <p v-if="expired" role="status">{{ t('qqWelfare.expired') }}</p>
          </li>
          <li>
            {{ t('qqWelfare.sendCommand') }}
            <div v-if="code" class="welfare-code-box">
              <code>{{ command }}</code>
              <div class="welfare-actions">
                <button class="ef-btn go" type="button" @click="copyToClipboard(command)">
                  {{ t('qqWelfare.copy') }}
                </button>
                <span role="timer">{{ t('qqWelfare.remaining', { time: countdown }) }}</span>
              </div>
            </div>
          </li>
        </ol>
      </template>
    </template>
    <button class="ef-btn" type="button" :disabled="loading || busy" @click="load()">
      {{ t('qqWelfare.refresh') }}
    </button>
  </section>
</template>
<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { qqWelfare, type WelfareBinding } from '@/api/qqWelfare'
import { useClipboard } from '@/composables/useClipboard'
import { useWelfareCode } from '@/composables/useWelfareCode'
import { extractApiErrorMessage } from '@/utils/apiError'
import '@/styles/endfield/qq-welfare.css'

const props = defineProps<{ initialBinding?: WelfareBinding }>()
const { t } = useI18n()
const emit = defineEmits<{ verified: [] }>()
const { copyToClipboard } = useClipboard()
const { code, countdown, expired, clear, start } = useWelfareCode()
const status = ref<WelfareBinding | null>(props.initialBinding ?? null)
const loading = ref(false),
  busy = ref(false),
  error = ref('')
const command = computed(() => `${t('qqWelfare.verifyCommand')} ${code.value}`)
let polling = false,
  interval: ReturnType<typeof setInterval> | undefined
let revision = 0

function update(next: WelfareBinding) {
  revision++
  if (!next.ready || next.verified || status.value?.group_number !== next.group_number) clear()
  status.value = next
  if (next.verified && next.ready) emit('verified')
}

watch(
  () => props.initialBinding,
  (value) => {
    if (value) update(value)
  }
)

async function load(silent = false) {
  if (polling || busy.value) return
  const current = revision
  polling = true
  loading.value = !silent
  try {
    const result = await qqWelfare.binding()
    if (current === revision) {
      error.value = ''
      update(result)
    }
  } catch (err) {
    if (current === revision) error.value = extractApiErrorMessage(err) || t('qqWelfare.failure')
  } finally {
    polling = false
    loading.value = false
  }
}

async function generate() {
  if (busy.value || code.value) return
  const group = status.value?.group_number
  busy.value = true
  error.value = ''
  try {
    const result = await qqWelfare.bindingCode()
    if (status.value?.ready && !status.value.verified && status.value.group_number === group) start(result)
  } catch (err) {
    error.value = extractApiErrorMessage(err) || t('qqWelfare.failure')
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  if (!status.value) void load()
  interval = setInterval(() => {
    if (code.value && !document.hidden) void load(true)
  }, 5000)
})
onUnmounted(() => {
  revision++
  status.value = null
  clearInterval(interval)
})
</script>
