package dictation_test

import (
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/iyazerski/fettle/internal/dictation"
)

// Run the test executable as a local protocol peer, without downloading a model.
func TestMain(m *testing.M) {
	if os.Getenv("FETTLE_TEST_QUILL") == "1" {
		switch os.Args[1] {
		case "install":
			fmt.Println(`{"progress":42}`)
			fmt.Println(`{"installed":true}`)
		case "serve":
			serve()
		}
		return
	}
	os.Exit(m.Run())
}

func serve() {
	fmt.Println(`{"ready":1}`)
	for n := 1; ; n++ {
		var size uint32
		if err := binary.Read(os.Stdin, binary.BigEndian, &size); err != nil || size > 65536 {
			return
		}
		header := make([]byte, size)
		var request struct {
			Bytes      int      `json:"bytes"`
			SampleRate int      `json:"sampleRate"`
			Vocabulary []string `json:"vocabulary"`
		}
		if _, err := io.ReadFull(os.Stdin, header); err != nil || json.Unmarshal(header, &request) != nil || request.Vocabulary == nil {
			return
		}
		if request.Bytes != 6 || request.SampleRate != 48000 {
			return
		}
		audio := make([]byte, request.Bytes)
		if _, err := io.ReadFull(os.Stdin, audio); err != nil || !slices.Equal(audio, []byte{0, 128, 0, 0, 255, 127}) {
			return
		}
		if slices.Contains(request.Vocabulary, "wait") {
			_, _ = io.Copy(io.Discard, os.Stdin)
			return
		}
		fmt.Printf("{\"text\":%q}\n", fmt.Sprint(n, request.Vocabulary))
	}
}

func TestQuill(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FETTLE_TEST_QUILL", "1")
	client := dictation.Client{Binary: binary}
	defer client.Close()
	var progress int
	if err := client.Install(t.Context(), func(p int) { progress = p }); err != nil || progress != 42 {
		t.Fatalf("installation: progress=%d err=%v", progress, err)
	}
	audio := make(chan dictation.Recording, 1)
	var r dictation.Recording
	r.Append([]float32{-1, 0, 1}, 48000)
	for _, tc := range []struct {
		terms []string
		want  string
	}{
		{[]string{"Fettle", "São Paulo"}, "1 [Fettle São Paulo]"},
		{nil, "2 []"},
		{[]string{"wait"}, ""},
		{nil, "1 []"},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		if tc.want == "" {
			time.AfterFunc(100*time.Millisecond, cancel)
		}
		audio <- r
		got, err := client.Transcribe(ctx, audio, tc.terms)
		cancel()
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Fatalf("terms %v: got %q, %v, want %q", tc.terms, got, err, tc.want)
		}
	}
}

func TestRecordingLimits(t *testing.T) {
	for _, rate := range []int{8000, 192000} {
		var r dictation.Recording
		want := min(2*rate*300, 32<<20)
		r.PCM = make([]byte, want-2, want)
		_, full := r.Append([]float32{0.5, 0.5}, rate)
		if !full || len(r.PCM) != want {
			t.Fatalf("%d Hz: captured %d bytes, full=%v", rate, len(r.PCM), full)
		}
	}
}
