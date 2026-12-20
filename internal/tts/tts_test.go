package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func makeTestSineWAV(sampleRate uint32, durationSec float64, freq float64) []byte {
	n := int(float64(sampleRate) * durationSec)
	samples := make([]float64, n)
	for i := 0; i < n; i++ {
		samples[i] = 0.4 * math.Sin(2*math.Pi*freq*float64(i)/float64(sampleRate))
	}
	return encodePCM16WAV(sampleRate, samples)
}

func TestApplyFXPresetsAndWAVRoundTrip(t *testing.T) {
	baseWAV := makeTestSineWAV(24000, 0.35, 220.0)

	t.Run("clean preset passes through unmodified", func(t *testing.T) {
		out, err := ApplyFX(baseWAV, "Hello", PresetFX(FXPresetNone))
		require.NoError(t, err)
		assert.Equal(t, baseWAV, out)
	})

	t.Run("rocky preset adds musical chord intro and metallic resonance", func(t *testing.T) {
		out, err := ApplyFX(baseWAV, "Amaze! Ready to work, question?", PresetFX(FXPresetRocky))
		require.NoError(t, err)
		assert.Greater(t, len(out), len(baseWAV), "musical chords and reverb should extend audio length")

		decoded, err := decodePCM16WAV(out)
		require.NoError(t, err)
		assert.Equal(t, uint32(24000), decoded.sampleRate)
		assert.NotEmpty(t, decoded.samples)
	})

	t.Run("rocky-clone preset preserves pitch and adds audible musical chords with lead-in pad", func(t *testing.T) {
		profile := PresetFX(FXPresetRockyClone)
		assert.True(t, profile.MusicalChords)
		assert.InDelta(t, 1.0, profile.PitchShift, 0.0001)
		assert.InDelta(t, 0.0, profile.RadioFilter, 0.0001)
		assert.Less(t, profile.Metallic, PresetFX(FXPresetRocky).Metallic)

		// Realistic speech-level clip (~0.11 RMS, ~0.16 peak).
		n := int(24000 * 0.5)
		speech := make([]float64, n)
		for i := range speech {
			speech[i] = 0.16 * math.Sin(2*math.Pi*190.0*float64(i)/24000.0)
		}
		speechWAV := encodePCM16WAV(24000, speech)

		out, err := ApplyFX(speechWAV, "Amaze! Ready to work, question?", profile)
		require.NoError(t, err)
		assert.Greater(t, len(out), len(speechWAV))

		decoded, err := decodePCM16WAV(out)
		require.NoError(t, err)
		require.Greater(t, len(decoded.samples), 24000/2)

		// Lead-in (0..35ms) should stay quiet so phone audio amp wake-up doesn't clip chord 1.
		var leadPeak float64
		for _, s := range decoded.samples[:int(24000*0.035)] {
			if a := math.Abs(s); a > leadPeak {
				leadPeak = a
			}
		}
		assert.Less(t, leadPeak, 0.01)

		// Intro chord region (45..300ms) should be clearly audible alongside speech.
		var introPeak float64
		for _, s := range decoded.samples[int(24000*0.045):int(24000*0.30)] {
			if a := math.Abs(s); a > introPeak {
				introPeak = a
			}
		}
		assert.Greater(t, introPeak, 0.12, "intro chords should be clearly audible at default rocky-clone chord_volume")

		// Higher chord_volume increases intro chord amplitude cleanly without clipping.
		louderProfile := profile
		louderProfile.ChordVolume = 0.85
		louderWAV, err := ApplyFX(speechWAV, "Amaze! Ready to work, question?", louderProfile)
		require.NoError(t, err)
		louderDecoded, err := decodePCM16WAV(louderWAV)
		require.NoError(t, err)
		var louderPeak float64
		for _, s := range louderDecoded.samples[int(24000*0.045):int(24000*0.30)] {
			if a := math.Abs(s); a > louderPeak {
				louderPeak = a
			}
		}
		assert.Greater(t, louderPeak, introPeak)
		assert.LessOrEqual(t, louderPeak, 0.96)
	})

	t.Run("tars and jarvis presets produce valid PCM WAV", func(t *testing.T) {
		for _, preset := range []string{FXPresetTARS, FXPresetJarvis, FXPresetRobot, FXPresetRadio} {
			out, err := ApplyFX(baseWAV, "All systems operational.", PresetFX(preset))
			require.NoError(t, err)
			decoded, err := decodePCM16WAV(out)
			require.NoError(t, err)
			assert.Equal(t, uint32(24000), decoded.sampleRate)
		}
	})
}

