import { computed, onUnmounted, ref } from 'vue'

// A background tab may miss ticks. Always derive remaining time from the deadline.
export function useWelfareCode() {
  const code = ref('')
  const remaining = ref(0)
  const expired = ref(false)
  let disposed = false
  let timer: ReturnType<typeof setInterval> | undefined
  const countdown = computed(() => {
    const seconds = remaining.value
    return [Math.floor(seconds / 60), seconds % 60].map((n) => String(n).padStart(2, '0')).join(':')
  })

  function clear() {
    clearInterval(timer)
    code.value = ''
    remaining.value = 0
    expired.value = false
  }

  function start(result: { code: string; expires_in: number }) {
    if (disposed) return
    clear()
    const deadline = Date.now() + result.expires_in * 1000
    code.value = result.code
    remaining.value = result.expires_in
    timer = setInterval(() => {
      remaining.value = Math.ceil((deadline - Date.now()) / 1000)
      if (remaining.value <= 0) {
        clear()
        expired.value = true
      }
    }, 1000)
  }

  onUnmounted(() => {
    disposed = true
    clear()
  })
  return { code, countdown, expired, start, clear }
}
