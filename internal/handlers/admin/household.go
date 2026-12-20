package admin

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/household"
	"github.com/jurgisjaska/jorogumo/internal/tts"
	"github.com/labstack/echo/v5"
)

type testPronunciationPayload struct {
	TTSPhonetic string `json:"tts_phonetic,omitempty"`
	Text        string `json:"text,omitempty"`
}

func (h *Admin) getHousehold(c *echo.Context) error {
	if h.household == nil {
		return c.JSON(http.StatusOK, api.Success(household.Overview{
			Members: h.state.Household(),
		}, api.CreateRequest(c)))
	}
	return c.JSON(http.StatusOK, api.Success(h.household.Overview(), api.CreateRequest(c)))
}

func (h *Admin) createHouseholdMember(c *echo.Context) error {
	if h.household == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("household service is unavailable"))
	}
	var input household.MemberInput
	if err := c.Bind(&input); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid household member payload"))
	}
	created, err := h.household.Create(input)
	if err != nil {
		if errors.Is(err, household.ErrMemberNameRequired) {
			return c.JSON(http.StatusBadRequest, api.Error(err.Error()))
		}
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, api.Success(created, api.CreateRequest(c)))
}

func (h *Admin) updateHouseholdMember(c *echo.Context) error {
	if h.household == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("household service is unavailable"))
	}
	var input household.MemberInput
	if err := c.Bind(&input); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid household member payload"))
	}
	updated, err := h.household.Update(strings.TrimSpace(c.Param("id")), input)
	if err != nil {
		if errors.Is(err, household.ErrMemberNotFound) {
			return c.JSON(http.StatusNotFound, api.Error(err.Error()))
		}
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

func (h *Admin) deleteHouseholdMember(c *echo.Context) error {
	if h.household == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("household service is unavailable"))
	}
	id := strings.TrimSpace(c.Param("id"))
	if err := h.household.Delete(id); err != nil {
		if errors.Is(err, household.ErrMemberNotFound) {
			return c.JSON(http.StatusNotFound, api.Error(err.Error()))
		}
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(map[string]string{"deleted": id}, api.CreateRequest(c)))
}

func (h *Admin) uploadHouseholdSample(c *echo.Context) error {
	if h.household == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("household service is unavailable"))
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

	member, sample, err := h.household.EnrollSample(
		c.Request().Context(),
		strings.TrimSpace(c.Param("id")),
		fileHeader.Filename,
		audioBytes,
	)
	if err != nil {
		if errors.Is(err, household.ErrMemberNotFound) {
			return c.JSON(http.StatusNotFound, api.Error(err.Error()))
		}
		return c.JSON(http.StatusBadRequest, api.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, api.Success(map[string]any{
		"member": member,
		"sample": sample,
	}, api.CreateRequest(c)))
}

func (h *Admin) serveHouseholdSample(c *echo.Context) error {
	if h.household == nil {
		return c.JSON(http.StatusNotFound, api.Error("voice sample not found"))
	}
	path, filename, err := h.household.SamplePath(strings.TrimSpace(c.Param("id")), strings.TrimSpace(c.Param("sampleId")))
	if err != nil {
		return c.JSON(http.StatusNotFound, api.Error("voice sample not found"))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return c.JSON(http.StatusNotFound, api.Error("voice sample not found"))
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, tts.VoiceSampleContentType(filename), data)
}

func (h *Admin) deleteHouseholdSample(c *echo.Context) error {
	if h.household == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("household service is unavailable"))
	}
	member, err := h.household.DeleteSample(strings.TrimSpace(c.Param("id")), strings.TrimSpace(c.Param("sampleId")))
	if err != nil {
		if errors.Is(err, household.ErrMemberNotFound) || errors.Is(err, household.ErrSampleNotFound) {
			return c.JSON(http.StatusNotFound, api.Error(err.Error()))
		}
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(member, api.CreateRequest(c)))
}

func (h *Admin) testHouseholdPronunciation(c *echo.Context) error {
	if h.ttsService == nil || !h.ttsService.Enabled() {
		return c.JSON(http.StatusServiceUnavailable, api.Error("neural TTS service is disabled"))
	}

	var payload testPronunciationPayload
	_ = c.Bind(&payload)

	memberID := strings.TrimSpace(c.Param("id"))
	memberName := memberID
	savedPhonetic := ""
	if h.household != nil {
		if m, ok := h.household.Get(memberID); ok {
			memberName = m.Name
			savedPhonetic = m.TTSPhonetic
		}
	}

	phonetic := strings.TrimSpace(payload.TTSPhonetic)
	if phonetic == "" {
		phonetic = savedPhonetic
	}
	if phonetic == "" {
		phonetic = memberName
	}

	spokenText := strings.TrimSpace(payload.Text)
	if spokenText == "" {
		spokenText = fmt.Sprintf("Good day, %s! Welcome home, %s.", phonetic, phonetic)
	} else if memberName != "" {
		// Replace the member's real name with the unsaved phonetic candidate being previewed.
		spokenText = strings.ReplaceAll(spokenText, memberName, phonetic)
	}

	activeChar := h.state.Character()
	provider := ""
	voiceID := ""
	refAudio := ""
	refText := ""
	speed := 1.0
	var fx tts.FXProfile
	if activeChar.Voice != nil {
		provider = tts.ProviderForVoiceEngine(activeChar.Voice.Engine)
		voiceID = activeChar.Voice.TTSVoice
		refAudio = activeChar.Voice.RefAudio
		refText = activeChar.Voice.RefText
		if activeChar.Voice.Rate > 0 {
			speed = activeChar.Voice.Rate
		}
		fx = tts.ToFXProfile(activeChar.Voice.FX)
	}

	audioBytes, contentType, err := h.ttsService.Synthesize(c.Request().Context(), tts.SynthesizeRequest{
		Provider: provider,
		Text:     spokenText,
		Voice:    voiceID,
		RefAudio: refAudio,
		RefText:  refText,
		Speed:    speed,
		FX:       fx,
	})
	if err != nil {
		return c.JSON(http.StatusBadGateway, api.Error(err.Error()))
	}

	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, contentType, audioBytes)
}

func (h *Admin) identifyHouseholdSpeaker(c *echo.Context) error {
	if h.household == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("household service is unavailable"))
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

	match, err := h.household.Identify(c.Request().Context(), audioBytes, fileHeader.Filename)
	if err != nil {
		return c.JSON(http.StatusBadRequest, api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(match, api.CreateRequest(c)))
}