func TestSelectEridianChordsWordMapping(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		expr      string
		wantMotif string
		wantOutro bool
	}{
		{
			name:      "fist my bump triggers celebratory fifths",
			text:      "Fist my bump!",
			wantMotif: "fist_bump",
		},
		{
			name:      "amaze triggers E major triad plus question outro",
			text:      "Amaze! Ready to work, question?",
			wantMotif: "amaze",
			wantOutro: true,
		},
		{
			name:      "sleep triggers descending lullaby",
			text:      "You sleep, I watch.",
			wantMotif: "sleep",
		},
		{
			name:      "bad math triggers warning triad with question outro",
			text:      "Why stupid, question? Bad bad bad math.",
			wantMotif: "warning",
			wantOutro: true,
		},
		{
			name:      "word boundaries avoid false warning on badge",
			text:      "Badge ready.",
			wantMotif: "default",
		},
		{
			name:      "friend triggers warm major-7th chime",
			text:      "We make science, friend.",
			wantMotif: "warm",
		},
		{
			name:      "question triggers inquisitive rising motif",
			text:      "How long since last test, question?",
			wantMotif: "question",
			wantOutro: true,
		},
		{
			name:      "happy triggers joyful rising triad",
			text:      "Happy happy happy!",
			wantMotif: "happy",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			motif, intro, outro := selectEridianChords(tc.text, tc.expr)
			assert.Equal(t, tc.wantMotif, motif)
			assert.NotEmpty(t, intro)
			if tc.wantOutro {
				assert.NotEmpty(t, outro)
			} else {
				assert.Empty(t, outro)
			}
		})
	}
}

func TestEmbeddedEridianAcousticSampleBank(t *testing.T) {
	bank := loadEridianSampleBank()
	require.NotNil(t, bank)
	require.NotNil(t, bank.ocarina)
	require.NotNil(t, bank.ocarinaVib)
	require.NotNil(t, bank.clarinet)
	require.NotNil(t, bank.flute)
	require.NotNil(t, bank.didgeridoo)

	for _, s := range []*eridianSample{bank.ocarina, bank.ocarinaVib, bank.clarinet, bank.flute, bank.didgeridoo} {
		assert.Equal(t, 24000.0, s.sampleRate)
		assert.Greater(t, len(s.samples), 12000)
		assert.Greater(t, s.rootHz, 50.0)
	}

	amaze := selectEridianAcousticMotif("Amaze! Ready to work, question?", "excited")
	assert.Equal(t, "amaze", amaze.name)
	require.NotEmpty(t, amaze.intro)
	assert.Less(t, amaze.intro[0].glideStart, amaze.intro[0].glideEnd, "amaze should sweep upward")
	require.NotNil(t, amaze.outro)
	assert.Greater(t, amaze.outro.glideEnd, amaze.outro.glideStart, "question outro should bend upward")

	warn := selectEridianAcousticMotif("Bad bad bad error!", "angry")
	assert.Equal(t, "warning", warn.name)
	assert.Greater(t, warn.mix.clarinet, warn.mix.ocarina, "warning motif should emphasize raspy low clarinet")
}

func TestServiceSynthesizeVoicesAndCache(t *testing.T) {
	sampleWAV := makeTestSineWAV(24000, 0.25, 300.0)
	var gotVoice string
	var gotSpeed float64

	svc := CreateService(Config{
		Enabled:      true,
		Provider:     "kokoro",
		BaseURL:      "http://tts.local/v1",
		Model:        "kokoro",
		DefaultVoice: "am_puck",
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/v1/audio/voices":
				body, _ := json.Marshal(map[string][]string{
					"voices": {"bm_george", "am_onyx", "am_puck", "af_bella"},
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			case "/v1/audio/speech":
				var req openAISpeechPayload
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				gotVoice = req.Voice
				gotSpeed = req.Speed
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"audio/wav"}},
					Body:       io.NopCloser(bytes.NewReader(sampleWAV)),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{},
					Body:       io.NopCloser(bytes.NewReader(nil)),
				}, nil
			}
		}),
	})

	status := svc.Status(context.Background())
	assert.True(t, status.Enabled)
	assert.True(t, status.Available)
	assert.Equal(t, 4, status.VoiceCount)
	assert.NotEmpty(t, status.FXPresets)

	clipID, err := svc.SynthesizeAndStore(context.Background(), SynthesizeRequest{
		Text:  "Amaze! Systems online, question?",
		Voice: "am_puck(2)+am_echo(1)",
		Speed: 1.1,
		FX:    PresetFX(FXPresetRocky),
	})
	require.NoError(t, err)
	assert.Equal(t, "am_puck(2)+am_echo(1)", gotVoice)
	assert.InDelta(t, 1.1, gotSpeed, 0.001)

	clip, ok := svc.GetClip(clipID)
	require.True(t, ok)
	assert.Equal(t, "audio/wav", clip.ContentType)
	assert.Greater(t, len(clip.Data), len(sampleWAV))
}

