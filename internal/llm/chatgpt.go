package llm

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/iyazerski/fettle/internal/settings"
)

const (
	chatGPTClientID     = "app_EMoamEEZ73f0CkXaXp7hrann"
	chatGPTAuthorizeURL = "https://auth.openai.com/oauth/authorize"
	chatGPTTokenURL     = "https://auth.openai.com/oauth/token"
	chatGPTRedirectURI  = "http://localhost:1455/auth/callback"
	chatGPTScope        = "openid profile email offline_access"
	codexURL            = "https://chatgpt.com/backend-api/codex"
	authClaimKey        = "https://api.openai.com/auth"
	refreshEarlySec     = 300
	loginTimeout        = 300 * time.Second
)

func ChatGPTExpiring(auth *settings.ChatGptAuth) bool {
	if auth == nil {
		return false
	}
	return auth.ExpiresAt-time.Now().Unix() <= refreshEarlySec
}

func ChatGPTLogin(ctx context.Context, client *http.Client, openURL func(string)) (*settings.ChatGptAuth, error) {
	verifier, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state, err := randomToken(16)
	if err != nil {
		return nil, err
	}

	u, err := url.Parse(chatGPTAuthorizeURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", chatGPTClientID)
	q.Set("redirect_uri", chatGPTRedirectURI)
	q.Set("scope", chatGPTScope)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	q.Set("id_token_add_organizations", "true")
	q.Set("codex_cli_simplified_flow", "true")
	q.Set("originator", "fettle")
	u.RawQuery = q.Encode()

	ln, err := net.Listen("tcp", "127.0.0.1:1455")
	if err != nil {
		return nil, fmt.Errorf("port 1455 is busy: close other apps that are signing in to OpenAI and try again: %w", err)
	}
	defer ln.Close()

	if openURL != nil {
		openURL(u.String())
	}

	loginCtx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()

	code, err := waitForOAuthCallback(loginCtx, ln, state)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("the sign-in timed out")
		}
		return nil, err
	}

	tokens, err := exchangeToken(ctx, client, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {chatGPTClientID},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {chatGPTRedirectURI},
	})
	if err != nil {
		return nil, err
	}
	return tokens.intoAuth(nil)
}

func ChatGPTRefresh(ctx context.Context, client *http.Client, auth *settings.ChatGptAuth) (*settings.ChatGptAuth, error) {
	tokens, err := exchangeToken(ctx, client, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {auth.Refresh},
		"client_id":     {chatGPTClientID},
	})
	if err != nil {
		return nil, fmt.Errorf("the ChatGPT sign-in expired: sign in again in Settings: %w", err)
	}
	return tokens.intoAuth(auth)
}

func streamChatGPT(ctx context.Context, client *http.Client, auth *settings.ChatGptAuth, ask Ask, effort *Effort, onDelta func(string)) error {
	model, err := ask.requireModel()
	if err != nil {
		return err
	}
	payload := map[string]any{
		"model":        model,
		"store":        false,
		"stream":       true,
		"instructions": ask.System,
		"input": []map[string]any{
			{
				"type": "message",
				"role": "user",
				"content": []map[string]string{
					{"type": "input_text", "text": ask.Text},
				},
			},
		},
		"text": map[string]string{"verbosity": "low"},
	}
	if effort != nil {
		payload["reasoning"] = map[string]string{"effort": string(*effort)}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, codexURL+"/responses", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+auth.Access)
	req.Header.Set("chatgpt-account-id", auth.AccountID)
	req.Header.Set("originator", "fettle")
	req.Header.Set("OpenAI-Beta", "responses=experimental")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("User-Agent", userAgent())

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp, err = checkResponse(resp)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return readSSE(resp.Body, func(data string) (sseFlow, error) {
		var ev map[string]any
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return sseMore, err
		}
		typ, _ := ev["type"].(string)
		switch typ {
		case "response.output_text.delta":
			if delta, _ := ev["delta"].(string); delta != "" && onDelta != nil {
				onDelta(delta)
			}
			return sseMore, nil
		case "response.completed", "response.done":
			return sseDone, nil
		case "response.incomplete":
			reason := lookupString(ev, "response", "incomplete_details", "reason")
			if reason == "" {
				reason = "unknown"
			}
			return sseMore, fmt.Errorf("the answer was cut off (%s)", reason)
		case "response.failed", "error":
			msg := lookupString(ev, "response", "error", "message")
			if msg == "" {
				msg = lookupString(ev, "message")
			}
			if msg == "" {
				msg = extractErrorMessage(data)
			}
			return sseMore, errors.New(msg)
		default:
			return sseMore, nil
		}
	})
}

