<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import {
  IconCheck,
  IconMicrophone,
  IconPlayerPlay,
  IconPlayerStop,
  IconPlus,
  IconTrash,
  IconUpload,
  IconUsers,
  IconVolume,
} from '@tabler/icons-vue'
import { useJorogumo } from '../composables/useJorogumo'
import {
  apiUrl,
  createHouseholdMember,
  deleteHouseholdMember,
  deleteHouseholdSample,
  fetchHousehold,
  identifyHouseholdSpeaker,
  testHouseholdPronunciation,
  updateHouseholdMember,
  uploadHouseholdSample,
} from '../services/api'
import type { HouseholdMember, HouseholdOverview, SpeakerMatchResult } from '../types/jorogumo'
import { startWavRecording, type WavRecordingSession } from '../utils/wavRecorder'

interface MemberDraft {
  name: string
  role: string
  pronunciation: string
  tts_phonetic: string
  tts_forms_text: string
  stt_aliases_text: string
  movie_notes: string
}

const { character, refreshSnapshot } = useJorogumo()

const overview = ref<HouseholdOverview | null>(null)
const loading = ref(true)
const errorBanner = ref('')
const noticeBanner = ref('')

const drafts = reactive<Record<string, MemberDraft>>({})
const savingId = ref('')
const testingPronId = ref('')
const enrollingId = ref('')
const deletingSampleKey = ref('')

// Recording state (shared between member enrollment and live speaker test)
let activeRecording: WavRecordingSession | null = null
let recordInterval: number | null = null
const recordingTarget = ref<string>('') // memberId or '__identify__'
const recordingSecondsLeft = ref(0)

const identifying = ref(false)
const lastIdentifyResult = ref<SpeakerMatchResult | null>(null)

// Add new member form
const showAddForm = ref(false)
const creatingMember = ref(false)
const newMember = reactive({
  name: '',
  role: '',
  tts_phonetic: '',
  stt_aliases_text: '',
  movie_notes: '',
})

let previewAudio: HTMLAudioElement | null = null

const members = computed<HouseholdMember[]>(() => overview.value?.members ?? [])
const enrolledCount = computed(() => members.value.filter((m) => m.enrolled).length)

function formsMapToText(forms?: Record<string, string>): string {
  if (!forms) return ''
  return Object.entries(forms)
    .map(([k, v]) => `${k}=${v}`)
    .join(', ')
}

function parseFormsText(raw: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const part of raw.split(',')) {
    const idx = part.indexOf('=')
    if (idx <= 0) continue
    const k = part.slice(0, idx).trim().toLowerCase()
    const v = part.slice(idx + 1).trim()
    if (k && v) out[k] = v
  }
  return out
}

function syncDrafts(list: HouseholdMember[]) {
  for (const m of list) {
    drafts[m.id] = {
      name: m.name,
      role: m.role || '',
      pronunciation: m.pronunciation || '',
      tts_phonetic: m.tts_phonetic || '',
      tts_forms_text: formsMapToText(m.tts_forms),
      stt_aliases_text: (m.stt_aliases ?? []).join(', '),
      movie_notes: m.movie_notes || '',
    }
  }
}

async function loadHousehold() {
  loading.value = true
  errorBanner.value = ''
  try {
    const data = await fetchHousehold()
    overview.value = data
    syncDrafts(data.members)
  } catch (err) {
    errorBanner.value = err instanceof Error ? err.message : 'Failed loading household profiles'
  } finally {
    loading.value = false
  }
}

function showNotice(msg: string) {
  noticeBanner.value = msg
  window.setTimeout(() => {
    if (noticeBanner.value === msg) noticeBanner.value = ''
  }, 4500)
}

function playBlob(blob: Blob) {
  if (previewAudio) {
    previewAudio.pause()
    previewAudio = null
  }
  const url = URL.createObjectURL(blob)
  const audio = new Audio(url)
  previewAudio = audio
  audio.onended = () => URL.revokeObjectURL(url)
  audio.onerror = () => URL.revokeObjectURL(url)
  void audio.play().catch(() => {})
}

function playUrl(path: string) {
  if (previewAudio) {
    previewAudio.pause()
    previewAudio = null
  }
  const audio = new Audio(apiUrl(path))
  previewAudio = audio
  void audio.play().catch(() => {})
}

