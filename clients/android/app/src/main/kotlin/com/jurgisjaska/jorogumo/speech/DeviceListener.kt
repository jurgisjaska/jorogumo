package com.jurgisjaska.jorogumo.speech

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.pm.PackageManager
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.webkit.JavascriptInterface
import androidx.core.content.ContextCompat
import com.jurgisjaska.jorogumo.BrainUrl
import java.io.ByteArrayOutputStream
import java.net.HttpURLConnection
import java.net.URL
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.Locale
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.sqrt
import org.vosk.LibVosk
import org.vosk.LogLevel
import org.vosk.Model
import org.vosk.Recognizer

private const val LISTENER_TAG = "DeviceListener"
private const val SAMPLE_RATE = 16000
private const val READ_CHUNK_SHORTS = 2048 // 128ms per chunk at 16 kHz
private const val ACTIVE_SILENCE_COMMIT_MS = 1150L
private const val ACTIVE_NO_SPEECH_TIMEOUT_MS = 7000L
private const val MAX_ACTIVE_AUDIO_BYTES = SAMPLE_RATE * 2 * 20 // 20 seconds max
private const val MIN_STT_AUDIO_BYTES = SAMPLE_RATE * 2 / 4 // 250ms minimum audio
private const val PRE_SPEECH_RING_CHUNKS = 3 // ~384ms pre-speech audio context
private const val SPEECH_RMS_THRESHOLD = 450.0
private const val BRAIN_STT_CONNECT_TIMEOUT_MS = 2000
private const val BRAIN_STT_READ_TIMEOUT_MS = 20000

internal data class WakeMatch(
  val matched: Boolean,
  val command: String,
)

internal object ListenerHelpers {
  fun normalizeLang(raw: String?): String {
    val trimmed = raw?.trim().orEmpty()
    return if (trimmed.isEmpty()) "en-US" else trimmed
  }

  fun firstNonBlank(matches: List<String>?): String =
    matches?.firstOrNull { it.isNotBlank() }?.trim().orEmpty()

  fun buildCallbackScript(eventType: String, payload: String): String {
    val quotedEvent = SpeechHelpers.quoteJsString(eventType)
    val quotedPayload = SpeechHelpers.quoteJsString(payload)
    return "window.__jorogumoNativeSttEvent && window.__jorogumoNativeSttEvent($quotedEvent, $quotedPayload);"
  }

  /**
   * Extracts the "text" or "partial" string value from Vosk's lightweight JSON output.
   */
  fun extractVoskText(json: String?): String {
    val raw = json?.trim().orEmpty()
    if (raw.isEmpty()) return ""
    val keyRegex = Regex("\"(?:text|partial)\"\\s*:\\s*\"((?:\\\\.|[^\"\\\\])*)\"")
    val match = keyRegex.find(raw) ?: return ""
    return match.groupValues[1]
      .replace("\\\"", "\"")
      .replace("\\\\", "\\")
      .replace("[unk]", "")
      .replace(Regex("\\s+"), " ")
      .trim()
  }

  /**
   * Normalizes a character name into lowercase searchable wake aliases.
   * Example: "J.A.R.V.I.S." -> ["jarvis"], "Rocky" -> ["rocky", "rockie"].
   */
  fun wakeAliases(characterName: String?): List<String> {
    val raw = characterName?.trim().orEmpty()
    if (raw.isEmpty()) return emptyList()

    val collapsedDots = raw.replace(".", "")
    val normalized =
      collapsedDots
        .lowercase(Locale.ROOT)
        .replace(Regex("[^\\p{L}\\p{N}\\s]+"), " ")
        .replace(Regex("\\s+"), " ")
        .trim()
    if (normalized.isEmpty()) return emptyList()

    val aliases = LinkedHashSet<String>()
    aliases.add(normalized)

    when (normalized) {
      "rocky" -> aliases.addAll(listOf("rockie", "roki"))
      "tars" -> aliases.addAll(listOf("tarz", "tares", "tarse"))
      "jarvis" -> aliases.addAll(listOf("jarves", "jarvus"))
    }

    return aliases.toList()
  }

