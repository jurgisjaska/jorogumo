<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import {
  IconCheck,
  IconCpu,
  IconPlayerPlay,
  IconPlus,
  IconRefresh,
  IconTerminal2,
  IconTrash,
  IconWorld,
  IconX,
} from '@tabler/icons-vue'
import { useJorogumo } from '../composables/useJorogumo'
import type { ToolConfig, ToolHeader, ToolParameter, ToolTestResult } from '../types/jorogumo'

const {
  tools,
  refreshTools,
  addTool,
  saveTool,
  setToolEnabled,
  removeTool,
  runToolTest,
} = useJorogumo()

const searchQuery = ref('')
const filterScope = ref<'all' | 'builtin' | 'custom'>('all')
const selectedId = ref<string | null>(null)
const isCreatingNew = ref(false)
const saving = ref(false)
const deleting = ref(false)
const refreshing = ref(false)
const togglingId = ref('')
const testing = ref(false)
const formError = ref('')
const testResult = ref<ToolTestResult | null>(null)
const testArgs = reactive<Record<string, string>>({})

interface ToolFormState {
  id: string
  name: string
  display_name: string
  description: string
  category: string
  kind: 'builtin' | 'http' | 'command'
  is_builtin: boolean
  is_enabled: boolean
  http_method: string
  http_url: string
  http_body_template: string
  command_template: string
  timeout_seconds: number
  parameters: ToolParameter[]
  headers: ToolHeader[]
}

const form = reactive<ToolFormState>({
  id: '',
  name: '',
  display_name: '',
  description: '',
  category: 'http',
  kind: 'http',
  is_builtin: false,
  is_enabled: true,
  http_method: 'GET',
  http_url: '',
  http_body_template: '',
  command_template: '',
  timeout_seconds: 10,
  parameters: [],
  headers: [],
})

const enabledCount = computed(() => tools.value.filter((t) => t.is_enabled).length)
const customCount = computed(() => tools.value.filter((t) => !t.is_builtin).length)
const totalCalls = computed(() => tools.value.reduce((acc, t) => acc + (t.call_count || 0), 0))

const filteredTools = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return tools.value.filter((item) => {
    if (filterScope.value === 'builtin' && !item.is_builtin) return false
    if (filterScope.value === 'custom' && item.is_builtin) return false
    if (!q) return true
    return (
      item.name.toLowerCase().includes(q) ||
      item.display_name.toLowerCase().includes(q) ||
      item.description.toLowerCase().includes(q) ||
      item.category.toLowerCase().includes(q)
    )
  })
})

const selectedTool = computed<ToolConfig | null>(() => {
  if (isCreatingNew.value || !selectedId.value) return null
  return tools.value.find((t) => t.id === selectedId.value) ?? null
})

function resetTestArgs(params: ToolParameter[]) {
  for (const k of Object.keys(testArgs)) {
    delete testArgs[k]
  }
  for (const p of params) {
    if (p.name) {
      testArgs[p.name] = p.default_value ?? ''
    }
  }
}

function hydrateForm(item: ToolConfig) {
  form.id = item.id
  form.name = item.name
  form.display_name = item.display_name
  form.description = item.description
  form.category = item.category || (item.is_builtin ? 'system' : 'http')
  form.kind = (item.kind === 'http' || item.kind === 'command' ? item.kind : 'builtin')
  form.is_builtin = item.is_builtin
  form.is_enabled = item.is_enabled
  form.http_method = item.http_method || 'GET'
  form.http_url = item.http_url || ''
  form.http_body_template = item.http_body_template || ''
  form.command_template = item.command_template || ''
  form.timeout_seconds = item.timeout_seconds || 10
  form.parameters = (item.parameters ?? []).map((p) => ({
    name: p.name,
    type: p.type || 'string',
    description: p.description ?? '',
    required: Boolean(p.required),
    default_value: p.default_value ?? '',
  }))
  form.headers = (item.headers ?? []).map((h) => ({
    name: h.name,
    value: h.value,
  }))
  formError.value = ''
  testResult.value = null
  resetTestArgs(form.parameters)
}

function selectTool(item: ToolConfig) {
  isCreatingNew.value = false
  selectedId.value = item.id
  hydrateForm(item)
}

