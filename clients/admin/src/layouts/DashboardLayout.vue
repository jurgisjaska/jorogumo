<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import {
  IconAdjustments,
  IconCommand,
  IconDevices,
  IconExternalLink,
  IconMoon,
  IconPlayerStop,
  IconRobot,
  IconSun,
  IconTools,
  IconUsers,
  IconVolume,
} from '@tabler/icons-vue'
import { useJorogumo } from '../composables/useJorogumo'
import { apiUrl } from '../services/api'

const route = useRoute()
const {
  character,
  characters,
  snapshot,
  devices,
  tools,
  commands,
  connected,
  errorMessage,
  selectedTargetDeviceId,
  toasts,
  startSync,
  stopSync,
  resolveTargetName,
  selectCharacter,
  stopSpeaking,
  dismissToast,
} = useJorogumo()

const switchingCharacter = ref(false)

async function handleQuickSwitch(event: Event) {
  const target = event.target as HTMLSelectElement
  const nextId = target.value
  if (!nextId || nextId === character.value.id || switchingCharacter.value) return
  switchingCharacter.value = true
  try {
    await selectCharacter(nextId, { greet: false })
  } finally {
    switchingCharacter.value = false
  }
}

const theme = ref<'light' | 'dark'>('light')

function applyTheme(next: 'light' | 'dark') {
  theme.value = next
  document.documentElement.setAttribute('data-bs-theme', next)
  try {
    localStorage.setItem('jorogumo_admin_theme', next)
  } catch {
    // Ignore storage errors
  }
}

function toggleTheme() {
  applyTheme(theme.value === 'dark' ? 'light' : 'dark')
}

onMounted(() => {
  startSync()
  let initial: 'light' | 'dark' = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  try {
    const saved = localStorage.getItem('jorogumo_admin_theme')
    if (saved === 'light' || saved === 'dark') {
      initial = saved
    }
  } catch {
    // Ignore
  }
  applyTheme(initial)
})

onUnmounted(() => {
  stopSync()
})
</script>

