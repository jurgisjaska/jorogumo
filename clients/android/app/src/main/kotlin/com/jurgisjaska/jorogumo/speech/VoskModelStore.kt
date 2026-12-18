package com.jurgisjaska.jorogumo.speech

import android.content.Context
import android.util.Log
import java.io.BufferedInputStream
import java.io.File
import java.io.FileOutputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.zip.ZipInputStream

private const val STORE_TAG = "VoskModelStore"
private const val MODEL_NAME = "vosk-model-small-en-us-0.15"
private const val MODEL_URL = "https://alphacephei.com/vosk/models/vosk-model-small-en-us-0.15.zip"
private const val READY_MARKER = ".ready"

internal object VoskModelStore {
  fun ensureEnglishModel(context: Context): File {
    val root = File(context.filesDir, "vosk")
    val targetDir = File(root, MODEL_NAME)
    val readyFile = File(targetDir, READY_MARKER)
    if (readyFile.exists() && targetDir.isDirectory) {
      return targetDir
    }

    if (!root.exists()) {
      root.mkdirs()
    }

    val tmpDir = File(root, "$MODEL_NAME.tmp")
    if (tmpDir.exists()) {
      tmpDir.deleteRecursively()
    }
    tmpDir.mkdirs()

    Log.i(STORE_TAG, "Downloading offline Vosk model from $MODEL_URL ...")
    val conn =
      (URL(MODEL_URL).openConnection() as HttpURLConnection).apply {
        connectTimeout = 15_000
        readTimeout = 60_000
        instanceFollowRedirects = true
      }

    try {
      val code = conn.responseCode
      if (code !in 200..299) {
        throw IllegalStateException("Vosk model download failed with HTTP $code")
      }

      val tmpCanonical = tmpDir.canonicalFile
      ZipInputStream(BufferedInputStream(conn.inputStream)).use { zis ->
        val buffer = ByteArray(16 * 1024)
        while (true) {
          val entry = zis.nextEntry ?: break
          val rawName = entry.name
          // Strip leading "vosk-model-small-en-us-0.15/" folder inside zip.
          val relName =
            if (rawName.startsWith("$MODEL_NAME/")) {
              rawName.removePrefix("$MODEL_NAME/")
            } else {
              rawName
            }
          if (relName.isBlank()) {
            zis.closeEntry()
            continue
          }

          val outFile = File(tmpDir, relName)
          val outCanonical = outFile.canonicalFile
          if (!outCanonical.path.startsWith(tmpCanonical.path + File.separator) && outCanonical != tmpCanonical) {
            throw SecurityException("Blocked unsafe zip entry: $rawName")
          }

          if (entry.isDirectory) {
            outFile.mkdirs()
          } else {
            outFile.parentFile?.mkdirs()
            FileOutputStream(outFile).use { fos ->
              while (true) {
                val read = zis.read(buffer)
                if (read <= 0) break
                fos.write(buffer, 0, read)
              }
            }
          }
          zis.closeEntry()
        }
      }

      if (targetDir.exists()) {
        targetDir.deleteRecursively()
      }
      if (!tmpDir.renameTo(targetDir)) {
        throw IllegalStateException("Failed moving unpacked Vosk model to ${targetDir.absolutePath}")
      }
      File(targetDir, READY_MARKER).writeText("ok")
      Log.i(STORE_TAG, "Offline Vosk model ready at ${targetDir.absolutePath}")
      return targetDir
    } catch (err: Exception) {
      tmpDir.deleteRecursively()
      throw err
    } finally {
      conn.disconnect()
    }
  }
}
