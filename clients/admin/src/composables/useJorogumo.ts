import { computed, ref } from 'vue'
import {
  activateCharacter,
  createCharacter,
  deleteCharacter,
  duplicateCharacter,
  fetchExpressions,
  fetchSnapshot,
  fetchTTSStatus,
  openEventsSource,
  previewCharacter,
  sendChat,
  sendSpeak,
  setExpression,
  stopSpeech,
  updateCharacter,
  updateConfig,
} from '../services/api'
import type {
  CharacterConfig,
  ChatResponse,
  DeviceHeartbeat,
  DeviceVoice,
  ExpressionInfo,
  InteractionLog,
  Snapshot,
  SpeechUtterance,
  TTSStatus,
  VoiceConfig,
} from '../types/jorogumo'

export interface DiscoveredVoice extends DeviceVoice {
  source: string
  deviceType: string
}

export interface ToastNotice {
  id: number
  kind: 'success' | 'danger' | 'info'
  message: string
}

const DEFAULT_EMOTIONS: ExpressionInfo[] = [
  { id: 'happy', label: 'Happy', category: 'emotion' },
  { id: 'excited', label: 'Excited', category: 'emotion' },
  { id: 'laughing', label: 'Laughing', category: 'emotion' },
  { id: 'love', label: 'Love', category: 'emotion' },
  { id: 'playful', label: 'Playful', category: 'emotion' },
  { id: 'proud', label: 'Proud', category: 'emotion' },
  { id: 'shy', label: 'Shy', category: 'emotion' },
  { id: 'curious', label: 'Curious', category: 'emotion' },
  { id: 'skeptical', label: 'Skeptical', category: 'emotion' },
  { id: 'confused', label: 'Confused', category: 'emotion' },
  { id: 'bored', label: 'Bored', category: 'emotion' },
  { id: 'sleepy', label: 'Sleepy', category: 'emotion' },
  { id: 'surprised', label: 'Surprised', category: 'emotion' },
  { id: 'scared', label: 'Scared', category: 'emotion' },
  { id: 'sad', label: 'Sad', category: 'emotion' },
  { id: 'angry', label: 'Angry', category: 'emotion' },
]

const DEFAULT_STATES: ExpressionInfo[] = [
  { id: 'idle', label: 'Idle', category: 'state' },
  { id: 'listening', label: 'Listening', category: 'state' },
  { id: 'thinking', label: 'Thinking', category: 'state' },
  { id: 'speaking', label: 'Speaking', category: 'state' },
]

const snapshot = ref<Snapshot | null>(null)
const emotions = ref<ExpressionInfo[]>(DEFAULT_EMOTIONS)
const states = ref<ExpressionInfo[]>(DEFAULT_STATES)
const ttsStatus = ref<TTSStatus | null>(null)
const connected = ref(false)
const loading = ref(true)
const errorMessage = ref('')
const selectedTargetDeviceId = ref('')
const faceMotionPaused = ref(false)
const toasts = ref<ToastNotice[]>([])

let toastSeq = 0
let eventSource: EventSource | null = null
let reconnectTimer: number | null = null
let pollTimer: number | null = null
let activeConsumers = 0

function pushToast(kind: ToastNotice['kind'], message: string) {
  const id = ++toastSeq
  toasts.value = [...toasts.value.slice(-3), { id, kind, message }]
  window.setTimeout(() => {
    toasts.value = toasts.value.filter((t) => t.id !== id)
  }, 3800)
}

function dismissToast(id: number) {
  toasts.value = toasts.value.filter((t) => t.id !== id)
}

async function refreshSnapshot() {
  try {
    snapshot.value = await fetchSnapshot()
    errorMessage.value = ''
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : 'Unable to reach Brain API'
  } finally {
    loading.value = false
  }
}

async function loadExpressions() {
  try {
    const catalog = await fetchExpressions()
    if (catalog.emotions?.length) emotions.value = catalog.emotions
    if (catalog.states?.length) states.value = catalog.states
  } catch {
    // Keep sensible default expression lists if Brain is momentarily unreachable.
  }
}

async function refreshTTSStatus() {
  try {
    ttsStatus.value = await fetchTTSStatus()
  } catch {
    // Leave previous status if Brain is momentarily unreachable.
  }
}

