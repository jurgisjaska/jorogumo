package speaker

import (
	"encoding/binary"
	"errors"
	"math"
)

const (
	acousticBands    = 24
	acousticDim      = acousticBands*2 + 4 // 24 Mel means + 24 Mel stds + log-F0 mean/std + spectral centroid/rolloff
	minSpeechSamples = 3200                // >= 200ms at 16 kHz
)

// ExtractAcousticEmbedding computes a lightweight pure-Go speaker feature vector
// (voiced-frame log-Mel filterbank statistics + pitch/F0 + spectral shape) from PCM16 WAV bytes.
// Used automatically as a zero-dependency fallback when MLX CAM++ is unavailable (e.g. unit tests or non-Mac hosts).
func ExtractAcousticEmbedding(wavBytes []byte) ([]float64, float64, error) {
	samples, sampleRate, err := decodePCM16Mono(wavBytes)
	if err != nil {
		return nil, 0, err
	}
	duration := float64(len(samples)) / float64(sampleRate)
	if len(samples) < minSpeechSamples {
		return nil, duration, errors.New("audio too short for speaker identification")
	}

	frameSize := 400 // 25ms at 16kHz (scaled proportionally for other rates)
	hopSize := 160   // 10ms
	if sampleRate != 16000 {
		frameSize = max(128, int(float64(sampleRate)*0.025))
		hopSize = max(64, int(float64(sampleRate)*0.010))
	}
	fftSize := 1
	for fftSize < frameSize {
		fftSize <<= 1
	}

	window := make([]float64, frameSize)
	for i := range window {
		window[i] = 0.54 - 0.46*math.Cos(2*math.Pi*float64(i)/float64(frameSize-1))
	}

	melBank := buildMelFilterbank(acousticBands, fftSize, float64(sampleRate), 80.0, math.Min(7600.0, float64(sampleRate)/2.0))

	var frameMel [][]float64
	var f0Vals []float64
	var centroids []float64
	var rolloffs []float64

	// Compute peak frame RMS to adaptively gate silence.
	peakRMS := 0.0
	for pos := 0; pos+frameSize <= len(samples); pos += hopSize {
		rms := frameRMS(samples[pos : pos+frameSize])
		if rms > peakRMS {
			peakRMS = rms
		}
	}
	rmsGate := math.Max(0.004, peakRMS*0.10)

	re := make([]float64, fftSize)
	im := make([]float64, fftSize)
	power := make([]float64, fftSize/2+1)

	for pos := 0; pos+frameSize <= len(samples); pos += hopSize {
		frame := samples[pos : pos+frameSize]
		if frameRMS(frame) < rmsGate {
			continue
		}

		for i := range re {
			re[i] = 0
			im[i] = 0
		}
		for i := 0; i < frameSize; i++ {
			re[i] = frame[i] * window[i]
		}
		fftRadix2(re, im)

		totalPower := 1e-12
		weightedFreq := 0.0
		binHz := float64(sampleRate) / float64(fftSize)
		for k := 0; k <= fftSize/2; k++ {
			p := re[k]*re[k] + im[k]*im[k]
			power[k] = p
			totalPower += p
			weightedFreq += p * float64(k) * binHz
		}
		centroids = append(centroids, math.Log1p(weightedFreq/totalPower))

		cum := 0.0
		rolloffHz := 0.0
		for k := 0; k <= fftSize/2; k++ {
			cum += power[k]
			if cum >= 0.85*totalPower {
				rolloffHz = float64(k) * binHz
				break
			}
		}
		rolloffs = append(rolloffs, math.Log1p(rolloffHz))

		mels := make([]float64, acousticBands)
		for b := 0; b < acousticBands; b++ {
			sum := 1e-10
			for k, w := range melBank[b] {
				if w > 0 {
					sum += w * power[k]
				}
			}
			mels[b] = math.Log(sum)
		}
		frameMel = append(frameMel, mels)

		if f0 := estimateFrameF0(frame, sampleRate); f0 > 0 {
			f0Vals = append(f0Vals, math.Log(f0))
		}
	}

	if len(frameMel) < 4 {
		return nil, duration, errors.New("insufficient voiced speech in audio clip")
	}

	vec := make([]float64, acousticDim)
	for b := 0; b < acousticBands; b++ {
		var mean float64
		for _, m := range frameMel {
			mean += m[b]
		}
		mean /= float64(len(frameMel))
		var variance float64
		for _, m := range frameMel {
			d := m[b] - mean
			variance += d * d
		}
		std := math.Sqrt(variance / float64(len(frameMel)))
		vec[b] = mean
		vec[acousticBands+b] = std
	}

	// Cepstral-like mean removal across mel bands for channel invariance.
	var melGlobal float64
	for b := 0; b < acousticBands; b++ {
		melGlobal += vec[b]
	}
	melGlobal /= float64(acousticBands)
	for b := 0; b < acousticBands; b++ {
		vec[b] -= melGlobal
	}

	// Weight pitch (log-F0) strongly because adult male / adult female / child F0 is highly discriminative.
	f0Mean, f0Std := meanStd(f0Vals)
	vec[acousticBands*2] = (f0Mean - 5.1) * 4.0 // centered around ~165 Hz
	vec[acousticBands*2+1] = f0Std * 2.0
	cMean, _ := meanStd(centroids)
	rMean, _ := meanStd(rolloffs)
	vec[acousticBands*2+2] = (cMean - 7.0) * 1.5
	vec[acousticBands*2+3] = (rMean - 7.8) * 1.5

	return NormalizeVector(vec), duration, nil
}

