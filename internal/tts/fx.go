package tts

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strings"
)

const (
	FXPresetNone       = "none"
	FXPresetRocky      = "rocky"
	FXPresetRockyClone = "rocky-clone"
	FXPresetTARS       = "tars"
	FXPresetJarvis     = "jarvis"
	FXPresetRobot      = "robot"
	FXPresetRadio      = "radio"
	FXPresetCustom     = "custom"
)

type (
	// FXProfile configures real-time audio post-processing applied to synthesized speech.
	FXProfile struct {
		Preset        string  `json:"preset,omitempty"`
		MusicalChords bool    `json:"musical_chords,omitempty"`
		ChordVolume   float64 `json:"chord_volume,omitempty"`
		Metallic      float64 `json:"metallic,omitempty"`
		RadioFilter   float64 `json:"radio_filter,omitempty"`
		Reverb        float64 `json:"reverb,omitempty"`
		PitchShift    float64 `json:"pitch_shift,omitempty"`
	}

	// FXPresetInfo describes a selectable FX preset shown in the Admin Voice Studio.
	FXPresetInfo struct {
		ID          string    `json:"id"`
		Label       string    `json:"label"`
		Description string    `json:"description"`
		Profile     FXProfile `json:"profile"`
	}

	pcmWAV struct {
		sampleRate uint32
		channels   uint16
		samples    []float64 // mono float64 normalized to [-1, 1]
	}
)

// PresetFX returns the default FXProfile parameters for a named preset.
func PresetFX(preset string) FXProfile {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case FXPresetRocky:
		return FXProfile{
			Preset:        FXPresetRocky,
			MusicalChords: true,
			ChordVolume:   0.38,
			Metallic:      0.24,
			RadioFilter:   0.08,
			Reverb:        0.16,
			PitchShift:    1.04,
		}
	case FXPresetRockyClone:
		return FXProfile{
			Preset:        FXPresetRockyClone,
			MusicalChords: true,
			ChordVolume:   0.34,
			Metallic:      0.06,
			RadioFilter:   0.0,
			Reverb:        0.16,
			PitchShift:    1.0,
		}
	case FXPresetTARS:
		return FXProfile{
			Preset:        FXPresetTARS,
			MusicalChords: false,
			ChordVolume:   0.0,
			Metallic:      0.08,
			RadioFilter:   0.38,
			Reverb:        0.08,
			PitchShift:    0.96,
		}
	case FXPresetJarvis:
		return FXProfile{
			Preset:        FXPresetJarvis,
			MusicalChords: false,
			ChordVolume:   0.0,
			Metallic:      0.05,
			RadioFilter:   0.14,
			Reverb:        0.18,
			PitchShift:    1.0,
		}
	case FXPresetRobot:
		return FXProfile{
			Preset:        FXPresetRobot,
			MusicalChords: false,
			ChordVolume:   0.0,
			Metallic:      0.55,
			RadioFilter:   0.25,
			Reverb:        0.12,
			PitchShift:    0.98,
		}
	case FXPresetRadio:
		return FXProfile{
			Preset:        FXPresetRadio,
			MusicalChords: false,
			ChordVolume:   0.0,
			Metallic:      0.05,
			RadioFilter:   0.78,
			Reverb:        0.05,
			PitchShift:    1.0,
		}
	default:
		return FXProfile{
			Preset:     FXPresetNone,
			PitchShift: 1.0,
		}
	}
}

// SupportedFXPresets returns the catalog of built-in FX presets.
func SupportedFXPresets() []FXPresetInfo {
	return []FXPresetInfo{
		{
			ID:          FXPresetNone,
			Label:       "Clean (No FX)",
			Description: "Unprocessed neural speech.",
			Profile:     PresetFX(FXPresetNone),
		},
		{
			ID:          FXPresetRocky,
			Label:       "Rocky (Musical Chords + Resonance)",
			Description: "Eridian harmonic chord stings paired with subtle resonant shimmer.",
			Profile:     PresetFX(FXPresetRocky),
		},
		{
			ID:          FXPresetRockyClone,
			Label:       "Rocky Cloned Voice (Chords + Light Sheen)",
			Description: "Word-mapped Eridian chords with minimal metallic coloring so cloned voices stay crisp.",
			Profile:     PresetFX(FXPresetRockyClone),
		},
		{
			ID:          FXPresetTARS,
			Label:       "TARS (Tactical Intercom)",
			Description: "Deepened tone with subtle Marine unit speaker warmth.",
			Profile:     PresetFX(FXPresetTARS),
		},
		{
			ID:          FXPresetJarvis,
			Label:       "J.A.R.V.I.S. (Holographic Sheen)",
			Description: "Polished studio air and subtle architectural room presence.",
			Profile:     PresetFX(FXPresetJarvis),
		},
		{
			ID:          FXPresetRobot,
			Label:       "Sci-Fi Robot",
			Description: "Distinct synthetic comb resonance and metallic timbre.",
			Profile:     PresetFX(FXPresetRobot),
		},
		{
			ID:          FXPresetRadio,
			Label:       "Comms Radio",
			Description: "Band-limited tactical radio transmission voice.",
			Profile:     PresetFX(FXPresetRadio),
		},
	}
}

