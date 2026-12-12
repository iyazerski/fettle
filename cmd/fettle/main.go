package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/egoist/mygo"
	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/settings"
	fettleui "github.com/iyazerski/fettle/internal/ui"
)

func main() {
	if slices.Contains(os.Args[1:], "--version") {
		fmt.Printf("%s %s\n", appinfo.Name(), appinfo.Version)
		return
	}

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dir := filepath.Join(home, "Library", "Application Support", appinfo.Name())
	lock, err := acquireSingleInstance(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if lock == nil {
		return
	}
	defer lock.Close()

	if err := native.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "initializing native macOS bridge: %v\n", err)
		os.Exit(1)
	}

	background := slices.Contains(os.Args[1:], "--background")

	cfgPath := filepath.Join(dir, "settings.json")
	cfg := settings.Load(cfgPath)
	cfg.Credentials = native.LoadCredentials()

	state := fettleui.NewState(cfg, cfgPath, native.OnDevice{})

	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		state.Started(background)
	})
	mygo.App.OnActivate(func(_ bool) {
		state.OpenFromMenuBar()
	})
	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		state.Quitting()
	})

	if err := mygo.App.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", appinfo.Name(), err)
		os.Exit(1)
	}
}

func acquireSingleInstance(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating %s: %w", dir, err)
	}
	path := filepath.Join(dir, "lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil
		}
		return nil, fmt.Errorf("locking %s: %w", path, err)
	}
	return f, nil
}
