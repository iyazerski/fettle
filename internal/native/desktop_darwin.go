//go:build darwin

package native

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/settings"
)

const (
	keychainAccountChatGPT = "chatgpt"
	keychainAccountAPIKey  = "api-key"
	errSecNotFound         = -25300
)

// --- On-device Apple Intelligence ---

type onDeviceReq struct {
	mu      sync.Mutex
	closed  bool
	onDelta func(string)
	done    chan error
}

var (
	nextReqID    atomic.Uint64
	onDeviceMu   sync.Mutex
	onDeviceReqs = map[uint64]*onDeviceReq{}
)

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
	if err := ctx.Err(); err != nil {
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
		// Wait for any in-flight delta callback so onDelta never runs after Stream returns.
		req.mu.Lock()
		req.closed = true
		req.mu.Unlock()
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

func SaveCredentials(next settings.Credentials, prev *settings.Credentials) error {
	chatChanged := !next.ChatGPT.Equal(prev.ChatGPT)
	if !chatChanged && next.APIKey == prev.APIKey {
		return nil
	}
	if err := Init(); err != nil {
		return err
	}
	if chatChanged {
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
		prev.ChatGPT = next.ChatGPT
	}
	if next.APIKey != prev.APIKey {
		if err := keychainWrite(keychainAccountAPIKey, []byte(next.APIKey)); err != nil {
			return err
		}
		prev.APIKey = next.APIKey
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
	ptr := fnPreferredLanguages(&n)
	raw := copyAndFreeBytes(ptr, n)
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