// NormalizeFX clamps FX parameters to safe ranges and fills defaults.
func NormalizeFX(in FXProfile) FXProfile {
	out := in
	out.Preset = strings.ToLower(strings.TrimSpace(out.Preset))
	if out.Preset == "" {
		out.Preset = FXPresetNone
	}
	out.ChordVolume = clamp01(out.ChordVolume)
	if out.MusicalChords && out.ChordVolume == 0 {
		out.ChordVolume = 0.35
	}
	out.Metallic = clamp01(out.Metallic)
	out.RadioFilter = clamp01(out.RadioFilter)
	out.Reverb = clamp01(out.Reverb)
	if out.PitchShift <= 0 {
		out.PitchShift = 1.0
	} else if out.PitchShift < 0.7 {
		out.PitchShift = 0.7
	} else if out.PitchShift > 1.4 {
		out.PitchShift = 1.4
	}
	return out
}

// HasActiveFX reports whether an FXProfile modifies audio output.
func HasActiveFX(fx FXProfile) bool {
	norm := NormalizeFX(fx)
	return norm.MusicalChords ||
		norm.Metallic > 0.005 ||
		norm.RadioFilter > 0.005 ||
		norm.Reverb > 0.005 ||
		math.Abs(norm.PitchShift-1.0) > 0.005
}

// ModulateForEmotion subtly adjusts speech speed and FX pitch shift based on the detected
// segment emotion and the character's expressiveness (0..1).
func ModulateForEmotion(speed float64, fx FXProfile, expression string, expressiveness float64) (float64, FXProfile) {
	outFX := NormalizeFX(fx)
	if speed <= 0 {
		speed = 1.0
	}
	intensity := 0.35 + 0.65*clamp01(expressiveness)

	speedDelta := 0.0
	pitchDelta := 0.0
	switch strings.ToLower(strings.TrimSpace(expression)) {
	case "excited", "laughing":
		speedDelta = 0.08 * intensity
		pitchDelta = 0.05 * intensity
	case "happy", "playful", "proud":
		speedDelta = 0.04 * intensity
		pitchDelta = 0.03 * intensity
	case "curious", "surprised":
		speedDelta = 0.03 * intensity
		pitchDelta = 0.04 * intensity
	case "sad", "sleepy", "bored":
		speedDelta = -0.10 * intensity
		pitchDelta = -0.05 * intensity
	case "shy", "love":
		speedDelta = -0.04 * intensity
		pitchDelta = 0.02 * intensity
	case "angry", "skeptical":
		speedDelta = 0.03 * intensity
		pitchDelta = -0.04 * intensity
	case "scared":
		speedDelta = 0.09 * intensity
		pitchDelta = 0.05 * intensity
	}

	nextSpeed := speed * (1.0 + speedDelta)
	if nextSpeed < 0.5 {
		nextSpeed = 0.5
	} else if nextSpeed > 2.0 {
		nextSpeed = 2.0
	}

	outFX.PitchShift = outFX.PitchShift * (1.0 + pitchDelta)
	outFX = NormalizeFX(outFX)
	return nextSpeed, outFX
}

// ApplyFX processes a 16-bit PCM WAV buffer through the configured audio FX pipeline.
func ApplyFX(wavData []byte, text string, fx FXProfile) ([]byte, error) {
	return ApplyFXWithEmotion(wavData, text, "", fx)
}

