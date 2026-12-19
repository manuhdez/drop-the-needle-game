package spotify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"drop-the-needle/backend/internal/game"
)

const (
	SessionCookieName = "dtn_spotify_sid"
	StateCookieName   = "dtn_spotify_state"
)

var requiredScopes = []string{
	"streaming",
	"user-read-private",
	"user-read-playback-state",
	"user-modify-playback-state",
}

type Config struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	WebOrigin    string
	AccountsBase string
	APIBase      string
	CookieSecure bool
	CookieMaxAge int
}

func ConfigFromEnv() Config {
	accounts := strings.TrimRight(envOr("SPOTIFY_ACCOUNTS_BASE_URL", "https://accounts.spotify.com"), "/")
	apiBase := strings.TrimRight(envOr("SPOTIFY_API_BASE_URL", "https://api.spotify.com/v1"), "/")
	return Config{
		ClientID:     os.Getenv("SPOTIFY_CLIENT_ID"),
		ClientSecret: os.Getenv("SPOTIFY_CLIENT_SECRET"),
		RedirectURI:  envOr("SPOTIFY_REDIRECT_URI", "http://localhost:5173/api/auth/spotify/callback"),
		WebOrigin:    strings.TrimRight(envOr("WEB_ORIGIN", "http://localhost:5173"), "/"),
		AccountsBase: accounts,
		APIBase:      apiBase,
		CookieSecure: strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true"),
		CookieMaxAge: 30 * 24 * 60 * 60,
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

type Profile struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Product     string `json:"product"`
}

type Session struct {
	ID           string
	Profile      Profile
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	Scopes       []string
}

type Status struct {
	Connected   bool   `json:"connected"`
	DisplayName string `json:"displayName,omitempty"`
	Product     string `json:"product,omitempty"`
	// Premium is nil when Spotify does not report the account product, which
	// is the case for development-mode apps since the February 2026 Web API
	// update. Clients fall back to the Web Playback SDK in that case.
	Premium  *bool `json:"premium"`
	ScopesOK bool  `json:"scopesOk,omitempty"`
}

// Premium reports the subscription state when Spotify still returns the
// product field. It returns nil when the product is unknown.
func (p Profile) Premium() *bool {
	product := strings.TrimSpace(p.Product)
	if product == "" {
		return nil
	}
	value := strings.EqualFold(product, "premium")
	return &value
}

type PlaybackToken struct {
	AccessToken string `json:"accessToken"`
	ExpiresAt   int64  `json:"expiresAt"`
}

type pendingAuth struct {
	verifier  string
	returnTo  string
	expiresAt time.Time
}

type appToken struct {
	value     string
	expiresAt time.Time
}

type Service struct {
	cfg        Config
	httpClient *http.Client

	mu          sync.Mutex
	sessions    map[string]*Session
	pending     map[string]pendingAuth
	appTok      appToken
	refreshLock sync.Mutex
}

func NewService(cfg Config) *Service {
	if cfg.AccountsBase == "" {
		cfg.AccountsBase = "https://accounts.spotify.com"
	}
	if cfg.APIBase == "" {
		cfg.APIBase = "https://api.spotify.com/v1"
	}
	if cfg.WebOrigin == "" {
		cfg.WebOrigin = "http://localhost:5173"
	}
	if cfg.CookieMaxAge <= 0 {
		cfg.CookieMaxAge = 30 * 24 * 60 * 60
	}
	return &Service{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		sessions:   map[string]*Session{},
		pending:    map[string]pendingAuth{},
	}
}

func (s *Service) Config() Config {
	return s.cfg
}

func (s *Service) RequiredScopes() []string {
	out := make([]string, len(requiredScopes))
	copy(out, requiredScopes)
	return out
}

func randomToken(bytesCount int) string {
	buf := make([]byte, bytesCount)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand failure is unrecoverable for security-sensitive tokens.
		panic(fmt.Sprintf("spotify: rand: %v", err))
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func safeReturnTo(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return "/host"
	}
	if strings.Contains(trimmed, "\n") || strings.Contains(trimmed, "\r") {
		return "/host"
	}
	return trimmed
}

func (s *Service) prunePendingLocked(now time.Time) {
	for key, pending := range s.pending {
		if now.After(pending.expiresAt) {
			delete(s.pending, key)
		}
	}
}

func (s *Service) LoginURL(returnTo string) (authURL, state string) {
	state = randomToken(24)
	verifier := randomToken(32)
	now := time.Now()
	s.mu.Lock()
	s.prunePendingLocked(now)
	s.pending[state] = pendingAuth{
		verifier:  verifier,
		returnTo:  safeReturnTo(returnTo),
		expiresAt: now.Add(10 * time.Minute),
	}
	s.mu.Unlock()

	q := url.Values{}
	q.Set("client_id", s.cfg.ClientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", s.cfg.RedirectURI)
	q.Set("scope", strings.Join(requiredScopes, " "))
	q.Set("state", state)
	q.Set("code_challenge", pkceChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	return s.cfg.AccountsBase + "/authorize?" + q.Encode(), state
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func (s *Service) doTokenRequest(ctx context.Context, form url.Values) (tokenResponse, error) {
	useBasic := s.cfg.ClientID != "" && s.cfg.ClientSecret != ""
	if useBasic {
		form.Del("client_id")
	} else {
		form.Set("client_id", s.cfg.ClientID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.AccountsBase+"/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if useBasic {
		req.SetBasicAuth(s.cfg.ClientID, s.cfg.ClientSecret)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return tokenResponse{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var token tokenResponse
	_ = json.Unmarshal(body, &token)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if token.Error != "" {
			return token, fmt.Errorf("token request failed: %s", token.Error)
		}
		return token, fmt.Errorf("token request failed with status %d", resp.StatusCode)
	}
	if token.AccessToken == "" {
		return token, fmt.Errorf("token response missing access_token")
	}
	return token, nil
}

// Callback completes Authorization Code + PKCE and creates a session.
func (s *Service) Callback(ctx context.Context, code, state string) (*Session, string, error) {
	if code == "" || state == "" {
		return nil, "/host", game.NewError("spotify_auth_required", "Spotify authorization failed.")
	}
	s.mu.Lock()
	pending, ok := s.pending[state]
	delete(s.pending, state)
	s.mu.Unlock()
	if !ok || time.Now().After(pending.expiresAt) {
		return nil, "/host", game.NewError("spotify_auth_required", "Spotify authorization expired. Please try again.")
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", s.cfg.RedirectURI)
	form.Set("client_id", s.cfg.ClientID)
	form.Set("code_verifier", pending.verifier)
	token, err := s.doTokenRequest(ctx, form)
	if err != nil {
		return nil, pending.returnTo, game.NewError("spotify_auth_required", "Could not complete Spotify login.")
	}

	profile, err := s.fetchProfile(ctx, token.AccessToken)
	if err != nil {
		return nil, pending.returnTo, game.NewError("spotify_unavailable", "Could not read your Spotify profile.")
	}

	var scopes []string
	if token.Scope != "" {
		scopes = strings.Fields(token.Scope)
	}
	session := &Session{
		ID:           randomToken(32),
		Profile:      profile,
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(token.ExpiresIn) * time.Second),
		Scopes:       scopes,
	}
	s.mu.Lock()
	s.sessions[session.ID] = session
	s.mu.Unlock()
	copied := *session
	return &copied, pending.returnTo, nil
}

func (s *Service) fetchProfile(ctx context.Context, accessToken string) (Profile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.APIBase+"/me", nil)
	if err != nil {
		return Profile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return Profile{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Profile{}, fmt.Errorf("profile status %d", resp.StatusCode)
	}
	var raw struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
		Product     string `json:"product"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return Profile{}, err
	}
	if raw.ID == "" {
		return Profile{}, fmt.Errorf("profile missing id")
	}
	if raw.DisplayName == "" {
		raw.DisplayName = raw.ID
	}
	return Profile{ID: raw.ID, DisplayName: raw.DisplayName, Product: raw.Product}, nil
}

func (s *Service) Session(sid string) *Session {
	if sid == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sid]
	if !ok {
		return nil
	}
	copied := *session
	copied.Scopes = append([]string(nil), session.Scopes...)
	return &copied
}

func (s *Service) hasRequiredScopes(scopes []string) bool {
	have := map[string]bool{}
	for _, scope := range scopes {
		have[scope] = true
	}
	for _, required := range requiredScopes {
		if !have[required] {
			return false
		}
	}
	return true
}

func (s *Service) Status(sid string) Status {
	session := s.Session(sid)
	if session == nil {
		return Status{Connected: false}
	}
	return Status{
		Connected:   true,
		DisplayName: session.Profile.DisplayName,
		Product:     session.Profile.Product,
		Premium:     session.Profile.Premium(),
		ScopesOK:    s.hasRequiredScopes(session.Scopes),
	}
}

func (s *Service) Disconnect(sid string) {
	if sid == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, sid)
	s.mu.Unlock()
}

// AccessToken returns a valid access token, refreshing it when close to expiry.
func (s *Service) AccessToken(sid string) (string, time.Time, error) {
	session := s.Session(sid)
	if session == nil {
		return "", time.Time{}, game.NewError("spotify_auth_required", "Connect Spotify first.")
	}
	if time.Until(session.ExpiresAt) > 60*time.Second && session.AccessToken != "" {
		return session.AccessToken, session.ExpiresAt, nil
	}
	return s.refreshSession(sid, false)
}

func (s *Service) refreshSession(sid string, force bool) (string, time.Time, error) {
	s.refreshLock.Lock()
	defer s.refreshLock.Unlock()

	s.mu.Lock()
	session, ok := s.sessions[sid]
	if !ok {
		s.mu.Unlock()
		return "", time.Time{}, game.NewError("spotify_auth_required", "Connect Spotify first.")
	}
	if !force && time.Until(session.ExpiresAt) > 60*time.Second && session.AccessToken != "" {
		token, expiry := session.AccessToken, session.ExpiresAt
		s.mu.Unlock()
		return token, expiry, nil
	}
	refreshToken := session.RefreshToken
	s.mu.Unlock()

	fail := func() (string, time.Time, error) {
		s.mu.Lock()
		delete(s.sessions, sid)
		s.mu.Unlock()
		return "", time.Time{}, game.NewError("spotify_auth_required", "Reconnect your Spotify account.")
	}
	if refreshToken == "" {
		return fail()
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	token, err := s.doTokenRequest(context.Background(), form)
	if err != nil {
		return fail()
	}
	expiry := time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	s.mu.Lock()
	if session, ok := s.sessions[sid]; ok {
		session.AccessToken = token.AccessToken
		session.ExpiresAt = expiry
		if token.RefreshToken != "" {
			session.RefreshToken = token.RefreshToken
		}
	}
	s.mu.Unlock()
	return token.AccessToken, expiry, nil
}

func (s *Service) PlaybackToken(sid string) (PlaybackToken, error) {
	token, expiry, err := s.AccessToken(sid)
	if err != nil {
		return PlaybackToken{}, err
	}
	return PlaybackToken{AccessToken: token, ExpiresAt: expiry.UnixMilli()}, nil
}

func (s *Service) clientToken(ctx context.Context) (string, error) {
	if s.cfg.ClientID == "" || s.cfg.ClientSecret == "" {
		return "", game.NewError("spotify_unavailable", "Spotify is not configured.")
	}
	s.mu.Lock()
	cached := s.appTok
	s.mu.Unlock()
	if cached.value != "" && time.Until(cached.expiresAt) > 60*time.Second {
		return cached.value, nil
	}
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	if s.cfg.ClientSecret == "" {
		form.Set("client_id", s.cfg.ClientID)
	}
	token, err := s.doTokenRequest(ctx, form)
	if err != nil {
		return "", game.NewError("spotify_unavailable", "Spotify is unavailable right now.")
	}
	expiry := time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	s.mu.Lock()
	s.appTok = appToken{value: token.AccessToken, expiresAt: expiry}
	s.mu.Unlock()
	return token.AccessToken, nil
}

// StopHostPlayback best-effort pauses the host's registered device using any
// active session belonging to that Spotify user. It is safe to call in a
// goroutine; errors are intentionally ignored.
func (s *Service) StopHostPlayback(hostSpotifyUserID, deviceID string) {
	if hostSpotifyUserID == "" || deviceID == "" {
		return
	}
	s.mu.Lock()
	sessionIDs := make([]string, 0, 1)
	for sid, session := range s.sessions {
		if session.Profile.ID == hostSpotifyUserID {
			sessionIDs = append(sessionIDs, sid)
		}
	}
	s.mu.Unlock()
	for _, sid := range sessionIDs {
		if err := s.Pause(sid, deviceID); err == nil {
			return
		}
	}
}

func (s *Service) Play(sid, deviceID, trackURI string, positionMs int) error {
	if trackURI == "" || deviceID == "" {
		return game.NewError("playback_failed", "No Spotify device is ready.")
	}
	body, _ := json.Marshal(map[string]any{
		"uris":        []string{trackURI},
		"position_ms": positionMs,
	})
	endpoint := s.cfg.APIBase + "/me/player/play?device_id=" + url.QueryEscape(deviceID)
	return s.playerRequest(sid, http.MethodPut, endpoint, body)
}

func (s *Service) Pause(sid, deviceID string) error {
	endpoint := s.cfg.APIBase + "/me/player/pause"
	if deviceID != "" {
		endpoint += "?device_id=" + url.QueryEscape(deviceID)
	}
	return s.playerRequest(sid, http.MethodPut, endpoint, nil)
}

func (s *Service) playerRequest(sid, method, endpoint string, body []byte) error {
	token, _, err := s.AccessToken(sid)
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 2; attempt++ {
		var reader io.Reader
		if body != nil {
			reader = strings.NewReader(string(body))
		}
		req, err := http.NewRequest(method, endpoint, reader)
		if err != nil {
			return game.NewError("playback_failed", "Could not call Spotify playback.")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := s.httpClient.Do(req)
		if err != nil {
			return game.NewError("playback_failed", "Spotify playback request failed.")
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		status := resp.StatusCode
		retryAfter := resp.Header.Get("Retry-After")
		resp.Body.Close()
		if status == http.StatusUnauthorized && attempt == 0 {
			token, _, err = s.refreshSession(sid, true)
			if err != nil {
				return err
			}
			continue
		}
		if status == http.StatusTooManyRequests {
			seconds := parseRetryAfter(retryAfter)
			message := "Spotify is rate limiting playback. Try again shortly."
			if seconds > 0 {
				message = fmt.Sprintf("Spotify is rate limiting playback. Try again in %d seconds.", seconds)
			}
			return &game.Error{Code: "spotify_rate_limited", Message: message, RetryAfter: seconds}
		}
		if status == http.StatusForbidden {
			return game.NewError("spotify_not_premium", "Spotify Premium is required for playback.")
		}
		if status < 200 || status >= 300 {
			return game.NewError("playback_failed", "Spotify rejected the playback request.")
		}
		return nil
	}
	return game.NewError("playback_failed", "Spotify playback failed.")
}
