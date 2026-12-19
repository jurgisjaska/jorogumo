<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import {
  IconBolt,
  IconCheck,
  IconCommand,
  IconMoodSmile,
  IconPlayerPlay,
  IconPlus,
  IconRefresh,
  IconTools,
  IconTrash,
  IconVolume,
  IconX,
} from '@tabler/icons-vue'
import { useJorogumo } from '../composables/useJorogumo'
import type { CommandConfig, CommandMatchResult, CommandPhrase } from '../types/jorogumo'

const {
  commands,
  tools,
  emotions,
  states,
  refreshCommands,
  refreshTools,
  addCommand,
  saveCommand,
  setCommandEnabled,
  removeCommand,
  runCommandMatchTest,
} = useJorogumo()

const searchQuery = ref('')
const filterScope = ref<'all' | 'builtin' | 'custom'>('all')
const selectedId = ref<string | null>(null)
const isCreatingNew = ref(false)
const saving = ref(false)
const deleting = ref(false)
const refreshing = ref(false)
const togglingId = ref('')
const formError = ref('')

const testPhraseInput = ref('')
const testingMatch = ref(false)
const matchResult = ref<CommandMatchResult | null>(null)

interface CommandFormState {
  id: string
  name: string
  display_name: string
  description: string
  action_type: string
  is_builtin: boolean
  is_enabled: boolean
  reply_template: string
  target_expression: string
  target_tool_name: string
  phrases: CommandPhrase[]
}

const form = reactive<CommandFormState>({
  id: '',
  name: '',
  display_name: '',
  description: '',
  action_type: 'speak',
  is_builtin: false,
  is_enabled: true,
  reply_template: '',
  target_expression: '',
  target_tool_name: '',
  phrases: [{ phrase: '', match_mode: 'exact' }],
})

const allExpressions = computed(() => [...emotions.value, ...states.value])
const enabledCount = computed(() => commands.value.filter((c) => c.is_enabled).length)
const customCount = computed(() => commands.value.filter((c) => !c.is_builtin).length)
const totalPhrases = computed(() => commands.value.reduce((acc, c) => acc + (c.phrases?.length || 0), 0))
const totalMatches = computed(() => commands.value.reduce((acc, c) => acc + (c.match_count || 0), 0))

const filteredCommands = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return commands.value.filter((item) => {
    if (filterScope.value === 'builtin' && !item.is_builtin) return false
    if (filterScope.value === 'custom' && item.is_builtin) return false
    if (!q) return true
    const inPhrases = (item.phrases ?? []).some((p) => p.phrase.toLowerCase().includes(q))
    return (
      item.name.toLowerCase().includes(q) ||
      item.display_name.toLowerCase().includes(q) ||
      item.description.toLowerCase().includes(q) ||
      inPhrases
    )
  })
})

const selectedCommand = computed<CommandConfig | null>(() => {
  if (isCreatingNew.value || !selectedId.value) return null
  return commands.value.find((c) => c.id === selectedId.value) ?? null
})

function hydrateForm(item: CommandConfig) {
  form.id = item.id
  form.name = item.name
  form.display_name = item.display_name
  form.description = item.description
  form.action_type = item.action_type
  form.is_builtin = item.is_builtin
  form.is_enabled = item.is_enabled
  form.reply_template = item.reply_template ?? ''
  form.target_expression = item.target_expression ?? ''
  form.target_tool_name = item.target_tool_name ?? ''
  form.phrases = (item.phrases ?? []).map((p) => ({
    phrase: p.phrase,
    match_mode: p.match_mode || 'exact',
  }))
  if (form.phrases.length === 0) {
    form.phrases.push({ phrase: '', match_mode: 'exact' })
  }
  formError.value = ''
}

function selectCommand(item: CommandConfig) {
  isCreatingNew.value = false
  selectedId.value = item.id
  hydrateForm(item)
}

function startNewCommand() {
  isCreatingNew.value = true
  selectedId.value = null
  form.id = ''
  form.name = ''
  form.display_name = ''
  form.description = ''
  form.action_type = 'speak'
  form.is_builtin = false
  form.is_enabled = true
  form.reply_template = ''
  form.target_expression = ''
  form.target_tool_name = tools.value[0]?.name ?? ''
  form.phrases = [{ phrase: '', match_mode: 'exact' }]
  formError.value = ''
}

function addPhraseRow() {
  form.phrases.push({ phrase: '', match_mode: 'exact' })
}

