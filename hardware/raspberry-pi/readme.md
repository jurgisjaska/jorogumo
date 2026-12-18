# Raspberry Pi Robot Hardware

To run Jorogumo on a Raspberry Pi robot:

1. Cross-compile the Go edge node binary for 64-bit Raspberry Pi OS:
   ```shell
   make build-rpi
   ```
   This outputs `./bin/jorogumo-node-linux-arm64`.
2. Copy the binary to the Raspberry Pi and run it pointing at the Jorogumo brain:
   ```shell
   ./jorogumo-node-linux-arm64 -server http://<brain-ip>:8201 -id rpi-node-01 -name "Jorogumo Pi" -type raspberry_pi
   ```
3. Implement a Raspberry Pi hardware driver satisfying `internal/hardware.Controller` (e.g., PCA9685 PWM servo controller over I2C via `periph.io`) so `Move(ctx, hardware.MotionCommand{...})` drives physical movements in sync with expressions and speech.
