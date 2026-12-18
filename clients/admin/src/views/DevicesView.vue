<script setup lang="ts">
import { useRouter } from 'vue-router'
import {
  IconCpu,
  IconDeviceDesktop,
  IconDeviceMobile,
  IconExternalLink,
  IconTargetArrow,
  IconVolume,
} from '@tabler/icons-vue'
import { useJorogumo } from '../composables/useJorogumo'
import { apiUrl } from '../services/api'

const router = useRouter()
const { character, devices, selectedTargetDeviceId, speak } = useJorogumo()

function targetInControl(deviceId: string) {
  selectedTargetDeviceId.value = deviceId
  void router.push('/')
}

function testDeviceVoice(deviceId: string, deviceName: string) {
  void speak(`Audio check on ${deviceName}. All systems nominal.`, 'happy', deviceId)
}

function testAllDevices() {
  void speak('Audio check across all connected devices. All systems nominal.', 'happy', '')
}

function formatLastSeen(iso: string): string {
  if (!iso) return 'Just now'
  try {
    return new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
  } catch {
    return iso
  }
}
</script>

<template>
  <div class="page-header d-print-none">
    <div class="container-xl">
      <div class="row g-2 align-items-center">
        <div class="col">
          <div class="page-pretitle">Connected Fleet</div>
          <h1 class="page-title">Devices</h1>
        </div>
        <div class="col-auto d-flex gap-2">
          <a
            :href="apiUrl('/device')"
            target="_blank"
            rel="noopener"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-1"
          >
            <IconExternalLink :size="16" />
            <span>Open Browser Device</span>
          </a>
          <button
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-1"
            :disabled="devices.length === 0"
            @click="testAllDevices"
          >
            <IconVolume :size="16" />
            <span>Test all devices</span>
          </button>
        </div>
      </div>
    </div>
  </div>

  <div class="page-body">
    <div class="container-xl">
      <!-- KPI Summary Row -->
      <div class="row row-deck row-cards mb-3">
        <div class="col-sm-4">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Connected Devices</div>
              <div class="h1 mb-0 mt-1">{{ devices.length }}</div>
            </div>
          </div>
        </div>
        <div class="col-sm-4">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Active Expression</div>
              <div class="h1 mb-0 mt-1 text-capitalize">{{ character.expression }}</div>
            </div>
          </div>
        </div>
        <div class="col-sm-4">
          <div class="card">
            <div class="card-body">
              <div class="subheader">Auto-Read Replies</div>
              <div class="h1 mb-0 mt-1">
                {{ character.voice?.enabled ? 'Enabled' : 'Manual Only' }}
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Empty State -->
      <div v-if="devices.length === 0" class="card">
        <div class="empty">
          <p class="empty-title">No devices connected yet</p>
          <p class="empty-subtitle text-secondary">
            Launch the Android kiosk app, open <code>/device</code> in a browser tab, or run <code>make run-node</code>.
          </p>
          <div class="empty-action">
            <a :href="apiUrl('/device')" target="_blank" rel="noopener" class="btn btn-primary">
              Open Browser Device Face
            </a>
          </div>
        </div>
      </div>

      <!-- Device Cards Grid -->
      <div v-else class="row row-cards">
        <div v-for="device in devices" :key="device.id" class="col-md-6 col-xl-4">
          <div class="card h-100">
            <div class="card-body">
              <div class="d-flex align-items-start justify-content-between gap-2 mb-3">
                <div class="d-flex align-items-center gap-3 min-w-0">
                  <span class="avatar bg-primary-lt text-primary">
                    <IconDeviceMobile v-if="device.type === 'android'" :size="22" />
                    <IconCpu v-else-if="device.type === 'raspberry_pi'" :size="22" />
                    <IconDeviceDesktop v-else :size="22" />
                  </span>
                  <div class="min-w-0">
                    <div class="fw-bold text-truncate">{{ device.name }}</div>
                    <div class="text-secondary small font-monospace text-truncate">{{ device.id }}</div>
                  </div>
                </div>
                <span class="badge bg-green-lt text-green">
                  <span class="status-dot status-dot-animated bg-green me-1" />
                  {{ device.status }}
                </span>
              </div>

              <div class="d-flex flex-wrap gap-1 mb-3">
                <span class="badge bg-azure-lt text-azure">{{ device.type }}</span>
                <span class="badge bg-purple-lt text-purple text-capitalize">{{ device.expression }}</span>
                <span v-for="cap in device.capabilities ?? []" :key="cap" class="badge bg-secondary-lt">
                  {{ cap }}
                </span>
                <span v-if="device.voices?.length" class="badge bg-teal-lt text-teal">
                  {{ device.voices.length }} TTS voices
                </span>
              </div>

              <div class="small text-secondary">
                Last heartbeat: <span class="font-monospace">{{ formatLastSeen(device.last_seen_at) }}</span>
              </div>
            </div>

            <div class="card-footer d-flex gap-2">
              <button
                type="button"
                class="btn btn-sm btn-outline-primary flex-fill d-inline-flex align-items-center justify-content-center gap-1"
                @click="testDeviceVoice(device.id, device.name)"
              >
                <IconVolume :size="15" />
                <span>Test voice</span>
              </button>
              <button
                type="button"
                class="btn btn-sm btn-outline-secondary flex-fill d-inline-flex align-items-center justify-content-center gap-1"
                @click="targetInControl(device.id)"
              >
                <IconTargetArrow :size="15" />
                <span>Target</span>
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
