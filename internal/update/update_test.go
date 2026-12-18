package update

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/iyazerski/fettle/internal/appinfo"
)

type releaseTag string

func (tag releaseTag) RoundTrip(*http.Request) (*http.Response, error) {
	body := fmt.Sprintf(`{"tag_name":%q}`, tag)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestAvailable(t *testing.T) {
	current := appinfo.Version
	t.Cleanup(func() { appinfo.Version = current })
	appinfo.Version = "0.6.9"

	for _, tc := range []struct {
		tag     string
		want    string
		wantErr bool
	}{
		{"v0.6.10", "0.6.10", false},
		{"v0.6.9+build", "", false},
		{"v0.6.9-beta.1", "", false},
		{"v0.5.10", "", false},
		{"latest", "", true},
	} {
		client := &http.Client{Transport: releaseTag(tc.tag)}
		got, ok, err := Available(t.Context(), client)
		if got != tc.want || ok != (tc.want != "") || (err != nil) != tc.wantErr {
			t.Errorf("release %q: got (%q, %v, %v)", tc.tag, got, ok, err)
		}
	}
}
