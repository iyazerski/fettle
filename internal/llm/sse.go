package llm

import (
	"bufio"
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
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var dataLines []string
	flush := func() (sseFlow, error) {
		if len(dataLines) == 0 {
			return sseMore, nil
		}
		payload := strings.Join(dataLines, "\n")
		dataLines = dataLines[:0]
		return onEvent(payload)
	}

	for sc.Scan() {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if line == "" {
			flow, err := flush()
			if err != nil {
				return err
			}
			if flow == sseDone {
				return nil
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, val, hasColon := strings.Cut(line, ":")
		if hasColon && strings.HasPrefix(val, " ") {
			val = val[1:]
		}
		if field == "data" {
			dataLines = append(dataLines, val)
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