  /**
   * Builds a restricted Vosk JSON grammar focused tightly on the active character's name
   * plus "[unk]" to reject all background speech with high precision and low latency.
   */
  fun buildWakeGrammarJson(characterName: String?): String {
    val aliases = wakeAliases(characterName)
    if (aliases.isEmpty()) return ""

    val phrases = LinkedHashSet<String>()
    val primary = aliases.first()
    phrases.add(primary)
    phrases.add("hey $primary")
    phrases.add("ok $primary")
    phrases.add("okay $primary")
    phrases.add("hi $primary")
    for (alias in aliases.drop(1)) {
      phrases.add(alias)
      phrases.add("hey $alias")
    }
    phrases.add("[unk]")

    val sb = StringBuilder("[")
    phrases.forEachIndexed { idx, phrase ->
      if (idx > 0) sb.append(',')
      sb.append(SpeechHelpers.quoteJsString(phrase))
    }
    sb.append(']')
    return sb.toString()
  }

  /**
   * Checks whether [transcript] contains any wake alias for [characterName] at word boundaries,
   * and returns any trailing command text spoken after the character's name.
   */
  fun matchWakeWord(transcript: String?, characterName: String?): WakeMatch {
    val text = transcript?.trim().orEmpty()
    if (text.isEmpty()) return WakeMatch(false, "")

    val aliases = wakeAliases(characterName)
    if (aliases.isEmpty()) return WakeMatch(false, "")

    for (alias in aliases) {
      val tokens = alias.split(' ').filter { it.isNotEmpty() }
      if (tokens.isEmpty()) continue
      val tokenPattern = tokens.joinToString("[\\s.,'-]+") { Regex.escape(it) }
      val regex = Regex("(?iu)(?:^|[^\\p{L}\\p{N}])($tokenPattern)(?:$|[^\\p{L}\\p{N}])")
      val match = regex.find(text) ?: continue
      val group = match.groups[1] ?: continue
      val after =
        text
          .substring((group.range.last + 1).coerceAtMost(text.length))
          .trimStart { ch -> ch.isWhitespace() || ch == ',' || ch == '.' || ch == ':' || ch == '-' || ch == '!' || ch == '?' }
          .trim()
      return WakeMatch(true, after)
    }

    return WakeMatch(false, "")
  }

  fun computeRms(pcm: ShortArray, count: Int): Double {
    val n = count.coerceAtMost(pcm.size)
    if (n <= 0) return 0.0
    var sumSq = 0.0
    for (i in 0 until n) {
      val s = pcm[i].toDouble()
      sumSq += s * s
    }
    return sqrt(sumSq / n)
  }

  fun shortsToLittleEndianBytes(pcm: ShortArray, count: Int): ByteArray {
    val n = count.coerceAtMost(pcm.size).coerceAtLeast(0)
    val out = ByteArray(n * 2)
    for (i in 0 until n) {
      val v = pcm[i].toInt()
      out[i * 2] = (v and 0xFF).toByte()
      out[i * 2 + 1] = ((v ushr 8) and 0xFF).toByte()
    }
    return out
  }

  fun encodePcm16ToWav(pcmBytes: ByteArray, sampleRate: Int = SAMPLE_RATE): ByteArray {
    val dataSize = pcmBytes.size
    val totalSize = 36 + dataSize
    val byteRate = sampleRate * 2 // 16-bit mono
    val buf = ByteBuffer.allocate(44 + dataSize).order(ByteOrder.LITTLE_ENDIAN)
    buf.put("RIFF".toByteArray(Charsets.US_ASCII))
    buf.putInt(totalSize)
    buf.put("WAVE".toByteArray(Charsets.US_ASCII))
    buf.put("fmt ".toByteArray(Charsets.US_ASCII))
    buf.putInt(16) // PCM fmt chunk size
    buf.putShort(1) // PCM format
    buf.putShort(1) // mono
    buf.putInt(sampleRate)
    buf.putInt(byteRate)
    buf.putShort(2) // block align
    buf.putShort(16) // bits per sample
    buf.put("data".toByteArray(Charsets.US_ASCII))
    buf.putInt(dataSize)
    buf.put(pcmBytes)
    return buf.array()
  }

