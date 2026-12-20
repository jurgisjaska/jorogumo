package assistant

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/jurgisjaska/jorogumo/internal/commands"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
)

const (
	devCommandProvider = "command"
	devCommandModel    = "dev-command"
)

type devCommandResult struct {
	Character      runtime.CharacterConfig
	Reply          string
	Expression     string
	ToolName       string
	Silent         bool
	EndSession     bool
	ExpectFollowUp *bool
}

// IsStopConversationCommand reports whether the spoken or typed message explicitly asks
// to stop listening and end the current conversation.
func IsStopConversationCommand(rawMessage string) bool {
	return isStopConversationCommand(normalizeCommandText(rawMessage))
}

// EndsWithQuestion reports whether a reply ends with a question mark (ignoring trailing quotes or brackets).
func EndsWithQuestion(text string) bool {
	trimmed := strings.TrimSpace(text)
	trimmed = strings.TrimRight(trimmed, "\"'”’)]} \t\r\n")
	return strings.HasSuffix(trimmed, "?") || strings.HasSuffix(trimmed, "？")
}

// tryHandleDevCommand checks whether the incoming message matches an enabled instant
// pre-LLM command in the command registry ("stop", "play demo", "change to <character>", or custom commands).
func (e *Engine) tryHandleDevCommand(ctx context.Context, rawMessage string) (*devCommandResult, bool) {
	if e.commands == nil {
		e.commands = commands.CreateDefaultRegistry()
	}

	active := e.state.Character()
	aliases := characterSpeechAddressAliases(active)
	match, ok := e.commands.Match(rawMessage, aliases)
	if !ok || match.Command == nil {
		return nil, false
	}

	cmd := match.Command
	switch cmd.ActionType {
	case commands.ActionStopConversation:
		e.state.StopSpeech()
		noFollowUp := false
		return &devCommandResult{
			Character:      active,
			Reply:          "",
			Expression:     hardware.ExpressionIdle,
			ToolName:       "dev_stop_conversation",
			Silent:         true,
			EndSession:     true,
			ExpectFollowUp: &noFollowUp,
		}, true

	case commands.ActionPlayDemo:
		reply := strings.TrimSpace(cmd.ReplyTemplate)
		if reply == "" {
			reply = demoParagraphForCharacter(active)
		}
		return &devCommandResult{
			Character: active,
			Reply:     reply,
			ToolName:  "dev_talk_demo",
		}, true

	case commands.ActionSwitchCharacter:
		targetQuery := cleanSwitchTargetQuery(match.Argument)
		if targetQuery == "" {
			return nil, false
		}
		return e.executeChangeCharacterCommand(ctx, targetQuery), true

	case commands.ActionSpeak:
		reply := strings.ReplaceAll(cmd.ReplyTemplate, "{{argument}}", match.Argument)
		reply = strings.TrimSpace(reply)
		return &devCommandResult{
			Character:  active,
			Reply:      reply,
			Expression: cmd.TargetExpression,
			ToolName:   "cmd_" + cmd.Name,
		}, true

	case commands.ActionSetExpression:
		expr := hardware.NormalizeExpression(cmd.TargetExpression)
		reply := strings.TrimSpace(strings.ReplaceAll(cmd.ReplyTemplate, "{{argument}}", match.Argument))
		return &devCommandResult{
			Character:  active,
			Reply:      reply,
			Expression: expr,
			ToolName:   "cmd_" + cmd.Name,
			Silent:     reply == "",
		}, true

	case commands.ActionRunTool:
		if e.tools == nil {
			return &devCommandResult{
				Character:  active,
				Reply:      fmt.Sprintf("Tool %s is unavailable.", cmd.TargetToolName),
				Expression: hardware.ExpressionSad,
				ToolName:   cmd.TargetToolName,
			}, true
		}
		var args map[string]any
		if strings.TrimSpace(match.Argument) != "" {
			args = map[string]any{"input": match.Argument, "argument": match.Argument}
		}
		out, err := e.tools.Execute(ctx, cmd.TargetToolName, args)
		if err != nil {
			return &devCommandResult{
				Character:  active,
				Reply:      fmt.Sprintf("Command %s failed: %v", cmd.DisplayName, err),
				Expression: hardware.ExpressionSad,
				ToolName:   cmd.TargetToolName,
			}, true
		}
		reply := out
		if tmpl := strings.TrimSpace(cmd.ReplyTemplate); tmpl != "" {
			reply = strings.ReplaceAll(tmpl, "{{output}}", out)
			reply = strings.ReplaceAll(reply, "{{argument}}", match.Argument)
		}
		return &devCommandResult{
			Character:  active,
			Reply:      reply,
			Expression: cmd.TargetExpression,
			ToolName:   cmd.TargetToolName,
		}, true
	}

	return nil, false
}

