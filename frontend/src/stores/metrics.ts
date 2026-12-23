import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import * as MetricsService from '../../bindings/datamanager/internal/service/metricsservice'
import type {
  InstanceMetrics,
  MetricsSnapshot,
} from '../../bindings/datamanager/internal/service/models'

export const useMetricsStore = defineStore('metrics', () => {
  const snapshot = ref<MetricsSnapshot | null>(null)
  const loading = ref(false)
  const paused = ref(false)
  const intervalMs = ref<2000 | 5000>(2000)

  let timerId: ReturnType<typeof setInterval> | null = null
  let inFlight = false
  let activeConsumers = 0
  let visibilityHooked = false

  const byInstanceId = computed<Record<string, InstanceMetrics>>(() => {
    const map: Record<string, InstanceMetrics> = {}
    for (const item of snapshot.value?.instances ?? []) {
      map[item.instanceId] = item
    }
    return map
  })

  async function refreshOnce() {
    if (inFlight) return
    inFlight = true
    loading.value = snapshot.value === null
    try {
      const next = await MetricsService.SampleMetrics()
      snapshot.value = {
        ...next,
        instances: next?.instances ?? [],
      }
    } catch {
      // Avoid noisy popup toasts on background resource polls.
    } finally {
      inFlight = false
      loading.value = false
    }
  }

  function clearTimer() {
    if (timerId !== null) {
      clearInterval(timerId)
      timerId = null
    }
  }

  function scheduleTimer() {
    clearTimer()
    if (activeConsumers <= 0 || paused.value) return
    if (typeof document !== 'undefined' && document.hidden) return
    timerId = setInterval(() => {
      if (!paused.value && (typeof document === 'undefined' || !document.hidden)) {
        void refreshOnce()
      }
    }, intervalMs.value)
  }

  function handleVisibilityChange() {
    if (typeof document === 'undefined') return
    if (document.hidden) {
      clearTimer()
    } else if (activeConsumers > 0 && !paused.value) {
      void refreshOnce()
      scheduleTimer()
    }
  }

  function startPolling() {
    activeConsumers++
    if (!visibilityHooked && typeof document !== 'undefined') {
      document.addEventListener('visibilitychange', handleVisibilityChange)
      visibilityHooked = true
    }
    if (!paused.value && (typeof document === 'undefined' || !document.hidden)) {
      void refreshOnce()
      scheduleTimer()
    }
  }

  function stopPolling() {
    activeConsumers = Math.max(0, activeConsumers - 1)
    if (activeConsumers === 0) {
      clearTimer()
      if (visibilityHooked && typeof document !== 'undefined') {
        document.removeEventListener('visibilitychange', handleVisibilityChange)
        visibilityHooked = false
      }
    }
  }

  function togglePaused() {
    paused.value = !paused.value
    if (paused.value) {
      clearTimer()
    } else if (activeConsumers > 0 && (typeof document === 'undefined' || !document.hidden)) {
      void refreshOnce()
      scheduleTimer()
    }
  }

  function setIntervalMs(ms: 2000 | 5000) {
    intervalMs.value = ms
    scheduleTimer()
  }

  return {
    snapshot,
    loading,
    paused,
    intervalMs,
    byInstanceId,
    refreshOnce,
    startPolling,
    stopPolling,
    togglePaused,
    setIntervalMs,
  }
})
