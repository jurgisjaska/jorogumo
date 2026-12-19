<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import {
  IconCheck,
  IconCopy,
  IconEdit,
  IconMicrophone,
  IconMoodSmile,
  IconMusic,
  IconPlayerPlay,
  IconPlus,
  IconRefresh,
  IconRotate,
  IconSparkles,
  IconTrash,
  IconUpload,
  IconVolume,
  IconX,
} from '@tabler/icons-vue'
import { useJorogumo } from '../composables/useJorogumo'
import { apiUrl, deleteVoiceSample, previewTTSAudio, uploadVoiceSample } from '../services/api'
import type {
  CharacterConfig,
  EmotionConfig,
  FXPresetInfo,
  VoiceConfig,
  VoiceFXConfig,
  VoiceSampleInfo,
} from '../types/jorogumo'

interface EmotionPreset {
  id: string
  label: string
  config: EmotionConfig
}

const EMOTION_PRESETS: EmotionPreset[] = [
  {
    id: 'rocky',
    label: 'Expressive (Rocky)',
    config: { enabled: true, expressiveness: 0.9, neutral_to_default: true, modulate_voice: false, remap: {} },
  },
  {
    id: 'tars',
    label: 'Deadpan (TARS)',
    config: {
      enabled: true,
      expressiveness: 0.25,
      neutral_to_default: true,
      modulate_voice: false,
      remap: { love: 'playful', shy: 'skeptical', excited: 'proud', scared: 'skeptical', laughing: 'playful' },
    },
  },
  {
    id: 'jarvis',
    label: 'Composed (J.A.R.V.I.S.)',
    config: {
      enabled: true,
      expressiveness: 0.5,
      neutral_to_default: true,
      modulate_voice: false,
      remap: { angry: 'skeptical', scared: 'surprised', laughing: 'playful', shy: 'proud' },
    },
  },
  {
    id: 'static',
    label: 'Static (Off)',
    config: { enabled: false, expressiveness: 0.5, neutral_to_default: true, modulate_voice: false, remap: {} },
  },
]

const FALLBACK_FX_PRESETS: FXPresetInfo[] = [
  {
    id: 'none',
    label: 'Clean (No FX)',
    description: 'Unprocessed speech.',
    profile: { preset: 'none', musical_chords: false, chord_volume: 0, metallic: 0, radio_filter: 0, reverb: 0, pitch_shift: 1.0 },
  },
  {
    id: 'rocky',
    label: 'Rocky (Musical Chords + Resonance)',
    description: 'Eridian harmonic chords with subtle resonant shimmer.',
    profile: { preset: 'rocky', musical_chords: true, chord_volume: 0.38, metallic: 0.24, radio_filter: 0.08, reverb: 0.16, pitch_shift: 1.04 },
  },
  {
    id: 'rocky-clone',
    label: 'Rocky Cloned Voice (Chords + Light Sheen)',
    description: 'Word-mapped Eridian chords with minimal metallic coloring so cloned voices stay crisp.',
    profile: { preset: 'rocky-clone', musical_chords: true, chord_volume: 0.34, metallic: 0.06, radio_filter: 0, reverb: 0.16, pitch_shift: 1.0 },
  },
  {
    id: 'tars',
    label: 'TARS (Tactical Intercom)',
    description: 'Deepened tone with subtle unit speaker warmth.',
    profile: { preset: 'tars', musical_chords: false, chord_volume: 0, metallic: 0.08, radio_filter: 0.38, reverb: 0.08, pitch_shift: 0.96 },
  },
  {
    id: 'jarvis',
    label: 'J.A.R.V.I.S. (Holographic Sheen)',
    description: 'Polished studio air and architectural room presence.',
    profile: { preset: 'jarvis', musical_chords: false, chord_volume: 0, metallic: 0.05, radio_filter: 0.14, reverb: 0.18, pitch_shift: 1.0 },
  },
  {
    id: 'robot',
    label: 'Sci-Fi Robot',
    description: 'Distinct synthetic comb resonance and metallic timbre.',
    profile: { preset: 'robot', musical_chords: false, chord_volume: 0, metallic: 0.55, radio_filter: 0.25, reverb: 0.12, pitch_shift: 0.98 },
  },
  {
    id: 'radio',
    label: 'Comms Radio',
    description: 'Band-limited tactical radio transmission voice.',
    profile: { preset: 'radio', musical_chords: false, chord_volume: 0, metallic: 0.05, radio_filter: 0.78, reverb: 0.05, pitch_shift: 1.0 },
  },
]

const NEURAL_QUICK_VOICES = [
  { id: 'am_puck(2)+am_echo(1)', label: 'Rocky Blend', hint: 'Bright & eager US' },
  { id: 'am_onyx(2)+am_adam(1)', label: 'TARS Blend', hint: 'Deep deadpan US' },
  { id: 'bm_george(2)+bm_daniel(1)', label: 'J.A.R.V.I.S. Blend', hint: 'Refined British' },
  { id: 'af_heart', label: 'Heart', hint: 'Warm US female' },
  { id: 'bf_emma', label: 'Emma', hint: 'Poised UK female' },
]

const COMMON_LANGS = ['en-US', 'en-GB', 'en-AU', 'en-IE', 'de-DE', 'fr-FR', 'es-ES', 'lt-LT', 'ja-JP']

const {
  character,
  characters,
  deviceVoices,
  emotions,
  aiStatus,
  ttsStatus,
  voiceSamples,
  selectedTargetDeviceId,
  resolveTargetName,
  refreshAIStatus,
  refreshTTSStatus,
  refreshVoiceSamples,
  speak,
  selectCharacter,
  createLibraryCharacter,
  updateLibraryCharacter,
  duplicateLibraryCharacter,
  deleteLibraryCharacter,
  previewLibraryCharacter,
} = useJorogumo()

const searchQuery = ref('')
const greetOnSwitch = ref(true)
const editingId = ref<string | null>(null)
const isCreatingNew = ref(false)
const dirty = ref(false)
const lastHydratedSignature = ref('')
const saving = ref(false)
const activatingId = ref('')
const previewingId = ref('')
const auditingDevice = ref(false)
const previewingLocal = ref(false)
const previewError = ref('')
const refreshingAI = ref(false)
const migratingAllToDefaultAI = ref(false)
const refreshingTTS = ref(false)
const uploadingSample = ref(false)
const deletingSample = ref(false)
const sampleError = ref('')
const sampleFileInputRef = ref<HTMLInputElement | null>(null)
const auditionText = ref('')
const editorSectionRef = ref<HTMLElement | null>(null)
const formRef = ref<HTMLFormElement | null>(null)
const nameInputRef = ref<HTMLInputElement | null>(null)

// Native modal dialog for delete confirmation
const deleteDialogRef = ref<HTMLDialogElement | null>(null)
const pendingDelete = ref<CharacterConfig | null>(null)
const deleting = ref(false)

let localPreviewAudio: HTMLAudioElement | null = null
let localPreviewBlobUrl = ''

// Browser-local SpeechSynthesis voices (for on-device fallback voice list)
const browserVoices = ref<{ name: string; lang: string; local: boolean }[]>([])
const hasBrowserSpeech =
  typeof window !== 'undefined' &&
  'speechSynthesis' in window &&
  typeof SpeechSynthesisUtterance === 'function'

const form = reactive({
  name: '',
  persona: '',
  system_prompt: '',
  model_provider: 'default',
  model: 'local-mock',
  temperature: 0.7,
  default_expression: 'idle',
  greeting: '',
  demo: '',
  tool_style: '',
  voice_enabled: true,
  voice_engine: 'tts' as 'tts' | 'kokoro' | 'device',
  voice_tts_voice: 'am_puck',
  voice_ref_audio: '',
  voice_ref_text: '',
  voice_rate: 1.0,
  voice_pitch: 1.0,
  voice_lang: 'en-US',
  voice_name: '',
  fx_preset: 'none',
  fx_musical_chords: false,
  fx_chord_volume: 0.35,
  fx_metallic: 0,
  fx_radio_filter: 0,
  fx_reverb: 0,
  fx_pitch_shift: 1.0,
  emotion_enabled: true,
  emotion_expressiveness: 0.55,
  emotion_neutral_to_default: true,
  emotion_remap: {} as Record<string, string>,
})

const newRemapFrom = ref('love')
const newRemapTo = ref('playful')

const geminiStatus = computed(() => aiStatus.value?.providers?.gemini ?? null)
const defaultAIProvider = computed(() => aiStatus.value?.default_provider || 'mock')
const defaultAIModel = computed(() => aiStatus.value?.default_model || 'local-mock')
const effectiveFormProvider = computed(() => {
  const raw = (form.model_provider || '').trim().toLowerCase()
  if (!raw || raw === 'default') return defaultAIProvider.value
  return raw
})
const suggestedModels = computed(() => {
  const providerKey = effectiveFormProvider.value
  const list = aiStatus.value?.providers?.[providerKey]?.models ?? []
  if (list.length > 0) return list
  if (providerKey === 'gemini') {
    return [
      { id: 'gemini-3.5-flash-lite', display_name: 'Gemini 3.5 Flash-Lite', provider: 'gemini' },
      { id: 'gemini-3.5-flash', display_name: 'Gemini 3.5 Flash', provider: 'gemini' },
      { id: 'gemini-flash-lite-latest', display_name: 'Gemini Flash-Lite (Latest)', provider: 'gemini' },
      { id: 'gemini-flash-latest', display_name: 'Gemini Flash (Latest)', provider: 'gemini' },
      { id: 'gemini-pro-latest', display_name: 'Gemini Pro (Latest)', provider: 'gemini' },
    ]
  }
  return [{ id: 'local-mock', display_name: 'Local Mock', provider: 'mock' }]
})
const charactersOnLegacyMock = computed(() =>
  defaultAIProvider.value === 'gemini'
    ? characters.value.filter((c) => (c.model_provider || '').toLowerCase() === 'mock')
    : [],
)

const fxPresets = computed<FXPresetInfo[]>(() =>
  ttsStatus.value?.fx_presets?.length ? ttsStatus.value.fx_presets : FALLBACK_FX_PRESETS,
)

