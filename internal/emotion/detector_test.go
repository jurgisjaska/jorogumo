package emotion

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapGoEmotionLabel(t *testing.T) {
	all28 := []string{
		"admiration", "amusement", "anger", "annoyance", "approval", "caring",
		"confusion", "curiosity", "desire", "disappointment", "disapproval",
		"disgust", "embarrassment", "excitement", "fear", "gratitude", "grief",
		"joy", "love", "nervousness", "optimism", "pride", "realization",
		"relief", "remorse", "sadness", "surprise", "neutral",
	}

	for _, label := range all28 {
		t.Run(label, func(t *testing.T) {
			mapped := MapGoEmotionLabel(label)
			if label == "neutral" {
				assert.Empty(t, mapped)
				return
			}
			assert.NotEmpty(t, mapped)
			assert.True(t, hardware.IsSupportedExpression(mapped), "mapped expression %q should be supported", mapped)
		})
	}
}

func TestSelectExpression(t *testing.T) {
	tests := []struct {
		name      string
		scores    []LabelScore
		threshold float32
		wantExpr  string
		wantLabel string
	}{
		{
			name: "picks highest scoring non-neutral emotion",
			scores: []LabelScore{
				{Label: "neutral", Score: 0.40},
				{Label: "amusement", Score: 0.55},
				{Label: "joy", Score: 0.30},
			},
			threshold: 0.18,
			wantExpr:  hardware.ExpressionLaughing,
			wantLabel: "amusement",
		},
		{
			name: "returns neutral when all emotions are below threshold",
			scores: []LabelScore{
				{Label: "neutral", Score: 0.62},
				{Label: "realization", Score: 0.12},
				{Label: "approval", Score: 0.08},
			},
			threshold: 0.18,
			wantExpr:  "",
			wantLabel: "neutral",
		},
		{
			name: "maps disapproval to skeptical",
			scores: []LabelScore{
				{Label: "disapproval", Score: 0.34},
				{Label: "curiosity", Score: 0.15},
			},
			threshold: 0.20,
			wantExpr:  hardware.ExpressionSkeptical,
			wantLabel: "disapproval",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expr, label, _ := SelectExpression(tt.scores, tt.threshold)
			assert.Equal(t, tt.wantExpr, expr)
			assert.Equal(t, tt.wantLabel, label)
		})
	}
}

func TestDetectHeuristic(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "blank returns idle", text: "   ", want: hardware.ExpressionIdle},
		{name: "factual statement returns idle", text: "The current UTC time is 15:04:05.", want: hardware.ExpressionIdle},
		{name: "question returns curious", text: "Should we check the sensors?", want: hardware.ExpressionCurious},
		{name: "laughing cue", text: "Hahaha that was hilarious!", want: hardware.ExpressionLaughing},
		{name: "sleepy cue", text: "Time for a quick nap, goodnight.", want: hardware.ExpressionSleepy},
		{name: "bored cue", text: "Meh, this is boring.", want: hardware.ExpressionBored},
		{name: "playful cue", text: "Just being cheeky ;)", want: hardware.ExpressionPlayful},
		{name: "scared cue", text: "Something spooky is out there!", want: hardware.ExpressionScared},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := DetectHeuristic(tt.text)
			assert.Equal(t, tt.want, res.Expression)
			assert.Equal(t, SourceHeuristic, res.Source)
		})
	}
}

