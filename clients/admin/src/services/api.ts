import type {
  ApiEnvelope,
  CharacterConfig,
  ChatResponse,
  EmotionConfig,
  ExpressionsCatalog,
  Snapshot,
  SpeechUtterance,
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

export function fetchTTSStatus(): Promise<TTSStatus> {
  return request<TTSStatus>('/admin/tts/status')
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

export function setExpression(expression: string, speaking?: boolean): Promise<CharacterConfig> {
  return request<CharacterConfig>('/admin/expression', {
    method: 'POST',
    body: JSON.stringify(speaking === undefined ? { expression } : { expression, speaking }),
  })
}

export function openEventsSource(): EventSource {
  return new EventSource(apiUrl('/admin/events'))
}
