package dictation

import (
	"math"
	"time"
)

const MaxDuration = 5 * time.Minute
const sampleRate = 16000

// Recording holds mono 16 kHz samples from the native audio converter.
type Recording []float32

func (r *Recording) Append(samples []float32) (level float32, full bool) {
	const limit = int(MaxDuration/time.Second) * sampleRate
	n := min(len(samples), limit-len(*r))
	if n == 0 {
		return 0, len(*r) == limit
	}
	*r = append(*r, samples[:n]...)
	var sum float64
	for _, sample := range samples[:n] {
		sum += float64(sample * sample)
	}
	db := 10 * math.Log10(sum/float64(n))
	return float32(min(1, max(0, (db+50)/40))), len(*r) == limit
}
