package emotion

import (
	"context"
	"testing"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyProfileAndDetectSegmentsWithProfile(t *testing.T) {
	t.Run("disabled profile locks segments to baseline expression", func(t *testing.T) {
		profile := Profile{
			Enabled:           false,
			DefaultExpression: hardware.ExpressionSkeptical,
			NeutralToDefault:  true,
		}
		segments, finalRes := DetectSegmentsWithProfile(context.Background(), CreateHeuristicDetector(), "I love this! Haha amazing!", profile)
		require.Len(t, segments, 2)
		assert.Equal(t, hardware.ExpressionSkeptical, segments[0].Result.Expression)
		assert.Equal(t, hardware.ExpressionSkeptical, segments[1].Result.Expression)
		assert.Equal(t, hardware.ExpressionSkeptical, finalRes.Expression)
	})

	t.Run("tars deadpan profile remaps mushy emotions and suppresses low-score cues", func(t *testing.T) {
		tars := Profile{
			Enabled:           true,
			Expressiveness:    0.25,
			DefaultExpression: hardware.ExpressionSkeptical,
			NeutralToDefault:  true,
			Remap: map[string]string{
				hardware.ExpressionLove:    hardware.ExpressionPlayful,
				hardware.ExpressionExcited: hardware.ExpressionProud,
			},
		}

		// Low-confidence ONNX joy stays deadpan skeptical.
		mild := ApplyProfile(Result{Expression: hardware.ExpressionHappy, Label: "joy", Score: 0.30, Source: SourceONNX}, tars)
		assert.Equal(t, hardware.ExpressionSkeptical, mild.Expression)

		// Strong love cue remaps to playful.
		remapped := ApplyProfile(Result{Expression: hardware.ExpressionLove, Label: "love", Score: 0.82, Source: SourceONNX}, tars)
		assert.Equal(t, hardware.ExpressionPlayful, remapped.Expression)

		// Neutral sentence settles on skeptical instead of idle.
		neutral := ApplyProfile(Result{Expression: hardware.ExpressionIdle, Label: "neutral", Score: 0.90, Source: SourceONNX}, tars)
		assert.Equal(t, hardware.ExpressionSkeptical, neutral.Expression)
	})

	t.Run("rocky high-expressiveness profile reacts to subtle ONNX scores", func(t *testing.T) {
		rocky := Profile{
			Enabled:           true,
			Expressiveness:    0.90,
			DefaultExpression: hardware.ExpressionCurious,
			NeutralToDefault:  true,
		}
		subtle := ApplyProfile(Result{Expression: hardware.ExpressionExcited, Label: "excitement", Score: 0.22, Source: SourceONNX}, rocky)
		assert.Equal(t, hardware.ExpressionExcited, subtle.Expression)

		neutral := ApplyProfile(Result{Expression: hardware.ExpressionIdle, Label: "neutral", Score: 0.85, Source: SourceONNX}, rocky)
		assert.Equal(t, hardware.ExpressionCurious, neutral.Expression)
	})
}
