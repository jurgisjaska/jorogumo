package tts

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
)

const (
	// voiceCloneSinglePassMaxChars keeps typical 1-3 sentence cloned replies as one continuous
	// audio clip so there are zero mid-reply chunk handoff pauses and consistent prosody across
	// sentences. Longer paragraphs still pipeline by coalesced chunks, with Chunk 0 kept long
	// enough (~75+ chars, ~4s+ of speech) so Chunk 1 finishes synthesizing before Chunk 0 ends.
	voiceCloneSinglePassMaxChars = 220
	voiceCloneFirstChunkMinChars = 75
	voiceCloneFirstChunkMaxChars = 155
	voiceCloneNextChunkMaxChars  = 185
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

// WarmupCharacter pre-builds any fast reference audio clip and preloads the active
// character's neural TTS model into mlx-audio memory so the first reply speaks immediately.
func WarmupCharacter(ctx context.Context, svc *Service, voice *runtime.VoiceConfig) {
	if svc == nil || !svc.Enabled() || voice == nil || !voice.Enabled || !UsesNeuralTTS(voice.Engine) {
		return
	}
	if ProviderForVoiceEngine(voice.Engine) == ProviderKokoro {
		return
	}

	modelToWarm := svc.cfg.Model
	if refName := strings.TrimSpace(voice.RefAudio); refName != "" {
		if absPath, err := svc.ResolveVoiceSamplePath(refName); err == nil {
			_ = svc.PrepareFastRefAudio(absPath)
			modelToWarm = svc.cfg.CloneModel
		}
	}
	if err := svc.Warmup(ctx, modelToWarm); err != nil && ctx.Err() == nil {
		slog.Warn("tts startup warmup skipped", "model", modelToWarm, "error", err)
	}
}

// AttachUtteranceAudio synthesizes WAV clips via the Brain TTS service for utterances configured
// to use either MLX-Audio ("tts") or Kokoro Docker ("kokoro"). Detected emotions remain on the
// utterance segments for device facial expressions and do not alter voice speed, pitch, or FX.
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

	// Ensure long single-segment utterances (e.g. direct /admin/speak with fixed expression)
	// are split along sentence boundaries so chunk 0 can start playing right away.
	if len(utterance.Segments) == 1 && len(strings.TrimSpace(utterance.Segments[0].Text)) > voiceCloneSinglePassMaxChars {
		rawParts := emotion.SplitSegments(utterance.Segments[0].Text)
		if len(rawParts) > 1 {
			baseExpr := utterance.Segments[0].Expression
			if baseExpr == "" {
				baseExpr = utterance.Expression
			}
			expanded := make([]runtime.SpeechSegment, 0, len(rawParts))
			for _, part := range rawParts {
				expanded = append(expanded, runtime.SpeechSegment{
					Text:       part,
					Expression: baseExpr,
				})
			}
			utterance.Segments = expanded
		}
	}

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

		// Short cloned replies synthesize cleanly in one pass (~1.5s) with zero extra conditioning overhead.
		chunks := coalesceVoiceCloneSegments(utterance.Segments)
		if len(fullText) <= voiceCloneSinglePassMaxChars || len(chunks) <= 1 {
			clipID, err := svc.SynthesizeAndStore(ctx, SynthesizeRequest{
				Provider: provider,
				Text:     fullText,
				Voice:    effective.TTSVoice,
				RefAudio: effective.RefAudio,
				RefText:  effective.RefText,
				Speed:    effective.Rate,
				FX:       baseFX,
			})
			if err != nil {
				slog.Warn("neural voice-cloning synthesis unavailable; falling back to on-device voice", "error", err)
				return
			}
			utterance.AudioURL = basePath + "/" + clipID
			return
		}

		// Longer multi-sentence cloned replies pipeline coalesced chunks so playback begins
		// right after chunk 0 finishes (~1.5-2s) while remaining chunks synthesize during playback.
		utterance.Segments = chunks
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
		fx := baseFX
		// Only play musical chord intros on the first sentence so replies don't blip between every period.
		if firstSynthesized {
			fx.MusicalChords = false
		}

		req := SynthesizeRequest{
			Provider: provider,
			Text:     segText,
			Voice:    effective.TTSVoice,
			RefAudio: effective.RefAudio,
			RefText:  effective.RefText,
			Speed:    effective.Rate,
			FX:       fx,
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

// coalesceVoiceCloneSegments merges tiny adjacent segments (e.g. a 1-word exclamation like "Amaze!")
// into natural ~1-2 sentence speaking chunks so chunk 0 starts speaking fast (~1.5-2s) while lasting
// long enough during playback (~3s+) for chunk 1 to finish synthesizing seamlessly in the background.
func coalesceVoiceCloneSegments(segments []runtime.SpeechSegment) []runtime.SpeechSegment {
	clean := make([]runtime.SpeechSegment, 0, len(segments))
	for _, seg := range segments {
		t := strings.TrimSpace(seg.Text)
		if t == "" {
			continue
		}
		clean = append(clean, runtime.SpeechSegment{
			Text:       t,
			Expression: seg.Expression,
		})
	}
	if len(clean) <= 1 {
		return clean
	}

	out := make([]runtime.SpeechSegment, 0, len(clean))
	cur := clean[0]
	curDominantLen := len(cur.Text)

	for i := 1; i < len(clean); i++ {
		next := clean[i]
		combinedLen := len(cur.Text) + 1 + len(next.Text)

		isFirstChunk := len(out) == 0
		shouldMerge := false
		if isFirstChunk {
			// Ensure chunk 0 is long enough to cover chunk 1's background synthesis without growing too slow.
			shouldMerge = len(cur.Text) < voiceCloneFirstChunkMinChars && combinedLen <= voiceCloneFirstChunkMaxChars
		} else {
			shouldMerge = combinedLen <= voiceCloneNextChunkMaxChars
		}

		if shouldMerge {
			cur.Text = cur.Text + " " + next.Text
			if len(next.Text) > curDominantLen && strings.TrimSpace(next.Expression) != "" {
				cur.Expression = next.Expression
				curDominantLen = len(next.Text)
			}
		} else {
			out = append(out, cur)
			cur = next
			curDominantLen = len(cur.Text)
		}
	}
	out = append(out, cur)
	return out
}
