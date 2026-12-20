<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink } from 'vue-router'
import {
  IconAdjustments,
  IconCpu,
  IconDeviceDesktop,
  IconDeviceMobile,
  IconMessageChatbot,
  IconPlayerPause,
  IconPlayerPlay,
  IconPlayerStop,
  IconRefresh,
  IconSend,
  IconVolume,
} from '@tabler/icons-vue'
import RobotFace from '../components/RobotFace.vue'
import { useJorogumo } from '../composables/useJorogumo'
import type { InteractionLog } from '../types/jorogumo'

const {
  character,
  characters,
  devices,
  emotions,
  states,
  aiStatus,
  interactions,
  utterances,
  selectedTargetDeviceId,
  faceMotionPaused,
  resolveTargetName,
  speak,
  stopSpeaking,
  askAssistant,
  resetConversation,
  changeExpression,
  selectCharacter,
} = useJorogumo()

const switchingCharacterId = ref('')

async function handleSelectCharacter(id: string) {
  if (!id || id === character.value.id || switchingCharacterId.value) return
  switchingCharacterId.value = id
  try {
    await selectCharacter(id, { greet: false })
  } finally {
    switchingCharacterId.value = ''
  }
}

const speakText = ref('')
const speakExpression = ref('auto')
const speakingBusy = ref(false)

const chatMessage = ref('')
const chatBusy = ref(false)

const activeFeedTab = ref<'speech' | 'interactions'>('speech')

async function handleSpeakSubmit() {
  const text = speakText.value.trim()
  if (!text || speakingBusy.value) return

  speakingBusy.value = true
  try {
    const result = await speak(text, speakExpression.value, selectedTargetDeviceId.value)
    if (result) {
      speakText.value = ''
    }
  } finally {
    speakingBusy.value = false
  }
}

function handleSpeakKeydown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && !e.isComposing) {
    e.preventDefault()
    void handleSpeakSubmit()
  }
}

async function handleChatSubmit() {
  const msg = chatMessage.value.trim()
  if (!msg || chatBusy.value) return

  chatBusy.value = true
  try {
    const res = await askAssistant(msg, selectedTargetDeviceId.value)
    if (res) {
      chatMessage.value = ''
    }
  } finally {
    chatBusy.value = false
  }
}

function handleChatKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && e.isComposing) {
    e.preventDefault()
  }
}

function formatTime(iso: string): string {
  if (!iso) return ''
  try {
    return new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
  } catch {
    return ''
  }
}

function resolveInteractionCharacterName(item: InteractionLog): string {
  const explicit = (item.character_name ?? '').trim()
  if (explicit) return explicit
  const charId = (item.character_id ?? '').trim()
  if (charId) {
    const match = characters.value.find((c) => c.id === charId || c.slug === charId)
    if (match?.name) return match.name
  }
  return 'Assistant'
}

function segmentFlowLabel(item: { expression: string; segments?: { expression: string }[] }): string {
  if (!item.segments || item.segments.length <= 1) {
    return item.expression
  }
  const sequence: string[] = []
  for (const seg of item.segments) {
    const expr = seg.expression || item.expression
    if (sequence.length === 0 || sequence[sequence.length - 1] !== expr) {
      sequence.push(expr)
    }
  }
  return sequence.join(' → ')
}
</script>

