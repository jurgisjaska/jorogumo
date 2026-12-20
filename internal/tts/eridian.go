package tts

import (
	"embed"
	"math"
	"strings"
	"sync"
)

//go:embed assets/eridian/*.wav
var eridianAssetsFS embed.FS

type (
	eridianSample struct {
		sampleRate float64
		rootHz     float64
		samples    []float64
	}

	eridianSampleBank struct {
		ocarina    *eridianSample // VCSL Ocarina sustain (A4 = 440.0 Hz)
		ocarinaVib *eridianSample // VCSL Ocarina vibrato (C5 = 523.25 Hz)
		clarinet   *eridianSample // VSCO-2-CE Low Clarinet (F3 = 174.61 Hz)
		flute      *eridianSample // VSCO-2-CE Low Flute (C4 = 261.63 Hz)
		didgeridoo *eridianSample // VCSL Didgeridoo drone (C#2 = 69.30 Hz)
	}

	eridianAcousticTone struct {
		freqs      []float64
		durSec     float64
		glideStart float64 // pitch multiplier at onset (e.g. 0.94 glides up into note)
		glideEnd   float64 // pitch multiplier at tail (e.g. 1.10 bends upward on questions)
	}

	eridianTimbreMix struct {
		ocarina    float64
		ocarinaVib float64
		clarinet   float64
		flute      float64
		didgeridoo float64
	}

	eridianAcousticMotif struct {
		name       string
		stepSec    float64
		intro      []eridianAcousticTone
		outro      *eridianAcousticTone
		mix        eridianTimbreMix
		underlayHz []float64
	}
)

var (
	eridianBankOnce sync.Once
	eridianBankInst *eridianSampleBank
)

func loadEridianSampleBank() *eridianSampleBank {
	eridianBankOnce.Do(func() {
		bank := &eridianSampleBank{
			ocarina:    loadEmbeddedEridianSample("assets/eridian/ocarina.wav", 440.00),
			ocarinaVib: loadEmbeddedEridianSample("assets/eridian/ocarina_vib.wav", 523.25),
			clarinet:   loadEmbeddedEridianSample("assets/eridian/clarinet.wav", 174.61),
			flute:      loadEmbeddedEridianSample("assets/eridian/flute.wav", 261.63),
			didgeridoo: loadEmbeddedEridianSample("assets/eridian/didgeridoo.wav", 69.30),
		}
		if bank.ocarina != nil || bank.clarinet != nil || bank.flute != nil || bank.didgeridoo != nil {
			eridianBankInst = bank
		}
	})
	return eridianBankInst
}

func loadEmbeddedEridianSample(path string, rootHz float64) *eridianSample {
	raw, err := eridianAssetsFS.ReadFile(path)
	if err != nil {
		return nil
	}
	decoded, err := decodePCM16WAV(raw)
	if err != nil || len(decoded.samples) < 64 {
		return nil
	}
	return &eridianSample{
		sampleRate: float64(decoded.sampleRate),
		rootHz:     rootHz,
		samples:    decoded.samples,
	}
}

