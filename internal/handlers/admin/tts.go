package admin

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tts"
	"github.com/labstack/echo/v5"
)

type ttsPreviewPayload struct {
	Text              string                 `json:"text"`
	Expression        string                 `json:"expression,omitempty"`
	DefaultExpression string                 `json:"default_expression,omitempty"`
	Voice             *runtime.VoiceConfig   `json:"voice,omitempty"`
	Emotion           *runtime.EmotionConfig `json:"emotion,omitempty"`
}

func (h *Admin) ttsStatus(c *echo.Context) error {
	if h.ttsService == nil {
		return c.JSON(http.StatusOK, api.Success(tts.Status{
			Enabled:      false,
			Available:    false,
			Provider:     tts.ProviderMLXAudio,
			VoiceSamples: []tts.VoiceSampleInfo{},
			FXPresets:    tts.SupportedFXPresets(),
		}, api.CreateRequest(c)))
	}
	return c.JSON(http.StatusOK, api.Success(h.ttsService.Status(c.Request().Context()), api.CreateRequest(c)))
}

func (h *Admin) ttsAudio(c *echo.Context) error {
	if h.ttsService == nil {
		return c.JSON(http.StatusNotFound, api.Error("audio clip not found"))
	}
	clip, ok := h.ttsService.GetClipWait(c.Request().Context(), strings.TrimSpace(c.Param("id")))
	if !ok {
		return c.JSON(http.StatusNotFound, api.Error("audio clip not found"))
	}
	c.Response().Header().Set("Cache-Control", "public, max-age=300")
	return c.Blob(http.StatusOK, clip.ContentType, clip.Data)
}

func (h *Admin) ttsPreview(c *echo.Context) error {
	if h.ttsService == nil || !h.ttsService.Enabled() {
		return c.JSON(http.StatusServiceUnavailable, api.Error("neural TTS service is disabled"))
	}

	var payload ttsPreviewPayload
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid preview payload"))
	}
	text := strings.TrimSpace(payload.Text)
	if text == "" {
		return c.JSON(http.StatusBadRequest, api.Error("text is required"))
	}

	activeChar := h.state.Character()
	voiceCfg := payload.Voice
	if voiceCfg == nil {
		voiceCfg = activeChar.Voice
	}
	emotionCfg := payload.Emotion
	if emotionCfg == nil {
		emotionCfg = activeChar.Emotion
	}

	expr := strings.TrimSpace(payload.Expression)
	if expr == "" && h.engine != nil {
		previewChar := activeChar
		if payload.DefaultExpression != "" {
			previewChar.DefaultExpression = payload.DefaultExpression
		}
		if emotionCfg != nil {
			previewChar.Emotion = emotionCfg
		}
		_, res := h.engine.DetectSpeechSegmentsForCharacter(c.Request().Context(), text, previewChar)
		expr = res.Expression
	}

	provider := ""
	voiceID := ""
	refAudio := ""
	refText := ""
	speed := 1.0
	var fx tts.FXProfile
	if voiceCfg != nil {
		provider = tts.ProviderForVoiceEngine(voiceCfg.Engine)
		voiceID = voiceCfg.TTSVoice
		refAudio = voiceCfg.RefAudio
		refText = voiceCfg.RefText
		if voiceCfg.Rate > 0 {
			speed = voiceCfg.Rate
		}
		fx = tts.ToFXProfile(voiceCfg.FX)
	}
	if emotionCfg != nil && emotionCfg.ModulateVoice && expr != "" {
		speed, fx = tts.ModulateForEmotion(speed, fx, expr, emotionCfg.Expressiveness)
	}

	audioBytes, contentType, err := h.ttsService.Synthesize(c.Request().Context(), tts.SynthesizeRequest{
		Provider:   provider,
		Text:       text,
		Voice:      voiceID,
		RefAudio:   refAudio,
		RefText:    refText,
		Speed:      speed,
		Expression: expr,
		FX:         fx,
	})
	if err != nil {
		return c.JSON(http.StatusBadGateway, api.Error(err.Error()))
	}

	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, contentType, audioBytes)
}

