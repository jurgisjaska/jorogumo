package commands

import (
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	dbcmd "github.com/jurgisjaska/jorogumo/internal/database/command"
)

const (
	StarterStopID   = "1"
	StarterDemoID   = "2"
	StarterSwitchID = "3"

	ActionStopConversation = dbcmd.ActionStopConversation
	ActionPlayDemo         = dbcmd.ActionPlayDemo
	ActionSwitchCharacter  = dbcmd.ActionSwitchCharacter
	ActionSpeak            = dbcmd.ActionSpeak
	ActionSetExpression    = dbcmd.ActionSetExpression
	ActionRunTool          = dbcmd.ActionRunTool

	MatchExact    = dbcmd.MatchExact
	MatchPrefix   = dbcmd.MatchPrefix
	MatchContains = dbcmd.MatchContains
)

var (
	// ErrCommandNotFound is returned when a command ID or name does not exist.
	ErrCommandNotFound = errors.New("command not found")
	// ErrCommandAlreadyExists is returned when creating or renaming to an existing command name.
	ErrCommandAlreadyExists = errors.New("command with that name already exists")
	// ErrCannotDeleteBuiltin is returned when attempting to delete a built-in command.
	ErrCannotDeleteBuiltin = errors.New("built-in commands cannot be deleted (disable them instead)")
	// ErrInvalidCommandName is returned when a command identifier is invalid.
	ErrInvalidCommandName = errors.New("command name must start with a letter and contain only lowercase letters, numbers, and underscores")

	commandNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
)

type (
	// CommandPhrase configures one trigger phrase and match strategy for a command.
	CommandPhrase struct {
		Phrase    string `json:"phrase"`
		MatchMode string `json:"match_mode"`
	}

	// CommandConfig is the admin-manageable configuration and telemetry view of an instant command.
	CommandConfig struct {
		ID               string          `json:"id"`
		Name             string          `json:"name"`
		DisplayName      string          `json:"display_name"`
		Description      string          `json:"description"`
		ActionType       string          `json:"action_type"`
		IsBuiltin        bool            `json:"is_builtin"`
		IsEnabled        bool            `json:"is_enabled"`
		ReplyTemplate    string          `json:"reply_template,omitempty"`
		TargetExpression string          `json:"target_expression,omitempty"`
		TargetToolName   string          `json:"target_tool_name,omitempty"`
		Phrases          []CommandPhrase `json:"phrases"`
		MatchCount       uint64          `json:"match_count"`
		LastMatchedAt    *time.Time      `json:"last_matched_at,omitempty"`
		UpdatedAt        time.Time       `json:"updated_at"`
	}

	// MatchResult describes which enabled command matched a spoken/typed input.
	MatchResult struct {
		Matched         bool           `json:"matched"`
		NormalizedInput string         `json:"normalized_input"`
		Command         *CommandConfig `json:"command,omitempty"`
		MatchedPhrase   string         `json:"matched_phrase,omitempty"`
		MatchMode       string         `json:"match_mode,omitempty"`
		Argument        string         `json:"argument,omitempty"`
	}

	// Registry manages built-in and custom instant voice/text commands with optional MariaDB persistence.
	Registry struct {
		mu       sync.RWMutex
		commands map[string]CommandConfig // keyed by Name
		repo     dbcmd.CommandRepository
	}
)

// CreateRegistry creates an empty thread-safe command Registry.
func CreateRegistry() *Registry {
	return &Registry{
		commands: make(map[string]CommandConfig),
	}
}

// CreateDefaultRegistry creates a Registry preloaded with the built-in instant voice commands.
func CreateDefaultRegistry() *Registry {
	reg := CreateRegistry()
	now := time.Now().UTC()
	for _, cfg := range DefaultCommands(now) {
		reg.commands[cfg.Name] = cfg
	}
	return reg
}

