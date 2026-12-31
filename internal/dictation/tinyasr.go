package dictation

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"sync"
	"time"
)

// Bound by the native bridge on Apple silicon. TinyASR copies model data
// and audio on entry. fileNext returns JSON owned by the transcription.
var (
	lidLoad     func(*byte, int) uintptr
	lidVAD      func(uintptr, *byte, int) int32
	detect      func(uintptr, *float32, int, string, *byte, int, uintptr) int32
	lidFree     func(uintptr)
	load        func(*byte, int, *byte, int, uintptr, int) uintptr
	free        func(uintptr)
	fileNew     func(uintptr, string, uint32, uintptr, int) uintptr
	fileContext func(uintptr, string, string, string, float32)
	filePush    func(uintptr, *float32, int)
	fileFinish  func(uintptr)
	fileNext    func(uintptr) string
	fileFree    func(uintptr)
)

func Register(reg func(any, string)) {
	reg(&lidLoad, "tinylid_load")
	reg(&lidVAD, "tinylid_set_vad")
	reg(&detect, "tinylid_detect")
	reg(&lidFree, "tinylid_free")
	reg(&load, "tinyasr_load")
	reg(&free, "tinyasr_free")
	reg(&fileNew, "tinyasr_file_new")
	reg(&fileContext, "tinyasr_file_set_context")
	reg(&filePush, "tinyasr_file_push")
	reg(&fileFinish, "tinyasr_file_finish")
	reg(&fileNext, "tinyasr_file_next")
	reg(&fileFree, "tinyasr_file_free")
}

// A client retains only the most recently used language pack between recordings.
type Client struct {
	Dir   string
	mu    sync.Mutex
	pack  string
	model uintptr
	idle  *time.Timer
}

func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.idle != nil {
		c.idle.Stop()
		c.idle = nil
	}
	if c.model != 0 {
		free(c.model)
		c.model = 0
	}
}

func (c *Client) language(pcm []float32, vad []byte) (string, error) {
	data, err := models[0].unpack(c.Dir)
	if err != nil {
		return "", err
	}
	lid := lidLoad(&data[0], len(data))
	if lid == 0 {
		return "", errors.New("cannot load TinyLID")
	}
	defer lidFree(lid)
	if lidVAD(lid, &vad[0], len(vad)) != 0 {
		return "", errors.New("cannot load voice detector")
	}
	var lang [3]byte
	switch detect(lid, &pcm[0], min(len(pcm), 60*sampleRate), "bg,cs,da,de,el,en,es,et,fi,fr,hr,hu,it,lt,lv,nl,pl,pt,ro,ru,sk,sl,sv,uk", &lang[0], len(lang), 0) {
	case 0:
		return "", nil
	case 1:
		return string(lang[:2]), nil
	default:
		return "", errors.New("language detection failed")
	}
}

func (c *Client) recognizer(lang string, vad []byte) error {
	for _, a := range models[2:] {
		if !strings.Contains("-"+strings.TrimSuffix(a.name, ".tzf.gz")+"-", "-"+lang+"-") {
			continue
		}
		if c.model != 0 {
			if c.pack == a.name {
				return nil
			}
			free(c.model)
			c.model = 0
		}
		data, err := a.unpack(c.Dir)
		if err != nil {
			return err
		}
		c.model = load(&data[0], len(data), &vad[0], len(vad), 0, 0)
		if c.model == 0 {
			return errors.New("cannot load TinyASR")
		}
		c.pack = a.name
		return nil
	}
	return errors.New("unsupported language")
}

func (c *Client) Transcribe(ctx context.Context, pcm Recording, vocabulary []string) (string, error) {
	if len(pcm) == 0 {
		return "", nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	vad, err := models[1].unpack(c.Dir)
	if err != nil {
		return "", err
	}
	lang, err := c.language(pcm, vad)
	if err != nil || lang == "" {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := c.recognizer(lang, vad); err != nil {
		return "", err
	}
	defer c.releaseWhenIdle()
	return transcribe(ctx, c.model, lang, pcm, vocabulary)
}

func (c *Client) releaseWhenIdle() {
	if c.idle != nil {
		c.idle.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Minute, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.idle == timer {
			free(c.model)
			c.model = 0
			c.idle = nil
		}
	})
	c.idle = timer
}

func transcribe(ctx context.Context, model uintptr, lang string, pcm Recording, vocabulary []string) (string, error) {
	file := fileNew(model, lang, 0, 0, 0)
	if file == 0 {
		return "", errors.New("cannot start TinyASR")
	}
	defer fileFree(file)
	if len(vocabulary) > 0 {
		fileContext(file, strings.Join(vocabulary, "\n"), "", "", 0)
	}
	var text strings.Builder
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		finished := len(pcm) == 0
		if finished {
			fileFinish(file)
		} else {
			n := min(len(pcm), 5*sampleRate)
			filePush(file, &pcm[0], n)
			pcm = pcm[n:]
		}
		for {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			chunk := fileNext(file)
			if chunk == "" {
				break
			}
			var words []struct {
				Text string `json:"text"`
				Join bool   `json:"join"`
			}
			if err := json.Unmarshal([]byte(chunk), &words); err != nil {
				return "", err
			}
			for _, word := range words {
				if !word.Join && text.Len() > 0 {
					text.WriteByte(' ')
				}
				text.WriteString(word.Text)
			}
		}
		if finished {
			return text.String(), nil
		}
	}
}
