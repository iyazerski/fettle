package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/settings"
)

const maxAnswerDuration = 300 * time.Second

type Effort string

const (
	EffortNone Effort = "none"
	EffortLow  Effort = "low"
)

func EffortFor(reasoning bool) Effort {
	if reasoning {
		return EffortLow
	}
	return EffortNone
}

type Ask struct {
	System string
	Text   string
	Model  string
	Effort Effort
}

func (a Ask) requireModel() (string, error) {
	if a.Model == "" {
		return "", errors.New("no model is chosen")
	}
	return a.Model, nil
}

type MissingKind uint8

const (
	MissingNone MissingKind = iota
	MissingOnDevice
	MissingSignIn
	MissingAPIURL
	MissingModel
)

type Missing struct {
	Kind         MissingKind
	Availability Availability
}

type BackendKind uint8

const (
	BackendOnDevice BackendKind = iota
	BackendChatGPT
	BackendAPI
)

type Backend struct {
	Kind     BackendKind
	ChatGPT  *settings.ChatGptAuth
	Base     string
	Key      string
	OnDevice OnDeviceDriver
}

func BackendOf(s settings.Settings, onDevice OnDeviceDriver) (Backend, Missing) {
	switch s.Provider {
	case settings.ProviderOnDevice:
		avail := AvailabilityNotEligible
		if onDevice != nil {
			avail = onDevice.Availability()
		}
		if avail != AvailabilityReady {
			return Backend{}, Missing{Kind: MissingOnDevice, Availability: avail}
		}
		return Backend{Kind: BackendOnDevice, OnDevice: onDevice}, Missing{}
	case settings.ProviderChatGPT:
		if s.Credentials.ChatGPT == nil {
			return Backend{}, Missing{Kind: MissingSignIn}
		}
		return Backend{Kind: BackendChatGPT, ChatGPT: s.Credentials.ChatGPT.Clone()}, Missing{}
	case settings.ProviderAPI:
		base := strings.TrimRight(strings.TrimSpace(s.APIBase), "/")
		if base == "" {
			return Backend{}, Missing{Kind: MissingAPIURL}
		}
		return Backend{
			Kind: BackendAPI,
			Base: base,
			Key:  strings.TrimSpace(s.Credentials.APIKey),
		}, Missing{}
	default:
		return Backend{}, Missing{Kind: MissingAPIURL}
	}
}

func BackendWithModel(s settings.Settings, onDevice OnDeviceDriver) (Backend, string, Missing) {
	b, miss := BackendOf(s, onDevice)
	if miss.Kind != MissingNone {
		return Backend{}, "", miss
	}
	model, needsModel := s.Model()
	model = strings.TrimSpace(model)
	if needsModel && model == "" {
		return Backend{}, "", Missing{Kind: MissingModel}
	}
	return b, model, Missing{}
}

// NewHTTPClient builds a client with connect/header timeouts but no overall Timeout
// (per-request contexts bound streaming answers).
func NewHTTPClient() *http.Client {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 120 * time.Second,
		MaxIdleConnsPerHost:   8,
	}
	return &http.Client{Transport: transport}
}

func userAgent() string {
	return "fettle/" + appinfo.Version
}

// Stream sends ask and retries without reasoning effort only when the model
// rejects the requested reasoning setting before streaming any tokens.
func (b Backend) Stream(ctx context.Context, client *http.Client, ask Ask, onDelta func(string)) error {
	ctx, cancel := context.WithTimeout(ctx, maxAnswerDuration)
	defer cancel()

	effort := ask.Effort
	err := b.send(ctx, client, ask, &effort, onDelta)
	if err != nil && rejectsEffort(err) {
		err = b.send(ctx, client, ask, nil, onDelta)
	}
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == context.DeadlineExceeded {
		return errors.New("the model took too long to answer")
	}
	return err
}

func (b Backend) send(ctx context.Context, client *http.Client, ask Ask, effort *Effort, onDelta func(string)) error {
	switch b.Kind {
	case BackendOnDevice:
		if b.OnDevice == nil {
			return errors.New("on-device model is unavailable")
		}
		return b.OnDevice.Stream(ctx, ask.System, ask.Text, onDelta)
	case BackendChatGPT:
		return streamChatGPT(ctx, client, b.ChatGPT, ask, effort, onDelta)
	case BackendAPI:
		return streamCompat(ctx, client, b.Base, b.Key, ask, effort, onDelta)
	default:
		return errors.New("unknown backend")
	}
}

func (b Backend) Models(ctx context.Context, client *http.Client) ([]string, error) {
	var models []string
	var err error
	switch b.Kind {
	case BackendOnDevice:
		return nil, nil
	case BackendChatGPT:
		models, err = chatGPTModels(ctx, client, b.ChatGPT)
	case BackendAPI:
		models, err = compatModels(ctx, client, b.Base, b.Key)
	}
	if err != nil {
		return nil, err
	}
	slices.Sort(models)
	models = slices.Compact(models)
	return models, nil
}

type refusedError struct {
	statusCode int
	statusText string
	message    string
}

func (e refusedError) Error() string {
	return fmt.Sprintf("%s (%s)", e.message, e.statusText)
}

func rejectsEffort(err error) bool {
	var r refusedError
	if !errors.As(err, &r) {
		return false
	}
	return r.statusCode == http.StatusBadRequest &&
		strings.Contains(strings.ToLower(r.message), "reasoning")
}

func checkResponse(resp *http.Response) (*http.Response, error) {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	_ = resp.Body.Close()
	statusText := resp.Status
	if statusText == "" {
		statusText = fmt.Sprintf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	return nil, refusedError{
		statusCode: resp.StatusCode,
		statusText: statusText,
		message:    extractErrorMessage(string(body)),
	}
}

func extractErrorMessage(body string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(body), &obj); err == nil && obj != nil {
		if msg := lookupString(obj, "error", "message"); msg != "" {
			return truncateRunes(msg, 300)
		}
		if msg := lookupString(obj, "error"); msg != "" {
			return truncateRunes(msg, 300)
		}
		if msg := lookupString(obj, "detail", "message"); msg != "" {
			return truncateRunes(msg, 300)
		}
		if msg := lookupString(obj, "detail"); msg != "" {
			return truncateRunes(msg, 300)
		}
		if msg := lookupString(obj, "message"); msg != "" {
			return truncateRunes(msg, 300)
		}
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return "the server gave no reason"
	}
	return truncateRunes(trimmed, 300)
}

func lookupString(m map[string]any, keys ...string) string {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = mm[k]
	}
	s, _ := cur.(string)
	return s
}

func truncateRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}
