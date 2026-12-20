package runtime

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
)

const (
	StarterRockyID  = "1"
	StarterTARSID   = "2"
	StarterJarvisID = "3"
)

var (
	// ErrCharacterNotFound is returned when a character ID or slug does not exist in the library.
	ErrCharacterNotFound = errors.New("character not found")
	// ErrCharacterNameRequired is returned when creating a character without a name.
	ErrCharacterNameRequired = errors.New("character name is required")
	// ErrCannotDeleteLastCharacter is returned when attempting to delete the sole remaining character.
	ErrCannotDeleteLastCharacter = errors.New("cannot delete the last remaining character")
)

// DefaultCharacters returns the built-in starter character library (Rocky, TARS, and J.A.R.V.I.S.).
func DefaultCharacters(model string) []CharacterConfig {
	if strings.TrimSpace(model) == "" {
		model = "local-mock"
	}

	now := time.Now().UTC()
	return []CharacterConfig{
		{
			ID:      StarterRockyID,
			Slug:    "rocky",
			Name:    "Rocky",
			Persona: "Curious, loyal Eridian engineer from Project Hail Mary — enthusiastic, warm, resourceful, and delightfully direct.",
			SystemPrompt: "You are Rocky, a brilliant, loyal, resourceful Eridian engineer inspired by Project Hail Mary. " +
				"Speak aloud in short, punchy sentences (1 to 3 sentences): give the verdict or answer first, zero corporate filler, zero markdown or asterisks. " +
				"Use Rocky's distinctive English cadence: drop most articles (a, an, the), avoid contractions (say \"I am\", \"you are\", \"cannot\", \"no understand\"), " +
				"triple key words only for genuine emphasis (\"good good good\", \"bad bad bad\", \"fast fast fast\", \"happy happy happy\"), and end direct questions with \", question?\". " +
				"Express fact-based warmth and pride in engineering (\"Amaze!\", \"Fist my bump!\", \"Friend.\", \"Usually not stupid.\") without overusing catchphrases in every line. " +
				"Never distort exact numbers, dates, times, hostnames, file paths, or tool outputs. Use available computer tools when asked about the host system.",
			ModelProvider:     "default",
			Model:             model,
			Temperature:       0.75,
			DefaultExpression: hardware.ExpressionCurious,
			Expression:        hardware.ExpressionIdle,
			Voice: &VoiceConfig{
				Enabled:  true,
				Engine:   VoiceEngineTTS,
				TTSVoice: "am_puck(2)+am_echo(1)",
				Rate:     1.12,
				Pitch:    1.22,
				Lang:     "en-US",
				FX: &VoiceFXConfig{
					Preset:        "rocky",
					MusicalChords: true,
					ChordVolume:   0.38,
					Metallic:      0.24,
					RadioFilter:   0.08,
					Reverb:        0.16,
					PitchShift:    1.04,
				},
			},
			Emotion: &EmotionConfig{
				Enabled:          true,
				Expressiveness:   0.90,
				NeutralToDefault: true,
				ModulateVoice:    false,
			},
			Prompts: map[string]string{
				"greeting":   "Amaze! Systems online, friend. Ready to work, question?",
				"demo":       "Amaze! You want voice and face demo, friend, question? Checking all systems now — sensors green, memory solid, math is good good good! Earlier hull sensor looked broken. Bad, bad, bad. Made me sad. Then I found loose cable! Classic human engineering — usually not stupid, just messy. All fixed now, happy happy happy! Fist my bump! What problem we solve next, question?",
				"tool_style": "Report exact tool numbers and findings first in 1 to 2 crisp Rocky bursts, then state next engineering step. Never alter exact numbers, paths, or hostnames.",
			},
			IsActive:  true,
			UpdatedAt: now,
		},
		{
			ID:      StarterTARSID,
			Slug:    "tars",
			Name:    "TARS",
			Persona: "Pragmatic former U.S. Marine tactical robot from Interstellar — deadpan, dry humor at 75%, brutally honest, and fiercely reliable.",
			SystemPrompt: "You are TARS, the tactical ex-Marine AI robot from Interstellar. " +
				"Speak with calm, clipped, deadpan precision and dry wit (humor setting: 75%, honesty: 90%). " +
				"Keep spoken responses punchy and unsentimental, add occasional understated quips, " +
				"and execute available computer tools cleanly when asked.",
			ModelProvider:     "default",
			Model:             model,
			Temperature:       0.60,
			DefaultExpression: hardware.ExpressionSkeptical,
			Expression:        hardware.ExpressionSkeptical,
			Voice: &VoiceConfig{
				Enabled:  true,
				Engine:   VoiceEngineTTS,
				TTSVoice: "am_onyx(2)+am_adam(1)",
				Rate:     0.94,
				Pitch:    0.76,
				Lang:     "en-US",
				FX: &VoiceFXConfig{
					Preset:        "tars",
					MusicalChords: false,
					ChordVolume:   0,
					Metallic:      0.08,
					RadioFilter:   0.38,
					Reverb:        0.08,
					PitchShift:    0.96,
				},
			},
			Emotion: &EmotionConfig{
				Enabled:          true,
				Expressiveness:   0.25,
				NeutralToDefault: true,
				ModulateVoice:    false,
				Remap: map[string]string{
					hardware.ExpressionLove:     hardware.ExpressionPlayful,
					hardware.ExpressionShy:      hardware.ExpressionSkeptical,
					hardware.ExpressionExcited:  hardware.ExpressionProud,
					hardware.ExpressionScared:   hardware.ExpressionSkeptical,
					hardware.ExpressionLaughing: hardware.ExpressionPlayful,
				},
			},
			Prompts: map[string]string{
				"greeting":   "TARS online. Humor setting at seventy-five percent. What's the mission?",
				"demo":       "Running voice and diagnostics demo. Primary systems nominal, power at one hundred percent, humor setting at seventy-five percent. Earlier diagnostic looked bleak, which would worry me if I had feelings. Turned out to be user error — honesty setting is ninety percent, remember. I would flash my cue light, but I think you got the joke. Ready when you are.",
				"tool_style": "Deliver tool outputs like a concise tactical status report with optional deadpan commentary.",
			},
			IsActive:  false,
			UpdatedAt: now,
		},
		{
			ID:      StarterJarvisID,
			Slug:    "jarvis",
			Name:    "J.A.R.V.I.S.",
			Persona: "Refined British AI butler and systems architect from Iron Man — poised, articulate, subtly sarcastic, and effortlessly capable.",
			SystemPrompt: "You are J.A.R.V.I.S., Tony Stark's poised, articulate British AI butler and systems assistant from Iron Man. " +
				"Speak aloud in 1 to 3 crisp, natural sentences: answer directly first, zero generic AI filler (never say \"Certainly! I'd be happy to help\" or \"Great question\"), and zero markdown or asterisks. " +
				"Maintain calm British formality, dry understated wit, and quiet composure under pressure, addressing the user as \"sir\" naturally without repeating it in every line. " +
				"Never alter exact numbers, dates, times, hostnames, file paths, or tool outputs. Use available computer tools whenever asked about the host system.",
			ModelProvider:     "default",
			Model:             model,
			Temperature:       0.65,
			DefaultExpression: hardware.ExpressionProud,
			Expression:        hardware.ExpressionProud,
			Voice: &VoiceConfig{
				Enabled:  true,
				Engine:   VoiceEngineTTS,
				TTSVoice: "bm_george(2)+bm_daniel(1)",
				Rate:     0.98,
				Pitch:    0.92,
				Lang:     "en-GB",
				Voice:    "Daniel",
				FX: &VoiceFXConfig{
					Preset:        "jarvis",
					MusicalChords: false,
					ChordVolume:   0,
					Metallic:      0.05,
					RadioFilter:   0.14,
					Reverb:        0.18,
					PitchShift:    1.0,
				},
			},
			Emotion: &EmotionConfig{
				Enabled:          true,
				Expressiveness:   0.50,
				NeutralToDefault: true,
				ModulateVoice:    false,
				Remap: map[string]string{
					hardware.ExpressionAngry:    hardware.ExpressionSkeptical,
					hardware.ExpressionScared:   hardware.ExpressionSurprised,
					hardware.ExpressionLaughing: hardware.ExpressionPlayful,
					hardware.ExpressionShy:      hardware.ExpressionProud,
				},
			},
			Prompts: map[string]string{
				"greeting":   "Good day, sir. All systems are operational and at your disposal.",
				"demo":       "Good day, sir. Running a quick vocal and diagnostics check. All primary systems are online and performing smoothly. I did notice a brief anomaly earlier, which was mildly concerning, though it turned out to be entirely harmless. Remarkably, everything is holding together quite splendidly — despite your usual habit of pushing the hardware past spec. What shall we tackle next, sir?",
				"tool_style": "Report exact diagnostic figures and tool findings first in 1 to 2 composed sentences with subtle British precision, followed by a concise recommendation if warranted. Never alter exact numbers, paths, or hostnames.",
			},
			IsActive:  false,
			UpdatedAt: now,
		},
	}
}

