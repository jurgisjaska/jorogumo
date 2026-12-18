package tts

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/runtime"
)

// ToFXProfile converts a runtime.VoiceFXConfig into a tts.FXProfile.
func ToFXProfile(in *runtime.VoiceFXConfig) FXProfile {
	if in == nil {
		return PresetFX(FXPresetNone)
	}
	return NormalizeFX(FXProfile{
		Preset:        in.Preset,
		MusicalChords: in.MusicalChords,
		ChordVolume:   in.ChordVolume,
		Metallic:      in.Metallic,
		RadioFilter:   in.RadioFilter,
		Reverb:        in.Reverb,
		PitchShift:    in.PitchShift,
	})
}

// UsesNeuralTTS reports whether the character voice engine synthesizes audio on the Brain.
func UsesNeuralTTS(engine string) bool {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case runtime.VoiceEngineTTS, runtime.VoiceEngineKokoro, "mlx", "mlx-audio", "mlx_audio":
		return true
	default:
		return false
	}
}

// ProviderForVoiceEngine maps a character voice engine to an explicit TTS backend provider override.
// Returning "" lets Service use its primary configured provider (mlx-audio by default).
func ProviderForVoiceEngine(engine string) string {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case runtime.VoiceEngineKokoro:
		return ProviderKokoro
	default:
		return ""
	}
}

// AttachUtteranceAudio synthesizes WAV clips via the Brain TTS service for utterances configured
// to use either MLX-Audio ("tts") or Kokoro Docker ("kokoro"), optionally modulating speed, pitch,
// and musical chords from each segment's detected emotion when emotionCfg.ModulateVoice is enabled.
func AttachUtteranceAudio(
	ctx context.Context,
	svc *Service,
	utterance *runtime.SpeechUtterance,
	activeVoice *runtime.VoiceConfig,
	emotionCfg *runtime.EmotionConfig,
	audioBasePath string,
) {
	if svc == nil || !svc.Enabled() || utterance == nil {
		return
	}

	effective := utterance.Voice
	if effective == nil {
		effective = activeVoice
	}
	if effective == nil || !UsesNeuralTTS(effective.Engine) {
		return
	}
	provider := ProviderForVoiceEngine(effective.Engine)

	basePath := strings.TrimRight(strings.TrimSpace(audioBasePath), "/")
	if basePath == "" {
		basePath = "/admin/tts/audio"
	}

	baseFX := ToFXProfile(effective.FX)
	if len(utterance.Segments) == 0 {
		text := strings.TrimSpace(utterance.Text)
		if text == "" {
			return
		}
		utterance.Segments = []runtime.SpeechSegment{
			{
				Text:       text,
				Expression: utterance.Expression,
			},
		}
	}

	modulate := emotionCfg != nil && emotionCfg.ModulateVoice
	expressiveness := 0.55
	if emotionCfg != nil {
		expressiveness = emotionCfg.Expressiveness
	}

	// When using zero-shot voice cloning (e.g. Chatterbox-Turbo), synthesize the full reply in
	// one continuous pass so periods and multi-sentence cadence flow naturally without inter-sentence
	// gaps or repeated conditioning overhead. Segments remain intact for synced facial expressions.
	isVoiceCloning := strings.TrimSpace(effective.RefAudio) != "" && provider != ProviderKokoro
	if isVoiceCloning {
		fullText := strings.TrimSpace(utterance.Text)
		if fullText == "" {
			parts := make([]string, 0, len(utterance.Segments))
			for _, seg := range utterance.Segments {
				if t := strings.TrimSpace(seg.Text); t != "" {
					parts = append(parts, t)
				}
			}
			fullText = strings.Join(parts, " ")
		}
		if fullText == "" {
			return
		}

		expr := utterance.Expression
		if len(utterance.Segments) > 0 && strings.TrimSpace(utterance.Segments[0].Expression) != "" {
			expr = utterance.Segments[0].Expression
		}
		speed := effective.Rate
		fx := baseFX
		if modulate && expr != "" {
			speed, fx = ModulateForEmotion(speed, fx, expr, expressiveness)
		}

		clipID, err := svc.SynthesizeAndStore(ctx, SynthesizeRequest{
			Provider:   provider,
			Text:       fullText,
			Voice:      effective.TTSVoice,
			RefAudio:   effective.RefAudio,
			RefText:    effective.RefText,
			Speed:      speed,
			Expression: expr,
			FX:         fx,
		})
		if err != nil {
			slog.Warn("neural voice-cloning synthesis unavailable; falling back to on-device voice", "error", err)
			return
		}
		utterance.AudioURL = basePath + "/" + clipID
		return
	}

	type pendingJob struct {
		req     SynthesizeRequest
		resolve func(data []byte, contentType string, err error)
	}

	firstSynthesized := false
	var backgroundJobs []pendingJob

	for i := range utterance.Segments {
		segText := strings.TrimSpace(utterance.Segments[i].Text)
		if segText == "" {
			continue
		}
		segExpr := utterance.Segments[i].Expression
		if segExpr == "" {
			segExpr = utterance.Expression
		}

		speed := effective.Rate
		fx := baseFX
		// Only play musical chord intros on the first sentence so replies don't blip between every period.
		if firstSynthesized {
			fx.MusicalChords = false
		}
		if modulate && segExpr != "" {
			speed, fx = ModulateForEmotion(speed, fx, segExpr, expressiveness)
		}

		req := SynthesizeRequest{
			Provider:   provider,
			Text:       segText,
			Voice:      effective.TTSVoice,
			RefAudio:   effective.RefAudio,
			RefText:    effective.RefText,
			Speed:      speed,
			Expression: segExpr,
			FX:         fx,
		}

		if !firstSynthesized {
			// Synthesize the first segment synchronously so we immediately verify TTS availability
			// and let devices start speaking as soon as segment 0 is ready (~1-2s instead of waiting for all segments).
			clipID, err := svc.SynthesizeAndStore(ctx, req)
			if err != nil {
				slog.Warn("neural tts synthesis unavailable; falling back to on-device voice", "error", err)
				return
			}
			utterance.Segments[i].AudioURL = basePath + "/" + clipID
			firstSynthesized = true
			continue
		}

		// Pipeline remaining segments in the background while segment 0 is already playing.
		clipID, resolve := svc.ReserveClip()
		utterance.Segments[i].AudioURL = basePath + "/" + clipID
		backgroundJobs = append(backgroundJobs, pendingJob{req: req, resolve: resolve})
	}

	if len(backgroundJobs) > 0 {
		go func(jobs []pendingJob) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()

			for _, job := range jobs {
				audioBytes, contentType, err := svc.Synthesize(bgCtx, job.req)
				if err != nil {
					slog.Warn("background neural tts segment synthesis failed; device will fall back for segment", "error", err)
				}
				job.resolve(audioBytes, contentType, err)
			}
		}(backgroundJobs)
	}
}