func TestModulateForEmotionAndEmotionChords(t *testing.T) {
	baseFX := PresetFX(FXPresetRocky)

	excitedSpeed, excitedFX := ModulateForEmotion(1.0, baseFX, "excited", 0.9)
	sadSpeed, sadFX := ModulateForEmotion(1.0, baseFX, "sad", 0.9)

	assert.Greater(t, excitedSpeed, 1.0)
	assert.Greater(t, excitedFX.PitchShift, baseFX.PitchShift)
	assert.Less(t, sadSpeed, 1.0)
	assert.Less(t, sadFX.PitchShift, baseFX.PitchShift)

	baseWAV := makeTestSineWAV(24000, 0.25, 220.0)
	sadWAV, err := ApplyFXWithEmotion(baseWAV, "Sorry about that.", "sad", sadFX)
	require.NoError(t, err)
	assert.Greater(t, len(sadWAV), len(baseWAV))
}

func TestMLXAudioVoiceCloningAndBlendFormatting(t *testing.T) {
	voicesDir := t.TempDir()
	sampleWAV := makeTestSineWAV(24000, 0.2, 260.0)

	var received []openAISpeechPayload
	svc := CreateService(Config{
		Enabled:      true,
		Provider:     ProviderMLXAudio,
		BaseURL:      "http://127.0.0.1:8880/v1",
		Model:        "mlx-community/Kokoro-82M-bf16",
		CloneModel:   "mlx-community/chatterbox-turbo-fp16",
		DefaultVoice: "am_puck",
		VoicesDir:    voicesDir,
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/v1/models":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`{"object":"list","data":[]}`))),
				}, nil
			case "/v1/audio/speech":
				var req openAISpeechPayload
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				received = append(received, req)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"audio/wav"}},
					Body:       io.NopCloser(bytes.NewReader(sampleWAV)),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{},
					Body:       io.NopCloser(bytes.NewReader(nil)),
				}, nil
			}
		}),
	})

	// Save a reference voice clip and reject unsafe filenames.
	saved, err := svc.SaveVoiceSample("J.A.R.V.I.S. Clip.wav", bytes.NewReader(sampleWAV))
	require.NoError(t, err)
	assert.Equal(t, "j-a-r-v-i-s-clip.wav", saved.Name)
	assert.Equal(t, int64(len(sampleWAV)), saved.SizeBytes)

	_, err = svc.ResolveVoiceSamplePath("../etc/passwd.wav")
	assert.ErrorIs(t, err, ErrInvalidVoiceSampleName)

	_, err = svc.SaveVoiceSample("script.exe", bytes.NewReader([]byte("nope")))
	assert.ErrorIs(t, err, ErrInvalidVoiceSampleName)

	// Health check uses /v1/models and reports cloning support + saved samples.
	st := svc.Status(context.Background())
	assert.True(t, st.Available)
	assert.True(t, st.SupportsCloning)
	require.Len(t, st.VoiceSamples, 1)
	assert.Equal(t, saved.Name, st.VoiceSamples[0].Name)

	// 1. Preset Kokoro request expands Kokoro-FastAPI blend syntax to comma-separated MLX voices + UK lang_code.
	_, _, err = svc.Synthesize(context.Background(), SynthesizeRequest{
		Text:  "Good day, sir.",
		Voice: "bm_george(2)+bm_daniel(1)",
		Speed: 0.98,
	})
	require.NoError(t, err)
	require.Len(t, received, 1)
	assert.Equal(t, "mlx-community/Kokoro-82M-bf16", received[0].Model)
	assert.Equal(t, "bm_george,bm_george,bm_daniel", received[0].Voice)
	assert.Equal(t, "b", received[0].LangCode)
	assert.Empty(t, received[0].RefAudio)

	// 2. Zero-shot voice cloning switches to CloneModel, passes absolute ref_audio path, and omits voice.
	_, _, err = svc.Synthesize(context.Background(), SynthesizeRequest{
		Text:     "All systems operational, sir.",
		Voice:    "bm_george",
		RefAudio: saved.Name,
		RefText:  "Good morning, sir.",
		Speed:    1.0,
	})
	require.NoError(t, err)
	require.Len(t, received, 2)
	assert.Equal(t, "mlx-community/chatterbox-turbo-fp16", received[1].Model)
	assert.Empty(t, received[1].Voice)
	assert.Contains(t, received[1].RefAudio, saved.Name)
	assert.Equal(t, "Good morning, sir.", received[1].RefText)

	// Deleting removes the clip cleanly.
	require.NoError(t, svc.DeleteVoiceSample(saved.Name))
	assert.Empty(t, svc.ListVoiceSamples())
}