// DefaultCommands returns the built-in starter instant commands (stop, play demo, switch character).
func DefaultCommands(now time.Time) []CommandConfig {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return []CommandConfig{
		{
			ID:          StarterStopID,
			Name:        "stop_conversation",
			DisplayName: "Stop & End Conversation",
			Description: "Immediately stops audio playback, exits follow-up listening, resets face to idle, and closes the active conversation session.",
			ActionType:  ActionStopConversation,
			IsBuiltin:   true,
			IsEnabled:   true,
			Phrases: []CommandPhrase{
				{Phrase: "stop", MatchMode: MatchExact},
				{Phrase: "stop listening", MatchMode: MatchExact},
				{Phrase: "stop talking", MatchMode: MatchExact},
				{Phrase: "stop speaking", MatchMode: MatchExact},
				{Phrase: "stop conversation", MatchMode: MatchExact},
				{Phrase: "stop the conversation", MatchMode: MatchExact},
				{Phrase: "end conversation", MatchMode: MatchExact},
				{Phrase: "end the conversation", MatchMode: MatchExact},
				{Phrase: "cancel", MatchMode: MatchExact},
			},
			UpdatedAt: now,
		},
		{
			ID:          StarterDemoID,
			Name:        "play_demo",
			DisplayName: "Voice & Emotion Demo",
			Description: "Plays a multi-emotion showcase paragraph in the active character voice without calling the LLM.",
			ActionType:  ActionPlayDemo,
			IsBuiltin:   true,
			IsEnabled:   true,
			Phrases: []CommandPhrase{
				{Phrase: "talk demo", MatchMode: MatchExact},
				{Phrase: "demo talk", MatchMode: MatchExact},
				{Phrase: "play demo", MatchMode: MatchExact},
				{Phrase: "voice demo", MatchMode: MatchExact},
				{Phrase: "run demo", MatchMode: MatchExact},
				{Phrase: "demo response", MatchMode: MatchExact},
				{Phrase: "demo", MatchMode: MatchExact},
				{Phrase: "talk demo", MatchMode: MatchPrefix},
				{Phrase: "play demo", MatchMode: MatchPrefix},
			},
			UpdatedAt: now,
		},
		{
			ID:          StarterSwitchID,
			Name:        "switch_character",
			DisplayName: "Switch Active Character",
			Description: "Switches the live active character by name or fuzzy voice match (e.g. \"switch to TARS\" or \"change to Jarvis\").",
			ActionType:  ActionSwitchCharacter,
			IsBuiltin:   true,
			IsEnabled:   true,
			Phrases: []CommandPhrase{
				{Phrase: "change character to", MatchMode: MatchPrefix},
				{Phrase: "switch character to", MatchMode: MatchPrefix},
				{Phrase: "change voice to", MatchMode: MatchPrefix},
				{Phrase: "switch voice to", MatchMode: MatchPrefix},
				{Phrase: "change back to", MatchMode: MatchPrefix},
				{Phrase: "switch back to", MatchMode: MatchPrefix},
				{Phrase: "change over to", MatchMode: MatchPrefix},
				{Phrase: "switch over to", MatchMode: MatchPrefix},
				{Phrase: "change to", MatchMode: MatchPrefix},
				{Phrase: "switch to", MatchMode: MatchPrefix},
			},
			UpdatedAt: now,
		},
	}
}

// SetRepository attaches a MariaDB CommandRepository for persistence.
func (r *Registry) SetRepository(repo dbcmd.CommandRepository) *Registry {
	r.mu.Lock()
	r.repo = repo
	r.mu.Unlock()
	return r
}

// Bootstrap loads persisted commands and trigger phrases from MariaDB, seeding any missing built-ins.
func (r *Registry) Bootstrap() error {
	r.mu.RLock()
	repo := r.repo
	r.mu.RUnlock()
	if repo == nil {
		return nil
	}

	rows, err := repo.FindAll()
	if err != nil {
		return err
	}

	seen := make(map[string]bool, len(rows))

	r.mu.Lock()
	for _, row := range rows {
		cfg := entityToConfig(row)
		seen[cfg.Name] = true
		if existing, ok := r.commands[cfg.Name]; ok && existing.IsBuiltin {
			cfg.IsBuiltin = true
			cfg.ActionType = existing.ActionType
			r.commands[cfg.Name] = cfg
			continue
		}
		if row.IsBuiltin {
			continue
		}
		r.commands[cfg.Name] = cfg
	}

	var toSeed []CommandConfig
	for name, cfg := range r.commands {
		if cfg.IsBuiltin && !seen[name] {
			toSeed = append(toSeed, cloneCommandConfig(cfg))
		}
	}
	r.mu.Unlock()

	for _, cfg := range toSeed {
		entity := configToEntity(cfg)
		if err := repo.Create(&entity); err != nil {
			slog.Warn("failed seeding built-in command into database", "name", cfg.Name, "error", err)
		}
	}
	return nil
}