const neuralVoices = computed(() => {
  if (form.voice_engine === 'kokoro' && ttsStatus.value?.kokoro?.voices?.length) {
    return ttsStatus.value.kokoro.voices
  }
  return ttsStatus.value?.voices ?? []
})
const isMLXAudio = computed(() => (ttsStatus.value?.provider || '').toLowerCase().includes('mlx'))
const kokoroStatus = computed(() => ttsStatus.value?.kokoro ?? null)
const ttsBusyMessage = computed(() => {
  if (uploadingSample.value) return 'Uploading & preparing reference voice clip...'
  if (previewingLocal.value || auditingDevice.value) {
    if (form.voice_engine === 'tts' && form.voice_ref_audio) {
      return ttsStatus.value?.activity || 'Cloning voice & synthesizing audio on Apple Silicon...'
    }
    return ttsStatus.value?.activity || 'Synthesizing neural audio...'
  }
  if (ttsStatus.value?.busy && ttsStatus.value.activity) return ttsStatus.value.activity
  if (ttsStatus.value?.managed_running && !ttsStatus.value?.available) {
    return 'Starting local mlx-audio server — voice cloning will be ready in a few seconds...'
  }
  return ''
})
const voiceCloneBlockedReason = computed(() => {
  if (!ttsStatus.value) return 'Checking local MLX-Audio voice engine status...'
  if (!ttsStatus.value.enabled) return 'Local neural TTS is disabled in .env (TTS_ENABLED=false).'
  if (!ttsStatus.value.supports_cloning) {
    return `Current TTS provider (${ttsStatus.value.provider}) does not support zero-shot voice cloning.`
  }
  if (!ttsStatus.value.available) {
    if (ttsStatus.value.managed_running) {
      return 'MLX-Audio is still starting up in the Brain. Voice cloning will become available automatically.'
    }
    return ttsStatus.value.error || 'MLX-Audio server is offline. Run `make install-tts` and restart the Brain.'
  }
  return ''
})
const canPreviewNeural = computed(() => {
  if (form.voice_engine === 'tts') return Boolean(ttsStatus.value?.available)
  if (form.voice_engine === 'kokoro') return Boolean(kokoroStatus.value?.available)
  return false
})

const filteredCharacters = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return characters.value
  return characters.value.filter((item) => {
    const haystack = `${item.name} ${item.persona} ${item.voice?.engine ?? ''} ${item.voice?.tts_voice ?? ''} ${item.voice?.lang ?? ''} ${item.voice?.fx?.preset ?? ''}`.toLowerCase()
    return haystack.includes(q)
  })
})

const editingCharacter = computed<CharacterConfig | null>(() => {
  if (isCreatingNew.value || !editingId.value) return null
  return characters.value.find((c) => (c.id || c.slug) === editingId.value) ?? null
})

const allLanguageSuggestions = computed(() => {
  const set = new Set<string>(COMMON_LANGS)
  for (const v of deviceVoices.value) {
    if (v.lang) set.add(v.lang)
  }
  for (const v of browserVoices.value) {
    if (v.lang) set.add(v.lang)
  }
  return Array.from(set).sort()
})

const combinedDeviceVoiceOptions = computed(() => {
  const options: { value: string; label: string; lang: string }[] = []
  const seen = new Set<string>()

  for (const v of deviceVoices.value) {
    const key = v.name.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    options.push({
      value: v.name,
      label: `${v.name} (${v.lang || 'default'} · ${v.source}${v.local ? '' : ' · network'})`,
      lang: v.lang,
    })
  }

  for (const v of browserVoices.value) {
    const key = v.name.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    options.push({
      value: v.name,
      label: `${v.name} (${v.lang || 'default'} · This browser)`,
      lang: v.lang,
    })
  }

  const wantedPrefix = (form.voice_lang || '').trim().toLowerCase().split('-')[0]
  return options.sort((a, b) => {
    const aMatch = wantedPrefix && a.lang.toLowerCase().startsWith(wantedPrefix) ? 0 : 1
    const bMatch = wantedPrefix && b.lang.toLowerCase().startsWith(wantedPrefix) ? 0 : 1
    if (aMatch !== bMatch) return aMatch - bMatch
    return a.label.localeCompare(b.label)
  })
})

function loadBrowserVoices() {
  if (!hasBrowserSpeech) return
  try {
    const raw = window.speechSynthesis.getVoices() || []
    browserVoices.value = raw
      .filter((v) => Boolean(v.name))
      .map((v) => ({
        name: v.name,
        lang: v.lang || '',
        local: Boolean(v.localService),
      }))
  } catch {
    browserVoices.value = []
  }
}

function stopLocalPreviewAudio() {
  if (localPreviewAudio) {
    localPreviewAudio.pause()
    localPreviewAudio.src = ''
    localPreviewAudio = null
  }
  if (localPreviewBlobUrl) {
    URL.revokeObjectURL(localPreviewBlobUrl)
    localPreviewBlobUrl = ''
  }
}

onMounted(() => {
  void refreshVoiceSamples()
  void refreshAIStatus()
  void refreshTTSStatus()
  if (hasBrowserSpeech) {
    loadBrowserVoices()
    window.speechSynthesis.addEventListener('voiceschanged', loadBrowserVoices)
  }
})

onUnmounted(() => {
  stopLocalPreviewAudio()
  if (hasBrowserSpeech) {
    window.speechSynthesis.removeEventListener('voiceschanged', loadBrowserVoices)
  }
})

function characterFormSignature(c: CharacterConfig): string {
  return JSON.stringify({
    id: c.id || '',
    slug: c.slug || '',
    name: c.name || '',
    persona: c.persona || '',
    system_prompt: c.system_prompt || '',
    model_provider: c.model_provider || '',
    model: c.model || '',
    temperature: c.temperature ?? 0.7,
    default_expression: c.default_expression || '',
    prompts: c.prompts || {},
    voice: c.voice || null,
    emotion: c.emotion || null,
  })
}

function resolveEditableProvider(raw?: string): string {
  const cleaned = (raw || '').trim().toLowerCase()
  if (!cleaned || cleaned === 'default') {
    return defaultAIProvider.value === 'gemini' ? 'gemini' : 'mock'
  }
  return cleaned === 'gemini' ? 'gemini' : 'mock'
}

function hydrateForm(c: CharacterConfig) {
  form.name = c.name
  form.persona = c.persona
  form.system_prompt = c.system_prompt
  form.model_provider = resolveEditableProvider(c.model_provider)
  form.model = c.model || defaultAIModel.value || 'local-mock'
  form.temperature = c.temperature ?? 0.7
  form.default_expression = c.default_expression || c.expression || 'idle'
  form.greeting = c.prompts?.greeting ?? ''
  form.demo = c.prompts?.demo ?? ''
  form.tool_style = c.prompts?.tool_style ?? ''
  form.voice_enabled = c.voice?.enabled ?? true
  form.voice_engine =
    c.voice?.engine === 'kokoro' ? 'kokoro' : c.voice?.engine === 'tts' ? 'tts' : 'device'
  form.voice_tts_voice = c.voice?.tts_voice || 'am_puck'
  form.voice_ref_audio = c.voice?.ref_audio || ''
  form.voice_ref_text = c.voice?.ref_text || ''
  form.voice_rate = c.voice?.rate ?? 1.0
  form.voice_pitch = c.voice?.pitch ?? 1.0
  form.voice_lang = c.voice?.lang ?? 'en-US'
  form.voice_name = c.voice?.voice ?? ''

  const fx = c.voice?.fx
  form.fx_preset = fx?.preset || 'none'
  form.fx_musical_chords = Boolean(fx?.musical_chords)
  form.fx_chord_volume = fx?.chord_volume ?? 0.35
  form.fx_metallic = fx?.metallic ?? 0
  form.fx_radio_filter = fx?.radio_filter ?? 0
  form.fx_reverb = fx?.reverb ?? 0
  form.fx_pitch_shift = fx?.pitch_shift ?? 1.0

  const em = c.emotion
  form.emotion_enabled = em?.enabled ?? true
  form.emotion_expressiveness = em?.expressiveness ?? 0.55
  form.emotion_neutral_to_default = em?.neutral_to_default ?? true
  form.emotion_remap = em?.remap ? { ...em.remap } : {}

  auditionText.value = c.prompts?.greeting || `Hello! This is ${c.name}.`
  previewError.value = ''
  dirty.value = false
  lastHydratedSignature.value = characterFormSignature(c)
}

watch(
  [characters, character, defaultAIProvider],
  () => {
    if (isCreatingNew.value) return
    if (!editingId.value) {
      const active =
        characters.value.find((c) => c.is_active || (character.value.id && c.id === character.value.id)) ??
        characters.value[0] ??
        character.value
      editingId.value = active.id || active.slug || null
      hydrateForm(active)
      return
    }
    const current = characters.value.find((c) => (c.id || c.slug) === editingId.value)
    if (!current) {
      const fallback = characters.value[0] ?? character.value
      editingId.value = fallback.id || fallback.slug || null
      hydrateForm(fallback)
      return
    }
    // Only re-hydrate when the character's editable fields actually changed (never on routine
    // device heartbeats or facial expression ticks, which would disrupt open dropdown menus).
    const nextSig = characterFormSignature(current)
    if (!dirty.value && nextSig !== lastHydratedSignature.value) {
      hydrateForm(current)
    } else if (!dirty.value && (!current.model_provider || current.model_provider === 'default')) {
      form.model_provider = resolveEditableProvider(current.model_provider)
    }
  },
  { immediate: true },
)

