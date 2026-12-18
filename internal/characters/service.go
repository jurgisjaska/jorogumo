package characters

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jurgisjaska/jorogumo/internal/database/character"
	"github.com/jurgisjaska/jorogumo/internal/database/prompt"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tts"
)

type (
	persistedVoiceConfig struct {
		Enabled           *bool                  `json:"enabled,omitempty"`
		Engine            string                 `json:"engine,omitempty"`
		TTSVoice          string                 `json:"tts_voice,omitempty"`
		RefAudio          string                 `json:"ref_audio,omitempty"`
		RefText           string                 `json:"ref_text,omitempty"`
		Rate              float64                `json:"rate,omitempty"`
		Pitch             float64                `json:"pitch,omitempty"`
		Lang              string                 `json:"lang,omitempty"`
		Voice             string                 `json:"voice,omitempty"`
		FX                *runtime.VoiceFXConfig `json:"fx,omitempty"`
		Emotion           *runtime.EmotionConfig `json:"emotion,omitempty"`
		DefaultExpression string                 `json:"default_expression,omitempty"`
	}

	// ActivateOptions controls optional side effects when activating a character.
	ActivateOptions struct {
		Greet          bool
		TargetDeviceID string
	}

	// Service coordinates the live character library in runtime.State with optional MariaDB persistence.
	Service struct {
		state           *runtime.State
		characters      character.CharacterRepository
		prompts         prompt.PromptRepository
		hardware        hardware.Controller
		ttsService      *tts.Service
		emotionDetector emotion.Detector
	}
)

// CreateService constructs a character library Service.
// Passing nil repositories runs the library purely in memory with runtime.State.
func CreateService(
	state *runtime.State,
	charRepo character.CharacterRepository,
	promptRepo prompt.PromptRepository,
	controller hardware.Controller,
) *Service {
	return &Service{
		state:      state,
		characters: charRepo,
		prompts:    promptRepo,
		hardware:   controller,
	}
}

// SetTTSService attaches a Brain neural TTS service used when speaking character switch greetings.
func (s *Service) SetTTSService(service *tts.Service) *Service {
	s.ttsService = service
	return s
}

// SetEmotionDetector attaches an emotion detector used when speaking character switch greetings.
func (s *Service) SetEmotionDetector(detector emotion.Detector) *Service {
	s.emotionDetector = detector
	return s
}

// Bootstrap loads characters from MariaDB when connected, or seeds the database with the starter roster if empty.
func (s *Service) Bootstrap() error {
	if s.characters == nil {
		return nil
	}

	rows, err := s.characters.FindAll()
	if err != nil {
		return err
	}

	if len(rows) == 0 {
		starters := s.state.Characters()
		for _, starter := range starters {
			if err := s.persistNew(starter); err != nil {
				slog.Warn("failed seeding starter character into database", "slug", starter.Slug, "error", err)
			}
		}
		return nil
	}

	loaded := make([]runtime.CharacterConfig, 0, len(rows))
	for _, row := range rows {
		var promptRows prompt.Prompts
		if s.prompts != nil {
			if pRows, pErr := s.prompts.FindManyByCharacterID(row.ID); pErr == nil {
				promptRows = pRows
			}
		}
		loaded = append(loaded, entityToConfig(row, promptRows))
	}

	s.state.LoadCharacters(loaded)
	return nil
}

// List returns all characters in the library.
func (s *Service) List() []runtime.CharacterConfig {
	return s.state.Characters()
}

// Get retrieves a character by ID or slug.
func (s *Service) Get(idOrSlug string) (runtime.CharacterConfig, bool) {
	return s.state.FindCharacter(idOrSlug)
}