// List returns all commands ordered with built-ins first, then alphabetically.
func (r *Registry) List() []CommandConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]CommandConfig, 0, len(r.commands))
	for _, cfg := range r.commands {
		out = append(out, cloneCommandConfig(cfg))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsBuiltin != out[j].IsBuiltin {
			return out[i].IsBuiltin
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Get fetches a command by ID or name.
func (r *Registry) Get(idOrName string) (CommandConfig, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cfg, ok := r.findLocked(idOrName)
	if !ok {
		return CommandConfig{}, false
	}
	return cloneCommandConfig(cfg), true
}

// Create adds a custom instant voice command and persists it if a repository is attached.
func (r *Registry) Create(input CommandConfig) (CommandConfig, error) {
	cfg, err := normalizeCommand(input, "", false, "")
	if err != nil {
		return CommandConfig{}, err
	}

	r.mu.RLock()
	_, exists := r.commands[cfg.Name]
	nextID := r.nextIDLocked()
	repo := r.repo
	r.mu.RUnlock()
	if exists {
		return CommandConfig{}, ErrCommandAlreadyExists
	}
	if cfg.ID == "" {
		cfg.ID = nextID
	}

	if repo != nil {
		entity := configToEntity(cfg)
		entity.ID = 0
		if err := repo.Create(&entity); err != nil {
			return CommandConfig{}, err
		}
		if entity.ID > 0 {
			cfg.ID = strconv.FormatUint(entity.ID, 10)
		}
	}

	r.mu.Lock()
	r.commands[cfg.Name] = cfg
	r.mu.Unlock()

	return cloneCommandConfig(cfg), nil
}

// Update modifies an existing built-in or custom command and persists it.
func (r *Registry) Update(idOrName string, input CommandConfig) (CommandConfig, error) {
	r.mu.RLock()
	existing, ok := r.findLocked(idOrName)
	repo := r.repo
	r.mu.RUnlock()
	if !ok {
		return CommandConfig{}, ErrCommandNotFound
	}

	updated, err := normalizeCommand(input, existing.ID, existing.IsBuiltin, existing.ActionType)
	if err != nil {
		return CommandConfig{}, err
	}
	if existing.IsBuiltin {
		updated.Name = existing.Name
	}
	updated.MatchCount = existing.MatchCount
	updated.LastMatchedAt = existing.LastMatchedAt

	if updated.Name != existing.Name {
		r.mu.RLock()
		_, clash := r.commands[updated.Name]
		r.mu.RUnlock()
		if clash {
			return CommandConfig{}, ErrCommandAlreadyExists
		}
	}

	if repo != nil {
		entity := configToEntity(updated)
		if err := repo.Update(&entity); err != nil {
			return CommandConfig{}, err
		}
	}

	r.mu.Lock()
	if updated.Name != existing.Name {
		delete(r.commands, existing.Name)
	}
	r.commands[updated.Name] = updated
	r.mu.Unlock()

	return cloneCommandConfig(updated), nil
}

// SetEnabled toggles a command live and persists the change.
func (r *Registry) SetEnabled(idOrName string, enabled bool) (CommandConfig, error) {
	existing, ok := r.Get(idOrName)
	if !ok {
		return CommandConfig{}, ErrCommandNotFound
	}
	existing.IsEnabled = enabled
	return r.Update(existing.ID, existing)
}

// Delete removes a custom command (built-in commands return ErrCannotDeleteBuiltin).
func (r *Registry) Delete(idOrName string) (string, error) {
	r.mu.RLock()
	existing, ok := r.findLocked(idOrName)
	repo := r.repo
	r.mu.RUnlock()
	if !ok {
		return "", ErrCommandNotFound
	}
	if existing.IsBuiltin {
		return "", ErrCannotDeleteBuiltin
	}

	if repo != nil {
		if parsedID, err := strconv.ParseUint(strings.TrimSpace(existing.ID), 10, 64); err == nil && parsedID > 0 {
			if err := repo.Delete(parsedID); err != nil {
				return "", err
			}
		}
	}

	r.mu.Lock()
	delete(r.commands, existing.Name)
	r.mu.Unlock()

	return existing.Name, nil
}

// Match checks whether rawInput triggers an enabled command, recording match telemetry when matched.
func (r *Registry) Match(rawInput string, characterAliases []string) (MatchResult, bool) {
	res := r.TestMatch(rawInput, characterAliases)
	if !res.Matched || res.Command == nil {
		return res, false
	}

	now := time.Now().UTC()
	var repo dbcmd.CommandRepository
	r.mu.Lock()
	if cur, ok := r.commands[res.Command.Name]; ok {
		cur.MatchCount++
		cur.LastMatchedAt = &now
		r.commands[res.Command.Name] = cur
		cp := cloneCommandConfig(cur)
		res.Command = &cp
	}
	repo = r.repo
	r.mu.Unlock()

	if repo != nil {
		if parsedID, err := strconv.ParseUint(strings.TrimSpace(res.Command.ID), 10, 64); err == nil && parsedID > 0 {
			if err := repo.RecordMatch(parsedID, now); err != nil {
				slog.Warn("failed recording command match telemetry", "command", res.Command.Name, "error", err)
			}
		}
	}
	return res, true
}

// TestMatch evaluates rawInput against all enabled commands without mutating telemetry.
func (r *Registry) TestMatch(rawInput string, characterAliases []string) MatchResult {
	cleaned := NormalizeText(rawInput)
	if cleaned == "" {
		return MatchResult{NormalizedInput: cleaned}
	}

	enabled := r.enabledCommandsSorted()

	// Priority 1: stop_conversation (exact phrases + addressed "rocky stop" / "stop rocky").
	for _, cfg := range enabled {
		if cfg.ActionType != ActionStopConversation {
			continue
		}
		if phrase, mode, arg, ok := matchCommand(cfg, cleaned, characterAliases); ok {
			cp := cloneCommandConfig(cfg)
			return MatchResult{
				Matched:         true,
				NormalizedInput: cleaned,
				Command:         &cp,
				MatchedPhrase:   phrase,
				MatchMode:       mode,
				Argument:        arg,
			}
		}
	}

	candidates := candidateInputs(cleaned, characterAliases)

	// Priority 2: exact matches across remaining commands.
	for _, input := range candidates {
		for _, cfg := range enabled {
			if cfg.ActionType == ActionStopConversation {
				continue
			}
			for _, p := range cfg.Phrases {
				if p.MatchMode == MatchExact && input == p.Phrase {
					cp := cloneCommandConfig(cfg)
					return MatchResult{
						Matched:         true,
						NormalizedInput: cleaned,
						Command:         &cp,
						MatchedPhrase:   p.Phrase,
						MatchMode:       MatchExact,
					}
				}
			}
		}
	}

	// Priority 3: longest prefix match across remaining commands (so "change character to" beats "change to").
	var bestPrefix MatchResult
	bestPrefixLen := -1
	for _, input := range candidates {
		for _, cfg := range enabled {
			if cfg.ActionType == ActionStopConversation {
				continue
			}
			for _, p := range cfg.Phrases {
				if p.MatchMode != MatchPrefix {
					continue
				}
				for _, candidatePrefix := range prefixVariants(cfg.ActionType, p.Phrase) {
					prefix := candidatePrefix + " "
					if strings.HasPrefix(input, prefix) && len(candidatePrefix) > bestPrefixLen {
						arg := strings.TrimSpace(strings.TrimPrefix(input, prefix))
						if arg != "" {
							cp := cloneCommandConfig(cfg)
							bestPrefixLen = len(candidatePrefix)
							bestPrefix = MatchResult{
								Matched:         true,
								NormalizedInput: cleaned,
								Command:         &cp,
								MatchedPhrase:   p.Phrase,
								MatchMode:       MatchPrefix,
								Argument:        arg,
							}
						}
					}
				}
			}
		}
	}
	if bestPrefix.Matched {
		return bestPrefix
	}

	// Priority 4: contains matches across remaining commands.
	for _, input := range candidates {
		for _, cfg := range enabled {
			if cfg.ActionType == ActionStopConversation {
				continue
			}
			for _, p := range cfg.Phrases {
				if p.MatchMode == MatchContains && p.Phrase != "" && strings.Contains(input, p.Phrase) {
					cp := cloneCommandConfig(cfg)
					return MatchResult{
						Matched:         true,
						NormalizedInput: cleaned,
						Command:         &cp,
						MatchedPhrase:   p.Phrase,
						MatchMode:       MatchContains,
					}
				}
			}
		}
	}

	return MatchResult{NormalizedInput: cleaned}
}

// NormalizeText lowercases, strips punctuation, collapses whitespace, and strips common voice filler prefixes.
func NormalizeText(raw string) string {
	var b strings.Builder
	lastSpace := true
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastSpace = false
		case !lastSpace:
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return stripVoiceFillerPrefixes(strings.TrimSpace(b.String()))
}

func stripVoiceFillerPrefixes(cleaned string) string {
	for {
		before := cleaned
		for _, prefix := range []string{"please ", "can you ", "could you ", "would you ", "hey ", "ok ", "okay ", "hi ", "hello "} {
			if strings.HasPrefix(cleaned, prefix) {
				cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, prefix))
			}
		}
		if cleaned == before {
			break
		}
	}
	return cleaned
}

