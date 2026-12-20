package characters

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/database/character"
	"github.com/jurgisjaska/jorogumo/internal/database/prompt"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tts"
)

type (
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
			if _, err := s.persistNew(starter, true); err != nil {
				slog.Warn("failed seeding starter character into database", "slug", starter.Slug, "error", err)
			}
		}
		return nil
	}

	starterDemos := make(map[string]string)
	for _, starter := range s.state.Characters() {
		if demo := strings.TrimSpace(starter.Prompts["demo"]); demo != "" {
			starterDemos[starter.ID] = demo
			starterDemos[strings.ToLower(starter.Slug)] = demo
		}
	}

	loaded := make([]runtime.CharacterConfig, 0, len(rows))
	for _, row := range rows {
		var promptRows prompt.Prompts
		if s.prompts != nil {
			if pRows, pErr := s.prompts.FindManyByCharacterID(row.ID); pErr == nil {
				promptRows = pRows
			}
		}
		cfg := entityToConfig(row, promptRows)
		if _, hasDemo := cfg.Prompts["demo"]; !hasDemo {
			if starterDemo := starterDemos[cfg.ID]; starterDemo != "" {
				cfg.Prompts["demo"] = starterDemo
				if s.prompts != nil {
					if upsertErr := s.prompts.UpsertByKey(row.ID, "demo", promptDisplayName("demo"), starterDemo); upsertErr != nil {
						slog.Warn("failed seeding starter demo prompt into database", "slug", cfg.Slug, "error", upsertErr)
					}
				}
			} else if starterDemo := starterDemos[strings.ToLower(cfg.Slug)]; starterDemo != "" {
				cfg.Prompts["demo"] = starterDemo
				if s.prompts != nil {
					if upsertErr := s.prompts.UpsertByKey(row.ID, "demo", promptDisplayName("demo"), starterDemo); upsertErr != nil {
						slog.Warn("failed seeding starter demo prompt into database", "slug", cfg.Slug, "error", upsertErr)
					}
				}
			}
		}
		loaded = append(loaded, cfg)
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
		if persistedID, err := s.persistNew(created, false); err != nil {
			slog.Warn("failed persisting created character to database", "id", created.ID, "error", err)
		} else {
			if persistedID > 0 {
				newID := strconv.FormatUint(persistedID, 10)
				if newID != created.ID {
					s.state.SetCharacterID(created.ID, newID)
					created.ID = newID
				}
			}
			if created.IsActive && persistedID > 0 {
				if err := s.characters.SetActive(persistedID); err != nil {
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
			slog.Error("failed persisting updated character to database", "id", updated.ID, "error", err)
			return runtime.CharacterConfig{}, err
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
		if parsedID, parseErr := strconv.ParseUint(strings.TrimSpace(active.ID), 10, 64); parseErr == nil && parsedID > 0 {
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
		if persistedID, err := s.persistNew(dup, false); err != nil {
			slog.Warn("failed persisting duplicated character to database", "id", dup.ID, "error", err)
		} else if persistedID > 0 {
			newID := strconv.FormatUint(persistedID, 10)
			if newID != dup.ID {
				s.state.SetCharacterID(dup.ID, newID)
				dup.ID = newID
			}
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
		if parsedID, parseErr := strconv.ParseUint(strings.TrimSpace(existing.ID), 10, 64); parseErr == nil && parsedID > 0 {
			if err := s.characters.Delete(parsedID); err != nil {
				slog.Warn("failed soft-deleting character in database", "id", existing.ID, "error", err)
			}
		}
		if existing.IsActive {
			if activeID, parseErr := strconv.ParseUint(strings.TrimSpace(nextActive.ID), 10, 64); parseErr == nil && activeID > 0 {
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

func (s *Service) persistNew(cfg runtime.CharacterConfig, keepID bool) (uint64, error) {
	entity := configToEntity(cfg)
	if !keepID {
		entity.ID = 0
	}
	if err := s.characters.Create(&entity); err != nil {
		return 0, err
	}
	return entity.ID, s.persistPrompts(entity.ID, cfg.Prompts)
}

func (s *Service) persistUpdate(cfg runtime.CharacterConfig) error {
	entity := configToEntity(cfg)
	if err := s.characters.Update(&entity); err != nil {
		return err
	}
	return s.persistPrompts(entity.ID, cfg.Prompts)
}

func (s *Service) persistPrompts(characterID uint64, prompts map[string]string) error {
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
	case "demo":
		return "Demo Script"
	case "tool_style":
		return "Tool Usage Style"
	default:
		return key
	}
}

func configToEntity(cfg runtime.CharacterConfig) character.Character {
	parsedID, _ := strconv.ParseUint(strings.TrimSpace(cfg.ID), 10, 64)

	now := time.Now().UTC()

	provider := strings.TrimSpace(cfg.ModelProvider)
	if provider == "" {
		provider = "default"
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = "local-mock"
	}
	defaultExpr := strings.TrimSpace(cfg.DefaultExpression)
	if defaultExpr == "" {
		defaultExpr = hardware.ExpressionIdle
	} else {
		defaultExpr = hardware.NormalizeExpression(defaultExpr)
	}

	voiceEntity := &character.Voice{
		CharacterID:  parsedID,
		Enabled:      true,
		Engine:       runtime.VoiceEngineDevice,
		Rate:         1.0,
		Pitch:        1.0,
		Lang:         "en-US",
		FXPreset:     tts.FXPresetNone,
		FXPitchShift: 1.0,
		CreatedAt:    now,
	}
	if cfg.Voice != nil {
		voiceEntity.Enabled = cfg.Voice.Enabled
		if engine := strings.TrimSpace(cfg.Voice.Engine); engine != "" {
			voiceEntity.Engine = engine
		}
		voiceEntity.TTSVoice = strings.TrimSpace(cfg.Voice.TTSVoice)
		voiceEntity.RefAudio = strings.TrimSpace(cfg.Voice.RefAudio)
		voiceEntity.RefText = strings.TrimSpace(cfg.Voice.RefText)
		if cfg.Voice.Rate > 0 {
			voiceEntity.Rate = cfg.Voice.Rate
		}
		if cfg.Voice.Pitch > 0 {
			voiceEntity.Pitch = cfg.Voice.Pitch
		}
		if lang := strings.TrimSpace(cfg.Voice.Lang); lang != "" {
			voiceEntity.Lang = lang
		}
		voiceEntity.DeviceVoice = strings.TrimSpace(cfg.Voice.Voice)
		if cfg.Voice.FX != nil {
			preset := strings.TrimSpace(cfg.Voice.FX.Preset)
			if preset == "" {
				preset = tts.FXPresetNone
			}
			voiceEntity.FXPreset = preset
			voiceEntity.FXMusicalChords = cfg.Voice.FX.MusicalChords
			voiceEntity.FXChordVolume = cfg.Voice.FX.ChordVolume
			voiceEntity.FXMetallic = cfg.Voice.FX.Metallic
			voiceEntity.FXRadioFilter = cfg.Voice.FX.RadioFilter
			voiceEntity.FXReverb = cfg.Voice.FX.Reverb
			if cfg.Voice.FX.PitchShift > 0 {
				voiceEntity.FXPitchShift = cfg.Voice.FX.PitchShift
			}
		}
	}

	var emotionEntity *character.Emotion
	var remaps []character.EmotionRemap
	if cfg.Emotion != nil {
		emotionEntity = &character.Emotion{
			CharacterID:      parsedID,
			Enabled:          cfg.Emotion.Enabled,
			Expressiveness:   cfg.Emotion.Expressiveness,
			NeutralToDefault: cfg.Emotion.NeutralToDefault,
			ModulateVoice:    cfg.Emotion.ModulateVoice,
			CreatedAt:        now,
		}
		if len(cfg.Emotion.Remap) > 0 {
			keys := make([]string, 0, len(cfg.Emotion.Remap))
			for k := range cfg.Emotion.Remap {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			remaps = make([]character.EmotionRemap, 0, len(keys))
			for _, src := range keys {
				dst := strings.TrimSpace(cfg.Emotion.Remap[src])
				if strings.TrimSpace(src) == "" || dst == "" {
					continue
				}
				remaps = append(remaps, character.EmotionRemap{
					CharacterID:      parsedID,
					SourceExpression: strings.TrimSpace(src),
					TargetExpression: dst,
					CreatedAt:        now,
				})
			}
		}
	}

	return character.Character{
		ID:                 parsedID,
		Name:               cfg.Name,
		Slug:               cfg.Slug,
		PersonaDescription: cfg.Persona,
		SystemPrompt:       cfg.SystemPrompt,
		ModelProvider:      provider,
		ModelName:          model,
		Temperature:        cfg.Temperature,
		DefaultExpression:  defaultExpr,
		IsActive:           cfg.IsActive,
		CreatedAt:          now,
		Voice:              voiceEntity,
		Emotion:            emotionEntity,
		EmotionRemaps:      remaps,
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
	if row.Voice != nil {
		voice.Enabled = row.Voice.Enabled
		if engine := strings.TrimSpace(row.Voice.Engine); engine != "" {
			voice.Engine = engine
		}
		voice.TTSVoice = strings.TrimSpace(row.Voice.TTSVoice)
		voice.RefAudio = strings.TrimSpace(row.Voice.RefAudio)
		voice.RefText = strings.TrimSpace(row.Voice.RefText)
		if row.Voice.Rate > 0 {
			voice.Rate = row.Voice.Rate
		}
		if row.Voice.Pitch > 0 {
			voice.Pitch = row.Voice.Pitch
		}
		if lang := strings.TrimSpace(row.Voice.Lang); lang != "" {
			voice.Lang = lang
		}
		voice.Voice = strings.TrimSpace(row.Voice.DeviceVoice)

		pitchShift := row.Voice.FXPitchShift
		if pitchShift <= 0 {
			pitchShift = 1.0
		}
		preset := strings.TrimSpace(row.Voice.FXPreset)
		if preset == "" {
			preset = tts.FXPresetNone
		}
		voice.FX = &runtime.VoiceFXConfig{
			Preset:        preset,
			MusicalChords: row.Voice.FXMusicalChords,
			ChordVolume:   row.Voice.FXChordVolume,
			Metallic:      row.Voice.FXMetallic,
			RadioFilter:   row.Voice.FXRadioFilter,
			Reverb:        row.Voice.FXReverb,
			PitchShift:    pitchShift,
		}
	}

	defaultExpr := hardware.ExpressionIdle
	if strings.TrimSpace(row.DefaultExpression) != "" {
		defaultExpr = hardware.NormalizeExpression(row.DefaultExpression)
	}

	var emotionCfg *runtime.EmotionConfig
	if row.Emotion != nil {
		emotionCfg = &runtime.EmotionConfig{
			Enabled:          row.Emotion.Enabled,
			Expressiveness:   row.Emotion.Expressiveness,
			NeutralToDefault: row.Emotion.NeutralToDefault,
			ModulateVoice:    row.Emotion.ModulateVoice,
		}
		if len(row.EmotionRemaps) > 0 {
			emotionCfg.Remap = make(map[string]string, len(row.EmotionRemaps))
			for _, rm := range row.EmotionRemaps {
				if strings.TrimSpace(rm.SourceExpression) != "" && strings.TrimSpace(rm.TargetExpression) != "" {
					emotionCfg.Remap[rm.SourceExpression] = rm.TargetExpression
				}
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
		ID:                strconv.FormatUint(row.ID, 10),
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
