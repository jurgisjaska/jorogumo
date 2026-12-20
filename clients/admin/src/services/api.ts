import type {
  AIStatus,
  ApiEnvelope,
  CharacterConfig,
  ChatResponse,
  CommandConfig,
  CommandMatchResult,
  EmotionConfig,
  ExpressionsCatalog,
  HouseholdMember,
  HouseholdOverview,
  HouseholdVoiceSample,
  Snapshot,
  SpeakerMatchResult,
  SpeechUtterance,
  ToolConfig,
  ToolTestResult,
  TTSStatus,
  VoiceConfig,
  VoiceSampleInfo,
} from '../types/jorogumo'

const API_BASE = (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/+$/, '')

export function apiUrl(path: string): string {
  return `${API_BASE}${path}`
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(apiUrl(path), {
    ...init,
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers ?? {}),
    },
  })

  const payload = (await response.json().catch(() => null)) as ApiEnvelope<T> | null
  if (!response.ok) {
    throw new Error(payload?.message || `Request failed (${response.status})`)
  }
  if (!payload || payload.data === undefined) {
    throw new Error('Unexpected empty API response')
  }
  return payload.data
}

export function fetchSnapshot(): Promise<Snapshot> {
  return request<Snapshot>('/admin/snapshot')
}

export function fetchExpressions(): Promise<ExpressionsCatalog> {
  return request<ExpressionsCatalog>('/admin/expressions')
}

export function fetchAIStatus(): Promise<AIStatus> {
  return request<AIStatus>('/admin/ai/status')
}

export function fetchTTSStatus(): Promise<TTSStatus> {
  return request<TTSStatus>('/admin/tts/status')
}

export function fetchVoiceSamples(): Promise<VoiceSampleInfo[]> {
  return request<VoiceSampleInfo[]>('/admin/tts/samples')
}

export async function uploadVoiceSample(file: File, name?: string): Promise<VoiceSampleInfo> {
  const formData = new FormData()
  formData.append('file', file)
  if (name && name.trim()) {
    formData.append('name', name.trim())
  }
  const response = await fetch(apiUrl('/admin/tts/samples'), {
    method: 'POST',
    headers: { Accept: 'application/json' },
    body: formData,
  })
  const payload = (await response.json().catch(() => null)) as ApiEnvelope<VoiceSampleInfo> | null
  if (!response.ok) {
    throw new Error(payload?.message || `Upload failed (${response.status})`)
  }
  if (!payload || !payload.data) {
    throw new Error('Unexpected empty API response')
  }
  return payload.data
}

export function deleteVoiceSample(name: string): Promise<{ deleted: string }> {
  return request<{ deleted: string }>(`/admin/tts/samples/${encodeURIComponent(name)}`, {
    method: 'DELETE',
  })
}

export async function previewTTSAudio(payload: {
  text: string
  voice: VoiceConfig
  emotion?: EmotionConfig
  default_expression?: string
}): Promise<Blob> {
  const response = await fetch(apiUrl('/admin/tts/preview'), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'audio/wav, audio/*, application/json',
    },
    body: JSON.stringify(payload),
  })
  if (!response.ok) {
    const errPayload = (await response.json().catch(() => null)) as ApiEnvelope<unknown> | null
    throw new Error(errPayload?.message || `TTS preview failed (${response.status})`)
  }
  return response.blob()
}

export function updateConfig(config: Partial<CharacterConfig>): Promise<CharacterConfig> {
  return request<CharacterConfig>('/admin/config', {
    method: 'POST',
    body: JSON.stringify(config),
  })
}

export function fetchCharacters(): Promise<CharacterConfig[]> {
  return request<CharacterConfig[]>('/admin/characters')
}

export function createCharacter(character: Partial<CharacterConfig>): Promise<CharacterConfig> {
  return request<CharacterConfig>('/admin/characters', {
    method: 'POST',
    body: JSON.stringify(character),
  })
}

