<template>
  <BaseDialog :show="true" :title="tr('title')" width="extra-wide" @close="emit('close')">
    <div class="space-y-5 text-sm text-gray-700 dark:text-gray-200">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div class="text-base font-semibold">sourcesdata.com</div>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400" aria-live="polite">
            {{ state?.last_success ? tr('lastSuccess', { time: new Date(state.last_success).toLocaleString() }) : tr('never') }}
          </p>
        </div>
        <button class="btn btn-secondary" :disabled="busy || (dirty && state?.enabled)" @click="load(true)">
          {{ busy ? tr('working') : tr('refresh') }}
        </button>
      </div>
      <p v-if="saved && !dirty" role="status" class="text-emerald-700 dark:text-emerald-400">{{ tr('saved') }}</p>
      <p v-if="error" role="alert" class="text-red-600 dark:text-red-400">{{ error }}</p>
      <p v-if="state?.failed" role="alert" class="text-amber-700 dark:text-amber-300">{{ tr('failed') }}</p>
      <p v-if="state?.refresh_required && state.catalog.length" role="alert" class="text-amber-700 dark:text-amber-300">{{ tr('stale') }}</p>
      <template v-if="state">
        <div class="rounded-lg border border-gray-200 p-4 dark:border-dark-600">
          <div class="flex items-center justify-between gap-3">
            <h4 class="font-semibold">{{ tr('enable') }}</h4>
            <Toggle v-model="enabled" :aria-label="tr('enable')" :disabled="busy || (!state.enabled && (state.refresh_required || !state.catalog.length))" />
          </div>
          <p class="mt-2 leading-6">{{ tr('rule') }}</p>
          <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ tr('safety') }}</p>
          <p v-if="state.enabled && !enabled" class="mt-2 font-medium text-amber-700 dark:text-amber-300">{{ tr('disableWarning') }}</p>
        </div>
        <section>
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h4 class="font-semibold">{{ tr('local') }}</h4>
            <span class="text-xs">{{ tr('summary', { count: groups.filter(g => g.current_id).length, total: groups.length }) }}</span>
          </div>
          <p v-if="!groups.length" class="py-3 text-gray-500">{{ tr('noGroups') }}</p>
          <div v-else class="max-h-80 divide-y divide-gray-100 overflow-y-auto dark:divide-dark-700">
            <div v-for="group in groups" :key="group.id" class="grid gap-2 py-3 sm:grid-cols-[1fr_1.4fr] sm:items-center">
              <div>
                <div class="break-words font-medium">{{ group.name }} <span class="text-xs text-gray-500">#{{ group.id }} · {{ group.platform }}</span></div>
                <div class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                  {{ tr('accounts', { count: group.matched_count, total: group.account_count }) }}
                  <span class="ml-2">{{ tr('localRate', { rate: group.local_rate }) }}</span>
                  <span v-if="group.current_id" class="ml-2 text-emerald-700 dark:text-emerald-400">{{ tr('bound', { id: group.current_id }) }}</span>
                </div>
                <p v-if="group.has_overrides" class="mt-1 text-xs text-amber-700 dark:text-amber-300">{{ tr('overrides') }}</p>
              </div>
              <div v-if="blocked(group)" class="text-amber-700 dark:text-amber-300">{{ tr(group.reason) }}</div>
              <div v-else>
                <select
                  v-model.number="mappings[group.id]"
                  class="input w-full"
                  :aria-label="group.name"
                  :disabled="busy"
                >
                  <option :value="0">{{ tr(group.reason === 'unique' ? 'unique' : 'auto') }} · {{ byID.get(group.auto_id)?.name ?? tr(group.reason) }}</option>
                  <option :value="-1">{{ tr('excluded') }}</option>
                  <option v-if="missing(group)" :value="mappings[group.id]" disabled>{{ tr('missing') }}</option>
                  <option v-for="source in state.catalog.filter(item => item.platform === group.platform)" :key="source.id" :value="source.id">
                    #{{ source.id }} · {{ source.name }} · ×{{ source.rate }}
                  </option>
                </select>
                <p v-if="missing(group)" class="mt-1 text-xs text-amber-700 dark:text-amber-300">{{ tr('unmatched') }}</p>
              </div>
            </div>
          </div>
        </section>
        <section v-if="state.catalog.length">
          <h4 class="font-semibold">{{ tr('catalog', { count: state.catalog.length }) }}</h4>
          <p class="my-2 text-xs text-gray-500 dark:text-gray-400">{{ tr('units') }}</p>
          <select v-model.number="preview" class="input mb-2 w-full" :aria-label="tr('preview')">
            <option v-for="source in state.catalog" :key="source.id" :value="source.id">
              #{{ source.id }} · {{ source.name }} · {{ source.platform }} · ×{{ source.rate }}
            </option>
          </select>
          <div class="max-h-64 overflow-auto">
            <table class="w-full whitespace-nowrap text-left text-xs tabular-nums">
              <thead class="sticky top-0 bg-gray-100 dark:bg-dark-700">
                <tr>
                  <th class="px-2 py-2">{{ t('modelPlaza.table.model') }}</th>
                  <th v-for="key in fields" :key="key" class="p-2 text-right">{{ t('admin.channels.form.' + labels[key]) }}</th>
                  <th class="p-2 text-right">{{ t('admin.availableChannels.pricing.perRequestPrice') }}</th>
                </tr>
              </thead>
              <tbody v-for="p in byID.get(preview)?.prices" :key="p.models[0]" class="border-b border-gray-100 dark:border-dark-700">
                <tr>
                  <td class="p-2 font-medium">
                    {{ p.models[0] }} · {{ p.billing_mode }}
                    <div v-for="period in p.time_pricing?.periods" :key="period.start_time" class="mt-1 text-gray-500">
                      {{ p.time_pricing?.timezone }} · {{ period.start_time }}–{{ period.end_time }} ×{{ period.multiplier }}
                      <span v-if="p.time_pricing?.weekdays_only">{{ t('modelPlaza.table.timePricingWeekdays') }}</span>
                    </div>
                    <div v-for="(factor, effort) in p.reasoning_effort_multipliers" :key="effort" class="mt-1 text-gray-500">
                      {{ t('modelPlaza.table.reasoningMultiplierHint', { effort, multiplier: factor }) }}
                    </div>
                  </td>
                  <td v-for="key in fields" :key="key" class="p-2 text-right">{{ formatScaled(p[key] ?? null, 1e6, 0, p.source_currency) }}</td>
                  <td class="p-2 text-right">{{ formatScaled(p.per_request_price, 1, 0, p.source_currency) }}</td>
                </tr>
                <tr v-for="(tier, i) in p.intervals" :key="i" class="text-gray-500 dark:text-gray-400">
                  <td class="pb-2 pl-5">{{ tier.tier_label || tier.min_tokens + '–' + (tier.max_tokens ?? '∞') }}</td>
                  <td v-for="key in fields" :key="key" class="px-2 pb-2 text-right">{{ formatScaled(tierPrice(tier, key), 1e6, 0, p.source_currency) }}</td>
                  <td class="px-2 pb-2 text-right">{{ formatScaled(tier.per_request_price, 1, 0, p.source_currency) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
    </div>
    <template #footer>
      <button class="btn btn-secondary" @click="emit('close')">{{ t('common.close') }}</button>
      <button class="btn btn-primary" :disabled="busy || !state || !dirty" @click="save">{{ tr('apply') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { PricingInterval, UpstreamLocalGroup, UpstreamPricingState } from '@/api/admin/channels'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatScaled } from '@/utils/pricing'

const emit = defineEmits<{ close: [], changed: [] }>()
const { t } = useI18n()
const tr = (key: string, args: Record<string, string | number> = {}) => t('admin.channels.upstream.' + key, args)
const state = ref<UpstreamPricingState>()
const busy = ref(false)
const saved = ref(false)
const error = ref('')
const enabled = ref(false)
const mappings = ref<Record<number, number>>({})
const preview = ref(0)
const labels = {
  input_price: 'inputPrice',
  output_price: 'outputPrice',
  cache_read_price: 'cacheReadPrice',
  cache_write_price: 'cacheWritePrice',
  cache_write_1h_price: 'cacheWrite1hPrice',
  cache_write_12h_price: 'cacheWrite12hPrice',
  image_input_price: 'imageInputPrice',
  image_output_price: 'imageOutputPrice'
}
type PriceField = keyof typeof labels
const fields = Object.keys(labels) as PriceField[]
function tierPrice(tier: PricingInterval, key: PriceField) {
  if (key === 'image_input_price' || key === 'image_output_price') return null
  return tier[key] ?? null
}
const byID = computed(() => new Map(state.value?.catalog.map(group => [group.id, group])))
const groups = computed(() => state.value?.groups.filter(g => g.matched_count || g.current_id || mappings.value[g.id]) ?? [])
const dirty = computed(() => state.value && (enabled.value !== state.value.enabled ||
  groups.value.some(g => mappings.value[g.id] !== (state.value?.mappings[g.id] ?? 0))))
const blocked = (g: UpstreamLocalGroup) => g.manual_channel || !g.account_count || g.account_count !== g.matched_count
const missing = (g: UpstreamLocalGroup) => mappings.value[g.id] > 0 && byID.value.get(mappings.value[g.id])?.platform !== g.platform

function accept(data: UpstreamPricingState) {
  state.value = data
  enabled.value = data.enabled
  mappings.value = Object.fromEntries(data.groups.map(g => [g.id, data.mappings[g.id] ?? 0]))
  if (!byID.value.has(preview.value)) {
    preview.value = data.groups.find(g => g.target_id)?.target_id ?? data.catalog[0]?.id ?? 0
  }
}

async function load(refresh = false) {
  busy.value = true
  saved.value = false
  error.value = ''
  try {
    const data = await (refresh ? adminAPI.channels.refreshUpstreamPricing() : adminAPI.channels.upstreamPricing())
    // A disabled sync can refresh its preview without losing unsaved mappings.
    // Never merge a draft across settings versions edited by another admin.
    const draft = dirty.value && state.value ? { version: state.value.version, enabled: enabled.value, mappings: mappings.value } : null
    accept(data)
    if (draft && draft.version === data.version) {
      enabled.value = draft.enabled && !data.refresh_required
      for (const group of data.groups) {
        mappings.value[group.id] = draft.mappings[group.id] ?? mappings.value[group.id]
      }
    } else if (draft) {
      error.value = tr('changed')
    }
    if (refresh) emit('changed')
  } catch (err) {
    error.value = extractApiErrorMessage(err, tr('error'))
  } finally {
    busy.value = false
  }
}

async function save() {
  if (!state.value || busy.value) return
  busy.value = true
  saved.value = false
  error.value = ''
  try {
    accept(await adminAPI.channels.saveUpstreamPricing({
      enabled: enabled.value,
      version: state.value.version,
      mappings: mappings.value
    }))
    saved.value = true
    emit('changed')
  } catch (err) {
    error.value = extractApiErrorMessage(err, tr('error'))
  } finally {
    busy.value = false
  }
}

onMounted(() => load())
</script>