func TestDualBackendMLXAudioAndKokoroDockerRouting(t *testing.T) {
	sampleWAV := makeTestSineWAV(24000, 0.15, 240.0)
	var hitHosts []string
	var hitPayloads []openAISpeechPayload

	svc := CreateService(Config{
		Enabled:       true,
		Provider:      ProviderMLXAudio,
		BaseURL:       "http://mlx.local:8890/v1",
		Model:         "mlx-community/Kokoro-82M-bf16",
		CloneModel:    "mlx-community/chatterbox-turbo-fp16",
		KokoroBaseURL: "http://kokoro.local:8880/v1",
		KokoroModel:   "kokoro",
		VoicesDir:     t.TempDir(),
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch {
			case r.URL.Host == "mlx.local:8890" && r.URL.Path == "/v1/models":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`{"object":"list","data":[]}`))),
				}, nil
			case r.URL.Host == "kokoro.local:8880" && r.URL.Path == "/v1/audio/voices":
				body, _ := json.Marshal(map[string][]string{"voices": {"am_onyx", "bm_george"}})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			case r.URL.Path == "/v1/audio/speech":
				hitHosts = append(hitHosts, r.URL.Host)
				var req openAISpeechPayload
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				hitPayloads = append(hitPayloads, req)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"audio/wav"}},
					Body:       io.NopCloser(bytes.NewReader(sampleWAV)),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{},
					Body:       io.NopCloser(bytes.NewReader(nil)),
				}, nil
			}
		}),
	})

	st := svc.Status(context.Background())
	assert.True(t, st.Available)
	require.NotNil(t, st.Kokoro)
	assert.True(t, st.Kokoro.Available)
	assert.Equal(t, 2, st.Kokoro.VoiceCount)

	// Default (MLX-Audio) request routes to :8890 with comma-separated MLX blend.
	_, _, err := svc.Synthesize(context.Background(), SynthesizeRequest{
		Text:  "Hello from MLX.",
		Voice: "am_puck(2)+am_echo(1)",
	})
	require.NoError(t, err)

	// Explicit Kokoro Docker request routes to :8880 with native Kokoro '+' blend intact.
	_, _, err = svc.Synthesize(context.Background(), SynthesizeRequest{
		Provider: ProviderKokoro,
		Text:     "Hello from Kokoro Docker.",
		Voice:    "am_onyx(2)+am_adam(1)",
	})
	require.NoError(t, err)

	require.Len(t, hitHosts, 2)
	assert.Equal(t, "mlx.local:8890", hitHosts[0])
	assert.Equal(t, "am_puck,am_puck,am_echo", hitPayloads[0].Voice)
	assert.Equal(t, "kokoro.local:8880", hitHosts[1])
	assert.Equal(t, "kokoro", hitPayloads[1].Model)
	assert.Equal(t, "am_onyx(2)+am_adam(1)", hitPayloads[1].Voice)
}

func TestPipelinedUtteranceAudioStartsImmediatelyAfterFirstSegment(t *testing.T) {
	sampleWAV := makeTestSineWAV(24000, 0.1, 220.0)
	releaseSecond := make(chan struct{})

	svc := CreateService(Config{
		Enabled:  true,
		Provider: ProviderMLXAudio,
		BaseURL:  "http://mlx.local:8890/v1",
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var req openAISpeechPayload
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			if req.Input == "Second sentence." {
				<-releaseSecond
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"audio/wav"}},
				Body:       io.NopCloser(bytes.NewReader(sampleWAV)),
			}, nil
		}),
	})

	utt := runtime.SpeechUtterance{
		Text: "First sentence. Second sentence.",
		Segments: []runtime.SpeechSegment{
			{Text: "First sentence.", Expression: "happy"},
			{Text: "Second sentence.", Expression: "curious"},
		},
		Voice: &runtime.VoiceConfig{Enabled: true, Engine: runtime.VoiceEngineTTS, TTSVoice: "am_puck", Rate: 1.0},
	}

	// AttachUtteranceAudio must return as soon as segment 0 is ready, without waiting for segment 1.
	doneAttach := make(chan struct{})
	go func() {
		AttachUtteranceAudio(context.Background(), svc, &utt, utt.Voice, nil, "/admin/tts/audio")
		close(doneAttach)
	}()

	select {
	case <-doneAttach:
	case <-time.After(1 * time.Second):
		t.Fatal("AttachUtteranceAudio blocked waiting for segment 1 instead of pipelining it")
	}

	require.NotEmpty(t, utt.Segments[0].AudioURL)
	require.NotEmpty(t, utt.Segments[1].AudioURL)

	clip0ID := strings.TrimPrefix(utt.Segments[0].AudioURL, "/admin/tts/audio/")
	clip1ID := strings.TrimPrefix(utt.Segments[1].AudioURL, "/admin/tts/audio/")

	// Segment 0 is immediately ready; segment 1 resolves as soon as background synthesis completes.
	_, ok := svc.GetClip(clip0ID)
	assert.True(t, ok)

	go func() {
		time.Sleep(25 * time.Millisecond)
		close(releaseSecond)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	clip1, ok := svc.GetClipWait(ctx, clip1ID)
	require.True(t, ok)
	assert.Equal(t, sampleWAV, clip1.Data)
}

