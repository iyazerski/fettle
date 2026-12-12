package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAPIStreamsOnlyCompleteAnswers(t *testing.T) {
	deltas := "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"the \"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"text\"}}]}\n\n"

	cases := []struct {
		end     string
		wantErr string
	}{
		{"data: [DONE]\n\n", ""},
		{"data: " + strings.Repeat("x", 2<<20) + "\ndata: " + strings.Repeat("y", 2<<20) + "\n\n", "stream event too large"},
		{"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n", ""},
		{"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\n", "the answer was cut off (length)"},
		{"", "the answer stopped early"},
	}

	for _, tc := range cases {
		var gotAuth string
		var gotBody map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/chat/completions" {
				t.Errorf("unexpected path %s", r.URL.Path)
			}
			gotAuth = r.Header.Get("Authorization")
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &gotBody)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, deltas+tc.end)
		}))

		b := Backend{Kind: BackendAPI, Base: srv.URL + "/v1", Key: "sk-1"}
		var answer strings.Builder
		err := b.Stream(context.Background(), srv.Client(), Ask{
			System: "Fix it.",
			Text:   "teh text",
			Model:  "m1",
			Effort: EffortLow,
		}, func(d string) { answer.WriteString(d) })
		srv.Close()

		if tc.wantErr == "" && err != nil {
			t.Fatalf("end=%q unexpected err: %v", tc.end, err)
		}
		if tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr) {
			t.Fatalf("end=%q err=%v, want %q", tc.end, err, tc.wantErr)
		}
		if answer.String() != "the text" {
			t.Fatalf("answer=%q, want %q", answer.String(), "the text")
		}
		if gotAuth != "Bearer sk-1" {
			t.Fatalf("auth=%q", gotAuth)
		}
		if gotBody["model"] != "m1" || gotBody["reasoning_effort"] != "low" {
			t.Fatalf("body=%v", gotBody)
		}
	}
}

func TestModelRejectingEffortRetriesWithoutIt(t *testing.T) {
	var efforts []any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		efforts = append(efforts, body["reasoning_effort"])
		if len(efforts) == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Unsupported value: 'reasoning_effort' does not support 'none' with this model."}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"fine\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	b := Backend{Kind: BackendAPI, Base: srv.URL + "/v1"}
	var answer strings.Builder
	err := b.Stream(context.Background(), srv.Client(), Ask{
		System: "Fix it.",
		Text:   "teh text",
		Model:  "m1",
		Effort: EffortNone,
	}, func(d string) { answer.WriteString(d) })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if answer.String() != "fine" {
		t.Fatalf("answer=%q", answer.String())
	}
	if len(efforts) != 2 || efforts[0] != "none" || efforts[1] != nil {
		t.Fatalf("efforts=%v", efforts)
	}
}

func TestAPIErrorsCarryServerMessage(t *testing.T) {
	cases := []struct {
		body string
		want string
	}{
		{`{"error":{"message":"Incorrect API key provided"}}`, "Incorrect API key provided"},
		{`{"error":{"code":"x"},"message":"No access"}`, "No access"},
		{"", "the server gave no reason"},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, tc.body)
		}))
		b := Backend{Kind: BackendAPI, Base: srv.URL + "/v1"}
		err := b.Stream(context.Background(), srv.Client(), Ask{Model: "m1"}, nil)
		srv.Close()
		want := tc.want + " (401 Unauthorized)"
		if err == nil || err.Error() != want {
			t.Fatalf("body=%q err=%v, want %q", tc.body, err, want)
		}
	}
}

func TestOAuthCallbackHandlesIdleAndOtherRequests(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	wg.Go(func() {
		idle, err := net.Dial("tcp", ln.Addr().String())
		if err == nil {
			defer idle.Close()
		}
		for _, path := range []string{"/favicon.ico", "/auth/callback?code=c1&state=s1"} {
			if resp, err := http.Get(fmt.Sprintf("http://%s%s", ln.Addr(), path)); err == nil {
				_ = resp.Body.Close()
			}
		}
	})
	defer wg.Wait()

	code, err := waitForOAuthCallback(ctx, ln, "s1")
	if err != nil || code != "c1" {
		t.Fatalf("code=%q err=%v", code, err)
	}
}