func normalizeCommandText(raw string) string {
	return commands.NormalizeText(raw)
}

func isStopConversationCommand(cleaned string) bool {
	switch cleaned {
	case "stop",
		"stop listening",
		"stop talking",
		"stop speaking",
		"stop conversation",
		"stop the conversation",
		"end conversation",
		"end the conversation",
		"cancel":
		return true
	}
	return false
}

func (e *Engine) executeChangeCharacterCommand(ctx context.Context, targetQuery string) *devCommandResult {
	allChars := e.state.Characters()
	matched, found := matchCharacterByQuery(allChars, targetQuery)
	if !found {
		names := make([]string, 0, len(allChars))
		for _, c := range allChars {
			names = append(names, c.Name)
		}
		reply := fmt.Sprintf("I could not find a character named %q. Available characters are: %s.", targetQuery, formatNameList(names))
		return &devCommandResult{
			Character:  e.state.Character(),
			Reply:      reply,
			Expression: hardware.ExpressionConfused,
			ToolName:   "dev_change_character",
		}
	}

	var active runtime.CharacterConfig
	var err error
	if e.characterActivator != nil {
		active, err = e.characterActivator(ctx, matched.ID)
	} else {
		active, err = e.state.ActivateCharacter(matched.ID)
	}
	if err != nil {
		return &devCommandResult{
			Character:  e.state.Character(),
			Reply:      fmt.Sprintf("Failed switching to %s.", matched.Name),
			Expression: hardware.ExpressionSad,
			ToolName:   "dev_change_character",
		}
	}

	greeting := strings.TrimSpace(active.Prompts["greeting"])
	if greeting == "" {
		greeting = fmt.Sprintf("%s online and ready.", active.Name)
	}

	return &devCommandResult{
		Character: active,
		Reply:     greeting,
		ToolName:  "dev_change_character",
	}
}

func compactAlphaNum(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var knownCharacterSTTAliases = map[string][]string{
	"rocky":  {"rockie", "roki", "roky", "rocki", "raqui", "raki", "roccy", "rokie", "rokey", "rockey"},
	"tars":   {"taurus", "tarus", "tauras", "tarrus", "tarz", "tares", "tarse", "taras", "torres", "tors", "tours", "tarez", "tarrs", "tarsus", "tarsis", "dars"},
	"jarvis": {"jarves", "jarvus", "jarviss", "gervis", "charvis", "jarbas", "jarvas", "jarvish"},
}

func characterSpeechAddressAliases(cfg runtime.CharacterConfig) []string {
	aliases := []string{cfg.Name, cfg.Slug}
	for _, key := range []string{compactAlphaNum(cfg.Slug), compactAlphaNum(cfg.Name)} {
		if key == "" {
			continue
		}
		if extra, ok := knownCharacterSTTAliases[key]; ok {
			aliases = append(aliases, extra...)
			break
		}
	}
	return aliases
}

func cleanSwitchTargetQuery(raw string) string {
	cleaned := strings.TrimSpace(strings.ToLower(raw))
	for {
		before := cleaned
		for _, prefix := range []string{"the ", "character ", "voice ", "back to ", "over to ", "to "} {
			if strings.HasPrefix(cleaned, prefix) {
				cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, prefix))
			}
		}
		for _, suffix := range []string{" please", " now", " character", " voice", " mode", " for me"} {
			if strings.HasSuffix(cleaned, suffix) {
				cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, suffix))
			}
		}
		if cleaned == before {
			break
		}
	}
	return cleaned
}

func consonantSkeleton(compact string) string {
	if compact == "" {
		return ""
	}
	var b strings.Builder
	var prev rune
	for i, r := range compact {
		isVowel := r == 'a' || r == 'e' || r == 'i' || r == 'o' || r == 'u' || r == 'y'
		if i == 0 || !isVowel {
			if r != prev {
				b.WriteRune(r)
				prev = r
			}
		}
	}
	return b.String()
}

func samePhoneticInitial(a, b rune) bool {
	if a == b {
		return true
	}
	return (a == 't' && b == 'd') || (a == 'd' && b == 't') ||
		(a == 'c' && b == 'k') || (a == 'k' && b == 'c') ||
		(a == 'j' && b == 'g') || (a == 'g' && b == 'j')
}