function connectEvents() {
  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
  const es = openEventsSource()
  eventSource = es

  es.addEventListener('open', () => {
    connected.value = true
    errorMessage.value = ''
  })

  es.addEventListener('snapshot', (ev: MessageEvent) => {
    connected.value = true
    loading.value = false
    errorMessage.value = ''
    try {
      snapshot.value = JSON.parse(ev.data) as Snapshot
    } catch {
      // Ignore malformed chunk
    }
  })

  es.addEventListener('error', () => {
    connected.value = false
    if (es.readyState === EventSource.CLOSED && reconnectTimer === null) {
      reconnectTimer = window.setTimeout(() => {
        reconnectTimer = null
        if (activeConsumers > 0) {
          connectEvents()
        }
      }, 2500)
    }
  })
}

function startSync() {
  activeConsumers += 1
  if (activeConsumers > 1) return

  void loadExpressions()
  void refreshTTSStatus()
  void refreshSnapshot()
  connectEvents()

  pollTimer = window.setInterval(() => {
    if (!connected.value) {
      void refreshSnapshot()
    }
  }, 5000)
}

function stopSync() {
  activeConsumers = Math.max(0, activeConsumers - 1)
  if (activeConsumers > 0) return

  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
  if (reconnectTimer !== null) {
    window.clearTimeout(reconnectTimer)
    reconnectTimer = null
  }
  if (pollTimer !== null) {
    window.clearInterval(pollTimer)
    pollTimer = null
  }
}

