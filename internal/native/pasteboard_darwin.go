//go:build darwin

package native

import (
	"encoding/binary"
	"strings"
	"sync"
	"time"

	"github.com/iyazerski/fettle/internal/rich"
)

const (
	keyC      uint16 = 8
	keyV      uint16 = 9
	copyWait         = 400 * time.Millisecond
	pasteWait        = 500 * time.Millisecond
)

// --- Pasteboard & RTF ---

var pasteboardMu sync.Mutex

// KeepPasteboard waits for any running copy/paste to restore the pasteboard and holds
// the lock until process exit so no new pasteboard borrow starts during quit.
func KeepPasteboard() {
	pasteboardMu.Lock()
}

func CopySelection() (*Copied, bool) {
	if err := Init(); err != nil {
		return nil, false
	}
	pasteboardMu.Lock()
	defer pasteboardMu.Unlock()

	var before int64
	snap := fnPBSnapshotTake(&before)
	restored := false
	defer func() {
		if !restored {
			fnPBSnapshotFree(snap)
		}
	}()

	fnPostCmdKey(keyC)
	start := time.Now()
	for fnPBChangeCount() == before && time.Since(start) < copyWait {
		time.Sleep(10 * time.Millisecond)
	}
	copiedCount := fnPBChangeCount()
	if copiedCount == before {
		return nil, false
	}
	var outLen int
	raw := copyAndFreeBytes(fnPBReadFirstItem(&outLen), outLen)
	fnPBSnapshotRestore(snap, copiedCount)
	restored = true

	text, clip := decodeFirstItem(raw)
	if strings.TrimSpace(text) == "" {
		return nil, false
	}
	return &Copied{Text: text, Clip: clip}, true
}

func Paste(clip rich.Clip) {
	if err := Init(); err != nil {
		return
	}
	pasteboardMu.Lock()
	defer pasteboardMu.Unlock()

	var before int64
	snap := fnPBSnapshotTake(&before)
	buf := encodeClip(clip)
	var ptr *byte
	if len(buf) > 0 {
		ptr = &buf[0]
	}
	written := fnPBWriteTransient(ptr, len(buf))
	fnPostCmdKey(keyV)
	time.Sleep(pasteWait)
	fnPBSnapshotRestore(snap, written)
}

func EditRTF(data []byte, edit func(runs []string) bool) []byte {
	if err := Init(); err != nil || len(data) == 0 {
		return nil
	}
	var runsLen int
	runsRaw := copyAndFreeBytes(fnRTFExtractRuns(&data[0], len(data), &runsLen), runsLen)
	if len(runsRaw) < 4 {
		return nil
	}
	runs, ok := decodeStringList(runsRaw)
	if !ok || !edit(runs) {
		return nil
	}
	encoded := encodeStringList(runs)
	var outLen int
	return copyAndFreeBytes(fnRTFApplyRuns(
		&data[0], len(data),
		&encoded[0], len(encoded),
		&outLen,
	), outLen)
}

func decodeFirstItem(raw []byte) (string, rich.Clip) {
	if len(raw) < 8 {
		return "", nil
	}
	at := 0
	readU32 := func() (int, bool) {
		if at+4 > len(raw) {
			return 0, false
		}
		v := int(binary.LittleEndian.Uint32(raw[at:]))
		at += 4
		return v, true
	}
	tLen, ok := readU32()
	if !ok || at+tLen > len(raw) {
		return "", nil
	}
	text := string(raw[at : at+tLen])
	at += tLen
	count, ok := readU32()
	if !ok {
		return text, nil
	}
	clip := make(rich.Clip, 0, min(count, (len(raw)-at)/8))
	for range count {
		kLen, ok := readU32()
		if !ok || at+kLen > len(raw) {
			break
		}
		kind := string(raw[at : at+kLen])
		at += kLen
		dLen, ok := readU32()
		if !ok || at+dLen > len(raw) {
			break
		}
		payload := make([]byte, dLen)
		copy(payload, raw[at:at+dLen])
		at += dLen
		clip = append(clip, rich.Item{Kind: kind, Data: payload})
	}
	return text, clip
}

func encodeClip(clip rich.Clip) []byte {
	var buf []byte
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(clip)))
	for _, it := range clip {
		buf = binary.LittleEndian.AppendUint32(buf, uint32(len(it.Kind)))
		buf = append(buf, it.Kind...)
		buf = binary.LittleEndian.AppendUint32(buf, uint32(len(it.Data)))
		buf = append(buf, it.Data...)
	}
	return buf
}

func decodeStringList(raw []byte) ([]string, bool) {
	if len(raw) < 4 {
		return nil, false
	}
	count := int(binary.LittleEndian.Uint32(raw[:4]))
	at := 4
	if count > (len(raw)-at)/4 {
		return nil, false
	}
	out := make([]string, 0, count)
	for range count {
		if at+4 > len(raw) {
			return nil, false
		}
		n := int(binary.LittleEndian.Uint32(raw[at:]))
		at += 4
		if at+n > len(raw) {
			return nil, false
		}
		out = append(out, string(raw[at:at+n]))
		at += n
	}
	return out, true
}

func encodeStringList(items []string) []byte {
	var buf []byte
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(items)))
	for _, s := range items {
		buf = binary.LittleEndian.AppendUint32(buf, uint32(len(s)))
		buf = append(buf, s...)
	}
	return buf
}