func prefixVariants(actionType, phrase string) []string {
	if actionType == ActionSwitchCharacter {
		switch phrase {
		case "switch to":
			return []string{"switch to", "switch back to", "switch over to"}
		case "change to":
			return []string{"change to", "change back to", "change over to"}
		}
	}
	return []string{phrase}
}

func candidateInputs(cleaned string, characterAliases []string) []string {
	out := []string{cleaned}
	seen := map[string]bool{cleaned: true}
	for _, alias := range characterAliases {
		a := NormalizeText(alias)
		if a == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(cleaned, a+" "); ok {
			unaddressed := stripVoiceFillerPrefixes(strings.TrimSpace(rest))
			if unaddressed != "" && !seen[unaddressed] {
				seen[unaddressed] = true
				out = append(out, unaddressed)
			}
		}
	}
	return out
}

func matchCommand(cfg CommandConfig, cleaned string, characterAliases []string) (string, string, string, bool) {
	for _, p := range cfg.Phrases {
		switch p.MatchMode {
		case MatchExact:
			if cleaned == p.Phrase {
				return p.Phrase, MatchExact, "", true
			}
			for _, alias := range characterAliases {
				a := NormalizeText(alias)
				if a == "" {
					continue
				}
				if cleaned == a+" "+p.Phrase || cleaned == p.Phrase+" "+a {
					return p.Phrase, MatchExact, "", true
				}
			}
		case MatchPrefix:
			if rest, ok := strings.CutPrefix(cleaned, p.Phrase+" "); ok && strings.TrimSpace(rest) != "" {
				return p.Phrase, MatchPrefix, strings.TrimSpace(rest), true
			}
		case MatchContains:
			if p.Phrase != "" && strings.Contains(cleaned, p.Phrase) {
				return p.Phrase, MatchContains, "", true
			}
		}
	}
	return "", "", "", false
}