// ApplyFXWithEmotion processes a 16-bit PCM WAV buffer using both text cues and detected emotion.
func ApplyFXWithEmotion(wavData []byte, text, expression string, fx FXProfile) ([]byte, error) {
	norm := NormalizeFX(fx)
	if !HasActiveFX(norm) {
		return wavData, nil
	}

	decoded, err := decodePCM16WAV(wavData)
	if err != nil {
		return nil, err
	}

	sr := float64(decoded.sampleRate)
	samples := decoded.samples

	// 1. Optional gentle pitch shift via linear interpolation resampling.
	if math.Abs(norm.PitchShift-1.0) > 0.005 {
		samples = resamplePitch(samples, norm.PitchShift)
	}

	// 2. Subtle metallic / Eridian resonant comb + soft harmonic modulation.
	if norm.Metallic > 0.005 {
		samples = applyMetallicResonance(samples, sr, norm.Metallic)
	}

	// 3. Tactical speaker / radio bandpass EQ + mild warmth.
	if norm.RadioFilter > 0.005 {
		samples = applyRadioFilter(samples, sr, norm.RadioFilter)
	}

	// 4. Holographic studio reverb / early reflections.
	if norm.Reverb > 0.005 {
		samples = applyRoomReverb(samples, sr, norm.Reverb)
	}

	// 5. Musical Eridian chord stings (Rocky-style harmonic signature).
	if norm.MusicalChords {
		samples = applyMusicalChords(samples, sr, text, expression, norm.ChordVolume)
	}

	// Soft-limit / peak-normalize and smooth edges to prevent clicks or clipping.
	softLimit(samples)
	applyEdgeFades(samples, sr, 0.004, 0.008)

	return encodePCM16WAV(decoded.sampleRate, samples), nil
}

// TrimSilence removes excessive leading and trailing dead silence from a PCM16 WAV clip
// (keeping a short natural lead/trail pad and smooth fade edges) so sequential sentences
// transition crisply without awkward silent gaps or digital clicks.
func TrimSilence(wavData []byte) []byte {
	decoded, err := decodePCM16WAV(wavData)
	if err != nil || len(decoded.samples) == 0 {
		return wavData
	}

	sr := float64(decoded.sampleRate)
	samples := decoded.samples
	const threshold = 0.008 // ~-42 dBFS

	first := -1
	for i, s := range samples {
		if math.Abs(s) >= threshold {
			first = i
			break
		}
	}
	if first == -1 {
		return wavData
	}

	last := len(samples) - 1
	for i := len(samples) - 1; i >= first; i-- {
		if math.Abs(samples[i]) >= threshold {
			last = i
			break
		}
	}

	leadPad := int(sr * 0.020)  // 20ms natural breath lead
	trailPad := int(sr * 0.045) // 45ms clean natural release
	start := max(0, first-leadPad)
	end := min(len(samples), last+1+trailPad)

	// Skip re-encoding if nothing meaningful would be trimmed.
	if start == 0 && end == len(samples) {
		return wavData
	}

	trimmed := make([]float64, end-start)
	copy(trimmed, samples[start:end])
	applyEdgeFades(trimmed, sr, 0.004, 0.008)
	return encodePCM16WAV(decoded.sampleRate, trimmed)
}