// selectEridianAcousticMotif chooses movie-inspired Eridian acoustic chord gestures
// (pitched-down ocarina, low clarinet, breathy flute, didgeridoo drone, and organic pitch glides).
func selectEridianAcousticMotif(text, expression string) eridianAcousticMotif {
	motif, _, _ := selectEridianChords(text, expression)
	lower := strings.ToLower(strings.TrimSpace(text))
	expr := strings.ToLower(strings.TrimSpace(expression))
	isQuestion := expr == "curious" || expr == "confused" || strings.HasSuffix(lower, "?") || strings.Contains(lower, "question?")

	var outro *eridianAcousticTone
	if isQuestion {
		// Signature rising Eridian question inflection (smooth upward ceramic-ocarina + flute glide).
		outro = &eridianAcousticTone{
			freqs:      []float64{196.00, 293.66, 369.99}, // G3 - D4 - F#4
			durSec:     0.30,
			glideStart: 0.92,
			glideEnd:   1.12,
		}
	}

	switch motif {
	case "amaze":
		// Sweeping upward humpback-whale / pitched-down ocarina E-major swell.
		return eridianAcousticMotif{
			name:    "amaze",
			stepSec: 0.19,
			intro: []eridianAcousticTone{
				{freqs: []float64{164.81, 207.65, 246.94}, durSec: 0.28, glideStart: 0.90, glideEnd: 1.03}, // E3-G#3-B3
				{freqs: []float64{246.94, 329.63, 415.30}, durSec: 0.34, glideStart: 0.95, glideEnd: 1.06}, // B3-E4-G#4
			},
			outro:      outro,
			mix:        eridianTimbreMix{ocarina: 0.42, ocarinaVib: 0.24, clarinet: 0.14, flute: 0.26, didgeridoo: 0.20},
			underlayHz: []float64{164.81, 246.94, 329.63},
		}

	case "fist_bump":
		// Joyful resonant fifths with lively hollow ocarina + warm clarinet punch.
		return eridianAcousticMotif{
			name:    "fist_bump",
			stepSec: 0.17,
			intro: []eridianAcousticTone{
				{freqs: []float64{130.81, 196.00, 261.63}, durSec: 0.24, glideStart: 0.95, glideEnd: 1.02}, // C3-G3-C4
				{freqs: []float64{196.00, 293.66, 392.00}, durSec: 0.30, glideStart: 0.97, glideEnd: 1.04}, // G3-D4-G4
			},
			outro:      outro,
			mix:        eridianTimbreMix{ocarina: 0.44, ocarinaVib: 0.18, clarinet: 0.24, flute: 0.18, didgeridoo: 0.22},
			underlayHz: []float64{130.81, 196.00, 293.66},
		}

	case "sleep":
		// Gentle descending hollow ceramic lullaby.
		return eridianAcousticMotif{
			name:    "sleep",
			stepSec: 0.22,
			intro: []eridianAcousticTone{
				{freqs: []float64{174.61, 220.00, 261.63}, durSec: 0.32, glideStart: 1.02, glideEnd: 0.96}, // F3-A3-C4
				{freqs: []float64{130.81, 174.61, 220.00}, durSec: 0.36, glideStart: 1.01, glideEnd: 0.92}, // C3-F3-A3
			},
			outro:      outro,
			mix:        eridianTimbreMix{ocarina: 0.48, ocarinaVib: 0.22, clarinet: 0.14, flute: 0.28, didgeridoo: 0.18},
			underlayHz: []float64{130.81, 174.61, 220.00},
		}

	case "warning":
		// Tense, raspy contra-clarinet & didgeridoo minor/diminished alert.
		return eridianAcousticMotif{
			name:    "warning",
			stepSec: 0.18,
			intro: []eridianAcousticTone{
				{freqs: []float64{146.83, 174.61, 207.65}, durSec: 0.26, glideStart: 1.03, glideEnd: 0.96}, // D3-F3-Ab3
				{freqs: []float64{138.59, 164.81, 196.00}, durSec: 0.30, glideStart: 1.02, glideEnd: 0.94}, // C#3-E3-G3
			},
			outro:      outro,
			mix:        eridianTimbreMix{ocarina: 0.22, ocarinaVib: 0.10, clarinet: 0.48, flute: 0.12, didgeridoo: 0.34},
			underlayHz: []float64{138.59, 174.61, 207.65},
		}

	case "warm":
		// Lush warm major-7th ceramic ocarina + breathy flute harmony.
		return eridianAcousticMotif{
			name:    "warm",
			stepSec: 0.20,
			intro: []eridianAcousticTone{
				{freqs: []float64{174.61, 220.00, 261.63}, durSec: 0.28, glideStart: 0.96, glideEnd: 1.01}, // F3-A3-C4
				{freqs: []float64{174.61, 220.00, 329.63}, durSec: 0.32, glideStart: 0.98, glideEnd: 1.02}, // F3-A3-E4
			},
			outro:      outro,
			mix:        eridianTimbreMix{ocarina: 0.44, ocarinaVib: 0.26, clarinet: 0.18, flute: 0.28, didgeridoo: 0.16},
			underlayHz: []float64{174.61, 220.00, 261.63},
		}

	case "question":
		// Inquisitive rising two-chord call (pitched-down ocarina + breathy flute upward glide).
		return eridianAcousticMotif{
			name:    "question",
			stepSec: 0.17,
			intro: []eridianAcousticTone{
				{freqs: []float64{146.83, 220.00, 293.66}, durSec: 0.25, glideStart: 0.94, glideEnd: 1.03}, // D3-A3-D4
				{freqs: []float64{164.81, 246.94, 369.99}, durSec: 0.30, glideStart: 0.95, glideEnd: 1.09}, // E3-B3-F#4
			},
			outro:      outro,
			mix:        eridianTimbreMix{ocarina: 0.46, ocarinaVib: 0.22, clarinet: 0.20, flute: 0.24, didgeridoo: 0.18},
			underlayHz: []float64{146.83, 220.00, 293.66},
		}

	case "happy":
		// Warm rising Eridian triad with buoyant ocarina vibrato.
		return eridianAcousticMotif{
			name:    "happy",
			stepSec: 0.155,
			intro: []eridianAcousticTone{
				{freqs: []float64{130.81, 164.81, 196.00}, durSec: 0.22, glideStart: 0.95, glideEnd: 1.02}, // C3-E3-G3
				{freqs: []float64{196.00, 246.94, 293.66}, durSec: 0.24, glideStart: 0.97, glideEnd: 1.03}, // G3-B3-D4
				{freqs: []float64{261.63, 329.63, 392.00}, durSec: 0.28, glideStart: 0.98, glideEnd: 1.04}, // C4-E4-G4
			},
			outro:      outro,
			mix:        eridianTimbreMix{ocarina: 0.44, ocarinaVib: 0.24, clarinet: 0.18, flute: 0.24, didgeridoo: 0.18},
			underlayHz: []float64{130.81, 196.00, 261.63},
		}

	default:
		// Deep resonant Eridian fifth + major triad (ocarina + low clarinet + didgeridoo).
		return eridianAcousticMotif{
			name:    "default",
			stepSec: 0.19,
			intro: []eridianAcousticTone{
				{freqs: []float64{110.00, 164.81, 277.18}, durSec: 0.26, glideStart: 0.94, glideEnd: 1.01}, // A2-E3-C#4
				{freqs: []float64{123.47, 185.00, 293.66}, durSec: 0.30, glideStart: 0.96, glideEnd: 1.02}, // B2-F#3-D4
			},
			outro:      outro,
			mix:        eridianTimbreMix{ocarina: 0.44, ocarinaVib: 0.18, clarinet: 0.26, flute: 0.20, didgeridoo: 0.24},
			underlayHz: []float64{110.00, 164.81, 220.00},
		}
	}
}

