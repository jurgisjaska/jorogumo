package emotion

import (
	"context"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
)

// Profile shapes how raw emotion classifications map onto a specific character's personality.
type Profile struct {
	Enabled           bool
	Expressiveness    float64
	DefaultExpression string
	NeutralToDefault  bool
	Remap             map[string]string
}

// DefaultProfile returns a balanced, unmodified emotion profile.
func DefaultProfile() Profile {
	return Profile{
		Enabled:           true,
		Expressiveness:    0.55,
		DefaultExpression: hardware.ExpressionIdle,
		NeutralToDefault:  false,
	}
}

func clampExpressiveness(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// MinScoreForExpressiveness converts a character's 0..1 expressiveness into a confidence threshold.
// Lower expressiveness (stoic/deadpan) requires stronger emotion scores to change expression.
func MinScoreForExpressiveness(expressiveness float64) float32 {
	e := clampExpressiveness(expressiveness)
	return float32(0.60 - 0.50*e)
}

// BaselineExpression returns the character's resting expression for neutral or suppressed lines.
func (p Profile) BaselineExpression() string {
	if p.NeutralToDefault && strings.TrimSpace(p.DefaultExpression) != "" {
		return hardware.NormalizeExpression(p.DefaultExpression)
	}
	return hardware.ExpressionIdle
}

// ApplyProfile adapts a raw emotion Result using a character's expressiveness, baseline, and remap rules.
func ApplyProfile(res Result, profile Profile) Result {
	baseline := profile.BaselineExpression()
	if !profile.Enabled {
		res.Expression = baseline
		res.Label = "disabled"
		return res
	}

	expr := hardware.NormalizeExpression(res.Expression)
	minScore := MinScoreForExpressiveness(profile.Expressiveness)
	isNeutral := expr == hardware.ExpressionIdle || strings.EqualFold(strings.TrimSpace(res.Label), "neutral")
	belowThreshold := res.Score > 0 && res.Score < minScore

	if isNeutral || belowThreshold {
		res.Expression = baseline
		return res
	}

	if len(profile.Remap) > 0 {
		if mapped, ok := profile.Remap[expr]; ok && hardware.IsSupportedExpression(mapped) {
			expr = hardware.NormalizeExpression(mapped)
		}
	}

	res.Expression = expr
	return res
}

// DetectSegmentsWithProfile splits text into spoken segments, classifies each with detector,
// and shapes every segment through the character's emotion Profile.
func DetectSegmentsWithProfile(ctx context.Context, detector Detector, text string, profile Profile) ([]SegmentResult, Result) {
	parts := SplitSegments(text)
	if len(parts) == 0 {
		base := Result{
			Expression: profile.BaselineExpression(),
			Label:      "neutral",
			Source:     SourceHeuristic,
		}
		return nil, base
	}

	if !profile.Enabled {
		baseline := profile.BaselineExpression()
		results := make([]SegmentResult, 0, len(parts))
		for _, part := range parts {
			results = append(results, SegmentResult{
				Text: part,
				Result: Result{
					Expression: baseline,
					Label:      "disabled",
					Source:     SourceHeuristic,
				},
			})
		}
		return results, results[len(results)-1].Result
	}

	rawSegments, _ := DetectSegments(ctx, detector, text)
	shaped := make([]SegmentResult, 0, len(rawSegments))
	for _, seg := range rawSegments {
		shaped = append(shaped, SegmentResult{
			Text:   seg.Text,
			Result: ApplyProfile(seg.Result, profile),
		})
	}
	return shaped, shaped[len(shaped)-1].Result
}