func applyEdgeFades(samples []float64, sampleRate, fadeInSec, fadeOutSec float64) {
	if len(samples) < 4 {
		return
	}
	fadeIn := min(len(samples)/4, max(1, int(sampleRate*fadeInSec)))
	for i := 0; i < fadeIn; i++ {
		samples[i] *= float64(i) / float64(fadeIn)
	}
	fadeOut := min(len(samples)/4, max(1, int(sampleRate*fadeOutSec)))
	startOut := len(samples) - fadeOut
	for i := 0; i < fadeOut; i++ {
		samples[startOut+i] *= float64(fadeOut-1-i) / float64(fadeOut)
	}
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func decodePCM16WAV(data []byte) (*pcmWAV, error) {
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, errors.New("unsupported audio format: expected RIFF WAVE")
	}

	var (
		audioFormat   uint16
		channels      uint16
		sampleRate    uint32
		bitsPerSample uint16
		pcmBytes      []byte
	)

	offset := 12
	for offset+8 <= len(data) {
		chunkID := string(data[offset : offset+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		offset += 8
		if chunkSize < 0 || offset+chunkSize > len(data) {
			// Some streaming WAV generators write 0xFFFFFFFF for data size; consume remaining bytes.
			if chunkID == "data" && offset <= len(data) {
				pcmBytes = data[offset:]
				break
			}
			return nil, errors.New("malformed WAV chunk size")
		}

		switch chunkID {
		case "fmt ":
			if chunkSize < 16 {
				return nil, errors.New("invalid WAV fmt chunk")
			}
			audioFormat = binary.LittleEndian.Uint16(data[offset : offset+2])
			channels = binary.LittleEndian.Uint16(data[offset+2 : offset+4])
			sampleRate = binary.LittleEndian.Uint32(data[offset+4 : offset+8])
			bitsPerSample = binary.LittleEndian.Uint16(data[offset+14 : offset+16])
		case "data":
			pcmBytes = data[offset : offset+chunkSize]
		}

		offset += chunkSize
		if chunkSize%2 == 1 {
			offset++
		}
	}

	if audioFormat != 1 || bitsPerSample != 16 || channels == 0 || sampleRate == 0 || len(pcmBytes) == 0 {
		return nil, errors.New("unsupported WAV encoding: expected 16-bit PCM")
	}

	frameBytes := int(channels) * 2
	frameCount := len(pcmBytes) / frameBytes
	samples := make([]float64, frameCount)
	for i := 0; i < frameCount; i++ {
		var sum float64
		base := i * frameBytes
		for ch := 0; ch < int(channels); ch++ {
			v := int16(binary.LittleEndian.Uint16(pcmBytes[base+ch*2 : base+ch*2+2]))
			sum += float64(v) / 32768.0
		}
		samples[i] = sum / float64(channels)
	}

	return &pcmWAV{
		sampleRate: sampleRate,
		channels:   1,
		samples:    samples,
	}, nil
}

func encodePCM16WAV(sampleRate uint32, samples []float64) []byte {
	dataSize := len(samples) * 2
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))

	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))   // PCM chunk size
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))    // PCM format
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))    // mono
	_ = binary.Write(buf, binary.LittleEndian, sampleRate)   // sample rate
	_ = binary.Write(buf, binary.LittleEndian, sampleRate*2) // byte rate
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))    // block align
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))   // bits per sample

	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))
	for _, s := range samples {
		if s > 1.0 {
			s = 1.0
		} else if s < -1.0 {
			s = -1.0
		}
		_ = binary.Write(buf, binary.LittleEndian, int16(math.Round(s*32767.0)))
	}
	return buf.Bytes()
}

func resamplePitch(in []float64, factor float64) []float64 {
	if len(in) < 2 || factor <= 0 {
		return in
	}
	outLen := int(math.Round(float64(len(in)) / factor))
	if outLen < 1 {
		outLen = 1
	}
	out := make([]float64, outLen)
	maxIdx := len(in) - 1
	for i := 0; i < outLen; i++ {
		pos := float64(i) * factor
		idx := int(pos)
		if idx >= maxIdx {
			out[i] = in[maxIdx]
			continue
		}
		frac := pos - float64(idx)
		out[i] = in[idx]*(1-frac) + in[idx+1]*frac
	}
	return out
}

func applyMetallicResonance(in []float64, sampleRate, amount float64) []float64 {
	d1 := max(1, int(sampleRate*0.0052)) // ~192 Hz comb resonance
	d2 := max(1, int(sampleRate*0.0081)) // ~123 Hz fifth harmonic comb
	ringFreq := 78.0

	wetMix := amount * 0.45
	fb := 0.28 + amount*0.26
	buf1 := make([]float64, d1)
	buf2 := make([]float64, d2)
	p1, p2 := 0, 0

	out := make([]float64, len(in))
	for i, x := range in {
		y1 := buf1[p1]
		y2 := buf2[p2]
		buf1[p1] = x + y1*fb
		buf2[p2] = x + y2*fb
		p1 = (p1 + 1) % d1
		p2 = (p2 + 1) % d2

		// Subtle harmonic ring modulation keeps words crisp while adding robotic shimmer.
		ring := x * (0.75 + 0.25*math.Sin(2*math.Pi*ringFreq*float64(i)/sampleRate))
		comb := 0.55*y1 + 0.45*y2
		wet := 0.65*comb + 0.35*ring
		out[i] = x*(1-wetMix) + wet*wetMix
	}
	return out
}

