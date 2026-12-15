<template>
  <div class="rate-field">
    <select v-model="mode" class="input" :aria-label="t('admin.groups.rateMode')">
      <option value="manual">{{ t('admin.groups.manualRate') }}</option>
      <option value="fixed" :disabled="base == null">{{ t('admin.groups.fixedMarkup') }}</option>
      <option value="percent" :disabled="base == null">{{ t('admin.groups.percentMarkup') }}</option>
    </select>
    <input v-if="mode === 'manual'" v-model.number="rate" type="number" step="0.0001" min="0.0001"
      max="999999.9999" required class="input" data-tour="group-form-multiplier" :aria-label="t('admin.groups.form.rateMultiplier')" />
    <label v-else class="markup">
      <input v-model.number="markup" :disabled="base == null" type="number" step="0.0001"
        min="0" max="99999999.9999" required class="input" :aria-label="t('admin.groups.rateMarkup')" />
      <b>{{ mode === 'percent' ? '%' : '×' }}</b>
    </label>
    <p v-if="base == null" class="text-xs">
      {{ t(count ? 'admin.groups.mixedRates' : 'admin.groups.emptyRates') }}
      <strong v-if="mode !== 'manual'">{{ t('admin.groups.followPaused') }} · {{ rate }}×</strong>
    </p>
    <output v-else aria-live="polite">
      <span>{{ t('admin.groups.accountBase') }} · {{ base }}×</span>
      <strong v-if="mode !== 'manual'">→ {{ preview }}×</strong>
    </output>
  </div>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
const props = defineProps<{ base?: number | null; count: number }>()
const mode = defineModel<'manual' | 'fixed' | 'percent'>('mode', { required: true })
const markup = defineModel<number>('markup', { required: true })
const rate = defineModel<number>('rate', { required: true })
const preview = computed(() => {
  const base = props.base ?? 0
  const amount = Number(markup.value)
  const price = mode.value === 'fixed' ? base + amount : base * (1 + amount / 100)
  return Math.round((price + Number.EPSILON * price) * 10000) / 10000
})
// Keep the existing token and media price previews aligned with the server's effective group rate.
watch([mode, preview], ([current, price]) => {
  if (current !== 'manual' && props.base != null && price > 0 && price < 1_000_000) {
    rate.value = price
  }
})
</script>

<style scoped>
.rate-field { display: grid; gap: 8px; color: var(--ef-ink); }
.markup { position: relative; }
.markup b { position: absolute; right: 14px; top: 50%; transform: translateY(-50%); pointer-events: none; }
.markup input { padding-right: 3.2rem; }
output { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px; border-top: 1px solid var(--ef-rule); padding-top: 8px; font: 600 13px var(--ef-font-ui); font-variant-numeric: tabular-nums; }
output strong { padding: 3px 9px; background: var(--ef-chip); font-size: 16px; }
</style>