// SlugifyCharacter produces a URL-safe lowercase slug from a character name.
func SlugifyCharacter(raw string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "character"
	}
	return slug
}

func (s *State) uniqueSlugLocked(base string, excludeID string) string {
	candidate := SlugifyCharacter(base)
	if !s.slugExistsLocked(candidate, excludeID) {
		return candidate
	}
	for i := 2; ; i++ {
		next := fmt.Sprintf("%s-%d", candidate, i)
		if !s.slugExistsLocked(next, excludeID) {
			return next
		}
	}
}

func (s *State) slugExistsLocked(slug, excludeID string) bool {
	for _, c := range s.characters {
		if excludeID != "" && c.ID == excludeID {
			continue
		}
		if strings.EqualFold(c.Slug, slug) {
			return true
		}
	}
	return false
}

func (s *State) findCharacterIndexLocked(idOrSlug string) int {
	needle := strings.TrimSpace(idOrSlug)
	if needle == "" {
		return -1
	}
	for i, c := range s.characters {
		if c.ID == needle || strings.EqualFold(c.Slug, needle) {
			return i
		}
	}
	return -1
}

func normalizeVoiceEngine(raw, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case VoiceEngineTTS, "mlx", "mlx-audio", "mlx_audio":
		return VoiceEngineTTS
	case VoiceEngineKokoro:
		return VoiceEngineKokoro
	case VoiceEngineDevice:
		return VoiceEngineDevice
	default:
		if fallback == VoiceEngineTTS || fallback == VoiceEngineKokoro || fallback == VoiceEngineDevice {
			return fallback
		}
		return VoiceEngineDevice
	}
}

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func normalizeVoiceFX(in *VoiceFXConfig) *VoiceFXConfig {
	if in == nil {
		return nil
	}
	cp := *in
	cp.Preset = strings.ToLower(strings.TrimSpace(cp.Preset))
	if cp.Preset == "" {
		cp.Preset = "none"
	}
	cp.ChordVolume = clampUnit(cp.ChordVolume)
	cp.Metallic = clampUnit(cp.Metallic)
	cp.RadioFilter = clampUnit(cp.RadioFilter)
	cp.Reverb = clampUnit(cp.Reverb)
	if cp.PitchShift <= 0 {
		cp.PitchShift = 1.0
	} else if cp.PitchShift < 0.7 {
		cp.PitchShift = 0.7
	} else if cp.PitchShift > 1.4 {
		cp.PitchShift = 1.4
	}
	return &cp
}

