package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/loginitem"
)

const (
	repo      = "iyazerski/fettle"
	asset     = "Fettle.zip"
	signerReq = `=identifier "dev.iyazerski.fettle" and anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] and certificate leaf[field.1.2.840.113635.100.6.1.13] and certificate leaf[subject.OU] = "78AKVJ55P3"`
)

// ExchangeFunc atomically swaps two paths (renamex_np RENAME_SWAP on macOS).
type ExchangeFunc func(a, b string) error

func Available(ctx context.Context, client *http.Client) (string, bool, error) {
	latest, err := fetchLatest(ctx, client)
	if err != nil {
		return "", false, err
	}
	ok, err := isNewer(latest, appinfo.Version)
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", false, nil
	}
	return latest, true, nil
}

func fetchLatest(ctx context.Context, client *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "fettle/"+appinfo.Version)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("reading the latest release: HTTP %s", resp.Status)
	}
	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", fmt.Errorf("reading the latest release: %w", err)
	}
	return strings.TrimPrefix(release.TagName, "v"), nil
}

func isNewer(candidate, current string) (bool, error) {
	c, err := parseSemver(candidate)
	if err != nil {
		return false, err
	}
	cur, err := parseSemver(current)
	if err != nil {
		return false, err
	}
	return slices.Compare(c[:], cur[:]) > 0, nil
}

func parseSemver(v string) ([3]int, error) {
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return [3]int{}, fmt.Errorf("unexpected version %s", v)
	}
	var out [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, fmt.Errorf("unexpected version %s", v)
		}
		out[i] = n
	}
	return out, nil
}

func Install(ctx context.Context, client *http.Client, version string, exchange ExchangeFunc) (string, error) {
	if appinfo.Dev {
		return "", fmt.Errorf("%s doesn't update itself: rebuild it with make dev", appinfo.Name())
	}
	appPath, err := runningApp()
	if err != nil {
		return "", err
	}
	baseURL := fmt.Sprintf("https://github.com/%s/releases/download/v%s/%s", repo, version, asset)
	parent := filepath.Dir(appPath)
	work, err := os.MkdirTemp(parent, ".fettle-update-*")
	if err != nil {
		return "", fmt.Errorf("%s can't write to %s: %w", appinfo.Name(), parent, err)
	}
	defer os.RemoveAll(work)

	archive := filepath.Join(work, asset)
	file, err := os.OpenFile(archive, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	err = download(ctx, client, baseURL, io.MultiWriter(file, digest), 128<<20)
	if err := errors.Join(err, file.Close()); err != nil {
		return "", err
	}

	var checksum bytes.Buffer
	if err := download(ctx, client, baseURL+".sha256", &checksum, 4096); err != nil {
		return "", err
	}
	fields := strings.Fields(checksum.String())
	if len(fields) == 0 || !strings.EqualFold(hex.EncodeToString(digest.Sum(nil)), fields[0]) {
		return "", errors.New("the download is damaged: its checksum doesn't match")
	}
	if err := swapApp(appPath, work, exchange); err != nil {
		return "", err
	}
	return appPath, nil
}

func Relaunch(appPath string) error {
	cmd := exec.Command("/bin/sh", "-c",
		`while kill -0 "$1" 2>/dev/null; do sleep 0.1; done; exec /usr/bin/open "$0"`,
		appPath, strconv.Itoa(os.Getpid()),
	)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting the new version: %w", err)
	}
	return nil
}

func runningApp() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	app, ok := loginitem.BundleOf(resolved)
	if !ok {
		return "", fmt.Errorf("%s isn't running from Fettle.app, so it can't update itself", appinfo.Name())
	}
	return app, nil
}

func download(ctx context.Context, client *http.Client, url string, dst io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "fettle/"+appinfo.Version)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("downloading %s: HTTP %s", url, resp.Status)
	}
	n, err := io.Copy(dst, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return fmt.Errorf("downloading %s: %w", url, err)
	}
	if n > limit {
		return fmt.Errorf("download exceeds %d bytes: %s", limit, url)
	}
	return nil
}

func swapApp(appPath, work string, exchange ExchangeFunc) error {
	if err := runCmd("/usr/bin/ditto", "-x", "-k", filepath.Join(work, asset), work); err != nil {
		return err
	}
	newApp := filepath.Join(work, "Fettle.app")
	if info, err := os.Lstat(newApp); err != nil || !info.IsDir() {
		return errors.New("the download has no Fettle.app")
	}
	if err := runCmd("/usr/bin/codesign", "--verify", "--strict", "-R", signerReq, newApp); err != nil {
		return fmt.Errorf("the download isn't signed by Fettle's release certificate: %w", err)
	}
	if err := exchange(newApp, appPath); err != nil {
		return fmt.Errorf("putting the new version in place: %w", err)
	}
	return nil
}

func runCmd(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%s failed: %s", name, msg)
		}
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return nil
}