func TestVoiceCloningUsesSingleContinuousClipAndTrimSilence(t *testing.T) {
	voicesDir := t.TempDir()
	// Build a WAV with 0.4s leading silence, 0.2s tone, and 0.5s trailing silence.
	const sr = 24000
	padded := make([]float64, sr*11/10)
	for i := sr * 4 / 10; i < sr*6/10; i++ {
		padded[i] = 0.4 * math.Sin(2*math.Pi*300*float64(i)/float64(sr))
	}
	paddedWAV := encodePCM16WAV(sr, padded)

	trimmed := TrimSilence(paddedWAV)
	assert.Less(t, len(trimmed), len(paddedWAV)/2, "leading and trailing dead silence should be trimmed")

	var speechCalls int
	var gotInput string
	svc := CreateService(Config{
		Enabled:    true,
		Provider:   ProviderMLXAudio,
		BaseURL:    "http://mlx.local:8890/v1",
		CloneModel: "mlx-community/chatterbox-turbo-fp16",
		VoicesDir:  voicesDir,
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			speechCalls++
			var req openAISpeechPayload
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			gotInput = req.Input
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"audio/wav"}},
				Body:       io.NopCloser(bytes.NewReader(paddedWAV)),
			}, nil
		}),
	})

	saved, err := svc.SaveVoiceSample("rocky.wav", bytes.NewReader(paddedWAV))
	require.NoError(t, err)

	utt := runtime.SpeechUtterance{
		Text: "Amaze! Systems online, friend. Ready to work, question?",
		Segments: []runtime.SpeechSegment{
			{Text: "Amaze!", Expression: "surprised"},
			{Text: "Systems online, friend.", Expression: "love"},
			{Text: "Ready to work, question?", Expression: "curious"},
		},
		Voice: &runtime.VoiceConfig{
			Enabled:  true,
			Engine:   runtime.VoiceEngineTTS,
			RefAudio: saved.Name,
			Rate:     1.0,
		},
	}

	AttachUtteranceAudio(context.Background(), svc, &utt, utt.Voice, nil, "/admin/tts/audio")
	assert.Equal(t, 1, speechCalls, "short voice-cloning replies should synthesize in one continuous call")
	assert.Equal(t, utt.Text, gotInput)
	assert.NotEmpty(t, utt.AudioURL)
	assert.Len(t, utt.Segments, 3, "segments remain intact for synced facial expressions")
	assert.Empty(t, utt.Segments[0].AudioURL)
}

