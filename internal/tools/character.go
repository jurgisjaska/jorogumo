package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/jurgisjaska/jorogumo/internal/runtime"
)

const (
	// StarterCharacterInfoID is the deterministic ID used when seeding the built-in character_info tool.
	StarterCharacterInfoID = "5"
)

// CharacterInfoTool inspects the active character or any character in Jorogumo's live character library.
type CharacterInfoTool struct {
	state *runtime.State
}

// CreateCharacterInfoTool builds the built-in character_info tool backed by live runtime.State.
func CreateCharacterInfoTool(state *runtime.State) *CharacterInfoTool {
	return &CharacterInfoTool{state: state}
}

func (t *CharacterInfoTool) Name() string        { return "character_info" }
func (t *CharacterInfoTool) DisplayName() string { return "Character Info" }
func (t *CharacterInfoTool) Category() string    { return "character" }
func (t *CharacterInfoTool) StableID() string    { return StarterCharacterInfoID }

func (t *CharacterInfoTool) Description() string {
	return "Returns concise info about the active character, a specific character by name or slug, or all available characters."
}

func (t *CharacterInfoTool) Parameters() []ToolParameter {
	return []ToolParameter{
		{
			Name:        "character",
			Type:        "string",
			Description: `Optional character name, slug, or ID. Leave empty for the active character, or pass "all" to list every character.`,
			Required:    false,
		},
	}
}

func (t *CharacterInfoTool) Execute(_ context.Context, args map[string]any) (string, error) {
	if t == nil || t.state == nil {
		return "", errors.New("character state is unavailable")
	}

	active := t.state.Character()
	library := t.state.Characters()

	// Ensure live expression from active is reflected on the matching library item.
	enriched := make([]runtime.CharacterConfig, 0, len(library))
	for _, c := range library {
		if (active.ID != "" && c.ID == active.ID) || (active.Slug != "" && strings.EqualFold(c.Slug, active.Slug)) {
			c.IsActive = true
			c.Expression = active.Expression
		}
		enriched = append(enriched, c)
	}
	if len(enriched) == 0 && active.Name != "" {
		active.IsActive = true
		enriched = append(enriched, active)
	}

	query := extractCharacterQuery(args)
	lower := strings.ToLower(query)

	switch lower {
	case "", "active", "current":
		active.IsActive = true
		return formatActiveCharacterInfo(active, enriched), nil

	case "all", "list", "*":
		return formatAllCharactersInfo(enriched), nil

	default:
		matched, ok := findCharacterByQuery(enriched, query)
		if !ok {
			available := make([]string, 0, len(enriched))
			for _, c := range enriched {
				available = append(available, c.Name)
			}
			return "", fmt.Errorf("character %q not found; available: %s", query, strings.Join(available, ", "))
		}
		return formatSingleCharacterInfo(matched), nil
	}
}

func formatActiveCharacterInfo(active runtime.CharacterConfig, library []runtime.CharacterConfig) string {
	var b strings.Builder
	b.WriteString("active: ")
	b.WriteString(active.Name)

	meta := compactCharacterMeta(active)
	if len(meta) > 0 {
		b.WriteString(" (")
		b.WriteString(strings.Join(meta, ", "))
		b.WriteString(")")
	}
	if persona := strings.TrimSpace(active.Persona); persona != "" {
		b.WriteString(" — ")
		b.WriteString(persona)
	}

	if len(library) > 0 {
		roster := make([]string, 0, len(library))
		for _, c := range library {
			if c.IsActive {
				roster = append(roster, c.Name+" (active)")
			} else {
				roster = append(roster, c.Name)
			}
		}
		b.WriteString("\navailable: ")
		b.WriteString(strings.Join(roster, ", "))
	}

	return b.String()
}

