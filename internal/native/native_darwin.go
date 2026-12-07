//go:build darwin

package native

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/rich"
	"github.com/iyazerski/fettle/internal/settings"
)

const (
	keyC      uint16 = 8
	keyV      uint16 = 9
	copyWait         = 400 * time.Millisecond
	pasteWait        = 500 * time.Millisecond

	keychainAccountChatGPT = "chatgpt"
	keychainAccountAPIKey  = "api-key"
	errSecNotFound         = -25300
)

type Rect struct {
	X, Y, W, H float64
}

func (r Rect) Contains(px, py float64) bool {
	return px >= r.X && px <= r.X+r.W && py >= r.Y && py <= r.Y+r.H
}

type Line struct {
	Word Rect
	At   int
}

type Copied struct {
	Text string
	Clip rich.Clip
}

var (
	initOnce sync.Once
	initErr  error

	fnFreeBytes func(ptr *byte)

	fnOnDeviceStatus func() int32
	fnOnDeviceStream func(reqID uint64, inst, prompt string, onDelta, onDone uintptr) uintptr
	fnOnDeviceEnd    func(tok uintptr)

	fnKeychainSet    func(service, account string, data *byte, length int) int32
	fnKeychainGet    func(service, account string, outLen *int, outStatus *int32) *byte
	fnKeychainDelete func(service, account string) int32

	fnPBChangeCount     func() int64
	fnPBSnapshotTake    func(outCount *int64) uintptr
	fnPBSnapshotRestore func(ptr uintptr, expected int64)
	fnPBSnapshotFree    func(ptr uintptr)
	fnPBReadFirstItem   func(outLen *int) *byte
	fnPBWriteTransient  func(buf *byte, length int) int64
	fnPostCmdKey        func(keycode uint16)

	fnRTFExtractRuns func(rtf *byte, rtfLen int, outLen *int) *byte
	fnRTFApplyRuns   func(rtf *byte, rtfLen int, runs *byte, runsLen int, outLen *int) *byte

	fnAXTrusted             func(prompt int32) int32
	fnOpenURL               func(url string) int32
	fnPreferredLanguages    func(outLen *int) *byte
	fnExchangePaths         func(a, b string) int32
	fnTopCenterUnderPointer func(width, margin float64, outX, outY *float64) int32
	fnOverWord              func(wx, wy, ww, wh, width, height, gap float64, outX, outY *float64) int32

	fnAXAppsNew              func() uintptr
	fnAXAppsFree             func(ptr uintptr)
	fnAXAppsFocused          func(apps uintptr, outPid *int32) uintptr
	fnAXFieldRetain          func(ptr uintptr) uintptr
	fnAXFieldRelease         func(ptr uintptr)
	fnAXFieldEqual           func(a, b uintptr) int32
	fnAXFieldIsTextArea      func(ptr uintptr) int32
	fnAXFieldOnMessengerSite func(ptr uintptr) int32
	fnAXFieldReadUTF16       func(ptr uintptr, maxUnits int, outByteLen *int, outOk *int32) *byte
	fnAXFieldSelection       func(ptr uintptr, outStart, outEnd *int) int32
	fnAXFieldVisible         func(ptr uintptr, outStart, outEnd *int) int32
	fnAXFieldFrame           func(ptr uintptr, outX, outY, outW, outH *float64) int32
	fnAXFieldBounds          func(ptr uintptr, start, length int, outX, outY, outW, outH *float64) int32
	fnAXFieldSelect          func(ptr uintptr, start, length int) int32
	fnAXRunsNew              func(field uintptr, utf16Ptr *uint16, utf16Len int) uintptr
	fnAXRunsBounds           func(runs uintptr, start, end int, outX, outY, outW, outH *float64) int32
	fnAXRunsFree             func(ptr uintptr)
	fnAXWatchNew             func(pid int32) uintptr
	fnAXWatchTakeChanged     func(ptr uintptr) int32
	fnAXWatchFree            func(ptr uintptr)
	fnAXWakerNew             func() uintptr
	fnAXWakerWake            func(ptr uintptr)
	fnAXWakerFree            func(ptr uintptr)
	fnAXWait                 func(seconds float64)

	fnUnderlinesShow func(rectsPtr *float64, atsPtr *int64, count int)
	fnUnderlinesHide func()
	fnUnderlinesHit  func(x, y float64, outX, outY, outW, outH *float64, outAt *int64) int32
	fnClicksStart    func(cb uintptr)
	fnClicksStop     func()

	fnDictationAuthorize func(reqID uint64, cb uintptr)
	fnDictationStart     func(reqID uint64, onWords, onLevel, onError uintptr) int32
	fnDictationStop      func()
	fnDictationCancel    func()
	fnConfigurePanel     func()

	cbOnDeviceDelta uintptr
	cbOnDeviceDone  uintptr
	cbClicks        uintptr
	cbDictAuth      uintptr
	cbDictWords     uintptr
	cbDictLevel     uintptr
	cbDictError     uintptr
)

