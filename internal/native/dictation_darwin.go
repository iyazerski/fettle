//go:build darwin

package native

import (
	"sync"
)

// --- Dictation ---

var (
	dictMu       sync.Mutex
	dictAuthReqs = map[uint64]func(DictationProblem){}
	dictActive   *DictationHandler
	dictActiveID uint64
)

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

func StartDictation(h *DictationHandler) DictationProblem {
	if err := Init(); err != nil {
		return DictationUnavailable
	}
	id := nextReqID.Add(1)
	dictMu.Lock()
	dictActive = h
	dictActiveID = id
	dictMu.Unlock()
	rc := DictationProblem(fnDictationStart(id, cbDictWords, cbDictLevel, cbDictError))
	if rc != DictationOK {
		dictMu.Lock()
		if dictActiveID == id {
			dictActive = nil
		}
		dictMu.Unlock()
	}
	return rc
}

func StopDictation() {
	if err := Init(); err != nil {
		return
	}
	fnDictationStop()
}

func CancelDictation() {
	if err := Init(); err != nil {
		return
	}
	dictMu.Lock()
	dictActive = nil
	dictMu.Unlock()
	fnDictationCancel()
}