func TestVoiceCloningPipelinesLongRepliesAndCoalescesTinyOpener(t *testing.T) {
	voicesDir := t.TempDir()
	sampleWAV := makeTestSineWAV(24000, 0.12, 240.0)
	releaseLater := make(chan struct{})

	var inputs []string
	svc := CreateService(Config{
		Enabled:    true,
		Provider:   ProviderMLXAudio,
		BaseURL:    "http://mlx.local:8890/v1",
		CloneModel: "mlx-community/chatterbox-turbo-fp16",
		VoicesDir:  voicesDir,
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var req openAISpeechPayload
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			inputs = append(inputs, req.Input)
			if len(inputs) > 1 {
				<-releaseLater
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"audio/wav"}},
				Body:       io.NopCloser(bytes.NewReader(sampleWAV)),
			}, nil
		}),
	})

	saved, err := svc.SaveVoiceSample("rocky.wav", bytes.NewReader(sampleWAV))
	require.NoError(t, err)

	utt := runtime.SpeechUtterance{
		Text: "Amaze! You want a full voice and emotion demo, friend, question? Checking all systems now — sensors are green, memory is solid, and my math is good good good! Earlier hull sensor looked broken, which made me sad, then I found the loose cable. All fixed now, happy happy happy! Ready for the next big problem, question?",
		Segments: []runtime.SpeechSegment{
			{Text: "Amaze!", Expression: "surprised"},
			{Text: "You want a full voice and emotion demo, friend, question?", Expression: "curious"},
			{Text: "Checking all systems now — sensors are green, memory is solid, and my math is good good good!", Expression: "happy"},
			{Text: "Earlier hull sensor looked broken, which made me sad, then I found the loose cable.", Expression: "sad"},
			{Text: "All fixed now, happy happy happy!", Expression: "excited"},
			{Text: "Ready for the next big problem, question?", Expression: "curious"},
		},
		Voice: &runtime.VoiceConfig{
			Enabled:  true,
			Engine:   runtime.VoiceEngineTTS,
			RefAudio: saved.Name,
			Rate:     1.02,
		},
	}

	doneAttach := make(chan struct{})
	go func() {
		AttachUtteranceAudio(context.Background(), svc, &utt, utt.Voice, nil, "/admin/tts/audio")
		close(doneAttach)
	}()

	select {
	case <-doneAttach:
	case <-time.After(1 * time.Second):
		t.Fatal("AttachUtteranceAudio blocked waiting for later voice-clone chunks instead of pipelining")
	}

	assert.Empty(t, utt.AudioURL, "long pipelined voice cloning should attach per-chunk AudioURLs")
	require.GreaterOrEqual(t, len(utt.Segments), 2, "long reply should coalesce into multiple pipelined chunks")
	assert.Equal(t, "Amaze! You want a full voice and emotion demo, friend, question?", utt.Segments[0].Text)
	assert.Equal(t, "curious", utt.Segments[0].Expression)
	require.NotEmpty(t, utt.Segments[0].AudioURL)
	require.NotEmpty(t, utt.Segments[1].AudioURL)

	// Verify short-to-medium openers (e.g. J.A.R.V.I.S. 35-char opener) merge with sentence 2
	// so Chunk 0 lasts long enough for Chunk 1 to finish generating without stalling.
	jarvisChunks := coalesceVoiceCloneSegments([]runtime.SpeechSegment{
		{Text: "Good day, sir. Quick diagnostics check.", Expression: "proud"},
		{Text: "All primary systems are online and performing smoothly.", Expression: "happy"},
		{Text: "I did notice a brief anomaly earlier, though it turned out to be entirely harmless.", Expression: "curious"},
	})
	require.Len(t, jarvisChunks, 2)
	assert.Equal(t, "Good day, sir. Quick diagnostics check. All primary systems are online and performing smoothly.", jarvisChunks[0].Text)

	clip0ID := strings.TrimPrefix(utt.Segments[0].AudioURL, "/admin/tts/audio/")
	clip1ID := strings.TrimPrefix(utt.Segments[1].AudioURL, "/admin/tts/audio/")

	_, ok := svc.GetClip(clip0ID)
	assert.True(t, ok, "chunk 0 should be immediately playable")

	go func() {
		time.Sleep(25 * time.Millisecond)
		close(releaseLater)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	clip1, ok := svc.GetClipWait(ctx, clip1ID)
	require.True(t, ok)
	assert.NotEmpty(t, clip1.Data)
}

func TestClampInternalSilence(t *testing.T) {
	const sr = 24000

	t.Run("clamps overly long internal silence down to target while preserving speech", func(t *testing.T) {
		// 0.2s tone + 1.0s dead silence + 0.2s tone = 1.4s total.
		samples := make([]float64, sr*14/10)
		for i := 0; i < sr*2/10; i++ {
			samples[i] = 0.4 * math.Sin(2*math.Pi*300*float64(i)/float64(sr))
		}
		for i := sr * 12 / 10; i < sr*14/10; i++ {
			samples[i] = 0.4 * math.Sin(2*math.Pi*440*float64(i)/float64(sr))
		}
		inWAV := encodePCM16WAV(sr, samples)

		outWAV := ClampInternalSilence(inWAV, 420*time.Millisecond, 300*time.Millisecond)
		decoded, err := decodePCM16WAV(outWAV)
		require.NoError(t, err)

		// Expected duration: ~0.2s + 0.3s + 0.2s = ~0.7s (~16800 samples).
		expected := sr * 7 / 10
		assert.InDelta(t, expected, len(decoded.samples), float64(sr)*0.02, "long 1.0s pause should be clamped to ~300ms")
	})

	t.Run("preserves natural short pauses under maxPause unchanged", func(t *testing.T) {
		// 0.2s tone + 0.25s natural pause + 0.2s tone = 0.65s total.
		samples := make([]float64, sr*65/100)
		for i := 0; i < sr*20/100; i++ {
			samples[i] = 0.4 * math.Sin(2*math.Pi*300*float64(i)/float64(sr))
		}
		for i := sr * 45 / 100; i < sr*65/100; i++ {
			samples[i] = 0.4 * math.Sin(2*math.Pi*440*float64(i)/float64(sr))
		}
		inWAV := encodePCM16WAV(sr, samples)

		outWAV := ClampInternalSilence(inWAV, 420*time.Millisecond, 300*time.Millisecond)
		assert.Equal(t, inWAV, outWAV, "short natural pauses should not be modified")
	})

	t.Run("applies internal silence clamping only to voice-cloning requests", func(t *testing.T) {
		voicesDir := t.TempDir()
		// 0.2s tone + 0.9s internal silence + 0.2s tone = 1.3s total.
		samples := make([]float64, sr*13/10)
		for i := 0; i < sr*2/10; i++ {
			samples[i] = 0.4 * math.Sin(2*math.Pi*300*float64(i)/float64(sr))
		}
		for i := sr * 11 / 10; i < sr*13/10; i++ {
			samples[i] = 0.4 * math.Sin(2*math.Pi*440*float64(i)/float64(sr))
		}
		rawWAV := encodePCM16WAV(sr, samples)

		svc := CreateService(Config{
			Enabled:    true,
			Provider:   ProviderMLXAudio,
			BaseURL:    "http://mlx.local:8890/v1",
			CloneModel: "mlx-community/chatterbox-turbo-fp16",
			VoicesDir:  voicesDir,
		})
		svc.SetHTTPClient(&http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"audio/wav"}},
					Body:       io.NopCloser(bytes.NewReader(rawWAV)),
				}, nil
			}),
		})

		saved, err := svc.SaveVoiceSample("jarvis.wav", bytes.NewReader(rawWAV))
		require.NoError(t, err)

		// Preset voice (e.g. TARS) leaves internal pause untouched.
		presetOut, _, err := svc.Synthesize(context.Background(), SynthesizeRequest{
			Text:  "Humor setting... seventy-five percent.",
			Voice: "am_onyx",
		})
		require.NoError(t, err)
		presetDecoded, err := decodePCM16WAV(presetOut)
		require.NoError(t, err)
		assert.InDelta(t, sr*13/10, len(presetDecoded.samples), float64(sr)*0.08)

		// Cloned voice (e.g. J.A.R.V.I.S.) clamps the 0.9s internal pause to ~0.3s.
		cloneOut, _, err := svc.Synthesize(context.Background(), SynthesizeRequest{
			Text:     "Good day, sir. All systems are operational.",
			RefAudio: saved.Name,
		})
		require.NoError(t, err)
		cloneDecoded, err := decodePCM16WAV(cloneOut)
		require.NoError(t, err)
		assert.InDelta(t, sr*7/10, len(cloneDecoded.samples), float64(sr)*0.08)
	})
}

