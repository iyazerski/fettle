package llm

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
)

type sseFlow uint8

const (
	sseMore sseFlow = iota
	sseDone
)

// readSSE streams SSE data events from r. EOF without an explicit sseDone
// event is treated as a truncated answer, not success.
func readSSE(r io.Reader, onEvent func(data string) (sseFlow, error)) error {
	const maxEvent = 4 * 1024 * 1024
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxEvent)

	var data strings.Builder
	flush := func() (sseFlow, error) {
		if data.Len() == 0 {
			return sseMore, nil
		}
		payload := strings.TrimSuffix(data.String(), "\n")
		data.Reset()
		return onEvent(payload)
	}

	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			flow, err := flush()
			if err != nil {
				return err
			}
			if flow == sseDone {
				return nil
			}
			continue
		}
		if field, val, _ := bytes.Cut(line, []byte(":")); string(field) == "data" {
			val = bytes.TrimPrefix(val, []byte(" "))
			if data.Len()+len(val) > maxEvent {
				return errors.New("stream event too large")
			}
			data.Write(val)
			data.WriteByte('\n')
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if flow, err := flush(); err != nil {
		return err
	} else if flow == sseDone {
		return nil
	}
	return errors.New("the answer stopped early")
}