func Init() error {
	initOnce.Do(func() {
		path, err := findNativeLib()
		if err != nil {
			initErr = err
			return
		}
		lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			initErr = fmt.Errorf("loading %s: %w", path, err)
			return
		}

		reg := func(fptr any, name string) {
			purego.RegisterLibFunc(fptr, lib, name)
		}
		reg(&fnFreeBytes, "fettle_free_bytes")
		reg(&fnOnDeviceStatus, "fettle_on_device_status")
		reg(&fnOnDeviceStream, "fettle_on_device_stream")
		reg(&fnOnDeviceEnd, "fettle_on_device_end")
		reg(&fnKeychainSet, "fettle_keychain_set")
		reg(&fnKeychainGet, "fettle_keychain_get")
		reg(&fnKeychainDelete, "fettle_keychain_delete")
		reg(&fnPBChangeCount, "fettle_pb_change_count")
		reg(&fnPBSnapshotTake, "fettle_pb_snapshot_take")
		reg(&fnPBSnapshotRestore, "fettle_pb_snapshot_restore")
		reg(&fnPBSnapshotFree, "fettle_pb_snapshot_free")
		reg(&fnPBReadFirstItem, "fettle_pb_read_first_item")
		reg(&fnPBWriteTransient, "fettle_pb_write_transient")
		reg(&fnPostCmdKey, "fettle_post_cmd_key")
		reg(&fnRTFExtractRuns, "fettle_rtf_extract_runs")
		reg(&fnRTFApplyRuns, "fettle_rtf_apply_runs")
		reg(&fnAXTrusted, "fettle_ax_trusted")
		reg(&fnOpenURL, "fettle_open_url")
		reg(&fnPreferredLanguages, "fettle_preferred_languages")
		reg(&fnExchangePaths, "fettle_exchange_paths")
		reg(&fnTopCenterUnderPointer, "fettle_top_center_under_pointer")
		reg(&fnOverWord, "fettle_over_word")
		reg(&fnAXAppsNew, "fettle_ax_apps_new")
		reg(&fnAXAppsFree, "fettle_ax_apps_free")
		reg(&fnAXAppsFocused, "fettle_ax_apps_focused")
		reg(&fnAXFieldRetain, "fettle_ax_field_retain")
		reg(&fnAXFieldRelease, "fettle_ax_field_release")
		reg(&fnAXFieldEqual, "fettle_ax_field_equal")
		reg(&fnAXFieldIsTextArea, "fettle_ax_field_is_text_area")
		reg(&fnAXFieldOnMessengerSite, "fettle_ax_field_on_messenger_site")
		reg(&fnAXFieldReadUTF16, "fettle_ax_field_read_utf16")
		reg(&fnAXFieldSelection, "fettle_ax_field_selection")
		reg(&fnAXFieldVisible, "fettle_ax_field_visible")
		reg(&fnAXFieldFrame, "fettle_ax_field_frame")
		reg(&fnAXFieldBounds, "fettle_ax_field_bounds")
		reg(&fnAXFieldSelect, "fettle_ax_field_select")
		reg(&fnAXRunsNew, "fettle_ax_runs_new")
		reg(&fnAXRunsBounds, "fettle_ax_runs_bounds")
		reg(&fnAXRunsFree, "fettle_ax_runs_free")
		reg(&fnAXWatchNew, "fettle_ax_watch_new")
		reg(&fnAXWatchTakeChanged, "fettle_ax_watch_take_changed")
		reg(&fnAXWatchFree, "fettle_ax_watch_free")
		reg(&fnAXWakerNew, "fettle_ax_waker_new")
		reg(&fnAXWakerWake, "fettle_ax_waker_wake")
		reg(&fnAXWakerFree, "fettle_ax_waker_free")
		reg(&fnAXWait, "fettle_ax_wait")
		reg(&fnUnderlinesShow, "fettle_underlines_show")
		reg(&fnUnderlinesHide, "fettle_underlines_hide")
		reg(&fnUnderlinesHit, "fettle_underlines_hit")
		reg(&fnClicksStart, "fettle_clicks_start")
		reg(&fnClicksStop, "fettle_clicks_stop")
		reg(&fnDictationAuthorize, "fettle_dictation_authorize")
		reg(&fnDictationStart, "fettle_dictation_start")
		reg(&fnDictationStop, "fettle_dictation_stop")
		reg(&fnDictationCancel, "fettle_dictation_cancel")
		reg(&fnConfigurePanel, "fettle_configure_panel")

		registerCallbacks()
	})
	return initErr
}