func decodePCM16Mono(data []byte) ([]float64, int, error) {
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, errors.New("unsupported audio format: expected RIFF WAVE")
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
			if chunkID == "data" && offset <= len(data) {
				pcmBytes = data[offset:]
				break
			}
			return nil, 0, errors.New("malformed WAV chunk")
		}
		switch chunkID {
		case "fmt ":
			if chunkSize < 16 {
				return nil, 0, errors.New("invalid WAV fmt chunk")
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
		return nil, 0, errors.New("unsupported WAV encoding: expected 16-bit PCM")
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
	return samples, int(sampleRate), nil
}

func frameRMS(frame []float64) float64 {
	var sum float64
	for _, s := range frame {
		sum += s * s
	}
	return math.Sqrt(sum / float64(len(frame)))
}

func estimateFrameF0(frame []float64, sampleRate int) float64 {
	minLag := max(2, sampleRate/420) // up to 420 Hz (children)
	maxLag := min(len(frame)/2, sampleRate/65)
	if minLag >= maxLag {
		return 0
	}

	var energy float64
	for _, s := range frame {
		energy += s * s
	}
	if energy < 1e-6 {
		return 0
	}

	bestLag := 0
	bestCorr := 0.0
	for lag := minLag; lag <= maxLag; lag++ {
		var corr, e1, e2 float64
		for i := 0; i < len(frame)-lag; i++ {
			a := frame[i]
			b := frame[i+lag]
			corr += a * b
			e1 += a * a
			e2 += b * b
		}
		denom := math.Sqrt(e1*e2) + 1e-12
		norm := corr / denom
		if norm > bestCorr {
			bestCorr = norm
			bestLag = lag
		}
	}
	if bestCorr < 0.45 || bestLag == 0 {
		return 0
	}
	return float64(sampleRate) / float64(bestLag)
}

func meanStd(vals []float64) (float64, float64) {
	if len(vals) == 0 {
		return 0, 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	mean := sum / float64(len(vals))
	var variance float64
	for _, v := range vals {
		d := v - mean
		variance += d * d
	}
	return mean, math.Sqrt(variance / float64(len(vals)))
}

func hzToMel(hz float64) float64 {
	return 1127.0 * math.Log(1.0+hz/700.0)
}

func melToHz(mel float64) float64 {
	return 700.0 * (math.Exp(mel/1127.0) - 1.0)
}

func buildMelFilterbank(numBands, fftSize int, sampleRate, lowHz, highHz float64) [][]float64 {
	lowMel := hzToMel(lowHz)
	highMel := hzToMel(highHz)
	melPoints := make([]float64, numBands+2)
	for i := range melPoints {
		melPoints[i] = lowMel + float64(i)*(highMel-lowMel)/float64(numBands+1)
	}
	binCount := fftSize/2 + 1
	bins := make([]float64, numBands+2)
	for i, m := range melPoints {
		bins[i] = math.Floor(float64(fftSize+1) * melToHz(m) / sampleRate)
	}

	bank := make([][]float64, numBands)
	for m := 0; m < numBands; m++ {
		bank[m] = make([]float64, binCount)
		left := bins[m]
		center := bins[m+1]
		right := bins[m+2]
		for k := int(left); k < int(center) && k < binCount; k++ {
			if k >= 0 && center > left {
				bank[m][k] = (float64(k) - left) / (center - left)
			}
		}
		for k := int(center); k <= int(right) && k < binCount; k++ {
			if k >= 0 && right > center {
				bank[m][k] = (right - float64(k)) / (right - center)
			}
		}
	}
	return bank
}

func fftRadix2(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		ang := -2.0 * math.Pi / float64(length)
		wlenRe := math.Cos(ang)
		wlenIm := math.Sin(ang)
		half := length >> 1
		for i := 0; i < n; i += length {
			wRe, wIm := 1.0, 0.0
			for j := 0; j < half; j++ {
				uRe, uIm := re[i+j], im[i+j]
				vRe := re[i+j+half]*wRe - im[i+j+half]*wIm
				vIm := re[i+j+half]*wIm + im[i+j+half]*wRe
				re[i+j] = uRe + vRe
				im[i+j] = uIm + vIm
				re[i+j+half] = uRe - vRe
				im[i+j+half] = uIm - vIm
				nextRe := wRe*wlenRe - wIm*wlenIm
				wIm = wRe*wlenIm + wIm*wlenRe
				wRe = nextRe
			}
		}
	}
}