func TestServiceWarmupCallsModelsEndpoint(t *testing.T) {
	var warmedModel string
	svc := CreateService(Config{
		Enabled:    true,
		Provider:   ProviderMLXAudio,
		BaseURL:    "http://mlx.local:8890/v1",
		CloneModel: "mlx-community/chatterbox-turbo-fp16",
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/v1/models" && r.Method == http.MethodGet {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`{"object":"list","data":[]}`))),
				}, nil
			}
			if r.URL.Path == "/v1/models" && r.Method == http.MethodPost {
				warmedModel = r.URL.Query().Get("model_name")
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`{"status":"success"}`))),
				}, nil
			}
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(bytes.NewReader(nil))}, nil
		}),
	})

	require.NoError(t, svc.Warmup(context.Background(), "mlx-community/chatterbox-turbo-fp16"))
	assert.Equal(t, "mlx-community/chatterbox-turbo-fp16", warmedModel)
}

func TestServiceTranscribeCallsMLXAudioAndCleansTranscript(t *testing.T) {
	sampleWAV := makeTestSineWAV(16000, 0.25, 300.0)
	var gotModel, gotLang, gotPrompt, gotFormat string
	var gotAudioLen int

	svc := CreateService(Config{
		Enabled:  true,
		Provider: ProviderMLXAudio,
		BaseURL:  "http://mlx.local:8890/v1",
		STTModel: DefaultSTTModel,
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			require.Equal(t, "/v1/audio/transcriptions", r.URL.Path)
			require.NoError(t, r.ParseMultipartForm(4<<20))
			gotModel = r.FormValue("model")
			gotLang = r.FormValue("language")
			gotPrompt = r.FormValue("prompt")
			gotFormat = r.FormValue("response_format")
			f, _, err := r.FormFile("file")
			require.NoError(t, err)
			defer func() { _ = f.Close() }()
			raw, _ := io.ReadAll(f)
			gotAudioLen = len(raw)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader([]byte(`{"text":"  Change to Jarvis  "}`))),
			}, nil
		}),
	})

	res, err := svc.Transcribe(context.Background(), TranscribeRequest{
		Audio:    sampleWAV,
		Filename: "speech.wav",
		Language: "en-US",
		Prompt:   "Rocky, TARS, J.A.R.V.I.S.",
	})
	require.NoError(t, err)
	assert.Equal(t, "Change to Jarvis", res.Text)
	assert.Equal(t, DefaultSTTModel, gotModel)
	assert.Equal(t, "en", gotLang)
	assert.Equal(t, "Rocky, TARS, J.A.R.V.I.S.", gotPrompt)
	assert.Equal(t, "json", gotFormat)
	assert.Equal(t, len(sampleWAV), gotAudioLen)
}