func applyRadioFilter(in []float64, sampleRate, amount float64) []float64 {
	// High-pass ~300 Hz and low-pass ~3400 Hz blended by amount.
	hpRC := 1.0 / (2.0 * math.Pi * 300.0)
	dt := 1.0 / sampleRate
	hpAlpha := hpRC / (hpRC + dt)

	lpRC := 1.0 / (2.0 * math.Pi * 3400.0)
	lpAlpha := dt / (lpRC + dt)

	drive := 1.0 + amount*1.6
	normDrive := math.Tanh(drive)

	out := make([]float64, len(in))
	var prevIn, prevHP, prevLP float64
	for i, x := range in {
		hp := hpAlpha * (prevHP + x - prevIn)
		prevIn = x
		prevHP = hp

		lp := prevLP + lpAlpha*(hp-prevLP)
		prevLP = lp

		warm := math.Tanh(lp*drive) / normDrive
		out[i] = x*(1-amount) + warm*amount
	}
	return out
}

func applyRoomReverb(in []float64, sampleRate, amount float64) []float64 {
	taps := []struct {
		ms   float64
		gain float64
	}{
		{19, 0.36},
		{37, 0.28},
		{61, 0.20},
		{97, 0.14},
		{143, 0.09},
	}

	tailSamples := int(sampleRate * 0.10)
	out := make([]float64, len(in)+tailSamples)
	copy(out, in)

	wet := amount * 0.55
	for _, tap := range taps {
		delay := int(sampleRate * tap.ms / 1000.0)
		g := tap.gain * wet
		for i, x := range in {
			idx := i + delay
			if idx < len(out) {
				out[idx] += x * g
			}
		}
	}
	return out
}

// selectEridianChords picks word-mapped Eridian harmonic chord motifs inspired by Rocky,
// falling back to the detected emotion and punctuation cues.
func selectEridianChords(text, expression string) (motif string, introNotes [][]float64, outroChord []float64) {
	lower := strings.ToLower(strings.TrimSpace(text))
	expr := strings.ToLower(strings.TrimSpace(expression))

	isQuestion := expr == "curious" || expr == "confused" || strings.HasSuffix(lower, "?") || strings.Contains(lower, "question?")
	isExcited := expr == "excited" || expr == "happy" || expr == "laughing" || expr == "proud" || expr == "playful" || strings.Contains(lower, "!")
	isSad := expr == "sad" || expr == "sleepy" || expr == "bored"
	isTense := expr == "angry" || expr == "scared" || expr == "surprised"
	isWarm := expr == "love" || expr == "shy"

	if isQuestion {
		outroChord = []float64{392.00, 587.33, 783.99}
	}

	switch {
	case strings.Contains(lower, "fist my bump"):
		// Celebratory resonant fifths (C4-G4-C5 -> G4-D5-G5).
		return "fist_bump", [][]float64{
			{261.63, 392.00, 523.25},
			{392.00, 587.33, 783.99},
		}, outroChord
	case strings.Contains(lower, "amaze"):
		// Bright shimmering E Major rising triad (E4-G#4-B4 -> B4-E5-G#5).
		return "amaze", [][]float64{
			{329.63, 415.30, 493.88},
			{493.88, 659.25, 830.61},
		}, outroChord
	case isSad || containsAnyWord(lower, "sleep", "tired", "rest", "sad"):
		// Gentle low descending lullaby (A3-C4-E4 -> F3-A3-C4).
		return "sleep", [][]float64{
			{220.00, 261.63, 329.63},
			{174.61, 220.00, 261.63},
		}, outroChord
	case isTense || containsAnyWord(lower, "bad", "stupid", "radiation", "error", "broken", "fail", "failed", "danger"):
		// Tense minor/diminished alert motif (D4-F4-Ab4 -> E4-G4-B4).
		return "warning", [][]float64{
			{293.66, 349.23, 415.30},
			{329.63, 392.00, 493.88},
		}, outroChord
	case isWarm || containsAnyWord(lower, "friend", "friends", "grace", "thank", "thanks"):
		// Lush warm major-7th chime (F4-A4-C5 -> F4-A4-C5-E5).
		return "warm", [][]float64{
			{349.23, 440.00, 523.25},
			{349.23, 440.00, 523.25, 659.25},
		}, outroChord
	case isQuestion:
		// Rising inquisitive two-chord motif (D4-A4-D5 -> E4-B4-F#5).
		return "question", [][]float64{
			{293.66, 440.00, 587.33},
			{329.63, 493.88, 739.99},
		}, outroChord
	case isExcited || containsAnyWord(lower, "happy", "good", "proud", "yes"):
		// Joyful rising triad chime (C4-E4-G4 -> G4-B4-D5 -> C5-E5-G5).
		return "happy", [][]float64{
			{261.63, 329.63, 392.00},
			{392.00, 493.88, 587.33},
			{523.25, 659.25, 783.99},
		}, outroChord
	default:
		// Warm resonant Eridian fifth + major chord (A3-E4-C#5 -> B3-F#4-D5).
		return "default", [][]float64{
			{220.00, 329.63, 554.37},
			{246.94, 369.99, 587.33},
		}, outroChord
	}
}