function removePhraseRow(index: number) {
  form.phrases.splice(index, 1)
  if (form.phrases.length === 0) {
    form.phrases.push({ phrase: '', match_mode: 'exact' })
  }
}

function buildPayload(): Partial<CommandConfig> {
  return {
    name: form.name.trim().toLowerCase(),
    display_name: form.display_name.trim() || form.name.trim(),
    description: form.description.trim(),
    action_type: form.action_type,
    is_enabled: form.is_enabled,
    reply_template: form.reply_template.trim(),
    target_expression: form.target_expression.trim(),
    target_tool_name: form.action_type === 'run_tool' ? form.target_tool_name.trim() : '',
    phrases: form.phrases
      .map((p) => ({
        phrase: p.phrase.trim().toLowerCase(),
        match_mode: p.match_mode || 'exact',
      }))
      .filter((p) => p.phrase !== ''),
  }
}

async function handleSave() {
  formError.value = ''
  const payload = buildPayload()
  if (!form.is_builtin && !/^[a-z][a-z0-9_]{1,63}$/.test(payload.name ?? '')) {
    formError.value = 'Command identifier must start with a letter and use lowercase letters, numbers, or underscores.'
    return
  }
  if (!payload.phrases || payload.phrases.length === 0) {
    formError.value = 'Add at least one trigger phrase.'
    return
  }
  if (form.action_type === 'speak' && !payload.reply_template) {
    formError.value = 'Spoken reply text is required for Speak commands.'
    return
  }
  if (form.action_type === 'set_expression' && !payload.target_expression) {
    formError.value = 'Select a target expression for Set Expression commands.'
    return
  }
  if (form.action_type === 'run_tool' && !payload.target_tool_name) {
    formError.value = 'Select a tool for Run Tool commands.'
    return
  }

  saving.value = true
  try {
    if (isCreatingNew.value) {
      const created = await addCommand(payload)
      if (created) {
        isCreatingNew.value = false
        selectedId.value = created.id
        hydrateForm(created)
      }
    } else if (form.id) {
      const updated = await saveCommand(form.id, payload)
      if (updated) {
        hydrateForm(updated)
      }
    }
  } finally {
    saving.value = false
  }
}

async function handleQuickToggle(item: CommandConfig, nextEnabled: boolean) {
  if (togglingId.value) return
  togglingId.value = item.id
  try {
    const updated = await setCommandEnabled(item.id, nextEnabled)
    if (updated && selectedId.value === updated.id) {
      form.is_enabled = updated.is_enabled
    }
  } finally {
    togglingId.value = ''
  }
}

async function handleDelete() {
  if (!selectedCommand.value || selectedCommand.value.is_builtin || deleting.value) return
  deleting.value = true
  try {
    const ok = await removeCommand(selectedCommand.value.id, selectedCommand.value.display_name || selectedCommand.value.name)
    if (ok) {
      const first = commands.value[0]
      if (first) {
        selectCommand(first)
      } else {
        startNewCommand()
      }
    }
  } finally {
    deleting.value = false
  }
}

async function handleTestMatch() {
  const input = testPhraseInput.value.trim()
  if (!input || testingMatch.value) return
  testingMatch.value = true
  try {
    matchResult.value = await runCommandMatchTest(input)
  } finally {
    testingMatch.value = false
  }
}

async function handleRefresh() {
  refreshing.value = true
  try {
    await Promise.all([refreshCommands(), refreshTools()])
    if (selectedCommand.value) {
      hydrateForm(selectedCommand.value)
    }
  } finally {
    refreshing.value = false
  }
}

function actionBadgeLabel(actionType: string): string {
  switch (actionType) {
    case 'stop_conversation':
      return 'Stop'
    case 'play_demo':
      return 'Demo'
    case 'switch_character':
      return 'Switch'
    case 'speak':
      return 'Speak'
    case 'set_expression':
      return 'Expression'
    case 'run_tool':
      return 'Run Tool'
    default:
      return actionType
  }
}

function formatLastMatched(iso?: string): string {
  if (!iso) return 'Never'
  try {
    return new Date(iso).toLocaleString([], {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    })
  } catch {
    return iso
  }
}

watch(
  commands,
  (list) => {
    if (isCreatingNew.value) return
    if (!selectedId.value && list.length > 0) {
      selectCommand(list[0])
      return
    }
    if (selectedId.value) {
      const stillThere = list.find((c) => c.id === selectedId.value)
      if (!stillThere && list.length > 0) {
        selectCommand(list[0])
      }
    }
  },
  { immediate: true },
)