func (r *Registry) enabledCommandsSorted() []CommandConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]CommandConfig, 0, len(r.commands))
	for _, cfg := range r.commands {
		if cfg.IsEnabled {
			out = append(out, cloneCommandConfig(cfg))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsBuiltin != out[j].IsBuiltin {
			return out[i].IsBuiltin
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (r *Registry) findLocked(idOrName string) (CommandConfig, bool) {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return CommandConfig{}, false
	}
	if cfg, ok := r.commands[key]; ok {
		return cfg, true
	}
	for _, cfg := range r.commands {
		if cfg.ID == key || strings.EqualFold(cfg.Name, key) {
			return cfg, true
		}
	}
	return CommandConfig{}, false
}

func normalizeCommand(input CommandConfig, existingID string, isBuiltin bool, lockedAction string) (CommandConfig, error) {
	name := strings.ToLower(strings.TrimSpace(input.Name))
	if !isBuiltin && !commandNamePattern.MatchString(name) {
		return CommandConfig{}, ErrInvalidCommandName
	}

	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" {
		displayName = name
	}

	description := strings.TrimSpace(input.Description)
	if description == "" {
		description = displayName
	}

	actionType := strings.ToLower(strings.TrimSpace(input.ActionType))
	if isBuiltin && lockedAction != "" {
		actionType = lockedAction
	}
	switch actionType {
	case ActionStopConversation, ActionPlayDemo, ActionSwitchCharacter:
		if !isBuiltin {
			return CommandConfig{}, fmt.Errorf("action_type %q is reserved for built-in commands", actionType)
		}
	case ActionSpeak:
		if strings.TrimSpace(input.ReplyTemplate) == "" {
			return CommandConfig{}, errors.New("reply_template is required for speak commands")
		}
	case ActionSetExpression:
		if strings.TrimSpace(input.TargetExpression) == "" {
			return CommandConfig{}, errors.New("target_expression is required for set_expression commands")
		}
	case ActionRunTool:
		if strings.TrimSpace(input.TargetToolName) == "" {
			return CommandConfig{}, errors.New("target_tool_name is required for run_tool commands")
		}
	default:
		return CommandConfig{}, fmt.Errorf("invalid action_type %q", actionType)
	}

	phrases := make([]CommandPhrase, 0, len(input.Phrases))
	seen := make(map[string]bool)
	for _, p := range input.Phrases {
		cleanPhrase := NormalizeText(p.Phrase)
		if cleanPhrase == "" {
			continue
		}
		mode := strings.ToLower(strings.TrimSpace(p.MatchMode))
		switch mode {
		case MatchExact, MatchPrefix, MatchContains:
		default:
			mode = MatchExact
		}
		dedupeKey := mode + "|" + cleanPhrase
		if seen[dedupeKey] {
			continue
		}
		seen[dedupeKey] = true
		phrases = append(phrases, CommandPhrase{
			Phrase:    cleanPhrase,
			MatchMode: mode,
		})
	}
	if len(phrases) == 0 {
		return CommandConfig{}, errors.New("at least one trigger phrase is required")
	}

	id := strings.TrimSpace(existingID)

	return CommandConfig{
		ID:               id,
		Name:             name,
		DisplayName:      displayName,
		Description:      description,
		ActionType:       actionType,
		IsBuiltin:        isBuiltin,
		IsEnabled:        input.IsEnabled,
		ReplyTemplate:    strings.TrimSpace(input.ReplyTemplate),
		TargetExpression: strings.TrimSpace(input.TargetExpression),
		TargetToolName:   strings.TrimSpace(input.TargetToolName),
		Phrases:          phrases,
		UpdatedAt:        time.Now().UTC(),
	}, nil
}

func cloneCommandConfig(src CommandConfig) CommandConfig {
	cp := src
	if src.LastMatchedAt != nil {
		ts := *src.LastMatchedAt
		cp.LastMatchedAt = &ts
	}
	if len(src.Phrases) > 0 {
		cp.Phrases = append([]CommandPhrase(nil), src.Phrases...)
	}
	return cp
}

func (r *Registry) nextIDLocked() string {
	var maxID uint64
	for _, cfg := range r.commands {
		if n, err := strconv.ParseUint(strings.TrimSpace(cfg.ID), 10, 64); err == nil && n > maxID {
			maxID = n
		}
	}
	return strconv.FormatUint(maxID+1, 10)
}

func configToEntity(cfg CommandConfig) dbcmd.Command {
	id, _ := strconv.ParseUint(strings.TrimSpace(cfg.ID), 10, 64)
	now := time.Now().UTC()
	phrases := make([]dbcmd.Phrase, 0, len(cfg.Phrases))
	for idx, p := range cfg.Phrases {
		phrases = append(phrases, dbcmd.Phrase{
			CommandID: id,
			Phrase:    p.Phrase,
			MatchMode: p.MatchMode,
			Order:     idx,
			CreatedAt: now,
		})
	}
	return dbcmd.Command{
		ID:               id,
		Name:             cfg.Name,
		DisplayName:      cfg.DisplayName,
		Description:      cfg.Description,
		ActionType:       cfg.ActionType,
		IsBuiltin:        cfg.IsBuiltin,
		IsEnabled:        cfg.IsEnabled,
		ReplyTemplate:    cfg.ReplyTemplate,
		TargetExpression: cfg.TargetExpression,
		TargetToolName:   cfg.TargetToolName,
		MatchCount:       cfg.MatchCount,
		LastMatchedAt:    cfg.LastMatchedAt,
		CreatedAt:        now,
		Phrases:          phrases,
	}
}

func entityToConfig(row dbcmd.Command) CommandConfig {
	phrases := make([]CommandPhrase, 0, len(row.Phrases))
	for _, p := range row.Phrases {
		phrases = append(phrases, CommandPhrase{
			Phrase:    p.Phrase,
			MatchMode: p.MatchMode,
		})
	}
	updatedAt := row.CreatedAt
	if row.UpdatedAt != nil {
		updatedAt = *row.UpdatedAt
	}
	return CommandConfig{
		ID:               strconv.FormatUint(row.ID, 10),
		Name:             row.Name,
		DisplayName:      row.DisplayName,
		Description:      row.Description,
		ActionType:       row.ActionType,
		IsBuiltin:        row.IsBuiltin,
		IsEnabled:        row.IsEnabled,
		ReplyTemplate:    row.ReplyTemplate,
		TargetExpression: row.TargetExpression,
		TargetToolName:   row.TargetToolName,
		Phrases:          phrases,
		MatchCount:       row.MatchCount,
		LastMatchedAt:    row.LastMatchedAt,
		UpdatedAt:        updatedAt,
	}
}
