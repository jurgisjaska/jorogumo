# Android Client

An Android phone can act as Jorogumo's face, microphone, and speaker via the built-in `/device` web UI without any native code:

1. Start the Jorogumo brain (`make run`).
2. Find your computer's local LAN IP address (e.g., `192.168.1.42`).
3. Open `http://<your-lan-ip>:8101/device` in Chrome on the Android phone and use **Add to Home screen** for fullscreen kiosk mode.

The `/device` view automatically registers heartbeats, syncs Jorogumo's live name and facial expression, and sends prompts to the brain.

## Optional Native Shell

If you later need always-on offline wake-word detection, hardware button triggers, or direct Bluetooth/camera access beyond browser APIs, place a minimal Kotlin wrapper here that loads `/device` and bridges native audio/sensors to the Go brain API.
