package com.jurgisjaska.jorogumo.speech

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DeviceSpeakerTest {
  @Test
  fun clampFactorEnforcesBoundsAndDefaults() {
    assertEquals(1.0f, SpeechHelpers.clampFactor(0f), 0.0001f)
    assertEquals(1.0f, SpeechHelpers.clampFactor(-1.5f), 0.0001f)
    assertEquals(1.0f, SpeechHelpers.clampFactor(Float.NaN), 0.0001f)
    assertEquals(0.5f, SpeechHelpers.clampFactor(0.1f), 0.0001f)
    assertEquals(1.25f, SpeechHelpers.clampFactor(1.25f), 0.0001f)
    assertEquals(2.0f, SpeechHelpers.clampFactor(3.5f), 0.0001f)
  }

  @Test
  fun buildCallbackScriptEscapesSpecialCharacters() {
    val script = SpeechHelpers.buildCallbackScript("done", "42\"\\n")
    assertEquals(
      """window.__jorogumoNativeTtsEvent && window.__jorogumoNativeTtsEvent("done", "42\"\\n");""",
      script,
    )
  }

  @Test
  fun selectVoiceNamePrefersExactNameSubstringAndLocalLocale() {
    val voices =
      listOf(
        VoiceDescriptor("en-gb-x-rjs-network", "en-GB", isLocal = false),
        VoiceDescriptor("en-gb-x-rjs-local", "en-GB", isLocal = true),
        VoiceDescriptor("en-us-x-sfg-local", "en-US", isLocal = true, isDefault = true),
        VoiceDescriptor("en-us-x-tpf-local", "en-US", isLocal = true),
      )

    assertEquals(
      "en-us-x-tpf-local",
      SpeechHelpers.selectVoiceName(voices, "en-us-x-tpf-local", "en-US"),
    )
    assertEquals(
      "en-gb-x-rjs-local",
      SpeechHelpers.selectVoiceName(voices, "rjs", "en-GB"),
    )
    assertEquals(
      "en-gb-x-rjs-local",
      SpeechHelpers.selectVoiceName(voices, "Daniel", "en-GB"),
    )
    assertEquals(
      "en-us-x-sfg-local",
      SpeechHelpers.selectVoiceName(voices, "", "en-US"),
    )
    assertNull(SpeechHelpers.selectVoiceName(voices, "", "ja-JP"))
  }

  @Test
  fun serializeVoicesJsonFormatsValidJsonArray() {
    val json =
      SpeechHelpers.serializeVoicesJson(
        listOf(
          VoiceDescriptor("en-gb-x-rjs-local", "en-GB", isLocal = true, isDefault = false),
          VoiceDescriptor("en-us-x-sfg-local", "en-US", isLocal = true, isDefault = true),
        ),
      )
    assertEquals(
      """[{"name":"en-gb-x-rjs-local","lang":"en-GB","local":true,"default":false},{"name":"en-us-x-sfg-local","lang":"en-US","local":true,"default":true}]""",
      json,
    )
  }
}
