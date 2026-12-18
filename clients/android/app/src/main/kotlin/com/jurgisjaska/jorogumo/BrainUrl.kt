package com.jurgisjaska.jorogumo

object BrainUrl {
  // Update this constant to point the Android face kiosk at a different Brain host or IP.
  const val DEFAULT_BASE_URL = "http://mini.lan:8201"

  fun normalizeBaseUrl(raw: String): String {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) {
      return DEFAULT_BASE_URL
    }
    val withScheme =
      if (trimmed.startsWith("http://", ignoreCase = true) || trimmed.startsWith("https://", ignoreCase = true)) {
        trimmed
      } else {
        "http://$trimmed"
      }
    return withScheme.trimEnd('/')
  }

  fun deviceUrl(raw: String = DEFAULT_BASE_URL): String {
    val normalized = normalizeBaseUrl(raw)
    val schemeEnd = normalized.indexOf("://")
    val pathStart = if (schemeEnd >= 0) normalized.indexOf('/', schemeEnd + 3) else -1
    val withPath =
      if (pathStart < 0) {
        "$normalized/device"
      } else {
        normalized
      }
    return if (withPath.contains("kiosk=")) {
      withPath
    } else if (withPath.contains('?')) {
      "$withPath&kiosk=1"
    } else {
      "$withPath?kiosk=1"
    }
  }

  fun baseUrlFromDeviceUrl(deviceUrl: String): String {
    val normalized = normalizeBaseUrl(deviceUrl)
    val schemeEnd = normalized.indexOf("://")
    if (schemeEnd < 0) return DEFAULT_BASE_URL
    val pathStart = normalized.indexOf('/', schemeEnd + 3)
    return if (pathStart > 0) normalized.substring(0, pathStart) else normalized
  }
}
