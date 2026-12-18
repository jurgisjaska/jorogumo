# Android Client (Phase 1)

During Phase 1, an old Android phone acts as Jorogumo's face, microphone, and speaker with **zero native Android code required** to get started:

1. Start the Jorogumo brain on your computer (`make run`).
2. Find your computer's local LAN IP address (e.g., `192.168.1.42`).
3. Open `http://<your-lan-ip>:8101/device` in Chrome on the Android phone and use **Add to Home screen** for fullscreen kiosk mode.

The `/device` view automatically:
- Registers the phone as an `android` device via heartbeats so it appears in `/admin`.
- Syncs Jorogumo's live name and facial expression (`idle`, `listening`, `thinking`, `speaking`, `happy`, `curious`).
- Sends chat prompts to the brain and displays replies.

## Future Native Shell (Optional)

If you later need always-on offline wake-word detection, hardware button triggers, or direct Bluetooth/camera access beyond browser APIs, place a minimal Kotlin WebView/foreground-service wrapper in this directory that loads `/device` and bridges native audio/sensors to the Go brain API.