func containsAnyWord(lower string, targets ...string) bool {
	if lower == "" || len(targets) == 0 {
		return false
	}
	fields := strings.FieldsFunc(lower, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	for _, field := range fields {
		for _, target := range targets {
			if field == target {
				return true
			}
		}
	}
	return false
}

// applyMusicalChords prepends and gently overlays harmonic Eridian chord stings inspired by Rocky,
// tuned to signature Eridian phrases, detected emotion, and punctuation cues.
func applyMusicalChords(in []float64, sampleRate float64, text, expression string, volume float64) []float64 {
	_, introNotes, outroChord := selectEridianChords(text, expression)

	noteDur := 0.135
	stepDur := 0.105
	introDur := stepDur*float64(len(introNotes)-1) + noteDur + 0.04
	introSamples := int(sampleRate * introDur)
	overlapSamples := int(sampleRate * 0.05)

	totalLen := introSamples + len(in) - overlapSamples
	if totalLen < len(in) {
		totalLen = len(in)
	}
	out := make([]float64, totalLen)

	gain := 0.24 * volume
	for idx, chord := range introNotes {
		start := int(sampleRate * stepDur * float64(idx))
		renderChord(out, start, sampleRate, chord, noteDur, gain)
	}

	// Copy speech starting slightly overlapping the decay of the final chime.
	speechStart := max(0, introSamples-overlapSamples)
	for i, s := range in {
		if speechStart+i < len(out) {
			out[speechStart+i] += s
		}
	}

	// For questions, add a subtle soft rising chord accent near the end too.
	if len(outroChord) > 0 && len(in) > int(sampleRate*0.35) {
		outroStart := max(0, speechStart+len(in)-int(sampleRate*0.18))
		extra := int(sampleRate * 0.18)
		if outroStart+extra > len(out) {
			grown := make([]float64, outroStart+extra)
			copy(grown, out)
			out = grown
		}
		renderChord(out, outroStart, sampleRate, outroChord, 0.16, gain*0.7)
	}

	return out
}

func renderChord(dst []float64, start int, sampleRate float64, freqs []float64, durSec, gain float64) {
	n := int(sampleRate * durSec)
	if n <= 0 || len(freqs) == 0 {
		return
	}
	attack := max(1, int(sampleRate*0.008))
	perTone := gain / float64(len(freqs))

	for i := 0; i < n && start+i < len(dst); i++ {
		t := float64(i) / sampleRate
		var env float64
		if i < attack {
			env = float64(i) / float64(attack)
		} else {
			decayPos := float64(i-attack) / float64(max(1, n-attack))
			env = math.Exp(-3.6 * decayPos)
		}

		var sample float64
		for _, f := range freqs {
			// Fundamental + subtle shimmer detune + gentle 2nd & 3rd bell-like partials.
			sample += math.Sin(2*math.Pi*f*t)*0.66 +
				math.Sin(2*math.Pi*f*1.003*t)*0.10 +
				math.Sin(2*math.Pi*f*2.0*t)*0.17 +
				math.Sin(2*math.Pi*f*3.0*t)*0.07
		}
		dst[start+i] += sample * perTone * env
	}
}

func softLimit(samples []float64) {
	var peak float64
	for _, s := range samples {
		a := math.Abs(s)
		if a > peak {
			peak = a
		}
	}
	if peak <= 0.96 {
		return
	}
	scale := 0.95 / peak
	for i := range samples {
		samples[i] *= scale
	}
}