func chatGPTModels(ctx context.Context, client *http.Client, auth *settings.ChatGptAuth) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, codexURL+"/models?client_version=1.0.0", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+auth.Access)
	req.Header.Set("chatgpt-account-id", auth.AccountID)
	req.Header.Set("originator", "fettle")
	req.Header.Set("User-Agent", userAgent())

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	resp, err = checkResponse(resp)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var list struct {
		Models []struct {
			Slug       string  `json:"slug"`
			Visibility *string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range list.Models {
		if m.Visibility != nil && *m.Visibility == "hide" {
			continue
		}
		out = append(out, m.Slug)
	}
	return out, nil
}

type oauthTokens struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken *string `json:"refresh_token"`
	IDToken      *string `json:"id_token"`
	ExpiresIn    int64   `json:"expires_in"`
}

func (t oauthTokens) intoAuth(old *settings.ChatGptAuth) (*settings.ChatGptAuth, error) {
	c := jwtClaims(t.AccessToken)
	accountID := lookupString(c, authClaimKey, "chatgpt_account_id")
	if accountID == "" {
		return nil, errors.New("the sign-in has no ChatGPT account: use an account with a ChatGPT plan")
	}
	var email *string
	if t.IDToken != nil {
		if e := lookupString(jwtClaims(*t.IDToken), "email"); e != "" {
			email = &e
		}
	}
	if email == nil && old != nil && old.Email != nil {
		e := *old.Email
		email = &e
	}
	refresh := ""
	if t.RefreshToken != nil {
		refresh = *t.RefreshToken
	} else if old != nil {
		refresh = old.Refresh
	}
	if refresh == "" {
		return nil, errors.New("the sign-in returned no refresh token")
	}
	return &settings.ChatGptAuth{
		Access:    t.AccessToken,
		Refresh:   refresh,
		ExpiresAt: time.Now().Unix() + t.ExpiresIn,
		AccountID: accountID,
		Email:     email,
	}, nil
}

func exchangeToken(ctx context.Context, client *http.Client, form url.Values) (oauthTokens, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, chatGPTTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return oauthTokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgent())
	resp, err := client.Do(req)
	if err != nil {
		return oauthTokens{}, err
	}
	resp, err = checkResponse(resp)
	if err != nil {
		return oauthTokens{}, err
	}
	defer resp.Body.Close()

	var tokens oauthTokens
	if err := json.NewDecoder(resp.Body).Decode(&tokens); err != nil {
		return oauthTokens{}, err
	}
	return tokens, nil
}

func waitForOAuthCallback(ctx context.Context, ln net.Listener, expectedState string) (string, error) {
	type result struct {
		code string
		err  error
	}
	done := make(chan result, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var res result
		switch {
		case q.Get("state") != expectedState:
			res.err = errors.New("the sign-in came back for another request")
		case q.Get("code") != "" && q.Get("error") == "":
			res.code = q.Get("code")
		default:
			reason := q.Get("error_description")
			if reason == "" {
				reason = q.Get("error")
			}
			if reason == "" {
				reason = "no code"
			}
			res.err = fmt.Errorf("the sign-in failed: %s", reason)
		}
		page := "Signed in to Fettle. You can close this tab."
		if res.err != nil {
			page = "Fettle couldn't sign in: " + html.EscapeString(res.err.Error())
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<!doctype html><meta charset=utf-8><title>Fettle</title><body style="font:16px -apple-system;padding:48px;text-align:center">%s</body>`, page)
		select {
		case done <- res:
		default:
		}
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case res := <-done:
		return res.code, res.err
	}
}

func jwtClaims(jwt string) map[string]any {
	parts := strings.Split(jwt, ".")
	if len(parts) < 2 {
		return nil
	}
	payload := strings.TrimRight(parts[1], "=")
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