// renderAcousticEridianTone layers real CC0 acoustic samples (ocarina, clarinet, flute, didgeridoo)
// pitch-shifted with smooth organic glides to recreate Rocky's five-organ Eridian chords.
func renderAcousticEridianTone(
	dst []float64,
	start int,
	sampleRate float64,
	tone eridianAcousticTone,
	mix eridianTimbreMix,
	gain float64,
	bank *eridianSampleBank,
) {
	n := int(sampleRate * tone.durSec)
	if n <= 0 || len(tone.freqs) == 0 || gain <= 0 {
		return
	}
	if bank == nil {
		renderChord(dst, start, sampleRate, tone.freqs, tone.durSec, gain)
		return
	}

	// Render the acoustic chord into a local buffer so we can normalize peak cleanly and apply granite resonance.
	buf := make([]float64, n)
	perVoice := 1.0 / float64(len(tone.freqs))

	// Layer 1: Deep didgeridoo earthen drone anchored near the chord root (one octave below if needed).
	if bank.didgeridoo != nil && mix.didgeridoo > 0.01 {
		rootHz := tone.freqs[0]
		droneHz := rootHz
		for droneHz > 135.0 {
			droneHz *= 0.5
		}
		mixSampleVoice(buf, sampleRate, bank.didgeridoo, droneHz, tone.glideStart, tone.glideEnd, mix.didgeridoo*0.85, 0.035, 0.10)
	}

	// Layer 2: Multi-organ chord notes across pitched-down ocarina, low clarinet, and breathy flute.
	for idx, f := range tone.freqs {
		// Slight organic detune / spread across Rocky's vocal organs.
		detune := 1.0 + float64(idx-1)*0.0025

		if bank.ocarina != nil && mix.ocarina > 0.01 {
			mixSampleVoice(buf, sampleRate, bank.ocarina, f*detune, tone.glideStart, tone.glideEnd, mix.ocarina*perVoice, 0.024, 0.11)
		}
		if bank.ocarinaVib != nil && mix.ocarinaVib > 0.01 && idx >= len(tone.freqs)-1 {
			// Expressive vibrato ocarina blooms gently on the upper melody voice.
			mixSampleVoice(buf, sampleRate, bank.ocarinaVib, f*detune, tone.glideStart, tone.glideEnd, mix.ocarinaVib*0.75, 0.040, 0.12)
		}
		if bank.clarinet != nil && mix.clarinet > 0.01 && idx <= 1 {
			// Warm hollow chalumeau clarinet reinforces the lower/middle chord voices.
			mixSampleVoice(buf, sampleRate, bank.clarinet, f, tone.glideStart, tone.glideEnd, mix.clarinet*perVoice*1.15, 0.028, 0.10)
		}
		if bank.flute != nil && mix.flute > 0.01 && idx >= 1 {
			// Breathy low flute adds organic airy overtones to middle/upper voices.
			mixSampleVoice(buf, sampleRate, bank.flute, f, tone.glideStart, tone.glideEnd, mix.flute*perVoice, 0.032, 0.12)
		}
	}

	// Apply granite stone body resonance + normalize so chordGain controls loudness predictably.
	applyGraniteResonance(buf, sampleRate, 0.28)

	var peak float64
	for _, s := range buf {
		if a := math.Abs(s); a > peak {
			peak = a
		}
	}
	if peak < 1e-6 {
		return
	}
	scale := gain / peak
	for i := 0; i < n && start+i < len(dst); i++ {
		dst[start+i] += buf[i] * scale
	}
}