<template>
  <div class="page">
    <!-- Tabler Top Brand & Status Bar -->
    <header class="navbar navbar-expand-md d-print-none">
      <div class="container-xl">
        <RouterLink to="/" class="navbar-brand navbar-brand-autodark d-flex align-items-center gap-2 me-3">
          <span class="avatar avatar-sm bg-primary text-white">
            <IconRobot :size="20" stroke-width="1.75" />
          </span>
          <span class="fw-bold">Jorogumo</span>
        </RouterLink>

        <div class="d-none d-sm-flex flex-wrap align-items-center gap-2">
          <span class="badge" :class="connected ? 'bg-green-lt text-green' : 'bg-yellow-lt text-yellow'">
            <span class="status-dot me-1" :class="connected ? 'status-dot-animated bg-green' : 'bg-yellow'" />
            {{ connected ? 'Brain Live' : 'Reconnecting' }}
          </span>
          <span class="badge bg-azure-lt text-azure text-capitalize">
            {{ character.expression }}<template v-if="character.speaking && character.expression !== 'speaking'"> · talking</template>
          </span>
          <span class="badge bg-purple-lt text-purple d-none d-md-inline-flex">
            Target: {{ resolveTargetName(selectedTargetDeviceId) }}
          </span>
          <span
            v-if="snapshot?.active_speaker?.name"
            class="badge bg-green-lt text-green d-none d-lg-inline-flex"
          >
            Speaker: {{ snapshot.active_speaker.name }}
          </span>
        </div>

        <div class="navbar-nav flex-row ms-auto align-items-center gap-2">
          <a
            :href="apiUrl('/device')"
            target="_blank"
            rel="noopener"
            class="btn btn-sm btn-outline-secondary d-none d-md-inline-flex align-items-center gap-1"
          >
            <IconExternalLink :size="15" stroke-width="1.75" />
            <span>Device Face</span>
          </a>

          <button
            type="button"
            class="btn btn-sm btn-outline-danger d-inline-flex align-items-center gap-1"
            @click="stopSpeaking()"
          >
            <IconPlayerStop :size="15" stroke-width="2" />
            <span>Stop voice</span>
          </button>

          <button
            type="button"
            class="btn btn-sm btn-icon btn-ghost-secondary"
            :aria-label="theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'"
            @click="toggleTheme"
          >
            <IconSun v-if="theme === 'dark'" :size="18" stroke-width="1.75" />
            <IconMoon v-else :size="18" stroke-width="1.75" />
          </button>
        </div>
      </div>
    </header>

    <!-- Tabler Always-Visible Horizontal Section Navigation -->
    <nav class="navbar-expand d-print-none" aria-label="Primary navigation">
      <div class="navbar">
        <div class="container-xl">
          <ul class="navbar-nav flex-row flex-nowrap overflow-auto gap-1">
            <li class="nav-item" :class="{ active: route.name === 'control' }">
              <RouterLink to="/" class="nav-link" :class="{ active: route.name === 'control' }">
                <span class="nav-link-icon d-inline-block">
                  <IconVolume :size="18" stroke-width="1.75" />
                </span>
                <span class="nav-link-title">Control &amp; Speech</span>
              </RouterLink>
            </li>

            <li class="nav-item" :class="{ active: route.name === 'character' }">
              <RouterLink to="/character" class="nav-link" :class="{ active: route.name === 'character' }">
                <span class="nav-link-icon d-inline-block">
                  <IconAdjustments :size="18" stroke-width="1.75" />
                </span>
                <span class="nav-link-title">Character Library</span>
                <span class="badge badge-sm bg-secondary-lt ms-2">{{ characters.length }}</span>
              </RouterLink>
            </li>

            <li class="nav-item" :class="{ active: route.name === 'family' }">
              <RouterLink to="/family" class="nav-link" :class="{ active: route.name === 'family' }">
                <span class="nav-link-icon d-inline-block">
                  <IconUsers :size="18" stroke-width="1.75" />
                </span>
                <span class="nav-link-title">Family &amp; Voices</span>
                <span
                  v-if="snapshot?.household?.length"
                  class="badge badge-sm ms-2"
                  :class="snapshot?.voice_id_ready ? 'bg-green-lt text-green' : 'bg-secondary-lt'"
                >
                  {{ snapshot.household.filter((m) => m.enrolled).length }}/{{ snapshot.household.length }}
                </span>
              </RouterLink>
            </li>

            <li class="nav-item" :class="{ active: route.name === 'commands' }">
              <RouterLink to="/commands" class="nav-link" :class="{ active: route.name === 'commands' }">
                <span class="nav-link-icon d-inline-block">
                  <IconCommand :size="18" stroke-width="1.75" />
                </span>
                <span class="nav-link-title">Commands</span>
                <span class="badge badge-sm bg-indigo-lt text-indigo ms-2">
                  {{ commands.filter((c) => c.is_enabled).length }}/{{ commands.length }}
                </span>
              </RouterLink>
            </li>

            <li class="nav-item" :class="{ active: route.name === 'tools' }">
              <RouterLink to="/tools" class="nav-link" :class="{ active: route.name === 'tools' }">
                <span class="nav-link-icon d-inline-block">
                  <IconTools :size="18" stroke-width="1.75" />
                </span>
                <span class="nav-link-title">Tools</span>
                <span class="badge badge-sm bg-teal-lt text-teal ms-2">
                  {{ tools.filter((t) => t.is_enabled).length }}/{{ tools.length }}
                </span>
              </RouterLink>
            </li>

            <li class="nav-item" :class="{ active: route.name === 'devices' }">
              <RouterLink to="/devices" class="nav-link" :class="{ active: route.name === 'devices' }">
                <span class="nav-link-icon d-inline-block">
                  <IconDevices :size="18" stroke-width="1.75" />
                </span>
                <span class="nav-link-title">Devices</span>
                <span class="badge badge-sm bg-primary-lt text-primary ms-2">{{ devices.length }}</span>
              </RouterLink>
            </li>
          </ul>

          <div class="ms-auto d-none d-lg-flex align-items-center gap-3 small text-secondary">
            <div class="d-flex align-items-center gap-2">
              <label for="header-character-select" class="mb-0 text-nowrap">Active:</label>
              <select
                id="header-character-select"
                name="active_character"
                class="form-select form-select-sm w-auto"
                :value="character.id || character.slug || ''"
                :disabled="switchingCharacter || characters.length === 0"
                @change="handleQuickSwitch"
              >
                <option v-for="item in characters" :key="item.id || item.slug || item.name" :value="item.id || item.slug">
                  {{ item.name }}
                </option>
              </select>
            </div>
            <a :href="apiUrl('/status')" target="_blank" rel="noopener" class="link-secondary text-decoration-none d-inline-flex align-items-center gap-1">
              <span>API Status</span>
              <IconExternalLink :size="14" stroke-width="1.75" />
            </a>
          </div>
        </div>
      </div>
    </nav>

    <!-- Main Page Wrapper -->
    <div class="page-wrapper">
      <div v-if="errorMessage" class="container-xl pt-3">
        <div class="alert alert-warning mb-0" role="alert">
          <div class="d-flex flex-wrap align-items-center justify-content-between gap-2">
            <span><strong>Brain connection issue:</strong> {{ errorMessage }}</span>
            <span class="small text-secondary">Make sure <code>make run</code> is running on port 8201.</span>
          </div>
        </div>
      </div>

      <RouterView />

      <!-- Floating Tabler Toast Stack -->
      <div
        v-if="toasts.length"
        class="toast-container position-fixed bottom-0 end-0 p-3"
        aria-live="polite"
        aria-atomic="true"
      >
        <div
          v-for="toast in toasts"
          :key="toast.id"
          class="toast show align-items-center border-0"
          :class="{
            'text-bg-success': toast.kind === 'success',
            'text-bg-danger': toast.kind === 'danger',
            'text-bg-primary': toast.kind === 'info',
          }"
          role="status"
        >
          <div class="d-flex">
            <div class="toast-body">{{ toast.message }}</div>
            <button
              type="button"
              class="btn-close btn-close-white me-2 m-auto"
              aria-label="Dismiss notification"
              @click="dismissToast(toast.id)"
            />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