func matchCharacterByQuery(chars []runtime.CharacterConfig, query string) (runtime.CharacterConfig, bool) {
	cleaned := cleanSwitchTargetQuery(query)
	needle := compactAlphaNum(cleaned)
	if needle == "" {
		return runtime.CharacterConfig{}, false
	}

	rawWords := strings.Fields(cleaned)
	words := make([]string, 0, len(rawWords))
	for _, w := range rawWords {
		if cw := compactAlphaNum(w); cw != "" {
			words = append(words, cw)
		}
	}

	// 1. Exact normalized match on slug or name (e.g. "jarvis" == "J.A.R.V.I.S.").
	for _, c := range chars {
		if compactAlphaNum(c.Slug) == needle || compactAlphaNum(c.Name) == needle {
			return c, true
		}
	}

	// 2. Known STT/phonetic alias match (e.g. "taurus" / "torres" -> "TARS", "jarvus" -> "J.A.R.V.I.S.").
	for _, c := range chars {
		for _, key := range []string{compactAlphaNum(c.Slug), compactAlphaNum(c.Name)} {
			aliases, ok := knownCharacterSTTAliases[key]
			if !ok {
				continue
			}
			for _, alias := range aliases {
				if needle == alias {
					return c, true
				}
				for _, w := range words {
					if w == alias {
						return c, true
					}
				}
			}
		}
	}

	// 3. Prefix or substring match (e.g. "rocky the alien" or "jarv").
	for _, c := range chars {
		slug := compactAlphaNum(c.Slug)
		name := compactAlphaNum(c.Name)
		if (len(needle) >= 3 && (strings.HasPrefix(slug, needle) || strings.HasPrefix(name, needle))) ||
			(len(slug) >= 3 && strings.Contains(needle, slug)) ||
			(len(name) >= 3 && strings.Contains(needle, name)) {
			return c, true
		}
	}

	probeTokens := make([]string, 0, len(words)+1)
	probeTokens = append(probeTokens, needle)
	for _, w := range words {
		if w != needle {
			probeTokens = append(probeTokens, w)
		}
	}

	// 4. Phonetic consonant-skeleton match (e.g. "taurus" -> "trs" == "tars" -> "trs").
	bestPhoneticIdx := -1
	bestPhoneticDist := 99
	for _, tok := range probeTokens {
		if len(tok) < 3 {
			continue
		}
		tokSkel := consonantSkeleton(tok)
		if len(tokSkel) < 3 {
			continue
		}
		tokFirst := []rune(tok)[0]
		for i, c := range chars {
			for _, cand := range []string{compactAlphaNum(c.Slug), compactAlphaNum(c.Name)} {
				if len(cand) < 3 {
					continue
				}
				if !samePhoneticInitial(tokFirst, []rune(cand)[0]) {
					continue
				}
				if consonantSkeleton(cand) != tokSkel {
					continue
				}
				d := levenshteinDistance(tok, cand)
				if d <= 3 && d < bestPhoneticDist {
					bestPhoneticDist = d
					bestPhoneticIdx = i
				}
			}
		}
	}
	if bestPhoneticIdx != -1 {
		return chars[bestPhoneticIdx], true
	}

	// 5. Light STT fuzzy match (edit distance <= 1 for short names, <= 2 for longer names, e.g. "rockie", "tarz", "jarvus").
	bestIdx := -1
	bestDist := 99
	for _, tok := range probeTokens {
		if len(tok) < 3 {
			continue
		}
		for i, c := range chars {
			for _, cand := range []string{compactAlphaNum(c.Slug), compactAlphaNum(c.Name)} {
				if len(cand) < 3 {
					continue
				}
				maxDist := 1
				if len(cand) >= 5 {
					maxDist = 2
				}
				d := levenshteinDistance(tok, cand)
				if d <= maxDist && d < bestDist {
					bestDist = d
					bestIdx = i
				}
			}
		}
	}
	if bestIdx != -1 {
		return chars[bestIdx], true
	}

	return runtime.CharacterConfig{}, false
}

func levenshteinDistance(a, b string) int {
	ar := []rune(a)
	br := []rune(b)
	if len(ar) == 0 {
		return len(br)
	}
	if len(br) == 0 {
		return len(ar)
	}

	prev := make([]int, len(br)+1)
	curr := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		curr[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = min(del, min(ins, sub))
		}
		prev, curr = curr, prev
	}
	return prev[len(br)]
}

func formatNameList(names []string) string {
	switch len(names) {
	case 0:
		return "none"
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	default:
		return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
	}
}

func demoParagraphForCharacter(cfg runtime.CharacterConfig) string {
	if custom := strings.TrimSpace(cfg.Prompts["demo"]); custom != "" {
		return custom
	}
	if greeting := strings.TrimSpace(cfg.Prompts["greeting"]); greeting != "" {
		return greeting
	}
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		name = "Jorogumo"
	}
	return fmt.Sprintf("Hello! This is %s. Add a custom demo script in Character Library to customize this demo.", name)
}