func findNativeLib() (string, error) {
	if env := os.Getenv("FETTLE_NATIVE_LIB"); env != "" {
		return env, nil
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "..", "Frameworks", "libfettle_native.dylib"),
			filepath.Join(dir, "libfettle_native.dylib"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		for p := wd; ; p = filepath.Dir(p) {
			candidates = append(candidates, filepath.Join(p, "build", "libfettle_native.dylib"))
			if filepath.Dir(p) == p {
				break
			}
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("libfettle_native.dylib not found (searched %v)", candidates)
}

func copyAndFreeBytes(ptr *byte, length int) []byte {
	if ptr == nil {
		return nil
	}
	defer fnFreeBytes(ptr)
	if length <= 0 {
		return nil
	}
	src := unsafe.Slice(ptr, length)
	out := make([]byte, length)
	copy(out, src)
	return out
}

func copyBytes(ptr *byte, length int) []byte {
	if ptr == nil || length <= 0 {
		return nil
	}
	src := unsafe.Slice(ptr, length)
	out := make([]byte, length)
	copy(out, src)
	return out
}

// --- On-device Apple Intelligence ---

type onDeviceReq struct {
	onDelta func(string)
	done    chan error
}

var (
	nextReqID    atomic.Uint64
	onDeviceMu   sync.Mutex
	onDeviceReqs = map[uint64]*onDeviceReq{}
)

type OnDevice struct{}

func (OnDevice) Availability() llm.Availability {
	if err := Init(); err != nil {
		return llm.AvailabilityOldMacOS
	}
	return llm.Availability(fnOnDeviceStatus())
}

func (OnDevice) Stream(ctx context.Context, instructions, prompt string, onDelta func(string)) error {
	if err := Init(); err != nil {
		return err
	}
	id := nextReqID.Add(1)
	req := &onDeviceReq{
		onDelta: onDelta,
		done:    make(chan error, 1),
	}
	onDeviceMu.Lock()
	onDeviceReqs[id] = req
	onDeviceMu.Unlock()

	tok := fnOnDeviceStream(id, instructions, prompt, cbOnDeviceDelta, cbOnDeviceDone)
	defer func() {
		fnOnDeviceEnd(tok)
		onDeviceMu.Lock()
		delete(onDeviceReqs, id)
		onDeviceMu.Unlock()
	}()

	select {
	case err := <-req.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// --- Keychain ---

func LoadCredentials() settings.Credentials {
	if err := Init(); err != nil {
		fmt.Fprintf(os.Stderr, "loading credentials: %v\n", err)
		return settings.Credentials{}
	}
	var c settings.Credentials
	if raw, ok, err := keychainRead(keychainAccountChatGPT); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
	} else if ok && len(raw) > 0 {
		var auth settings.ChatGptAuth
		if err := json.Unmarshal(raw, &auth); err != nil {
			fmt.Fprintf(os.Stderr, "reading the ChatGPT sign-in: %v\n", err)
		} else {
			c.ChatGPT = &auth
		}
	}
	if raw, ok, err := keychainRead(keychainAccountAPIKey); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
	} else if ok {
		c.APIKey = string(raw)
	}
	return c
}

func SaveCredentials(next, prev settings.Credentials) error {
	if err := Init(); err != nil {
		return err
	}
	if !next.ChatGPT.Equal(prev.ChatGPT) {
		var data []byte
		if next.ChatGPT != nil {
			var err error
			data, err = json.Marshal(next.ChatGPT)
			if err != nil {
				return err
			}
		}
		if err := keychainWrite(keychainAccountChatGPT, data); err != nil {
			return err
		}
	}
	if next.APIKey != prev.APIKey {
		var data []byte
		if next.APIKey != "" {
			data = []byte(next.APIKey)
		}
		if err := keychainWrite(keychainAccountAPIKey, data); err != nil {
			return err
		}
	}
	return nil
}

func keychainRead(account string) ([]byte, bool, error) {
	var length int
	var status int32
	ptr := fnKeychainGet(appinfo.BundleID(), account, &length, &status)
	if status == errSecNotFound {
		return nil, false, nil
	}
	if status != 0 {
		return nil, false, fmt.Errorf("reading %s in the keychain (OSStatus %d)", account, status)
	}
	return copyAndFreeBytes(ptr, length), true, nil
}

func keychainWrite(account string, data []byte) error {
	if len(data) == 0 {
		if status := fnKeychainDelete(appinfo.BundleID(), account); status != 0 && status != errSecNotFound {
			return fmt.Errorf("clearing %s in the keychain (OSStatus %d)", account, status)
		}
		return nil
	}
	status := fnKeychainSet(appinfo.BundleID(), account, &data[0], len(data))
	if status != 0 {
		return fmt.Errorf("saving %s in the keychain (OSStatus %d)", account, status)
	}
	return nil
}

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
	clip := make(rich.Clip, 0, count)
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

// --- Misc AppKit / macOS Utilities ---

func AccessibilityTrusted() bool {
	if err := Init(); err != nil {
		return false
	}
	return fnAXTrusted(0) != 0
}

func RequestAccessibility() bool {
	if err := Init(); err != nil {
		return false
	}
	return fnAXTrusted(1) != 0
}

func OpenAccessibilitySettings() {
	OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility")
}

func OpenURL(u string) {
	if err := Init(); err != nil {
		return
	}
	fnOpenURL(u)
}

func PreferredLanguages() []string {
	if err := Init(); err != nil {
		return nil
	}
	var n int
	raw := copyAndFreeBytes(fnPreferredLanguages(&n), n)
	if len(raw) == 0 {
		return nil
	}
	return strings.Split(string(raw), "\n")
}

func ExchangePaths(a, b string) error {
	if err := Init(); err != nil {
		return err
	}
	if rc := fnExchangePaths(a, b); rc != 0 {
		return syscall.Errno(rc)
	}
	return nil
}

func TopCenterUnderPointer(width, margin float64) (float64, float64, bool) {
	if err := Init(); err != nil {
		return 0, 0, false
	}
	var x, y float64
	if fnTopCenterUnderPointer(width, margin, &x, &y) == 0 {
		return 0, 0, false
	}
	return x, y, true
}

func OverWord(word Rect, width, height, gap float64) (float64, float64, bool) {
	if err := Init(); err != nil {
		return 0, 0, false
	}
	var x, y float64
	if fnOverWord(word.X, word.Y, word.W, word.H, width, height, gap, &x, &y) == 0 {
		return 0, 0, false
	}
	return x, y, true
}

// --- Callback Registration (called once inside Init) ---

func registerCallbacks() {
	cbOnDeviceDelta = purego.NewCallback(func(reqID uint64, ptr *byte, length int) uintptr {
		chunk := string(copyBytes(ptr, length))
		onDeviceMu.Lock()
		req := onDeviceReqs[reqID]
		onDeviceMu.Unlock()
		if req != nil && req.onDelta != nil && chunk != "" {
			req.onDelta(chunk)
		}
		return 0
	})

	cbOnDeviceDone = purego.NewCallback(func(reqID uint64, code int32, ptr *byte, length int) uintptr {
		msg := string(copyBytes(ptr, length))
		onDeviceMu.Lock()
		req := onDeviceReqs[reqID]
		onDeviceMu.Unlock()
		if req != nil {
			var err error
			switch code {
			case 0:
				err = nil
			case 1:
				err = llm.RefusalError{Kind: llm.RefusalTooLong}
			case 2:
				err = llm.RefusalError{Kind: llm.RefusalLanguage}
			case 3:
				err = llm.RefusalError{Kind: llm.RefusalDeclined}
			case 5:
				err = context.Canceled
			default:
				if msg == "" {
					msg = "the on-device model failed"
				}
				err = errors.New(msg)
			}
			select {
			case req.done <- err:
			default:
			}
		}
		return 0
	})

	cbClicks = purego.NewCallback(func(x, y float64) uintptr {
		clicksMu.Lock()
		fn := clicksHandler
		clicksMu.Unlock()
		if fn != nil {
			fn(x, y)
		}
		return 0
	})

	cbDictAuth = purego.NewCallback(func(reqID uint64, status int32) uintptr {
		dictMu.Lock()
		fn := dictAuthReqs[reqID]
		delete(dictAuthReqs, reqID)
		dictMu.Unlock()
		if fn != nil {
			fn(DictationProblem(status))
		}
		return 0
	})

	cbDictWords = purego.NewCallback(func(reqID uint64, ptr *byte, length int, pause, isFinal int32) uintptr {
		text := string(copyBytes(ptr, length))
		dictMu.Lock()
		h := dictActive
		activeID := dictActiveID
		dictMu.Unlock()
		if h != nil && activeID == reqID {
			if ptr != nil || isFinal == 0 {
				h.OnWords(text, pause != 0)
			}
			if isFinal != 0 {
				h.OnDone()
			}
		}
		return 0
	})

	cbDictLevel = purego.NewCallback(func(reqID uint64, level float32) uintptr {
		dictMu.Lock()
		h := dictActive
		activeID := dictActiveID
		dictMu.Unlock()
		if h != nil && activeID == reqID {
			h.OnLevel(level)
		}
		return 0
	})

	cbDictError = purego.NewCallback(func(reqID uint64, ptr *byte, length int) uintptr {
		msg := string(copyBytes(ptr, length))
		dictMu.Lock()
		h := dictActive
		activeID := dictActiveID
		dictMu.Unlock()
		if h != nil && activeID == reqID {
			h.OnError(msg)
		}
		return 0
	})
}

func ConfigurePanel() {
	if Init() != nil {
		return
	}
	fnConfigurePanel()
}