<template>
  <div class="page-header d-print-none">
    <div class="container-xl">
      <div class="row g-2 align-items-center">
        <div class="col">
          <div class="page-pretitle">Live Operations</div>
          <h1 class="page-title">Control &amp; Speech</h1>
        </div>
      </div>
    </div>
  </div>

  <div class="page-body">
    <div class="container-xl">
      <div class="row row-cards align-items-start">
        <!-- Left Column: Live Face Stage & Expressions -->
        <div class="col-lg-5 col-xl-4">
          <div class="card">
            <div class="card-header">
              <h2 class="card-title">Live Face Stage</h2>
              <div class="card-actions">
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
                  @click="faceMotionPaused = !faceMotionPaused"
                >
                  <IconPlayerPlay v-if="faceMotionPaused" :size="15" />
                  <IconPlayerPause v-else :size="15" />
                  <span>{{ faceMotionPaused ? 'Play' : 'Pause' }}</span>
                </button>
              </div>
            </div>
            <div class="card-body">
              <div class="mb-3">
                <div class="d-flex align-items-center justify-content-between mb-2">
                  <div class="subheader">Active Character</div>
                  <RouterLink to="/character" class="small text-decoration-none d-inline-flex align-items-center gap-1">
                    <IconAdjustments :size="14" />
                    <span>Library</span>
                  </RouterLink>
                </div>
                <div class="d-flex flex-wrap gap-2" role="group" aria-label="Select active character">
                  <button
                    v-for="item in characters"
                    :key="item.id || item.slug || item.name"
                    type="button"
                    class="btn btn-sm"
                    :class="item.is_active || item.id === character.id ? 'btn-primary' : 'btn-outline-secondary'"
                    :aria-pressed="Boolean(item.is_active || item.id === character.id)"
                    :disabled="switchingCharacterId === (item.id || item.slug)"
                    @click="handleSelectCharacter(item.id || item.slug || '')"
                  >
                    {{ item.name }}
                  </button>
                </div>
              </div>

              <div class="mb-3">
                <RobotFace
                  :expression="character.expression"
                  :name="character.name"
                  :speaking="character.speaking"
                  :paused="faceMotionPaused"
                />
              </div>

              <div class="mb-3">
                <div class="subheader mb-2">Emotions</div>
                <div class="row g-2">
                  <div v-for="expr in emotions" :key="expr.id" class="col-6 col-sm-3 col-lg-6">
                    <button
                      type="button"
                      class="btn btn-sm w-100"
                      :class="character.expression === expr.id ? 'btn-primary' : 'btn-outline-secondary'"
                      :aria-pressed="character.expression === expr.id"
                      @click="changeExpression(expr.id, Boolean(character.speaking))"
                    >
                      {{ expr.label }}
                    </button>
                  </div>
                </div>
              </div>

              <div>
                <div class="subheader mb-2">Activity States</div>
                <div class="row g-2">
                  <div v-for="st in states" :key="st.id" class="col-6 col-sm-3 col-lg-6">
                    <button
                      type="button"
                      class="btn btn-sm w-100"
                      :class="(st.id === 'speaking' ? character.speaking : character.expression === st.id && !character.speaking) ? 'btn-primary' : 'btn-outline-secondary'"
                      :aria-pressed="st.id === 'speaking' ? Boolean(character.speaking) : character.expression === st.id && !character.speaking"
                      @click="st.id === 'speaking' ? changeExpression(character.expression === 'speaking' ? 'idle' : character.expression, !character.speaking) : changeExpression(st.id, false)"
                    >
                      {{ st.label }}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Right Column: Speak Composer, Ask Assistant, Activity Feed -->
        <div class="col-lg-7 col-xl-8">
          <div class="card mb-3">
            <div class="card-header">
              <h2 class="card-title d-flex align-items-center gap-2">
                <IconVolume :size="20" stroke-width="1.75" />
                <span>Speak Directly on Device</span>
              </h2>
              <div class="card-actions">
                <button
                  type="button"
                  class="btn btn-sm btn-outline-danger d-inline-flex align-items-center gap-1"
                  @click="stopSpeaking()"
                >
                  <IconPlayerStop :size="15" />
                  <span>Stop</span>
                </button>
              </div>
            </div>

            <form class="card-body" @submit.prevent="handleSpeakSubmit">
              <!-- Single Unified Voice Target Selector -->
              <div class="mb-3">
                <div class="form-label mb-2">Send voice to</div>
                <div class="d-flex flex-wrap gap-2" role="group" aria-label="Send voice to">
                  <button
                    type="button"
                    class="btn btn-sm"
                    :class="selectedTargetDeviceId === '' ? 'btn-primary' : 'btn-outline-secondary'"
                    :aria-pressed="selectedTargetDeviceId === ''"
                    @click="selectedTargetDeviceId = ''"
                  >
                    All devices
                  </button>
                  <button
                    v-for="device in devices"
                    :key="device.id"
                    type="button"
                    class="btn btn-sm d-inline-flex align-items-center gap-1"
                    :class="selectedTargetDeviceId === device.id ? 'btn-primary' : 'btn-outline-secondary'"
                    :aria-pressed="selectedTargetDeviceId === device.id"
                    @click="selectedTargetDeviceId = device.id"
                  >
                    <IconDeviceMobile v-if="device.type === 'android'" :size="15" />
                    <IconCpu v-else-if="device.type === 'raspberry_pi'" :size="15" />
                    <IconDeviceDesktop v-else :size="15" />
                    <span>{{ device.name }}</span>
                  </button>
                  <button
                    v-if="selectedTargetDeviceId && !devices.some((d) => d.id === selectedTargetDeviceId)"
                    type="button"
                    class="btn btn-sm btn-warning"
                    aria-pressed="true"
                  >
                    {{ selectedTargetDeviceId }} (offline)
                  </button>
                </div>
                <div v-if="devices.length === 0" class="form-hint mt-2">
                  No devices connected yet. Open <code>/device</code> or launch the Android app.
                </div>
              </div>

              <div class="mb-3">
                <label class="form-label required" for="speak-text">What should {{ character.name }} say?</label>
                <textarea
                  id="speak-text"
                  v-model="speakText"
                  class="form-control"
                  rows="3"
                  required
                  enterkeyhint="send"
                  placeholder="Type text to read aloud immediately on the selected device..."
                  @keydown="handleSpeakKeydown"
                />
                <div class="form-hint">
                  Shortcut: <kbd>Ctrl</kbd> / <kbd>⌘</kbd> + <kbd>Enter</kbd> to speak immediately.
                </div>
              </div>

              <div class="row g-3 align-items-end">
                <div class="col-sm-6">
                  <label class="form-label" for="speak-expression">Expression while speaking</label>
                  <select id="speak-expression" v-model="speakExpression" class="form-select">
                    <option value="auto">Auto-detect from text</option>
                    <option value="">Keep current</option>
                    <option value="idle">Idle</option>
                    <option v-for="expr in emotions" :key="expr.id" :value="expr.id">
                      {{ expr.label }}
                    </option>
                  </select>
                </div>

                <div class="col-sm-6 d-flex justify-content-sm-end">
                  <button
                    type="submit"
                    class="btn btn-primary w-100 w-sm-auto d-inline-flex align-items-center justify-content-center gap-2"
                    :disabled="speakingBusy || !speakText.trim()"
                  >
                    <span v-if="speakingBusy" class="spinner-border spinner-border-sm" role="status" aria-hidden="true" />
                    <IconVolume v-else :size="18" />
                    <span>Speak on {{ resolveTargetName(selectedTargetDeviceId) }}</span>
                  </button>
                </div>
              </div>
            </form>
          </div>

          <div class="card mb-3">
            <div class="card-header">
              <h2 class="card-title d-flex align-items-center gap-2">
                <IconMessageChatbot :size="20" stroke-width="1.75" />
                <span>Ask Assistant</span>
              </h2>
              <div class="card-actions d-flex align-items-center gap-2">
                <span
                  class="badge"
                  :class="
                    ((character.model_provider && character.model_provider !== 'default'
                      ? character.model_provider
                      : aiStatus?.default_provider) === 'gemini')
                      ? 'bg-blue-lt text-blue'
                      : 'bg-secondary-lt text-secondary'
                  "
                >
                  {{
                    character.model_provider && character.model_provider !== 'default'
                      ? character.model_provider
                      : aiStatus?.default_provider || 'mock'
                  }}
                  ·
                  {{
                    character.model && character.model !== 'local-mock'
                      ? character.model
                      : aiStatus?.default_model || character.model || 'local-mock'
                  }}
                </span>
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary"
                  title="End current conversation and start a fresh history thread"
                  @click="resetConversation()"
                >
                  New chat
                </button>
              </div>
            </div>
            <form class="card-body" @submit.prevent="handleChatSubmit">
              <label class="form-label" for="chat-message">
                Send a prompt to {{ character.name }}
              </label>
              <div class="row g-2">
                <div class="col-md">
                  <input
                    id="chat-message"
                    v-model="chatMessage"
                    type="text"
                    class="form-control"
                    required
                    enterkeyhint="send"
                    placeholder='Try "What time is it?", "Check host system", or "I love this!"'
                    @keydown="handleChatKeydown"
                  />
                </div>
                <div class="col-md-auto">
                  <button
                    type="submit"
                    class="btn btn-outline-primary w-100 d-inline-flex align-items-center justify-content-center gap-2"
                    :disabled="chatBusy || !chatMessage.trim()"
                  >
                    <span v-if="chatBusy" class="spinner-border spinner-border-sm" role="status" aria-hidden="true" />
                    <IconSend v-else :size="16" />
                    <span>Send prompt</span>
                  </button>
                </div>
              </div>
              <div class="form-hint mt-2">
                Replies are read aloud on <strong>{{ resolveTargetName(selectedTargetDeviceId) }}</strong> when auto-read voice is enabled in Character Library.
              </div>
            </form>
          </div>

          <!-- Activity Feed Card with Tabler Card Header Tabs -->
          <div class="card">
            <div class="card-header">
              <ul class="nav nav-tabs card-header-tabs" role="tablist">
                <li class="nav-item" role="presentation">
                  <button
                    type="button"
                    role="tab"
                    class="nav-link"
                    :class="{ active: activeFeedTab === 'speech' }"
                    :aria-selected="activeFeedTab === 'speech'"
                    @click="activeFeedTab = 'speech'"
                  >
                    Speech History
                    <span class="badge badge-sm bg-secondary-lt ms-2">{{ utterances.length }}</span>
                  </button>
                </li>
                <li class="nav-item" role="presentation">
                  <button
                    type="button"
                    role="tab"
                    class="nav-link"
                    :class="{ active: activeFeedTab === 'interactions' }"
                    :aria-selected="activeFeedTab === 'interactions'"
                    @click="activeFeedTab = 'interactions'"
                  >
                    Assistant Log
                    <span class="badge badge-sm bg-secondary-lt ms-2">{{ interactions.length }}</span>
                  </button>
                </li>
              </ul>
            </div>

            <div v-if="activeFeedTab === 'speech'" class="list-group list-group-flush feed-scroll">
              <div v-if="utterances.length === 0" class="card-body text-center text-secondary py-5">
                Nothing spoken yet. Type above to make {{ character.name }} talk.
              </div>
              <div v-for="item in utterances" :key="item.id" class="list-group-item">
                <div class="row align-items-center g-2">
                  <div class="col text-break">
                    <div class="fw-medium">{{ item.text }}</div>
                    <div v-if="item.heard" class="small text-secondary mt-1">
                      <strong>Heard:</strong> {{ item.heard }}
                    </div>
                    <div class="d-flex flex-wrap align-items-center gap-2 mt-1 small text-secondary">
                      <span class="font-monospace">#{{ item.id }}</span>
                      <span class="badge bg-secondary-lt">{{ item.source || 'device' }}</span>
                      <span v-if="item.device_id && item.device_id !== 'admin-dashboard'" class="badge bg-teal-lt text-teal">
                        From: {{ resolveTargetName(item.device_id) }}
                      </span>
                      <span class="badge bg-purple-lt text-purple">{{ resolveTargetName(item.target_device_id) }}</span>
                      <span class="badge bg-azure-lt text-azure text-capitalize">{{ segmentFlowLabel(item) }}</span>
                      <span v-if="item.prompt_chars" class="badge bg-secondary-lt">Prompt: {{ item.prompt_chars }} chars</span>
                      <span v-if="item.provider || item.model" class="badge bg-secondary-lt">
                        {{ [item.provider, item.model].filter(Boolean).join(' / ') }}
                      </span>
                      <span v-if="item.latency_ms">{{ item.latency_ms }}ms</span>
                      <span v-if="item.created_at">{{ formatTime(item.created_at) }}</span>
                    </div>
                  </div>
                  <div class="col-auto">
                    <button
                      type="button"
                      class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
                      @click="speak(item.text, item.segments && item.segments.length > 1 ? 'auto' : item.expression, selectedTargetDeviceId)"
                    >
                      <IconRefresh :size="15" />
                      <span>Replay</span>
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <div v-else class="list-group list-group-flush feed-scroll">
              <div v-if="interactions.length === 0" class="card-body text-center text-secondary py-5">
                No assistant interactions recorded yet.
              </div>
              <div
                v-for="(item, idx) in interactions"
                :key="`${item.timestamp}-${idx}`"
                class="list-group-item"
              >
                <div class="row align-items-center g-2">
                  <div class="col text-break">
                    <div>
                      <strong class="text-secondary">{{ item.speaker_name || 'You' }}:</strong>
                      <span
                        v-if="item.speaker_name && item.speaker_confidence"
                        class="badge badge-sm bg-green-lt text-green ms-1 me-1"
                      >
                        {{ Math.round(item.speaker_confidence * 100) }}%
                      </span>
                      {{ item.user_input }}
                    </div>
                    <div class="mt-1"><strong>{{ resolveInteractionCharacterName(item) }}:</strong> {{ item.response }}</div>
                    <div class="d-flex flex-wrap align-items-center gap-2 mt-1 small text-secondary">
                      <span class="badge bg-azure-lt text-azure text-capitalize">{{ item.expression }}</span>
                      <span v-if="item.device_id" class="badge bg-teal-lt text-teal">
                        From: {{ resolveTargetName(item.device_id) }}
                      </span>
                      <span v-if="item.prompt_chars" class="badge bg-secondary-lt">Prompt: {{ item.prompt_chars }} chars</span>
                      <span v-if="item.provider || item.model" class="badge bg-secondary-lt">
                        {{ [item.provider, item.model].filter(Boolean).join(' / ') }}
                      </span>
                      <span>{{ item.latency_ms }}ms</span>
                      <span v-if="item.timestamp">{{ formatTime(item.timestamp) }}</span>
                      <span v-if="item.tools_used?.length" class="badge bg-green-lt text-green">
                        Tools: {{ item.tools_used.join(', ') }}
                      </span>
                    </div>
                  </div>
                  <div class="col-auto">
                    <button
                      type="button"
                      class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
                      @click="speak(item.response, item.expression, selectedTargetDeviceId)"
                    >
                      <IconVolume :size="15" />
                      <span>Read aloud</span>
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.feed-scroll {
  max-height: 420px;
  overflow-y: auto;
  scrollbar-gutter: stable;
  overscroll-behavior: contain;
}
</style>