func formatAllCharactersInfo(library []runtime.CharacterConfig) string {
	lines := make([]string, 0, len(library))
	for _, c := range library {
		var b strings.Builder
		b.WriteString("- ")
		b.WriteString(c.Name)
		if c.IsActive {
			b.WriteString(" [active]")
		}
		if c.Slug != "" {
			b.WriteString(" (slug=")
			b.WriteString(c.Slug)
			b.WriteString(")")
		}
		if persona := strings.TrimSpace(c.Persona); persona != "" {
			b.WriteString(": ")
			b.WriteString(persona)
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n")
}

func formatSingleCharacterInfo(cfg runtime.CharacterConfig) string {
	var parts []string
	parts = append(parts, "name="+cfg.Name)
	if cfg.Slug != "" {
		parts = append(parts, "slug="+cfg.Slug)
	}
	if cfg.IsActive {
		parts = append(parts, "active=true")
	} else {
		parts = append(parts, "active=false")
	}
	expr := strings.TrimSpace(cfg.Expression)
	if expr == "" {
		expr = strings.TrimSpace(cfg.DefaultExpression)
	}
	if expr != "" {
		parts = append(parts, "expression="+expr)
	}
	if model := strings.TrimSpace(cfg.Model); model != "" {
		parts = append(parts, "model="+model)
	}

	var b strings.Builder
	b.WriteString(strings.Join(parts, " "))
	if persona := strings.TrimSpace(cfg.Persona); persona != "" {
		b.WriteString("\npersona=")
		b.WriteString(persona)
	}
	if greeting := strings.TrimSpace(cfg.Prompts["greeting"]); greeting != "" {
		b.WriteString("\ngreeting=")
		b.WriteString(greeting)
	}
	return b.String()
}

func compactCharacterMeta(cfg runtime.CharacterConfig) []string {
	var meta []string
	if cfg.Slug != "" {
		meta = append(meta, "slug="+cfg.Slug)
	}
	expr := strings.TrimSpace(cfg.Expression)
	if expr == "" {
		expr = strings.TrimSpace(cfg.DefaultExpression)
	}
	if expr != "" {
		meta = append(meta, "expression="+expr)
	}
	if model := strings.TrimSpace(cfg.Model); model != "" {
		meta = append(meta, "model="+model)
	}
	return meta
}

func extractCharacterQuery(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	for _, key := range []string{"character", "name", "slug", "id", "query", "input", "argument"} {
		if raw, ok := args[key]; ok && raw != nil {
			if val := strings.TrimSpace(fmt.Sprint(raw)); val != "" {
				return val
			}
		}
	}
	return ""
}

func findCharacterByQuery(chars []runtime.CharacterConfig, query string) (runtime.CharacterConfig, bool) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return runtime.CharacterConfig{}, false
	}

	// 1. Exact ID, slug, or case-insensitive name match.
	for _, c := range chars {
		if c.ID == trimmed || strings.EqualFold(c.Slug, trimmed) || strings.EqualFold(c.Name, trimmed) {
			return c, true
		}
	}

	// 2. Normalized alphanumeric match (e.g. "jarvis" matches "J.A.R.V.I.S.").
	needle := compactCharacterKey(trimmed)
	if needle == "" {
		return runtime.CharacterConfig{}, false
	}
	for _, c := range chars {
		if compactCharacterKey(c.Slug) == needle || compactCharacterKey(c.Name) == needle {
			return c, true
		}
	}

	// 3. Prefix or substring match on normalized slug or name.
	for _, c := range chars {
		slug := compactCharacterKey(c.Slug)
		name := compactCharacterKey(c.Name)
		if (len(needle) >= 3 && (strings.HasPrefix(slug, needle) || strings.HasPrefix(name, needle))) ||
			(len(slug) >= 3 && strings.Contains(needle, slug)) ||
			(len(name) >= 3 && strings.Contains(needle, name)) {
			return c, true
		}
	}

	return runtime.CharacterConfig{}, false
}

func compactCharacterKey(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
