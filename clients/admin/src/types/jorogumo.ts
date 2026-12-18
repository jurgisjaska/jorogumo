export interface DeviceVoice {
  name: string
  lang: string
  local?: boolean
  default?: boolean
}

export interface VoiceFXConfig {
  preset?: string
  musical_chords?: boolean
  chord_volume?: number
  metallic?: number
  radio_filter?: number
  reverb?: number
  pitch_shift?: number
}

export interface VoiceConfig {
  enabled: boolean
  engine?: 'tts' | 'kokoro' | 'device' | string
  tts_voice?: string
  ref_audio?: string
  ref_text?: string
  rate: number
  pitch: number
  lang: string
  voice?: string
  fx?: VoiceFXConfig
}

export interface VoiceSampleInfo {
  name: string
  size_bytes: number
  url: string
  updated_at: string
}

export interface TTSVoiceInfo {
  id: string
  label: string
  lang: string
  gender?: string
  style?: string
}

export interface FXPresetInfo {
  id: string
  label: string
  description: string
  profile: VoiceFXConfig
}

export interface TTSBackendStatus {
  available: boolean
  base_url: string
  model: string
  voice_count: number
  voices: TTSVoiceInfo[]
  error?: string
}

export interface TTSStatus {
  enabled: boolean
  available: boolean
  provider: string
  base_url: string
  model: string
  clone_model?: string
  voices_dir?: string
  supports_cloning?: boolean
  managed?: boolean
  managed_running?: boolean
  voice_count: number
  voices: TTSVoiceInfo[]
  voice_samples?: VoiceSampleInfo[]
  kokoro?: TTSBackendStatus
  fx_presets: FXPresetInfo[]
  error?: string
}

export interface EmotionConfig {
  enabled: boolean
  expressiveness: number
  neutral_to_default: boolean
  modulate_voice: boolean
  remap?: Record<string, string>
}

export interface CharacterConfig {
  id?: string
  slug?: string
  name: string
  persona: string
  system_prompt: string
  model_provider?: string
  model: string
  temperature: number
  default_expression?: string
  expression: string
  speaking?: boolean
  voice?: VoiceConfig
  emotion?: EmotionConfig
  prompts: Record<string, string>
  is_active?: boolean
  updated_at?: string
}

export interface DeviceHeartbeat {
  id: string
  name: string
  type: string
  status: string
  expression: string
  capabilities?: string[]
  voices?: DeviceVoice[]
  last_seen_at: string
}

export interface InteractionLog {
  timestamp: string
  device_id?: string
  user_input: string
  response: string
  expression: string
  tools_used?: string[]
  prompt_chars?: number
  provider?: string
  model?: string
  latency_ms: number
}

export interface SpeechSegment {
  text: string
  expression: string
  audio_url?: string
}

export interface SpeechUtterance {
  id: number
  text: string
  expression: string
  audio_url?: string
  segments?: SpeechSegment[]
  voice?: VoiceConfig
  source?: string
  device_id?: string
  target_device_id?: string
  heard?: string
  prompt_chars?: number
  provider?: string
  model?: string
  latency_ms?: number
  interrupt: boolean
  created_at: string
}

export interface SpeechState {
  latest_id: number
  stop_seq: number
  utterances: SpeechUtterance[]
}

export interface Snapshot {
  started_at: string
  character: CharacterConfig
  characters: CharacterConfig[]
  devices: DeviceHeartbeat[]
  interactions: InteractionLog[]
  speech: SpeechState
}

export interface ExpressionInfo {
  id: string
  label: string
  category: 'emotion' | 'state' | string
}

export interface ExpressionsCatalog {
  emotions: ExpressionInfo[]
  states: ExpressionInfo[]
  all: ExpressionInfo[]
}

export interface ChatResponse {
  character: string
  reply: string
  expression: string
  tools_used?: string[]
  provider: string
  model: string
  latency_ms: number
}

export interface ApiEnvelope<T> {
  status: string
  data: T
  message?: string
}
