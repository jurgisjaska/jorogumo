package com.jurgisjaska.jorogumo.speech

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.media.audiofx.AcousticEchoCanceler
import android.media.audiofx.AutomaticGainControl
import android.media.audiofx.NoiseSuppressor
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.speech.RecognitionListener
import android.speech.RecognizerIntent
import android.speech.SpeechRecognizer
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
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlin.math.sqrt
import org.vosk.LibVosk
import org.vosk.LogLevel
import org.vosk.Model
import org.vosk.Recognizer

private const val LISTENER_TAG = "DeviceListener"
private const val SAMPLE_RATE = 16000
private const val READ_CHUNK_SHORTS = 2048 // 128ms per chunk at 16 kHz
private const val ACTIVE_SILENCE_COMMIT_MS = 1300L
private const val ACTIVE_NO_SPEECH_TIMEOUT_MS = 7500L
private const val ON_DEVICE_WATCHDOG_MS = 12000L
private const val MAX_ACTIVE_AUDIO_BYTES = SAMPLE_RATE * 2 * 20 // 20 seconds max
private const val MIN_STT_AUDIO_BYTES = SAMPLE_RATE * 2 / 4 // 250ms minimum audio
private const val PRE_SPEECH_RING_CHUNKS = 12 // ~1.5s pre-speech context so soft starts never clip
private const val WAKE_STANDBY_WARMUP_CHUNKS = 2 // ~256ms discarded on wake resume to drop mic/echo transients
private const val SPEECH_RMS_THRESHOLD = 220.0
private const val BRAIN_STT_CONNECT_TIMEOUT_MS = 2000
private const val BRAIN_STT_READ_TIMEOUT_MS = 20000

internal data class WakeMatch(
  val matched: Boolean,
  val command: String,
)

