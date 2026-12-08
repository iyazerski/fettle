//go:build darwin

package loginitem

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/settings"
)

func plistPath() string {
	return filepath.Join(settings.HomeDir(), "Library", "LaunchAgents", appinfo.BundleID()+".plist")
}

func Enabled() bool {
	_, err := os.Stat(plistPath())
	return err == nil
}

func BundleOf(exe string) (string, bool) {
	p := filepath.Clean(exe)
	for range 3 {
		p = filepath.Dir(p)
	}
	if filepath.Ext(p) == ".app" {
		return p, true
	}
	return "", false
}

func Enable() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding Fettle's executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	var args []string
	if app, ok := BundleOf(exe); ok {
		args = []string{"/usr/bin/open", "-g", "-a", app, "--args", "--background"}
	} else {
		args = []string{exe, "--background"}
	}
	logName := "fettle.log"
	if appinfo.Dev {
		logName = "fettle-dev.log"
	}
	logPath := filepath.Join(settings.HomeDir(), "Library", "Logs", logName)

	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	buf.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
	buf.WriteString("<plist version=\"1.0\">\n<dict>\n")
	writeKV(&buf, "Label", appinfo.BundleID())
	buf.WriteString("  <key>ProgramArguments</key>\n  <array>\n")
	for _, a := range args {
		buf.WriteString("    <string>")
		_ = xml.EscapeText(&buf, []byte(a))
		buf.WriteString("</string>\n")
	}
	buf.WriteString("  </array>\n")
	buf.WriteString("  <key>RunAtLoad</key>\n  <true/>\n")
	writeKV(&buf, "ProcessType", "Interactive")
	writeKV(&buf, "StandardOutPath", logPath)
	writeKV(&buf, "StandardErrorPath", logPath)
	buf.WriteString("</dict>\n</plist>\n")

	path := plistPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

func writeKV(buf *bytes.Buffer, k, v string) {
	buf.WriteString("  <key>")
	_ = xml.EscapeText(buf, []byte(k))
	buf.WriteString("</key>\n  <string>")
	_ = xml.EscapeText(buf, []byte(v))
	buf.WriteString("</string>\n")
}

func Disable() error {
	if err := os.Remove(plistPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing the login item: %w", err)
	}
	return nil
}
