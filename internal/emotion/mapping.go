package emotion

import (
	"context"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
)

// LabelScore represents a single raw classification label and its probability score.
type LabelScore struct {
	Label string
	Score float32
}

// goEmotionsMap maps the 28 GoEmotions dataset labels onto Jorogumo's 16 supported emotions.
// "neutral" is intentionally omitted so factual/neutral replies fall back cleanly to idle.
var goEmotionsMap = map[string]string{
	"joy":            hardware.ExpressionHappy,
	"approval":       hardware.ExpressionHappy,
	"optimism":       hardware.ExpressionHappy,
	"relief":         hardware.ExpressionHappy,
	"admiration":     hardware.ExpressionHappy,
	"excitement":     hardware.ExpressionExcited,
	"amusement":      hardware.ExpressionLaughing,
	"love":           hardware.ExpressionLove,
	"caring":         hardware.ExpressionLove,
	"gratitude":      hardware.ExpressionLove,
	"desire":         hardware.ExpressionLove,
	"pride":          hardware.ExpressionProud,
	"embarrassment":  hardware.ExpressionShy,
	"curiosity":      hardware.ExpressionCurious,
	"confusion":      hardware.ExpressionConfused,
	"disapproval":    hardware.ExpressionSkeptical,
	"surprise":       hardware.ExpressionSurprised,
	"realization":    hardware.ExpressionSurprised,
	"fear":           hardware.ExpressionScared,
	"nervousness":    hardware.ExpressionScared,
	"sadness":        hardware.ExpressionSad,
	"grief":          hardware.ExpressionSad,
	"disappointment": hardware.ExpressionSad,
	"remorse":        hardware.ExpressionSad,
	"anger":          hardware.ExpressionAngry,
	"annoyance":      hardware.ExpressionAngry,
	"disgust":        hardware.ExpressionAngry,
}

// MapGoEmotionLabel translates a GoEmotions label into a Jorogumo expression ID.
// Returns an empty string for "neutral" or unknown labels.
func MapGoEmotionLabel(label string) string {
	return goEmotionsMap[strings.ToLower(strings.TrimSpace(label))]
}

// SelectExpression picks the highest-scoring non-neutral emotion meeting threshold.
// Returns ("", "neutral", neutralScore) when no mapped emotion crosses threshold.
func SelectExpression(scores []LabelScore, threshold float32) (expression string, rawLabel string, score float32) {
	var bestExpr string
	var bestLabel string
	var bestScore float32
	var neutralScore float32

	for _, s := range scores {
		key := strings.ToLower(strings.TrimSpace(s.Label))
		if key == "neutral" {
			neutralScore = s.Score
			continue
		}
		mapped := goEmotionsMap[key]
		if mapped == "" {
			continue
		}
		if s.Score > bestScore {
			bestExpr = mapped
			bestLabel = key
			bestScore = s.Score
		}
	}

	if bestExpr != "" && bestScore >= threshold {
		return bestExpr, bestLabel, bestScore
	}

	return "", "neutral", neutralScore
}

// HeuristicDetector is a fast, zero-dependency fallback detector used while the ONNX model loads or is disabled.
type HeuristicDetector struct{}

// CreateHeuristicDetector returns a lightweight rule-based emotion detector.
func CreateHeuristicDetector() *HeuristicDetector {
	return &HeuristicDetector{}
}

// Detect classifies text using lightweight keyword and punctuation cues.
func (d *HeuristicDetector) Detect(_ context.Context, text string) Result {
	return DetectHeuristic(text)
}

// Ready always reports true for the in-process heuristic detector.
func (d *HeuristicDetector) Ready() bool {
	return true
}

// Close is a no-op for HeuristicDetector.
func (d *HeuristicDetector) Close() error {
	return nil
}

// DetectHeuristic maps obvious lexical and punctuation cues to a supported Jorogumo expression.
func DetectHeuristic(text string) Result {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return Result{Expression: hardware.ExpressionIdle, Label: "neutral", Source: SourceHeuristic}
	}

	lower := strings.ToLower(trimmed)
	var expr string

	switch {
	case containsAny(lower, "sleepy", "tired", "goodnight", "good night", "nap", "yawn", "bedtime"):
		expr = hardware.ExpressionSleepy
	case containsAny(lower, "bored", "boring", "meh", "dull", "yawning"):
		expr = hardware.ExpressionBored
	case containsAny(lower, "wink", "cheeky", "playful", "tease", "silly", "prank", ";)"):
		expr = hardware.ExpressionPlayful
	case containsAny(lower, "love", "heart", "adore", "thank you", "thanks", "appreciate"):
		expr = hardware.ExpressionLove
	case containsAny(lower, "angry", "furious", "mad", "annoyed", "hate", "outraged"):
		expr = hardware.ExpressionAngry
	case containsAny(lower, "scared", "afraid", "spooky", "terrify", "creepy", "ghost", "nervous", "fear"):
		expr = hardware.ExpressionScared
	case containsAny(lower, "sad", "sorry", "terrible", "cry", "miss you", "unhappy", "disappointed"):
		expr = hardware.ExpressionSad
	case containsAny(lower, "surpris", "whoa", "wow", "omg", "shock", "no way", "what?!"):
		expr = hardware.ExpressionSurprised
	case containsAny(lower, "confus", "huh", "don't understand", "not sure how", "what do you mean"):
		expr = hardware.ExpressionConfused
	case containsAny(lower, "skeptic", "doubt", "suspicious", "really?", "sure about that"):
		expr = hardware.ExpressionSkeptical
	case containsAny(lower, "haha", "hehe", "lol", "lmao", "funny", "hilarious", "joke"):
		expr = hardware.ExpressionLaughing
	case containsAny(lower, "excited", "amaze", "woohoo", "can't wait", "thrilled", "epic"):
		expr = hardware.ExpressionExcited
	case containsAny(lower, "proud", "nailed it", "accomplished", "victory", "champion"):
		expr = hardware.ExpressionProud
	case containsAny(lower, "shy", "blush", "embarrass", "aww", "flatter"):
		expr = hardware.ExpressionShy
	case containsAny(lower, "happy", "great", "awesome", "yay", "good job", "glad", "wonderful"):
		expr = hardware.ExpressionHappy
	case strings.HasSuffix(lower, "?"):
		expr = hardware.ExpressionCurious
	default:
		return Result{Expression: hardware.ExpressionIdle, Label: "neutral", Source: SourceHeuristic}
	}

	return Result{
		Expression: expr,
		Label:      expr,
		Score:      0.5,
		Source:     SourceHeuristic,
	}
}

func containsAny(s string, keywords ...string) bool {
	for _, kw := range keywords {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}