export function updateCharacter(id: string, character: Partial<CharacterConfig>): Promise<CharacterConfig> {
  return request<CharacterConfig>(`/admin/characters/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(character),
  })
}

export function deleteCharacter(id: string): Promise<CharacterConfig> {
  return request<CharacterConfig>(`/admin/characters/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export function activateCharacter(
  id: string,
  payload?: { greet?: boolean; target_device_id?: string },
): Promise<CharacterConfig> {
  return request<CharacterConfig>(`/admin/characters/${encodeURIComponent(id)}/activate`, {
    method: 'POST',
    body: JSON.stringify(payload ?? {}),
  })
}

export function duplicateCharacter(id: string): Promise<CharacterConfig> {
  return request<CharacterConfig>(`/admin/characters/${encodeURIComponent(id)}/duplicate`, {
    method: 'POST',
  })
}

export function previewCharacter(
  id: string,
  payload?: { text?: string; target_device_id?: string },
): Promise<SpeechUtterance> {
  return request<SpeechUtterance>(`/admin/characters/${encodeURIComponent(id)}/preview`, {
    method: 'POST',
    body: JSON.stringify(payload ?? {}),
  })
}

export function sendSpeak(payload: {
  text: string
  expression?: string
  target_device_id?: string
  interrupt?: boolean
  voice?: VoiceConfig
}): Promise<SpeechUtterance> {
  return request<SpeechUtterance>('/admin/speak', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export function stopSpeech(): Promise<{ stop_seq: number }> {
  return request<{ stop_seq: number }>('/admin/speak/stop', {
    method: 'POST',
  })
}

export function sendChat(payload: {
  device_id?: string
  target_device_id?: string
  message: string
}): Promise<ChatResponse> {
  return request<ChatResponse>('/admin/chat', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export function endConversation(deviceId?: string): Promise<{ ended: boolean }> {
  return request<{ ended: boolean }>('/admin/conversation/end', {
    method: 'POST',
    body: JSON.stringify({
      device_id: deviceId || 'admin-dashboard',
      message: 'end conversation',
    }),
  })
}

export function setExpression(expression: string, speaking?: boolean): Promise<CharacterConfig> {
  return request<CharacterConfig>('/admin/expression', {
    method: 'POST',
    body: JSON.stringify(speaking === undefined ? { expression } : { expression, speaking }),
  })
}

export function fetchTools(): Promise<ToolConfig[]> {
  return request<ToolConfig[]>('/admin/tools')
}

export function createTool(tool: Partial<ToolConfig>): Promise<ToolConfig> {
  return request<ToolConfig>('/admin/tools', {
    method: 'POST',
    body: JSON.stringify(tool),
  })
}

export function updateTool(id: string, tool: Partial<ToolConfig>): Promise<ToolConfig> {
  return request<ToolConfig>(`/admin/tools/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(tool),
  })
}

export function toggleTool(id: string, isEnabled: boolean): Promise<ToolConfig> {
  return request<ToolConfig>(`/admin/tools/${encodeURIComponent(id)}/toggle`, {
    method: 'POST',
    body: JSON.stringify({ is_enabled: isEnabled }),
  })
}

export function deleteTool(id: string): Promise<{ deleted: string }> {
  return request<{ deleted: string }>(`/admin/tools/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export function testTool(id: string, args: Record<string, unknown>): Promise<ToolTestResult> {
  return request<ToolTestResult>(`/admin/tools/${encodeURIComponent(id)}/test`, {
    method: 'POST',
    body: JSON.stringify({ arguments: args }),
  })
}

export function fetchCommands(): Promise<CommandConfig[]> {
  return request<CommandConfig[]>('/admin/commands')
}

export function createCommand(command: Partial<CommandConfig>): Promise<CommandConfig> {
  return request<CommandConfig>('/admin/commands', {
    method: 'POST',
    body: JSON.stringify(command),
  })
}

export function updateCommand(id: string, command: Partial<CommandConfig>): Promise<CommandConfig> {
  return request<CommandConfig>(`/admin/commands/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(command),
  })
}

export function toggleCommand(id: string, isEnabled: boolean): Promise<CommandConfig> {
  return request<CommandConfig>(`/admin/commands/${encodeURIComponent(id)}/toggle`, {
    method: 'POST',
    body: JSON.stringify({ is_enabled: isEnabled }),
  })
}

export function deleteCommand(id: string): Promise<{ deleted: string }> {
  return request<{ deleted: string }>(`/admin/commands/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export function testCommandMatch(input: string): Promise<CommandMatchResult> {
  return request<CommandMatchResult>('/admin/commands/test-match', {
    method: 'POST',
    body: JSON.stringify({ input }),
  })
}

export function fetchHousehold(): Promise<HouseholdOverview> {
  return request<HouseholdOverview>('/admin/household')
}

export function createHouseholdMember(payload: {
  name: string
  role?: string
  pronunciation?: string
  tts_phonetic?: string
  tts_forms?: Record<string, string>
  stt_aliases?: string[]
  movie_notes?: string
}): Promise<HouseholdMember> {
  return request<HouseholdMember>('/admin/household', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export function updateHouseholdMember(
  id: string,
  payload: {
    name?: string
    role?: string
    pronunciation?: string
    tts_phonetic?: string
    tts_forms?: Record<string, string>
    stt_aliases?: string[]
    movie_notes?: string
  },
): Promise<HouseholdMember> {
  return request<HouseholdMember>(`/admin/household/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  })
}

export function deleteHouseholdMember(id: string): Promise<{ deleted: string }> {
  return request<{ deleted: string }>(`/admin/household/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export async function uploadHouseholdSample(
  memberId: string,
  file: Blob,
  filename = 'sample.wav',
): Promise<{ member: HouseholdMember; sample: HouseholdVoiceSample }> {
  const formData = new FormData()
  formData.append('file', file, filename)
  const response = await fetch(apiUrl(`/admin/household/${encodeURIComponent(memberId)}/samples`), {
    method: 'POST',
    headers: { Accept: 'application/json' },
    body: formData,
  })
  const payload = (await response.json().catch(() => null)) as ApiEnvelope<{
    member: HouseholdMember
    sample: HouseholdVoiceSample
  }> | null
  if (!response.ok) {
    throw new Error(payload?.message || `Voice enrollment failed (${response.status})`)
  }
  if (!payload || !payload.data) {
    throw new Error('Unexpected empty API response')
  }
  return payload.data
}

export function deleteHouseholdSample(memberId: string, sampleId: string): Promise<HouseholdMember> {
  return request<HouseholdMember>(
    `/admin/household/${encodeURIComponent(memberId)}/samples/${encodeURIComponent(sampleId)}`,
    { method: 'DELETE' },
  )
}

export async function testHouseholdPronunciation(
  memberId: string,
  payload: { tts_phonetic?: string; text?: string },
): Promise<Blob> {
  const response = await fetch(apiUrl(`/admin/household/${encodeURIComponent(memberId)}/test-pronunciation`), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'audio/wav, audio/*, application/json',
    },
    body: JSON.stringify(payload),
  })
  if (!response.ok) {
    const errPayload = (await response.json().catch(() => null)) as ApiEnvelope<unknown> | null
    throw new Error(errPayload?.message || `Pronunciation preview failed (${response.status})`)
  }
  return response.blob()
}

export async function identifyHouseholdSpeaker(file: Blob, filename = 'probe.wav'): Promise<SpeakerMatchResult> {
  const formData = new FormData()
  formData.append('file', file, filename)
  const response = await fetch(apiUrl('/admin/household/identify'), {
    method: 'POST',
    headers: { Accept: 'application/json' },
    body: formData,
  })
  const payload = (await response.json().catch(() => null)) as ApiEnvelope<SpeakerMatchResult> | null
  if (!response.ok) {
    throw new Error(payload?.message || `Speaker identification failed (${response.status})`)
  }
  if (!payload || !payload.data) {
    throw new Error('Unexpected empty API response')
  }
  return payload.data
}

export function openEventsSource(): EventSource {
  return new EventSource(apiUrl('/admin/events'))
}
