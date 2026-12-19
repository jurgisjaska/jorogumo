import { computed, ref } from 'vue'
import {
  activateCharacter,
  createCharacter,
  createCommand,
  createTool,
  deleteCharacter,
  deleteCommand,
  deleteTool,
  duplicateCharacter,
  endConversation,
  fetchAIStatus,
  fetchCommands,
  fetchExpressions,
  fetchSnapshot,
  fetchTools,
  fetchTTSStatus,
  fetchVoiceSamples,
  openEventsSource,
  previewCharacter,
  sendChat,
  sendSpeak,
  setExpression,
  stopSpeech,
  testCommandMatch,
  testTool,
  toggleCommand,
  toggleTool,
  updateCharacter,
  updateCommand,
  updateConfig,
  updateTool,
} from '../services/api'
import type {
  AIStatus,
  CharacterConfig,
  ChatResponse,
  CommandConfig,
  CommandMatchResult,
  DeviceHeartbeat,
  DeviceVoice,
  ExpressionInfo,
  InteractionLog,
  Snapshot,
  SpeechUtterance,
  ToolConfig,
  ToolTestResult,
  TTSStatus,
  VoiceConfig,
  VoiceSampleInfo,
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
const aiStatus = ref<AIStatus | null>(null)
const ttsStatus = ref<TTSStatus | null>(null)
const voiceSamples = ref<VoiceSampleInfo[]>([])
const tools = ref<ToolConfig[]>([])
const commands = ref<CommandConfig[]>([])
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
let ttsStatusTimer: number | null = null
let lastBrainStartedAt = ''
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

function sameJson(a: unknown, b: unknown): boolean {
  try {
    return JSON.stringify(a) === JSON.stringify(b)
  } catch {
    return false
  }
}

async function refreshAIStatus() {
  try {
    const next = await fetchAIStatus()
    if (!sameJson(aiStatus.value, next)) {
      aiStatus.value = next
    }
  } catch {
    // Leave previous status if Brain is momentarily unreachable.
  }
}

async function refreshVoiceSamples() {
  try {
    const next = await fetchVoiceSamples()
    if (!sameJson(voiceSamples.value, next)) {
      voiceSamples.value = next
    }
  } catch {
    // Keep existing sample list if Brain is momentarily restarting.
  }
}

async function refreshTools() {
  try {
    const next = await fetchTools()
    const list = Array.isArray(next) ? next : []
    if (!sameJson(tools.value, list)) {
      tools.value = list
    }
  } catch {
    // Keep existing tools list if Brain is momentarily unreachable.
  }
}

async function refreshCommands() {
  try {
    const next = await fetchCommands()
    const list = Array.isArray(next) ? next : []
    if (!sameJson(commands.value, list)) {
      commands.value = list
    }
  } catch {
    // Keep existing commands list if Brain is momentarily unreachable.
  }
}

async function refreshTTSStatus() {
  try {
    const next = await fetchTTSStatus()
    if (!sameJson(ttsStatus.value, next)) {
      ttsStatus.value = next
    }
    if (Array.isArray(next.voice_samples) && !sameJson(voiceSamples.value, next.voice_samples)) {
      voiceSamples.value = next.voice_samples
    }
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
    void refreshVoiceSamples()
    void refreshTTSStatus()
    void refreshAIStatus()
  })

  es.addEventListener('snapshot', (ev: MessageEvent) => {
    connected.value = true
    loading.value = false
    errorMessage.value = ''
    try {
      const next = JSON.parse(ev.data) as Snapshot
      const restarted = Boolean(next.started_at && lastBrainStartedAt && next.started_at !== lastBrainStartedAt)
      if (next.started_at) {
        lastBrainStartedAt = next.started_at
      }
      snapshot.value = next
      if (restarted) {
        void refreshVoiceSamples()
        void refreshTTSStatus()
        void refreshAIStatus()
        void refreshTools()
        void refreshCommands()
      }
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
  void refreshVoiceSamples()
  void refreshAIStatus()
  void refreshTTSStatus()
  void refreshTools()
  void refreshCommands()
  void refreshSnapshot()
  connectEvents()

  pollTimer = window.setInterval(() => {
    if (!connected.value) {
      void refreshSnapshot()
    }
  }, 5000)

  // Poll TTS status rapidly while Brain is booting mlx-audio or actively cloning/synthesizing,
  // so voice samples and live process status bars stay accurate without manual refreshes.
  ttsStatusTimer = window.setInterval(() => {
    const st = ttsStatus.value
    const needsLivePoll =
      !st ||
      (st.enabled && !st.available) ||
      Boolean(st.busy) ||
      (st.voice_samples === undefined)
    if (needsLivePoll) {
      void refreshTTSStatus()
    }
  }, 2500)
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
  if (ttsStatusTimer !== null) {
    window.clearInterval(ttsStatusTimer)
    ttsStatusTimer = null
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

  async function resetConversation(): Promise<boolean> {
    try {
      await endConversation('admin-dashboard')
      pushToast('info', 'Conversation ended. Next message starts fresh.')
      return true
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to end conversation'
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

  async function addTool(payload: Partial<ToolConfig>): Promise<ToolConfig | null> {
    try {
      const created = await createTool(payload)
      pushToast('success', `Created tool "${created.display_name || created.name}".`)
      await refreshTools()
      return created
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to create tool'
      pushToast('danger', msg)
      return null
    }
  }

  async function saveTool(id: string, payload: Partial<ToolConfig>): Promise<ToolConfig | null> {
    try {
      const updated = await updateTool(id, payload)
      pushToast('success', `Saved tool "${updated.display_name || updated.name}".`)
      await refreshTools()
      return updated
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to save tool'
      pushToast('danger', msg)
      return null
    }
  }

  async function setToolEnabled(id: string, enabled: boolean): Promise<ToolConfig | null> {
    try {
      const updated = await toggleTool(id, enabled)
      pushToast('info', `${updated.display_name || updated.name} ${updated.is_enabled ? 'enabled' : 'disabled'}.`)
      await refreshTools()
      return updated
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to toggle tool'
      pushToast('danger', msg)
      return null
    }
  }

  async function removeTool(id: string, name?: string): Promise<boolean> {
    try {
      await deleteTool(id)
      pushToast('info', `Deleted tool${name ? ` "${name}"` : ''}.`)
      await refreshTools()
      return true
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to delete tool'
      pushToast('danger', msg)
      return false
    }
  }

  async function runToolTest(id: string, args: Record<string, unknown>): Promise<ToolTestResult | null> {
    try {
      const res = await testTool(id, args)
      await refreshTools()
      return res
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to run tool test'
      pushToast('danger', msg)
      return null
    }
  }

  async function addCommand(payload: Partial<CommandConfig>): Promise<CommandConfig | null> {
    try {
      const created = await createCommand(payload)
      pushToast('success', `Created command "${created.display_name || created.name}".`)
      await refreshCommands()
      return created
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to create command'
      pushToast('danger', msg)
      return null
    }
  }

  async function saveCommand(id: string, payload: Partial<CommandConfig>): Promise<CommandConfig | null> {
    try {
      const updated = await updateCommand(id, payload)
      pushToast('success', `Saved command "${updated.display_name || updated.name}".`)
      await refreshCommands()
      return updated
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to save command'
      pushToast('danger', msg)
      return null
    }
  }

  async function setCommandEnabled(id: string, enabled: boolean): Promise<CommandConfig | null> {
    try {
      const updated = await toggleCommand(id, enabled)
      pushToast('info', `${updated.display_name || updated.name} ${updated.is_enabled ? 'enabled' : 'disabled'}.`)
      await refreshCommands()
      return updated
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to toggle command'
      pushToast('danger', msg)
      return null
    }
  }

  async function removeCommand(id: string, name?: string): Promise<boolean> {
    try {
      await deleteCommand(id)
      pushToast('info', `Deleted command${name ? ` "${name}"` : ''}.`)
      await refreshCommands()
      return true
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to delete command'
      pushToast('danger', msg)
      return false
    }
  }

  async function runCommandMatchTest(input: string): Promise<CommandMatchResult | null> {
    try {
      return await testCommandMatch(input)
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Failed to test command phrase'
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
    aiStatus,
    ttsStatus,
    voiceSamples,
    tools,
    commands,
    connected,
    loading,
    errorMessage,
    selectedTargetDeviceId,
    faceMotionPaused,
    toasts,
    startSync,
    stopSync,
    refreshSnapshot,
    refreshAIStatus,
    refreshTTSStatus,
    refreshVoiceSamples,
    refreshTools,
    refreshCommands,
    resolveTargetName,
    speak,
    stopSpeaking,
    askAssistant,
    resetConversation,
    changeExpression,
    saveConfig,
    selectCharacter,
    createLibraryCharacter,
    updateLibraryCharacter,
    duplicateLibraryCharacter,
    deleteLibraryCharacter,
    previewLibraryCharacter,
    addTool,
    saveTool,
    setToolEnabled,
    removeTool,
    runToolTest,
    addCommand,
    saveCommand,
    setCommandEnabled,
    removeCommand,
    runCommandMatchTest,
    dismissToast,
  }
}