func TestHugotDetectorFallbackAndCachedModel(t *testing.T) {
	t.Run("falls back to heuristic before model is loaded", func(t *testing.T) {
		detector := CreateHugotDetector(Config{Enabled: false})
		defer func() { _ = detector.Close() }()

		assert.False(t, detector.Ready())
		res := detector.Detect(context.Background(), "Hahaha that joke is hilarious!")
		assert.Equal(t, hardware.ExpressionLaughing, res.Expression)
		assert.Equal(t, SourceHeuristic, res.Source)
	})

	t.Run("runs pure-Go ONNX inference when cached model is present", func(t *testing.T) {
		cachedDir := filepath.Join("..", "..", DefaultModelDir, "Cohee_distilbert-base-uncased-go-emotions-onnx")
		if !hasLocalModelFiles(cachedDir) {
			t.Skip("cached ONNX GoEmotions model not present on disk")
		}

		detector := CreateHugotDetector(Config{
			Enabled:  true,
			Model:    cachedDir,
			ModelDir: filepath.Join("..", "..", DefaultModelDir),
		})
		defer func() { _ = detector.Close() }()

		require.NoError(t, detector.Load(context.Background()))
		assert.True(t, detector.Ready())

		cases := []struct {
			text       string
			wantExpr   string
			wantSource string
		}{
			{text: "Amaze! Everything is working so well, I am thrilled!", wantExpr: hardware.ExpressionExcited, wantSource: SourceONNX},
			{text: "Hahaha that was the funniest thing I have heard all day!", wantExpr: hardware.ExpressionLaughing, wantSource: SourceONNX},
			{text: "I am so sorry that happened, I really feel terrible about it.", wantExpr: hardware.ExpressionSad, wantSource: SourceONNX},
			{text: "That makes me furious, stop breaking the build!", wantExpr: hardware.ExpressionAngry, wantSource: SourceONNX},
			{text: "Oh no, something spooky is moving in the dark, I'm scared.", wantExpr: hardware.ExpressionScared, wantSource: SourceONNX},
			{text: "I'm really proud of what we accomplished together today.", wantExpr: hardware.ExpressionProud, wantSource: SourceONNX},
			{text: "The current UTC time is 15:04:05.", wantExpr: hardware.ExpressionIdle, wantSource: SourceONNX},
		}

		for _, tc := range cases {
			res := detector.Detect(context.Background(), tc.text)
			assert.Equal(t, tc.wantExpr, res.Expression, "text=%q label=%q score=%.2f", tc.text, res.Label, res.Score)
			assert.Equal(t, tc.wantSource, res.Source, "text=%q", tc.text)
		}

		// Multi-sentence detection changes emotion mid-speech.
		segs, finalRes := DetectSegments(
			context.Background(),
			detector,
			"Oh no, something spooky is moving in the dark, I'm scared! Hahaha wait, that was hilarious! I'm really proud of what we accomplished today.",
		)
		require.Len(t, segs, 3)
		assert.Equal(t, hardware.ExpressionScared, segs[0].Result.Expression)
		assert.Equal(t, hardware.ExpressionLaughing, segs[1].Result.Expression)
		assert.Equal(t, hardware.ExpressionProud, segs[2].Result.Expression)
		assert.Equal(t, hardware.ExpressionProud, finalRes.Expression)
	})
}

func TestSplitSegmentsAndDetectSegments(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "splits multiple sentences preserving punctuation",
			text: "Oh no, it broke! Haha wait, I fixed it! Everything is great.",
			want: []string{"Oh no, it broke!", "Haha wait, I fixed it!", "Everything is great."},
		},
		{
			name: "preserves decimals, versions, and abbreviations",
			text: "Dr. Jackson checked v1.2 at 3.14 seconds. Everything looks awesome!",
			want: []string{"Dr. Jackson checked v1.2 at 3.14 seconds.", "Everything looks awesome!"},
		},
		{
			name: "handles combined punctuation and newlines",
			text: "What?! Are you sure...\nThat is amazing!",
			want: []string{"What?!", "Are you sure...", "That is amazing!"},
		},
		{
			name: "blank returns nil",
			text: "   ",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, SplitSegments(tt.text))
		})
	}

	segs, finalRes := DetectSegments(
		context.Background(),
		CreateHeuristicDetector(),
		"I am so sorry it failed. Haha wait, that joke was hilarious! We nailed it, so proud!",
	)
	require.Len(t, segs, 3)
	assert.Equal(t, hardware.ExpressionSad, segs[0].Result.Expression)
	assert.Equal(t, hardware.ExpressionLaughing, segs[1].Result.Expression)
	assert.Equal(t, hardware.ExpressionProud, segs[2].Result.Expression)
	assert.Equal(t, hardware.ExpressionProud, finalRes.Expression)
}