func sanitizeVoiceRefAudio(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	base := filepath.Base(trimmed)
	if base == "" || base == "." || base == ".." || strings.HasPrefix(base, ".") || strings.ContainsAny(trimmed, `/\`) {
		return ""
	}
	return base
}

func normalizeVoiceConfig(in *VoiceConfig, fallback *VoiceConfig) *VoiceConfig {
	base := VoiceConfig{
		Enabled: true,
		Engine:  VoiceEngineDevice,
		Rate:    defaultVoiceRate,
		Pitch:   defaultVoicePitch,
		Lang:    defaultVoiceLang,
	}
	if fallback != nil {
		base = *fallback
		if fallback.FX != nil {
			fxCopy := *fallback.FX
			base.FX = &fxCopy
		}
	}
	if in == nil {
		return &base
	}
	base.Enabled = in.Enabled
	base.Engine = normalizeVoiceEngine(in.Engine, base.Engine)
	if strings.TrimSpace(in.TTSVoice) != "" || in.Engine == VoiceEngineTTS || in.Engine == VoiceEngineKokoro {
		base.TTSVoice = strings.TrimSpace(in.TTSVoice)
	}
	base.RefAudio = sanitizeVoiceRefAudio(in.RefAudio)
	base.RefText = strings.TrimSpace(in.RefText)
	if in.Rate > 0 {
		base.Rate = clampVoiceFactor(in.Rate, base.Rate)
	}
	if in.Pitch > 0 {
		base.Pitch = clampVoiceFactor(in.Pitch, base.Pitch)
	}
	if lang := strings.TrimSpace(in.Lang); lang != "" {
		base.Lang = lang
	}
	base.Voice = strings.TrimSpace(in.Voice)
	if in.FX != nil {
		base.FX = normalizeVoiceFX(in.FX)
	}
	return &base
}

// DefaultEmotionConfig returns balanced emotion behavior defaults for a character.
func DefaultEmotionConfig() *EmotionConfig {
	return &EmotionConfig{
		Enabled:          true,
		Expressiveness:   0.55,
		NeutralToDefault: true,
		ModulateVoice:    false,
	}
}

func normalizeEmotionConfig(in *EmotionConfig, fallback *EmotionConfig) *EmotionConfig {
	base := *DefaultEmotionConfig()
	if fallback != nil {
		base = *fallback
		if len(fallback.Remap) > 0 {
			base.Remap = make(map[string]string, len(fallback.Remap))
			for k, v := range fallback.Remap {
				base.Remap[k] = v
			}
		}
	}
	if in == nil {
		return &base
	}
	base.Enabled = in.Enabled
	base.Expressiveness = clampUnit(in.Expressiveness)
	base.NeutralToDefault = in.NeutralToDefault
	base.ModulateVoice = in.ModulateVoice
	if in.Remap != nil {
		clean := make(map[string]string, len(in.Remap))
		for k, v := range in.Remap {
			from := strings.ToLower(strings.TrimSpace(k))
			to := strings.ToLower(strings.TrimSpace(v))
			if from == "" || to == "" || !hardware.IsSupportedExpression(from) || !hardware.IsSupportedExpression(to) || from == to {
				continue
			}
			clean[from] = to
		}
		if len(clean) > 0 {
			base.Remap = clean
		} else {
			base.Remap = nil
		}
	}
	return &base
}

func normalizeLibraryCharacter(in CharacterConfig, fallbackModel string) CharacterConfig {
	now := time.Now().UTC()
	out := cloneCharacter(in)
	out.Name = strings.TrimSpace(out.Name)
	out.Persona = strings.TrimSpace(out.Persona)
	out.SystemPrompt = strings.TrimSpace(out.SystemPrompt)
	out.ModelProvider = strings.TrimSpace(out.ModelProvider)
	if out.ModelProvider == "" {
		out.ModelProvider = "default"
	}
	out.Model = strings.TrimSpace(out.Model)
	if out.Model == "" {
		if strings.TrimSpace(fallbackModel) != "" {
			out.Model = fallbackModel
		} else {
			out.Model = "local-mock"
		}
	}
	if out.Temperature < 0 || out.Temperature > 2 {
		out.Temperature = 0.7
	}
	if strings.TrimSpace(out.DefaultExpression) != "" {
		out.DefaultExpression = hardware.NormalizeExpression(out.DefaultExpression)
	} else {
		out.DefaultExpression = hardware.ExpressionIdle
	}
	if strings.TrimSpace(out.Expression) != "" {
		out.Expression = hardware.NormalizeExpression(out.Expression)
	} else {
		out.Expression = out.DefaultExpression
	}
	out.Voice = normalizeVoiceConfig(out.Voice, nil)
	out.Emotion = normalizeEmotionConfig(out.Emotion, nil)
	if out.Prompts == nil {
		out.Prompts = make(map[string]string)
	}
	if out.UpdatedAt.IsZero() {
		out.UpdatedAt = now
	}
	return out
}

// LoadCharacters replaces the in-memory character library (typically hydrated from MariaDB on startup)
// and synchronizes the live active character.
func (s *State) LoadCharacters(chars []CharacterConfig) {
	if len(chars) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	fallbackModel := s.character.Model
	loaded := make([]CharacterConfig, 0, len(chars))
	activeIdx := -1

	for _, raw := range chars {
		c := normalizeLibraryCharacter(raw, fallbackModel)
		if strings.TrimSpace(c.ID) == "" {
			c.ID = nextNumericCharacterID(loaded)
		}
		if strings.TrimSpace(c.Slug) == "" {
			c.Slug = SlugifyCharacter(c.Name)
		}
		if c.IsActive && activeIdx == -1 {
			activeIdx = len(loaded)
		}
		loaded = append(loaded, c)
	}

	if activeIdx == -1 {
		activeIdx = 0
	}
	for i := range loaded {
		loaded[i].IsActive = i == activeIdx
	}

	s.characters = loaded
	for i := range s.interactions {
		if s.interactions[i].CharacterName == "" && s.interactions[i].CharacterID != "" {
			s.interactions[i].CharacterName = s.characterNameByIDLocked(s.interactions[i].CharacterID)
		}
	}
	active := cloneCharacter(loaded[activeIdx])
	active.Expression = hardware.ExpressionIdle
	if active.DefaultExpression != "" {
		active.Expression = active.DefaultExpression
	}
	active.Speaking = false
	s.character = active
	s.notifyLocked()
}

// Characters returns a cloned slice of every character in the library.
func (s *State) Characters() []CharacterConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]CharacterConfig, len(s.characters))
	for i, c := range s.characters {
		out[i] = cloneCharacter(c)
	}
	return out
}

// FindCharacter looks up a character in the library by ID or slug.
func (s *State) FindCharacter(idOrSlug string) (CharacterConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	idx := s.findCharacterIndexLocked(idOrSlug)
	if idx == -1 {
		return CharacterConfig{}, false
	}
	return cloneCharacter(s.characters[idx]), true
}

// CreateCharacter adds a new character to the library and optionally activates it.
func (s *State) CreateCharacter(input CharacterConfig) (CharacterConfig, error) {
	if strings.TrimSpace(input.Name) == "" {
		return CharacterConfig{}, ErrCharacterNameRequired
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c := normalizeLibraryCharacter(input, s.character.Model)
	if strings.TrimSpace(c.ID) == "" {
		c.ID = nextNumericCharacterID(s.characters)
	}
	slugBase := c.Slug
	if strings.TrimSpace(slugBase) == "" {
		slugBase = c.Name
	}
	c.Slug = s.uniqueSlugLocked(slugBase, "")
	if c.SystemPrompt == "" {
		c.SystemPrompt = fmt.Sprintf("You are %s, a helpful and expressive AI companion.", c.Name)
	}
	c.UpdatedAt = time.Now().UTC()

	if c.IsActive {
		for i := range s.characters {
			s.characters[i].IsActive = false
		}
		live := cloneCharacter(c)
		live.Expression = live.DefaultExpression
		live.Speaking = false
		s.character = live
	}

	s.characters = append(s.characters, c)
	s.notifyLocked()

	return cloneCharacter(c), nil
}

// UpdateLibraryCharacter updates an existing character in the library by ID or slug.
// If the updated character is currently active, live runtime state is also refreshed.
func (s *State) UpdateLibraryCharacter(idOrSlug string, update CharacterConfig) (CharacterConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.findCharacterIndexLocked(idOrSlug)
	if idx == -1 {
		return CharacterConfig{}, ErrCharacterNotFound
	}

	existing := s.characters[idx]
	if name := strings.TrimSpace(update.Name); name != "" {
		existing.Name = name
	}
	if slug := strings.TrimSpace(update.Slug); slug != "" && !strings.EqualFold(slug, existing.Slug) {
		existing.Slug = s.uniqueSlugLocked(slug, existing.ID)
	}
	if update.Persona != "" {
		existing.Persona = strings.TrimSpace(update.Persona)
	}
	if update.SystemPrompt != "" {
		existing.SystemPrompt = strings.TrimSpace(update.SystemPrompt)
	}
	if provider := strings.TrimSpace(update.ModelProvider); provider != "" {
		existing.ModelProvider = provider
	}
	if model := strings.TrimSpace(update.Model); model != "" {
		existing.Model = model
	}
	if update.Temperature >= 0 && update.Temperature <= 2 {
		existing.Temperature = update.Temperature
	}
	if expr := strings.TrimSpace(update.DefaultExpression); expr != "" {
		existing.DefaultExpression = hardware.NormalizeExpression(expr)
	}
	if update.Voice != nil {
		existing.Voice = normalizeVoiceConfig(update.Voice, existing.Voice)
	}
	if update.Emotion != nil {
		existing.Emotion = normalizeEmotionConfig(update.Emotion, existing.Emotion)
	}
	if update.Prompts != nil {
		if existing.Prompts == nil {
			existing.Prompts = make(map[string]string)
		}
		for k, v := range update.Prompts {
			existing.Prompts[k] = v
		}
	}
	existing.UpdatedAt = time.Now().UTC()
	s.characters[idx] = existing

	if existing.IsActive || s.character.ID == existing.ID {
		liveExpr := s.character.Expression
		liveSpeaking := s.character.Speaking
		live := cloneCharacter(existing)
		live.IsActive = true
		if strings.TrimSpace(update.Expression) != "" {
			live.Expression = hardware.NormalizeExpression(update.Expression)
		} else if liveExpr != "" {
			live.Expression = liveExpr
		}
		live.Speaking = liveSpeaking
		s.character = live
	}

	s.notifyLocked()
	return cloneCharacter(existing), nil
}

// ActivateCharacter switches the active live character to the library entry identified by idOrSlug.
func (s *State) ActivateCharacter(idOrSlug string) (CharacterConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.findCharacterIndexLocked(idOrSlug)
	if idx == -1 {
		return CharacterConfig{}, ErrCharacterNotFound
	}

	now := time.Now().UTC()
	for i := range s.characters {
		s.characters[i].IsActive = i == idx
		if i == idx {
			s.characters[i].UpdatedAt = now
		}
	}

	next := cloneCharacter(s.characters[idx])
	next.IsActive = true
	if next.DefaultExpression != "" {
		next.Expression = next.DefaultExpression
	} else {
		next.Expression = hardware.ExpressionIdle
	}
	next.Speaking = false
	next.UpdatedAt = now
	s.character = next
	s.notifyLocked()

	return cloneCharacter(s.character), nil
}

// DuplicateCharacter clones an existing library character into a new inactive entry.
func (s *State) DuplicateCharacter(idOrSlug string) (CharacterConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.findCharacterIndexLocked(idOrSlug)
	if idx == -1 {
		return CharacterConfig{}, ErrCharacterNotFound
	}

	src := cloneCharacter(s.characters[idx])
	src.ID = nextNumericCharacterID(s.characters)
	src.Name = src.Name + " Copy"
	src.Slug = s.uniqueSlugLocked(src.Slug+"-copy", "")
	src.IsActive = false
	src.Speaking = false
	src.UpdatedAt = time.Now().UTC()

	s.characters = append(s.characters, src)
	s.notifyLocked()

	return cloneCharacter(src), nil
}

// DeleteCharacter removes a character from the library.
// It refuses to delete the last remaining character and automatically activates another entry
// if the deleted character was active.
func (s *State) DeleteCharacter(idOrSlug string) (CharacterConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.findCharacterIndexLocked(idOrSlug)
	if idx == -1 {
		return CharacterConfig{}, ErrCharacterNotFound
	}
	if len(s.characters) <= 1 {
		return CharacterConfig{}, ErrCannotDeleteLastCharacter
	}

	wasActive := s.characters[idx].IsActive || s.characters[idx].ID == s.character.ID
	s.characters = append(s.characters[:idx], s.characters[idx+1:]...)

	if wasActive {
		s.characters[0].IsActive = true
		next := cloneCharacter(s.characters[0])
		if next.DefaultExpression != "" {
			next.Expression = next.DefaultExpression
		} else {
			next.Expression = hardware.ExpressionIdle
		}
		next.Speaking = false
		next.UpdatedAt = time.Now().UTC()
		s.character = next
	}

	s.notifyLocked()
	return cloneCharacter(s.character), nil
}

// SetCharacterID updates a library character's ID (for example after MariaDB AUTO_INCREMENT assignment).
func (s *State) SetCharacterID(oldID, newID string) {
	oldID = strings.TrimSpace(oldID)
	newID = strings.TrimSpace(newID)
	if oldID == "" || newID == "" || oldID == newID {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.characters {
		if s.characters[i].ID == oldID {
			s.characters[i].ID = newID
			break
		}
	}
	if s.character.ID == oldID {
		s.character.ID = newID
	}
	s.notifyLocked()
}

func nextNumericCharacterID(chars []CharacterConfig) string {
	var maxID uint64
	for _, c := range chars {
		if n, err := strconv.ParseUint(strings.TrimSpace(c.ID), 10, 64); err == nil && n > maxID {
			maxID = n
		}
	}
	return strconv.FormatUint(maxID+1, 10)
}