function startNewTool() {
  isCreatingNew.value = true
  selectedId.value = null
  form.id = ''
  form.name = ''
  form.display_name = ''
  form.description = ''
  form.category = 'http'
  form.kind = 'http'
  form.is_builtin = false
  form.is_enabled = true
  form.http_method = 'GET'
  form.http_url = ''
  form.http_body_template = ''
  form.command_template = ''
  form.timeout_seconds = 10
  form.parameters = []
  form.headers = []
  formError.value = ''
  testResult.value = null
  resetTestArgs([])
}

function addParameterRow() {
  form.parameters.push({
    name: '',
    type: 'string',
    description: '',
    required: false,
    default_value: '',
  })
}

function removeParameterRow(index: number) {
  form.parameters.splice(index, 1)
}

function addHeaderRow() {
  form.headers.push({ name: '', value: '' })
}

function removeHeaderRow(index: number) {
  form.headers.splice(index, 1)
}

function buildPayload(): Partial<ToolConfig> {
  return {
    name: form.name.trim().toLowerCase(),
    display_name: form.display_name.trim() || form.name.trim(),
    description: form.description.trim(),
    category: form.category.trim() || (form.kind === 'http' ? 'http' : form.kind === 'command' ? 'command' : 'system'),
    kind: form.kind,
    is_enabled: form.is_enabled,
    http_method: form.kind === 'http' ? form.http_method : '',
    http_url: form.kind === 'http' ? form.http_url.trim() : '',
    http_body_template: form.kind === 'http' ? form.http_body_template : '',
    command_template: form.kind === 'command' ? form.command_template.trim() : '',
    timeout_seconds: Number(form.timeout_seconds) || 10,
    parameters: form.is_builtin
      ? []
      : form.parameters
          .map((p) => ({
            name: p.name.trim(),
            type: p.type || 'string',
            description: (p.description ?? '').trim(),
            required: Boolean(p.required),
            default_value: p.default_value ?? '',
          }))
          .filter((p) => p.name !== ''),
    headers: form.kind === 'http'
      ? form.headers
          .map((h) => ({ name: h.name.trim(), value: h.value }))
          .filter((h) => h.name !== '')
      : [],
  }
}

async function handleSave() {
  formError.value = ''
  if (!form.is_builtin && !/^[a-z][a-z0-9_]{1,63}$/.test(form.name.trim().toLowerCase())) {
    formError.value = 'Tool identifier must start with a letter and use lowercase letters, numbers, or underscores.'
    return
  }
  if (!form.description.trim()) {
    formError.value = 'Description is required so the assistant knows when to call this tool.'
    return
  }
  if (!form.is_builtin && form.kind === 'http' && !form.http_url.trim()) {
    formError.value = 'HTTP URL is required for HTTP webhook tools.'
    return
  }
  if (!form.is_builtin && form.kind === 'command' && !form.command_template.trim()) {
    formError.value = 'Command template is required for host command tools.'
    return
  }

  saving.value = true
  try {
    const payload = buildPayload()
    if (isCreatingNew.value) {
      const created = await addTool(payload)
      if (created) {
        isCreatingNew.value = false
        selectedId.value = created.id
        hydrateForm(created)
      }
    } else if (form.id) {
      const updated = await saveTool(form.id, payload)
      if (updated) {
        hydrateForm(updated)
      }
    }
  } finally {
    saving.value = false
  }
}

async function handleQuickToggle(item: ToolConfig, nextEnabled: boolean) {
  if (togglingId.value) return
  togglingId.value = item.id
  try {
    const updated = await setToolEnabled(item.id, nextEnabled)
    if (updated && selectedId.value === updated.id) {
      form.is_enabled = updated.is_enabled
    }
  } finally {
    togglingId.value = ''
  }
}

async function handleDelete() {
  if (!selectedTool.value || selectedTool.value.is_builtin || deleting.value) return
  deleting.value = true
  try {
    const ok = await removeTool(selectedTool.value.id, selectedTool.value.display_name || selectedTool.value.name)
    if (ok) {
      const first = tools.value[0]
      if (first) {
        selectTool(first)
      } else {
        startNewTool()
      }
    }
  } finally {
    deleting.value = false
  }
}

