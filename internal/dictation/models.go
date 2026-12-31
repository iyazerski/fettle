package dictation

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed revision
var revision string

type asset struct {
	name   string
	size   int
	digest string
}

var models = []asset{
	{"tinylid.bin.gz", 3878012, "3c5a84e8ef21c8245f07a9fe1f3ea2c0bf1366b2a2db7ecc26668d491ecf8e79"},
	{"silero_vad.onnx.gz", 1936861, "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13"},
	{"en-ru-uk.tzf.gz", 33400935, "5215d4e6c90b9c119f1267862d83833ba5b6ea9c28c5df4ebefe4265e26f2f53"},
	{"en-es-it-pt.tzf.gz", 32201841, "7f2dcfcf16abd076769291aff538afa48ae08697c1ec69b90c7b9896f28b2e20"},
	{"fr-de.tzf.gz", 32274593, "bad824503ae2250abab9004e36e863746e540209e01200a2294314e185a6b226"},
	{"pl-cs-sk.tzf.gz", 31813790, "571550b959e5214de3d8426db75cf108eda63bb532795200c32f0838fbb91849"},
	{"nl-sv-no-da-is-af.tzf.gz", 38278216, "f3953e13b986071c11fc333ae6d9ca973fc0a67e9364fb5203e4ac7082e8d234"},
	{"lt-lv.tzf.gz", 36807639, "908d833e27a77289c20ff114b9567e45836d33eb7b79af037df649906b7d6991"},
	{"hu-fi-et.tzf.gz", 37774766, "1a9748a89206e1dd0d34111d36e9c26e6ce81118da9258287601adcaaebca353"},
	{"el.tzf.gz", 35845004, "d3f8672c1908d2bcc34c92ee33b32ea89deea0c0e94559b923d5b4a7f3cc2361"},
	{"bg-sr-hr-bs-sl-mk.tzf.gz", 36792926, "633afa5ce0d5f8395bf340c40d74135e8c688e9039d7a29b2f3793ceb1fe55a9"},
	{"ro-sq.tzf.gz", 36809390, "3ded1e7a2330cf38ebabbf1521d90f91ab6f3c32fbf01be009910fc190546d91"},
}

func (a asset) verified(data []byte) bool {
	return len(data) == a.size && fmt.Sprintf("%x", sha256.Sum256(data)) == a.digest
}

func (a asset) cached(dir string) ([]byte, error) {
	f, err := os.Open(filepath.Join(dir, a.name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() != int64(a.size) {
		return nil, errors.New("unexpected TinyASR model size")
	}
	data := make([]byte, a.size)
	if _, err = io.ReadFull(f, data); err != nil {
		return nil, err
	}
	if !a.verified(data) {
		return nil, errors.New("invalid TinyASR model")
	}
	return data, nil
}

func (a asset) unpack(dir string) ([]byte, error) {
	data, err := a.cached(dir)
	if err != nil {
		return nil, err
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func (c *Client) Install(ctx context.Context, progress func(int)) error {
	if err := os.MkdirAll(c.Dir, 0700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	total, done, last := 0, 0, -1
	for _, a := range models {
		total += a.size
	}
	for _, a := range models {
		if err := ctx.Err(); err != nil {
			return err
		}
		report := func(n int) {
			if p := (done + n) * 100 / total; p != last {
				last = p
				progress(p)
			}
		}
		if _, err := a.cached(c.Dir); err != nil {
			if err := a.download(ctx, c.Dir, report); err != nil {
				return err
			}
		}
		report(a.size)
		done += a.size
	}
	return nil
}

func (a asset) download(ctx context.Context, dir string, progress func(int)) error {
	url := "https://raw.githubusercontent.com/dkaraush/tinyasr/" + strings.TrimSpace(revision) + "/models/" + a.name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != int64(a.size) {
		return errors.New("unexpected TinyASR download size")
	}
	data := make([]byte, a.size)
	for n := 0; n < len(data); {
		count, err := io.ReadFull(resp.Body, data[n:min(n+256*1024, len(data))])
		if err != nil {
			return err
		}
		n += count
		progress(n)
	}
	if !a.verified(data) {
		return errors.New("invalid TinyASR download")
	}
	path := filepath.Join(dir, a.name)
	if err := os.WriteFile(path+".part", data, 0600); err != nil {
		return err
	}
	return os.Rename(path+".part", path)
}
