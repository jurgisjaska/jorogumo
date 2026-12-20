package runtime

import (
	"strings"
	"sync"
	"time"
)

const (
	StarterJurgisID = "1"
	StarterDanuteID = "2"
	StarterEmaID    = "3"
)

type (
	// HouseholdVoiceSample describes an enrolled reference audio clip for a family member.
	HouseholdVoiceSample struct {
		ID          string    `json:"id"`
		Filename    string    `json:"filename"`
		URL         string    `json:"url"`
		DurationSec float64   `json:"duration_sec"`
		Engine      string    `json:"engine,omitempty"`
		CreatedAt   time.Time `json:"created_at"`
	}

	// HouseholdMember describes a family member the assistants recognize by voice and name.
	HouseholdMember struct {
		ID            string                 `json:"id"`
		Slug          string                 `json:"slug,omitempty"`
		Name          string                 `json:"name"`
		Role          string                 `json:"role"`
		Pronunciation string                 `json:"pronunciation,omitempty"`
		TTSPhonetic   string                 `json:"tts_phonetic,omitempty"`
		TTSForms      map[string]string      `json:"tts_forms,omitempty"`
		STTAliases    []string               `json:"stt_aliases,omitempty"`
		MovieNotes    string                 `json:"movie_notes,omitempty"`
		Enrolled      bool                   `json:"enrolled"`
		SampleCount   int                    `json:"sample_count"`
		Samples       []HouseholdVoiceSample `json:"samples,omitempty"`
	}

	// ActiveSpeaker records the most recently detected household speaker.
	ActiveSpeaker struct {
		MemberID   string    `json:"member_id,omitempty"`
		Name       string    `json:"name"`
		Confidence float64   `json:"confidence,omitempty"`
		Engine     string    `json:"engine,omitempty"`
		DetectedAt time.Time `json:"detected_at"`
	}
)

var (
	liveHouseholdMu      sync.RWMutex
	liveHouseholdMembers []HouseholdMember
)

// DefaultHousehold returns the starter Lithuanian family members Jorogumo assistants recognize.
func DefaultHousehold() []HouseholdMember {
	return []HouseholdMember{
		{
			ID:            StarterJurgisID,
			Slug:          "jurgis",
			Name:          "Jurgis",
			Role:          "dad and creator/builder of Jorogumo",
			Pronunciation: "YUR-gis",
			TTSPhonetic:   "Yur-giss",
			TTSForms: map[string]string{
				"jurgis": "Yur-giss",
				"jurgi":  "Yur-ghi",
			},
			STTAliases: []string{"Jurgi", "Yurgis", "Yorgis", "Jorgis", "Gurgis"},
		},
		{
			ID:            StarterDanuteID,
			Slug:          "danute",
			Name:          "Danutė",
			Role:          "Jurgis's wife and Ema's mother",
			Pronunciation: "da-NOO-teh",
			TTSPhonetic:   "Dah-noo-teh",
			TTSForms: map[string]string{
				"danutė": "Dah-noo-teh",
				"danute": "Dah-noo-teh",
			},
			STTAliases: []string{"Danute", "Danuta", "Danoote"},
		},
		{
			ID:            StarterEmaID,
			Slug:          "ema",
			Name:          "Ema",
			Role:          "Jurgis and Danutė's daughter",
			Pronunciation: "EH-ma",
			TTSPhonetic:   "Emma",
			TTSForms: map[string]string{
				"ema": "Emma",
			},
			STTAliases: []string{"Emma"},
		},
	}
}

// SetLiveHousehold updates the process-wide household cache used by TTS pronunciation and STT biasing.
func SetLiveHousehold(members []HouseholdMember) {
	liveHouseholdMu.Lock()
	defer liveHouseholdMu.Unlock()
	if len(members) == 0 {
		liveHouseholdMembers = nil
		return
	}
	liveHouseholdMembers = cloneHouseholdMembers(members)
}

// LiveHousehold returns the currently configured household roster, falling back to DefaultHousehold.
func LiveHousehold() []HouseholdMember {
	liveHouseholdMu.RLock()
	defer liveHouseholdMu.RUnlock()
	if len(liveHouseholdMembers) == 0 {
		return DefaultHousehold()
	}
	return cloneHouseholdMembers(liveHouseholdMembers)
}

func cloneHouseholdMembers(in []HouseholdMember) []HouseholdMember {
	out := make([]HouseholdMember, len(in))
	for i, m := range in {
		cp := m
		if len(m.TTSForms) > 0 {
			cp.TTSForms = make(map[string]string, len(m.TTSForms))
			for k, v := range m.TTSForms {
				cp.TTSForms[k] = v
			}
		}
		if len(m.STTAliases) > 0 {
			cp.STTAliases = append([]string(nil), m.STTAliases...)
		}
		if len(m.Samples) > 0 {
			cp.Samples = append([]HouseholdVoiceSample(nil), m.Samples...)
		}
		out[i] = cp
	}
	return out
}

// HouseholdTTSPronunciations returns a lowercase word -> phonetic TTS spelling map
// built from the live household roster so Admin UI edits apply immediately.
func HouseholdTTSPronunciations() map[string]string {
	members := LiveHousehold()
	out := make(map[string]string, len(members)*2)
	for _, m := range members {
		phonetic := strings.TrimSpace(m.TTSPhonetic)
		nameKey := strings.ToLower(strings.TrimSpace(m.Name))
		if nameKey != "" && phonetic != "" {
			out[nameKey] = phonetic
			if strings.ContainsRune(nameKey, 'ė') {
				out[strings.ReplaceAll(nameKey, "ė", "e")] = phonetic
			}
		}
		for form, override := range m.TTSForms {
			key := strings.ToLower(strings.TrimSpace(form))
			val := strings.TrimSpace(override)
			if key != "" && val != "" {
				out[key] = val
			}
		}
	}
	return out
}

// HouseholdSTTHints returns canonical and ASCII-friendly family name hints for speech-to-text biasing.
func HouseholdSTTHints() []string {
	members := LiveHousehold()
	seen := make(map[string]struct{}, len(members)*2)
	hints := make([]string, 0, len(members)*2)
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		hints = append(hints, trimmed)
	}

	for _, m := range members {
		add(m.Name)
		if strings.ContainsRune(m.Name, 'ė') {
			add(strings.ReplaceAll(m.Name, "ė", "e"))
		}
	}
	return hints
}
