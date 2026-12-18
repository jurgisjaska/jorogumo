# Raspberry Pi Robot Hardware (Phase 2)

When transitioning Jorogumo from an old Android phone to a physical Raspberry Pi robot with movements:

1. Cross-compile the Go edge node binary for 64-bit Raspberry Pi OS:
   ```shell
   make build-rpi
   ```
   This outputs `./bin/jorogumo-node-linux-arm64`.
2. Copy the binary to the Raspberry Pi and run it pointing at your Jorogumo brain (or run `cmd/jorogumo` directly on the Pi as well):
   ```shell
   ./jorogumo-node-linux-arm64 -server http://<brain-ip>:8101 -id rpi-rocky-01 -name "Jorogumo Pi" -type raspberry_pi
   ```
3. Implement a Raspberry Pi hardware driver satisfying `internal/hardware.Controller` (e.g., PCA9685 PWM servo controller over I2C via `periph.io`) so `Move(ctx, hardware.MotionCommand{...})` drives physical head/leg/body movements in sync with Jorogumo's expressions and speech.