  /**
   * Extracts the recognized "text" string from the Brain's /admin/stt/transcribe JSON envelope.
   */
  fun extractTranscribeText(json: String?): String {
    val raw = json?.trim().orEmpty()
    if (raw.isEmpty()) return ""
    val keyRegex = Regex("\"text\"\\s*:\\s*\"((?:\\\\.|[^\"\\\\])*)\"")
    val match = keyRegex.find(raw) ?: return ""
    return match.groupValues[1]
      .replace("\\\"", "\"")
      .replace("\\n", " ")
      .replace("\\r", " ")
      .replace("\\\\", "\\")
      .replace(Regex("\\s+"), " ")
      .trim()
  }
}

private enum class ListenMode {
  IDLE,
  WAKE_STANDBY,
  ACTIVE_LISTEN,
}

/**
 * Silent, continuous on-device wake-word and speech recognizer powered by Vosk + AudioRecord.
 * Never triggers Android's system SpeechRecognizer start/stop chimes.
 */
class DeviceListener(
  context: Context,
  private val requestAudioPermission: () -> Unit,
  private val onEvent: (eventType: String, payload: String) -> Unit,
  private val brainBaseUrl: String = BrainUrl.DEFAULT_BASE_URL,
) {
  private val appContext = context.applicationContext
  private val mainHandler = Handler(Looper.getMainLooper())
  private val stateLock = Any()

  @Volatile private var model: Model? = null
  @Volatile private var modelLoading = false
  @Volatile private var shutdown = false
  @Volatile private var permissionRequested = false

  @Volatile private var wakeEnabled = false
  @Volatile private var wakePaused = false
  @Volatile private var wakeWord = "Rocky"
  @Volatile private var wakeLang = "en-US"
  @Volatile private var wakeGrammarVersion = 0

  @Volatile private var desiredMode = ListenMode.IDLE
  @Volatile private var forceCommitActive = false
  @Volatile private var pendingManualStart = false

  private val loopRunning = AtomicBoolean(false)
  private var workerThread: Thread? = null

  val jsBridge: Any = WebSttBridge()

  init {
    try {
      LibVosk.setLogLevel(LogLevel.WARNINGS)
    } catch (err: Throwable) {
      Log.w(LISTENER_TAG, "LibVosk.setLogLevel failed", err)
    }
    ensureModelLoadedAsync()
  }

  fun isAvailable(): Boolean = !shutdown

  fun configureWakeWord(enabled: Boolean, name: String?, lang: String?) {
    val cleanName = name?.trim().orEmpty()
    val cleanLang = ListenerHelpers.normalizeLang(lang)
    synchronized(stateLock) {
      if (shutdown) return
      wakeEnabled = enabled
      wakeLang = cleanLang
      if (cleanName.isNotEmpty() && !cleanName.equals(wakeWord, ignoreCase = true)) {
        wakeWord = cleanName
        wakeGrammarVersion++
        Log.i(LISTENER_TAG, "Updated wake word to '$wakeWord'")
      }
      if (!wakeEnabled && desiredMode == ListenMode.WAKE_STANDBY) {
        desiredMode = ListenMode.IDLE
      } else if (wakeEnabled && !wakePaused && desiredMode == ListenMode.IDLE) {
        desiredMode = ListenMode.WAKE_STANDBY
      }
    }
    reconcileEngine()
  }

  fun setWakePaused(paused: Boolean) {
    synchronized(stateLock) {
      if (shutdown) return
      wakePaused = paused
      if (paused) {
        if (desiredMode == ListenMode.WAKE_STANDBY) {
          desiredMode = ListenMode.IDLE
        }
      } else if (wakeEnabled && desiredMode == ListenMode.IDLE) {
        desiredMode = ListenMode.WAKE_STANDBY
      }
    }
    reconcileEngine()
  }

  fun start(lang: String = "en-US") {
    val cleanLang = ListenerHelpers.normalizeLang(lang)
    synchronized(stateLock) {
      if (shutdown) return
      wakeLang = cleanLang
      if (!hasAudioPermission()) {
        pendingManualStart = true
        mainHandler.post { requestAudioPermission() }
        return
      }
      forceCommitActive = false
      desiredMode = ListenMode.ACTIVE_LISTEN
    }
    reconcileEngine()
  }

  fun stop() {
    synchronized(stateLock) {
      if (shutdown) return
      if (desiredMode == ListenMode.ACTIVE_LISTEN) {
        forceCommitActive = true
      }
    }
  }

  fun cancel() {
    var wasActive = false
    synchronized(stateLock) {
      if (shutdown) return
      pendingManualStart = false
      forceCommitActive = false
      wasActive = desiredMode == ListenMode.ACTIVE_LISTEN
      desiredMode = if (wakeEnabled && !wakePaused) ListenMode.WAKE_STANDBY else ListenMode.IDLE
    }
    if (wasActive) {
      dispatchEvent("end", "")
    }
    reconcileEngine()
  }

  fun onPermissionResult(granted: Boolean) {
    val manual: Boolean
    synchronized(stateLock) {
      permissionRequested = false
      manual = pendingManualStart
      pendingManualStart = false
      if (shutdown) return
      if (!granted) {
        Log.w(LISTENER_TAG, "RECORD_AUDIO permission denied")
        if (manual) {
          dispatchEvent("error", "permission_denied")
        }
        return
      }
      if (manual) {
        desiredMode = ListenMode.ACTIVE_LISTEN
      } else if (wakeEnabled && !wakePaused && desiredMode == ListenMode.IDLE) {
        desiredMode = ListenMode.WAKE_STANDBY
      }
    }
    reconcileEngine()
  }

  fun shutdown() {
    synchronized(stateLock) {
      if (shutdown) return
      shutdown = true
      wakeEnabled = false
      desiredMode = ListenMode.IDLE
    }
    workerThread?.interrupt()
    workerThread = null
    try {
      model?.close()
    } catch (_: Exception) {}
    model = null
  }

  private fun hasAudioPermission(): Boolean =
    ContextCompat.checkSelfPermission(appContext, Manifest.permission.RECORD_AUDIO) ==
      PackageManager.PERMISSION_GRANTED

  private fun ensureModelLoadedAsync() {
    synchronized(stateLock) {
      if (model != null || modelLoading || shutdown) return
      modelLoading = true
    }
    Thread(
      {
        try {
          val dir = VoskModelStore.ensureEnglishModel(appContext)
          if (shutdown) return@Thread
          val loaded = Model(dir.absolutePath)
          if (shutdown) {
            loaded.close()
            return@Thread
          }
          model = loaded
          Log.i(LISTENER_TAG, "Offline Vosk model loaded and ready for silent continuous listening")
        } catch (err: Throwable) {
          Log.e(LISTENER_TAG, "Failed loading offline Vosk model", err)
        } finally {
          synchronized(stateLock) {
            modelLoading = false
          }
          if (!shutdown) {
            reconcileEngine()
          }
        }
      },
      "JorogumoVoskLoader",
    ).start()
  }

  private fun reconcileEngine() {
    if (shutdown) return
    val modeNow = synchronized(stateLock) { desiredMode }
    if (modeNow == ListenMode.IDLE) {
      return
    }
    if (!hasAudioPermission()) {
      if (!permissionRequested) {
        permissionRequested = true
        mainHandler.post { requestAudioPermission() }
      }
      return
    }
    if (model == null) {
      ensureModelLoadedAsync()
      return
    }
    if (loopRunning.compareAndSet(false, true)) {
      val t = Thread({ runAudioLoop() }, "JorogumoVoskAudio")
      workerThread = t
      t.start()
    }
  }

  @SuppressLint("MissingPermission")
  private fun runAudioLoop() {
    var recorder: AudioRecord? = null
    var wakeRecognizer: Recognizer? = null
    var activeRecognizer: Recognizer? = null
    var currentWakeGrammarVersion = -1
    var currentMode = ListenMode.IDLE

    var activeStartedAtMs = 0L
    var activeLastSpeechMs = 0L
    var activeLastPartial = ""
    var activeHeardSpeech = false
    var consecutiveLoudChunks = 0
    val activeAudioPcm = ByteArrayOutputStream(SAMPLE_RATE * 2 * 6)
    val preSpeechRing = ArrayDeque<ByteArray>(PRE_SPEECH_RING_CHUNKS + 1)

    fun releaseRecognizers() {
      try {
        wakeRecognizer?.close()
      } catch (_: Exception) {}
      wakeRecognizer = null
      try {
        activeRecognizer?.close()
      } catch (_: Exception) {}
      activeRecognizer = null
    }

    fun stopRecorder() {
      val r = recorder
      recorder = null
      if (r != null) {
        try {
          if (r.recordingState == AudioRecord.RECORDSTATE_RECORDING) {
            r.stop()
          }
        } catch (_: Exception) {}
        try {
          r.release()
        } catch (_: Exception) {}
      }
    }

    fun ensureRecorder(): AudioRecord? {
      if (recorder != null) return recorder
      val minBuf =
        AudioRecord.getMinBufferSize(
          SAMPLE_RATE,
          AudioFormat.CHANNEL_IN_MONO,
          AudioFormat.ENCODING_PCM_16BIT,
        )
      val bufSize = maxOf(minBuf * 2, READ_CHUNK_SHORTS * 4)
      val created =
        AudioRecord(
          MediaRecorder.AudioSource.VOICE_RECOGNITION,
          SAMPLE_RATE,
          AudioFormat.CHANNEL_IN_MONO,
          AudioFormat.ENCODING_PCM_16BIT,
          bufSize,
        )
      if (created.state != AudioRecord.STATE_INITIALIZED) {
        Log.e(LISTENER_TAG, "AudioRecord failed to initialize")
        created.release()
        return null
      }
      created.startRecording()
      recorder = created
      return created
    }

    fun enterActiveListen(loadedModel: Model) {
      try {
        activeRecognizer?.close()
      } catch (_: Exception) {}
      activeRecognizer = Recognizer(loadedModel, SAMPLE_RATE.toFloat())
      currentMode = ListenMode.ACTIVE_LISTEN
      activeStartedAtMs = System.currentTimeMillis()
      activeLastSpeechMs = activeStartedAtMs
      activeLastPartial = ""
      activeHeardSpeech = false
      consecutiveLoudChunks = 0
      activeAudioPcm.reset()
      preSpeechRing.clear()
      forceCommitActive = false
      dispatchEvent("ready", "")
    }

    fun commitActiveUtterance(voskFallback: String) {
      val pcmBytes = activeAudioPcm.toByteArray()
      activeAudioPcm.reset()
      preSpeechRing.clear()
      forceCommitActive = false
      synchronized(stateLock) {
        desiredMode = if (wakeEnabled && !wakePaused) ListenMode.WAKE_STANDBY else ListenMode.IDLE
      }
      currentMode = ListenMode.IDLE

      if (pcmBytes.size >= MIN_STT_AUDIO_BYTES) {
        val wavBytes = ListenerHelpers.encodePcm16ToWav(pcmBytes, SAMPLE_RATE)
        val lang = wakeLang
        transcribeWithBrainAsync(wavBytes, lang, voskFallback)
      } else if (voskFallback.isNotEmpty()) {
        Log.i(LISTENER_TAG, "Recognized command (vosk): '$voskFallback'")
        dispatchEvent("result", voskFallback)
      } else {
        dispatchEvent("error", "no_match")
      }
    }

    fun enterWakeStandby(loadedModel: Model) {
      val targetVersion = wakeGrammarVersion
      val targetName = wakeWord
      if (wakeRecognizer == null || currentWakeGrammarVersion != targetVersion) {
        try {
          wakeRecognizer?.close()
        } catch (_: Exception) {}
        val grammar = ListenerHelpers.buildWakeGrammarJson(targetName)
        Log.i(LISTENER_TAG, "Starting silent Vosk wake standby for '$targetName' grammar=$grammar")
        wakeRecognizer =
          if (grammar.isNotEmpty()) {
            Recognizer(loadedModel, SAMPLE_RATE.toFloat(), grammar)
          } else {
            Recognizer(loadedModel, SAMPLE_RATE.toFloat())
          }
        currentWakeGrammarVersion = targetVersion
      } else {
        wakeRecognizer?.reset()
      }
      currentMode = ListenMode.WAKE_STANDBY
    }

    val pcm = ShortArray(READ_CHUNK_SHORTS)

    try {
      while (!shutdown) {
        val loadedModel = model ?: break
        val targetMode = synchronized(stateLock) { desiredMode }

        if (targetMode == ListenMode.IDLE) {
          stopRecorder()
          currentMode = ListenMode.IDLE
          break
        }

        if (targetMode != currentMode || (targetMode == ListenMode.WAKE_STANDBY && currentWakeGrammarVersion != wakeGrammarVersion)) {
          if (targetMode == ListenMode.ACTIVE_LISTEN) {
            enterActiveListen(loadedModel)
          } else {
            enterWakeStandby(loadedModel)
          }
        }

        val rec = ensureRecorder()
        if (rec == null) {
          if (currentMode == ListenMode.ACTIVE_LISTEN) {
            dispatchEvent("error", "audio")
          }
          Thread.sleep(600)
          continue
        }

        val read = rec.read(pcm, 0, pcm.size)
        if (read <= 0) {
          Thread.sleep(20)
          continue
        }

        if (currentMode == ListenMode.WAKE_STANDBY) {
          val wr = wakeRecognizer ?: continue
          val isFinal = wr.acceptWaveForm(pcm, read)
          val heard =
            if (isFinal) {
              ListenerHelpers.extractVoskText(wr.result)
            } else {
              ListenerHelpers.extractVoskText(wr.partialResult)
            }

          if (heard.isNotEmpty()) {
            val match = ListenerHelpers.matchWakeWord(heard, wakeWord)
            if (match.matched) {
              Log.i(LISTENER_TAG, "Silent wake detected for '$wakeWord' (heard='$heard', final=$isFinal)")
              wr.reset()
              synchronized(stateLock) {
                desiredMode = ListenMode.ACTIVE_LISTEN
              }
              dispatchEvent("wake", wakeWord)
              enterActiveListen(loadedModel)
            }
          }
          continue
        }

        if (currentMode == ListenMode.ACTIVE_LISTEN) {
          val ar = activeRecognizer ?: continue
          val now = System.currentTimeMillis()
          val chunkBytes = ListenerHelpers.shortsToLittleEndianBytes(pcm, read)
          val rms = ListenerHelpers.computeRms(pcm, read)
          val isLoud = rms >= SPEECH_RMS_THRESHOLD

          if (isLoud) {
            consecutiveLoudChunks++
          } else {
            consecutiveLoudChunks = 0
          }

          if (!activeHeardSpeech) {
            preSpeechRing.addLast(chunkBytes)
            while (preSpeechRing.size > PRE_SPEECH_RING_CHUNKS) {
              preSpeechRing.removeFirst()
            }
            if (consecutiveLoudChunks >= 2) {
              activeHeardSpeech = true
              activeLastSpeechMs = now
              for (buffered in preSpeechRing) {
                if (activeAudioPcm.size() + buffered.size <= MAX_ACTIVE_AUDIO_BYTES) {
                  activeAudioPcm.write(buffered)
                }
              }
              preSpeechRing.clear()
              dispatchEvent("speech_start", "")
            }
          } else {
            if (activeAudioPcm.size() + chunkBytes.size <= MAX_ACTIVE_AUDIO_BYTES) {
              activeAudioPcm.write(chunkBytes)
            }
            if (isLoud) {
              activeLastSpeechMs = now
            }
          }

          val isFinal = ar.acceptWaveForm(pcm, read)

          if (isFinal || forceCommitActive) {
            val json = if (forceCommitActive) ar.finalResult else ar.result
            val voskTranscript = ListenerHelpers.extractVoskText(json).ifEmpty { activeLastPartial }
            if (voskTranscript.isNotEmpty() || activeHeardSpeech) {
              if (!activeHeardSpeech && preSpeechRing.isNotEmpty()) {
                for (buffered in preSpeechRing) {
                  if (activeAudioPcm.size() + buffered.size <= MAX_ACTIVE_AUDIO_BYTES) {
                    activeAudioPcm.write(buffered)
                  }
                }
              }
              commitActiveUtterance(voskTranscript)
              continue
            }
            if (forceCommitActive) {
              commitActiveUtterance("")
              continue
            }
          } else {
            val partial = ListenerHelpers.extractVoskText(ar.partialResult)
            if (partial.isNotEmpty() && partial != activeLastPartial) {
              if (!activeHeardSpeech) {
                activeHeardSpeech = true
                for (buffered in preSpeechRing) {
                  if (activeAudioPcm.size() + buffered.size <= MAX_ACTIVE_AUDIO_BYTES) {
                    activeAudioPcm.write(buffered)
                  }
                }
                preSpeechRing.clear()
                dispatchEvent("speech_start", "")
              }
              activeLastPartial = partial
              activeLastSpeechMs = now
              dispatchEvent("partial", partial)
            }
          }

          val maxReached = activeAudioPcm.size() >= MAX_ACTIVE_AUDIO_BYTES
          if (activeHeardSpeech && (now - activeLastSpeechMs >= ACTIVE_SILENCE_COMMIT_MS || maxReached)) {
            val voskTranscript = ListenerHelpers.extractVoskText(ar.finalResult).ifEmpty { activeLastPartial }
            commitActiveUtterance(voskTranscript)
            continue
          }

          if (!activeHeardSpeech && now - activeStartedAtMs >= ACTIVE_NO_SPEECH_TIMEOUT_MS) {
            Log.d(LISTENER_TAG, "Active listen timed out without speech; returning to wake standby")
            synchronized(stateLock) {
              desiredMode = if (wakeEnabled && !wakePaused) ListenMode.WAKE_STANDBY else ListenMode.IDLE
            }
            dispatchEvent("error", "speech_timeout")
            currentMode = ListenMode.IDLE
          }
        }
      }
    } catch (err: InterruptedException) {
      // Shutdown requested.
    } catch (err: Throwable) {
      Log.e(LISTENER_TAG, "Audio recognition loop error", err)
    } finally {
      stopRecorder()
      releaseRecognizers()
      loopRunning.set(false)
      val shouldRestart = !shutdown && synchronized(stateLock) { desiredMode != ListenMode.IDLE }
      if (shouldRestart) {
        mainHandler.postDelayed({ reconcileEngine() }, 250L)
      }
    }
  }

  private fun transcribeWithBrainAsync(wavBytes: ByteArray, lang: String, voskFallback: String) {
    Thread(
      {
        val whisperText = postWavToBrainSTT(wavBytes, lang)
        if (shutdown) return@Thread
        if (whisperText.isNotEmpty()) {
          Log.i(LISTENER_TAG, "Brain Whisper STT: '$whisperText' (vosk='$voskFallback')")
          dispatchEvent("result", whisperText)
        } else if (voskFallback.isNotEmpty()) {
          Log.i(LISTENER_TAG, "Brain STT fallback to Vosk: '$voskFallback'")
          dispatchEvent("result", voskFallback)
        } else {
          dispatchEvent("error", "no_match")
        }
      },
      "JorogumoBrainSTT",
    ).start()
  }

  private fun postWavToBrainSTT(wavBytes: ByteArray, lang: String): String {
    val base = brainBaseUrl.trimEnd('/')
    if (base.isEmpty()) return ""
    val boundary = "----JorogumoSTT${System.currentTimeMillis()}"
    var conn: HttpURLConnection? = null
    return try {
      val url = URL("$base/admin/stt/transcribe")
      conn = (url.openConnection() as HttpURLConnection).apply {
        requestMethod = "POST"
        doOutput = true
        connectTimeout = BRAIN_STT_CONNECT_TIMEOUT_MS
        readTimeout = BRAIN_STT_READ_TIMEOUT_MS
        setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
        setRequestProperty("Accept", "application/json")
      }
      conn.outputStream.use { out ->
        fun writeField(name: String, value: String) {
          out.write("--$boundary\r\n".toByteArray(Charsets.UTF_8))
          out.write("Content-Disposition: form-data; name=\"$name\"\r\n\r\n".toByteArray(Charsets.UTF_8))
          out.write(value.toByteArray(Charsets.UTF_8))
          out.write("\r\n".toByteArray(Charsets.UTF_8))
        }
        writeField("lang", lang)
        out.write("--$boundary\r\n".toByteArray(Charsets.UTF_8))
        out.write("Content-Disposition: form-data; name=\"file\"; filename=\"speech.wav\"\r\n".toByteArray(Charsets.UTF_8))
        out.write("Content-Type: audio/wav\r\n\r\n".toByteArray(Charsets.UTF_8))
        out.write(wavBytes)
        out.write("\r\n--$boundary--\r\n".toByteArray(Charsets.UTF_8))
        out.flush()
      }

      val status = conn.responseCode
      if (status !in 200..299) {
        Log.w(LISTENER_TAG, "Brain STT returned HTTP $status; falling back to Vosk")
        return ""
      }
      val body = conn.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
      ListenerHelpers.extractTranscribeText(body)
    } catch (err: Throwable) {
      Log.w(LISTENER_TAG, "Brain STT request failed (${err.message}); falling back to Vosk")
      ""
    } finally {
      conn?.disconnect()
    }
  }

  private fun dispatchEvent(eventType: String, payload: String) {
    mainHandler.post {
      if (!shutdown) {
        onEvent(eventType, payload)
      }
    }
  }

  private inner class WebSttBridge {
    @JavascriptInterface
    fun isAvailable(): Boolean = this@DeviceListener.isAvailable()

    @JavascriptInterface
    fun start(lang: String?) {
      this@DeviceListener.start(ListenerHelpers.normalizeLang(lang))
    }

    @JavascriptInterface
    fun stop() {
      this@DeviceListener.stop()
    }

    @JavascriptInterface
    fun cancel() {
      this@DeviceListener.cancel()
    }

    @JavascriptInterface
    fun configureWakeWord(enabled: Boolean, wakeWord: String?, lang: String?) {
      this@DeviceListener.configureWakeWord(enabled, wakeWord, lang)
    }

    @JavascriptInterface
    fun setWakePaused(paused: Boolean) {
      this@DeviceListener.setWakePaused(paused)
    }
  }
}
