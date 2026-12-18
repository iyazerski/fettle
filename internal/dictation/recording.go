package dictation

import (
	"encoding/binary"
	"math"
	"slices"
	"time"
)

const MaxDuration = 5 * time.Minute

// Recording contains mono signed 16-bit little-endian PCM at the mic's native rate.
type Recording struct {
	PCM        []byte
	SampleRate int
}

// Append consumes one audio tap and returns the waveform level and whether
// the recording reached Quill's five-minute or 32 MiB limit.
func (r *Recording) Append(samples []float32, rate int) (level float32, full bool) {
	if r.SampleRate != 0 && r.SampleRate != rate {
		return 0, true
	}
	r.SampleRate = rate
	limit := min(int(MaxDuration/time.Second)*rate, 16<<20)
	n := min(len(samples), limit-len(r.PCM)/2)
	if n <= 0 {
		return 0, len(r.PCM)/2 >= limit
	}
	r.PCM = slices.Grow(r.PCM, n*2)
	var sum float64
	for _, sample := range samples[:n] {
		sum += float64(sample * sample)
		value := int16(min(32767, max(-32768, sample*32768)))
		r.PCM = binary.LittleEndian.AppendUint16(r.PCM, uint16(value))
	}
	db := 10 * math.Log10(sum/float64(n))
	return float32(min(1, max(0, (db+50)/40))), len(r.PCM)/2 == limit
}