function startEdit(item: CharacterConfig, scroll = true) {
  isCreatingNew.value = false
  editingId.value = item.id || item.slug || null
  hydrateForm(item)
  if (scroll) {
    editorSectionRef.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
}

function startCreateNew() {
  isCreatingNew.value = true
  editingId.value = null
  lastHydratedSignature.value = ''
  form.name = ''
  form.persona = ''
  form.system_prompt = ''
  form.model_provider = resolveEditableProvider('default')
  form.model = defaultAIModel.value || character.value.model || 'local-mock'
  form.temperature = 0.7
  form.default_expression = 'idle'
  form.greeting = ''
  form.demo = ''
  form.tool_style = 'Summarize tool results concisely before proposing next steps.'
  form.voice_enabled = true
  form.voice_engine = ttsStatus.value?.available
    ? 'tts'
    : kokoroStatus.value?.available
      ? 'kokoro'
      : 'device'
  form.voice_tts_voice = 'af_heart'
  form.voice_ref_audio = ''
  form.voice_ref_text = ''
  form.voice_rate = 1.0
  form.voice_pitch = 1.0
  form.voice_lang = 'en-US'
  form.voice_name = ''
  form.fx_preset = 'none'
  form.fx_musical_chords = false
  form.fx_chord_volume = 0.35
  form.fx_metallic = 0
  form.fx_radio_filter = 0
  form.fx_reverb = 0
  form.fx_pitch_shift = 1.0
  form.emotion_enabled = true
  form.emotion_expressiveness = 0.55
  form.emotion_neutral_to_default = true
  form.emotion_remap = {}
  auditionText.value = 'Systems online. Ready to assist.'
  previewError.value = ''
  dirty.value = false
  editorSectionRef.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  window.setTimeout(() => nameInputRef.value?.focus(), 200)
}

function revertEditor() {
  if (isCreatingNew.value) {
    const active = characters.value.find((c) => c.is_active) ?? characters.value[0] ?? character.value
    startEdit(active, false)
    return
  }
  if (editingCharacter.value) {
    hydrateForm(editingCharacter.value)
  }
}

function applyFXPreset(preset: FXPresetInfo) {
  form.fx_preset = preset.id
  form.fx_musical_chords = Boolean(preset.profile.musical_chords)
  form.fx_chord_volume = preset.profile.chord_volume ?? 0.35
  form.fx_metallic = preset.profile.metallic ?? 0
  form.fx_radio_filter = preset.profile.radio_filter ?? 0
  form.fx_reverb = preset.profile.reverb ?? 0
  form.fx_pitch_shift = preset.profile.pitch_shift ?? 1.0
  dirty.value = true
}

function markFXCustom() {
  form.fx_preset = 'custom'
  dirty.value = true
}

function applyQuickNeuralVoice(voiceId: string) {
  if (form.voice_engine === 'device') {
    form.voice_engine = ttsStatus.value?.available ? 'tts' : kokoroStatus.value?.available ? 'kokoro' : 'tts'
  }
  form.voice_tts_voice = voiceId
  dirty.value = true
}

function applyEmotionPreset(preset: EmotionPreset) {
  form.emotion_enabled = preset.config.enabled
  form.emotion_expressiveness = preset.config.expressiveness
  form.emotion_neutral_to_default = preset.config.neutral_to_default
  form.emotion_remap = preset.config.remap ? { ...preset.config.remap } : {}
  dirty.value = true
}

function addEmotionRemap() {
  const from = newRemapFrom.value.trim()
  const to = newRemapTo.value.trim()
  if (!from || !to || from === to) return
  form.emotion_remap = { ...form.emotion_remap, [from]: to }
  dirty.value = true
}

function removeEmotionRemap(fromKey: string) {
  const next = { ...form.emotion_remap }
  delete next[fromKey]
  form.emotion_remap = next
  dirty.value = true
}

function buildEmotionPayload(): EmotionConfig {
  return {
    enabled: form.emotion_enabled,
    expressiveness: Number(form.emotion_expressiveness),
    neutral_to_default: form.emotion_neutral_to_default,
    modulate_voice: false,
    remap: { ...form.emotion_remap },
  }
}

function buildFXPayload(): VoiceFXConfig {
  return {
    preset: form.fx_preset || 'none',
    musical_chords: form.fx_musical_chords,
    chord_volume: Number(form.fx_chord_volume),
    metallic: Number(form.fx_metallic),
    radio_filter: Number(form.fx_radio_filter),
    reverb: Number(form.fx_reverb),
    pitch_shift: Number(form.fx_pitch_shift),
  }
}

function buildVoicePayload(): VoiceConfig {
  return {
    enabled: form.voice_enabled,
    engine: form.voice_engine,
    tts_voice: form.voice_tts_voice.trim(),
    ref_audio: form.voice_ref_audio.trim(),
    ref_text: form.voice_ref_text.trim(),
    rate: Number(form.voice_rate),
    pitch: Number(form.voice_pitch),
    lang: form.voice_lang.trim() || 'en-US',
    voice: form.voice_name.trim(),
    fx: buildFXPayload(),
  }
}

function buildCharacterPayload(activate = false): Partial<CharacterConfig> {
  return {
    name: form.name.trim(),
    persona: form.persona.trim(),
    system_prompt: form.system_prompt.trim(),
    model_provider: resolveEditableProvider(form.model_provider),
    model: form.model.trim() || defaultAIModel.value || 'local-mock',
    temperature: Number(form.temperature),
    default_expression: form.default_expression || 'idle',
    voice: buildVoicePayload(),
    emotion: buildEmotionPayload(),
    prompts: {
      greeting: form.greeting.trim(),
      demo: form.demo.trim(),
      tool_style: form.tool_style.trim(),
    },
    ...(activate ? { is_active: true } : {}),
  }
}

async function handleSave(activateAfter = false) {
  if (saving.value) return
  if (formRef.value && !formRef.value.reportValidity()) return
  if (!form.name.trim() || !form.system_prompt.trim()) return

  saving.value = true
  try {
    if (isCreatingNew.value) {
      const created = await createLibraryCharacter(buildCharacterPayload(activateAfter))
      if (created) {
        isCreatingNew.value = false
        editingId.value = created.id || created.slug || null
        hydrateForm(created)
        if (activateAfter && greetOnSwitch.value && created.id) {
          await selectCharacter(created.id, { greet: true })
        }
      }
      return
    }

    const id = editingId.value
    if (!id) return
    const updated = await updateLibraryCharacter(id, buildCharacterPayload(false))
    if (updated) {
      hydrateForm(updated)
      if (activateAfter && !updated.is_active) {
        await selectCharacter(updated.id || id, { greet: greetOnSwitch.value })
      }
    }
  } finally {
    saving.value = false
  }
}

async function handleActivate(item: CharacterConfig) {
  const id = item.id || item.slug
  if (!id || activatingId.value) return
  activatingId.value = id
  try {
    await selectCharacter(id, { greet: greetOnSwitch.value })
  } finally {
    activatingId.value = ''
  }
}

async function handlePreviewCard(item: CharacterConfig) {
  const id = item.id || item.slug
  if (!id || previewingId.value) return
  previewingId.value = id
  try {
    await previewLibraryCharacter(id)
  } finally {
    previewingId.value = ''
  }
}

async function handleDuplicate(item: CharacterConfig) {
  const id = item.id || item.slug
  if (!id) return
  const dup = await duplicateLibraryCharacter(id)
  if (dup) {
    startEdit(dup, true)
  }
}

function openDeleteDialog(item: CharacterConfig) {
  pendingDelete.value = item
  deleteDialogRef.value?.showModal()
}

async function handleDeleteDialogClose() {
  const dialog = deleteDialogRef.value
  const choice = dialog?.returnValue ?? ''
  if (dialog) {
    dialog.returnValue = ''
  }
  const target = pendingDelete.value
  pendingDelete.value = null

  if (choice === 'delete' && target) {
    const id = target.id || target.slug
    if (!id) return
    deleting.value = true
    try {
      const deleted = await deleteLibraryCharacter(id, target.name)
      if (deleted && editingId.value === id) {
        editingId.value = null
      }
    } finally {
      deleting.value = false
    }
  }
}

async function handleRefreshAI() {
  refreshingAI.value = true
  try {
    await refreshAIStatus()
  } finally {
    refreshingAI.value = false
  }
}

function handleProviderChange() {
  const provider = effectiveFormProvider.value
  if (provider === 'gemini' && (!form.model.trim() || form.model.trim() === 'local-mock')) {
    form.model = geminiStatus.value?.model || 'gemini-3.5-flash-lite'
  } else if (provider === 'mock') {
    form.model = 'local-mock'
  }
  dirty.value = true
}

async function switchAllLegacyMockToDefault() {
  if (migratingAllToDefaultAI.value) return
  migratingAllToDefaultAI.value = true
  try {
    const targetModel = geminiStatus.value?.model || defaultAIModel.value || 'gemini-3.5-flash-lite'
    for (const c of charactersOnLegacyMock.value) {
      const id = c.id || c.slug
      if (!id) continue
      await updateLibraryCharacter(id, {
        model_provider: 'default',
        model: !c.model || c.model === 'local-mock' ? targetModel : c.model,
      })
    }
  } finally {
    migratingAllToDefaultAI.value = false
  }
}

function resolvedProviderFor(item: CharacterConfig): string {
  const raw = (item.model_provider || '').trim().toLowerCase()
  if (!raw || raw === 'default') return defaultAIProvider.value
  return raw
}

function aiProviderBadgeLabel(item: CharacterConfig): string {
  const provider = resolvedProviderFor(item)
  if (provider === 'gemini') {
    const model = item.model && item.model !== 'local-mock' ? item.model : geminiStatus.value?.model || 'gemini-3.5-flash-lite'
    return `Gemini · ${model}`
  }
  return 'Mock AI'
}

async function handleRefreshTTS() {
  refreshingTTS.value = true
  try {
    await Promise.all([refreshVoiceSamples(), refreshTTSStatus()])
  } finally {
    refreshingTTS.value = false
  }
}

function selectVoiceSample(sampleName: string) {
  form.voice_ref_audio = sampleName
  dirty.value = true
}

function triggerSampleUpload() {
  sampleError.value = ''
  sampleFileInputRef.value?.click()
}

async function handleSampleFileChange(event: Event) {
  const input = event.target as HTMLInputElement | null
  const file = input?.files?.[0]
  if (!file) return

  uploadingSample.value = true
  sampleError.value = ''
  try {
    const saved = await uploadVoiceSample(file)
    await Promise.all([refreshVoiceSamples(), refreshTTSStatus()])
    form.voice_engine = 'tts'
    form.voice_ref_audio = saved.name
    dirty.value = true
  } catch (err) {
    sampleError.value = err instanceof Error ? err.message : 'Failed uploading voice reference clip.'
  } finally {
    uploadingSample.value = false
    if (input) input.value = ''
  }
}

function playVoiceSampleItem(sample: VoiceSampleInfo) {
  stopLocalPreviewAudio()
  const audio = new Audio(apiUrl(sample.url))
  localPreviewAudio = audio
  audio.onended = () => stopLocalPreviewAudio()
  audio.onerror = () => stopLocalPreviewAudio()
  void audio.play()
}

async function removeVoiceSampleItem(name: string) {
  const cleanName = name.trim()
  if (!cleanName || deletingSample.value) return
  deletingSample.value = true
  sampleError.value = ''
  try {
    await deleteVoiceSample(cleanName)
    if (form.voice_ref_audio.trim() === cleanName) {
      form.voice_ref_audio = ''
      dirty.value = true
    }
    await Promise.all([refreshVoiceSamples(), refreshTTSStatus()])
  } catch (err) {
    sampleError.value = err instanceof Error ? err.message : 'Failed deleting voice sample.'
  } finally {
    deletingSample.value = false
  }
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes < 1024) return `${bytes || 0} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

async function testVoiceOnDevice() {
  if (auditingDevice.value) return
  const text = (auditionText.value || form.greeting || `Hello, I am ${form.name || 'your assistant'}.`).trim()
  if (!text) return
  auditingDevice.value = true
  try {
    await speak(text, form.default_expression || 'happy', selectedTargetDeviceId.value, buildVoicePayload())
  } finally {
    auditingDevice.value = false
  }
}

async function previewVoiceInBrowser() {
  const text = (auditionText.value || form.greeting || `Hello, I am ${form.name || 'your assistant'}.`).trim()
  if (!text) return

  previewError.value = ''
  stopLocalPreviewAudio()

  // When a Neural TTS engine (MLX-Audio or Kokoro Docker) is selected and online, audition its real WAV + FX right here.
  if (canPreviewNeural.value) {
    previewingLocal.value = true
    try {
      const blob = await previewTTSAudio({
        text,
        voice: buildVoicePayload(),
        emotion: buildEmotionPayload(),
        default_expression: form.default_expression || 'idle',
      })
      localPreviewBlobUrl = URL.createObjectURL(blob)
      const audio = new Audio(localPreviewBlobUrl)
      localPreviewAudio = audio
      audio.onended = () => stopLocalPreviewAudio()
      audio.onerror = () => stopLocalPreviewAudio()
      await audio.play()
      return
    } catch (err) {
      previewError.value = err instanceof Error ? err.message : 'Neural TTS preview failed; playing browser voice instead.'
    } finally {
      previewingLocal.value = false
    }
  }

  if (!hasBrowserSpeech) return
  window.speechSynthesis.cancel()
  const u = new SpeechSynthesisUtterance(text)
  u.rate = Number(form.voice_rate) || 1.0
  u.pitch = Number(form.voice_pitch) || 1.0
  u.lang = form.voice_lang.trim() || 'en-US'

  const voices = window.speechSynthesis.getVoices() || []
  const wantedName = form.voice_name.trim().toLowerCase()
  const wantedLang = u.lang.toLowerCase()
  const matched =
    (wantedName ? voices.find((v) => v.name.toLowerCase().includes(wantedName)) : null) ||
    voices.find((v) => v.localService && v.lang.toLowerCase() === wantedLang) ||
    voices.find((v) => v.lang.toLowerCase() === wantedLang) ||
    voices.find((v) => v.lang.toLowerCase().startsWith(wantedLang.split('-')[0]))
  if (matched) {
    u.voice = matched
  }
  window.speechSynthesis.speak(u)
}

function isCharacterActive(item: CharacterConfig): boolean {
  return Boolean(item.is_active || (character.value.id && item.id === character.value.id))
}

function voiceEngineBadgeLabel(engine?: string): string {
  if (engine === 'kokoro') return 'Kokoro'
  if (engine === 'tts') return isMLXAudio.value ? 'MLX-Audio' : 'Neural TTS'
  return 'On-Device'
}

function voiceEngineBadgeClass(engine?: string): string {
  if (engine === 'kokoro') return 'bg-cyan-lt text-cyan'
  if (engine === 'tts') return 'bg-primary-lt text-primary'
  return 'bg-secondary-lt text-secondary'
}

function fxSummaryLabel(fx?: VoiceFXConfig): string {
  if (!fx) return ''
  if (fx.preset && fx.preset !== 'none') return `FX: ${fx.preset}`
  if (fx.musical_chords) return 'FX: chords'
  return ''
}

function emotionSummaryLabel(em?: EmotionConfig): string {
  if (!em) return ''
  if (!em.enabled) return 'Static mood'
  const pct = Math.round((em.expressiveness ?? 0.55) * 100)
  if (pct >= 75) return `Expressive ${pct}%`
  if (pct <= 35) return `Deadpan ${pct}%`
  return `Emotion ${pct}%`
}
</script>

<template>
  <div class="page-header d-print-none">
    <div class="container-xl">
      <div class="row g-2 align-items-center">
        <div class="col">
          <div class="page-pretitle">Voices &amp; Personalities</div>
          <h1 class="page-title">Character Library</h1>
        </div>
        <div class="col-auto d-flex flex-wrap align-items-center gap-3">
          <label class="form-check form-switch mb-0">
            <input v-model="greetOnSwitch" class="form-check-input" type="checkbox" name="greet_on_switch" />
            <span class="form-check-label small">Greet aloud when switching</span>
          </label>
          <button
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-1"
            @click="startCreateNew"
          >
            <IconPlus :size="16" />
            <span>New character</span>
          </button>
        </div>
      </div>
    </div>
  </div>

  <div class="page-body">
    <div class="container-xl">
      <!-- AI Provider Status Strip (Gemini / Mock) -->
      <div class="card mb-3">
        <div class="card-body py-2 px-3 d-flex flex-wrap align-items-center justify-content-between gap-2">
          <div class="d-flex flex-wrap align-items-center gap-2 small">
            <span
              class="badge"
              :class="
                geminiStatus?.available
                  ? 'bg-green-lt text-green'
                  : geminiStatus?.configured
                    ? 'bg-red-lt text-red'
                    : 'bg-secondary-lt text-secondary'
              "
            >
              <span
                class="status-dot me-1"
                :class="
                  geminiStatus?.available
                    ? 'status-dot-animated bg-green'
                    : geminiStatus?.configured
                      ? 'bg-red'
                      : 'bg-secondary'
                "
              />
              <template v-if="geminiStatus?.available">
                Gemini Online
              </template>
              <template v-else-if="geminiStatus?.configured">
                Gemini Error
              </template>
              <template v-else>
                Gemini Not Configured
              </template>
            </span>

            <span class="badge bg-azure-lt text-azure">
              Default: {{ defaultAIProvider }} / {{ defaultAIModel }}
            </span>

            <span v-if="geminiStatus?.available" class="text-secondary">
              Google AI Studio connected · {{ geminiStatus.models?.length || 0 }} model{{ (geminiStatus.models?.length || 0) === 1 ? '' : 's' }} available.
            </span>
            <span v-else class="text-secondary">
              {{ geminiStatus?.error || 'Set AI_PROVIDER=gemini and AI_API_KEY in .env, then restart the Brain.' }}
            </span>
          </div>

          <div class="d-flex align-items-center gap-2">
            <button
              v-if="charactersOnLegacyMock.length > 0"
              type="button"
              class="btn btn-sm btn-outline-primary"
              :disabled="migratingAllToDefaultAI"
              @click="switchAllLegacyMockToDefault"
            >
              Switch {{ charactersOnLegacyMock.length }} mock character{{ charactersOnLegacyMock.length === 1 ? '' : 's' }} to Gemini
            </button>
            <button
              type="button"
              class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
              :disabled="refreshingAI"
              @click="handleRefreshAI"
            >
              <IconRefresh :size="14" />
              <span>Check AI</span>
            </button>
          </div>
        </div>
      </div>

      <!-- Local Neural TTS Status Strip (MLX-Audio + Kokoro Docker) -->
      <div class="card mb-3">
        <div class="card-body py-2 px-3 d-flex flex-wrap align-items-center justify-content-between gap-2">
          <div class="d-flex flex-wrap align-items-center gap-2 small">
            <span
              class="badge"
              :class="ttsStatus?.available ? 'bg-green-lt text-green' : 'bg-yellow-lt text-yellow'"
            >
              <span
                class="status-dot me-1"
                :class="ttsStatus?.available ? 'status-dot-animated bg-green' : 'bg-yellow'"
              />
              <template v-if="ttsStatus?.available">
                {{ isMLXAudio ? 'MLX-Audio Online' : 'Neural TTS Online' }}
              </template>
              <template v-else-if="ttsStatus?.managed_running">
                Starting MLX-Audio...
              </template>
              <template v-else>
                {{ isMLXAudio ? 'MLX-Audio Offline' : 'Neural TTS Offline' }}
              </template>
            </span>

            <span
              v-if="kokoroStatus"
              class="badge"
              :class="kokoroStatus.available ? 'bg-green-lt text-green' : 'bg-secondary-lt text-secondary'"
              :title="kokoroStatus.available ? `${kokoroStatus.voice_count} voices at ${kokoroStatus.base_url}` : 'Start with make up-tts'"
            >
              <span
                class="status-dot me-1"
                :class="kokoroStatus.available ? 'status-dot-animated bg-green' : 'bg-secondary'"
              />
              {{ kokoroStatus.available ? `Kokoro Docker Online (${kokoroStatus.voice_count})` : 'Kokoro Docker Offline' }}
            </span>

            <span v-if="ttsStatus?.available || kokoroStatus?.available" class="text-secondary">
              <template v-if="isMLXAudio && ttsStatus?.available">
                Apple Silicon GPU · {{ voiceSamples.length }} cloned clip{{ voiceSamples.length === 1 ? '' : 's' }} in <code>{{ ttsStatus.voices_dir || 'var/voices' }}</code>.
              </template>
              <template v-if="kokoroStatus?.available">
                Kokoro Docker ready at <code>{{ kokoroStatus.base_url }}</code>.
              </template>
              <template v-else-if="isMLXAudio">
                Optional: start Kokoro Docker with <code>make up-tts</code>.
              </template>
            </span>
            <span v-else class="text-secondary">
              <template v-if="ttsStatus?.error">
                {{ ttsStatus.error }}
              </template>
              <template v-else>
                MLX-Audio auto-starts with Brain (<code>make install-tts</code>) or start Kokoro Docker with <code>make up-tts</code>. Characters fall back to on-device TTS while offline.
              </template>
            </span>
          </div>
          <button
            type="button"
            class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
            :disabled="refreshingTTS"
            @click="handleRefreshTTS"
          >
            <IconRefresh :size="14" />
            <span>Check TTS</span>
          </button>
        </div>
        <div v-if="ttsBusyMessage" class="px-3 pb-2">
          <div class="d-flex align-items-center justify-content-between small text-info mb-1">
            <span>{{ ttsBusyMessage }}</span>
            <span v-if="ttsStatus?.active_jobs" class="font-monospace">{{ ttsStatus.active_jobs }} active</span>
          </div>
          <div class="progress progress-sm">
            <div class="progress-bar progress-bar-indeterminate bg-info" role="progressbar" aria-label="Brain TTS processing" />
          </div>
        </div>
      </div>

      <!-- Filter bar when library grows -->
      <search v-if="characters.length > 3" class="mb-3">
        <form class="row g-2 align-items-center" @submit.prevent>
          <div class="col-sm-6 col-md-4">
            <label for="library-search" class="visually-hidden">Filter characters</label>
            <input
              id="library-search"
              v-model="searchQuery"
              name="q"
              type="search"
              class="form-control"
              placeholder="Filter characters by name, persona, or voice..."
              autocorrect="off"
              autocapitalize="none"
              spellcheck="false"
            />
          </div>
          <div class="col-auto small text-secondary">
            Showing {{ filteredCharacters.length }} of {{ characters.length }} characters · One active across all devices
          </div>
        </form>
      </search>

      <!-- Character Roster Cards -->
      <div class="row row-cards mb-4">
        <div
          v-for="item in filteredCharacters"
          :key="item.id || item.slug || item.name"
          class="col-md-6 col-xl-4"
        >
          <div
            class="card h-100"
            :class="{
              'border-primary shadow-sm': isCharacterActive(item),
              'bg-primary-lt': !isCharacterActive(item) && editingId === (item.id || item.slug) && !isCreatingNew,
            }"
          >
            <div class="card-body d-flex flex-column">
              <div class="d-flex align-items-start justify-content-between gap-2 mb-2">
                <div class="min-w-0">
                  <h2 class="card-title mb-1 text-truncate">{{ item.name }}</h2>
                  <div class="text-secondary small font-monospace">{{ item.slug }}</div>
                </div>
                <span v-if="isCharacterActive(item)" class="badge bg-green-lt text-green flex-shrink-0">
                  <span class="status-dot status-dot-animated bg-green me-1" />
                  Active
                </span>
                <span v-else class="badge bg-secondary-lt text-secondary flex-shrink-0">Standby</span>
              </div>

              <p class="text-secondary small mb-3 flex-grow-1 character-persona-clamp">
                {{ item.persona || 'No persona summary yet.' }}
              </p>

              <div class="d-flex flex-wrap gap-1 mb-2">
                <span
                  class="badge text-truncate voice-badge"
                  :class="resolvedProviderFor(item) === 'gemini' ? 'bg-blue-lt text-blue' : 'bg-secondary-lt text-secondary'"
                >
                  {{ aiProviderBadgeLabel(item) }}
                </span>
                <span
                  class="badge"
                  :class="voiceEngineBadgeClass(item.voice?.engine)"
                >
                  {{ voiceEngineBadgeLabel(item.voice?.engine) }}
                </span>
                <span
                  v-if="item.voice?.engine === 'tts' && item.voice?.ref_audio"
                  class="badge bg-indigo-lt text-indigo text-truncate voice-badge"
                  :title="`Cloned from ${item.voice.ref_audio}`"
                >
                  Cloned · {{ item.voice.ref_audio }}
                </span>
                <span
                  v-else-if="(item.voice?.engine === 'tts' || item.voice?.engine === 'kokoro') && item.voice?.tts_voice"
                  class="badge bg-teal-lt text-teal text-truncate voice-badge"
                >
                  {{ item.voice.tts_voice }}
                </span>
                <span v-else class="badge bg-azure-lt text-azure">
                  {{ item.voice?.lang || 'en-US' }}
                </span>
                <span class="badge bg-purple-lt text-purple">
                  {{ Number(item.voice?.rate ?? 1).toFixed(2) }}x
                </span>
                <span v-if="fxSummaryLabel(item.voice?.fx)" class="badge bg-orange-lt text-orange text-capitalize">
                  {{ fxSummaryLabel(item.voice?.fx) }}
                </span>
                <span v-if="emotionSummaryLabel(item.emotion)" class="badge bg-pink-lt text-pink">
                  {{ emotionSummaryLabel(item.emotion) }}
                </span>
                <span class="badge bg-secondary-lt text-capitalize">
                  {{ item.default_expression || 'idle' }}
                </span>
              </div>

              <div v-if="item.prompts?.greeting" class="small text-secondary fst-italic text-truncate">
                “{{ item.prompts.greeting }}”
              </div>
            </div>

            <div class="card-footer d-flex flex-wrap align-items-center justify-content-between gap-2">
              <button
                type="button"
                class="btn btn-sm d-inline-flex align-items-center gap-1"
                :class="isCharacterActive(item) ? 'btn-success' : 'btn-primary'"
                :disabled="isCharacterActive(item) || activatingId === (item.id || item.slug)"
                @click="handleActivate(item)"
              >
                <span
                  v-if="activatingId === (item.id || item.slug)"
                  class="spinner-border spinner-border-sm"
                  role="status"
                  aria-hidden="true"
                />
                <IconCheck v-else :size="15" />
                <span>{{ isCharacterActive(item) ? 'Active' : 'Activate' }}</span>
              </button>

              <div class="d-flex align-items-center gap-1">
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
                  :disabled="previewingId === (item.id || item.slug)"
                  title="Preview this character's voice on device"
                  @click="handlePreviewCard(item)"
                >
                  <IconVolume :size="15" />
                  <span class="d-none d-sm-inline">Preview</span>
                </button>
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary btn-icon"
                  :aria-label="`Edit ${item.name}`"
                  title="Edit character"
                  @click="startEdit(item, true)"
                >
                  <IconEdit :size="15" />
                </button>
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary btn-icon"
                  :aria-label="`Duplicate ${item.name}`"
                  title="Duplicate character"
                  @click="handleDuplicate(item)"
                >
                  <IconCopy :size="15" />
                </button>
                <button
                  type="button"
                  class="btn btn-sm btn-outline-danger btn-icon"
                  :disabled="characters.length <= 1 || deleting"
                  :aria-label="`Delete ${item.name}`"
                  :title="characters.length <= 1 ? 'Cannot delete the last character' : 'Delete character'"
                  @click="openDeleteDialog(item)"
                >
                  <IconTrash :size="15" />
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Character & Voice Studio Form -->
      <section ref="editorSectionRef" aria-labelledby="studio-heading">
        <form
          ref="formRef"
          action="/admin/characters"
          method="POST"
          aria-labelledby="studio-heading"
          @submit.prevent="handleSave(false)"
          @input="dirty = true"
        >
          <div class="card">
            <div class="card-header">
              <div class="d-flex flex-wrap align-items-center gap-2">
                <h2 id="studio-heading" class="card-title mb-0">
                  <template v-if="isCreatingNew">Create New Character</template>
                  <template v-else>Editing: {{ editingCharacter?.name || form.name || 'Character' }}</template>
                </h2>
                <span
                  v-if="!isCreatingNew && editingCharacter && isCharacterActive(editingCharacter)"
                  class="badge bg-green-lt text-green"
                >
                  Active on all devices
                </span>
                <span v-if="dirty" class="badge bg-yellow-lt text-yellow">Unsaved changes</span>
              </div>
            </div>

            <div class="card-body">
              <div class="row g-4">
                <!-- Left Column: Identity & Personality -->
                <div class="col-lg-6">
                  <h3 class="subheader mb-3">Identity &amp; Personality</h3>

                  <div class="row g-3 mb-3">
                    <div class="col-sm-7">
                      <label class="form-label required" for="character-name">Character name</label>
                      <input
                        id="character-name"
                        ref="nameInputRef"
                        v-model="form.name"
                        name="name"
                        type="text"
                        class="form-control"
                        required
                        placeholder="e.g. Rocky, TARS, J.A.R.V.I.S."
                      />
                    </div>
                    <div class="col-sm-5">
                      <label class="form-label" for="character-default-expression">Default expression</label>
                      <select
                        id="character-default-expression"
                        v-model="form.default_expression"
                        name="default_expression"
                        class="form-select"
                        @change="dirty = true"
                      >
                        <option value="idle">Idle</option>
                        <option v-for="expr in emotions" :key="expr.id" :value="expr.id">
                          {{ expr.label }}
                        </option>
                      </select>
                    </div>
                  </div>

                  <div class="mb-3">
                    <label class="form-label" for="character-persona">Persona summary</label>
                    <textarea
                      id="character-persona"
                      v-model="form.persona"
                      name="persona"
                      class="form-control"
                      rows="2"
                      placeholder="Short summary of personality traits, tone, and vibe..."
                    />
                  </div>

                  <div class="mb-3">
                    <label class="form-label required" for="system-prompt">System prompt</label>
                    <textarea
                      id="system-prompt"
                      v-model="form.system_prompt"
                      name="system_prompt"
                      class="form-control"
                      rows="5"
                      required
                      placeholder="Instructions shaping how this character thinks, talks, and uses tools..."
                    />
                  </div>

                  <div class="mb-3">
                    <label class="form-label" for="greeting-prompt">Greeting line</label>
                    <input
                      id="greeting-prompt"
                      v-model="form.greeting"
                      name="greeting"
                      type="text"
                      class="form-control"
                      placeholder="Spoken on switch or voice preview..."
                    />
                  </div>

                  <div class="mb-3">
                    <label class="form-label" for="demo-prompt">Demo script</label>
                    <textarea
                      id="demo-prompt"
                      v-model="form.demo"
                      name="demo"
                      class="form-control"
                      rows="3"
                      placeholder="Spoken directly when the &quot;play demo&quot; command triggers (no AI call)..."
                    />
                    <div class="form-hint">
                      Used by the instant <code>play_demo</code> voice command without calling the LLM.
                    </div>
                  </div>

                  <div class="mb-3">
                    <label class="form-label" for="tool-style-prompt">Tool usage style</label>
                    <input
                      id="tool-style-prompt"
                      v-model="form.tool_style"
                      name="tool_style"
                      type="text"
                      class="form-control"
                      placeholder="How this character reports tool outputs..."
                    />
                  </div>

                  <div class="row g-3">
                    <div class="col-sm-4">
                      <label class="form-label" for="character-provider">AI provider</label>
                      <select
                        id="character-provider"
                        v-model="form.model_provider"
                        name="model_provider"
                        class="form-select"
                        @change="handleProviderChange"
                      >
                        <option value="gemini">
                          Gemini (Google AI Studio){{ defaultAIProvider === 'gemini' ? ' · Default' : '' }}
                        </option>
                        <option value="mock">
                          Local Mock{{ defaultAIProvider === 'mock' ? ' · Default' : '' }}
                        </option>
                      </select>
                    </div>
                    <div class="col-sm-4">
                      <label class="form-label" for="character-model">Model</label>
                      <input
                        id="character-model"
                        v-model="form.model"
                        name="model"
                        type="text"
                        list="ai-model-suggestions"
                        class="form-control"
                        :placeholder="effectiveFormProvider === 'gemini' ? 'gemini-3.5-flash-lite' : 'local-mock'"
                        autocorrect="off"
                        autocapitalize="none"
                        spellcheck="false"
                      />
                      <datalist id="ai-model-suggestions">
                        <option v-for="m in suggestedModels" :key="m.id" :value="m.id">
                          {{ m.display_name }}
                        </option>
                      </datalist>
                    </div>
                    <div class="col-sm-4">
                      <label class="form-label d-flex justify-content-between" for="character-temperature">
                        <span>Temperature</span>
                        <span class="font-monospace text-secondary">{{ Number(form.temperature).toFixed(2) }}</span>
                      </label>
                      <input
                        id="character-temperature"
                        v-model.number="form.temperature"
                        name="temperature"
                        type="range"
                        class="form-range mt-2"
                        min="0"
                        max="2"
                        step="0.05"
                      />
                    </div>
                  </div>

                  <!-- Emotion Model Behavior Card -->
                  <div class="card bg-body-tertiary border mt-4">
                    <div class="card-body py-3">
                      <div class="d-flex align-items-center justify-content-between mb-2">
                        <div class="fw-semibold small d-inline-flex align-items-center gap-1">
                          <IconMoodSmile :size="15" />
                          <span>Emotion Model Behavior</span>
                        </div>
                        <span class="badge" :class="form.emotion_enabled ? 'bg-pink-lt text-pink' : 'bg-secondary-lt text-secondary'">
                          {{ form.emotion_enabled ? `${Math.round(form.emotion_expressiveness * 100)}% expressive` : 'Static' }}
                        </span>
                      </div>

                      <div class="d-flex flex-wrap gap-1 mb-3">
                        <button
                          v-for="preset in EMOTION_PRESETS"
                          :key="preset.id"
                          type="button"
                          class="btn btn-sm btn-outline-secondary"
                          @click="applyEmotionPreset(preset)"
                        >
                          {{ preset.label }}
                        </button>
                      </div>

                      <div class="mb-2">
                        <label class="form-check form-switch mb-1">
                          <input
                            id="emotion-enabled"
                            v-model="form.emotion_enabled"
                            name="emotion_enabled"
                            class="form-check-input"
                            type="checkbox"
                            @change="dirty = true"
                          />
                          <span class="form-check-label small fw-medium">Auto-detect emotions from speech</span>
                        </label>
                      </div>

                      <template v-if="form.emotion_enabled">
                        <div class="mb-2">
                          <label class="form-label small d-flex justify-content-between mb-0" for="emotion-expressiveness">
                            <span>Expressiveness (stoic ↔ expressive)</span>
                            <span class="font-monospace text-secondary">{{ Math.round(form.emotion_expressiveness * 100) }}%</span>
                          </label>
                          <input
                            id="emotion-expressiveness"
                            v-model.number="form.emotion_expressiveness"
                            name="emotion_expressiveness"
                            type="range"
                            class="form-range"
                            min="0"
                            max="1"
                            step="0.05"
                          />
                        </div>

                        <div class="mb-2">
                          <label class="form-check form-switch mb-0">
                            <input
                              id="emotion-neutral-default"
                              v-model="form.emotion_neutral_to_default"
                              name="emotion_neutral_to_default"
                              class="form-check-input"
                              type="checkbox"
                              @change="dirty = true"
                            />
                            <span class="form-check-label small">Neutral uses default face (visual on device only)</span>
                          </label>
                        </div>

                        <div class="pt-2 border-top">
                          <div class="small text-secondary mb-2">
                            Emotion remapping (keep stoic/composed characters in character)
                          </div>
                          <div v-if="Object.keys(form.emotion_remap).length > 0" class="d-flex flex-wrap gap-1 mb-2">
                            <span
                              v-for="(toExpr, fromExpr) in form.emotion_remap"
                              :key="fromExpr"
                              class="badge bg-secondary-lt text-body d-inline-flex align-items-center gap-1"
                            >
                              <span class="text-capitalize">{{ fromExpr }} → {{ toExpr }}</span>
                              <button
                                type="button"
                                class="btn-link p-0 border-0 bg-transparent text-secondary d-inline-flex"
                                :aria-label="`Remove ${fromExpr} remap`"
                                @click="removeEmotionRemap(String(fromExpr))"
                              >
                                <IconX :size="12" />
                              </button>
                            </span>
                          </div>
                          <div class="row g-1 align-items-center">
                            <div class="col">
                              <label class="visually-hidden" for="remap-from">Detected emotion</label>
                              <select id="remap-from" v-model="newRemapFrom" name="remap_from" class="form-select form-select-sm">
                                <option v-for="expr in emotions" :key="expr.id" :value="expr.id">
                                  {{ expr.label }}
                                </option>
                              </select>
                            </div>
                            <div class="col-auto small text-secondary">→</div>
                            <div class="col">
                              <label class="visually-hidden" for="remap-to">Mapped expression</label>
                              <select id="remap-to" v-model="newRemapTo" name="remap_to" class="form-select form-select-sm">
                                <option value="idle">Idle</option>
                                <option v-for="expr in emotions" :key="expr.id" :value="expr.id">
                                  {{ expr.label }}
                                </option>
                              </select>
                            </div>
                            <div class="col-auto">
                              <button
                                type="button"
                                class="btn btn-sm btn-outline-secondary"
                                :disabled="newRemapFrom === newRemapTo"
                                @click="addEmotionRemap"
                              >
                                Add
                              </button>
                            </div>
                          </div>
                        </div>
                      </template>
                    </div>
                  </div>
                </div>

                <!-- Right Column: Voice Engine & Configurable FX Studio -->
                <div class="col-lg-6">
                  <h3 class="subheader mb-3">Voice Engine &amp; FX Studio</h3>

                  <div class="mb-3">
                    <label class="form-check form-switch">
                      <input
                        id="voice-enabled"
                        v-model="form.voice_enabled"
                        name="voice_enabled"
                        class="form-check-input"
                        type="checkbox"
                        @change="dirty = true"
                      />
                      <span class="form-check-label fw-medium">Auto-read assistant replies aloud on devices</span>
                    </label>
                  </div>

                  <!-- Voice Engine Radio Selection -->
                  <fieldset class="mb-3">
                    <legend class="form-label fs-6 mb-2">Voice synthesis engine</legend>
                    <div class="row g-2">
                      <div class="col-sm-4">
                        <label
                          class="form-selectgroup-item flex-fill d-block h-100"
                          for="engine-tts"
                        >
                          <input
                            id="engine-tts"
                            v-model="form.voice_engine"
                            type="radio"
                            name="voice_engine"
                            value="tts"
                            class="form-selectgroup-input"
                            @change="dirty = true"
                          />
                          <span class="form-selectgroup-label d-flex flex-column align-items-start p-2 text-start h-100">
                            <span class="fw-semibold">MLX-Audio</span>
                            <span class="small text-secondary">Apple Silicon cloning &amp; FX</span>
                          </span>
                        </label>
                      </div>
                      <div class="col-sm-4">
                        <label
                          class="form-selectgroup-item flex-fill d-block h-100"
                          for="engine-kokoro"
                        >
                          <input
                            id="engine-kokoro"
                            v-model="form.voice_engine"
                            type="radio"
                            name="voice_engine"
                            value="kokoro"
                            class="form-selectgroup-input"
                            @change="dirty = true"
                          />
                          <span class="form-selectgroup-label d-flex flex-column align-items-start p-2 text-start h-100">
                            <span class="fw-semibold">Kokoro (Docker)</span>
                            <span class="small text-secondary">Multi-voice blends &amp; FX</span>
                          </span>
                        </label>
                      </div>
                      <div class="col-sm-4">
                        <label
                          class="form-selectgroup-item flex-fill d-block h-100"
                          for="engine-device"
                        >
                          <input
                            id="engine-device"
                            v-model="form.voice_engine"
                            type="radio"
                            name="voice_engine"
                            value="device"
                            class="form-selectgroup-input"
                            @change="dirty = true"
                          />
                          <span class="form-selectgroup-label d-flex flex-column align-items-start p-2 text-start h-100">
                            <span class="fw-semibold">On-Device</span>
                            <span class="small text-secondary">Android &amp; browser TTS</span>
                          </span>
                        </label>
                      </div>
                    </div>
                  </fieldset>

                  <!-- Neural TTS Voice Settings (MLX-Audio & Kokoro Docker) -->
                  <template v-if="form.voice_engine === 'tts' || form.voice_engine === 'kokoro'">
                    <!-- Zero-Shot Voice Cloning (MLX-Audio only) -->
                    <div v-if="form.voice_engine === 'tts'" class="card bg-body-tertiary border mb-3">
                      <div class="card-body py-3">
                        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
                          <div class="fw-semibold small d-inline-flex align-items-center gap-1">
                            <IconMicrophone :size="15" />
                            <span>Voice Cloning (Reference Audio Clip)</span>
                          </div>
                          <div class="d-flex flex-wrap align-items-center gap-1">
                            <span
                              v-if="ttsBusyMessage"
                              class="badge bg-azure-lt text-azure"
                            >
                              <span class="status-dot status-dot-animated bg-azure me-1" />
                              Busy
                            </span>
                            <span
                              v-else-if="voiceCloneBlockedReason"
                              class="badge bg-yellow-lt text-yellow"
                            >
                              Unavailable
                            </span>
                            <span
                              v-else-if="ttsStatus?.clone_model_ready"
                              class="badge bg-green-lt text-green"
                            >
                              Model ready
                            </span>
                            <span
                              v-else
                              class="badge bg-azure-lt text-azure"
                            >
                              Downloads on first run
                            </span>
                            <span
                              class="badge"
                              :class="form.voice_ref_audio ? 'bg-indigo-lt text-indigo' : 'bg-secondary-lt text-secondary'"
                            >
                              {{ form.voice_ref_audio ? 'Zero-shot active' : 'Using preset voice' }}
                            </span>
                          </div>
                        </div>

                        <!-- Instant 1-click Reference Clip Picker (never disrupted by native select glitches or status polls) -->
                        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
                          <span class="form-label small mb-0">Reference clip (6–15s clean speech)</span>
                          <div class="d-flex align-items-center gap-1">
                            <input
                              ref="sampleFileInputRef"
                              type="file"
                              accept=".wav,.mp3,.m4a,.ogg,.flac,.webm,audio/*"
                              class="visually-hidden"
                              @change="handleSampleFileChange"
                            />
                            <button
                              type="button"
                              class="btn btn-sm btn-outline-primary d-inline-flex align-items-center gap-1"
                              :disabled="uploadingSample"
                              @click="triggerSampleUpload"
                            >
                              <span
                                v-if="uploadingSample"
                                class="spinner-border spinner-border-sm"
                                role="status"
                                aria-hidden="true"
                              />
                              <IconUpload v-else :size="14" />
                              <span>Upload clip</span>
                            </button>
                            <button
                              type="button"
                              class="btn btn-sm btn-outline-secondary btn-icon"
                              title="Reload voice clips from var/voices"
                              aria-label="Reload voice clips"
                              @click="void refreshVoiceSamples()"
                            >
                              <IconRefresh :size="14" />
                            </button>
                          </div>
                        </div>

                        <div class="list-group list-group-sm mb-2" role="radiogroup" aria-label="Reference audio clip">
                          <div
                            class="list-group-item list-group-item-action py-2 px-2 d-flex align-items-center justify-content-between gap-2 cursor-pointer"
                            :class="{ active: !form.voice_ref_audio }"
                            role="radio"
                            :aria-checked="!form.voice_ref_audio"
                            tabindex="0"
                            @click="selectVoiceSample('')"
                            @keydown.enter.prevent="selectVoiceSample('')"
                            @keydown.space.prevent="selectVoiceSample('')"
                          >
                            <div class="d-flex align-items-center gap-2 min-w-0">
                              <input
                                type="radio"
                                name="ref_audio_choice"
                                class="form-check-input m-0 flex-shrink-0"
                                :checked="!form.voice_ref_audio"
                                tabindex="-1"
                                @change="selectVoiceSample('')"
                              />
                              <span class="small text-truncate">None — use preset neural voice below</span>
                            </div>
                          </div>

                          <div
                            v-for="sample in voiceSamples"
                            :key="sample.name"
                            class="list-group-item list-group-item-action py-2 px-2 d-flex align-items-center justify-content-between gap-2 cursor-pointer"
                            :class="{ active: form.voice_ref_audio === sample.name }"
                            role="radio"
                            :aria-checked="form.voice_ref_audio === sample.name"
                            tabindex="0"
                            @click="selectVoiceSample(sample.name)"
                            @keydown.enter.prevent="selectVoiceSample(sample.name)"
                            @keydown.space.prevent="selectVoiceSample(sample.name)"
                          >
                            <div class="d-flex align-items-center gap-2 min-w-0">
                              <input
                                type="radio"
                                name="ref_audio_choice"
                                class="form-check-input m-0 flex-shrink-0"
                                :checked="form.voice_ref_audio === sample.name"
                                tabindex="-1"
                                @change="selectVoiceSample(sample.name)"
                              />
                              <span class="small fw-medium text-truncate">{{ sample.name }}</span>
                              <span
                                class="small flex-shrink-0"
                                :class="form.voice_ref_audio === sample.name ? 'opacity-75' : 'text-secondary'"
                              >
                                ({{ formatBytes(sample.size_bytes) }})
                              </span>
                            </div>
                            <div class="d-flex align-items-center gap-1 flex-shrink-0" @click.stop>
                              <button
                                type="button"
                                class="btn btn-sm btn-icon"
                                :class="form.voice_ref_audio === sample.name ? 'btn-light' : 'btn-outline-secondary'"
                                :title="`Play ${sample.name}`"
                                :aria-label="`Play ${sample.name}`"
                                @click="playVoiceSampleItem(sample)"
                              >
                                <IconPlayerPlay :size="14" />
                              </button>
                              <button
                                type="button"
                                class="btn btn-sm btn-icon"
                                :class="form.voice_ref_audio === sample.name ? 'btn-light text-danger' : 'btn-outline-danger'"
                                :disabled="deletingSample"
                                :title="`Delete ${sample.name} from var/voices`"
                                :aria-label="`Delete ${sample.name}`"
                                @click="removeVoiceSampleItem(sample.name)"
                              >
                                <IconTrash :size="14" />
                              </button>
                            </div>
                          </div>

                          <div
                            v-if="form.voice_ref_audio && !voiceSamples.some((s) => s.name === form.voice_ref_audio)"
                            class="list-group-item py-2 px-2 d-flex align-items-center justify-content-between gap-2 list-group-item-warning"
                          >
                            <span class="small fw-medium text-truncate">
                              {{ form.voice_ref_audio }} (missing in var/voices)
                            </span>
                            <button
                              type="button"
                              class="btn btn-sm btn-outline-secondary"
                              @click="selectVoiceSample('')"
                            >
                              Clear
                            </button>
                          </div>
                        </div>

                        <div v-if="form.voice_ref_audio" class="mb-2">
                          <label class="form-label small mb-1" for="tts-ref-text">
                            Reference clip transcript <span class="text-secondary">(optional)</span>
                          </label>
                          <textarea
                            id="tts-ref-text"
                            v-model="form.voice_ref_text"
                            name="ref_text"
                            rows="2"
                            class="form-control form-control-sm"
                            placeholder="Exact words spoken in the reference clip (optional for Chatterbox-Turbo)"
                            @input="dirty = true"
                          />
                        </div>

                        <!-- Live Brain Process / Readiness Bar (placed below selector so layout never shifts while picking) -->
                        <div v-if="ttsBusyMessage" class="mb-2 p-2 rounded border bg-azure-lt">
                          <div class="small fw-medium text-azure mb-1" role="status">
                            {{ ttsBusyMessage }}
                          </div>
                          <div class="progress progress-sm">
                            <div class="progress-bar progress-bar-indeterminate bg-azure" role="progressbar" aria-label="Voice cloning activity" />
                          </div>
                        </div>
                        <div v-else-if="voiceCloneBlockedReason" class="small text-warning mb-2 p-2 rounded border bg-yellow-lt" role="status">
                          {{ voiceCloneBlockedReason }}
                        </div>
                        <div v-if="ttsStatus?.last_clone_error" class="small text-danger mb-2 p-2 rounded border bg-red-lt" role="status">
                          Last voice cloning error: {{ ttsStatus.last_clone_error }}
                        </div>

                        <div v-if="sampleError" class="small text-danger mb-1" role="status">
                          {{ sampleError }}
                        </div>
                        <div class="small text-secondary">
                          Drop clean 6–15s WAV/MP3 clips into <code>{{ ttsStatus?.voices_dir || 'var/voices' }}</code> or upload above to clone a character voice locally on Apple Silicon (<code>{{ ttsStatus?.clone_model || 'mlx-community/chatterbox-turbo-fp16' }}</code>).
                        </div>
                      </div>
                    </div>

                    <div class="mb-3">
                      <div class="form-label mb-2">
                        Quick preset neural voices
                        <span v-if="form.voice_engine === 'tts' && form.voice_ref_audio" class="small text-secondary fw-normal">(fallback when no clip is set)</span>
                      </div>
                      <div class="d-flex flex-wrap gap-1">
                        <button
                          v-for="preset in NEURAL_QUICK_VOICES"
                          :key="preset.id"
                          type="button"
                          class="btn btn-sm"
                          :class="form.voice_tts_voice === preset.id ? 'btn-primary' : 'btn-outline-secondary'"
                          @click="applyQuickNeuralVoice(preset.id)"
                        >
                          {{ preset.label }}
                        </button>
                      </div>
                    </div>

                    <div class="row g-3 mb-3">
                      <div class="col-sm-7">
                        <label class="form-label" for="tts-voice-id">Kokoro voice / blend</label>
                        <input
                          id="tts-voice-id"
                          v-model="form.voice_tts_voice"
                          name="tts_voice"
                          type="text"
                          list="kokoro-voices-list"
                          class="form-control font-monospace"
                          autocorrect="off"
                          autocapitalize="none"
                          spellcheck="false"
                          placeholder="e.g. bm_george(2)+bm_daniel(1)"
                        />
                        <datalist id="kokoro-voices-list">
                          <option v-for="v in neuralVoices" :key="v.id" :value="v.id">
                            {{ v.label }}{{ v.style ? ` — ${v.style}` : '' }}
                          </option>
                        </datalist>
                        <div class="form-hint">
                          Pick a voice or blend with <code>+</code>, e.g. <code>am_onyx(2)+am_adam(1)</code>.
                        </div>
                      </div>
                      <div class="col-sm-5">
                        <label class="form-label d-flex justify-content-between" for="voice-rate">
                          <span>Speed</span>
                          <span class="font-monospace text-secondary">{{ Number(form.voice_rate).toFixed(2) }}x</span>
                        </label>
                        <input
                          id="voice-rate"
                          v-model.number="form.voice_rate"
                          name="voice_rate"
                          type="range"
                          class="form-range mt-2"
                          min="0.5"
                          max="2"
                          step="0.02"
                        />
                      </div>
                    </div>

                    <details class="mb-3 border rounded p-2">
                      <summary class="small fw-medium text-secondary cursor-pointer">
                        On-device fallback voice (used if local Neural TTS is offline)
                      </summary>
                      <div class="row g-2 mt-2">
                        <div class="col-sm-4">
                          <label class="form-label small" for="fallback-lang">Language</label>
                          <input
                            id="fallback-lang"
                            v-model="form.voice_lang"
                            name="voice_lang"
                            type="text"
                            list="voice-lang-list"
                            class="form-control form-control-sm"
                            autocorrect="off"
                            autocapitalize="none"
                            spellcheck="false"
                          />
                        </div>
                        <div class="col-sm-4">
                          <label class="form-label small" for="fallback-pitch">
                            Pitch ({{ Number(form.voice_pitch).toFixed(2) }})
                          </label>
                          <input
                            id="fallback-pitch"
                            v-model.number="form.voice_pitch"
                            name="voice_pitch"
                            type="range"
                            class="form-range mt-1"
                            min="0.5"
                            max="2"
                            step="0.02"
                          />
                        </div>
                        <div class="col-sm-4">
                          <label class="form-label small" for="fallback-voice">Device voice</label>
                          <input
                            id="fallback-voice"
                            v-model="form.voice_name"
                            name="voice_name"
                            type="text"
                            list="installed-voices-list"
                            class="form-control form-control-sm"
                            placeholder="Auto"
                            autocorrect="off"
                            autocapitalize="none"
                            spellcheck="false"
                          />
                        </div>
                      </div>
                    </details>
                  </template>

                  <!-- On-Device Simple TTS Settings -->
                  <template v-else>
                    <div class="row g-3 mb-3">
                      <div class="col-sm-6">
                        <label class="form-label d-flex justify-content-between" for="voice-rate">
                          <span>Speech rate</span>
                          <span class="font-monospace text-secondary">{{ Number(form.voice_rate).toFixed(2) }}x</span>
                        </label>
                        <input
                          id="voice-rate"
                          v-model.number="form.voice_rate"
                          name="voice_rate"
                          type="range"
                          class="form-range"
                          min="0.5"
                          max="2"
                          step="0.02"
                        />
                      </div>

                      <div class="col-sm-6">
                        <label class="form-label d-flex justify-content-between" for="voice-pitch">
                          <span>Voice pitch</span>
                          <span class="font-monospace text-secondary">{{ Number(form.voice_pitch).toFixed(2) }}</span>
                        </label>
                        <input
                          id="voice-pitch"
                          v-model.number="form.voice_pitch"
                          name="voice_pitch"
                          type="range"
                          class="form-range"
                          min="0.5"
                          max="2"
                          step="0.02"
                        />
                      </div>
                    </div>

                    <div class="row g-3 mb-3">
                      <div class="col-sm-5">
                        <label class="form-label" for="voice-lang">Language (BCP-47)</label>
                        <input
                          id="voice-lang"
                          v-model="form.voice_lang"
                          name="voice_lang"
                          type="text"
                          list="voice-lang-list"
                          class="form-control"
                          autocorrect="off"
                          autocapitalize="none"
                          spellcheck="false"
                          placeholder="en-US"
                        />
                      </div>
                      <div class="col-sm-7">
                        <label class="form-label" for="voice-name">Installed device voice</label>
                        <input
                          id="voice-name"
                          v-model="form.voice_name"
                          name="voice_name"
                          type="text"
                          list="installed-voices-list"
                          class="form-control"
                          autocorrect="off"
                          autocapitalize="none"
                          spellcheck="false"
                          placeholder="Leave blank for automatic default"
                        />
                      </div>
                    </div>
                  </template>

                  <datalist id="voice-lang-list">
                    <option v-for="lang in allLanguageSuggestions" :key="lang" :value="lang" />
                  </datalist>
                  <datalist id="installed-voices-list">
                    <option v-for="opt in combinedDeviceVoiceOptions" :key="opt.value" :value="opt.value">
                      {{ opt.label }}
                    </option>
                  </datalist>

                  <!-- Configurable Audio FX Profile -->
                  <div class="card bg-body-tertiary border mb-3">
                    <div class="card-body py-3">
                      <div class="d-flex align-items-center justify-content-between mb-2">
                        <div class="fw-semibold small d-inline-flex align-items-center gap-1">
                          <IconSparkles :size="15" />
                          <span>Audio FX Profile</span>
                        </div>
                        <span class="badge bg-secondary-lt text-capitalize">{{ form.fx_preset }}</span>
                      </div>

                      <div class="d-flex flex-wrap gap-1 mb-3">
                        <button
                          v-for="preset in fxPresets"
                          :key="preset.id"
                          type="button"
                          class="btn btn-sm"
                          :class="form.fx_preset === preset.id ? 'btn-primary' : 'btn-outline-secondary'"
                          :title="preset.description"
                          @click="applyFXPreset(preset)"
                        >
                          {{ preset.id === 'none' ? 'Clean' : preset.label.split(' (')[0] }}
                        </button>
                      </div>

                      <div class="row g-2 align-items-center mb-2">
                        <div class="col-sm-6">
                          <label class="form-check form-switch mb-0">
                            <input
                              id="fx-musical-chords"
                              v-model="form.fx_musical_chords"
                              name="fx_musical_chords"
                              class="form-check-input"
                              type="checkbox"
                              @change="markFXCustom"
                            />
                            <span class="form-check-label small fw-medium d-inline-flex align-items-center gap-1">
                              <IconMusic :size="14" />
                              <span>Musical chords (Rocky)</span>
                            </span>
                          </label>
                        </div>
                        <div v-if="form.fx_musical_chords" class="col-sm-6">
                          <label class="form-label small d-flex justify-content-between mb-0" for="fx-chord-vol">
                            <span>Chord level</span>
                            <span class="font-monospace text-secondary">{{ Math.round(form.fx_chord_volume * 100) }}%</span>
                          </label>
                          <input
                            id="fx-chord-vol"
                            v-model.number="form.fx_chord_volume"
                            name="fx_chord_volume"
                            type="range"
                            class="form-range"
                            min="0.05"
                            max="1"
                            step="0.05"
                            @input="markFXCustom"
                          />
                        </div>
                      </div>

                      <div class="row g-2">
                        <div class="col-sm-6">
                          <label class="form-label small d-flex justify-content-between mb-0" for="fx-metallic">
                            <span>Metallic resonance</span>
                            <span class="font-monospace text-secondary">{{ Math.round(form.fx_metallic * 100) }}%</span>
                          </label>
                          <input
                            id="fx-metallic"
                            v-model.number="form.fx_metallic"
                            name="fx_metallic"
                            type="range"
                            class="form-range"
                            min="0"
                            max="1"
                            step="0.02"
                            @input="markFXCustom"
                          />
                        </div>
                        <div class="col-sm-6">
                          <label class="form-label small d-flex justify-content-between mb-0" for="fx-radio">
                            <span>Tactical radio EQ</span>
                            <span class="font-monospace text-secondary">{{ Math.round(form.fx_radio_filter * 100) }}%</span>
                          </label>
                          <input
                            id="fx-radio"
                            v-model.number="form.fx_radio_filter"
                            name="fx_radio_filter"
                            type="range"
                            class="form-range"
                            min="0"
                            max="1"
                            step="0.02"
                            @input="markFXCustom"
                          />
                        </div>
                        <div class="col-sm-6">
                          <label class="form-label small d-flex justify-content-between mb-0" for="fx-reverb">
                            <span>Holo / room reverb</span>
                            <span class="font-monospace text-secondary">{{ Math.round(form.fx_reverb * 100) }}%</span>
                          </label>
                          <input
                            id="fx-reverb"
                            v-model.number="form.fx_reverb"
                            name="fx_reverb"
                            type="range"
                            class="form-range"
                            min="0"
                            max="1"
                            step="0.02"
                            @input="markFXCustom"
                          />
                        </div>
                        <div class="col-sm-6">
                          <label class="form-label small d-flex justify-content-between mb-0" for="fx-pitch-shift">
                            <span>FX pitch shift</span>
                            <span class="font-monospace text-secondary">{{ Number(form.fx_pitch_shift).toFixed(2) }}x</span>
                          </label>
                          <input
                            id="fx-pitch-shift"
                            v-model.number="form.fx_pitch_shift"
                            name="fx_pitch_shift"
                            type="range"
                            class="form-range"
                            min="0.7"
                            max="1.4"
                            step="0.02"
                            @input="markFXCustom"
                          />
                        </div>
                      </div>
                    </div>
                  </div>

                  <!-- Live Voice Audition Box -->
                  <div class="card bg-body-tertiary border">
                    <div class="card-body py-3">
                      <label class="form-label small fw-semibold mb-2" for="audition-text">
                        Audition unsaved voice &amp; FX
                      </label>
                      <input
                        id="audition-text"
                        v-model="auditionText"
                        name="audition_text"
                        type="text"
                        class="form-control form-control-sm mb-2"
                        placeholder="Type a line to audition voice & FX..."
                        @input.stop
                      />
                      <div v-if="previewingLocal || auditingDevice" class="small text-info mb-2" role="status">
                        Synthesizing audio...
                        <template v-if="form.voice_engine === 'tts' && form.voice_ref_audio">
                          First-time voice cloning downloads the model weights once (~1.5 GB), then runs locally in seconds.
                        </template>
                      </div>
                      <div v-if="previewError" class="small text-warning mb-2" role="status">
                        {{ previewError }}
                      </div>
                      <div class="d-flex flex-wrap gap-2">
                        <button
                          type="button"
                          class="btn btn-sm btn-outline-primary d-inline-flex align-items-center gap-1"
                          :disabled="auditingDevice"
                          @click="testVoiceOnDevice"
                        >
                          <span
                            v-if="auditingDevice"
                            class="spinner-border spinner-border-sm"
                            role="status"
                            aria-hidden="true"
                          />
                          <IconVolume v-else :size="15" />
                          <span>Test on {{ resolveTargetName(selectedTargetDeviceId) }}</span>
                        </button>
                        <button
                          type="button"
                          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
                          :disabled="previewingLocal"
                          @click="previewVoiceInBrowser"
                        >
                          <span
                            v-if="previewingLocal"
                            class="spinner-border spinner-border-sm"
                            role="status"
                            aria-hidden="true"
                          />
                          <IconPlayerPlay v-else :size="15" />
                          <span>{{ canPreviewNeural ? 'Preview neural audio' : 'Preview in browser' }}</span>
                        </button>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <div class="card-footer d-flex flex-wrap justify-content-between gap-2">
              <button
                type="button"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-1"
                :disabled="!dirty && !isCreatingNew"
                @click="revertEditor"
              >
                <IconRotate :size="16" />
                <span>{{ isCreatingNew ? 'Cancel' : 'Revert' }}</span>
              </button>

              <div class="d-flex flex-wrap gap-2">
                <button
                  v-if="isCreatingNew || (editingCharacter && !isCharacterActive(editingCharacter))"
                  type="button"
                  class="btn btn-outline-primary d-inline-flex align-items-center gap-1"
                  :disabled="saving"
                  @click="handleSave(true)"
                >
                  <IconCheck :size="16" />
                  <span>Save &amp; Activate</span>
                </button>
                <button
                  type="submit"
                  class="btn btn-primary d-inline-flex align-items-center gap-1"
                  :disabled="saving"
                >
                  <span v-if="saving" class="spinner-border spinner-border-sm" role="status" aria-hidden="true" />
                  <IconCheck v-else :size="16" />
                  <span>{{ isCreatingNew ? 'Create character' : 'Save changes' }}</span>
                </button>
              </div>
            </div>
          </div>
        </form>
      </section>
    </div>
  </div>

  <!-- Native <dialog> delete confirmation modal -->
  <dialog
    ref="deleteDialogRef"
    class="confirm-dialog"
    aria-labelledby="delete-character-title"
    @close="handleDeleteDialogClose"
  >
    <div class="card mb-0 border-0">
      <div class="card-header">
        <h1 id="delete-character-title" class="h3 card-title mb-0">Delete character?</h1>
      </div>
      <div class="card-body">
        <p class="mb-0">
          Are you sure you want to delete <strong>{{ pendingDelete?.name }}</strong> from the character library?
          <template v-if="pendingDelete && isCharacterActive(pendingDelete)">
            Another character will automatically become active on connected devices.
          </template>
        </p>
      </div>
      <form method="dialog" class="card-footer d-flex justify-content-end gap-2">
        <button type="submit" value="cancel" class="btn btn-outline-secondary" autofocus>
          Cancel
        </button>
        <button type="submit" value="delete" class="btn btn-danger">
          Delete
        </button>
      </form>
    </div>
  </dialog>
</template>

<style scoped>
.character-persona-clamp {
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.voice-badge {
  max-width: 12rem;
}

.cursor-pointer {
  cursor: pointer;
}
</style>