onMounted(() => {
  void refreshCommands()
  void refreshTools()
})
</script>

<template>
  <div class="page-header d-print-none">
    <div class="container-xl">
      <div class="row g-2 align-items-center">
        <div class="col">
          <div class="page-pretitle">Instant Pre-LLM Triggers</div>
          <h1 class="page-title">Voice Commands</h1>
        </div>
        <div class="col-auto d-flex gap-2">
          <button
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-1"
            :disabled="refreshing"
            @click="handleRefresh"
          >
            <IconRefresh :size="16" />
            <span>Refresh</span>
          </button>
          <button
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-1"
            @click="startNewCommand"
          >
            <IconPlus :size="16" />
            <span>New Command</span>
          </button>
        </div>
      </div>
    </div>
  </div>

  <div class="page-body">
    <div class="container-xl">
      <!-- KPI Summary Row -->
      <div class="row row-deck row-cards mb-3">
        <div class="col-6 col-lg-3">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Commands</div>
              <div class="h1 mb-0 mt-1">{{ commands.length }}</div>
            </div>
          </div>
        </div>
        <div class="col-6 col-lg-3">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Active</div>
              <div class="h1 mb-0 mt-1 text-green">{{ enabledCount }}</div>
            </div>
          </div>
        </div>
        <div class="col-6 col-lg-3">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Trigger Phrases</div>
              <div class="h1 mb-0 mt-1">{{ totalPhrases }}</div>
            </div>
          </div>
        </div>
        <div class="col-6 col-lg-3">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Total Matches</div>
              <div class="h1 mb-0 mt-1">{{ totalMatches }}</div>
            </div>
          </div>
        </div>
      </div>

      <div class="row row-cards">
        <!-- Left Column: Command Catalog -->
        <div class="col-lg-4">
          <div class="card">
            <div class="card-header">
              <h2 class="card-title mb-0">Command List</h2>
            </div>
            <div class="card-body pb-2">
              <search>
                <div class="mb-2">
                  <label for="commands-search-input" class="visually-hidden">Search commands</label>
                  <input
                    id="commands-search-input"
                    v-model="searchQuery"
                    name="command_search"
                    type="search"
                    class="form-control form-control-sm"
                    placeholder="Filter by name or trigger phrase..."
                    autocorrect="off"
                    autocapitalize="none"
                    spellcheck="false"
                  />
                </div>
                <div class="btn-group w-100" role="group" aria-label="Filter commands by type">
                  <button
                    type="button"
                    class="btn btn-sm"
                    :class="filterScope === 'all' ? 'btn-primary' : 'btn-outline-secondary'"
                    @click="filterScope = 'all'"
                  >
                    All ({{ commands.length }})
                  </button>
                  <button
                    type="button"
                    class="btn btn-sm"
                    :class="filterScope === 'builtin' ? 'btn-primary' : 'btn-outline-secondary'"
                    @click="filterScope = 'builtin'"
                  >
                    Built-in ({{ commands.length - customCount }})
                  </button>
                  <button
                    type="button"
                    class="btn btn-sm"
                    :class="filterScope === 'custom' ? 'btn-primary' : 'btn-outline-secondary'"
                    @click="filterScope = 'custom'"
                  >
                    Custom ({{ customCount }})
                  </button>
                </div>
              </search>
            </div>

            <div class="list-group list-group-flush">
              <div v-if="filteredCommands.length === 0" class="list-group-item text-secondary small py-4 text-center">
                No commands match this filter.
              </div>
              <div
                v-for="item in filteredCommands"
                :key="item.id"
                class="list-group-item list-group-item-action d-flex align-items-start justify-content-between gap-2"
                :class="{ active: !isCreatingNew && selectedId === item.id }"
                style="cursor: pointer"
                @click="selectCommand(item)"
              >
                <div class="min-w-0 flex-fill">
                  <div class="d-flex align-items-center gap-2">
                    <span class="fw-semibold text-truncate">{{ item.display_name || item.name }}</span>
                    <span
                      class="badge badge-sm"
                      :class="
                        !isCreatingNew && selectedId === item.id
                          ? 'bg-white text-primary'
                          : item.is_builtin
                            ? 'bg-indigo-lt text-indigo'
                            : 'bg-teal-lt text-teal'
                      "
                    >
                      {{ actionBadgeLabel(item.action_type) }}
                    </span>
                  </div>
                  <div
                    class="small text-truncate mt-1"
                    :class="!isCreatingNew && selectedId === item.id ? 'text-white-50' : 'text-secondary'"
                  >
                    {{ (item.phrases ?? []).slice(0, 3).map((p) => `"${p.phrase}"`).join(', ') }}
                    <template v-if="(item.phrases?.length ?? 0) > 3">
                      +{{ item.phrases.length - 3 }} more
                    </template>
                  </div>
                  <div
                    class="small mt-1"
                    :class="!isCreatingNew && selectedId === item.id ? 'text-white-50' : 'text-secondary'"
                  >
                    {{ item.match_count }} matches
                  </div>
                </div>

                <div class="form-check form-switch m-0 pt-1" @click.stop>
                  <input
                    :id="`toggle-cmd-${item.id}`"
                    type="checkbox"
                    class="form-check-input"
                    :checked="item.is_enabled"
                    :disabled="togglingId === item.id"
                    :aria-label="`Enable ${item.display_name || item.name}`"
                    @change="handleQuickToggle(item, ($event.target as HTMLInputElement).checked)"
                  />
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Right Column: Command Editor + Phrase Match Tester -->
        <div class="col-lg-8 d-flex flex-column gap-3">
          <div class="card">
            <div class="card-header d-flex flex-wrap align-items-center justify-content-between gap-2">
              <div class="d-flex align-items-center gap-2">
                <span class="avatar avatar-sm bg-indigo-lt text-indigo">
                  <IconCommand :size="18" />
                </span>
                <div>
                  <h2 id="command-editor-heading" class="card-title mb-0">
                    {{ isCreatingNew ? 'Create Instant Command' : form.display_name || form.name }}
                  </h2>
                  <div v-if="!isCreatingNew && selectedCommand" class="small text-secondary">
                    Last matched: {{ formatLastMatched(selectedCommand.last_matched_at) }} · {{ selectedCommand.match_count }} total matches
                  </div>
                </div>
              </div>
              <span class="badge" :class="form.is_enabled ? 'bg-green-lt text-green' : 'bg-secondary-lt'">
                {{ form.is_enabled ? 'Active' : 'Disabled' }}
              </span>
            </div>

            <form aria-labelledby="command-editor-heading" @submit.prevent="handleSave">
              <div class="card-body">
                <div v-if="formError" class="alert alert-danger" role="alert">
                  {{ formError }}
                </div>

                <!-- Action Type Selector (Custom commands only) -->
                <fieldset v-if="!form.is_builtin" class="mb-3">
                  <legend class="form-label mb-2">Action When Matched</legend>
                  <div class="row g-2">
                    <div class="col-sm-4">
                      <label class="form-selectgroup-item flex-fill d-block">
                        <input
                          v-model="form.action_type"
                          type="radio"
                          name="action_type"
                          value="speak"
                          class="form-selectgroup-input"
                        />
                        <span class="form-selectgroup-label d-flex align-items-center p-2 text-start">
                          <IconVolume :size="18" class="me-2 text-azure" />
                          <span>
                            <strong class="d-block">Speak Reply</strong>
                            <span class="small text-secondary">Say a fixed line instantly</span>
                          </span>
                        </span>
                      </label>
                    </div>
                    <div class="col-sm-4">
                      <label class="form-selectgroup-item flex-fill d-block">
                        <input
                          v-model="form.action_type"
                          type="radio"
                          name="action_type"
                          value="set_expression"
                          class="form-selectgroup-input"
                        />
                        <span class="form-selectgroup-label d-flex align-items-center p-2 text-start">
                          <IconMoodSmile :size="18" class="me-2 text-purple" />
                          <span>
                            <strong class="d-block">Set Expression</strong>
                            <span class="small text-secondary">Switch face mood immediately</span>
                          </span>
                        </span>
                      </label>
                    </div>
                    <div class="col-sm-4">
                      <label class="form-selectgroup-item flex-fill d-block">
                        <input
                          v-model="form.action_type"
                          type="radio"
                          name="action_type"
                          value="run_tool"
                          class="form-selectgroup-input"
                        />
                        <span class="form-selectgroup-label d-flex align-items-center p-2 text-start">
                          <IconTools :size="18" class="me-2 text-teal" />
                          <span>
                            <strong class="d-block">Run Tool</strong>
                            <span class="small text-secondary">Trigger any tool in 0 ms</span>
                          </span>
                        </span>
                      </label>
                    </div>
                  </div>
                </fieldset>

                <div class="row g-3 mb-3">
                  <div class="col-md-5">
                    <label for="cmd-name-input" class="form-label required">Command Identifier</label>
                    <input
                      id="cmd-name-input"
                      v-model="form.name"
                      name="name"
                      type="text"
                      class="form-control font-monospace"
                      :disabled="form.is_builtin"
                      required
                      pattern="[a-z][a-z0-9_]{1,63}"
                      autocorrect="off"
                      autocapitalize="none"
                      spellcheck="false"
                      placeholder="e.g. check_disk"
                    />
                  </div>
                  <div class="col-md-7">
                    <label for="cmd-display-name" class="form-label required">Display Name</label>
                    <input
                      id="cmd-display-name"
                      v-model="form.display_name"
                      name="display_name"
                      type="text"
                      class="form-control"
                      required
                      placeholder="e.g. Check Disk Space"
                    />
                  </div>
                </div>

                <div class="mb-3">
                  <label for="cmd-description" class="form-label">Description</label>
                  <textarea
                    id="cmd-description"
                    v-model="form.description"
                    name="description"
                    rows="2"
                    class="form-control"
                    placeholder="What this instant command does."
                  />
                </div>

                <div class="mb-3">
                  <label class="form-check form-switch mb-0">
                    <input
                      id="cmd-enabled-switch"
                      v-model="form.is_enabled"
                      name="is_enabled"
                      type="checkbox"
                      class="form-check-input"
                    />
                    <span class="form-check-label">Intercept matching voice/text input before calling AI</span>
                  </label>
                </div>

                <!-- Action-specific settings -->
                <div v-if="form.action_type === 'run_tool'" class="mb-3">
                  <label for="cmd-target-tool" class="form-label required">Target Tool</label>
                  <select id="cmd-target-tool" v-model="form.target_tool_name" name="target_tool_name" class="form-select" required>
                    <option value="" disabled>Select a registered tool...</option>
                    <option v-for="t in tools" :key="t.id" :value="t.name">
                      {{ t.display_name }} ({{ t.name }})
                    </option>
                  </select>
                </div>

                <div v-if="form.action_type === 'speak' || form.action_type === 'set_expression' || form.action_type === 'run_tool'" class="row g-3 mb-3">
                  <div class="col-md-5">
                    <label for="cmd-target-expression" class="form-label" :class="{ required: form.action_type === 'set_expression' }">
                      Face Expression
                    </label>
                    <select
                      id="cmd-target-expression"
                      v-model="form.target_expression"
                      name="target_expression"
                      class="form-select"
                      :required="form.action_type === 'set_expression'"
                    >
                      <option value="">Auto / Keep current</option>
                      <option v-for="expr in allExpressions" :key="expr.id" :value="expr.id">
                        {{ expr.label }}
                      </option>
                    </select>
                  </div>
                  <div class="col-md-7">
                    <label for="cmd-reply-template" class="form-label" :class="{ required: form.action_type === 'speak' }">
                      Spoken Reply Template
                    </label>
                    <input
                      id="cmd-reply-template"
                      v-model="form.reply_template"
                      name="reply_template"
                      type="text"
                      class="form-control"
                      :required="form.action_type === 'speak'"
                      :placeholder="
                        form.action_type === 'run_tool'
                          ? 'Optional: e.g. Disk status: {{output}}'
                          : form.action_type === 'set_expression'
                            ? 'Optional (leave blank for silent face change)'
                            : 'e.g. You sleep, I watch!'
                      "
                    />
                  </div>
                </div>

                <div v-if="form.action_type === 'play_demo'" class="mb-3">
                  <label for="cmd-demo-override" class="form-label">Custom Demo Script Override (optional)</label>
                  <textarea
                    id="cmd-demo-override"
                    v-model="form.reply_template"
                    name="reply_template"
                    rows="2"
                    class="form-control"
                    placeholder="Leave blank to use each character's Demo script from Character Library."
                  />
                </div>

                <!-- Trigger Phrases Editor -->
                <fieldset class="border rounded p-3">
                  <legend class="float-none w-auto px-2 fs-5 fw-semibold mb-2">Trigger Phrases</legend>
                  <div class="d-flex align-items-center justify-content-between mb-2">
                    <span class="small text-secondary">
                      Leading filler words like <em>"hey"</em>, <em>"please"</em>, and <em>"ok"</em> are stripped automatically.
                    </span>
                    <button type="button" class="btn btn-sm btn-outline-secondary" @click="addPhraseRow">
                      <IconPlus :size="14" class="me-1" />Add phrase
                    </button>
                  </div>

                  <div v-for="(item, idx) in form.phrases" :key="idx" class="row g-2 mb-2 align-items-center">
                    <div class="col-sm-7">
                      <input
                        v-model="item.phrase"
                        :name="`phrase_${idx}`"
                        type="text"
                        class="form-control form-control-sm"
                        placeholder="e.g. stop listening"
                        autocorrect="off"
                        autocapitalize="none"
                        aria-label="Trigger phrase"
                      />
                    </div>
                    <div class="col-sm-4">
                      <select
                        v-model="item.match_mode"
                        :name="`match_mode_${idx}`"
                        class="form-select form-select-sm"
                        aria-label="Match mode"
                      >
                        <option value="exact">Exact match</option>
                        <option value="prefix">Starts with (captures arg)</option>
                        <option value="contains">Contains anywhere</option>
                      </select>
                    </div>
                    <div class="col-sm-1 text-end">
                      <button
                        type="button"
                        class="btn btn-sm btn-icon btn-outline-danger"
                        aria-label="Remove trigger phrase"
                        @click="removePhraseRow(idx)"
                      >
                        <IconX :size="14" />
                      </button>
                    </div>
                  </div>
                </fieldset>
              </div>

              <div class="card-footer d-flex flex-wrap align-items-center justify-content-between gap-2">
                <div>
                  <button
                    v-if="!isCreatingNew && !form.is_builtin"
                    type="button"
                    class="btn btn-outline-danger d-inline-flex align-items-center gap-1"
                    :disabled="deleting"
                    @click="handleDelete"
                  >
                    <IconTrash :size="16" />
                    <span>Delete command</span>
                  </button>
                  <span v-else-if="form.is_builtin" class="small text-secondary">
                    Built-in command — customize trigger phrases or toggle active state.
                  </span>
                </div>

                <div class="d-flex gap-2">
                  <button
                    v-if="isCreatingNew && commands.length > 0"
                    type="button"
                    class="btn btn-outline-secondary"
                    @click="selectCommand(commands[0])"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    class="btn btn-primary d-inline-flex align-items-center gap-1"
                    :disabled="saving"
                  >
                    <IconCheck :size="16" />
                    <span>{{ isCreatingNew ? 'Create command' : 'Save changes' }}</span>
                  </button>
                </div>
              </div>
            </form>
          </div>

          <!-- Live Phrase Match Tester -->
          <div class="card">
            <div class="card-header">
              <h2 id="command-tester-heading" class="card-title mb-0 d-flex align-items-center gap-2">
                <IconBolt :size="18" class="text-yellow" />
                <span>Phrase Match Tester</span>
              </h2>
            </div>
            <form aria-labelledby="command-tester-heading" @submit.prevent="handleTestMatch">
              <div class="card-body">
                <p class="text-secondary small mb-2">
                  Simulate a spoken or typed phrase to verify which command intercepts it before reaching Gemini (dry run — no side effects).
                </p>
                <div class="input-group">
                  <label for="test-phrase-input" class="visually-hidden">Phrase to test</label>
                  <input
                    id="test-phrase-input"
                    v-model="testPhraseInput"
                    name="test_phrase"
                    type="text"
                    class="form-control"
                    placeholder='Try "Hey Rocky, stop!" or "Please switch to TARS"'
                  />
                  <button
                    type="submit"
                    class="btn btn-outline-primary d-inline-flex align-items-center gap-1"
                    :disabled="testingMatch || !testPhraseInput.trim()"
                  >
                    <IconPlayerPlay :size="16" />
                    <span>Test match</span>
                  </button>
                </div>

                <div v-if="matchResult" class="mt-3" role="status" aria-live="polite">
                  <div v-if="matchResult.matched && matchResult.command" class="alert alert-success mb-0">
                    <div class="fw-semibold">
                      Matched: {{ matchResult.command.display_name }}
                      <code class="ms-1">{{ matchResult.command.name }}</code>
                    </div>
                    <div class="small mt-1">
                      Normalized: <code>{{ matchResult.normalized_input }}</code> ·
                      Phrase: <code>{{ matchResult.matched_phrase }}</code> ({{ matchResult.match_mode }})
                      <template v-if="matchResult.argument">
                        · Extracted argument: <code>{{ matchResult.argument }}</code>
                      </template>
                    </div>
                  </div>
                  <div v-else class="alert alert-secondary mb-0">
                    <strong>No command matched</strong> — normalized input <code>{{ matchResult.normalized_input || '(empty)' }}</code> will pass through to the AI assistant.
                  </div>
                </div>
              </div>
            </form>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