// Create adds a new character to the library and persists it to MariaDB if available.
func (s *Service) Create(ctx context.Context, input runtime.CharacterConfig) (runtime.CharacterConfig, error) {
	created, err := s.state.CreateCharacter(input)
	if err != nil {
		return runtime.CharacterConfig{}, err
	}

	if s.characters != nil {
		if err := s.persistNew(created); err != nil {
			slog.Warn("failed persisting created character to database", "id", created.ID, "error", err)
		} else if created.IsActive {
			if parsedID, parseErr := uuid.Parse(created.ID); parseErr == nil {
				if err := s.characters.SetActive(parsedID); err != nil {
					slog.Warn("failed activating newly created character in database", "id", created.ID, "error", err)
				}
			}
		}
	}

	if created.IsActive && s.hardware != nil {
		_ = s.hardware.SetExpression(ctx, created.Expression)
	}

	return created, nil
}

// Update modifies a character in the library and persists changes to MariaDB if available.
func (s *Service) Update(idOrSlug string, update runtime.CharacterConfig) (runtime.CharacterConfig, error) {
	updated, err := s.state.UpdateLibraryCharacter(idOrSlug, update)
	if err != nil {
		return runtime.CharacterConfig{}, err
	}

	if s.characters != nil {
		if err := s.persistUpdate(updated); err != nil {
			slog.Warn("failed persisting updated character to database", "id", updated.ID, "error", err)
		}
	}

	return updated, nil
}

// UpdateActive hot-reloads the currently active character and persists changes to MariaDB if available.
func (s *Service) UpdateActive(update runtime.CharacterConfig) runtime.CharacterConfig {
	updated := s.state.UpdateCharacter(update)
	if s.characters != nil {
		if err := s.persistUpdate(updated); err != nil {
			slog.Warn("failed persisting active character update to database", "id", updated.ID, "error", err)
		}
	}
	return updated
}

// Activate switches the active character live, updates hardware expression, and optionally speaks its greeting.
func (s *Service) Activate(ctx context.Context, idOrSlug string, opts ActivateOptions) (runtime.CharacterConfig, error) {
	active, err := s.state.ActivateCharacter(idOrSlug)
	if err != nil {
		return runtime.CharacterConfig{}, err
	}

	if s.characters != nil {
		if parsedID, parseErr := uuid.Parse(active.ID); parseErr == nil {
			if err := s.characters.SetActive(parsedID); err != nil {
				slog.Warn("failed persisting active character switch to database", "id", active.ID, "error", err)
			}
		}
	}

	if s.hardware != nil {
		_ = s.hardware.SetExpression(ctx, active.Expression)
	}

	if opts.Greet {
		greeting := strings.TrimSpace(active.Prompts["greeting"])
		if greeting != "" {
			var segments []runtime.SpeechSegment
			greetExpr := active.Expression
			if active.Emotion != nil && active.Emotion.Enabled {
				profile := emotion.Profile{
					Enabled:           active.Emotion.Enabled,
					Expressiveness:    active.Emotion.Expressiveness,
					DefaultExpression: active.DefaultExpression,
					NeutralToDefault:  active.Emotion.NeutralToDefault,
					Remap:             active.Emotion.Remap,
				}
				detected, finalRes := emotion.DetectSegmentsWithProfile(ctx, s.emotionDetector, greeting, profile)
				if len(detected) > 0 {
					segments = make([]runtime.SpeechSegment, 0, len(detected))
					for _, seg := range detected {
						segments = append(segments, runtime.SpeechSegment{
							Text:       seg.Text,
							Expression: seg.Result.Expression,
						})
					}
					if finalRes.Expression != "" {
						greetExpr = hardware.NormalizeExpression(finalRes.Expression)
					}
				}
			}
			if s.hardware != nil {
				_ = s.hardware.Speak(ctx, greeting)
			}
			utterance := runtime.SpeechUtterance{
				Text:           greeting,
				Expression:     greetExpr,
				Segments:       segments,
				Voice:          active.Voice,
				Source:         "character-switch",
				DeviceID:       "admin-dashboard",
				TargetDeviceID: opts.TargetDeviceID,
				Interrupt:      true,
			}
			tts.AttachUtteranceAudio(ctx, s.ttsService, &utterance, active.Voice, active.Emotion, "/admin/tts/audio")
			s.state.EnqueueSpeech(utterance)
		}
	}

	return active, nil
}