async function handleSaveMember(memberId: string) {
  const draft = drafts[memberId]
  if (!draft || savingId.value) return
  savingId.value = memberId
  errorBanner.value = ''
  try {
    const forms = parseFormsText(draft.tts_forms_text)
    if (draft.name.trim() && draft.tts_phonetic.trim()) {
      const nameKey = draft.name.trim().toLowerCase()
      forms[nameKey] = draft.tts_phonetic.trim()
      if (nameKey.includes('ė')) {
        forms[nameKey.replace(/ė/g, 'e')] = draft.tts_phonetic.trim()
      }
    }
    const aliases = draft.stt_aliases_text
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)

    await updateHouseholdMember(memberId, {
      name: draft.name.trim(),
      role: draft.role.trim(),
      pronunciation: draft.pronunciation.trim(),
      tts_phonetic: draft.tts_phonetic.trim(),
      tts_forms: forms,
      stt_aliases: aliases,
      movie_notes: draft.movie_notes.trim(),
    })
    await loadHousehold()
    await refreshSnapshot()
    showNotice(`Saved ${draft.name.trim()} — TTS pronunciation applies immediately.`)
  } catch (err) {
    errorBanner.value = err instanceof Error ? err.message : 'Failed saving member'
  } finally {
    savingId.value = ''
  }
}

async function handleTestPronunciation(memberId: string) {
  const draft = drafts[memberId]
  if (!draft || testingPronId.value) return
  testingPronId.value = memberId
  errorBanner.value = ''
  try {
    const blob = await testHouseholdPronunciation(memberId, {
      tts_phonetic: draft.tts_phonetic.trim() || draft.name.trim(),
    })
    playBlob(blob)
  } catch (err) {
    errorBanner.value = err instanceof Error ? err.message : 'Failed generating pronunciation preview'
  } finally {
    testingPronId.value = ''
  }
}

function stopCountdownTimer() {
  if (recordInterval !== null) {
    window.clearInterval(recordInterval)
    recordInterval = null
  }
}

async function finishActiveRecording() {
  stopCountdownTimer()
  const session = activeRecording
  const target = recordingTarget.value
  activeRecording = null
  recordingTarget.value = ''
  recordingSecondsLeft.value = 0
  if (!session) return

  const wavBlob = await session.stop()
  if (target === '__identify__') {
    identifying.value = true
    errorBanner.value = ''
    try {
      lastIdentifyResult.value = await identifyHouseholdSpeaker(wavBlob, 'identify.wav')
      await loadHousehold()
      await refreshSnapshot()
    } catch (err) {
      errorBanner.value = err instanceof Error ? err.message : 'Speaker identification failed'
    } finally {
      identifying.value = false
    }
    return
  }

  if (target) {
    enrollingId.value = target
    errorBanner.value = ''
    try {
      await uploadHouseholdSample(target, wavBlob, `${target}-mic.wav`)
      await loadHousehold()
      await refreshSnapshot()
      showNotice(`Enrolled voice sample for ${drafts[target]?.name || target}.`)
    } catch (err) {
      errorBanner.value = err instanceof Error ? err.message : 'Voice enrollment failed'
    } finally {
      enrollingId.value = ''
    }
  }
}

async function toggleMicRecording(target: string, durationSec: number) {
  if (recordingTarget.value) {
    if (recordingTarget.value === target) {
      await finishActiveRecording()
      return
    }
    // Cancel another active recording first
    stopCountdownTimer()
    activeRecording?.cancel()
    activeRecording = null
    recordingTarget.value = ''
  }

  errorBanner.value = ''
  try {
    activeRecording = await startWavRecording()
    recordingTarget.value = target
    recordingSecondsLeft.value = durationSec
    recordInterval = window.setInterval(() => {
      recordingSecondsLeft.value -= 1
      if (recordingSecondsLeft.value <= 0) {
        void finishActiveRecording()
      }
    }, 1000)
  } catch (err) {
    errorBanner.value = err instanceof Error ? err.message : 'Could not access microphone'
  }
}

