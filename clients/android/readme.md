# Android Client

The Android client in this directory is a pure fullscreen face kiosk that loads Jorogumo's `/device?kiosk=1` view (no settings chrome or on-screen text inputs, while `/device` in a regular browser keeps full controls and chat input).

- Keeps the screen awake (`FLAG_KEEP_SCREEN_ON`, `setShowWhenLocked`, `setTurnScreenOn`) in immersive fullscreen mode so the client stays always on.
- Connects to the Brain server configured in `app/src/main/kotlin/com/jurgisjaska/jorogumo/BrainUrl.kt` (`DEFAULT_BASE_URL = "http://mini.lan:8201"`).
- Bridges Android's native `TextToSpeech` (`window.JorogumoNativeTTS`, including per-character voice selection and installed voice reporting) and on-device `SpeechRecognizer` (`window.JorogumoNativeSTT`) into the WebView so replies and direct speech from the Admin SPA play aloud while syncing the animated speaking face.
- Runs always-on wake-word standby tuned dynamically to the active character's name (e.g. "Rocky", "TARS", "J.A.R.V.I.S.") — saying the name (or "Hey Rocky, what time is it?") plays a chime, switches to `listening`, and captures your command hands-free while auto-pausing during speech playback. Tapping anywhere on the face still triggers immediate active listening.
- Automatically reconnects if the Brain restarts.

## Build & Deploy

1. Start the Jorogumo brain (`make run`).
2. Build and deploy the debug APK to the connected Android phone:
   ```bash
   cd clients/android
   JAVA_HOME=/opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home ./gradlew assembleDebug
   android run --apks=app/build/outputs/apk/debug/app-debug.apk --activity=com.jurgisjaska.jorogumo.MainActivity
   ```
