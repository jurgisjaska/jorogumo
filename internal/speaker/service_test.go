package speaker

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeTestVoiceWAV(sampleRate int, durationSec, baseFreqHz float64) []byte {
	n := int(float64(sampleRate) * durationSec)
	pcm := make([]byte, n*2)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(sampleRate)
		// Fundamental + 2nd & 3rd harmonics to simulate distinct vocal tract / pitch profiles.
		s := 0.45*math.Sin(2*math.Pi*baseFreqHz*t) +
			0.25*math.Sin(2*math.Pi*baseFreqHz*2.0*t) +
			0.15*math.Sin(2*math.Pi*baseFreqHz*3.0*t)
		v := int16(math.Max(-1, math.Min(1, s)) * 30000)
		binary.LittleEndian.PutUint16(pcm[i*2:i*2+2], uint16(v))
	}

	buf := bytes.NewBuffer(make([]byte, 0, 44+len(pcm)))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+len(pcm)))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(len(pcm)))
	buf.Write(pcm)
	return buf.Bytes()
}

func TestSpeakerAcousticEmbeddingAndMatching(t *testing.T) {
	svc := CreateService(Config{Enabled: false}) // force pure-Go acoustic path

	maleWAV := makeTestVoiceWAV(16000, 1.0, 115.0)
	femaleWAV := makeTestVoiceWAV(16000, 1.0, 215.0)
	childWAV := makeTestVoiceWAV(16000, 1.0, 315.0)

	maleEmb, err := svc.Embed(context.Background(), maleWAV, "jurgis.wav")
	require.NoError(t, err)
	femaleEmb, err := svc.Embed(context.Background(), femaleWAV, "danute.wav")
	require.NoError(t, err)
	childEmb, err := svc.Embed(context.Background(), childWAV, "ema.wav")
	require.NoError(t, err)

	candidates := []Candidate{
		{MemberID: "jurgis", Name: "Jurgis", Engine: maleEmb.Engine, Centroid: maleEmb.Embedding, Embeddings: [][]float64{maleEmb.Embedding}},
		{MemberID: "danute", Name: "Danutė", Engine: femaleEmb.Engine, Centroid: femaleEmb.Embedding, Embeddings: [][]float64{femaleEmb.Embedding}},
		{MemberID: "ema", Name: "Ema", Engine: childEmb.Engine, Centroid: childEmb.Embedding, Embeddings: [][]float64{childEmb.Embedding}},
	}

	probeMale := makeTestVoiceWAV(16000, 0.8, 118.0)
	matchMale, err := svc.Identify(context.Background(), probeMale, "probe.wav", candidates)
	require.NoError(t, err)
	assert.True(t, matchMale.Matched)
	assert.Equal(t, "Jurgis", matchMale.Name)

	probeChild := makeTestVoiceWAV(16000, 0.8, 310.0)
	matchChild, err := svc.Identify(context.Background(), probeChild, "probe.wav", candidates)
	require.NoError(t, err)
	assert.True(t, matchChild.Matched)
	assert.Equal(t, "Ema", matchChild.Name)
}

func TestMatchEmbeddingRespectsThresholdsAndMargin(t *testing.T) {
	v1 := NormalizeVector([]float64{1, 0, 0, 0})
	v2 := NormalizeVector([]float64{0, 1, 0, 0})
	candidates := []Candidate{
		{MemberID: "jurgis", Name: "Jurgis", Engine: EngineCAMPPlusMLX, Centroid: v1},
		{MemberID: "danute", Name: "Danutė", Engine: EngineCAMPPlusMLX, Centroid: v2},
	}

	// Clear match.
	clear := MatchEmbedding(NormalizeVector([]float64{0.92, 0.2, 0, 0}), EngineCAMPPlusMLX, 15, candidates)
	assert.True(t, clear.Matched)
	assert.Equal(t, "Jurgis", clear.Name)

	// Ambiguous midpoint -> should reject due to margin < 0.05.
	ambig := MatchEmbedding(NormalizeVector([]float64{0.71, 0.70, 0, 0}), EngineCAMPPlusMLX, 15, candidates)
	assert.False(t, ambig.Matched)

	// Orthogonal / unknown guest -> below threshold.
	unknown := MatchEmbedding(NormalizeVector([]float64{0, 0, 1, 0}), EngineCAMPPlusMLX, 15, candidates)
	assert.False(t, unknown.Matched)
}
