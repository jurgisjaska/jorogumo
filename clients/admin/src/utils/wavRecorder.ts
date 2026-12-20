// Lightweight browser microphone recorder that encodes clean 16 kHz mono 16-bit PCM WAV
// so neural speaker embeddings and Whisper STT work identically across Chrome, Safari, and Firefox.

export interface WavRecordingSession {
  stop: () => Promise<Blob>
  cancel: () => void
}

function downsampleTo16k(chunks: Float32Array[], sourceRate: number): Float32Array {
  let totalLength = 0
  for (const chunk of chunks) {
    totalLength += chunk.length
  }
  const merged = new Float32Array(totalLength)
  let offset = 0
  for (const chunk of chunks) {
    merged.set(chunk, offset)
    offset += chunk.length
  }

  const targetRate = 16000
  if (sourceRate === targetRate || sourceRate <= 0) {
    return merged
  }

  const ratio = sourceRate / targetRate
  const newLength = Math.max(1, Math.round(merged.length / ratio))
  const result = new Float32Array(newLength)
  for (let i = 0; i < newLength; i++) {
    const start = Math.floor(i * ratio)
    const end = Math.min(merged.length, Math.floor((i + 1) * ratio))
    if (end <= start) {
      result[i] = merged[Math.min(start, merged.length - 1)] ?? 0
      continue
    }
    let sum = 0
    for (let j = start; j < end; j++) {
      sum += merged[j] ?? 0
    }
    result[i] = sum / (end - start)
  }
  return result
}

function encodePCM16Wav(samples: Float32Array, sampleRate = 16000): Blob {
  const dataSize = samples.length * 2
  const buffer = new ArrayBuffer(44 + dataSize)
  const view = new DataView(buffer)

  const writeStr = (offset: number, value: string) => {
    for (let i = 0; i < value.length; i++) {
      view.setUint8(offset + i, value.charCodeAt(i))
    }
  }

  writeStr(0, 'RIFF')
  view.setUint32(4, 36 + dataSize, true)
  writeStr(8, 'WAVE')
  writeStr(12, 'fmt ')
  view.setUint32(16, 16, true) // PCM chunk size
  view.setUint16(20, 1, true) // PCM format
  view.setUint16(22, 1, true) // mono
  view.setUint32(24, sampleRate, true)
  view.setUint32(28, sampleRate * 2, true)
  view.setUint16(32, 2, true)
  view.setUint16(34, 16, true)
  writeStr(36, 'data')
  view.setUint32(40, dataSize, true)

  let pos = 44
  for (let i = 0; i < samples.length; i++) {
    const clamped = Math.max(-1, Math.min(1, samples[i] ?? 0))
    view.setInt16(pos, clamped < 0 ? clamped * 0x8000 : clamped * 0x7fff, true)
    pos += 2
  }
  return new Blob([buffer], { type: 'audio/wav' })
}

export async function startWavRecording(): Promise<WavRecordingSession> {
  if (!navigator.mediaDevices || typeof navigator.mediaDevices.getUserMedia !== 'function') {
    throw new Error('Microphone recording is not available in this browser')
  }

  const stream = await navigator.mediaDevices.getUserMedia({
    audio: {
      channelCount: 1,
      echoCancellation: true,
      noiseSuppression: true,
      autoGainControl: true,
    },
  })

  const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext
  const audioCtx = new AudioCtx()
  const source = audioCtx.createMediaStreamSource(stream)
  const processor = audioCtx.createScriptProcessor(4096, 1, 1)
  const silentGain = audioCtx.createGain()
  silentGain.gain.value = 0

  const chunks: Float32Array[] = []
  let closed = false

  processor.onaudioprocess = (event: AudioProcessingEvent) => {
    if (closed) return
    const input = event.inputBuffer.getChannelData(0)
    chunks.push(new Float32Array(input))
  }

  source.connect(processor)
  processor.connect(silentGain)
  silentGain.connect(audioCtx.destination)

  const cleanup = () => {
    if (closed) return
    closed = true
    try {
      processor.disconnect()
      source.disconnect()
      silentGain.disconnect()
    } catch {
      // Ignore disconnect errors
    }
    for (const track of stream.getTracks()) {
      track.stop()
    }
    void audioCtx.close().catch(() => {})
  }

  return {
    stop: async () => {
      const sr = audioCtx.sampleRate
      cleanup()
      const pcm16k = downsampleTo16k(chunks, sr)
      return encodePCM16Wav(pcm16k, 16000)
    },
    cancel: () => {
      cleanup()
    },
  }
}
