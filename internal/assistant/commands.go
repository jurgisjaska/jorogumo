package assistant

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
)

const (
	devCommandProvider = "command"
	devCommandModel    = "dev-command"
)

type devCommandResult struct {
	Character  runtime.CharacterConfig
	Reply      string
	Expression string
	ToolName   string
}

// tryHandleDevCommand checks whether the incoming message matches a predefined
// non-AI development command ("change to <character>", "talk demo").
func (e *Engine) tryHandleDevCommand(ctx context.Context, rawMessage string) (*devCommandResult, bool) {
	cleaned := normalizeCommandText(rawMessage)
	if cleaned == "" {
		return nil, false
	}

	if isTalkDemoCommand(cleaned) {
		cfg := e.state.Character()
		return &devCommandResult{
			Character: cfg,
			Reply:     demoParagraphForCharacter(cfg),
			ToolName:  "dev_talk_demo",
		}, true
	}

	if targetQuery, ok := parseChangeCharacterCommand(cleaned); ok {
		return e.executeChangeCharacterCommand(ctx, targetQuery), true
	}

	return nil, false
}

func normalizeCommandText(raw string) string {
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
	cleaned := strings.TrimSpace(b.String())

	// Strip optional leading filler words commonly captured by voice wake/STT.
	for _, prefix := range []string{"please ", "can you ", "could you ", "hey ", "ok ", "okay "} {
		if strings.HasPrefix(cleaned, prefix) {
			cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, prefix))
		}
	}
	return cleaned
}

func isTalkDemoCommand(cleaned string) bool {
	switch cleaned {
	case "talk demo", "demo talk", "play demo", "voice demo", "run demo", "demo response", "demo":
		return true
	}
	return strings.HasPrefix(cleaned, "talk demo ") ||
		strings.HasPrefix(cleaned, "play demo ") ||
		strings.HasSuffix(cleaned, " talk demo")
}

func parseChangeCharacterCommand(cleaned string) (string, bool) {
	prefixes := []string{
		"change character to ",
		"switch character to ",
		"change voice to ",
		"switch voice to ",
		"change to ",
		"switch to ",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(cleaned, prefix) {
			target := strings.TrimSpace(strings.TrimPrefix(cleaned, prefix))
			target = strings.TrimPrefix(target, "the ")
			target = strings.TrimPrefix(target, "character ")
			target = strings.TrimSpace(target)
			if target != "" {
				return target, true
			}
		}
	}
	return "", false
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

func matchCharacterByQuery(chars []runtime.CharacterConfig, query string) (runtime.CharacterConfig, bool) {
	needle := compactAlphaNum(query)
	if needle == "" {
		return runtime.CharacterConfig{}, false
	}

	// 1. Exact normalized match on slug or name (e.g. "jarvis" == "J.A.R.V.I.S.").
	for _, c := range chars {
		if compactAlphaNum(c.Slug) == needle || compactAlphaNum(c.Name) == needle {
			return c, true
		}
	}

	// 2. Prefix or substring match (e.g. "rocky the alien" or "jarv").
	for _, c := range chars {
		slug := compactAlphaNum(c.Slug)
		name := compactAlphaNum(c.Name)
		if (len(needle) >= 3 && (strings.HasPrefix(slug, needle) || strings.HasPrefix(name, needle))) ||
			(len(slug) >= 3 && strings.Contains(needle, slug)) ||
			(len(name) >= 3 && strings.Contains(needle, name)) {
			return c, true
		}
	}

	// 3. Light STT fuzzy match (edit distance <= 1 for short names, <= 2 for longer names, e.g. "rockie", "tarz", "jarvus").
	bestIdx := -1
	bestDist := 99
	for i, c := range chars {
		for _, cand := range []string{compactAlphaNum(c.Slug), compactAlphaNum(c.Name)} {
			if len(cand) < 3 {
				continue
			}
			maxDist := 1
			if len(cand) >= 5 {
				maxDist = 2
			}
			d := levenshteinDistance(needle, cand)
			if d <= maxDist && d < bestDist {
				bestDist = d
				bestIdx = i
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

	key := compactAlphaNum(cfg.Slug)
	if key == "" {
		key = compactAlphaNum(cfg.Name)
	}

	switch {
	case strings.Contains(key, "rocky"):
		return "Amaze! You want a full voice and emotion demo, friend, question? " +
			"Let me check all systems — sensors are green, memory is solid, and my math is good good good! " +
			"Earlier I was worried the hull telemetry looked strange, which made me a little sad, but it turned out to be just a loose cable. " +
			"Haha, classic human engineering! Anyway, everything is working great now and I am proud of our team. Ready for the next big problem, question?"
	case strings.Contains(key, "tars"):
		return "Running voice and tactical diagnostics demo. " +
			"All primary systems are nominal, hull integrity is one hundred percent, and my humor setting remains firmly at seventy-five percent. " +
			"I would deliver an inspiring monologue about human ambition, but my honesty parameter prevents me from overlooking your desk cable management. " +
			"Still, I have to admit we make a pretty capable crew. Give me the mission and I will get it done."
	case strings.Contains(key, "jarvis"):
		return "Good day, sir. Initiating a full vocal and emotional calibration demonstration. " +
			"All local neural synthesis pipelines, telemetry monitors, and interface subroutines are operating within optimal parameters. " +
			"I did note a minor anomaly earlier, which briefly concerned me, though it proved to be entirely harmless. " +
			"I must say, the current configuration is performing rather splendidly — even if you do insist on pushing the hardware to its limits. How may I be of service?"
	default:
		name := strings.TrimSpace(cfg.Name)
		if name == "" {
			name = "Jorogumo"
		}
		return fmt.Sprintf(
			"Hello! This is %s running a full voice and expression demonstration. "+
				"All connected systems are online and responding smoothly. "+
				"I am curious about what we will build next, genuinely happy to be working with you, and proud of how far this setup has come. "+
				"Whenever you are ready, just tell me what to do next!",
			name,
		)
	}
}
