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
  busy?: boolean
  activity?: string
  active_jobs?: number
  provider: string
  base_url: string
  model: string
  clone_model?: string
  clone_model_ready?: boolean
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
  last_clone_error?: string
}

export interface AIModelInfo {
  id: string
  display_name: string
  description?: string
  provider: string
}

export interface AIProviderStatus {
  name: string
  configured: boolean
  available: boolean
  model?: string
  base_url?: string
  models?: AIModelInfo[]
  error?: string
}

export interface AIStatus {
  default_provider: string
  default_model: string
  providers: Record<string, AIProviderStatus>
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
  character_id?: string
  character_name?: string
  speaker_id?: string
  speaker_name?: string
  speaker_confidence?: number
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

export interface HouseholdVoiceSample {
  id: string
  filename: string
  url: string
  duration_sec: number
  engine?: string
  created_at: string
}

export interface HouseholdMember {
  id: string
  slug?: string
  name: string
  role: string
  pronunciation?: string
  tts_phonetic?: string
  tts_forms?: Record<string, string>
  stt_aliases?: string[]
  movie_notes?: string
  enrolled: boolean
  sample_count: number
  samples?: HouseholdVoiceSample[]
}

export interface ActiveSpeaker {
  member_id?: string
  name: string
  confidence?: number
  engine?: string
  detected_at: string
}

export interface SpeakerEngineStatus {
  enabled: boolean
  available: boolean
  engine: string
  model?: string
  error?: string
}

export interface HouseholdOverview {
  members: HouseholdMember[]
  active_speaker?: ActiveSpeaker
  voice_id_ready: boolean
  speaker_engine: SpeakerEngineStatus
}

export interface SpeakerMatchResult {
  matched: boolean
  member_id?: string
  name?: string
  confidence: number
  margin?: number
  engine: string
  latency_ms?: number
  scores?: Record<string, number>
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
  initial_id?: number
  latest_id: number
  stop_seq: number
  utterances: SpeechUtterance[]
}

export interface Snapshot {
  started_at: string
  character: CharacterConfig
  characters: CharacterConfig[]
  household?: HouseholdMember[]
  active_speaker?: ActiveSpeaker
  voice_id_ready?: boolean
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

export interface ToolParameter {
  name: string
  type: 'string' | 'number' | 'boolean' | string
  description?: string
  required: boolean
  default_value?: string
}

export interface ToolHeader {
  name: string
  value: string
}

export interface ToolConfig {
  id: string
  name: string
  display_name: string
  description: string
  category: string
  kind: 'builtin' | 'http' | 'command' | string
  is_builtin: boolean
  is_enabled: boolean
  http_method?: string
  http_url?: string
  http_body_template?: string
  command_template?: string
  timeout_seconds: number
  parameters?: ToolParameter[]
  headers?: ToolHeader[]
  call_count: number
  last_called_at?: string
  last_error?: string
  updated_at?: string
}

export interface ToolTestResult {
  tool_name: string
  success: boolean
  output?: string
  error?: string
  latency_ms: number
}

export interface CommandPhrase {
  phrase: string
  match_mode: 'exact' | 'prefix' | 'contains' | string
}

export interface CommandConfig {
  id: string
  name: string
  display_name: string
  description: string
  action_type:
    | 'stop_conversation'
    | 'play_demo'
    | 'switch_character'
    | 'speak'
    | 'set_expression'
    | 'run_tool'
    | string
  is_builtin: boolean
  is_enabled: boolean
  reply_template?: string
  target_expression?: string
  target_tool_name?: string
  phrases: CommandPhrase[]
  match_count: number
  last_matched_at?: string
  updated_at?: string
}

export interface CommandMatchResult {
  matched: boolean
  normalized_input: string
  command?: CommandConfig
  matched_phrase?: string
  match_mode?: string
  argument?: string
}

export interface ApiEnvelope<T> {
  status: string
  data: T
  message?: string
}