export function useJorogumo() {
  const character = computed<CharacterConfig>(() => {
    return (
      snapshot.value?.character ?? {
        name: 'Rocky',
        persona: '',
        system_prompt: '',
        model: 'local-mock',
        temperature: 0.75,
        default_expression: 'curious',
        expression: 'idle',
        speaking: false,
        voice: {
          enabled: true,
          rate: 1.12,
          pitch: 1.22,
          lang: 'en-US',
        },
        prompts: { greeting: '' },
      }
    )
  })

  const characters = computed<CharacterConfig[]>(() => {
    const list = snapshot.value?.characters
    if (list && list.length > 0) {
      return list
    }
    return snapshot.value?.character ? [snapshot.value.character] : []
  })

  const devices = computed<DeviceHeartbeat[]>(() => snapshot.value?.devices ?? [])

  const deviceVoices = computed<DiscoveredVoice[]>(() => {
    const seen = new Set<string>()
    const out: DiscoveredVoice[] = []
    for (const dev of devices.value) {
      for (const v of dev.voices ?? []) {
        const key = `${v.name.toLowerCase()}|${v.lang.toLowerCase()}`
        if (seen.has(key)) continue
        seen.add(key)
        out.push({
          ...v,
          source: dev.name,
          deviceType: dev.type,
        })
      }
    }
    return out
  })

  const interactions = computed<InteractionLog[]>(() =>
    [...(snapshot.value?.interactions ?? [])].reverse(),
  )

  const utterances = computed<SpeechUtterance[]>(() =>
    [...(snapshot.value?.speech?.utterances ?? [])].reverse(),
  )

  const deviceMap = computed(() => {
    const map = new Map<string, DeviceHeartbeat>()
    for (const d of devices.value) {
      map.set(d.id, d)
    }
    return map
  })

  function resolveTargetName(targetId?: string): string {
    const trimmed = (targetId ?? '').trim()
    if (!trimmed || trimmed.toLowerCase() === 'all') {
      return 'All devices'
    }
    return deviceMap.value.get(trimmed)?.name ?? trimmed
  }

  async function speak(
    text: string,
    expression = '',
    targetDeviceId?: string,
    voiceOverride?: VoiceConfig,
  ): Promise<SpeechUtterance | null> {
    const trimmed = text.trim()
    if (!trimmed) return null

    const target = targetDeviceId !== undefined ? targetDeviceId : selectedTargetDeviceId.value
    try {
      const utterance = await sendSpeak({
        text: trimmed,
        expression,
        target_device_id: target,
        interrupt: true,
        ...(voiceOverride ? { voice: voiceOverride } : {}),
      })
      pushToast('success', `Sent speech #${utterance.id} to ${resolveTargetName(utterance.target_device_id)}.`)
      return utterance
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to send speech'
      pushToast('danger', msg)
      return null
    }
  }

  async function stopSpeaking(): Promise<boolean> {
    try {
      await stopSpeech()
      pushToast('info', 'Stop signal sent to connected devices.')
      return true
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to stop speech'
      pushToast('danger', msg)
      return false
    }
  }

  async function askAssistant(message: string, targetDeviceId?: string): Promise<ChatResponse | null> {
    const trimmed = message.trim()
    if (!trimmed) return null

    const target = targetDeviceId !== undefined ? targetDeviceId : selectedTargetDeviceId.value
    try {
      const reply = await sendChat({
        device_id: 'admin-dashboard',
        target_device_id: target,
        message: trimmed,
      })
      pushToast('success', `Reply received (${reply.latency_ms}ms).`)
      return reply
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to send prompt'
      pushToast('danger', msg)
      return null
    }
  }

  async function changeExpression(expression: string, speaking?: boolean): Promise<boolean> {
    if (snapshot.value) {
      const nextExpr = expression || snapshot.value.character.expression
      const nextSpeaking =
        speaking !== undefined ? speaking : nextExpr === 'speaking'
      snapshot.value = {
        ...snapshot.value,
        character: {
          ...snapshot.value.character,
          expression: nextExpr,
          speaking: nextSpeaking,
        },
      }
    }
    try {
      await setExpression(expression, speaking)
      return true
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to update expression'
      pushToast('danger', msg)
      await refreshSnapshot()
      return false
    }
  }

  async function saveConfig(config: Partial<CharacterConfig>): Promise<boolean> {
    try {
      await updateConfig(config)
      pushToast('success', 'Character & voice configuration applied live.')
      await refreshSnapshot()
      return true
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to save configuration'
      pushToast('danger', msg)
      return false
    }
  }

  async function selectCharacter(
    idOrSlug: string,
    options?: { greet?: boolean; targetDeviceId?: string },
  ): Promise<CharacterConfig | null> {
    try {
      const active = await activateCharacter(idOrSlug, {
        greet: options?.greet ?? false,
        target_device_id: options?.targetDeviceId ?? '',
      })
      pushToast('success', `${active.name} is now active on all devices.`)
      await refreshSnapshot()
      return active
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to switch character'
      pushToast('danger', msg)
      return null
    }
  }

  async function createLibraryCharacter(payload: Partial<CharacterConfig>): Promise<CharacterConfig | null> {
    try {
      const created = await createCharacter(payload)
      pushToast('success', `Created character "${created.name}".`)
      await refreshSnapshot()
      return created
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to create character'
      pushToast('danger', msg)
      return null
    }
  }

  async function updateLibraryCharacter(
    id: string,
    payload: Partial<CharacterConfig>,
  ): Promise<CharacterConfig | null> {
    try {
      const updated = await updateCharacter(id, payload)
      pushToast('success', `Saved changes to "${updated.name}".`)
      await refreshSnapshot()
      return updated
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to update character'
      pushToast('danger', msg)
      return null
    }
  }

  async function duplicateLibraryCharacter(id: string): Promise<CharacterConfig | null> {
    try {
      const dup = await duplicateCharacter(id)
      pushToast('success', `Duplicated as "${dup.name}".`)
      await refreshSnapshot()
      return dup
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to duplicate character'
      pushToast('danger', msg)
      return null
    }
  }

  async function deleteLibraryCharacter(id: string, name?: string): Promise<boolean> {
    try {
      await deleteCharacter(id)
      pushToast('info', `Deleted character${name ? ` "${name}"` : ''}.`)
      await refreshSnapshot()
      return true
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to delete character'
      pushToast('danger', msg)
      return false
    }
  }

  async function previewLibraryCharacter(
    id: string,
    text?: string,
    targetDeviceId?: string,
  ): Promise<SpeechUtterance | null> {
    const target = targetDeviceId !== undefined ? targetDeviceId : selectedTargetDeviceId.value
    try {
      const utterance = await previewCharacter(id, {
        ...(text ? { text } : {}),
        target_device_id: target,
      })
      pushToast('success', `Previewing voice on ${resolveTargetName(utterance.target_device_id)}.`)
      return utterance
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to preview character voice'
      pushToast('danger', msg)
      return null
    }
  }

  return {
    snapshot,
    character,
    characters,
    devices,
    deviceVoices,
    interactions,
    utterances,
    emotions,
    states,
    ttsStatus,
    connected,
    loading,
    errorMessage,
    selectedTargetDeviceId,
    faceMotionPaused,
    toasts,
    startSync,
    stopSync,
    refreshSnapshot,
    refreshTTSStatus,
    resolveTargetName,
    speak,
    stopSpeaking,
    askAssistant,
    changeExpression,
    saveConfig,
    selectCharacter,
    createLibraryCharacter,
    updateLibraryCharacter,
    duplicateLibraryCharacter,
    deleteLibraryCharacter,
    previewLibraryCharacter,
    dismissToast,
  }
}
