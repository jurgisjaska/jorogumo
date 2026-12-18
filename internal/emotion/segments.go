package emotion

import (
	"context"
	"strings"
	"unicode"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
)

// SegmentResult pairs a single spoken sentence/clause with its detected emotion result.
type SegmentResult struct {
	Text   string `json:"text"`
	Result Result `json:"result"`
}

var nonBreakingAbbreviations = map[string]bool{
	"mr.":   true,
	"mrs.":  true,
	"ms.":   true,
	"dr.":   true,
	"prof.": true,
	"sr.":   true,
	"jr.":   true,
	"st.":   true,
	"col.":  true,
	"gen.":  true,
	"capt.": true,
	"maj.":  true,
	"lt.":   true,
	"sgt.":  true,
	"etc.":  true,
	"e.g.":  true,
	"i.e.":  true,
}

// SplitSegments breaks spoken text into natural sentence/clause segments while preserving
// punctuation so TTS prosody stays natural and emotions can change mid-speech.
func SplitSegments(text string) []string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}

	runes := []rune(trimmed)
	n := len(runes)
	var segments []string
	var buf strings.Builder

	flush := func() {
		seg := strings.TrimSpace(buf.String())
		buf.Reset()
		if seg != "" {
			segments = append(segments, seg)
		}
	}

	for i := 0; i < n; i++ {
		r := runes[i]
		if r == '\r' {
			continue
		}
		if r == '\n' {
			flush()
			continue
		}

		buf.WriteRune(r)

		if r == '.' || r == '!' || r == '?' || r == ';' {
			// Consume consecutive sentence punctuation (e.g. "?!", "...", "!!") and closing quotes/brackets.
			for i+1 < n && isTrailingPunctuation(runes[i+1]) {
				i++
				buf.WriteRune(runes[i])
			}

			// Do not split decimals, URLs, or versions (e.g. "3.14", "v1.2") unless followed by whitespace or end.
			if i+1 < n && !unicode.IsSpace(runes[i+1]) {
				continue
			}

			// Avoid splitting right after common titles/abbreviations like "Dr. Grace" or "Mr. Stark".
			if r == '.' && endsWithAbbreviation(buf.String()) {
				continue
			}

			flush()
		}
	}

	flush()
	return segments
}

// DetectSegments splits text into spoken segments and classifies each segment's emotion.
// It returns the per-segment results plus the resting emotion for after speech completes.
func DetectSegments(ctx context.Context, detector Detector, text string) ([]SegmentResult, Result) {
	parts := SplitSegments(text)
	if len(parts) == 0 {
		idle := Result{Expression: hardware.ExpressionIdle, Label: "neutral", Source: SourceHeuristic}
		return nil, idle
	}

	detectOne := func(s string) Result {
		if detector != nil {
			return detector.Detect(ctx, s)
		}
		return DetectHeuristic(s)
	}

	results := make([]SegmentResult, 0, len(parts))
	for _, part := range parts {
		res := detectOne(part)
		res.Expression = hardware.NormalizeExpression(res.Expression)
		results = append(results, SegmentResult{
			Text:   part,
			Result: res,
		})
	}

	// Rest on the final segment's emotion so the face settles naturally where the reply ends.
	finalResult := results[len(results)-1].Result
	return results, finalResult
}

func isTrailingPunctuation(r rune) bool {
	switch r {
	case '.', '!', '?', '"', '\'', ')', ']', '”', '’':
		return true
	default:
		return false
	}
}

func endsWithAbbreviation(s string) bool {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return false
	}
	last := strings.ToLower(strings.TrimLeft(fields[len(fields)-1], "\"'(“‘"))
	return nonBreakingAbbreviations[last]
}
