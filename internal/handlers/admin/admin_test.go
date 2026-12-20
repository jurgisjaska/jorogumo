package admin

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/commands"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/jurgisjaska/jorogumo/internal/tts"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubTTSTransport func(*http.Request) (*http.Response, error)

func (f stubTTSTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func makeMinimalPCM16WAV() []byte {
	const sr = 24000
	const samples = 2400
	dataSize := samples * 2
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sr))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sr*2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))
	for i := 0; i < samples; i++ {
		_ = binary.Write(buf, binary.LittleEndian, int16(1200))
	}
	return buf.Bytes()
}

func TestAdminDashboardAndDeviceRoutes(t *testing.T) {
	e := echo.New()
	state := runtime.CreateState("local-mock")
	hw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true})
	engine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), tools.CreateDefaultRegistry(), hw, state)

	CreateAdmin(e, engine, state, hw)

	t.Run("returns supported expressions catalog as JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/expressions", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp struct {
			Data struct {
				Emotions []hardware.ExpressionInfo `json:"emotions"`
				States   []hardware.ExpressionInfo `json:"states"`
				All      []hardware.ExpressionInfo `json:"all"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.NotEmpty(t, resp.Data.Emotions)
		assert.NotEmpty(t, resp.Data.States)
		assert.Len(t, resp.Data.All, len(hardware.SupportedExpressions()))
	})

	t.Run("does not serve embedded admin HTML", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("renders device face UI HTML", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/device", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "robot-face-svg")
		assert.Contains(t, body, `data-speaking="false"`)
		assert.Contains(t, body, "mouth-happy")
		assert.Contains(t, body, "mouth-speak-happy")
		assert.Contains(t, body, "mouth-speak-sad")
		assert.Contains(t, body, "mouth-speak-angry")
		assert.Contains(t, body, "mouth-speak-surprised")
		assert.Contains(t, body, "mouth-laughing")
		assert.Contains(t, body, "mouth-scared")
		assert.Contains(t, body, "eye-heart")
		assert.Contains(t, body, "eye-arc")
		assert.Contains(t, body, "eye-star")
		assert.Contains(t, body, "device-chat-form")
		assert.Contains(t, body, "motion-toggle")
		assert.Contains(t, body, "voice-toggle")
		assert.Contains(t, body, "listen-toggle")
		assert.Contains(t, body, "face-trigger")
		assert.Contains(t, body, "JorogumoNativeTTS")
		assert.Contains(t, body, "JorogumoNativeSTT")
		assert.Contains(t, body, "let lastInteractionKey =")
		assert.Contains(t, body, "hasNewInteraction")
		assert.Contains(t, body, "isLikelySelfEcho")
		assert.Contains(t, body, "isAssistantBusyForWake")
	})

	t.Run("seeds lastInteractionKey on /device from latest persisted interaction", func(t *testing.T) {
		state.RecordInteraction(runtime.InteractionLog{
			UserInput: "Hello Jarvis",
			Response:  "At your service, sir.",
		})

		req := httptest.NewRequest(http.MethodGet, "/device", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		snap := state.Snapshot()
		require.NotEmpty(t, snap.Interactions)
		latest := snap.Interactions[len(snap.Interactions)-1]
		expectedKey := interactionLogKey(latest)
		assert.Contains(t, rec.Body.String(), expectedKey)
	})

	t.Run("renders simplified face-only kiosk HTML for Android", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/device?kiosk=1", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `data-kiosk="true"`)
		assert.Contains(t, body, "robot-face-svg")
		assert.Contains(t, body, "face-trigger")
		assert.Contains(t, body, "JorogumoNativeTTS")
		assert.Contains(t, body, "JorogumoNativeSTT")
		assert.NotContains(t, body, `id="device-chat-form"`)
		assert.NotContains(t, body, `id="motion-toggle"`)
		assert.NotContains(t, body, `id="voice-toggle"`)
		assert.NotContains(t, body, `id="listen-toggle"`)
	})

	t.Run("updates facial expression and rejects unsupported expressions", func(t *testing.T) {
		validReq := httptest.NewRequest(http.MethodPost, "/admin/expression", bytes.NewBufferString(`{"expression":"Love"}`))
		validReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		validRec := httptest.NewRecorder()
		e.ServeHTTP(validRec, validReq)

		assert.Equal(t, http.StatusOK, validRec.Code)
		assert.Equal(t, hardware.ExpressionLove, state.Character().Expression)
		assert.False(t, state.Character().Speaking)
		assert.Equal(t, hardware.ExpressionLove, hw.State().Expression)

		comboReq := httptest.NewRequest(http.MethodPost, "/admin/expression", bytes.NewBufferString(`{"expression":"excited","speaking":true}`))
		comboReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		comboRec := httptest.NewRecorder()
		e.ServeHTTP(comboRec, comboReq)

		assert.Equal(t, http.StatusOK, comboRec.Code)
		assert.Equal(t, hardware.ExpressionExcited, state.Character().Expression)
		assert.True(t, state.Character().Speaking)

		invalidReq := httptest.NewRequest(http.MethodPost, "/admin/expression", bytes.NewBufferString(`{"expression":"unknown"}`))
		invalidReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		invalidRec := httptest.NewRecorder()
		e.ServeHTTP(invalidRec, invalidReq)

		assert.Equal(t, http.StatusBadRequest, invalidRec.Code)
		assert.Equal(t, hardware.ExpressionExcited, state.Character().Expression)
	})

	t.Run("updates character config on the fly via JSON", func(t *testing.T) {
		body := bytes.NewBufferString(`{"name":"Jorogumo Mk II","system_prompt":"Be concise and friendly.","temperature":0.6}`)
		req := httptest.NewRequest(http.MethodPost, "/admin/config", body)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAccept, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "Jorogumo Mk II", state.Character().Name)
	})

	t.Run("enqueues direct speech and stops playback", func(t *testing.T) {
		body := bytes.NewBufferString(`{"text":"All systems nominal!","expression":"happy","target_device_id":"android-kiosk-01"}`)
		req := httptest.NewRequest(http.MethodPost, "/admin/speak", body)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAccept, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "All systems nominal!", hw.State().LastUtterance)
		assert.Equal(t, hardware.ExpressionHappy, state.Character().Expression)

		snap := state.Snapshot()
		require.NotEmpty(t, snap.Speech.Utterances)
		last := snap.Speech.Utterances[len(snap.Speech.Utterances)-1]
		assert.Equal(t, "All systems nominal!", last.Text)
		assert.Equal(t, hardware.ExpressionHappy, last.Expression)
		assert.Equal(t, "admin", last.Source)
		assert.Equal(t, "android-kiosk-01", last.TargetDeviceID)

		// Snapshot filtered by another device_id excludes targeted utterance.
		otherReq := httptest.NewRequest(http.MethodGet, "/admin/snapshot?device_id=browser-other", nil)
		otherRec := httptest.NewRecorder()
		e.ServeHTTP(otherRec, otherReq)
		assert.Equal(t, http.StatusOK, otherRec.Code)
		assert.NotContains(t, otherRec.Body.String(), "All systems nominal!")

		// Snapshot filtered by matching device_id includes targeted utterance.
		matchReq := httptest.NewRequest(http.MethodGet, "/admin/snapshot?device_id=android-kiosk-01", nil)
		matchRec := httptest.NewRecorder()
		e.ServeHTTP(matchRec, matchReq)
		assert.Equal(t, http.StatusOK, matchRec.Code)
		assert.Contains(t, matchRec.Body.String(), "All systems nominal!")

		badReq := httptest.NewRequest(http.MethodPost, "/admin/speak", bytes.NewBufferString(`{"text":"   "}`))
		badReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		badRec := httptest.NewRecorder()
		e.ServeHTTP(badRec, badReq)
		assert.Equal(t, http.StatusBadRequest, badRec.Code)

		autoReq := httptest.NewRequest(http.MethodPost, "/admin/speak", bytes.NewBufferString(`{"text":"I am so sorry! Hahaha that was hilarious!","expression":"auto"}`))
		autoReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		autoRec := httptest.NewRecorder()
		e.ServeHTTP(autoRec, autoReq)
		assert.Equal(t, http.StatusOK, autoRec.Code)
		assert.Equal(t, hardware.ExpressionSad, state.Character().Expression)
		assert.Equal(t, hardware.ExpressionSad, hw.State().Expression)

		autoSnap := state.Snapshot()
		require.NotEmpty(t, autoSnap.Speech.Utterances)
		autoUtterance := autoSnap.Speech.Utterances[len(autoSnap.Speech.Utterances)-1]
		require.Len(t, autoUtterance.Segments, 2)
		assert.Equal(t, hardware.ExpressionSad, autoUtterance.Segments[0].Expression)
		assert.Equal(t, hardware.ExpressionLaughing, autoUtterance.Segments[1].Expression)
		assert.Equal(t, hardware.ExpressionLaughing, autoUtterance.Expression)

		stopReq := httptest.NewRequest(http.MethodPost, "/admin/speak/stop", nil)
		stopReq.Header.Set(echo.HeaderAccept, echo.MIMEApplicationJSON)
		stopRec := httptest.NewRecorder()
		e.ServeHTTP(stopRec, stopReq)
		assert.Equal(t, http.StatusOK, stopRec.Code)

		var stopResp struct {
			Data struct {
				StopSeq uint64 `json:"stop_seq"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(stopRec.Body.Bytes(), &stopResp))
		assert.GreaterOrEqual(t, stopResp.Data.StopSeq, uint64(1))
	})

	t.Run("streams state snapshots over SSE", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		req := httptest.NewRequest(http.MethodGet, "/admin/events", nil).WithContext(ctx)
		rec := httptest.NewRecorder()

		done := make(chan struct{})
		go func() {
			e.ServeHTTP(rec, req)
			close(done)
		}()

		time.Sleep(25 * time.Millisecond)
		state.EnqueueSpeech(runtime.SpeechUtterance{Text: "Systems ready.", Source: "admin"})
		time.Sleep(25 * time.Millisecond)
		cancel()
		<-done

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Header().Get(echo.HeaderContentType), "text/event-stream")
		assert.Contains(t, rec.Body.String(), "event: snapshot")
		assert.Contains(t, rec.Body.String(), "Systems ready.")
	})

	t.Run("closes SSE stream promptly on state shutdown", func(t *testing.T) {
		shutdownState := runtime.CreateState("local-mock")
		shutdownEcho := echo.New()
		CreateAdmin(shutdownEcho, engine, shutdownState, hw)

		req := httptest.NewRequest(http.MethodGet, "/admin/events", nil)
		rec := httptest.NewRecorder()

		done := make(chan struct{})
		go func() {
			shutdownEcho.ServeHTTP(rec, req)
			close(done)
		}()

		time.Sleep(20 * time.Millisecond)
		shutdownState.Close()

		select {
		case <-done:
		case <-time.After(500 * time.Millisecond):
			t.Fatal("expected SSE handler to exit immediately after state.Close()")
		}
	})

	t.Run("manages character library CRUD, activation, duplication, and voice preview", func(t *testing.T) {
		libEcho := echo.New()
		libState := runtime.CreateState("local-mock")
		libHw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true, AudioOut: true})
		libEngine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), tools.CreateDefaultRegistry(), libHw, libState)
		CreateAdmin(libEcho, libEngine, libState, libHw)

		// List starter characters (Rocky, TARS, J.A.R.V.I.S.).
		listReq := httptest.NewRequest(http.MethodGet, "/admin/characters", nil)
		listRec := httptest.NewRecorder()
		libEcho.ServeHTTP(listRec, listReq)
		assert.Equal(t, http.StatusOK, listRec.Code)

		var listResp struct {
			Data []runtime.CharacterConfig `json:"data"`
		}
		require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &listResp))
		require.Len(t, listResp.Data, 3)
		assert.Equal(t, "Rocky", listResp.Data[0].Name)
		assert.Equal(t, "TARS", listResp.Data[1].Name)
		assert.Equal(t, "J.A.R.V.I.S.", listResp.Data[2].Name)

		// Preview J.A.R.V.I.S. voice without switching active character.
		previewReq := httptest.NewRequest(http.MethodPost, "/admin/characters/jarvis/preview", bytes.NewBufferString(`{"target_device_id":"android-kiosk-1"}`))
		previewReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		previewRec := httptest.NewRecorder()
		libEcho.ServeHTTP(previewRec, previewReq)
		assert.Equal(t, http.StatusOK, previewRec.Code)
		assert.Equal(t, "Rocky", libState.Character().Name)
		snap := libState.Snapshot()
		require.NotEmpty(t, snap.Speech.Utterances)
		previewUtterance := snap.Speech.Utterances[len(snap.Speech.Utterances)-1]
		assert.Equal(t, "character-preview", previewUtterance.Source)
		require.NotNil(t, previewUtterance.Voice)
		assert.Equal(t, "en-GB", previewUtterance.Voice.Lang)

		// Activate TARS with greeting.
		actReq := httptest.NewRequest(http.MethodPost, "/admin/characters/tars/activate", bytes.NewBufferString(`{"greet":true}`))
		actReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		actRec := httptest.NewRecorder()
		libEcho.ServeHTTP(actRec, actReq)
		assert.Equal(t, http.StatusOK, actRec.Code)
		assert.Equal(t, "TARS", libState.Character().Name)
		assert.Contains(t, libHw.State().LastUtterance, "TARS online")

		// Create custom character.
		createBody := `{"name":"Baymax","persona":"Gentle companion.","system_prompt":"Speak calmly.","voice":{"enabled":true,"rate":0.9,"pitch":0.95,"lang":"en-US"}}`
		createReq := httptest.NewRequest(http.MethodPost, "/admin/characters", bytes.NewBufferString(createBody))
		createReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		createRec := httptest.NewRecorder()
		libEcho.ServeHTTP(createRec, createReq)
		assert.Equal(t, http.StatusCreated, createRec.Code)

		var createResp struct {
			Data runtime.CharacterConfig `json:"data"`
		}
		require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &createResp))
		assert.Equal(t, "baymax", createResp.Data.Slug)

		// Duplicate and delete the copy.
		dupReq := httptest.NewRequest(http.MethodPost, "/admin/characters/"+createResp.Data.ID+"/duplicate", nil)
		dupRec := httptest.NewRecorder()
		libEcho.ServeHTTP(dupRec, dupReq)
		assert.Equal(t, http.StatusCreated, dupRec.Code)

		var dupResp struct {
			Data runtime.CharacterConfig `json:"data"`
		}
		require.NoError(t, json.Unmarshal(dupRec.Body.Bytes(), &dupResp))
		assert.Equal(t, "Baymax Copy", dupResp.Data.Name)

		delReq := httptest.NewRequest(http.MethodDelete, "/admin/characters/"+dupResp.Data.ID, nil)
		delRec := httptest.NewRecorder()
		libEcho.ServeHTTP(delRec, delReq)
		assert.Equal(t, http.StatusOK, delRec.Code)
		assert.Len(t, libState.Characters(), 4)
	})

	t.Run("synthesizes neural TTS audio clips with FX and serves status and preview", func(t *testing.T) {
		sampleWAV := makeMinimalPCM16WAV()
		ttsSvc := tts.CreateService(tts.Config{
			Enabled:  true,
			Provider: "kokoro",
			BaseURL:  "http://kokoro.local/v1",
			Model:    "kokoro",
		})
		ttsSvc.SetHTTPClient(&http.Client{
			Transport: stubTTSTransport(func(r *http.Request) (*http.Response, error) {
				switch r.URL.Path {
				case "/v1/audio/voices":
					body, _ := json.Marshal(map[string][]string{"voices": {"am_puck", "bm_george"}})
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(bytes.NewReader(body)),
					}, nil
				case "/v1/audio/speech":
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

		ttsEcho := echo.New()
		ttsState := runtime.CreateState("local-mock")
		ttsHw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true, AudioOut: true})
		ttsEngine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), tools.CreateDefaultRegistry(), ttsHw, ttsState)
		CreateAdmin(ttsEcho, ttsEngine, ttsState, ttsHw).SetTTSService(ttsSvc)

		// Status endpoint reports Kokoro availability and FX presets.
		statusReq := httptest.NewRequest(http.MethodGet, "/admin/tts/status", nil)
		statusRec := httptest.NewRecorder()
		ttsEcho.ServeHTTP(statusRec, statusReq)
		assert.Equal(t, http.StatusOK, statusRec.Code)
		assert.Contains(t, statusRec.Body.String(), `"available":true`)
		assert.Contains(t, statusRec.Body.String(), `"rocky"`)

		// Speaking with Rocky (engine="tts") attaches an audio_url served by /admin/tts/audio/:id.
		speakReq := httptest.NewRequest(http.MethodPost, "/admin/speak", bytes.NewBufferString(`{"text":"Amaze! Ready to work, question?"}`))
		speakReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		speakRec := httptest.NewRecorder()
		ttsEcho.ServeHTTP(speakRec, speakReq)
		assert.Equal(t, http.StatusOK, speakRec.Code)

		snap := ttsState.Snapshot()
		require.NotEmpty(t, snap.Speech.Utterances)
		utt := snap.Speech.Utterances[len(snap.Speech.Utterances)-1]
		require.Len(t, utt.Segments, 1)
		require.NotEmpty(t, utt.Segments[0].AudioURL)

		audioReq := httptest.NewRequest(http.MethodGet, utt.Segments[0].AudioURL, nil)
		audioRec := httptest.NewRecorder()
		ttsEcho.ServeHTTP(audioRec, audioReq)
		assert.Equal(t, http.StatusOK, audioRec.Code)
		assert.Contains(t, audioRec.Header().Get("Content-Type"), "audio/wav")
		assert.Greater(t, audioRec.Body.Len(), len(sampleWAV))

		// Direct browser preview endpoint returns processed WAV bytes.
		prevReq := httptest.NewRequest(http.MethodPost, "/admin/tts/preview", bytes.NewBufferString(`{"text":"Good day, sir.","voice":{"enabled":true,"engine":"tts","tts_voice":"bm_george","rate":0.98,"fx":{"preset":"jarvis","reverb":0.24}}}`))
		prevReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		prevRec := httptest.NewRecorder()
		ttsEcho.ServeHTTP(prevRec, prevReq)
		assert.Equal(t, http.StatusOK, prevRec.Code)
		assert.Contains(t, prevRec.Header().Get("Content-Type"), "audio/wav")
		assert.Equal(t, "RIFF", prevRec.Body.String()[:4])
	})

	t.Run("uploads, lists, serves, and deletes voice cloning reference clips", func(t *testing.T) {
		voicesDir := t.TempDir()
		sampleWAV := makeMinimalPCM16WAV()

		ttsSvc := tts.CreateService(tts.Config{
			Enabled:    true,
			Provider:   tts.ProviderMLXAudio,
			BaseURL:    "http://127.0.0.1:8880/v1",
			Model:      "mlx-community/Kokoro-82M-bf16",
			CloneModel: "mlx-community/chatterbox-turbo-fp16",
			VoicesDir:  voicesDir,
		})
		ttsSvc.SetHTTPClient(&http.Client{
			Transport: stubTTSTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/models" {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(bytes.NewReader([]byte(`{"object":"list","data":[]}`))),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"audio/wav"}},
					Body:       io.NopCloser(bytes.NewReader(sampleWAV)),
				}, nil
			}),
		})

		sampleEcho := echo.New()
		sampleState := runtime.CreateState("local-mock")
		sampleHw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true, AudioOut: true})
		sampleEngine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), tools.CreateDefaultRegistry(), sampleHw, sampleState)
		CreateAdmin(sampleEcho, sampleEngine, sampleState, sampleHw).SetTTSService(ttsSvc)

		// Upload a reference clip via multipart/form-data.
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", "TARS Movie Clip.wav")
		require.NoError(t, err)
		_, err = part.Write(sampleWAV)
		require.NoError(t, err)
		require.NoError(t, writer.Close())

		uploadReq := httptest.NewRequest(http.MethodPost, "/admin/tts/samples", &body)
		uploadReq.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
		uploadRec := httptest.NewRecorder()
		sampleEcho.ServeHTTP(uploadRec, uploadReq)
		assert.Equal(t, http.StatusCreated, uploadRec.Code)
		assert.Contains(t, uploadRec.Body.String(), `"tars-movie-clip.wav"`)

		// List samples returns the uploaded clip.
		listReq := httptest.NewRequest(http.MethodGet, "/admin/tts/samples", nil)
		listRec := httptest.NewRecorder()
		sampleEcho.ServeHTTP(listRec, listReq)
		assert.Equal(t, http.StatusOK, listRec.Code)
		assert.Contains(t, listRec.Body.String(), `"tars-movie-clip.wav"`)

		// Serve sample returns audio/wav bytes.
		getReq := httptest.NewRequest(http.MethodGet, "/admin/tts/samples/tars-movie-clip.wav", nil)
		getRec := httptest.NewRecorder()
		sampleEcho.ServeHTTP(getRec, getReq)
		assert.Equal(t, http.StatusOK, getRec.Code)
		assert.Equal(t, "audio/wav", getRec.Header().Get("Content-Type"))
		assert.Equal(t, len(sampleWAV), getRec.Body.Len())

		// Delete sample removes it.
		delReq := httptest.NewRequest(http.MethodDelete, "/admin/tts/samples/tars-movie-clip.wav", nil)
		delRec := httptest.NewRecorder()
		sampleEcho.ServeHTTP(delRec, delReq)
		assert.Equal(t, http.StatusOK, delRec.Code)

		getAfterDelReq := httptest.NewRequest(http.MethodGet, "/admin/tts/samples/tars-movie-clip.wav", nil)
		getAfterDelRec := httptest.NewRecorder()
		sampleEcho.ServeHTTP(getAfterDelRec, getAfterDelReq)
		assert.Equal(t, http.StatusNotFound, getAfterDelRec.Code)
	})

	t.Run("transcribes uploaded WAV via /admin/stt/transcribe with character prompt", func(t *testing.T) {
		sampleWAV := makeMinimalPCM16WAV()
		var gotPrompt string
		sttSvc := tts.CreateService(tts.Config{
			Enabled:  true,
			Provider: tts.ProviderMLXAudio,
			BaseURL:  "http://127.0.0.1:8890/v1",
		})
		sttSvc.SetHTTPClient(&http.Client{
			Transport: stubTTSTransport(func(r *http.Request) (*http.Response, error) {
				require.Equal(t, "/v1/audio/transcriptions", r.URL.Path)
				require.NoError(t, r.ParseMultipartForm(4<<20))
				gotPrompt = r.FormValue("prompt")
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`{"text":"talk demo"}`))),
				}, nil
			}),
		})

		sttEcho := echo.New()
		sttState := runtime.CreateState("local-mock")
		sttHw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true, AudioIn: true})
		sttEngine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), tools.CreateDefaultRegistry(), sttHw, sttState)
		CreateAdmin(sttEcho, sttEngine, sttState, sttHw).SetTTSService(sttSvc)

		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		_ = writer.WriteField("lang", "en-US")
		part, err := writer.CreateFormFile("file", "speech.wav")
		require.NoError(t, err)
		_, err = part.Write(sampleWAV)
		require.NoError(t, err)
		require.NoError(t, writer.Close())

		req := httptest.NewRequest(http.MethodPost, "/admin/stt/transcribe", &body)
		req.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
		rec := httptest.NewRecorder()
		sttEcho.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"text":"talk demo"`)
		assert.Contains(t, gotPrompt, "Rocky")
		assert.Contains(t, gotPrompt, "TARS")
		assert.Contains(t, gotPrompt, "switch to TARS")
		assert.Contains(t, gotPrompt, "J.A.R.V.I.S.")
		assert.Contains(t, gotPrompt, "Jurgis")
		assert.Contains(t, gotPrompt, "Ema")
		assert.Contains(t, gotPrompt, "Danutė")
		assert.Contains(t, gotPrompt, "Danute")
	})

	t.Run("returns AI provider status including Gemini availability", func(t *testing.T) {
		router := ai.CreateRouter(ai.Config{
			Provider: ai.ProviderGemini,
			APIKey:   "test-key",
			Model:    "gemini-2.5-flash",
			BaseURL:  "https://gemini.test/v1beta",
		})
		router.Gemini().SetHTTPClient(&http.Client{
			Transport: stubTTSTransport(func(r *http.Request) (*http.Response, error) {
				require.Equal(t, "/v1beta/models", r.URL.Path)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewBufferString(`{"models":[{"name":"models/gemini-2.5-flash","displayName":"Gemini 2.5 Flash","supportedGenerationMethods":["generateContent"]}]}`)),
				}, nil
			}),
		})

		aiEcho := echo.New()
		aiState := runtime.CreateState("gemini-2.5-flash")
		aiHw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true})
		aiEngine := assistant.CreateEngine(router, tools.CreateDefaultRegistry(), aiHw, aiState)
		CreateAdmin(aiEcho, aiEngine, aiState, aiHw).SetAIRouter(router)

		req := httptest.NewRequest(http.MethodGet, "/admin/ai/status", nil)
		rec := httptest.NewRecorder()
		aiEcho.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"default_provider":"gemini"`)
		assert.Contains(t, rec.Body.String(), `"available":true`)
		assert.Contains(t, rec.Body.String(), `"gemini-2.5-flash"`)
	})

	t.Run("ends conversation cleanly via POST /admin/conversation/end", func(t *testing.T) {
		state.SetExpression(hardware.ExpressionListening)
		beforeStop := state.Snapshot().Speech.StopSeq

		req := httptest.NewRequest(http.MethodPost, "/admin/conversation/end", bytes.NewBufferString(`{"device_id":"android-kiosk","message":"stop"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, hardware.ExpressionIdle, state.Character().Expression)
		assert.Greater(t, state.Snapshot().Speech.StopSeq, beforeStop)
	})

	t.Run("lists, toggles, creates, tests, and deletes tools via /admin/tools", func(t *testing.T) {
		toolEcho := echo.New()
		toolState := runtime.CreateState("local-mock")
		toolHw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true})
		reg := tools.CreateDefaultRegistry()
		reg.Register(tools.CreateCharacterInfoTool(toolState))
		toolEngine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), reg, toolHw, toolState)
		CreateAdmin(toolEcho, toolEngine, toolState, toolHw).SetToolRegistry(reg)

		// List built-ins.
		listReq := httptest.NewRequest(http.MethodGet, "/admin/tools", nil)
		listRec := httptest.NewRecorder()
		toolEcho.ServeHTTP(listRec, listReq)
		require.Equal(t, http.StatusOK, listRec.Code)
		assert.Contains(t, listRec.Body.String(), `"current_time"`)
		assert.Contains(t, listRec.Body.String(), `"disk_usage"`)
		assert.Contains(t, listRec.Body.String(), `"character_info"`)

		// Test-execute built-in character_info tool with optional parameter.
		charTestReq := httptest.NewRequest(http.MethodPost, "/admin/tools/character_info/test", bytes.NewBufferString(`{"arguments":{"character":"tars"}}`))
		charTestReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		charTestRec := httptest.NewRecorder()
		toolEcho.ServeHTTP(charTestRec, charTestReq)
		require.Equal(t, http.StatusOK, charTestRec.Code)
		assert.Contains(t, charTestRec.Body.String(), `"success":true`)
		assert.Contains(t, charTestRec.Body.String(), `TARS`)

		// Toggle built-in disabled.
		toggleReq := httptest.NewRequest(http.MethodPost, "/admin/tools/host_info/toggle", bytes.NewBufferString(`{"is_enabled":false}`))
		toggleReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		toggleRec := httptest.NewRecorder()
		toolEcho.ServeHTTP(toggleRec, toggleReq)
		require.Equal(t, http.StatusOK, toggleRec.Code)
		assert.Contains(t, toggleRec.Body.String(), `"is_enabled":false`)

		// Create custom command tool.
		createReq := httptest.NewRequest(http.MethodPost, "/admin/tools", bytes.NewBufferString(`{
			"name": "say_hi",
			"display_name": "Say Hi",
			"description": "Returns a friendly greeting.",
			"kind": "command",
			"is_enabled": true,
			"command_template": "printf 'hi %s' {{who}}",
			"parameters": [{"name":"who","type":"string","required":true,"default_value":"friend"}]
		}`))
		createReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		createRec := httptest.NewRecorder()
		toolEcho.ServeHTTP(createRec, createReq)
		require.Equal(t, http.StatusCreated, createRec.Code)
		assert.Contains(t, createRec.Body.String(), `"say_hi"`)

		// Test-execute custom tool.
		testReq := httptest.NewRequest(http.MethodPost, "/admin/tools/say_hi/test", bytes.NewBufferString(`{"arguments":{"who":"Rocky"}}`))
		testReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		testRec := httptest.NewRecorder()
		toolEcho.ServeHTTP(testRec, testReq)
		require.Equal(t, http.StatusOK, testRec.Code)
		assert.Contains(t, testRec.Body.String(), `"output":"hi Rocky"`)

		// Built-in delete is blocked; custom delete succeeds.
		delBuiltinReq := httptest.NewRequest(http.MethodDelete, "/admin/tools/current_time", nil)
		delBuiltinRec := httptest.NewRecorder()
		toolEcho.ServeHTTP(delBuiltinRec, delBuiltinReq)
		assert.Equal(t, http.StatusBadRequest, delBuiltinRec.Code)

		delCustomReq := httptest.NewRequest(http.MethodDelete, "/admin/tools/say_hi", nil)
		delCustomRec := httptest.NewRecorder()
		toolEcho.ServeHTTP(delCustomRec, delCustomReq)
		assert.Equal(t, http.StatusOK, delCustomRec.Code)
	})

	t.Run("lists, toggles, creates, tests, and deletes commands via /admin/commands", func(t *testing.T) {
		cmdEcho := echo.New()
		cmdState := runtime.CreateState("local-mock")
		cmdHw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true})
		cmdReg := commands.CreateDefaultRegistry()
		cmdEngine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), tools.CreateDefaultRegistry(), cmdHw, cmdState)
		cmdEngine.SetCommandRegistry(cmdReg)
		CreateAdmin(cmdEcho, cmdEngine, cmdState, cmdHw).SetCommandRegistry(cmdReg)

		listReq := httptest.NewRequest(http.MethodGet, "/admin/commands", nil)
		listRec := httptest.NewRecorder()
		cmdEcho.ServeHTTP(listRec, listReq)
		require.Equal(t, http.StatusOK, listRec.Code)
		assert.Contains(t, listRec.Body.String(), `"stop_conversation"`)
		assert.Contains(t, listRec.Body.String(), `"play_demo"`)

		createReq := httptest.NewRequest(http.MethodPost, "/admin/commands", bytes.NewBufferString(`{
			"name": "goodnight_mode",
			"display_name": "Goodnight Mode",
			"description": "Puts face into sleepy mode and says goodnight.",
			"action_type": "speak",
			"is_enabled": true,
			"reply_template": "You sleep, I watch!",
			"target_expression": "sleepy",
			"phrases": [{"phrase": "goodnight", "match_mode": "exact"}]
		}`))
		createReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		createRec := httptest.NewRecorder()
		cmdEcho.ServeHTTP(createRec, createReq)
		require.Equal(t, http.StatusCreated, createRec.Code)

		matchReq := httptest.NewRequest(http.MethodPost, "/admin/commands/test-match", bytes.NewBufferString(`{"input":"Hey goodnight!"}`))
		matchReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		matchRec := httptest.NewRecorder()
		cmdEcho.ServeHTTP(matchRec, matchReq)
		require.Equal(t, http.StatusOK, matchRec.Code)
		assert.Contains(t, matchRec.Body.String(), `"matched":true`)
		assert.Contains(t, matchRec.Body.String(), `"goodnight_mode"`)

		delBuiltinReq := httptest.NewRequest(http.MethodDelete, "/admin/commands/stop_conversation", nil)
		delBuiltinRec := httptest.NewRecorder()
		cmdEcho.ServeHTTP(delBuiltinRec, delBuiltinReq)
		assert.Equal(t, http.StatusBadRequest, delBuiltinRec.Code)

		delCustomReq := httptest.NewRequest(http.MethodDelete, "/admin/commands/goodnight_mode", nil)
		delCustomRec := httptest.NewRecorder()
		cmdEcho.ServeHTTP(delCustomRec, delCustomReq)
		assert.Equal(t, http.StatusOK, delCustomRec.Code)
	})
}
