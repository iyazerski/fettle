package dictation

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// Client owns one Quill worker. Quill itself manages the shared, versioned model store.
type Client struct {
	Binary string
	mu     sync.Mutex
	worker *worker
	idle   *time.Timer
}

func Bundled() *Client {
	exe, err := os.Executable()
	if err != nil {
		return &Client{}
	}
	return &Client{Binary: filepath.Join(filepath.Dir(exe), "..", "Helpers", "quill-speech")}
}

// Install is opt-in. The helper checks for an existing model under its shared lock first.
func (c *Client) Install(ctx context.Context, progress func(int)) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Binary, "install")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	installed := false
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		var event struct {
			Progress  *int `json:"progress"`
			Installed bool `json:"installed"`
		}
		if err := json.Unmarshal(lines.Bytes(), &event); err != nil {
			cancel()
			break
		}
		if event.Progress != nil {
			progress(min(100, max(0, *event.Progress)))
		}
		installed = event.Installed
	}
	if lines.Err() != nil {
		cancel()
	}
	if err := cmd.Wait(); err != nil {
		return err
	}
	if !installed || ctx.Err() != nil {
		return errors.New("Quill did not confirm model installation")
	}
	return nil
}

type worker struct {
	cmd   *exec.Cmd
	input io.WriteCloser
	lines *bufio.Scanner
}

func start(binary string) (*worker, error) {
	cmd := exec.Command(binary, "serve")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		_ = out.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = in.Close()
		_ = out.Close()
		return nil, err
	}
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 1<<20)
	return &worker{cmd: cmd, input: in, lines: lines}, nil
}

func (w *worker) read(dst any) error {
	if !w.lines.Scan() {
		if err := w.lines.Err(); err != nil {
			return err
		}
		return io.ErrUnexpectedEOF
	}
	return json.Unmarshal(w.lines.Bytes(), dst)
}

// Transcribe loads Ribbon while the mic is open. Only a successful, idle worker
// can be reused. Killing the process also unblocks a pending pipe read or write.
func (c *Client) Transcribe(ctx context.Context, audio <-chan Recording, vocabulary []string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if c.idle != nil {
		c.idle.Stop()
		c.idle = nil
	}

	fresh := c.worker == nil
	if fresh {
		w, err := start(c.Binary)
		if err != nil {
			return "", err
		}
		c.worker = w
	}
	w := c.worker
	kill := func() { _ = w.cmd.Process.Kill() }
	stop := context.AfterFunc(ctx, kill)
	defer func() {
		if c.idle == nil {
			stop()
			kill()
			c.close()
		}
	}()

	if fresh {
		timer := time.AfterFunc(time.Minute, kill)
		var hello struct {
			Ready int `json:"ready"`
		}
		err := w.read(&hello)
		if !timer.Stop() || err != nil || hello.Ready != 1 {
			return "", errors.New("Quill failed to start or uses an unsupported protocol")
		}
	}

	var r Recording
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r = <-audio:
	}
	timer := time.AfterFunc(30*time.Second, kill)
	text, err := w.request(r, vocabulary)
	if !timer.Stop() {
		return "", context.DeadlineExceeded
	}
	if !stop() {
		return "", ctx.Err()
	}
	if err != nil {
		return "", err
	}
	var idle *time.Timer
	idle = time.AfterFunc(time.Minute, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.idle == idle {
			c.close()
		}
	})
	c.idle = idle
	return text, nil
}

// Close releases the idle model. Cancel any in-flight recording first.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.close()
}

func (c *Client) close() {
	if c.idle != nil {
		c.idle.Stop()
		c.idle = nil
	}
	if w := c.worker; w != nil {
		_ = w.input.Close()
		// EOF lets an idle worker exit cleanly, but never wait indefinitely.
		kill := time.AfterFunc(time.Second, func() { _ = w.cmd.Process.Kill() })
		_ = w.cmd.Wait()
		kill.Stop()
		c.worker = nil
	}
}

func (w *worker) request(r Recording, vocabulary []string) (string, error) {
	if len(r.PCM) == 0 {
		return "", nil
	}
	header := struct {
		Bytes      int      `json:"bytes"`
		SampleRate int      `json:"sampleRate"`
		Vocabulary []string `json:"vocabulary"`
	}{len(r.PCM), r.SampleRate, vocabulary}
	// Keep the most recently added terms if the list exceeds Quill's 64 KiB header.
	for {
		data, err := json.Marshal(header)
		if err != nil {
			return "", err
		}
		if len(data) <= 65536 {
			if _, err := w.input.Write(binary.BigEndian.AppendUint32(nil, uint32(len(data)))); err != nil {
				return "", err
			}
			if _, err := w.input.Write(data); err != nil {
				return "", err
			}
			break
		}
		header.Vocabulary = header.Vocabulary[:len(header.Vocabulary)/2]
	}
	if _, err := w.input.Write(r.PCM); err != nil {
		return "", err
	}
	var reply struct {
		Text  *string `json:"text"`
		Error string  `json:"error"`
	}
	if err := w.read(&reply); err != nil {
		return "", err
	}
	if reply.Error != "" {
		return "", errors.New(reply.Error)
	}
	if reply.Text == nil {
		return "", errors.New("missing transcription")
	}
	return *reply.Text, nil
}
