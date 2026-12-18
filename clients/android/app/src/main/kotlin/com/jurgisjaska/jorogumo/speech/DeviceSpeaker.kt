package com.jurgisjaska.jorogumo.speech

import android.content.Context
import android.media.AudioAttributes
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.speech.tts.Voice
import android.util.Log
import android.webkit.JavascriptInterface
import java.util.Locale

private const val TAG = "DeviceSpeaker"
private const val MAX_REPORTED_VOICES = 200

internal data class SpeakRequest(
  val utteranceId: String,
  val text: String,
  val rate: Float,
  val pitch: Float,
  val lang: String,
  val voice: String,
  val interrupt: Boolean,
)

internal data class VoiceDescriptor(
  val name: String,
  val lang: String,
  val isLocal: Boolean,
  val isDefault: Boolean = false,
)

internal object SpeechHelpers {
  const val MIN_FACTOR = 0.5f
  const val MAX_FACTOR = 2.0f

  fun clampFactor(value: Float, fallback: Float = 1.0f): Float {
    if (!value.isFinite() || value <= 0f) {
      return fallback
    }
    return value.coerceIn(MIN_FACTOR, MAX_FACTOR)
  }

  fun quoteJsString(raw: String): String {
    val sb = StringBuilder(raw.length + 2)
    sb.append('"')
    for (ch in raw) {
      when (ch) {
        '\\' -> sb.append("\\\\")
        '"' -> sb.append("\\\"")
        '\n' -> sb.append("\\n")
        '\r' -> sb.append("\\r")
        '\t' -> sb.append("\\t")
        '\u2028' -> sb.append("\\u2028")
        '\u2029' -> sb.append("\\u2029")
        else -> sb.append(ch)
      }
    }
    sb.append('"')
    return sb.toString()
  }

  fun buildCallbackScript(eventType: String, utteranceId: String): String {
    val quotedEvent = quoteJsString(eventType)
    val quotedId = quoteJsString(utteranceId)
    return "window.__jorogumoNativeTtsEvent && window.__jorogumoNativeTtsEvent($quotedEvent, $quotedId);"
  }

  fun selectVoiceName(
    voices: List<VoiceDescriptor>,
    requestedVoice: String,
    requestedLang: String,
  ): String? {
    if (voices.isEmpty()) return null

    val wantedVoice = requestedVoice.trim()
    val wantedLang = requestedLang.trim().ifEmpty { "en-US" }
    val langPrefix = wantedLang.substringBefore('-').lowercase(Locale.ROOT)

    if (wantedVoice.isNotEmpty()) {
      voices.firstOrNull { it.name.equals(wantedVoice, ignoreCase = true) }?.let {
        return it.name
      }

      val partialMatches = voices.filter { it.name.contains(wantedVoice, ignoreCase = true) }
      if (partialMatches.isNotEmpty()) {
        val ranked =
          partialMatches.sortedWith(
            compareByDescending<VoiceDescriptor> { it.lang.equals(wantedLang, ignoreCase = true) }
              .thenByDescending { it.lang.lowercase(Locale.ROOT).startsWith(langPrefix) }
              .thenByDescending { it.isLocal }
              .thenBy { it.name },
          )
        return ranked.first().name
      }
    }

    val exactLocale = voices.filter { it.lang.equals(wantedLang, ignoreCase = true) }
    if (exactLocale.isNotEmpty()) {
      return exactLocale
        .sortedWith(
          compareByDescending<VoiceDescriptor> { it.isLocal }
            .thenByDescending { it.isDefault }
            .thenBy { it.name },
        )
        .first()
        .name
    }

    if (langPrefix.isNotEmpty()) {
      val prefixMatches =
        voices.filter { it.lang.lowercase(Locale.ROOT).startsWith(langPrefix) }
      if (prefixMatches.isNotEmpty()) {
        return prefixMatches
          .sortedWith(
            compareByDescending<VoiceDescriptor> { it.isLocal }
              .thenByDescending { it.isDefault }
              .thenBy { it.name },
          )
          .first()
          .name
      }
    }

    return null
  }

  fun serializeVoicesJson(voices: List<VoiceDescriptor>): String {
    val sb = StringBuilder("[")
    voices.take(MAX_REPORTED_VOICES).forEachIndexed { idx, v ->
      if (idx > 0) sb.append(',')
      sb.append("{\"name\":")
      sb.append(quoteJsString(v.name))
      sb.append(",\"lang\":")
      sb.append(quoteJsString(v.lang))
      sb.append(",\"local\":")
      sb.append(v.isLocal)
      sb.append(",\"default\":")
      sb.append(v.isDefault)
      sb.append('}')
    }
    sb.append(']')
    return sb.toString()
  }
}