func (h *Admin) ttsListSamples(c *echo.Context) error {
	if h.ttsService == nil {
		return c.JSON(http.StatusOK, api.Success([]tts.VoiceSampleInfo{}, api.CreateRequest(c)))
	}
	return c.JSON(http.StatusOK, api.Success(h.ttsService.ListVoiceSamples(), api.CreateRequest(c)))
}

func (h *Admin) ttsUploadSample(c *echo.Context) error {
	if h.ttsService == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("TTS service is not configured"))
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("audio file upload is required (form field: file)"))
	}

	src, err := fileHeader.Open()
	if err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("unable to read uploaded audio file"))
	}
	defer func() { _ = src.Close() }()

	customName := strings.TrimSpace(c.FormValue("name"))
	targetName := fileHeader.Filename
	if customName != "" {
		targetName = customName
	}

	saved, err := h.ttsService.SaveVoiceSample(targetName, src)
	if err != nil {
		switch {
		case errors.Is(err, tts.ErrInvalidVoiceSampleName):
			return c.JSON(http.StatusBadRequest, api.Error(err.Error()))
		case errors.Is(err, tts.ErrVoiceSampleTooLarge):
			return c.JSON(http.StatusRequestEntityTooLarge, api.Error(err.Error()))
		default:
			return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
		}
	}

	return c.JSON(http.StatusCreated, api.Success(saved, api.CreateRequest(c)))
}

func (h *Admin) ttsServeSample(c *echo.Context) error {
	if h.ttsService == nil {
		return c.JSON(http.StatusNotFound, api.Error("voice sample not found"))
	}
	name := strings.TrimSpace(c.Param("name"))
	absPath, err := h.ttsService.ResolveVoiceSamplePath(name)
	if err != nil {
		return c.JSON(http.StatusNotFound, api.Error("voice sample not found"))
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return c.JSON(http.StatusNotFound, api.Error("voice sample not found"))
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, tts.VoiceSampleContentType(name), data)
}

func (h *Admin) ttsDeleteSample(c *echo.Context) error {
	if h.ttsService == nil {
		return c.JSON(http.StatusNotFound, api.Error("voice sample not found"))
	}
	name := strings.TrimSpace(c.Param("name"))
	if err := h.ttsService.DeleteVoiceSample(name); err != nil {
		if errors.Is(err, tts.ErrVoiceSampleNotFound) || errors.Is(err, tts.ErrInvalidVoiceSampleName) {
			return c.JSON(http.StatusNotFound, api.Error("voice sample not found"))
		}
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(map[string]string{"deleted": name}, api.CreateRequest(c)))
}

func (h *Admin) sttTranscribe(c *echo.Context) error {
	if h.ttsService == nil || !h.ttsService.Enabled() {
		return c.JSON(http.StatusServiceUnavailable, api.Error("local STT service is disabled"))
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("audio file upload is required (form field: file)"))
	}

	src, err := fileHeader.Open()
	if err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("unable to read uploaded audio file"))
	}
	defer func() { _ = src.Close() }()

	audioBytes, err := io.ReadAll(io.LimitReader(src, 15*1024*1024))
	if err != nil || len(audioBytes) == 0 {
		return c.JSON(http.StatusBadRequest, api.Error("uploaded audio file is empty"))
	}

	lang := strings.TrimSpace(c.FormValue("lang"))
	if lang == "" {
		lang = strings.TrimSpace(c.FormValue("language"))
	}

	prompt := strings.TrimSpace(c.FormValue("prompt"))
	if prompt == "" {
		names := make([]string, 0, 8)
		for _, ch := range h.state.Characters() {
			if n := strings.TrimSpace(ch.Name); n != "" {
				names = append(names, n)
			}
		}
		names = append(names, "Jorogumo", "change to", "switch to", "talk demo")
		prompt = strings.Join(names, ", ") + "."
	}

	result, err := h.ttsService.Transcribe(c.Request().Context(), tts.TranscribeRequest{
		Audio:    audioBytes,
		Filename: fileHeader.Filename,
		Language: lang,
		Prompt:   prompt,
	})
	if err != nil {
		return c.JSON(http.StatusBadGateway, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(result, api.CreateRequest(c)))
}