internal data class BrainTranscribeResult(
  val text: String,
  val speakerId: String = "",
  val speakerName: String = "",
  val speakerConfidence: Double = 0.0,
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

  private val defaultCharacterNames = listOf("Rocky", "TARS", "J.A.R.V.I.S.")
  private const val MAX_BIASING_STRINGS = 80

  private val switchCommandRegex =
    Regex(
      """(?iu)^((?:(?:hey|ok|okay|hi|hello|please|can\s+you|could\s+you|would\s+you)\s+|[\p{L}\p{N}.'-]+[,:]?\s+){0,4}?(?:switch|change)(?:\s+(?:character|voice|back|over))?\s+to)\s+(.+?)\s*$""",
    )

  private val knownCharacterSttAliases: Map<String, List<String>> =
    mapOf(
      "rocky" to listOf("rockie", "roki", "roky", "rocki", "raqui", "raki", "roccy", "rokie", "rokey", "rockey"),
      "tars" to
        listOf(
          "taurus",
          "tarus",
          "tauras",
          "tarrus",
          "tarz",
          "tares",
          "tarse",
          "taras",
          "torres",
          "tors",
          "tours",
          "tarez",
          "tarrs",
          "tarsus",
          "tarsis",
          "dars",
        ),
      "jarvis" to listOf("jarves", "jarvus", "jarviss", "gervis", "charvis", "jarbas", "jarvas", "jarvish"),
    )

  /**
   * Parses a lightweight JSON string array (e.g. ["Rocky","TARS","J.A.R.V.I.S."]) into trimmed non-empty strings.
   */
  fun parseStringArrayJson(json: String?): List<String> {
    val raw = json?.trim().orEmpty()
    if (!raw.startsWith("[") || !raw.endsWith("]")) return emptyList()
    val itemRegex = Regex("\"((?:\\\\.|[^\"\\\\])*)\"")
    val out = LinkedHashSet<String>()
    for (match in itemRegex.findAll(raw)) {
      val value =
        match.groupValues[1]
          .replace("\\\"", "\"")
          .replace("\\\\", "\\")
          .trim()
      if (value.isNotEmpty()) {
        out.add(value)
      }
    }
    return out.toList()
  }

  private fun compactAlphaNum(raw: String?): String =
    raw
      ?.lowercase(Locale.ROOT)
      ?.filter { it.isLetterOrDigit() }
      .orEmpty()

  private fun spokenBiasingForms(name: String): List<String> {
    val clean = name.trim()
    if (clean.isEmpty()) return emptyList()
    val forms = LinkedHashSet<String>()
    forms.add(clean)
    if (clean.contains('.')) {
      val noDots = clean.replace(".", "").trim()
      if (noDots.isNotEmpty()) {
        val titled =
          noDots.lowercase(Locale.ROOT).replaceFirstChar { ch ->
            if (ch.isLowerCase()) ch.titlecase(Locale.ROOT) else ch.toString()
          }
        forms.add(titled)
      }
    }
    if (clean.length >= 3 && clean == clean.uppercase(Locale.ROOT) && clean.all { it.isLetter() }) {
      val titled =
        clean.lowercase(Locale.ROOT).replaceFirstChar { ch ->
          if (ch.isLowerCase()) ch.titlecase(Locale.ROOT) else ch.toString()
        }
      forms.add(titled)
    }
    return forms.toList()
  }

  private fun consonantSkeleton(compact: String): String {
    if (compact.isEmpty()) return ""
    val sb = StringBuilder()
    var prev = '\u0000'
    for (i in compact.indices) {
      val ch = compact[i]
      val isVowel = ch == 'a' || ch == 'e' || ch == 'i' || ch == 'o' || ch == 'u' || ch == 'y'
      if (i == 0 || !isVowel) {
        if (ch != prev) {
          sb.append(ch)
          prev = ch
        }
      }
    }
    return sb.toString()
  }

  private fun samePhoneticInitial(a: Char, b: Char): Boolean {
    if (a == b) return true
    val pair = setOf(a, b)
    return pair == setOf('t', 'd') || pair == setOf('c', 'k') || pair == setOf('j', 'g')
  }

  private fun levenshteinDistance(a: String, b: String): Int {
    if (a.isEmpty()) return b.length
    if (b.isEmpty()) return a.length
    var prev = IntArray(b.length + 1) { it }
    var curr = IntArray(b.length + 1)
    for (i in 1..a.length) {
      curr[0] = i
      for (j in 1..b.length) {
        val cost = if (a[i - 1] == b[j - 1]) 0 else 1
        curr[j] = minOf(prev[j] + 1, curr[j - 1] + 1, prev[j - 1] + cost)
      }
      val tmp = prev
      prev = curr
      curr = tmp
    }
    return prev[b.length]
  }

  private fun cleanSwitchTarget(raw: String): String {
    var cleaned =
      raw
        .lowercase(Locale.ROOT)
        .replace(Regex("[^\\p{L}\\p{N}\\s]+"), " ")
        .replace(Regex("\\s+"), " ")
        .trim()
    while (true) {
      val before = cleaned
      for (prefix in listOf("the ", "character ", "voice ", "to ")) {
        if (cleaned.startsWith(prefix)) {
          cleaned = cleaned.removePrefix(prefix).trim()
        }
      }
      for (suffix in listOf(" please", " now", " character", " voice", " mode", " for me")) {
        if (cleaned.endsWith(suffix)) {
          cleaned = cleaned.removeSuffix(suffix).trim()
        }
      }
      if (cleaned == before) break
    }
    return cleaned
  }

  private fun containsExactCharacterName(transcript: String, characterNames: List<String>): Boolean {
    val roster = if (characterNames.isNotEmpty()) characterNames else defaultCharacterNames
    for (name in roster) {
      for (form in spokenBiasingForms(name)) {
        val tokens =
          form
            .lowercase(Locale.ROOT)
            .replace(Regex("[^\\p{L}\\p{N}\\s]+"), " ")
            .trim()
            .split(Regex("\\s+"))
            .filter { it.isNotEmpty() }
        if (tokens.isEmpty()) continue
        val pattern = tokens.joinToString("[\\s.,'-]+") { Regex.escape(it) }
        val regex = Regex("(?iu)(?:^|[^\\p{L}\\p{N}])($pattern)(?:$|[^\\p{L}\\p{N}])")
        if (regex.containsMatchIn(transcript)) {
          return true
        }
      }
    }
    return false
  }

  /**
   * Resolves a spoken character target (including common STT mishearings like "Taurus" -> "TARS")
   * against the known character roster.
   */
  fun matchKnownCharacter(query: String?, characterNames: List<String> = defaultCharacterNames): String? {
    val roster = if (characterNames.isNotEmpty()) characterNames else defaultCharacterNames
    val cleaned = cleanSwitchTarget(query.orEmpty())
    if (cleaned.isEmpty()) return null
    val needle = compactAlphaNum(cleaned)
    if (needle.isEmpty()) return null
    val words = cleaned.split(' ').filter { it.isNotEmpty() }.map { compactAlphaNum(it) }.filter { it.isNotEmpty() }

    // 1. Exact compact match (e.g. "tars" == "TARS", "jarvis" == "J.A.R.V.I.S.").
    for (name in roster) {
      if (compactAlphaNum(name) == needle) return name
    }

    // 2. Known phonetic/STT alias match on full target or individual words.
    for (name in roster) {
      val key = compactAlphaNum(name)
      val aliases = knownCharacterSttAliases[key] ?: continue
      if (needle in aliases || words.any { it in aliases }) {
        return name
      }
    }

    // 3. Prefix/substring match for multi-word descriptions (e.g. "rocky the alien").
    for (name in roster) {
      val cand = compactAlphaNum(name)
      if ((needle.length >= 3 && cand.startsWith(needle)) || (cand.length >= 3 && needle.contains(cand))) {
        return name
      }
    }

    // 4. Phonetic consonant-skeleton match (e.g. "taurus" -> "trs" == "tars" -> "trs").
    val probeTokens = LinkedHashSet<String>().apply {
      add(needle)
      addAll(words)
    }
    var bestPhoneticName: String? = null
    var bestPhoneticDist = Int.MAX_VALUE
    for (token in probeTokens) {
      if (token.length < 3) continue
      val tokenSkel = consonantSkeleton(token)
      if (tokenSkel.length < 3) continue
      for (name in roster) {
        val cand = compactAlphaNum(name)
        if (cand.length < 3) continue
        if (!samePhoneticInitial(token.first(), cand.first())) continue
        if (consonantSkeleton(cand) != tokenSkel) continue
        val dist = levenshteinDistance(token, cand)
        if (dist <= 3 && dist < bestPhoneticDist) {
          bestPhoneticDist = dist
          bestPhoneticName = name
        }
      }
    }
    if (bestPhoneticName != null) {
      return bestPhoneticName
    }

    // 5. Light Levenshtein fuzzy match.
    var bestName: String? = null
    var bestDist = Int.MAX_VALUE
    for (token in probeTokens) {
      if (token.length < 3) continue
      for (name in roster) {
        val cand = compactAlphaNum(name)
        if (cand.length < 3) continue
        val maxDist = if (cand.length >= 5) 2 else 1
        val dist = levenshteinDistance(token, cand)
        if (dist <= maxDist && dist < bestDist) {
          bestDist = dist
          bestName = name
        }
      }
    }
    return bestName
  }

  /**
   * Selects the best recognition hypothesis from Android SpeechRecognizer N-best results,
   * preferring hypotheses that contain an exact known character name (especially in switch commands)
   * over common phonetic mishearings like "Taurus" for "TARS".
   */
  fun selectBestTranscript(matches: List<String>?, characterNames: List<String> = defaultCharacterNames): String {
    val candidates = matches?.map { it.trim() }?.filter { it.isNotEmpty() }.orEmpty()
    if (candidates.isEmpty()) return ""
    if (candidates.size == 1) return candidates.first()

    val roster = if (characterNames.isNotEmpty()) characterNames else defaultCharacterNames
    val top = candidates.first()

    // If any candidate is a switch command, prefer the one whose target exactly matches a known character.
    val topSwitch = switchCommandRegex.matchEntire(top)
    if (topSwitch != null) {
      val exactRosterKeys = roster.map { compactAlphaNum(it) }.toSet()
      val topTargetKey = compactAlphaNum(cleanSwitchTarget(topSwitch.groupValues[2]))
      if (topTargetKey !in exactRosterKeys) {
        for (cand in candidates.drop(1)) {
          val candSwitch = switchCommandRegex.matchEntire(cand) ?: continue
          val candTargetKey = compactAlphaNum(cleanSwitchTarget(candSwitch.groupValues[2]))
          if (candTargetKey in exactRosterKeys) {
            return cand
          }
        }
      }
    }

    // Even outside switch commands, prefer a closely matching N-best alternative that names a known character.
    if (!containsExactCharacterName(top, roster)) {
      val topWordCount = top.split(Regex("\\s+")).size
      for (cand in candidates.drop(1)) {
        val candWordCount = cand.split(Regex("\\s+")).size
        if (abs(candWordCount - topWordCount) <= 1 && containsExactCharacterName(cand, roster)) {
          return cand
        }
      }
    }

    return top
  }

  /**
   * Repairs STT character-name mishearings specifically inside explicit switch/change commands
   * (e.g. "switch to Taurus" -> "switch to TARS"), while leaving normal conversation untouched.
   */
  fun normalizeSwitchCommandTranscript(
    transcript: String?,
    characterNames: List<String> = defaultCharacterNames,
  ): String {
    val text = transcript?.trim().orEmpty()
    if (text.isEmpty()) return ""
    val match = switchCommandRegex.matchEntire(text) ?: return text
    val prefix = match.groupValues[1].trim()
    val rawTarget = match.groupValues[2].trim()
    val roster = if (characterNames.isNotEmpty()) characterNames else defaultCharacterNames
    val matchedName = matchKnownCharacter(rawTarget, roster) ?: return text
    return "$prefix $matchedName"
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
      "tars" -> aliases.addAll(listOf("taurus", "tarz", "tares", "tarse", "torres", "taras"))
      "jarvis" -> aliases.addAll(listOf("jarves", "jarvus", "charvis"))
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
   * Builds biasing phrases for Android 13+ on-device SpeechRecognizer so character names
   * (including spoken-case forms like "Tars" alongside "TARS") and full switch command phrases
   * are recognized accurately.
   */
  fun buildBiasingStrings(
    activeCharacterName: String?,
    characterNames: List<String> = emptyList(),
  ): ArrayList<String> {
    val phrases = LinkedHashSet<String>()
    fun addPhrase(value: String) {
      val trimmed = value.trim()
      if (trimmed.isNotEmpty() && phrases.size < MAX_BIASING_STRINGS) {
        phrases.add(trimmed)
      }
    }

    val roster = LinkedHashSet<String>()
    val cleanActive = activeCharacterName?.trim().orEmpty()
    if (cleanActive.isNotEmpty()) {
      roster.add(cleanActive)
    }
    for (name in characterNames) {
      val trimmed = name.trim()
      if (trimmed.isNotEmpty()) {
        roster.add(trimmed)
      }
    }
    for (starter in defaultCharacterNames) {
      roster.add(starter)
    }

    // 1. Character names and natural-case spoken variants (e.g. "TARS" + "Tars", "J.A.R.V.I.S." + "Jarvis").
    for (name in roster) {
      for (form in spokenBiasingForms(name)) {
        addPhrase(form)
      }
    }

    // 2. Full switch/change command phrases with each character name to strongly bias USM decoding.
    for (name in roster) {
      for (form in spokenBiasingForms(name)) {
        addPhrase("switch to $form")
        addPhrase("change to $form")
      }
      val primarySpoken = spokenBiasingForms(name).lastOrNull() ?: name
      addPhrase("switch character to $primarySpoken")
      addPhrase("change character to $primarySpoken")
      addPhrase("switch voice to $primarySpoken")
      addPhrase("change voice to $primarySpoken")
      addPhrase("switch back to $primarySpoken")
      addPhrase("change back to $primarySpoken")
    }

    // 3. Household names and core instant voice commands.
    for (fixed in listOf(
      "Jorogumo",
      "Jurgis",
      "Jurgi",
      "Ema",
      "Danutė",
      "Danute",
      "change to",
      "switch to",
      "change character to",
      "switch character to",
      "change voice to",
      "switch voice to",
      "switch back to",
      "change back to",
      "talk demo",
      "play demo",
      "stop",
      "stop listening",
      "end conversation",
    )) {
      addPhrase(fixed)
    }

    return ArrayList(phrases)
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

  /**
   * Peak-normalizes quiet 16-bit little-endian PCM up to ~70% full scale (capped at 6x gain)
   * so soft desk-distance speech transcribes reliably without amplifying pure silence.
   */
  fun normalizePcm16(pcmBytes: ByteArray): ByteArray {
    val sampleCount = pcmBytes.size / 2
    if (sampleCount <= 0) return pcmBytes

    var peak = 0
    for (i in 0 until sampleCount) {
      val lo = pcmBytes[i * 2].toInt() and 0xFF
      val hi = pcmBytes[i * 2 + 1].toInt()
      val sample = (hi shl 8) or lo
      val mag = abs(sample)
      if (mag > peak) peak = mag
    }

    // Ignore near-silence (< ~1% full scale) or already well-leveled audio (>= 55% full scale).
    if (peak < 350 || peak >= 18000) {
      return pcmBytes
    }

    val targetPeak = 23000.0
    val gain = (targetPeak / peak.toDouble()).coerceIn(1.0, 6.0)
    if (gain <= 1.05) {
      return pcmBytes
    }

    val out = ByteArray(pcmBytes.size)
    for (i in 0 until sampleCount) {
      val lo = pcmBytes[i * 2].toInt() and 0xFF
      val hi = pcmBytes[i * 2 + 1].toInt()
      val sample = (hi shl 8) or lo
      val scaled = (sample * gain).roundToInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt())
      out[i * 2] = (scaled and 0xFF).toByte()
      out[i * 2 + 1] = ((scaled ushr 8) and 0xFF).toByte()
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
   * Reports whether [transcript] is a standalone stop/end-conversation phrase (e.g. "stop",
   * "stop listening", "end conversation", "rocky stop") that can be committed immediately
   * without waiting for a Brain Whisper STT roundtrip.
   */
  fun isStopCommand(transcript: String?, characterName: String? = null): Boolean {
    var cleaned =
      transcript
        ?.lowercase(Locale.ROOT)
        ?.replace(Regex("[^\\p{L}\\p{N}\\s]+"), " ")
        ?.replace(Regex("\\s+"), " ")
        ?.trim()
        .orEmpty()
    if (cleaned.isEmpty()) return false

    for (prefix in listOf("please ", "hey ", "ok ", "okay ")) {
      if (cleaned.startsWith(prefix)) {
        cleaned = cleaned.removePrefix(prefix).trim()
      }
    }

    val stopPhrases =
      setOf(
        "stop",
        "stop listening",
        "stop talking",
        "stop speaking",
        "stop conversation",
        "stop the conversation",
        "end conversation",
        "end the conversation",
        "cancel",
      )
    if (cleaned in stopPhrases) return true

    for (alias in wakeAliases(characterName)) {
      if (cleaned.startsWith("$alias ") && cleaned.removePrefix("$alias ").trim() in stopPhrases) {
        return true
      }
      if (cleaned.endsWith(" $alias") && cleaned.removeSuffix(" $alias").trim() in stopPhrases) {
        return true
      }
    }
    return false
  }

  /**
   * Extracts the recognized "text" string from the Brain's /admin/stt/transcribe JSON envelope.
   */
  fun extractTranscribeText(json: String?): String = extractTranscribeResult(json).text

  /**
   * Extracts transcript text and optional detected household speaker metadata from /admin/stt/transcribe.
   */
  fun extractTranscribeResult(json: String?): BrainTranscribeResult {
    val raw = json?.trim().orEmpty()
    if (raw.isEmpty()) return BrainTranscribeResult("")

    fun extractStringField(field: String): String {
      val regex = Regex("\"$field\"\\s*:\\s*\"((?:\\\\.|[^\"\\\\])*)\"")
      val match = regex.find(raw) ?: return ""
      return match.groupValues[1]
        .replace("\\\"", "\"")
        .replace("\\n", " ")
        .replace("\\r", " ")
        .replace("\\\\", "\\")
        .replace(Regex("\\s+"), " ")
        .trim()
    }

    val confMatch = Regex("\"speaker_confidence\"\\s*:\\s*([0-9]+(?:\\.[0-9]+)?)").find(raw)
    val conf = confMatch?.groupValues?.get(1)?.toDoubleOrNull() ?: 0.0

    return BrainTranscribeResult(
      text = extractStringField("text"),
      speakerId = extractStringField("speaker_id"),
      speakerName = extractStringField("speaker_name"),
      speakerConfidence = conf,
    )
  }

  fun buildSpeakerEventJson(id: String, name: String, confidence: Double): String {
    val qId = SpeechHelpers.quoteJsString(id)
    val qName = SpeechHelpers.quoteJsString(name)
    val confStr = String.format(Locale.US, "%.3f", confidence.coerceIn(0.0, 1.0))
    return "{\"id\":$qId,\"name\":$qName,\"confidence\":$confStr}"
  }
}

private enum class ListenMode {
  IDLE,
  WAKE_STANDBY,
  ACTIVE_LISTEN,
}

/**
 * Hybrid speech listener for the Android face kiosk:
 * - Continuous, silent on-device wake-word standby via Vosk + AudioRecord (zero chimes).
 * - High-accuracy on-device speech-to-text via Android 12+ On-Device SpeechRecognizer
 *   (Google Tensor / Pixel USM on-device ASR with punctuation & character-name biasing).
 * - Automatic fallback to AudioRecord + Brain Whisper STT on devices without on-device ASR.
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
  @Volatile private var appPaused = false
  @Volatile private var wakeWord = "Rocky"
  @Volatile private var wakeLang = "en-US"
  @Volatile private var wakeGrammarVersion = 0
  @Volatile private var knownCharacters: List<String> = listOf("Rocky", "TARS", "J.A.R.V.I.S.")

  @Volatile private var desiredMode = ListenMode.IDLE
  @Volatile private var forceCommitActive = false
  @Volatile private var pendingManualStart = false

  @Volatile private var onDeviceSttUnavailable = false
  @Volatile private var preferBrainStt = false
  @Volatile private var onDeviceActive = false
  private var onDeviceRecognizer: SpeechRecognizer? = null
  private var onDeviceSessionId = 0L
  private var onDeviceWatchdog: Runnable? = null

  private val loopRunning = AtomicBoolean(false)
  private var workerThread: Thread? = null

  val jsBridge: Any = WebSttBridge()

  init {
    try {
      LibVosk.setLogLevel(LogLevel.WARNINGS)
    } catch (err: Throwable) {
      Log.w(LISTENER_TAG, "LibVosk.setLogLevel failed", err)
    }
    val onDeviceAvail = isOnDeviceSttSupported()
    Log.i(LISTENER_TAG, "Initialized DeviceListener (onDeviceSpeechRecognizer=$onDeviceAvail, sdk=${Build.VERSION.SDK_INT})")
    ensureModelLoadedAsync()
  }

  fun isAvailable(): Boolean = !shutdown

  private fun isOnDeviceSttSupported(): Boolean {
    if (preferBrainStt || onDeviceSttUnavailable || Build.VERSION.SDK_INT < Build.VERSION_CODES.S) {
      return false
    }
    return try {
      SpeechRecognizer.isOnDeviceRecognitionAvailable(appContext)
    } catch (err: Throwable) {
      Log.w(LISTENER_TAG, "isOnDeviceRecognitionAvailable check failed", err)
      false
    }
  }

  fun setSpeakerIdEnabled(enabled: Boolean) {
    if (preferBrainStt != enabled) {
      preferBrainStt = enabled
      Log.i(LISTENER_TAG, "Speaker voiceprint ID routing via Brain Whisper STT enabled=$enabled")
    }
  }

  fun setCharacterNames(namesJson: String?) {
    val parsed = ListenerHelpers.parseStringArrayJson(namesJson)
    if (parsed.isNotEmpty() && parsed != knownCharacters) {
      knownCharacters = parsed
      Log.i(LISTENER_TAG, "Updated known character roster for STT biasing: $parsed")
    }
  }

  private fun isWakeAllowedLocked(): Boolean = wakeEnabled && !wakePaused && !appPaused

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
      if (!isWakeAllowedLocked() && desiredMode == ListenMode.WAKE_STANDBY) {
        desiredMode = ListenMode.IDLE
      } else if (isWakeAllowedLocked() && desiredMode == ListenMode.IDLE) {
        desiredMode = ListenMode.WAKE_STANDBY
      }
    }
    reconcileEngine()
  }

  fun setWakePaused(paused: Boolean) {
    synchronized(stateLock) {
      if (shutdown) return
      wakePaused = paused
      if (!isWakeAllowedLocked()) {
        if (desiredMode == ListenMode.WAKE_STANDBY) {
          desiredMode = ListenMode.IDLE
        }
      } else if (desiredMode == ListenMode.IDLE) {
        desiredMode = ListenMode.WAKE_STANDBY
      }
    }
    reconcileEngine()
  }

  fun setAppPaused(paused: Boolean) {
    synchronized(stateLock) {
      if (shutdown) return
      appPaused = paused
      if (!isWakeAllowedLocked()) {
        if (desiredMode == ListenMode.WAKE_STANDBY) {
          desiredMode = ListenMode.IDLE
        }
      } else if (desiredMode == ListenMode.IDLE) {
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
      wakePaused = false
      forceCommitActive = false
      desiredMode = ListenMode.ACTIVE_LISTEN
    }
    reconcileEngine()
  }

  fun stop() {
    val wasOnDevice: Boolean
    synchronized(stateLock) {
      if (shutdown) return
      wasOnDevice = onDeviceActive
      if (desiredMode == ListenMode.ACTIVE_LISTEN && !wasOnDevice) {
        forceCommitActive = true
      }
    }
    if (wasOnDevice) {
      mainHandler.post {
        try {
          onDeviceRecognizer?.stopListening()
        } catch (_: Throwable) {}
      }
    }
  }

  fun cancel() {
    var wasActive = false
    synchronized(stateLock) {
      if (shutdown) return
      pendingManualStart = false
      forceCommitActive = false
      wasActive = desiredMode == ListenMode.ACTIVE_LISTEN || onDeviceActive
      desiredMode = if (isWakeAllowedLocked()) ListenMode.WAKE_STANDBY else ListenMode.IDLE
    }
    if (onDeviceActive) {
      mainHandler.post { teardownOnDeviceRecognizerLocked() }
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
        wakePaused = false
        desiredMode = ListenMode.ACTIVE_LISTEN
      } else if (isWakeAllowedLocked() && desiredMode == ListenMode.IDLE) {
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
    mainHandler.post { teardownOnDeviceRecognizerLocked() }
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

    // Active listening prefers Android 12+ On-Device SpeechRecognizer (Pixel Tensor USM)
    // once Vosk's AudioRecord loop has released the microphone.
    if (modeNow == ListenMode.ACTIVE_LISTEN && isOnDeviceSttSupported()) {
      if (loopRunning.get()) {
        // runAudioLoop will see ACTIVE_LISTEN + on-device STT, release AudioRecord, and trigger start in finally.
        return
      }
      if (!onDeviceActive) {
        mainHandler.post { startOnDeviceRecognitionOnMain() }
      }
      return
    }

    if (onDeviceActive) {
      // Wait for on-device recognizer to tear down before claiming AudioRecord for wake standby.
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

  private fun teardownOnDeviceRecognizerLocked() {
    onDeviceWatchdog?.let { mainHandler.removeCallbacks(it) }
    onDeviceWatchdog = null
    val rec = onDeviceRecognizer
    onDeviceRecognizer = null
    onDeviceActive = false
    if (rec != null) {
      try {
        rec.cancel()
      } catch (_: Throwable) {}
      try {
        rec.destroy()
      } catch (_: Throwable) {}
    }
  }

  private fun startOnDeviceRecognitionOnMain() {
    if (shutdown) return
    if (synchronized(stateLock) { desiredMode != ListenMode.ACTIVE_LISTEN }) {
      reconcileEngine()
      return
    }
    if (loopRunning.get()) {
      // Wait briefly for Vosk AudioRecord thread to release mic cleanly.
      mainHandler.postDelayed({ startOnDeviceRecognitionOnMain() }, 40L)
      return
    }
    if (!isOnDeviceSttSupported()) {
      reconcileEngine()
      return
    }

    teardownOnDeviceRecognizerLocked()

    val sessionId = ++onDeviceSessionId
    val lang = wakeLang
    val activeChar = wakeWord
    var latestPartial = ""
    var heardSpeech = false
    var completed = false

    fun finishSession(
      fallbackToWhisper: Boolean = false,
      holdWakeUntilResumed: Boolean = false,
    ) {
      if (completed || sessionId != onDeviceSessionId) return
      completed = true
      teardownOnDeviceRecognizerLocked()
      synchronized(stateLock) {
        if (fallbackToWhisper) {
          onDeviceSttUnavailable = true
          // Keep desiredMode = ACTIVE_LISTEN so reconcileEngine falls back to AudioRecord + Whisper.
        } else if (holdWakeUntilResumed) {
          // Hold wake standby paused while JS submits the transcript and plays the assistant reply;
          // JS explicitly resumes wake via setWakePaused(false) after playback + echo cooldown.
          wakePaused = true
          if (desiredMode == ListenMode.ACTIVE_LISTEN || desiredMode == ListenMode.WAKE_STANDBY) {
            desiredMode = ListenMode.IDLE
          }
        } else if (desiredMode == ListenMode.ACTIVE_LISTEN) {
          desiredMode = if (isWakeAllowedLocked()) ListenMode.WAKE_STANDBY else ListenMode.IDLE
        }
      }
      if (!shutdown && !holdWakeUntilResumed) {
        mainHandler.postDelayed({ reconcileEngine() }, 80L)
      }
    }

    val recognizer =
      try {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
          SpeechRecognizer.createOnDeviceSpeechRecognizer(appContext)
        } else {
          null
        }
      } catch (err: Throwable) {
        Log.w(LISTENER_TAG, "createOnDeviceSpeechRecognizer failed; falling back to Whisper", err)
        null
      }

    if (recognizer == null) {
      finishSession(fallbackToWhisper = true)
      return
    }

    onDeviceRecognizer = recognizer
    onDeviceActive = true

    val watchdog =
      Runnable {
        if (completed || sessionId != onDeviceSessionId) return@Runnable
        Log.d(LISTENER_TAG, "On-device SpeechRecognizer timed out")
        val partial = ListenerHelpers.normalizeSwitchCommandTranscript(latestPartial, knownCharacters)
        finishSession(fallbackToWhisper = false, holdWakeUntilResumed = partial.isNotEmpty())
        if (partial.isNotEmpty()) {
          Log.i(LISTENER_TAG, "On-device STT timeout using partial: '$partial'")
          dispatchEvent("result", partial)
        } else {
          dispatchEvent("error", "speech_timeout")
        }
      }
    onDeviceWatchdog = watchdog
    mainHandler.postDelayed(watchdog, ON_DEVICE_WATCHDOG_MS)

    recognizer.setRecognitionListener(
      object : RecognitionListener {
        override fun onReadyForSpeech(params: Bundle?) {
          if (completed || sessionId != onDeviceSessionId) return
          Log.d(LISTENER_TAG, "On-device SpeechRecognizer ready (lang=$lang)")
          dispatchEvent("ready", "")
        }

        override fun onBeginningOfSpeech() {
          if (completed || sessionId != onDeviceSessionId) return
          heardSpeech = true
          // Extend watchdog while user is actively speaking.
          onDeviceWatchdog?.let {
            mainHandler.removeCallbacks(it)
            mainHandler.postDelayed(it, 20000L)
          }
          dispatchEvent("speech_start", "")
        }

        override fun onRmsChanged(rmsdB: Float) = Unit

        override fun onBufferReceived(buffer: ByteArray?) = Unit

        override fun onEndOfSpeech() {
          if (completed || sessionId != onDeviceSessionId) return
          // Give the recognizer up to 3s after end-of-speech to finalize results.
          onDeviceWatchdog?.let {
            mainHandler.removeCallbacks(it)
            mainHandler.postDelayed(it, 3500L)
          }
        }

        override fun onPartialResults(partialResults: Bundle?) {
          if (completed || sessionId != onDeviceSessionId) return
          val partial = ListenerHelpers.firstNonBlank(partialResults?.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION))
          if (partial.isNotEmpty() && partial != latestPartial) {
            latestPartial = partial
            heardSpeech = true
            dispatchEvent("partial", partial)
          }
        }

        override fun onResults(results: Bundle?) {
          if (completed || sessionId != onDeviceSessionId) return
          val matches = results?.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION)
          val selected = ListenerHelpers.selectBestTranscript(matches, knownCharacters).ifEmpty { latestPartial.trim() }
          val text = ListenerHelpers.normalizeSwitchCommandTranscript(selected, knownCharacters)
          finishSession(fallbackToWhisper = false, holdWakeUntilResumed = text.isNotEmpty())
          if (text.isNotEmpty()) {
            Log.i(LISTENER_TAG, "On-device SpeechRecognizer result: '$text' (candidates=$matches)")
            dispatchEvent("result", text)
          } else {
            dispatchEvent("error", "no_match")
          }
        }

        override fun onError(error: Int) {
          if (completed || sessionId != onDeviceSessionId) return
          val partial = ListenerHelpers.normalizeSwitchCommandTranscript(latestPartial, knownCharacters)
          Log.w(LISTENER_TAG, "On-device SpeechRecognizer error=$error (heardSpeech=$heardSpeech, partial='$partial')")

          // Permanent unavailability errors -> fall back seamlessly to AudioRecord + Brain Whisper.
          val shouldFallback =
            error == SpeechRecognizer.ERROR_LANGUAGE_NOT_SUPPORTED ||
              error == SpeechRecognizer.ERROR_LANGUAGE_UNAVAILABLE ||
              error == SpeechRecognizer.ERROR_CANNOT_CHECK_SUPPORT ||
              error == SpeechRecognizer.ERROR_CANNOT_LISTEN_TO_DOWNLOAD_EVENTS ||
              error == SpeechRecognizer.ERROR_SERVER_DISCONNECTED

          if (shouldFallback) {
            finishSession(fallbackToWhisper = true)
            return
          }

          val willCommitPartial =
            partial.isNotEmpty() && (error == SpeechRecognizer.ERROR_NO_MATCH || error == SpeechRecognizer.ERROR_SPEECH_TIMEOUT)
          finishSession(fallbackToWhisper = false, holdWakeUntilResumed = willCommitPartial)

          if (willCommitPartial) {
            Log.i(LISTENER_TAG, "On-device SpeechRecognizer committing partial after error=$error: '$partial'")
            dispatchEvent("result", partial)
            return
          }

          when (error) {
            SpeechRecognizer.ERROR_SPEECH_TIMEOUT -> dispatchEvent("error", "speech_timeout")
            SpeechRecognizer.ERROR_NO_MATCH -> dispatchEvent("error", "no_match")
            SpeechRecognizer.ERROR_INSUFFICIENT_PERMISSIONS -> dispatchEvent("error", "permission_denied")
            else -> dispatchEvent("error", "audio")
          }
        }

        override fun onEvent(eventType: Int, params: Bundle?) = Unit
      },
    )

    val intent =
      Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).apply {
        putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
        putExtra(RecognizerIntent.EXTRA_LANGUAGE, lang)
        putExtra(RecognizerIntent.EXTRA_PARTIAL_RESULTS, true)
        putExtra(RecognizerIntent.EXTRA_MAX_RESULTS, 5)
        putExtra(RecognizerIntent.EXTRA_PREFER_OFFLINE, true)
        putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_COMPLETE_SILENCE_LENGTH_MILLIS, 1400L)
        putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_POSSIBLY_COMPLETE_SILENCE_LENGTH_MILLIS, 1100L)
        putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_MINIMUM_LENGTH_MILLIS, 500L)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
          putExtra(RecognizerIntent.EXTRA_ENABLE_FORMATTING, RecognizerIntent.FORMATTING_OPTIMIZE_LATENCY)
          putStringArrayListExtra(
            RecognizerIntent.EXTRA_BIASING_STRINGS,
            ListenerHelpers.buildBiasingStrings(activeChar, knownCharacters),
          )
        }
      }

    try {
      recognizer.startListening(intent)
    } catch (err: Throwable) {
      Log.w(LISTENER_TAG, "On-device SpeechRecognizer.startListening failed; falling back to Whisper", err)
      finishSession(fallbackToWhisper = true)
    }
  }

  @SuppressLint("MissingPermission")
  private fun runAudioLoop() {
    var recorder: AudioRecord? = null
    var noiseSuppressor: NoiseSuppressor? = null
    var echoCanceler: AcousticEchoCanceler? = null
    var gainControl: AutomaticGainControl? = null
    var wakeRecognizer: Recognizer? = null
    var activeRecognizer: Recognizer? = null
    var currentWakeGrammarVersion = -1
    var currentMode = ListenMode.IDLE

    var activeStartedAtMs = 0L
    var activeLastSpeechMs = 0L
    var activeLastPartial = ""
    var activeHeardSpeech = false
    var consecutiveLoudChunks = 0
    var wakeWarmupChunksRemaining = 0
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

    fun releaseAudioEffects() {
      try {
        noiseSuppressor?.release()
      } catch (_: Exception) {}
      noiseSuppressor = null
      try {
        echoCanceler?.release()
      } catch (_: Exception) {}
      echoCanceler = null
      try {
        gainControl?.release()
      } catch (_: Exception) {}
      gainControl = null
    }

    fun stopRecorder() {
      releaseAudioEffects()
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
      val sessionId = created.audioSessionId
      try {
        if (NoiseSuppressor.isAvailable()) {
          noiseSuppressor = NoiseSuppressor.create(sessionId)?.apply { enabled = true }
        }
      } catch (_: Throwable) {}
      try {
        if (AcousticEchoCanceler.isAvailable()) {
          echoCanceler = AcousticEchoCanceler.create(sessionId)?.apply { enabled = true }
        }
      } catch (_: Throwable) {}
      try {
        if (AutomaticGainControl.isAvailable()) {
          gainControl = AutomaticGainControl.create(sessionId)?.apply { enabled = true }
        }
      } catch (_: Throwable) {}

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
      val rawPcmBytes = activeAudioPcm.toByteArray()
      activeAudioPcm.reset()
      preSpeechRing.clear()
      forceCommitActive = false

      val hasTranscriptToDeliver =
        ListenerHelpers.isStopCommand(voskFallback, wakeWord) ||
          rawPcmBytes.size >= MIN_STT_AUDIO_BYTES ||
          voskFallback.isNotEmpty()

      synchronized(stateLock) {
        if (hasTranscriptToDeliver) {
          // Hold wake standby paused until JS finishes processing/speaking or Brain STT returns no_match.
          wakePaused = true
          desiredMode = ListenMode.IDLE
        } else {
          desiredMode = if (isWakeAllowedLocked()) ListenMode.WAKE_STANDBY else ListenMode.IDLE
        }
      }
      currentMode = ListenMode.IDLE

      if (ListenerHelpers.isStopCommand(voskFallback, wakeWord)) {
        Log.i(LISTENER_TAG, "Recognized stop command (vosk): '$voskFallback'")
        dispatchEvent("result", voskFallback)
      } else if (rawPcmBytes.size >= MIN_STT_AUDIO_BYTES) {
        val normalized = ListenerHelpers.normalizePcm16(rawPcmBytes)
        val wavBytes = ListenerHelpers.encodePcm16ToWav(normalized, SAMPLE_RATE)
        val lang = wakeLang
        transcribeWithBrainAsync(wavBytes, lang, voskFallback)
      } else if (voskFallback.isNotEmpty()) {
        val repaired = ListenerHelpers.normalizeSwitchCommandTranscript(voskFallback, knownCharacters)
        Log.i(LISTENER_TAG, "Recognized command (vosk): '$repaired' (raw='$voskFallback')")
        dispatchEvent("result", repaired)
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
      wakeWarmupChunksRemaining = WAKE_STANDBY_WARMUP_CHUNKS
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

        // Hand off microphone cleanly to Android On-Device SpeechRecognizer for active speech!
        if (targetMode == ListenMode.ACTIVE_LISTEN && isOnDeviceSttSupported()) {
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
          // Re-check pause state after rec.read() returns so in-flight audio chunks read while
          // playback started cannot fire a spurious wake event or clear wakePaused.
          val stillWakeAllowed = synchronized(stateLock) { desiredMode == ListenMode.WAKE_STANDBY && isWakeAllowedLocked() }
          if (!stillWakeAllowed) {
            continue
          }
          if (wakeWarmupChunksRemaining > 0) {
            wakeWarmupChunksRemaining--
            continue
          }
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
              var accepted = false
              synchronized(stateLock) {
                if (desiredMode == ListenMode.WAKE_STANDBY && isWakeAllowedLocked()) {
                  desiredMode = ListenMode.ACTIVE_LISTEN
                  accepted = true
                }
              }
              if (!accepted) {
                continue
              }
              Log.i(LISTENER_TAG, "Silent wake detected for '$wakeWord' (heard='$heard', final=$isFinal)")
              wr.reset()
              dispatchEvent("wake", wakeWord)
              if (isOnDeviceSttSupported()) {
                // Release AudioRecord immediately so On-Device SpeechRecognizer gets clean mic access.
                stopRecorder()
                currentMode = ListenMode.IDLE
                break
              }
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
          if (isFinal) {
            val seg = ListenerHelpers.extractVoskText(ar.result)
            if (seg.isNotEmpty()) {
              activeLastPartial = if (activeLastPartial.isEmpty()) seg else "$activeLastPartial $seg"
              activeLastSpeechMs = now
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
              dispatchEvent("partial", activeLastPartial)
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

          if (forceCommitActive) {
            val voskTranscript = ListenerHelpers.extractVoskText(ar.finalResult).ifEmpty { activeLastPartial }
            commitActiveUtterance(voskTranscript)
            continue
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
              desiredMode = if (isWakeAllowedLocked()) ListenMode.WAKE_STANDBY else ListenMode.IDLE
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
      val modeAfter = synchronized(stateLock) { desiredMode }
      if (!shutdown && modeAfter != ListenMode.IDLE) {
        val delayMs = if (modeAfter == ListenMode.ACTIVE_LISTEN && isOnDeviceSttSupported()) 20L else 250L
        mainHandler.postDelayed({ reconcileEngine() }, delayMs)
      }
    }
  }

  private fun transcribeWithBrainAsync(wavBytes: ByteArray, lang: String, voskFallback: String) {
    Thread(
      {
        val result = postWavToBrainSTT(wavBytes, lang)
        if (shutdown) return@Thread
        if (result.speakerName.isNotEmpty()) {
          Log.i(LISTENER_TAG, "Identified speaker: '${result.speakerName}' (${result.speakerConfidence})")
          dispatchEvent(
            "speaker",
            ListenerHelpers.buildSpeakerEventJson(result.speakerId, result.speakerName, result.speakerConfidence),
          )
        }
        if (result.text.isNotEmpty()) {
          val repaired = ListenerHelpers.normalizeSwitchCommandTranscript(result.text, knownCharacters)
          Log.i(LISTENER_TAG, "Brain Whisper STT: '$repaired' (raw='${result.text}', vosk='$voskFallback')")
          dispatchEvent("result", repaired)
        } else if (voskFallback.isNotEmpty()) {
          val repaired = ListenerHelpers.normalizeSwitchCommandTranscript(voskFallback, knownCharacters)
          Log.i(LISTENER_TAG, "Brain STT fallback to Vosk: '$repaired' (raw='$voskFallback')")
          dispatchEvent("result", repaired)
        } else {
          synchronized(stateLock) {
            wakePaused = false
            if (isWakeAllowedLocked() && desiredMode == ListenMode.IDLE) {
              desiredMode = ListenMode.WAKE_STANDBY
            }
          }
          reconcileEngine()
          dispatchEvent("error", "no_match")
        }
      },
      "JorogumoBrainSTT",
    ).start()
  }

  private fun postWavToBrainSTT(wavBytes: ByteArray, lang: String): BrainTranscribeResult {
    val base = brainBaseUrl.trimEnd('/')
    if (base.isEmpty()) return BrainTranscribeResult("")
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
        return BrainTranscribeResult("")
      }
      val body = conn.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
      ListenerHelpers.extractTranscribeResult(body)
    } catch (err: Throwable) {
      Log.w(LISTENER_TAG, "Brain STT request failed (${err.message}); falling back to Vosk")
      BrainTranscribeResult("")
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

    @JavascriptInterface
    fun setSpeakerIdEnabled(enabled: Boolean) {
      this@DeviceListener.setSpeakerIdEnabled(enabled)
    }

    @JavascriptInterface
    fun setCharacterNames(namesJson: String?) {
      this@DeviceListener.setCharacterNames(namesJson)
    }
  }
}
