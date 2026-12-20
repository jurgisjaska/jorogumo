package tts

import (
	"strings"
	"unicode"

	"github.com/jurgisjaska/jorogumo/internal/runtime"
)

// ApplyTTSPronunciations rewrites known Lithuanian household names into English-TTS-friendly
// phonetic spellings at full Unicode word boundaries. Displayed/persisted text is untouched;
// only the string sent to neural TTS synthesis is adjusted.
func ApplyTTSPronunciations(text string) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	table := runtime.HouseholdTTSPronunciations()
	if len(table) == 0 {
		return text
	}

	runes := []rune(text)
	n := len(runes)
	var b strings.Builder
	b.Grow(len(text) + 16)

	changed := false
	for i := 0; i < n; {
		if !isWordRune(runes[i]) {
			b.WriteRune(runes[i])
			i++
			continue
		}

		start := i
		for i < n && isWordRune(runes[i]) {
			i++
		}
		word := string(runes[start:i])
		if phonetic, ok := table[strings.ToLower(word)]; ok {
			b.WriteString(phonetic)
			changed = true
		} else {
			b.WriteString(word)
		}
	}

	if !changed {
		return text
	}
	return b.String()
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