// Duplicate clones an existing character into a new library entry and persists it if available.
func (s *Service) Duplicate(idOrSlug string) (runtime.CharacterConfig, error) {
	dup, err := s.state.DuplicateCharacter(idOrSlug)
	if err != nil {
		return runtime.CharacterConfig{}, err
	}

	if s.characters != nil {
		if err := s.persistNew(dup); err != nil {
			slog.Warn("failed persisting duplicated character to database", "id", dup.ID, "error", err)
		}
	}

	return dup, nil
}

// Delete removes a character from the library and soft-deletes it in MariaDB if available.
func (s *Service) Delete(ctx context.Context, idOrSlug string) (runtime.CharacterConfig, error) {
	existing, ok := s.state.FindCharacter(idOrSlug)
	if !ok {
		return runtime.CharacterConfig{}, runtime.ErrCharacterNotFound
	}

	nextActive, err := s.state.DeleteCharacter(existing.ID)
	if err != nil {
		return runtime.CharacterConfig{}, err
	}

	if s.characters != nil {
		if parsedID, parseErr := uuid.Parse(existing.ID); parseErr == nil {
			if err := s.characters.Delete(parsedID); err != nil {
				slog.Warn("failed soft-deleting character in database", "id", existing.ID, "error", err)
			}
		}
		if existing.IsActive {
			if activeID, parseErr := uuid.Parse(nextActive.ID); parseErr == nil {
				if err := s.characters.SetActive(activeID); err != nil {
					slog.Warn("failed activating fallback character in database", "id", nextActive.ID, "error", err)
				}
			}
		}
	}

	if existing.IsActive && s.hardware != nil {
		_ = s.hardware.SetExpression(ctx, nextActive.Expression)
	}

	return nextActive, nil
}

func (s *Service) persistNew(cfg runtime.CharacterConfig) error {
	entity := configToEntity(cfg)
	if err := s.characters.Create(&entity); err != nil {
		return err
	}
	return s.persistPrompts(entity.ID, cfg.Prompts)
}

func (s *Service) persistUpdate(cfg runtime.CharacterConfig) error {
	entity := configToEntity(cfg)
	if err := s.characters.Update(&entity); err != nil {
		return err
	}
	return s.persistPrompts(entity.ID, cfg.Prompts)
}

func (s *Service) persistPrompts(characterID uuid.UUID, prompts map[string]string) error {
	if s.prompts == nil || len(prompts) == 0 {
		return nil
	}
	for k, v := range prompts {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		if err := s.prompts.UpsertByKey(characterID, key, promptDisplayName(key), v); err != nil {
			return err
		}
	}
	return nil
}

func promptDisplayName(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "greeting":
		return "Startup Greeting"
	case "tool_style":
		return "Tool Usage Style"
	default:
		return key
	}
}

