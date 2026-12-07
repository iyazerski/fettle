package rich

import (
	"encoding/json"
	"reflect"
	"testing"
)

const (
	oldSample = "Ths is a bold wrod and a link here."
	newSample = "This is a bold word and a link here."
)

func getClip(c Clip, kind string) ([]byte, bool) {
	for _, it := range c {
		if it.Kind == kind {
			return it.Data, true
		}
	}
	return nil, false
}

func TestHTMLKeepsTags(t *testing.T) {
	cases := []struct {
		src, oldText, newText string
		want                  string
		hasWant               bool
	}{
		{
			`<meta charset='utf-8'><p>Ths is a <b>bold wrod</b> and a <a href="x">link</a> here.</p>`,
			oldSample,
			newSample,
			`<meta charset='utf-8'><p>This is a <b>bold word</b> and a <a href="x">link</a> here.</p>`,
			true,
		},
		{
			`<p>Fish &amp; <i>chips</i> and peas<!-- note --></p>`,
			"Fish & chips and peas",
			"Fish & chips, and peas.",
			`<p>Fish &amp; <i>chips,</i> and peas.<!-- note --></p>`,
			true,
		},
		{
			`<head><title>Ths</title></head><p>Ths is</p>`,
			"Ths is",
			"This is",
			`<head><title>Ths</title></head><p>This is</p>`,
			true,
		},
		{
			`<p>Something else</p>`,
			oldSample,
			newSample,
			"",
			false,
		},
	}

	for _, tc := range cases {
		clip := Clip{
			{Kind: HTML, Data: []byte(tc.src)},
			{Kind: "com.example.private", Data: []byte{1}},
		}
		pasted := Replacement(clip, tc.oldText, tc.newText, nil)
		plain, ok := getClip(pasted, Plain)
		if !ok || string(plain) != tc.newText {
			t.Fatalf("plain = %q, want %q", plain, tc.newText)
		}
		if _, ok := getClip(pasted, "com.example.private"); ok {
			t.Fatalf("unexpected private type kept")
		}
		gotHTML, ok := getClip(pasted, HTML)
		if ok != tc.hasWant || (ok && string(gotHTML) != tc.want) {
			t.Fatalf("html for %q:\n got (%v): %q\nwant (%v): %q", tc.src, ok, gotHTML, tc.hasWant, tc.want)
		}
	}
}

func TestSlackTextyKeepsStylesAndEmbeds(t *testing.T) {
	texty := `{"ops":[{"insert":"Ths is a "},{"attributes":{"bold":true},"insert":"bold wrod"},{"insert":{"emoji":"x"}},{"insert":" and a "},{"attributes":{"link":"x"},"insert":"link"},{"insert":" here."}]}`
	data := pickle([]pickleEntry{
		{Kind: Plain, Value: oldSample},
		{Kind: Texty, Value: texty},
		{Kind: "other/type", Value: oldSample},
	})
	pasted := Replacement(Clip{{Kind: WebCustom, Data: data}}, oldSample, newSample, nil)
	raw, ok := getClip(pasted, WebCustom)
	if !ok {
		t.Fatal("expected WebCustom in replacement")
	}
	entries, ok := unpickle(raw)
	if !ok || len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Kind != Plain || entries[0].Value != newSample {
		t.Fatalf("entry[0] = %+v", entries[0])
	}
	wantJSON := `{"ops":[{"insert":"This is a "},{"attributes":{"bold":true},"insert":"bold word"},{"insert":{"emoji":"x"}},{"insert":" and a "},{"attributes":{"link":"x"},"insert":"link"},{"insert":" here."}]}`
	var gotVal, wantVal any
	_ = json.Unmarshal([]byte(entries[1].Value), &gotVal)
	_ = json.Unmarshal([]byte(wantJSON), &wantVal)
	if !reflect.DeepEqual(gotVal, wantVal) {
		t.Fatalf("texty mismatch:\n got: %s\nwant: %s", entries[1].Value, wantJSON)
	}
}