async function handleTestRun() {
  if (!selectedTool.value || testing.value) return
  testing.value = true
  testResult.value = null
  try {
    const args: Record<string, unknown> = {}
    for (const p of selectedTool.value.parameters ?? []) {
      const raw = testArgs[p.name] ?? ''
      if (p.type === 'number' && raw !== '') {
        const parsed = Number(raw)
        args[p.name] = Number.isNaN(parsed) ? raw : parsed
      } else if (p.type === 'boolean') {
        args[p.name] = raw === 'true' || raw === '1'
      } else if (raw !== '') {
        args[p.name] = raw
      }
    }
    testResult.value = await runToolTest(selectedTool.value.id, args)
  } finally {
    testing.value = false
  }
}

async function handleRefresh() {
  refreshing.value = true
  try {
    await refreshTools()
    if (selectedTool.value) {
      hydrateForm(selectedTool.value)
    }
  } finally {
    refreshing.value = false
  }
}

function formatLastCalled(iso?: string): string {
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

function kindBadgeLabel(kind: string): string {
  if (kind === 'http') return 'HTTP'
  if (kind === 'command') return 'Command'
  return 'Built-in'
}

watch(
  tools,
  (list) => {
    if (isCreatingNew.value) return
    if (!selectedId.value && list.length > 0) {
      selectTool(list[0])
      return
    }
    if (selectedId.value) {
      const stillThere = list.find((t) => t.id === selectedId.value)
      if (!stillThere && list.length > 0) {
        selectTool(list[0])
      }
    }
  },
  { immediate: true },
)

onMounted(() => {
  void refreshTools()
})
</script>

<template>
  <div class="page-header d-print-none">
    <div class="container-xl">
      <div class="row g-2 align-items-center">
        <div class="col">
          <div class="page-pretitle">Assistant Capabilities</div>
          <h1 class="page-title">Tools</h1>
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
            @click="startNewTool"
          >
            <IconPlus :size="16" />
            <span>New Tool</span>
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
              <div class="subheader">Registered Tools</div>
              <div class="h1 mb-0 mt-1">{{ tools.length }}</div>
            </div>
          </div>
        </div>
        <div class="col-6 col-lg-3">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Enabled for AI</div>
              <div class="h1 mb-0 mt-1 text-green">{{ enabledCount }}</div>
            </div>
          </div>
        </div>
        <div class="col-6 col-lg-3">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Custom Tools</div>
              <div class="h1 mb-0 mt-1">{{ customCount }}</div>
            </div>
          </div>
        </div>
        <div class="col-6 col-lg-3">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Total Calls</div>
              <div class="h1 mb-0 mt-1">{{ totalCalls }}</div>
            </div>
          </div>
        </div>
      </div>

      <div class="row row-cards">
        <!-- Left Column: Tool Catalog -->
        <div class="col-lg-4">
          <div class="card">
            <div class="card-header">
              <h2 class="card-title mb-0">Tool Registry</h2>
            </div>
            <div class="card-body pb-2">
              <search>
                <div class="mb-2">
                  <label for="tools-search-input" class="visually-hidden">Search tools</label>
                  <input
                    id="tools-search-input"
                    v-model="searchQuery"
                    name="tool_search"
                    type="search"
                    class="form-control form-control-sm"
                    placeholder="Filter tools by name or description..."
                    autocorrect="off"
                    autocapitalize="none"
                    spellcheck="false"
                  />
                </div>
                <div class="btn-group w-100" role="group" aria-label="Filter tools by type">
                  <button
                    type="button"
                    class="btn btn-sm"
                    :class="filterScope === 'all' ? 'btn-primary' : 'btn-outline-secondary'"
                    @click="filterScope = 'all'"
                  >
                    All ({{ tools.length }})
                  </button>
                  <button
                    type="button"
                    class="btn btn-sm"
                    :class="filterScope === 'builtin' ? 'btn-primary' : 'btn-outline-secondary'"
                    @click="filterScope = 'builtin'"
                  >
                    Built-in ({{ tools.length - customCount }})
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
              <div v-if="filteredTools.length === 0" class="list-group-item text-secondary small py-4 text-center">
                No tools match this filter.
              </div>
              <div
                v-for="item in filteredTools"
                :key="item.id"
                class="list-group-item list-group-item-action d-flex align-items-start justify-content-between gap-2"
                :class="{ active: !isCreatingNew && selectedId === item.id }"
                style="cursor: pointer"
                @click="selectTool(item)"
              >
                <div class="min-w-0 flex-fill">
                  <div class="d-flex align-items-center gap-2">
                    <span class="fw-semibold text-truncate">{{ item.display_name || item.name }}</span>
                    <span
                      class="badge badge-sm"
                      :class="
                        !isCreatingNew && selectedId === item.id
                          ? 'bg-white text-primary'
                          : item.kind === 'http'
                            ? 'bg-azure-lt text-azure'
                            : item.kind === 'command'
                              ? 'bg-orange-lt text-orange'
                              : 'bg-secondary-lt'
                      "
                    >
                      {{ kindBadgeLabel(item.kind) }}
                    </span>
                  </div>
                  <div
                    class="small font-monospace text-truncate mt-1"
                    :class="!isCreatingNew && selectedId === item.id ? 'text-white-50' : 'text-secondary'"
                  >
                    {{ item.name }}
                  </div>
                  <div
                    class="small mt-1 d-flex align-items-center gap-2"
                    :class="!isCreatingNew && selectedId === item.id ? 'text-white-50' : 'text-secondary'"
                  >
                    <span>{{ item.call_count }} calls</span>
                    <span v-if="item.last_error" class="badge badge-sm bg-red-lt text-red">Error</span>
                  </div>
                </div>

                <div class="form-check form-switch m-0 pt-1" @click.stop>
                  <input
                    :id="`toggle-tool-${item.id}`"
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

        <!-- Right Column: Tool Configuration + Live Test Runner -->
        <div class="col-lg-8 d-flex flex-column gap-3">
          <div class="card">
            <div class="card-header d-flex flex-wrap align-items-center justify-content-between gap-2">
              <div class="d-flex align-items-center gap-2">
                <span class="avatar avatar-sm bg-primary-lt text-primary">
                  <IconWorld v-if="form.kind === 'http'" :size="18" />
                  <IconTerminal2 v-else-if="form.kind === 'command'" :size="18" />
                  <IconCpu v-else :size="18" />
                </span>
                <div>
                  <h2 id="tool-editor-heading" class="card-title mb-0">
                    {{ isCreatingNew ? 'Create Custom Tool' : form.display_name || form.name }}
                  </h2>
                  <div v-if="!isCreatingNew && selectedTool" class="small text-secondary">
                    Last called: {{ formatLastCalled(selectedTool.last_called_at) }} · {{ selectedTool.call_count }} total invocations
                  </div>
                </div>
              </div>
              <span class="badge" :class="form.is_enabled ? 'bg-green-lt text-green' : 'bg-secondary-lt'">
                {{ form.is_enabled ? 'Enabled for AI' : 'Disabled' }}
              </span>
            </div>

            <form aria-labelledby="tool-editor-heading" @submit.prevent="handleSave">
              <div class="card-body">
                <div v-if="formError" class="alert alert-danger" role="alert">
                  {{ formError }}
                </div>

                <div v-if="!isCreatingNew && selectedTool?.last_error" class="alert alert-warning py-2" role="status">
                  <strong>Last execution error:</strong> <code>{{ selectedTool.last_error }}</code>
                </div>

                <!-- Kind Selector (Custom tools only) -->
                <fieldset v-if="!form.is_builtin" class="mb-3">
                  <legend class="form-label mb-2">Execution Type</legend>
                  <div class="row g-2">
                    <div class="col-sm-6">
                      <label class="form-selectgroup-item flex-fill d-block">
                        <input
                          v-model="form.kind"
                          type="radio"
                          name="tool_kind"
                          value="http"
                          class="form-selectgroup-input"
                        />
                        <span class="form-selectgroup-label d-flex align-items-center p-2 text-start">
                          <IconWorld :size="18" class="me-2 text-azure" />
                          <span>
                            <strong class="d-block">HTTP Webhook / API</strong>
                            <span class="small text-secondary">Call local or web REST endpoints (e.g. Home Assistant)</span>
                          </span>
                        </span>
                      </label>
                    </div>
                    <div class="col-sm-6">
                      <label class="form-selectgroup-item flex-fill d-block">
                        <input
                          v-model="form.kind"
                          type="radio"
                          name="tool_kind"
                          value="command"
                          class="form-selectgroup-input"
                        />
                        <span class="form-selectgroup-label d-flex align-items-center p-2 text-start">
                          <IconTerminal2 :size="18" class="me-2 text-orange" />
                          <span>
                            <strong class="d-block">Host Command</strong>
                            <span class="small text-secondary">Run a shell command on the Brain machine</span>
                          </span>
                        </span>
                      </label>
                    </div>
                  </div>
                </fieldset>

                <div class="row g-3 mb-3">
                  <div class="col-md-5">
                    <label for="tool-name-input" class="form-label required">Tool Identifier</label>
                    <input
                      id="tool-name-input"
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
                      aria-describedby="tool-name-help"
                      placeholder="e.g. office_lights"
                    />
                    <div id="tool-name-help" class="form-hint">
                      Lowercase letters, numbers, and underscores sent to the LLM.
                    </div>
                  </div>

                  <div class="col-md-5">
                    <label for="tool-display-name" class="form-label required">Display Name</label>
                    <input
                      id="tool-display-name"
                      v-model="form.display_name"
                      name="display_name"
                      type="text"
                      class="form-control"
                      required
                      placeholder="e.g. Office Lights"
                    />
                  </div>

                  <div class="col-md-2">
                    <label for="tool-timeout" class="form-label">Timeout (s)</label>
                    <input
                      id="tool-timeout"
                      v-model.number="form.timeout_seconds"
                      name="timeout_seconds"
                      type="number"
                      min="1"
                      max="120"
                      class="form-control"
                    />
                  </div>
                </div>

                <div class="mb-3">
                  <label for="tool-description" class="form-label required">Description &amp; LLM Instructions</label>
                  <textarea
                    id="tool-description"
                    v-model="form.description"
                    name="description"
                    rows="2"
                    class="form-control"
                    required
                    aria-describedby="tool-description-help"
                    placeholder="Explain clearly when the assistant should call this tool and what it returns."
                  />
                  <div id="tool-description-help" class="form-hint">
                    Sent directly to Gemini/LLM tool definitions. Clear descriptions improve tool calling accuracy.
                  </div>
                </div>

                <div class="row g-3 mb-3 align-items-center">
                  <div class="col-md-6">
                    <label for="tool-category" class="form-label">Category</label>
                    <input
                      id="tool-category"
                      v-model="form.category"
                      name="category"
                      type="text"
                      class="form-control"
                      autocorrect="off"
                      autocapitalize="none"
                      placeholder="system, smart-home, http, media..."
                    />
                  </div>
                  <div class="col-md-6 pt-md-4">
                    <label class="form-check form-switch mb-0">
                      <input
                        id="tool-enabled-switch"
                        v-model="form.is_enabled"
                        name="is_enabled"
                        type="checkbox"
                        class="form-check-input"
                      />
                      <span class="form-check-label">Expose this tool to the active AI assistant</span>
                    </label>
                  </div>
                </div>

                <!-- HTTP Tool Configuration -->
                <fieldset v-if="!form.is_builtin && form.kind === 'http'" class="border rounded p-3 mb-3">
                  <legend class="float-none w-auto px-2 fs-5 fw-semibold mb-2">HTTP Request</legend>
                  <div class="row g-2 mb-3">
                    <div class="col-sm-3">
                      <label for="tool-http-method" class="form-label">Method</label>
                      <select id="tool-http-method" v-model="form.http_method" name="http_method" class="form-select">
                        <option value="GET">GET</option>
                        <option value="POST">POST</option>
                        <option value="PUT">PUT</option>
                        <option value="PATCH">PATCH</option>
                        <option value="DELETE">DELETE</option>
                      </select>
                    </div>
                    <div class="col-sm-9">
                      <label for="tool-http-url" class="form-label required">URL Template</label>
                      <input
                        id="tool-http-url"
                        v-model="form.http_url"
                        name="http_url"
                        type="url"
                        class="form-control font-monospace"
                        required
                        autocorrect="off"
                        autocapitalize="none"
                        spellcheck="false"
                        placeholder="http://homeassistant.local:8123/api/webhook/{{hook}}"
                      />
                    </div>
                  </div>

                  <div v-if="form.http_method !== 'GET'" class="mb-3">
                    <label for="tool-http-body" class="form-label">Body Template</label>
                    <textarea
                      id="tool-http-body"
                      v-model="form.http_body_template"
                      name="http_body_template"
                      rows="3"
                      class="form-control font-monospace"
                      autocorrect="off"
                      autocapitalize="none"
                      spellcheck="false"
                      placeholder='{"state": "{{state}}"}'
                    />
                    <div class="form-hint">Use <code>&#123;&#123;param_name&#125;&#125;</code> placeholders to inject parameter values.</div>
                  </div>

                  <div>
                    <div class="d-flex align-items-center justify-content-between mb-2">
                      <span class="form-label mb-0">HTTP Headers</span>
                      <button type="button" class="btn btn-sm btn-outline-secondary" @click="addHeaderRow">
                        <IconPlus :size="14" class="me-1" />Add header
                      </button>
                    </div>
                    <div v-if="form.headers.length === 0" class="small text-secondary">
                      No custom headers configured.
                    </div>
                    <div v-for="(header, idx) in form.headers" :key="idx" class="row g-2 mb-2 align-items-center">
                      <div class="col-sm-4">
                        <input
                          v-model="header.name"
                          :name="`header_name_${idx}`"
                          type="text"
                          class="form-control form-control-sm font-monospace"
                          placeholder="Authorization"
                          autocorrect="off"
                          autocapitalize="none"
                          spellcheck="false"
                          aria-label="Header name"
                        />
                      </div>
                      <div class="col-sm-7">
                        <input
                          v-model="header.value"
                          :name="`header_value_${idx}`"
                          type="text"
                          class="form-control form-control-sm font-monospace"
                          placeholder="Bearer ..."
                          autocorrect="off"
                          autocapitalize="none"
                          spellcheck="false"
                          aria-label="Header value"
                        />
                      </div>
                      <div class="col-sm-1 text-end">
                        <button
                          type="button"
                          class="btn btn-sm btn-icon btn-outline-danger"
                          aria-label="Remove header"
                          @click="removeHeaderRow(idx)"
                        >
                          <IconX :size="14" />
                        </button>
                      </div>
                    </div>
                  </div>
                </fieldset>

                <!-- Command Tool Configuration -->
                <fieldset v-if="!form.is_builtin && form.kind === 'command'" class="border rounded p-3 mb-3">
                  <legend class="float-none w-auto px-2 fs-5 fw-semibold mb-2">Host Command</legend>
                  <label for="tool-command-template" class="form-label required">Shell Command Template</label>
                  <textarea
                    id="tool-command-template"
                    v-model="form.command_template"
                    name="command_template"
                    rows="2"
                    class="form-control font-monospace"
                    required
                    autocorrect="off"
                    autocapitalize="none"
                    spellcheck="false"
                    aria-describedby="tool-command-help"
                    placeholder="e.g. pmset -g batt"
                  />
                  <div id="tool-command-help" class="form-hint">
                    Executed on the Brain host via <code>/bin/sh -c</code>. Any <code>&#123;&#123;param&#125;&#125;</code> values are automatically shell-quoted.
                  </div>
                </fieldset>

                <!-- Parameters Editor (Custom tools only) -->
                <fieldset v-if="!form.is_builtin" class="border rounded p-3">
                  <legend class="float-none w-auto px-2 fs-5 fw-semibold mb-2">Parameters (LLM Arguments)</legend>
                  <div class="d-flex align-items-center justify-content-between mb-2">
                    <span class="small text-secondary">
                      Define typed arguments the assistant can pass via <code>&#123;&#123;name&#125;&#125;</code>.
                    </span>
                    <button type="button" class="btn btn-sm btn-outline-secondary" @click="addParameterRow">
                      <IconPlus :size="14" class="me-1" />Add parameter
                    </button>
                  </div>

                  <div v-if="form.parameters.length === 0" class="small text-secondary">
                    This tool takes no input arguments.
                  </div>

                  <div v-for="(param, idx) in form.parameters" :key="idx" class="border rounded p-2 mb-2">
                    <div class="row g-2 align-items-center">
                      <div class="col-sm-3">
                        <input
                          v-model="param.name"
                          :name="`param_name_${idx}`"
                          type="text"
                          class="form-control form-control-sm font-monospace"
                          placeholder="param_name"
                          autocorrect="off"
                          autocapitalize="none"
                          spellcheck="false"
                          aria-label="Parameter name"
                        />
                      </div>
                      <div class="col-sm-2">
                        <select v-model="param.type" :name="`param_type_${idx}`" class="form-select form-select-sm" aria-label="Parameter type">
                          <option value="string">string</option>
                          <option value="number">number</option>
                          <option value="boolean">boolean</option>
                        </select>
                      </div>
                      <div class="col-sm-4">
                        <input
                          v-model="param.description"
                          :name="`param_desc_${idx}`"
                          type="text"
                          class="form-control form-control-sm"
                          placeholder="What this argument means"
                          aria-label="Parameter description"
                        />
                      </div>
                      <div class="col-sm-2">
                        <input
                          v-model="param.default_value"
                          :name="`param_default_${idx}`"
                          type="text"
                          class="form-control form-control-sm"
                          placeholder="Default"
                          aria-label="Default value"
                        />
                      </div>
                      <div class="col-sm-1 text-end">
                        <button
                          type="button"
                          class="btn btn-sm btn-icon btn-outline-danger"
                          aria-label="Remove parameter"
                          @click="removeParameterRow(idx)"
                        >
                          <IconX :size="14" />
                        </button>
                      </div>
                    </div>
                    <label class="form-check form-check-inline mt-2 mb-0 small">
                      <input v-model="param.required" type="checkbox" class="form-check-input" />
                      <span class="form-check-label">Required</span>
                    </label>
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
                    <span>Delete tool</span>
                  </button>
                  <span v-else-if="form.is_builtin" class="small text-secondary">
                    Built-in Go tool — edit description/timeout or toggle visibility for AI.
                  </span>
                </div>

                <div class="d-flex gap-2">
                  <button
                    v-if="isCreatingNew && tools.length > 0"
                    type="button"
                    class="btn btn-outline-secondary"
                    @click="selectTool(tools[0])"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    class="btn btn-primary d-inline-flex align-items-center gap-1"
                    :disabled="saving"
                  >
                    <IconCheck :size="16" />
                    <span>{{ isCreatingNew ? 'Create tool' : 'Save changes' }}</span>
                  </button>
                </div>
              </div>
            </form>
          </div>

          <!-- Live Test Runner Card -->
          <div v-if="!isCreatingNew && selectedTool" class="card">
            <div class="card-header">
              <h2 id="tool-test-heading" class="card-title mb-0">Live Test Runner</h2>
            </div>
            <form aria-labelledby="tool-test-heading" @submit.prevent="handleTestRun">
              <div class="card-body">
                <p class="text-secondary small mb-3">
                  Execute <code>{{ selectedTool.name }}</code> directly on the Brain to verify output and latency (works even when disabled for AI).
                </p>

                <div v-if="(selectedTool.parameters?.length ?? 0) > 0" class="row g-2 mb-3">
                  <div v-for="param in selectedTool.parameters" :key="param.name" class="col-md-6">
                    <label :for="`test-arg-${param.name}`" class="form-label small" :class="{ required: param.required }">
                      <code>{{ param.name }}</code> ({{ param.type }})
                    </label>
                    <input
                      :id="`test-arg-${param.name}`"
                      v-model="testArgs[param.name]"
                      :name="`test_${param.name}`"
                      type="text"
                      class="form-control form-control-sm"
                      :placeholder="param.description || param.default_value || ''"
                      autocorrect="off"
                      autocapitalize="none"
                      spellcheck="false"
                    />
                  </div>
                </div>

                <button
                  type="submit"
                  class="btn btn-outline-primary d-inline-flex align-items-center gap-1"
                  :disabled="testing"
                >
                  <IconPlayerPlay :size="16" />
                  <span>{{ testing ? 'Running...' : 'Run test' }}</span>
                </button>

                <div v-if="testResult" class="mt-3" role="status" aria-live="polite">
                  <div class="d-flex align-items-center gap-2 mb-2">
                    <span class="badge" :class="testResult.success ? 'bg-green-lt text-green' : 'bg-red-lt text-red'">
                      {{ testResult.success ? 'Success' : 'Failed' }}
                    </span>
                    <span class="small text-secondary font-monospace">{{ testResult.latency_ms }} ms</span>
                  </div>
                  <pre class="bg-dark text-white rounded p-3 mb-0 small" style="white-space: pre-wrap; max-height: 220px; overflow: auto">{{ testResult.success ? testResult.output : testResult.error }}</pre>
                </div>
              </div>
            </form>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
