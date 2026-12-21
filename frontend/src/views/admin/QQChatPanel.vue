<template>
  <section class="welfare-panel qq-chat">
    <div class="welfare-section-head">
      <div>
        <span class="welfare-eyebrow">DEEPSEEK / CHATLUNA</span>
        <h2>{{ label('群聊与长期记忆', 'Group chat and memory') }}</h2>
      </div>
      <div class="welfare-actions">
        <span v-if="form" class="welfare-tag" :class="{ 'is-current': active }">
          {{ active ? label('运行中', 'Active') : label('未启用', 'Inactive') }}
        </span>
        <button class="ef-btn" :disabled="busy" type="button" @click="sync(false)">
          {{ label('重新加载', 'Reload') }}
        </button>
      </div>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="saved" role="status">{{ label('设置已保存', 'Settings saved') }}</p>
    <form v-if="form" autocomplete="off" @submit.prevent="sync(true)">
      <fieldset :disabled="busy">
        <p>{{ label('仅在上方已连接的群聊生效。普通群消息需要 QQ 平台授权推送。', 'Chat applies to the connected group. Plain messages require QQ event access.') }}</p>
        <div class="welfare-fields">
          <label class="welfare-check"><input v-model="form.direct_commands" type="checkbox" />{{ label('免提及识别指令', 'Allow plain commands') }}</label>
          <label>{{ label('状态图冷却时间（秒）', 'Status cooldown (s)') }}<input v-model.number="form.status_cooldown" required type="number" min="5" max="300" /></label>
          <p>{{ form.received_plain ? label('已收到普通群消息', 'Plain event received') : label('尚未收到普通群消息', 'Waiting for a plain group event') }}</p>
        </div>
        <h3>{{ label('API 端点与模型', 'API endpoint and model') }}</h3>
        <div class="welfare-fields">
          <label class="welfare-check"><input v-model="form.enabled" :disabled="clearKey" type="checkbox" />{{ label('开启群聊', 'Enable chat') }}</label>
          <label>{{ label('API 端点', 'API endpoint') }}
            <select v-model="form.endpoint" data-testid="qq-endpoint" @change="resetSecret">
              <option value="local">{{ label('本站中转 · 内网', 'Local gateway') }}</option>
              <option value="deepseek">{{ label('DeepSeek 官方', 'DeepSeek direct') }}</option>
              <option value="custom">{{ label('自定义端点', 'Custom endpoint') }}</option>
            </select>
          </label>
          <label>{{ label('模型 ID', 'Model ID') }}
            <input v-model.trim="form.model" list="qq-models" maxlength="128" required autocomplete="off" />
            <datalist id="qq-models">
              <option value="deepseek-flash" />
              <option value="deepseek-v4-pro" />
              <option value="deepseek-v4.1-flash" />
            </datalist>
          </label>
          <label v-if="form.endpoint === 'custom'" class="wide">API Base URL
            <input v-model.trim="form.base_url" type="url" required maxlength="512" pattern="https://.+" placeholder="https://relay.example.com/v1" spellcheck="false" autocomplete="off" @input="resetSecret" />
            <span>{{ label('使用公网 HTTPS 地址，包含所需版本路径。请勿填写密钥或查询参数。', 'Use a public HTTPS URL including the version path. Do not include keys or query parameters.') }}</span>
          </label>
          <p class="wide endpoint-info">
            {{ form.endpoint === 'local' ? label('使用本站中转 Key，按该 Key 所属分组路由和计费。', 'Use a gateway key. Its group determines routing and billing.') : label('请确认此端点可信。已唤醒的对话和相关记忆将发送至此服务。', 'Only use a trusted endpoint. Addressed chat and relevant memories will be sent to it.') }}
            <code>{{ requestURL }}</code>
          </p>
          <p v-if="changed && form.key_configured && !clearKey" class="wide" role="alert">
            {{ label('端点已变更，请重新输入对应密钥，或勾选删除旧密钥并停用群聊。', 'Endpoint changed. Enter a matching key or remove the old key and disable chat.') }}
          </p>
          <label>API Key · {{ form.key_configured && !changed ? label('已配置', 'Saved') : label('未配置', 'Missing') }}
            <input v-model.trim="secret" :disabled="clearKey" :required="(form.enabled && !form.key_configured) || (changed && form.key_configured)" type="password" autocomplete="new-password" maxlength="512" :placeholder="changed || !form.key_configured ? label('输入该端点的密钥', 'Enter a key for this endpoint') : label('留空保留现有密钥', 'Leave blank to keep')" />
          </label>
          <label v-if="form.key_configured" class="welfare-check"><input v-model="clearKey" type="checkbox" @change="removeKey" />{{ label('保存时删除密钥并停用群聊', 'Delete key and disable chat on save') }}</label>
        </div>
        <h3>{{ label('角色与回复', 'Character and replies') }}</h3>
        <div class="welfare-fields">
          <label>{{ label('机器人昵称', 'Nickname') }}<input v-model.trim="form.nickname" maxlength="18" required /></label>
          <label>{{ label('唤醒方式', 'Reply to') }}
            <select v-model="form.trigger">
              <option value="name">{{ label('昵称开头或提及机器人', 'Name prefix or mention') }}</option>
              <option value="mention">{{ label('仅提及机器人', 'Mentions only') }}</option>
            </select>
          </label>
          <label class="wide">{{ label('角色设定', 'Character instructions') }}<textarea v-model.trim="form.persona" required rows="4" maxlength="1500" /></label>
          <label>{{ label('随机性', 'Temperature') }}<input v-model.number="form.temperature" required type="number" min="0" max="2" step="0.1" /></label>
          <label>{{ label('回复上限（Token）', 'Reply token limit') }}<input v-model.number="form.max_tokens" required type="number" min="64" max="4096" /></label>
          <label>{{ label('每人冷却时间（秒）', 'Per-user cooldown (s)') }}<input v-model.number="form.cooldown" required type="number" min="1" max="300" /></label>
        </div>
        <h3>{{ label('会话与记忆', 'Conversation and memory') }}</h3>
        <div class="welfare-fields">
          <label>{{ label('短期上下文（轮）', 'Recent turns') }}<input v-model.number="form.history" required type="number" min="0" max="20" /></label>
          <label class="welfare-check"><input v-model="form.memory" type="checkbox" />{{ label('启用个人长期记忆', 'Enable personal memory') }}</label>
          <label>{{ label('保留天数', 'Retention (days)') }}<input v-model.number="form.memory_days" required type="number" min="1" max="365" /></label>
          <label>{{ label('每人记忆上限（条）', 'Memories per member') }}<input v-model.number="form.memory_limit" required type="number" min="1" max="50" /></label>
        </div>
        <p>{{ label('仅将唤醒后的对话和相关记忆发送至所选端点。长期记忆按群和成员隔离，使用「记住 内容」保存，「清除记忆」删除本人的记录。', 'Only addressed chat and relevant memories go to the selected endpoint. Memory is private to each group member. Use 记住 text to save and 清除记忆 to erase your history.') }}</p>
        <p v-if="form.enabled && !form.group_matched">{{ label('请确保已连接群，并保存聊天设置以应用到当前群。', 'Connect the group, then save chat settings to apply them to this group.') }}</p>
        <p><span v-if="form.trigger === 'mention'">@</span>{{ form.nickname }}，{{ label('今天有什么好玩的？', 'What should we play today?') }}</p>
        <button class="ef-btn go" type="submit">{{ label('保存聊天设置', 'Save chat settings') }}</button>
      </fieldset>
    </form>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'