class DeviceSpeaker(
  context: Context,
  private val onEvent: (eventType: String, utteranceId: String) -> Unit,
) {
  private val mainHandler = Handler(Looper.getMainLooper())
  private val lock = Any()

  private var tts: TextToSpeech? = null
  private var ready = false
  private var failed = false
  private var shutdown = false
  private var pendingRequest: SpeakRequest? = null

  val jsBridge: Any = WebTtsBridge()

  init {
    val appContext = context.applicationContext
    tts =
      TextToSpeech(appContext) { status ->
        val queued: SpeakRequest?
        synchronized(lock) {
          if (shutdown) {
            return@TextToSpeech
          }
          if (status == TextToSpeech.SUCCESS) {
            ready = true
            configureEngine(tts)
            queued = pendingRequest
            pendingRequest = null
          } else {
            failed = true
            queued = pendingRequest
            pendingRequest = null
          }
        }
        if (status == TextToSpeech.SUCCESS) {
          dispatchEvent("voices_ready", "")
        }
        if (queued != null) {
          if (status == TextToSpeech.SUCCESS) {
            speakLockedOrDispatch(queued)
          } else {
            dispatchEvent("error", queued.utteranceId)
          }
        }
      }
  }

  private fun configureEngine(engine: TextToSpeech?) {
    engine ?: return
    engine.setAudioAttributes(
      AudioAttributes.Builder()
        .setUsage(AudioAttributes.USAGE_MEDIA)
        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
        .build(),
    )
    engine.setOnUtteranceProgressListener(
      object : UtteranceProgressListener() {
        override fun onStart(utteranceId: String?) {
          if (!utteranceId.isNullOrEmpty()) {
            Log.d(TAG, "TTS started utterance=$utteranceId")
            dispatchEvent("start", utteranceId)
          }
        }

        override fun onDone(utteranceId: String?) {
          if (!utteranceId.isNullOrEmpty()) {
            Log.d(TAG, "TTS finished utterance=$utteranceId")
            dispatchEvent("done", utteranceId)
          }
        }

        override fun onStop(utteranceId: String?, interrupted: Boolean) {
          if (!utteranceId.isNullOrEmpty()) {
            Log.d(TAG, "TTS stopped utterance=$utteranceId interrupted=$interrupted")
            dispatchEvent("stop", utteranceId)
          }
        }

        @Deprecated("Deprecated in Android API 21")
        override fun onError(utteranceId: String?) {
          if (!utteranceId.isNullOrEmpty()) {
            Log.w(TAG, "TTS error utterance=$utteranceId")
            dispatchEvent("error", utteranceId)
          }
        }

        override fun onError(utteranceId: String?, errorCode: Int) {
          if (!utteranceId.isNullOrEmpty()) {
            Log.w(TAG, "TTS error utterance=$utteranceId code=$errorCode")
            dispatchEvent("error", utteranceId)
          }
        }
      },
    )
  }

  private fun installedVoices(engine: TextToSpeech): List<Voice> {
    val allVoices =
      try {
        engine.voices ?: emptySet()
      } catch (_: Exception) {
        emptySet()
      }
    return allVoices.filter { voice ->
      val features = voice.features
      features == null || !features.contains(TextToSpeech.Engine.KEY_FEATURE_NOT_INSTALLED)
    }
  }

  private fun listVoiceDescriptors(engine: TextToSpeech): List<VoiceDescriptor> {
    val defaultName =
      try {
        engine.defaultVoice?.name
      } catch (_: Exception) {
        null
      }
    return installedVoices(engine)
      .map { v ->
        VoiceDescriptor(
          name = v.name,
          lang = v.locale?.toLanguageTag().orEmpty(),
          isLocal = !v.isNetworkConnectionRequired,
          isDefault = defaultName != null && v.name == defaultName,
        )
      }
      .sortedWith(
        compareByDescending<VoiceDescriptor> { it.isLocal }
          .thenBy { it.lang }
          .thenBy { it.name },
      )
  }

  fun getVoicesJson(): String {
    val engine =
      synchronized(lock) {
        if (ready && !shutdown && !failed) tts else null
      } ?: return "[]"
    return SpeechHelpers.serializeVoicesJson(listVoiceDescriptors(engine))
  }

  fun speak(
    utteranceId: String,
    text: String,
    rate: Float = 1.0f,
    pitch: Float = 1.0f,
    lang: String = "en-US",
    interrupt: Boolean = true,
    voice: String = "",
  ) {
    val trimmed = text.trim()
    if (trimmed.isEmpty()) {
      dispatchEvent("done", utteranceId)
      return
    }
    val request =
      SpeakRequest(
        utteranceId = utteranceId,
        text = trimmed,
        rate = SpeechHelpers.clampFactor(rate, 1.0f),
        pitch = SpeechHelpers.clampFactor(pitch, 1.0f),
        lang = lang.trim().ifEmpty { "en-US" },
        voice = voice.trim(),
        interrupt = interrupt,
      )
    speakLockedOrDispatch(request)
  }

  private fun speakLockedOrDispatch(request: SpeakRequest) {
    val engine: TextToSpeech?
    synchronized(lock) {
      if (shutdown || failed) {
        dispatchEvent("error", request.utteranceId)
        return
      }
      if (!ready) {
        pendingRequest = request
        return
      }
      engine = tts
    }

    if (engine == null) {
      dispatchEvent("error", request.utteranceId)
      return
    }

    val availableVoices = installedVoices(engine)
    val descriptors = listVoiceDescriptors(engine)
    val matchedName = SpeechHelpers.selectVoiceName(descriptors, request.voice, request.lang)
    val matchedVoice = matchedName?.let { name -> availableVoices.firstOrNull { it.name == name } }

    if (matchedVoice != null) {
      engine.voice = matchedVoice
    } else {
      val locale = Locale.forLanguageTag(request.lang)
      val langStatus = engine.isLanguageAvailable(locale)
      if (langStatus >= TextToSpeech.LANG_AVAILABLE) {
        engine.language = locale
      }
    }
    engine.setSpeechRate(request.rate)
    engine.setPitch(request.pitch)

    val queueMode = if (request.interrupt) TextToSpeech.QUEUE_FLUSH else TextToSpeech.QUEUE_ADD
    Log.d(
      TAG,
      "Speaking utterance=${request.utteranceId} chars=${request.text.length} lang=${request.lang} voice=${matchedVoice?.name ?: "default"}",
    )
    val result = engine.speak(request.text, queueMode, null, request.utteranceId)
    if (result == TextToSpeech.ERROR) {
      Log.w(TAG, "engine.speak returned ERROR for utterance=${request.utteranceId}")
      dispatchEvent("error", request.utteranceId)
    }
  }

  fun stop() {
    val engine: TextToSpeech?
    synchronized(lock) {
      pendingRequest = null
      engine = if (ready && !shutdown) tts else null
    }
    engine?.stop()
  }

  fun shutdown() {
    val engine: TextToSpeech?
    synchronized(lock) {
      if (shutdown) return
      shutdown = true
      ready = false
      pendingRequest = null
      engine = tts
      tts = null
    }
    engine?.stop()
    engine?.shutdown()
  }

  private fun dispatchEvent(eventType: String, utteranceId: String) {
    mainHandler.post {
      val isClosed = synchronized(lock) { shutdown }
      if (!isClosed) {
        onEvent(eventType, utteranceId)
      }
    }
  }

  private inner class WebTtsBridge {
    @JavascriptInterface
    fun isAvailable(): Boolean = synchronized(lock) { !failed && !shutdown }

    @JavascriptInterface
    fun getVoicesJson(): String = this@DeviceSpeaker.getVoicesJson()

    @JavascriptInterface
    fun speak(
      utteranceId: String,
      text: String,
      rate: Float,
      pitch: Float,
      lang: String,
      interrupt: Boolean,
    ) {
      this@DeviceSpeaker.speak(utteranceId, text, rate, pitch, lang, interrupt, "")
    }

    @JavascriptInterface
    fun speakWithVoice(
      utteranceId: String,
      text: String,
      rate: Float,
      pitch: Float,
      lang: String,
      voice: String,
      interrupt: Boolean,
    ) {
      this@DeviceSpeaker.speak(utteranceId, text, rate, pitch, lang, interrupt, voice)
    }

    @JavascriptInterface
    fun stop() {
      this@DeviceSpeaker.stop()
    }
  }
}