func TestAttachUtteranceAudioDoesNotModulateVoiceByEmotion(t *testing.T) {
	sampleWAV := makeTestSineWAV(24000, 0.15, 240.0)

	var (
		mu     sync.Mutex
		speeds []float64
	)
	svc := CreateService(Config{
		Enabled:  true,
		Provider: ProviderMLXAudio,
		BaseURL:  "http://mlx.local:8890/v1",
	})
	svc.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var req openAISpeechPayload
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			mu.Lock()
			speeds = append(speeds, req.Speed)
			mu.Unlock()
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"audio/wav"}},
				Body:       io.NopCloser(bytes.NewReader(sampleWAV)),
			}, nil
		}),
	})

	utt := runtime.SpeechUtterance{
		Text:       "That is amazing! I feel a little sad though.",
		Expression: "sad",
		Segments: []runtime.SpeechSegment{
			{Text: "That is amazing!", Expression: "excited"},
			{Text: "I feel a little sad though.", Expression: "sad"},
		},
		Voice: &runtime.VoiceConfig{
			Enabled:  true,
			Engine:   runtime.VoiceEngineTTS,
			TTSVoice: "am_puck",
			Rate:     1.05,
			FX:       &runtime.VoiceFXConfig{Preset: FXPresetNone, PitchShift: 1.0},
		},
	}

	// Even when legacy EmotionConfig has ModulateVoice=true, TTS speed and audio stay unmodulated.
	legacyEmotion := &runtime.EmotionConfig{
		Enabled:        true,
		Expressiveness: 0.95,
		ModulateVoice:  true,
	}
	AttachUtteranceAudio(context.Background(), svc, &utt, utt.Voice, legacyEmotion, "/admin/tts/audio")

	require.Len(t, utt.Segments, 2)
	assert.Equal(t, "excited", utt.Segments[0].Expression)
	assert.Equal(t, "sad", utt.Segments[1].Expression)

	clip0ID := strings.TrimPrefix(utt.Segments[0].AudioURL, "/admin/tts/audio/")
	clip1ID := strings.TrimPrefix(utt.Segments[1].AudioURL, "/admin/tts/audio/")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	clip0, ok := svc.GetClipWait(ctx, clip0ID)
	require.True(t, ok)
	clip1, ok := svc.GetClipWait(ctx, clip1ID)
	require.True(t, ok)

	// Without pitch shift or emotion FX, both segments produce unmodified audio at the exact configured rate.
	assert.Equal(t, sampleWAV, clip0.Data)
	assert.Equal(t, sampleWAV, clip1.Data)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, speeds, 2)
	assert.InDelta(t, 1.05, speeds[0], 0.0001)
	assert.InDelta(t, 1.05, speeds[1], 0.0001)
}

func TestApplyTTSPronunciations(t *testing.T) {
	runtime.SetLiveHousehold(nil)
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "rewrites Lithuanian family names",
			input:    "Good day, Jurgis! Please tell Danutė and Ema hello.",
			expected: "Good day, Yur-giss! Please tell Dah-noo-teh and Emma hello.",
		},
		{
			name:     "handles possessives, vocative, and ASCII Danute",
			input:    "Jurgis's laptop, Jurgi! Danutė's tea, Danute, and Ema's drawing.",
			expected: "Yur-giss's laptop, Yur-ghi! Dah-noo-teh's tea, Dah-noo-teh, and Emma's drawing.",
		},
		{
			name:     "does not modify substrings inside unrelated English words",
			input:    "Check email at the cinema; everything remains remarkably systematic.",
			expected: "Check email at the cinema; everything remains remarkably systematic.",
		},
		{
			name:     "case-insensitive matching at Unicode boundaries",
			input:    "HELLO JURGIS, DANUTĖ, EMA!",
			expected: "HELLO Yur-giss, Dah-noo-teh, Emma!",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ApplyTTSPronunciations(tc.input))
		})
	}

	t.Run("Synthesize sends phonetic input to backend while keeping original text untouched", func(t *testing.T) {
		sampleWAV := makeTestSineWAV(24000, 0.08, 300.0)
		var sentInput string
		svc := CreateService(Config{
			Enabled:  true,
			Provider: ProviderMLXAudio,
			BaseURL:  "http://mlx.local:8890/v1",
		})
		svc.SetHTTPClient(&http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				var req openAISpeechPayload
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				sentInput = req.Input
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"audio/wav"}},
					Body:       io.NopCloser(bytes.NewReader(sampleWAV)),
				}, nil
			}),
		})

		_, _, err := svc.Synthesize(context.Background(), SynthesizeRequest{
			Text:  "Welcome home, Jurgis, Danutė, and Ema!",
			Voice: "bm_george",
		})
		require.NoError(t, err)
		assert.Equal(t, "Welcome home, Yur-giss, Dah-noo-teh, and Emma!", sentInput)
	})
}
