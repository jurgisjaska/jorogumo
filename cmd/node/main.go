package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
)

func main() {
	serverURL := flag.String("server", "http://localhost:8201", "Jorogumo brain base URL")
	nodeID := flag.String("id", "rpi-node-01", "Unique node identifier")
	nodeName := flag.String("name", "Jorogumo Edge Node", "Human-readable node name")
	nodeType := flag.String("type", "raspberry_pi", "Device type: raspberry_pi, desktop, or android")
	interval := flag.Duration("interval", 10*time.Second, "Heartbeat interval")
	flag.Parse()

	caps := hardware.Capabilities{
		Display:  *nodeType != "desktop",
		AudioIn:  true,
		AudioOut: true,
		Motion:   *nodeType == "raspberry_pi",
	}
	ctrl := hardware.CreateMockController(*nodeType, caps)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client := &http.Client{Timeout: 5 * time.Second}
	endpoint := strings.TrimRight(*serverURL, "/") + "/admin/heartbeat"

	sendHeartbeat := func() {
		hwState := ctrl.State()
		capList := make([]string, 0, 5)
		if hwState.Capabilities.Display {
			capList = append(capList, "display")
		}
		if hwState.Capabilities.AudioIn {
			capList = append(capList, "audio_in")
		}
		if hwState.Capabilities.AudioOut {
			capList = append(capList, "audio_out")
		}
		if hwState.Capabilities.Motion {
			capList = append(capList, "motion")
		}

		payload := runtime.DeviceHeartbeat{
			ID:           *nodeID,
			Name:         *nodeName,
			Type:         *nodeType,
			Status:       "online",
			Expression:   hwState.Expression,
			Capabilities: capList,
		}

		body, err := json.Marshal(payload)
		if err != nil {
			slog.Error("failed to marshal heartbeat", "error", err)
			return
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			slog.Error("failed to create heartbeat request", "error", err)
			return
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			slog.Warn("heartbeat failed", "server", *serverURL, "error", err)
			return
		}
		_ = resp.Body.Close()

		slog.Info("heartbeat sent", "id", *nodeID, "type", *nodeType, "status_code", resp.StatusCode)
	}

	slog.Info("starting jorogumo node", "id", *nodeID, "type", *nodeType, "server", *serverURL)
	sendHeartbeat()

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Println()
			slog.Info("shutting down jorogumo node", "id", *nodeID)
			return
		case <-ticker.C:
			sendHeartbeat()
		}
	}
}