async function handleUploadSampleFile(memberId: string, event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return

  enrollingId.value = memberId
  errorBanner.value = ''
  try {
    await uploadHouseholdSample(memberId, file, file.name)
    await loadHousehold()
    await refreshSnapshot()
    showNotice(`Uploaded and enrolled "${file.name}" for ${drafts[memberId]?.name || memberId}.`)
  } catch (err) {
    errorBanner.value = err instanceof Error ? err.message : 'Failed enrolling uploaded audio'
  } finally {
    enrollingId.value = ''
  }
}

async function handleDeleteSample(memberId: string, sampleId: string) {
  const key = `${memberId}:${sampleId}`
  if (deletingSampleKey.value) return
  deletingSampleKey.value = key
  errorBanner.value = ''
  try {
    await deleteHouseholdSample(memberId, sampleId)
    await loadHousehold()
    await refreshSnapshot()
  } catch (err) {
    errorBanner.value = err instanceof Error ? err.message : 'Failed deleting voice sample'
  } finally {
    deletingSampleKey.value = ''
  }
}

async function handleCreateMember() {
  if (!newMember.name.trim() || creatingMember.value) return
  creatingMember.value = true
  errorBanner.value = ''
  try {
    await createHouseholdMember({
      name: newMember.name.trim(),
      role: newMember.role.trim(),
      tts_phonetic: newMember.tts_phonetic.trim(),
      stt_aliases: newMember.stt_aliases_text
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean),
      movie_notes: newMember.movie_notes.trim(),
    })
    newMember.name = ''
    newMember.role = ''
    newMember.tts_phonetic = ''
    newMember.stt_aliases_text = ''
    newMember.movie_notes = ''
    showAddForm.value = false
    await loadHousehold()
    await refreshSnapshot()
    showNotice('Added new family member.')
  } catch (err) {
    errorBanner.value = err instanceof Error ? err.message : 'Failed creating family member'
  } finally {
    creatingMember.value = false
  }
}

async function handleDeleteMember(member: HouseholdMember) {
  if (!window.confirm(`Remove ${member.name} and all their enrolled voice clips?`)) return
  errorBanner.value = ''
  try {
    await deleteHouseholdMember(member.id)
    await loadHousehold()
    await refreshSnapshot()
    showNotice(`Removed ${member.name}.`)
  } catch (err) {
    errorBanner.value = err instanceof Error ? err.message : 'Failed removing member'
  }
}

onMounted(() => {
  void loadHousehold()
})

onUnmounted(() => {
  stopCountdownTimer()
  activeRecording?.cancel()
  activeRecording = null
  if (previewAudio) {
    previewAudio.pause()
    previewAudio = null
  }
})
</script>

