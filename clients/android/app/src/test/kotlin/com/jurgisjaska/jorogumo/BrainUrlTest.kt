package com.jurgisjaska.jorogumo

import org.junit.Assert.assertEquals
import org.junit.Test

class BrainUrlTest {
  @Test
  fun normalizeBaseUrl_defaultsToMiniLanWhenBlank() {
    assertEquals("http://mini.lan:8201", BrainUrl.normalizeBaseUrl(""))
    assertEquals("http://mini.lan:8201", BrainUrl.normalizeBaseUrl("   "))
  }

  @Test
  fun normalizeBaseUrl_addsHttpSchemeAndTrimsTrailingSlash() {
    assertEquals("http://mini.lan:8201", BrainUrl.normalizeBaseUrl("mini.lan:8201/"))
    assertEquals("https://mini.lan", BrainUrl.normalizeBaseUrl("https://mini.lan///"))
  }

  @Test
  fun deviceUrl_appendsKioskDevicePathWhenMissing() {
    assertEquals("http://mini.lan:8201/device?kiosk=1", BrainUrl.deviceUrl())
    assertEquals("http://192.168.1.42:8201/device?kiosk=1", BrainUrl.deviceUrl("192.168.1.42:8201"))
  }

  @Test
  fun deviceUrl_preservesExplicitPathAndAddsKioskFlag() {
    assertEquals("http://mini.lan:8201/device?kiosk=1", BrainUrl.deviceUrl("http://mini.lan:8201/device"))
    assertEquals("http://mini.lan:8201/device?kiosk=1", BrainUrl.deviceUrl("http://mini.lan:8201/device?kiosk=1"))
  }
}