interface ChatConfig {
  endpoint: 'local' | 'deepseek' | 'custom'
  base_url: string
  request_url: string
  enabled: boolean
  direct_commands: boolean
  status_cooldown: number
  received_plain: boolean
  model: string
  nickname: string
  persona: string
  trigger: 'name' | 'mention'
  temperature: number
  max_tokens: number
  cooldown: number
  history: number
  memory: boolean
  memory_days: number
  memory_limit: number
  revision: number
  key_configured: boolean
  ready: boolean
  group_matched: boolean
}
const { locale } = useI18n()
const label = (zh: string, en: string) => locale?.value?.startsWith('en') ? en : zh
const form = ref<ChatConfig>()
const busy = ref(false)
const secret = ref('')
const clearKey = ref(false)
const saved = ref(false)
const active = ref(false)
const error = ref('')
const original = ref('')
function target(config: ChatConfig) {
  return config.endpoint === 'custom' ? 'custom:' + config.base_url.trim().replace(/\/+$/, '') : config.endpoint
}
const changed = computed(() => !!form.value && target(form.value) !== original.value)
const requestURL = computed(() => {
  const config = form.value
  if (!config) return ''
  if (!changed.value && config.request_url) return config.request_url
  if (config.endpoint === 'local') return label('本站内网', 'Local network') + ' · /v1/chat/completions'
  if (config.endpoint === 'deepseek') return 'https://api.deepseek.com/chat/completions'
  const base = config.base_url.trim().replace(/\/+$/, '')
  if (!base || /[?#@]/.test(base)) return ''
  return base.endsWith('/chat/completions') ? base : base + '/chat/completions'
})
function resetSecret() {
  secret.value = ''
  saved.value = false
}
function removeKey() {
  if (clearKey.value && form.value) {
    secret.value = ''
    form.value.enabled = false
  }
}
async function sync(save: boolean) {
  if (busy.value) return
  busy.value = true
  saved.value = false
  error.value = ''
  const path = '/admin/qq-welfare/chat'
  try {
    const result = save
      ? await apiClient.put<ChatConfig>(path, { ...form.value, base_url: form.value?.endpoint === 'custom' ? form.value.base_url : '', api_key: secret.value, remove_key: clearKey.value })
      : await apiClient.get<ChatConfig>(path)
    if (!result.data.endpoint) throw new Error('Endpoint settings unavailable')
    original.value = target(result.data)
    form.value = result.data
    active.value = result.data.ready && result.data.enabled && result.data.group_matched
    saved.value = save
    clearKey.value = false
  } catch {
    error.value = save
      ? label('保存失败。请检查群连接、API 端点、密钥和参数，配置冲突时请重新加载。', 'Check the group, endpoint, key and settings. Reload if the configuration changed.')
      : label('聊天服务暂时无法连接，请重新加载。', 'Chat service unavailable. Please reload.')
  } finally {
    secret.value = ''
    busy.value = false
  }
}
onMounted(() => sync(false))
</script>

<style scoped>
.qq-chat fieldset { border: 0; margin: 0; padding: 0; min-width: 0; }
.qq-chat h3 { border-top: 1px solid var(--ef-rule); padding-top: 16px; }
.qq-chat .wide { grid-column: 1 / -1; }
.qq-chat :is(textarea,select) { width: 100%; min-height: 44px; padding: 9px 12px; color: var(--ef-ink); background: var(--ef-paper); border: 1px solid var(--ef-rule); font: inherit; font-size: 16px; resize: vertical; }
.qq-chat .endpoint-info { padding: 12px; background: var(--ef-paper); border-left: 3px solid var(--ef-ink); overflow-wrap: anywhere; }
.qq-chat .endpoint-info code { display: block; margin-top: 6px; color: var(--ef-ink); }
.qq-chat [role=alert] { color: var(--ef-danger, inherit); }
</style>