func mixSampleVoice(
	dst []float64,
	dstSR float64,
	sample *eridianSample,
	targetHz float64,
	glideStart float64,
	glideEnd float64,
	weight float64,
	attackSec float64,
	releaseSec float64,
) {
	if sample == nil || len(sample.samples) < 8 || targetHz <= 0 || weight <= 0 {
		return
	}
	if glideStart <= 0 {
		glideStart = 1.0
	}
	if glideEnd <= 0 {
		glideEnd = 1.0
	}

	n := len(dst)
	attack := max(1, int(dstSR*attackSec))
	release := max(1, int(dstSR*releaseSec))
	if attack+release > n {
		attack = max(1, n/3)
		release = max(1, n/2)
	}

	baseRatio := (targetHz / sample.rootHz) * (sample.sampleRate / dstSR)
	src := sample.samples
	srcLen := len(src)
	// Skip the first ~25ms of the raw sample if we have plenty of length, keeping steady breathy body
	// while preserving natural acoustic attack.
	pos := 0.0
	loopStart := float64(min(srcLen/4, int(sample.sampleRate*0.18)))
	loopEnd := float64(max(int(loopStart)+64, srcLen-int(sample.sampleRate*0.08)))
	loopLen := loopEnd - loopStart

	for i := 0; i < n; i++ {
		progress := float64(i) / float64(max(1, n-1))
		// Smooth S-curve pitch glide (organic whale / Eridian vocal bend).
		smooth := progress * progress * (3.0 - 2.0*progress)
		glide := glideStart + (glideEnd-glideStart)*smooth
		// Subtle organic breath micro-vibrato (~5.2 Hz, +/- 0.35%).
		vib := 1.0 + 0.0035*math.Sin(2.0*math.Pi*5.2*float64(i)/dstSR)

		// Wrap smoothly inside the sustain body if playback reaches the tail.
		if pos >= loopEnd && loopLen > 32 {
			pos = loopStart + math.Mod(pos-loopStart, loopLen)
		}

		idx := int(pos)
		if idx >= srcLen-1 {
			idx = srcLen - 2
		}
		frac := pos - float64(idx)
		val := src[idx]*(1.0-frac) + src[idx+1]*frac

		// Envelope: smooth wind swell + natural acoustic decay.
		env := 1.0
		if i < attack {
			env = float64(i) / float64(attack)
		} else if i >= n-release {
			rem := float64(n-1-i) / float64(release)
			env = rem * rem
		} else {
			holdPos := float64(i-attack) / float64(max(1, n-attack-release))
			env = 1.0 - 0.18*holdPos
		}

		dst[i] += val * weight * env
		pos += baseRatio * glide * vib
	}
}