<template>
  <div class="page-header d-print-none">
    <div class="container-xl">
      <div class="row g-2 align-items-center">
        <div class="col">
          <div class="page-pretitle">Speaker Recognition &amp; Pronunciation</div>
          <h1 class="page-title d-flex align-items-center gap-2">
            <IconUsers :size="24" stroke-width="1.75" />
            <span>Family &amp; Voice Profiles</span>
          </h1>
        </div>
        <div class="col-auto">
          <button
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            @click="showAddForm = !showAddForm"
          >
            <IconPlus :size="16" />
            <span>Add Family Member</span>
          </button>
        </div>
      </div>
    </div>
  </div>

  <div class="page-body">
    <div class="container-xl">
      <div v-if="errorBanner" class="alert alert-danger mb-3" role="alert">
        {{ errorBanner }}
      </div>
      <div v-if="noticeBanner" class="alert alert-success mb-3" role="status">
        {{ noticeBanner }}
      </div>

      <!-- Speaker Recognition Status & Live Test Card -->
      <div class="card mb-3">
        <div class="card-body">
          <div class="row g-3 align-items-center">
            <div class="col-lg-7">
              <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
                <h2 class="card-title mb-0">Automatic Speaker Detection</h2>
                <span
                  class="badge"
                  :class="overview?.speaker_engine?.engine === 'campplus-mlx' ? 'bg-green-lt text-green' : 'bg-yellow-lt text-yellow'"
                >
                  {{ overview?.speaker_engine?.engine === 'campplus-mlx' ? 'CAM++ Neural (MLX)' : 'Acoustic Fallback (Go)' }}
                </span>
                <span
                  class="badge"
                  :class="enrolledCount > 0 ? 'bg-blue-lt text-blue' : 'bg-secondary-lt text-secondary'"
                >
                  {{ enrolledCount }} / {{ members.length }} enrolled
                </span>
                <span
                  v-if="overview?.active_speaker?.name"
                  class="badge bg-purple-lt text-purple"
                >
                  Last heard: {{ overview.active_speaker.name }}
                  <template v-if="overview.active_speaker.confidence">
                    ({{ Math.round(overview.active_speaker.confidence * 100) }}%)
                  </template>
                </span>
              </div>
              <p class="text-secondary mb-0 small">
                Record 1–2 short natural voice clips (5 seconds each) for Jurgis, Danutė, and Ema below.
                Once enrolled, Jorogumo automatically detects who is talking on every voice turn using neural voiceprints — no need to say your name!
              </p>
            </div>

            <div class="col-lg-5 d-flex flex-column align-items-lg-end gap-2">
              <button
                type="button"
                class="btn d-inline-flex align-items-center gap-2"
                :class="recordingTarget === '__identify__' ? 'btn-danger' : 'btn-outline-primary'"
                :disabled="enrolledCount === 0 || identifying"
                @click="toggleMicRecording('__identify__', 4)"
              >
                <span v-if="identifying" class="spinner-border spinner-border-sm" role="status" aria-hidden="true" />
                <IconPlayerStop v-else-if="recordingTarget === '__identify__'" :size="16" />
                <IconMicrophone v-else :size="16" />
                <span v-if="recordingTarget === '__identify__'">
                  Listening... {{ recordingSecondsLeft }}s (click to stop)
                </span>
                <span v-else-if="identifying">Identifying speaker...</span>
                <span v-else>Test Who Is Speaking (4s)</span>
              </button>

              <div v-if="lastIdentifyResult" class="small text-lg-end">
                <div v-if="lastIdentifyResult.matched" class="text-success fw-medium">
                  Detected: <strong>{{ lastIdentifyResult.name }}</strong>
                  ({{ Math.round(lastIdentifyResult.confidence * 100) }}% match · {{ lastIdentifyResult.latency_ms }}ms)
                </div>
                <div v-else class="text-warning fw-medium">
                  No confident match (best {{ Math.round(lastIdentifyResult.confidence * 100) }}%)
                </div>
                <div v-if="lastIdentifyResult.scores" class="d-flex flex-wrap justify-content-lg-end gap-1 mt-1">
                  <span
                    v-for="(score, person) in lastIdentifyResult.scores"
                    :key="person"
                    class="badge bg-secondary-lt text-secondary"
                  >
                    {{ person }}: {{ Math.round(score * 100) }}%
                  </span>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Add Family Member Form -->
      <div v-if="showAddForm" class="card mb-3">
        <div class="card-header">
          <h3 class="card-title">Add Family Member</h3>
        </div>
        <form class="card-body" @submit.prevent="handleCreateMember">
          <div class="row g-3">
            <div class="col-md-4">
              <label class="form-label required" for="new-member-name">Name</label>
              <input id="new-member-name" v-model="newMember.name" type="text" class="form-control" required placeholder="e.g. Jonas" />
            </div>
            <div class="col-md-4">
              <label class="form-label" for="new-member-role">Role</label>
              <input id="new-member-role" v-model="newMember.role" type="text" class="form-control" placeholder="e.g. brother / grandpa / guest" />
            </div>
            <div class="col-md-4">
              <label class="form-label" for="new-member-phonetic">TTS Phonetic Spelling</label>
              <input id="new-member-phonetic" v-model="newMember.tts_phonetic" type="text" class="form-control" placeholder="e.g. Yoh-nahs" />
            </div>
            <div class="col-md-6">
              <label class="form-label" for="new-member-aliases">STT Aliases (comma-separated)</label>
              <input id="new-member-aliases" v-model="newMember.stt_aliases_text" type="text" class="form-control" placeholder="e.g. Yonas, Jonah" />
            </div>
            <div class="col-md-6">
              <label class="form-label" for="new-member-notes">Interaction Notes (optional)</label>
              <input id="new-member-notes" v-model="newMember.movie_notes" type="text" class="form-control" placeholder="How assistants should greet or talk with them" />
            </div>
          </div>
          <div class="mt-3 d-flex gap-2">
            <button type="submit" class="btn btn-primary" :disabled="creatingMember || !newMember.name.trim()">
              Save Member
            </button>
            <button type="button" class="btn btn-outline-secondary" @click="showAddForm = false">
              Cancel
            </button>
          </div>
        </form>
      </div>

      <!-- Loading State -->
      <div v-if="loading && members.length === 0" class="card">
        <div class="card-body text-center py-5 text-secondary">
          Loading household profiles...
        </div>
      </div>

      <!-- Family Member Cards -->
      <div class="row row-cards">
        <div v-for="member in members" :key="member.id" class="col-lg-4">
          <div class="card h-100">
            <div class="card-header">
              <div>
                <h3 class="card-title mb-0">{{ member.name }}</h3>
                <div class="small text-secondary">{{ member.role || 'Household member' }}</div>
              </div>
              <div class="card-actions d-flex align-items-center gap-2">
                <span
                  class="badge"
                  :class="member.enrolled ? 'bg-green-lt text-green' : 'bg-secondary-lt text-secondary'"
                >
                  {{ member.enrolled ? `${member.sample_count} clip${member.sample_count === 1 ? '' : 's'}` : 'Not enrolled' }}
                </span>
                <button
                  type="button"
                  class="btn btn-sm btn-ghost-danger btn-icon"
                  title="Remove member"
                  @click="handleDeleteMember(member)"
                >
                  <IconTrash :size="15" />
                </button>
              </div>
            </div>

            <div v-if="drafts[member.id]" class="card-body d-flex flex-column gap-3">
              <!-- Pronunciation & Profile Editor -->
              <div>
                <label class="form-label small mb-1" :for="`phonetic-${member.id}`">
                  TTS Pronunciation Spelling
                  <span class="text-secondary">(tested with {{ character.name }})</span>
                </label>
                <div class="input-group input-group-sm">
                  <input
                    :id="`phonetic-${member.id}`"
                    v-model="drafts[member.id].tts_phonetic"
                    type="text"
                    class="form-control"
                    placeholder="e.g. Yur-giss, Dah-noo-teh, Emma"
                  />
                  <button
                    type="button"
                    class="btn btn-outline-primary d-inline-flex align-items-center gap-1"
                    :disabled="testingPronId === member.id"
                    title="Hear how the active character says this spelling"
                    @click="handleTestPronunciation(member.id)"
                  >
                    <span v-if="testingPronId === member.id" class="spinner-border spinner-border-sm" role="status" aria-hidden="true" />
                    <IconVolume v-else :size="15" />
                    <span>Hear</span>
                  </button>
                </div>
                <div class="form-hint">
                  Tip: Try hyphens or English vowel pairs (e.g. <code>Yur-gis</code>, <code>Yoor-giss</code>, <code>Dah-noo-tay</code>, <code>Dah-noo-teh</code>) and click <strong>Hear</strong> before saving.
                </div>
              </div>

              <div class="row g-2">
                <div class="col-6">
                  <label class="form-label small mb-1" :for="`name-${member.id}`">Display Name</label>
                  <input :id="`name-${member.id}`" v-model="drafts[member.id].name" type="text" class="form-control form-control-sm" />
                </div>
                <div class="col-6">
                  <label class="form-label small mb-1" :for="`role-${member.id}`">Role</label>
                  <input :id="`role-${member.id}`" v-model="drafts[member.id].role" type="text" class="form-control form-control-sm" />
                </div>
              </div>

              <div>
                <label class="form-label small mb-1" :for="`forms-${member.id}`">Extra Word Forms (<code>word=phonetic</code>)</label>
                <input
                  :id="`forms-${member.id}`"
                  v-model="drafts[member.id].tts_forms_text"
                  type="text"
                  class="form-control form-control-sm"
                  placeholder="e.g. jurgis=Yur-giss, jurgi=Yur-ghi"
                />
              </div>

              <div>
                <label class="form-label small mb-1" :for="`aliases-${member.id}`">STT Aliases (comma-separated)</label>
                <input
                  :id="`aliases-${member.id}`"
                  v-model="drafts[member.id].stt_aliases_text"
                  type="text"
                  class="form-control form-control-sm"
                  placeholder="Common English STT spellings"
                />
              </div>

              <div>
                <label class="form-label small mb-1" :for="`notes-${member.id}`">Custom Movie Notes (optional)</label>
                <input
                  :id="`notes-${member.id}`"
                  v-model="drafts[member.id].movie_notes"
                  type="text"
                  class="form-control form-control-sm"
                  placeholder="Extra personality cues for this person"
                />
              </div>

              <div class="d-flex justify-content-end">
                <button
                  type="button"
                  class="btn btn-sm btn-primary d-inline-flex align-items-center gap-1"
                  :disabled="savingId === member.id"
                  @click="handleSaveMember(member.id)"
                >
                  <span v-if="savingId === member.id" class="spinner-border spinner-border-sm" role="status" aria-hidden="true" />
                  <IconCheck v-else :size="15" />
                  <span>Save Profile &amp; Pronunciation</span>
                </button>
              </div>

              <hr class="my-1" />

              <!-- Voice Enrollment Section -->
              <div>
                <div class="d-flex align-items-center justify-content-between mb-2">
                  <div class="subheader mb-0">Voiceprint Samples</div>
                  <span class="small text-secondary">5s natural speech</span>
                </div>

                <div class="d-flex flex-wrap gap-2 mb-2">
                  <button
                    type="button"
                    class="btn btn-sm d-inline-flex align-items-center gap-1"
                    :class="recordingTarget === member.id ? 'btn-danger' : 'btn-outline-primary'"
                    :disabled="enrollingId === member.id"
                    @click="toggleMicRecording(member.id, 5)"
                  >
                    <span v-if="enrollingId === member.id" class="spinner-border spinner-border-sm" role="status" aria-hidden="true" />
                    <IconPlayerStop v-else-if="recordingTarget === member.id" :size="15" />
                    <IconMicrophone v-else :size="15" />
                    <span v-if="recordingTarget === member.id">Recording... {{ recordingSecondsLeft }}s</span>
                    <span v-else-if="enrollingId === member.id">Enrolling...</span>
                    <span v-else>Record 5s Clip</span>
                  </button>

                  <label class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1 mb-0">
                    <IconUpload :size="15" />
                    <span>Upload</span>
                    <input
                      type="file"
                      accept=".wav,.mp3,.m4a,.ogg,.flac,.webm,audio/*"
                      class="d-none"
                      :disabled="enrollingId === member.id"
                      @change="handleUploadSampleFile(member.id, $event)"
                    />
                  </label>
                </div>

                <div v-if="recordingTarget === member.id" class="small text-primary mb-2">
                  Speak naturally for 5 seconds, e.g.: <em>"Hey Jarvis, this is {{ member.name }}. How are all the systems looking today?"</em>
                </div>

                <div v-if="member.samples && member.samples.length > 0" class="list-group list-group-flush border rounded">
                  <div
                    v-for="sample in member.samples"
                    :key="sample.id"
                    class="list-group-item py-2 px-2 d-flex align-items-center justify-content-between gap-2"
                  >
                    <div class="small text-truncate">
                      <span class="fw-medium">{{ sample.duration_sec.toFixed(1) }}s</span>
                      <span class="badge bg-secondary-lt ms-1">{{ sample.engine || 'enrolled' }}</span>
                    </div>
                    <div class="d-flex align-items-center gap-1">
                      <button
                        type="button"
                        class="btn btn-sm btn-ghost-secondary btn-icon"
                        title="Play clip"
                        @click="playUrl(sample.url)"
                      >
                        <IconPlayerPlay :size="14" />
                      </button>
                      <button
                        type="button"
                        class="btn btn-sm btn-ghost-danger btn-icon"
                        title="Delete clip"
                        :disabled="deletingSampleKey === `${member.id}:${sample.id}`"
                        @click="handleDeleteSample(member.id, sample.id)"
                      >
                        <IconTrash :size="14" />
                      </button>
                    </div>
                  </div>
                </div>
                <div v-else class="small text-secondary">
                  No voice clips enrolled yet. Record 1–2 clips so assistants automatically recognize {{ member.name }}.
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
