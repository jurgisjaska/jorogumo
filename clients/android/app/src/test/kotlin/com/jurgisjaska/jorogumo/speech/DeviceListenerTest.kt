package com.jurgisjaska.jorogumo.speech

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DeviceListenerTest {
  @Test
  fun normalizeLangFallsBackToEnglishUS() {
    assertEquals("en-US", ListenerHelpers.normalizeLang(null))
    assertEquals("en-US", ListenerHelpers.normalizeLang("   "))
    assertEquals("lt-LT", ListenerHelpers.normalizeLang(" lt-LT "))
  }

  @Test
  fun firstNonBlankSelectsTrimmedTranscript() {
    assertEquals("", ListenerHelpers.firstNonBlank(null))
    assertEquals("", ListenerHelpers.firstNonBlank(listOf("   ", "")))
    assertEquals("Hello Jorogumo", ListenerHelpers.firstNonBlank(listOf(" ", "  Hello Jorogumo  ", "Other")))
  }

  @Test
  fun buildCallbackScriptEscapesQuotesAndNewlines() {
    val script = ListenerHelpers.buildCallbackScript("result", "He said \"hi\"\nnow")
    assertEquals(
      """window.__jorogumoNativeSttEvent && window.__jorogumoNativeSttEvent("result", "He said \"hi\"\nnow");""",
      script,
    )
  }

  @Test
  fun extractVoskTextParsesPartialAndFinalJson() {
    assertEquals("hey rocky", ListenerHelpers.extractVoskText("""{"partial" : "hey rocky"}"""))
    assertEquals("what time is it", ListenerHelpers.extractVoskText("""{"text" : "what time is it"}"""))
    assertEquals("tars", ListenerHelpers.extractVoskText("""{"text" : "[unk] tars [unk]"}"""))
    assertEquals("", ListenerHelpers.extractVoskText("""{"text" : "[unk]"}"""))
  }

  @Test
  fun buildWakeGrammarJsonIncludesCharacterVariantsAndUnk() {
    val grammar = ListenerHelpers.buildWakeGrammarJson("J.A.R.V.I.S.")
    assertTrue(grammar.contains("\"jarvis\""))
    assertTrue(grammar.contains("\"hey jarvis\""))
    assertTrue(grammar.contains("\"[unk]\""))
  }

  @Test
  fun matchWakeWordMatchesCharacterNamesAndExtractsTrailingCommands() {
    val rockyOnly = ListenerHelpers.matchWakeWord("Hey Rocky", "Rocky")
    assertTrue(rockyOnly.matched)
    assertEquals("", rockyOnly.command)

    val rockyCmd = ListenerHelpers.matchWakeWord("Hey Rocky, what time is it?", "Rocky")
    assertTrue(rockyCmd.matched)
    assertEquals("what time is it?", rockyCmd.command)

    val jarvisCmd = ListenerHelpers.matchWakeWord("Jarvis check the host system", "J.A.R.V.I.S.")
    assertTrue(jarvisCmd.matched)
    assertEquals("check the host system", jarvisCmd.command)

    val tarsCmd = ListenerHelpers.matchWakeWord("Okay TARS, humor setting sixty percent", "TARS")
    assertTrue(tarsCmd.matched)
    assertEquals("humor setting sixty percent", tarsCmd.command)

    val tarsTaurus = ListenerHelpers.matchWakeWord("Hey Taurus, what's the mission?", "TARS")
    assertTrue(tarsTaurus.matched)
    assertEquals("what's the mission?", tarsTaurus.command)

    // Does not false-trigger inside unrelated words like "stars" or "rocking".
    assertFalse(ListenerHelpers.matchWakeWord("Look at the stars tonight", "TARS").matched)
    assertFalse(ListenerHelpers.matchWakeWord("This song is rocking", "Rocky").matched)
  }

  @Test
  fun encodePcm16ToWavProducesValidRiffHeaderAndPayload() {
    val pcm = ListenerHelpers.shortsToLittleEndianBytes(shortArrayOf(0, 1000, -1000, 2000), 4)
    val wav = ListenerHelpers.encodePcm16ToWav(pcm, 16000)
    assertEquals(44 + 8, wav.size)
    assertEquals("RIFF", String(wav.copyOfRange(0, 4), Charsets.US_ASCII))
    assertEquals("WAVE", String(wav.copyOfRange(8, 12), Charsets.US_ASCII))
    assertEquals("data", String(wav.copyOfRange(36, 40), Charsets.US_ASCII))
  }

  @Test
  fun extractTranscribeTextParsesBrainJsonEnvelope() {
    val resp = """{"status":"success","data":{"text":"Change to J.A.R.V.I.S.","speaker_id":"danute","speaker_name":"Danutė","speaker_confidence":0.874,"model":"whisper","latency_ms":210}}"""
    assertEquals("Change to J.A.R.V.I.S.", ListenerHelpers.extractTranscribeText(resp))
    val parsed = ListenerHelpers.extractTranscribeResult(resp)
    assertEquals("danute", parsed.speakerId)
    assertEquals("Danutė", parsed.speakerName)
    assertEquals(0.874, parsed.speakerConfidence, 0.001)
    assertEquals("", ListenerHelpers.extractTranscribeText("""{"status":"error","message":"offline"}"""))
  }

  @Test
  fun computeRmsMeasuresSignalEnergy() {
    assertEquals(0.0, ListenerHelpers.computeRms(shortArrayOf(0, 0, 0, 0), 4), 0.001)
    assertEquals(1000.0, ListenerHelpers.computeRms(shortArrayOf(1000, -1000, 1000, -1000), 4), 0.001)
  }

  @Test
  fun isStopCommandMatchesStandaloneStopPhrasesOnly() {
    assertTrue(ListenerHelpers.isStopCommand("stop", "Rocky"))
    assertTrue(ListenerHelpers.isStopCommand("Please stop listening.", "Rocky"))
    assertTrue(ListenerHelpers.isStopCommand("Rocky stop", "Rocky"))
    assertTrue(ListenerHelpers.isStopCommand("end conversation", "TARS"))
    assertFalse(ListenerHelpers.isStopCommand("stop talking about Mars and tell me about Venus", "Rocky"))
    assertFalse(ListenerHelpers.isStopCommand("can you stop by the store", "Rocky"))
  }

  @Test
  fun buildBiasingStringsIncludesActiveCharacterAndCommands() {
    val strings = ListenerHelpers.buildBiasingStrings("Baymax", listOf("Rocky", "TARS", "J.A.R.V.I.S.", "Baymax"))
    assertTrue(strings.contains("Baymax"))
    assertTrue(strings.contains("Rocky"))
    assertTrue(strings.contains("TARS"))
    assertTrue(strings.contains("Tars"))
    assertTrue(strings.contains("switch to TARS"))
    assertTrue(strings.contains("switch to Tars"))
    assertTrue(strings.contains("change to TARS"))
    assertTrue(strings.contains("switch to Baymax"))
    assertTrue(strings.contains("Jurgis"))
    assertTrue(strings.contains("Ema"))
    assertTrue(strings.contains("Danutė"))
    assertTrue(strings.contains("Danute"))
    assertTrue(strings.contains("stop"))
  }

  @Test
  fun parseStringArrayJsonExtractsCharacterNames() {
    assertEquals(
      listOf("Rocky", "TARS", "J.A.R.V.I.S."),
      ListenerHelpers.parseStringArrayJson("""["Rocky","TARS","J.A.R.V.I.S."]"""),
    )
    assertEquals(emptyList<String>(), ListenerHelpers.parseStringArrayJson("invalid"))
  }

  @Test
  fun selectBestTranscriptPrefersExactCharacterMatchInNBestHypotheses() {
    val roster = listOf("Rocky", "TARS", "J.A.R.V.I.S.")
    assertEquals(
      "switch to TARS",
      ListenerHelpers.selectBestTranscript(listOf("switch to Taurus", "switch to TARS", "switch to tars"), roster),
    )
    assertEquals(
      "Hey TARS what time is it",
      ListenerHelpers.selectBestTranscript(listOf("Hey Taurus what time is it", "Hey TARS what time is it"), roster),
    )
    assertEquals(
      "What is the weather today",
      ListenerHelpers.selectBestTranscript(listOf("What is the weather today", "What is the weather tonight"), roster),
    )
  }

  @Test
  fun normalizeSwitchCommandTranscriptRepairsMisheardCharacterNamesOnlyInSwitchCommands() {
    val roster = listOf("Rocky", "TARS", "J.A.R.V.I.S.")
    assertEquals("switch to TARS", ListenerHelpers.normalizeSwitchCommandTranscript("switch to Taurus", roster))
    assertEquals("change to TARS", ListenerHelpers.normalizeSwitchCommandTranscript("change to Taurus.", roster))
    assertEquals(
      "Hey Rocky, switch to TARS",
      ListenerHelpers.normalizeSwitchCommandTranscript("Hey Rocky, switch to Taurus please", roster),
    )
    assertEquals("switch back to TARS", ListenerHelpers.normalizeSwitchCommandTranscript("switch back to Torres", roster))
    assertEquals(
      "change character to J.A.R.V.I.S.",
      ListenerHelpers.normalizeSwitchCommandTranscript("change character to jarvus", roster),
    )
    assertEquals("switch to Rocky", ListenerHelpers.normalizeSwitchCommandTranscript("switch to rockie", roster))

    // Normal conversation mentioning Taurus or unknown switch targets must stay untouched.
    assertEquals(
      "Tell me about the Taurus constellation",
      ListenerHelpers.normalizeSwitchCommandTranscript("Tell me about the Taurus constellation", roster),
    )
    assertEquals(
      "switch to unknownbot",
      ListenerHelpers.normalizeSwitchCommandTranscript("switch to unknownbot", roster),
    )
  }

  @Test
  fun normalizePcm16BoostsQuietSpeechWithoutBoostingSilence() {
    val quiet = ListenerHelpers.shortsToLittleEndianBytes(shortArrayOf(1000, -1000, 2000, -2000), 4)
    val boosted = ListenerHelpers.normalizePcm16(quiet)
    val peakAfter =
      (0 until 4).maxOf { i ->
        val lo = boosted[i * 2].toInt() and 0xFF
        val hi = boosted[i * 2 + 1].toInt()
        kotlin.math.abs((hi shl 8) or lo)
      }
    assertTrue("expected quiet PCM to be boosted, got $peakAfter", peakAfter >= 10000)

    val silence = ListenerHelpers.shortsToLittleEndianBytes(shortArrayOf(20, -20, 10, -10), 4)
    val untouched = ListenerHelpers.normalizePcm16(silence)
    assertEquals(silence.toList(), untouched.toList())
  }
}
