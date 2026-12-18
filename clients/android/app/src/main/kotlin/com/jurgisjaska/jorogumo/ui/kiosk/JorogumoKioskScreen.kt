package com.jurgisjaska.jorogumo.ui.kiosk

import android.Manifest
import android.annotation.SuppressLint
import android.graphics.Bitmap
import android.graphics.Color as AndroidColor
import android.view.ViewGroup
import android.webkit.PermissionRequest
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.jurgisjaska.jorogumo.BrainUrl
import com.jurgisjaska.jorogumo.speech.DeviceListener
import com.jurgisjaska.jorogumo.speech.DeviceSpeaker
import com.jurgisjaska.jorogumo.speech.ListenerHelpers
import com.jurgisjaska.jorogumo.speech.SpeechHelpers
import kotlinx.coroutines.delay

private val KioskBg = Color(0xFF06080F)
private val KioskMuted = Color(0xFF93A1BC)
private val KioskAccent = Color(0xFF7AA2FF)

private enum class ConnectionStatus {
  LOADING,
  CONNECTED,
  ERROR,
}

@SuppressLint("SetJavaScriptEnabled")
@Composable
fun JorogumoKioskScreen(
  deviceUrl: String,
  modifier: Modifier = Modifier,
) {
  var status by remember { mutableStateOf(ConnectionStatus.LOADING) }
  var webViewRef by remember { mutableStateOf<WebView?>(null) }
  var speakerRef by remember { mutableStateOf<DeviceSpeaker?>(null) }
  var listenerRef by remember { mutableStateOf<DeviceListener?>(null) }
  val lifecycleOwner = LocalLifecycleOwner.current

  val audioPermissionLauncher =
    rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
      listenerRef?.onPermissionResult(granted)
    }

  DisposableEffect(lifecycleOwner) {
    val observer =
      LifecycleEventObserver { _, event ->
        when (event) {
          Lifecycle.Event.ON_PAUSE -> listenerRef?.setWakePaused(true)
          Lifecycle.Event.ON_RESUME -> listenerRef?.setWakePaused(false)
          else -> Unit
        }
      }
    lifecycleOwner.lifecycle.addObserver(observer)
    onDispose {
      lifecycleOwner.lifecycle.removeObserver(observer)
    }
  }

  LaunchedEffect(status, deviceUrl) {
    if (status == ConnectionStatus.ERROR) {
      delay(3000)
      status = ConnectionStatus.LOADING
      webViewRef?.loadUrl(deviceUrl)
    }
  }

  DisposableEffect(Unit) {
    onDispose {
      listenerRef?.shutdown()
      listenerRef = null
      speakerRef?.shutdown()
      speakerRef = null
      webViewRef?.destroy()
      webViewRef = null
    }
  }

  Box(
    modifier = modifier.fillMaxSize().background(KioskBg),
  ) {
    AndroidView(
      modifier = Modifier.fillMaxSize(),
      factory = { context ->
        WebView(context).apply {
          layoutParams =
            ViewGroup.LayoutParams(
              ViewGroup.LayoutParams.MATCH_PARENT,
              ViewGroup.LayoutParams.MATCH_PARENT,
            )
          setBackgroundColor(AndroidColor.parseColor("#06080F"))
          settings.javaScriptEnabled = true
          settings.domStorageEnabled = true
          settings.mediaPlaybackRequiresUserGesture = false
          settings.cacheMode = WebSettings.LOAD_NO_CACHE
          settings.useWideViewPort = true
          settings.loadWithOverviewMode = false
          val speaker =
            DeviceSpeaker(context) { eventType, utteranceId ->
              webViewRef?.evaluateJavascript(
                SpeechHelpers.buildCallbackScript(eventType, utteranceId),
                null,
              )
            }
          speakerRef = speaker
          addJavascriptInterface(speaker.jsBridge, "JorogumoNativeTTS")

          val listener =
            DeviceListener(
              context = context,
              brainBaseUrl = BrainUrl.baseUrlFromDeviceUrl(deviceUrl),
              requestAudioPermission = {
                audioPermissionLauncher.launch(Manifest.permission.RECORD_AUDIO)
              },
              onEvent = { eventType, payload ->
                webViewRef?.evaluateJavascript(
                  ListenerHelpers.buildCallbackScript(eventType, payload),
                  null,
                )
              },
            )
          listenerRef = listener
          addJavascriptInterface(listener.jsBridge, "JorogumoNativeSTT")
          webChromeClient =
            object : WebChromeClient() {
              override fun onPermissionRequest(request: PermissionRequest) {
                request.grant(request.resources)
              }
            }
          webViewClient =
            object : WebViewClient() {
              override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                status = ConnectionStatus.LOADING
              }

              override fun onPageFinished(view: WebView?, url: String?) {
                if (status != ConnectionStatus.ERROR) {
                  status = ConnectionStatus.CONNECTED
                }
              }

              override fun onReceivedError(
                view: WebView?,
                request: WebResourceRequest?,
                error: WebResourceError?,
              ) {
                if (request?.isForMainFrame == true) {
                  status = ConnectionStatus.ERROR
                }
              }

              override fun onReceivedHttpError(
                view: WebView?,
                request: WebResourceRequest?,
                errorResponse: WebResourceResponse?,
              ) {
                if (request?.isForMainFrame == true) {
                  status = ConnectionStatus.ERROR
                }
              }
            }
          webViewRef = this
          loadUrl(deviceUrl)
        }
      },
    )

    if (status != ConnectionStatus.CONNECTED) {
      Box(
        modifier =
          Modifier
            .fillMaxSize()
            .background(KioskBg)
            .clickable {
              status = ConnectionStatus.LOADING
              webViewRef?.loadUrl(deviceUrl)
            },
        contentAlignment = Alignment.Center,
      ) {
        Column(
          horizontalAlignment = Alignment.CenterHorizontally,
          verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
          CircularProgressIndicator(color = KioskAccent)
          Text(
            text = if (status == ConnectionStatus.ERROR) "Reconnecting..." else "Connecting...",
            color = KioskMuted,
            fontSize = 14.sp,
          )
        }
      }
    }
  }
}