func configToEntity(cfg runtime.CharacterConfig) character.Character {
	parsedID, err := uuid.Parse(cfg.ID)
	if err != nil {
		parsedID = uuid.New()
	}

	vc := persistedVoiceConfig{
		DefaultExpression: cfg.DefaultExpression,
		Emotion:           cfg.Emotion,
	}
	if cfg.Voice != nil {
		enabled := cfg.Voice.Enabled
		vc.Enabled = &enabled
		vc.Engine = cfg.Voice.Engine
		vc.TTSVoice = cfg.Voice.TTSVoice
		vc.RefAudio = cfg.Voice.RefAudio
		vc.RefText = cfg.Voice.RefText
		vc.Rate = cfg.Voice.Rate
		vc.Pitch = cfg.Voice.Pitch
		vc.Lang = cfg.Voice.Lang
		vc.Voice = cfg.Voice.Voice
		vc.FX = cfg.Voice.FX
	}
	rawVoice, _ := json.Marshal(vc)

	provider := strings.TrimSpace(cfg.ModelProvider)
	if provider == "" {
		provider = "mock"
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = "local-mock"
	}

	now := time.Now().UTC()
	return character.Character{
		ID:                 parsedID,
		Name:               cfg.Name,
		Slug:               cfg.Slug,
		PersonaDescription: cfg.Persona,
		SystemPrompt:       cfg.SystemPrompt,
		VoiceConfig:        string(rawVoice),
		ModelProvider:      provider,
		ModelName:          model,
		Temperature:        cfg.Temperature,
		IsActive:           cfg.IsActive,
		CreatedAt:          now,
	}
}

func entityToConfig(row character.Character, promptRows prompt.Prompts) runtime.CharacterConfig {
	voice := &runtime.VoiceConfig{
		Enabled: true,
		Engine:  runtime.VoiceEngineDevice,
		Rate:    1.0,
		Pitch:   1.0,
		Lang:    "en-US",
	}
	defaultExpr := hardware.ExpressionIdle
	var emotionCfg *runtime.EmotionConfig

	if strings.TrimSpace(row.VoiceConfig) != "" {
		var parsed persistedVoiceConfig
		if err := json.Unmarshal([]byte(row.VoiceConfig), &parsed); err == nil {
			if parsed.Enabled != nil {
				voice.Enabled = *parsed.Enabled
			}
			if strings.TrimSpace(parsed.Engine) != "" {
				voice.Engine = strings.TrimSpace(parsed.Engine)
			}
			voice.TTSVoice = strings.TrimSpace(parsed.TTSVoice)
			voice.RefAudio = strings.TrimSpace(parsed.RefAudio)
			voice.RefText = strings.TrimSpace(parsed.RefText)
			if parsed.Rate > 0 {
				voice.Rate = parsed.Rate
			}
			if parsed.Pitch > 0 {
				voice.Pitch = parsed.Pitch
			}
			if strings.TrimSpace(parsed.Lang) != "" {
				voice.Lang = parsed.Lang
			}
			voice.Voice = strings.TrimSpace(parsed.Voice)
			if parsed.FX != nil {
				fxCopy := *parsed.FX
				voice.FX = &fxCopy
			}
			if parsed.Emotion != nil {
				emCopy := *parsed.Emotion
				if len(parsed.Emotion.Remap) > 0 {
					emCopy.Remap = make(map[string]string, len(parsed.Emotion.Remap))
					for k, v := range parsed.Emotion.Remap {
						emCopy.Remap[k] = v
					}
				}
				emotionCfg = &emCopy
			}
			if strings.TrimSpace(parsed.DefaultExpression) != "" {
				defaultExpr = hardware.NormalizeExpression(parsed.DefaultExpression)
			}
		}
	}

	promptsMap := make(map[string]string, len(promptRows))
	for _, p := range promptRows {
		if p.IsActive {
			promptsMap[p.Key] = p.Content
		}
	}

	updatedAt := row.CreatedAt
	if row.UpdatedAt != nil {
		updatedAt = *row.UpdatedAt
	}

	return runtime.CharacterConfig{
		ID:                row.ID.String(),
		Slug:              row.Slug,
		Name:              row.Name,
		Persona:           row.PersonaDescription,
		SystemPrompt:      row.SystemPrompt,
		ModelProvider:     row.ModelProvider,
		Model:             row.ModelName,
		Temperature:       row.Temperature,
		DefaultExpression: defaultExpr,
		Expression:        defaultExpr,
		Voice:             voice,
		Emotion:           emotionCfg,
		Prompts:           promptsMap,
		IsActive:          row.IsActive,
		UpdatedAt:         updatedAt,
	}
}