// applyGraniteResonance adds tight, heavily damped stony modal cavity reflections
// inspired by the movie's granite-slab transducer technique, fusing individual instruments
// into a cohesive organic Eridian timbre.
func applyGraniteResonance(samples []float64, sampleRate, amount float64) {
	if len(samples) < 32 || amount <= 0 {
		return
	}
	taps := []struct {
		ms   float64
		gain float64
	}{
		{3.1, 0.34},
		{5.7, -0.26},
		{9.3, 0.20},
		{14.8, 0.14},
	}

	dry := append([]float64(nil), samples...)
	// Gentle warm low-pass (~2600 Hz) on the stone reflection bus removes harshness.
	lpRC := 1.0 / (2.0 * math.Pi * 2600.0)
	dt := 1.0 / sampleRate
	lpAlpha := dt / (lpRC + dt)

	wet := make([]float64, len(samples))
	for _, tap := range taps {
		delay := max(1, int(sampleRate*tap.ms/1000.0))
		for i := delay; i < len(samples); i++ {
			wet[i] += dry[i-delay] * tap.gain
		}
	}

	var prevLP float64
	for i := range samples {
		prevLP += lpAlpha * (wet[i] - prevLP)
		samples[i] = dry[i]*(1.0-amount*0.35) + prevLP*amount
	}
}

// renderAcousticSpeechUnderlay softly tracks Rocky's spoken amplitude envelope with a warm
// pitched-down ocarina + didgeridoo harmonic bed so his voice carries organic movie-like
// chordal resonance without muddying speech intelligibility.
func renderAcousticSpeechUnderlay(
	dst []float64,
	speechStart int,
	speech []float64,
	sampleRate float64,
	motif eridianAcousticMotif,
	gain float64,
	bank *eridianSampleBank,
) {
	if len(speech) == 0 || gain <= 0 || len(motif.underlayHz) == 0 {
		return
	}
	if bank == nil || (bank.ocarina == nil && bank.clarinet == nil && bank.didgeridoo == nil) {
		chords := make([][]float64, 0, len(motif.intro))
		for _, t := range motif.intro {
			chords = append(chords, t.freqs)
		}
		renderSpeechUnderlayChords(dst, speechStart, speech, sampleRate, chords, gain)
		return
	}

	// Build a continuous warm organic bed from the real acoustic samples across the speech duration.
	bed := make([]float64, len(speech))
	rootHz := motif.underlayHz[0]
	if bank.ocarina != nil {
		mixSampleVoice(bed, sampleRate, bank.ocarina, rootHz, 0.99, 1.01, 0.50, 0.04, 0.08)
		if len(motif.underlayHz) > 1 {
			mixSampleVoice(bed, sampleRate, bank.ocarina, motif.underlayHz[1], 1.0, 1.01, 0.35, 0.05, 0.08)
		}
	}
	if bank.clarinet != nil {
		mixSampleVoice(bed, sampleRate, bank.clarinet, rootHz, 1.0, 1.0, 0.30, 0.04, 0.08)
	}
	if bank.didgeridoo != nil {
		droneHz := rootHz
		for droneHz > 125.0 {
			droneHz *= 0.5
		}
		mixSampleVoice(bed, sampleRate, bank.didgeridoo, droneHz, 1.0, 1.0, 0.32, 0.05, 0.08)
	}
	applyGraniteResonance(bed, sampleRate, 0.25)

	var bedPeak float64
	for _, s := range bed {
		if a := math.Abs(s); a > bedPeak {
			bedPeak = a
		}
	}
	if bedPeak < 1e-6 {
		return
	}
	bedScale := gain / bedPeak

	attackCoeff := 1.0 - math.Exp(-1.0/(sampleRate*0.020))
	releaseCoeff := 1.0 - math.Exp(-1.0/(sampleRate*0.110))
	speechPeak := measureActiveRMS(speech) * 2.2
	if speechPeak < 0.08 {
		speechPeak = 0.08
	}

	var env float64
	for i, s := range speech {
		level := math.Abs(s) / speechPeak
		if level > 1.0 {
			level = 1.0
		}
		if level > env {
			env += (level - env) * attackCoeff
		} else {
			env += (level - env) * releaseCoeff
		}
		if env < 0.06 {
			continue
		}
		dstIdx := speechStart + i
		if dstIdx < len(dst) {
			dst[dstIdx] += bed[i] * bedScale * env
		}
	}
}
