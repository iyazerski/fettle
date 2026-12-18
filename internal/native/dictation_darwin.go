//go:build darwin

package native

import (
	"sync"

	"github.com/iyazerski/fettle/internal/dictation"
)

// --- Dictation ---

var (
	dictMu       sync.Mutex
	dictAuthReqs = map[uint64]func(DictationProblem){}
	dictLevel    func(float32, bool)
	recording    dictation.Recording
	dictActiveID uint64
)

func DictationSupported() bool {
	return Init() == nil && fnDictationSupported() != 0
}

func AuthorizeDictation(done func(DictationProblem)) {
	if err := Init(); err != nil {
		done(DictationUnavailable)
		return
	}
	id := nextReqID.Add(1)
	dictMu.Lock()
	dictAuthReqs[id] = done
	dictMu.Unlock()
	fnDictationAuthorize(id, cbDictAuth)
}

// onLevel runs on the audio thread and must not block.
func StartDictation(onLevel func(float32, bool)) DictationProblem {
	if err := Init(); err != nil {
		return DictationUnavailable
	}
	id := nextReqID.Add(1)
	dictMu.Lock()
	dictLevel = onLevel
	dictActiveID = id
	recording = dictation.Recording{}
	dictMu.Unlock()
	rc := DictationProblem(fnDictationStart(id, cbDictAudio))
	if rc != DictationOK {
		StopDictation()
	}
	return rc
}

func StopDictation() dictation.Recording {
	fnDictationStop()
	dictMu.Lock()
	defer dictMu.Unlock()
	dictLevel = nil
	result := recording
	recording = dictation.Recording{}
	return result
}
