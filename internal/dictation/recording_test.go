package dictation_test

import (
	"context"
	"testing"

	"github.com/iyazerski/fettle/internal/dictation"
)

func TestRecordingLimit(t *testing.T) {
	const limit = 5 * 60 * 16000
	r := make(dictation.Recording, limit-1, limit)
	if _, full := r.Append([]float32{0.5, 1}); !full || len(r) != limit || r[limit-1] != 0.5 {
		t.Fatal("expected the recording to stop at five minutes")
	}
}

func TestCanceledDictation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	client := dictation.Client{Dir: t.TempDir()}
	if err := client.Install(ctx, func(int) { t.Fatal("unexpected download") }); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err := client.Transcribe(ctx, dictation.Recording{1}, nil); err != context.Canceled {
		t.Fatal(err)
	}
}
