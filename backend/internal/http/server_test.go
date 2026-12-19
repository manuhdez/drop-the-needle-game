package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/labstack/echo/v4"

	"drop-the-needle/backend/internal/game"
	"drop-the-needle/backend/internal/spotify"
)

type fakeSpotify struct {
	server      *httptest.Server
	mu          sync.Mutex
	playCalls   int
	pauseCalls  int
	lastPlayURI string
}

func newFakeSpotify(t *testing.T) *fakeSpotify {
	t.Helper()
	fake := &fakeSpotify{}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		switch r.Form.Get("grant_type") {
		case "client_credentials":
			_, _ = w.Write([]byte(`{"access_token":"app-token","expires_in":3600,"token_type":"Bearer"}`))
		case "authorization_code":
			if r.Form.Get("code") == "free-code" {
				_, _ = w.Write([]byte(`{"access_token":"free-token","refresh_token":"free-refresh","expires_in":3600,"scope":"streaming user-read-private user-read-playback-state user-modify-playback-state"}`))
				return
			}
			if r.Form.Get("code") == "unknown-code" {
				_, _ = w.Write([]byte(`{"access_token":"unknown-token","refresh_token":"unknown-refresh","expires_in":3600,"scope":"streaming user-read-private user-read-playback-state user-modify-playback-state"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"host-token","refresh_token":"refresh-token","expires_in":3600,"scope":"streaming user-read-private user-read-playback-state user-modify-playback-state"}`))
		case "refresh_token":
			if r.Form.Get("refresh_token") == "free-refresh" {
				_, _ = w.Write([]byte(`{"access_token":"free-token","expires_in":3600}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"refreshed-token","expires_in":3600}`))
		default:
			http.Error(w, "bad grant", http.StatusBadRequest)
		}
	})
	mux.HandleFunc("/v1/me", func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer host-token", "Bearer refreshed-token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"host-user","display_name":"Host User","product":"premium"}`))
		case "Bearer free-token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"free-user","display_name":"Free User","product":"free"}`))
		case "Bearer unknown-token":
			// Development-mode apps no longer receive the product field.
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"unknown-user","display_name":"Unknown User"}`))
		default:
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}
	})
	mux.HandleFunc("/v1/playlists/", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		// v1 playlists <id> [items]
		if len(parts) < 3 {
			http.NotFound(w, r)
			return
		}
		id := parts[2]
		switch id {
		case "missing":
			http.NotFound(w, r)
			return
		case "private":
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		case "limited":
			w.Header().Set("Retry-After", "17")
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		case "broken":
			http.Error(w, "upstream error", http.StatusInternalServerError)
			return
		}
		count := 24
		if id == "small" {
			count = 5
		}
		w.Header().Set("Content-Type", "application/json")
		if len(parts) == 3 {
			_, _ = fmt.Fprintf(w, `{"id":%q,"name":"Test Playlist","description":"A test playlist","images":[{"url":"https://img.test/cover.jpg"}],"tracks":{"total":%d}}`, id, count)
			return
		}
		if len(parts) == 4 && parts[3] == "items" {
			offset := 0
			_, _ = fmt.Sscanf(r.URL.Query().Get("offset"), "%d", &offset)
			if offset > 0 {
				_, _ = w.Write([]byte(`{"items":[]}`))
				return
			}
			items := make([]string, 0, count)
			for i := 0; i < count; i++ {
				items = append(items, fmt.Sprintf(`{"item":{"type":"track","id":"trk%02d","uri":"spotify:track:trk%02d","name":"Song %02d","duration_ms":210000,"artists":[{"name":"Artist %d"}],"album":{"name":"Album","album_type":"album","release_date":"%d-01-01","images":[{"url":"https://img.test/track%02d.jpg"}]}}}`, i, i, i, i%3, 1980+i, i))
			}
			_, _ = fmt.Fprintf(w, `{"items":[%s],"total":%d}`, strings.Join(items, ","), count)
			return
		}
		http.NotFound(w, r)
	})
	playHandler := func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		fake.playCalls++
		var body struct {
			URIs []string `json:"uris"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.URIs) > 0 {
			fake.lastPlayURI = body.URIs[0]
		}
		fake.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}
	mux.HandleFunc("/v1/me/player/play", playHandler)
	mux.HandleFunc("/v1/me/player/pause", func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		fake.pauseCalls++
		fake.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	fake.server = httptest.NewServer(mux)
	t.Cleanup(fake.server.Close)
	return fake
}

func newTestStack(t *testing.T) (*echo.Echo, *fakeSpotify) {
	t.Helper()
	return newTestStackWithConfig(t, false)
}

func newTestStackWithConfig(t *testing.T, cookieSecure bool) (*echo.Echo, *fakeSpotify) {
	t.Helper()
	fake := newFakeSpotify(t)
	svc := spotify.NewService(spotify.Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		RedirectURI:  "http://localhost:5173/api/auth/spotify/callback",
		WebOrigin:    "http://localhost:5173",
		CookieSecure: cookieSecure,
		AccountsBase: fake.server.URL,
		APIBase:      fake.server.URL + "/v1",
	})
	e := echo.New()
	engine := game.NewEngine(svc)
	NewServer(engine, svc).Register(e)
	return e, fake
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func loginHost(t *testing.T, e *echo.Echo) *http.Cookie {
	t.Helper()
	return loginHostWithCode(t, e, "/host", "test-code")
}

func loginHostWithCode(t *testing.T, e *echo.Echo, returnTo, code string) *http.Cookie {
	t.Helper()
	loginReq := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/login?returnTo="+url.QueryEscape(returnTo), nil)
	loginRec := httptest.NewRecorder()
	e.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusFound {
		t.Fatalf("login: expected 302, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	stateCookie := findCookie(loginRec.Result().Cookies(), spotify.StateCookieName)
	if stateCookie == nil {
		t.Fatal("login did not set state cookie")
	}
	location, err := url.Parse(loginRec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse authorize redirect: %v", err)
	}
	state := location.Query().Get("state")
	if state == "" || location.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("expected PKCE authorize URL, got %s", location.String())
	}

	callbackReq := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/callback?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state), nil)
	callbackReq.AddCookie(stateCookie)
	callbackRec := httptest.NewRecorder()
	e.ServeHTTP(callbackRec, callbackReq)
	if callbackRec.Code != http.StatusFound {
		t.Fatalf("callback: expected 302, got %d: %s", callbackRec.Code, callbackRec.Body.String())
	}
	if strings.Contains(callbackRec.Header().Get("Location"), "spotifyError") {
		t.Fatalf("callback failed: %s", callbackRec.Header().Get("Location"))
	}
	sessionCookie := findCookie(callbackRec.Result().Cookies(), spotify.SessionCookieName)
	if sessionCookie == nil || sessionCookie.Value == "" || !sessionCookie.HttpOnly {
		t.Fatal("callback did not set HttpOnly session cookie")
	}
	return sessionCookie
}

func requestJSON(t *testing.T, e *echo.Echo, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return requestJSONCookie(t, e, method, path, body, nil)
}

func requestJSONCookie(t *testing.T, e *echo.Echo, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func createTestRoom(t *testing.T, e *echo.Echo, hostCookie *http.Cookie) game.CreateRoomResult {
	t.Helper()
	timer := 45
	rec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms", map[string]any{
		"nickname": "Alice",
		"config": map[string]any{
			"targetCards":       10,
			"placementTimerSec": timer,
			"playMode":          "host_plays",
			"gameMode":          "original",
			"playlistUrl":       "https://open.spotify.com/playlist/testlist",
		},
	}, hostCookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created game.CreateRoomResult
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	return created
}

func TestHealth(t *testing.T) {
	e, _ := newTestStack(t)
	rec := requestJSON(t, e, http.MethodGet, "/api/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateRequiresSpotifyAndPremium(t *testing.T) {
	e, _ := newTestStack(t)
	rec := requestJSON(t, e, http.MethodPost, "/api/rooms", map[string]any{
		"nickname": "Alice",
		"config": map[string]any{
			"targetCards": 10,
			"playMode":    "host_plays",
			"gameMode":    "original",
			"playlistUrl": "https://open.spotify.com/playlist/testlist",
		},
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Spotify session, got %d: %s", rec.Code, rec.Body.String())
	}
	var apiErr game.Error
	_ = json.Unmarshal(rec.Body.Bytes(), &apiErr)
	if apiErr.Code != "spotify_auth_required" {
		t.Fatalf("expected spotify_auth_required, got %q", apiErr.Code)
	}
}

func TestUnknownPremiumAllowsPlaybackAndCreate(t *testing.T) {
	e, _ := newTestStack(t)
	cookie := loginHostWithCode(t, e, "/host", "unknown-code")

	statusRec := requestJSONCookie(t, e, http.MethodGet, "/api/auth/spotify/status", nil, cookie)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("status: expected 200, got %d", statusRec.Code)
	}
	var status spotify.Status
	_ = json.Unmarshal(statusRec.Body.Bytes(), &status)
	if !status.Connected || status.Premium != nil || status.Product != "" {
		t.Fatalf("expected connected status with unknown premium, got %+v", status)
	}
	if !strings.Contains(statusRec.Body.String(), `"premium":null`) {
		t.Fatalf("expected explicit null premium in JSON, got %s", statusRec.Body.String())
	}

	tokenRec := requestJSONCookie(t, e, http.MethodGet, "/api/auth/spotify/playback-token", nil, cookie)
	if tokenRec.Code != http.StatusOK {
		t.Fatalf("playback-token with unknown premium: expected 200, got %d: %s", tokenRec.Code, tokenRec.Body.String())
	}

	createTestRoom(t, e, cookie)
}

func TestCreateJoinAndGetRoom(t *testing.T) {
	e, _ := newTestStack(t)
	hostCookie := loginHost(t, e)
	created := createTestRoom(t, e, hostCookie)

	joinRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/join", map[string]any{"nickname": "Bob"})
	if joinRec.Code != http.StatusOK {
		t.Fatalf("join: expected 200, got %d: %s", joinRec.Code, joinRec.Body.String())
	}
	var joined game.JoinRoomResult
	if err := json.Unmarshal(joinRec.Body.Bytes(), &joined); err != nil {
		t.Fatalf("decode join: %v", err)
	}

	dupRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/join", map[string]any{"nickname": "bob"})
	if dupRec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate nickname: expected 400, got %d", dupRec.Code)
	}

	getRec := requestJSON(t, e, http.MethodGet, "/api/rooms/"+created.Code+"?viewerId="+joined.PlayerID, nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get: expected 200, got %d: %s", getRec.Code, getRec.Body.String())
	}
	var snapshot game.RoomSnapshot
	if err := json.Unmarshal(getRec.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if snapshot.Phase != game.PhaseLobby {
		t.Fatalf("expected lobby phase, got %q", snapshot.Phase)
	}
	if snapshot.Config.DeckSize != 24 || snapshot.Config.PlaylistName != "Test Playlist" {
		t.Fatalf("expected real playlist snapshot, got %+v", snapshot.Config)
	}
	if len(snapshot.Players) != 2 {
		t.Fatalf("expected only host and joined player, got %d players", len(snapshot.Players))
	}
}

func TestInspectPlaylistAndTooSmall(t *testing.T) {
	e, _ := newTestStack(t)
	rec := requestJSON(t, e, http.MethodPost, "/api/spotify/playlists/inspect", map[string]any{
		"url": "https://open.spotify.com/playlist/testlist?si=abc",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("inspect: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var inspected game.PlaylistSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &inspected); err != nil {
		t.Fatalf("decode inspection: %v", err)
	}
	if inspected.Name != "Test Playlist" || inspected.PlayableCount != 24 || inspected.ImageURL == "" {
		t.Fatalf("unexpected inspection: %+v", inspected)
	}
	if strings.Contains(rec.Body.String(), "trackUri") || strings.Contains(rec.Body.String(), "spotify:track:") {
		t.Fatal("inspection response must not expose track URIs")
	}

	smallRec := requestJSON(t, e, http.MethodPost, "/api/spotify/playlists/inspect", map[string]any{
		"url": "https://open.spotify.com/playlist/small",
	})
	if smallRec.Code != http.StatusBadRequest {
		t.Fatalf("too small: expected 400, got %d: %s", smallRec.Code, smallRec.Body.String())
	}
	var apiErr game.Error
	_ = json.Unmarshal(smallRec.Body.Bytes(), &apiErr)
	if apiErr.Code != "playlist_too_small" {
		t.Fatalf("expected playlist_too_small, got %q", apiErr.Code)
	}
}

func TestDefaultPlaylists(t *testing.T) {
	e, _ := newTestStack(t)
	rec := requestJSON(t, e, http.MethodGet, "/api/playlists/defaults", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var playlists []game.DefaultPlaylist
	if err := json.Unmarshal(rec.Body.Bytes(), &playlists); err != nil {
		t.Fatalf("decode playlists: %v", err)
	}
	if len(playlists) != 1 || !playlists[0].IsDefault || !gameIsSpotifyPlaylistURL(playlists[0].URL) {
		t.Fatalf("expected one configured default playlist, got %+v", playlists)
	}
}

func gameIsSpotifyPlaylistURL(value string) bool {
	return strings.HasPrefix(value, "https://open.spotify.com/playlist/") && strings.Contains(value, "47hmp4Ww23PqrcqG70WclL")
}

func TestPlacementGoesStraightToRevealAndHidesHostPlayback(t *testing.T) {
	e, fake := newTestStack(t)
	hostCookie := loginHost(t, e)
	created := createTestRoom(t, e, hostCookie)
	joinRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/join", map[string]any{"nickname": "Bob"})
	var joined game.JoinRoomResult
	_ = json.Unmarshal(joinRec.Body.Bytes(), &joined)

	startRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/start", map[string]any{
		"playerId": created.PlayerID,
	}, hostCookie)
	if startRec.Code != http.StatusOK {
		t.Fatalf("start: expected 200, got %d: %s", startRec.Code, startRec.Body.String())
	}
	var dealing game.RoomSnapshot
	_ = json.Unmarshal(startRec.Body.Bytes(), &dealing)
	if dealing.Phase != game.PhaseStarting || len(dealing.Players[0].Timeline) != 1 || dealing.Players[0].Timeline[0].Title != "" {
		t.Fatalf("starting cards should show only year, got %+v", dealing.Players[0].Timeline)
	}

	for _, playerID := range []string{created.PlayerID, joined.PlayerID} {
		cookie := (*http.Cookie)(nil)
		if playerID == created.PlayerID {
			cookie = hostCookie
		}
		readyRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/ready", map[string]any{
			"playerId": playerID,
		}, cookie)
		if readyRec.Code != http.StatusOK {
			t.Fatalf("ready: expected 200, got %d: %s", readyRec.Code, readyRec.Body.String())
		}
	}

	// Guest snapshot must never include host playback or track URI.
	guestRec := requestJSON(t, e, http.MethodGet, "/api/rooms/"+created.Code+"?viewerId="+created.PlayerID, nil)
	var guestSnapshot game.RoomSnapshot
	_ = json.Unmarshal(guestRec.Body.Bytes(), &guestSnapshot)
	if guestSnapshot.Turn == nil || guestSnapshot.Turn.HostPlayback != nil {
		t.Fatalf("guest/spoofed viewer must not receive hostPlayback: %+v", guestSnapshot.Turn)
	}
	if strings.Contains(guestRec.Body.String(), "spotify:track:") || strings.Contains(guestRec.Body.String(), "trackUri") {
		t.Fatalf("guest snapshot leaked track URI: %s", guestRec.Body.String())
	}

	hostRec := requestJSONCookie(t, e, http.MethodGet, "/api/rooms/"+created.Code+"?viewerId="+created.PlayerID, nil, hostCookie)
	var hostSnapshot game.RoomSnapshot
	_ = json.Unmarshal(hostRec.Body.Bytes(), &hostSnapshot)
	if hostSnapshot.Turn == nil || hostSnapshot.Turn.HostPlayback == nil {
		t.Fatal("verified host should receive hostPlayback")
	}
	playback := hostSnapshot.Turn.HostPlayback
	if !strings.HasPrefix(playback.TrackURI, "spotify:track:") || playback.PositionMs != 0 || playback.DurationMs != 10000 {
		t.Fatalf("unexpected host playback: %+v", playback)
	}

	// Register device + play via backend proxy.
	devRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/device", map[string]any{
		"playerId": created.PlayerID,
		"deviceId": "device-1",
	}, hostCookie)
	if devRec.Code != http.StatusNoContent {
		t.Fatalf("device: expected 204, got %d: %s", devRec.Code, devRec.Body.String())
	}
	playInput := map[string]any{
		"playerId":    created.PlayerID,
		"turnId":      playback.TurnID,
		"listenIndex": playback.ListenIndex,
		"deviceId":    "device-1",
	}
	playRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/play", playInput, hostCookie)
	if playRec.Code != http.StatusOK {
		t.Fatalf("play: expected 200, got %d: %s", playRec.Code, playRec.Body.String())
	}
	fake.mu.Lock()
	if fake.playCalls != 1 || fake.lastPlayURI != playback.TrackURI {
		t.Fatalf("expected one proxied play for %s, got calls=%d uri=%q", playback.TrackURI, fake.playCalls, fake.lastPlayURI)
	}
	fake.mu.Unlock()
	// Spoofed guest request to playback endpoints fails.
	guestPlay := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/play", playInput)
	if guestPlay.Code != http.StatusUnauthorized {
		t.Fatalf("guest play: expected 401, got %d", guestPlay.Code)
	}

	startedRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback-started", map[string]any{
		"playerId":    created.PlayerID,
		"turnId":      playback.TurnID,
		"listenIndex": playback.ListenIndex,
	}, hostCookie)
	if startedRec.Code != http.StatusOK {
		t.Fatalf("playback-started: expected 200, got %d: %s", startedRec.Code, startedRec.Body.String())
	}
	var started game.RoomSnapshot
	_ = json.Unmarshal(startedRec.Body.Bytes(), &started)
	if started.Turn == nil || started.Turn.ListenStatus != game.ListenPlaying || started.Turn.TimerDeadline == nil {
		t.Fatalf("expected playing listen with timer starting, got %+v", started.Turn)
	}
	// Next listen blocked until the clip ends.
	nextRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/next-listen", map[string]any{
		"playerId": created.PlayerID,
	}, hostCookie)
	if nextRec.Code != http.StatusBadRequest {
		t.Fatalf("next-listen while playing: expected 400, got %d", nextRec.Code)
	}

	activeID := *hostSnapshot.ActivePlayerID
	moveRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/move-to-place", map[string]any{
		"playerId": activeID,
	})
	if moveRec.Code != http.StatusOK {
		t.Fatalf("move-to-place: expected 200, got %d: %s", moveRec.Code, moveRec.Body.String())
	}
	placeRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/placement", map[string]any{
		"playerId": activeID,
		"gapIndex": 0,
	})
	if placeRec.Code != http.StatusOK {
		t.Fatalf("placement: expected 200, got %d: %s", placeRec.Code, placeRec.Body.String())
	}
	var revealed game.RoomSnapshot
	_ = json.Unmarshal(placeRec.Body.Bytes(), &revealed)
	if revealed.Phase != game.PhaseReveal || revealed.Reveal == nil {
		t.Fatalf("expected reveal after placement, got %q", revealed.Phase)
	}
	if revealed.Reveal.Track.ArtworkURL == "" || revealed.Reveal.Track.Album == "" {
		t.Fatalf("expected reveal artwork/album, got %+v", revealed.Reveal.Track)
	}
	if strings.Contains(placeRec.Body.String(), "spotify:track:") || strings.Contains(placeRec.Body.String(), "trackUri") {
		t.Fatalf("reveal leaked track URI: %s", placeRec.Body.String())
	}
}

func TestPlaybackFailureVoidsTurnUnseen(t *testing.T) {
	e, _ := newTestStack(t)
	hostCookie := loginHost(t, e)
	created := createTestRoom(t, e, hostCookie)
	joinRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/join", map[string]any{"nickname": "Bob"})
	var joined game.JoinRoomResult
	_ = json.Unmarshal(joinRec.Body.Bytes(), &joined)
	_ = requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/start", map[string]any{"playerId": created.PlayerID}, hostCookie)
	_ = requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/ready", map[string]any{"playerId": created.PlayerID}, hostCookie)
	ready := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/ready", map[string]any{"playerId": joined.PlayerID}, nil)
	var snap game.RoomSnapshot
	_ = json.Unmarshal(ready.Body.Bytes(), &snap)
	hostRec := requestJSONCookie(t, e, http.MethodGet, "/api/rooms/"+created.Code+"?viewerId="+created.PlayerID, nil, hostCookie)
	var hostSnap game.RoomSnapshot
	_ = json.Unmarshal(hostRec.Body.Bytes(), &hostSnap)
	if hostSnap.Turn == nil || hostSnap.Turn.HostPlayback == nil {
		t.Fatal("expected host playback")
	}
	failRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback-failed", map[string]any{
		"playerId":    created.PlayerID,
		"turnId":      hostSnap.Turn.HostPlayback.TurnID,
		"listenIndex": hostSnap.Turn.HostPlayback.ListenIndex,
	}, hostCookie)
	if failRec.Code != http.StatusOK {
		t.Fatalf("playback-failed: expected 200, got %d: %s", failRec.Code, failRec.Body.String())
	}
	var failed game.RoomSnapshot
	_ = json.Unmarshal(failRec.Body.Bytes(), &failed)
	if failed.Phase != game.PhaseListen || failed.Reveal != nil || failed.Turn == nil {
		t.Fatalf("expected next unseen turn after failure, got %+v", failed)
	}
	if failed.Turn.HostPlayback == nil || failed.Turn.HostPlayback.TurnID == hostSnap.Turn.HostPlayback.TurnID {
		t.Fatal("expected a new turn after playback failure")
	}
	if len(failed.Players[0].Timeline) != 1 {
		t.Fatal("failed turn must not award or reveal a card")
	}
}

func TestUnknownRoomReturnsNotFound(t *testing.T) {
	e, _ := newTestStack(t)
	rec := requestJSON(t, e, http.MethodGet, "/api/rooms/ZZZZZ", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestInvalidPlaylist(t *testing.T) {
	e, _ := newTestStack(t)
	hostCookie := loginHost(t, e)
	rec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms", map[string]any{
		"nickname": "Alice",
		"config": map[string]any{
			"targetCards": 10,
			"playMode":    "host_plays",
			"gameMode":    "original",
			"playlistUrl": "https://example.com/nope",
		},
	}, hostCookie)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	var apiErr game.Error
	if err := json.Unmarshal(rec.Body.Bytes(), &apiErr); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if apiErr.Code != "invalid_playlist" {
		t.Fatalf("expected invalid_playlist, got %q", apiErr.Code)
	}
}

func TestAuthCallbackStateValidation(t *testing.T) {
	e, _ := newTestStack(t)

	// Missing state cookie.
	rec := requestJSON(t, e, http.MethodGet, "/api/auth/spotify/callback?code=abc&state=random", nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.Contains(loc, "spotifyError=state_mismatch") {
		t.Fatalf("expected state_mismatch redirect, got %s", loc)
	}
	if findCookie(rec.Result().Cookies(), spotify.SessionCookieName) != nil {
		t.Fatal("state mismatch must not create a session cookie")
	}

	// State cookie mismatch.
	loginReq := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/login?returnTo=https://evil.example/phish", nil)
	loginRec := httptest.NewRecorder()
	e.ServeHTTP(loginRec, loginReq)
	stateCookie := findCookie(loginRec.Result().Cookies(), spotify.StateCookieName)
	if stateCookie == nil {
		t.Fatal("login did not set state cookie")
	}
	location, _ := url.Parse(loginRec.Header().Get("Location"))
	state := location.Query().Get("state")

	mismatchReq := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/callback?code=abc&state="+url.QueryEscape(state), nil)
	mismatchReq.AddCookie(&http.Cookie{Name: spotify.StateCookieName, Value: "different-state"})
	mismatchRec := httptest.NewRecorder()
	e.ServeHTTP(mismatchRec, mismatchReq)
	if loc := mismatchRec.Header().Get("Location"); !strings.Contains(loc, "spotifyError=state_mismatch") {
		t.Fatalf("expected state_mismatch redirect, got %s", loc)
	}

	// Valid callback honors only whitelisted relative returnTo paths.
	callbackRec := httptest.NewRecorder()
	callbackReq := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/callback?code=test-code&state="+url.QueryEscape(state), nil)
	callbackReq.AddCookie(stateCookie)
	e.ServeHTTP(callbackRec, callbackReq)
	loc := callbackRec.Header().Get("Location")
	if !strings.HasPrefix(loc, "http://localhost:5173/host?") || strings.Contains(loc, "evil.example") {
		t.Fatalf("expected callback to redirect to /host, got %s", loc)
	}
	if strings.Contains(loc, "token") || strings.Contains(loc, "code=") {
		t.Fatalf("callback redirect leaked secrets: %s", loc)
	}

	// Replaying the same state is rejected after the pending entry is consumed.
	replayRec := httptest.NewRecorder()
	replayReq := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/callback?code=test-code&state="+url.QueryEscape(state), nil)
	replayReq.AddCookie(stateCookie)
	e.ServeHTTP(replayRec, replayReq)
	if loc := replayRec.Header().Get("Location"); !strings.Contains(loc, "spotifyError=") {
		t.Fatalf("expected replay error redirect, got %s", loc)
	}
	if findCookie(replayRec.Result().Cookies(), spotify.SessionCookieName) != nil {
		t.Fatal("replayed callback must not set a session cookie")
	}

	// Provider errors are passed through as error codes.
	errorRec := requestJSON(t, e, http.MethodGet, "/api/auth/spotify/callback?error=access_denied", nil)
	if loc := errorRec.Header().Get("Location"); !strings.Contains(loc, "spotifyError=access_denied") {
		t.Fatalf("expected access_denied redirect, got %s", loc)
	}
}

func TestSpotifyStatusTokensAndDisconnect(t *testing.T) {
	e, _ := newTestStack(t)

	statusRec := requestJSON(t, e, http.MethodGet, "/api/auth/spotify/status", nil)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("status: expected 200, got %d", statusRec.Code)
	}
	var status spotify.Status
	_ = json.Unmarshal(statusRec.Body.Bytes(), &status)
	if status.Connected {
		t.Fatal("expected disconnected status without cookie")
	}

	hostCookie := loginHost(t, e)
	statusRec = requestJSONCookie(t, e, http.MethodGet, "/api/auth/spotify/status", nil, hostCookie)
	statusRecBody := statusRec.Body.String()
	if strings.Contains(statusRecBody, "token") || strings.Contains(statusRecBody, "refresh") {
		t.Fatalf("status leaked tokens: %s", statusRecBody)
	}
	_ = json.Unmarshal(statusRec.Body.Bytes(), &status)
	if !status.Connected || status.Premium == nil || !*status.Premium || !status.ScopesOK || status.DisplayName != "Host User" {
		t.Fatalf("unexpected status: %+v", status)
	}

	tokenRec := requestJSON(t, e, http.MethodGet, "/api/auth/spotify/playback-token", nil)
	if tokenRec.Code != http.StatusUnauthorized {
		t.Fatalf("playback-token without cookie: expected 401, got %d", tokenRec.Code)
	}
	tokenRec = requestJSONCookie(t, e, http.MethodGet, "/api/auth/spotify/playback-token", nil, hostCookie)
	if tokenRec.Code != http.StatusOK {
		t.Fatalf("playback-token: expected 200, got %d: %s", tokenRec.Code, tokenRec.Body.String())
	}
	if strings.Contains(tokenRec.Body.String(), "refresh") {
		t.Fatalf("playback-token leaked refresh token: %s", tokenRec.Body.String())
	}
	var token spotify.PlaybackToken
	_ = json.Unmarshal(tokenRec.Body.Bytes(), &token)
	if token.AccessToken != "host-token" || token.ExpiresAt == 0 {
		t.Fatalf("unexpected playback token: %+v", token)
	}

	// Non-Premium sessions can connect but cannot request playback tokens or create rooms.
	freeCookie := loginHostWithCode(t, e, "/host", "free-code")
	freeStatusRec := requestJSONCookie(t, e, http.MethodGet, "/api/auth/spotify/status", nil, freeCookie)
	var freeStatus spotify.Status
	_ = json.Unmarshal(freeStatusRec.Body.Bytes(), &freeStatus)
	if !freeStatus.Connected || freeStatus.Premium == nil || *freeStatus.Premium {
		t.Fatalf("expected connected non-premium status, got %+v", freeStatus)
	}
	freeTokenRec := requestJSONCookie(t, e, http.MethodGet, "/api/auth/spotify/playback-token", nil, freeCookie)
	if freeTokenRec.Code != http.StatusForbidden {
		t.Fatalf("free playback-token: expected 403, got %d", freeTokenRec.Code)
	}
	var apiErr game.Error
	_ = json.Unmarshal(freeTokenRec.Body.Bytes(), &apiErr)
	if apiErr.Code != "spotify_not_premium" {
		t.Fatalf("expected spotify_not_premium, got %q", apiErr.Code)
	}

	// Disconnect invalidates the server session and clears the cookie.
	discRec := requestJSONCookie(t, e, http.MethodPost, "/api/auth/spotify/disconnect", map[string]any{}, hostCookie)
	if discRec.Code != http.StatusNoContent {
		t.Fatalf("disconnect: expected 204, got %d", discRec.Code)
	}
	cleared := findCookie(discRec.Result().Cookies(), spotify.SessionCookieName)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatal("disconnect did not clear session cookie")
	}
	afterRec := requestJSONCookie(t, e, http.MethodGet, "/api/auth/spotify/status", nil, hostCookie)
	var after spotify.Status
	_ = json.Unmarshal(afterRec.Body.Bytes(), &after)
	if after.Connected {
		t.Fatal("session should be invalid after disconnect")
	}
}

func TestPlaylistErrorMappingsAndRetryAfter(t *testing.T) {
	e, _ := newTestStack(t)
	cases := []struct {
		url      string
		status   int
		code     string
		retryHdr bool
	}{
		{"https://example.com/nope", http.StatusBadRequest, "invalid_playlist", false},
		{"https://open.spotify.com/playlist/missing", http.StatusNotFound, "playlist_not_found", false},
		{"https://open.spotify.com/playlist/private", http.StatusForbidden, "playlist_private", false},
		{"https://open.spotify.com/playlist/limited", http.StatusTooManyRequests, "spotify_rate_limited", true},
		{"https://open.spotify.com/playlist/broken", http.StatusBadGateway, "spotify_unavailable", false},
	}
	for _, tc := range cases {
		rec := requestJSON(t, e, http.MethodPost, "/api/spotify/playlists/inspect", map[string]any{"url": tc.url})
		if rec.Code != tc.status {
			t.Fatalf("%s: expected %d, got %d: %s", tc.url, tc.status, rec.Code, rec.Body.String())
		}
		var apiErr game.Error
		_ = json.Unmarshal(rec.Body.Bytes(), &apiErr)
		if apiErr.Code != tc.code {
			t.Fatalf("%s: expected code %q, got %q", tc.url, tc.code, apiErr.Code)
		}
		if tc.retryHdr {
			if rec.Header().Get("Retry-After") != "17" {
				t.Fatalf("%s: expected Retry-After 17, got %q", tc.url, rec.Header().Get("Retry-After"))
			}
		}
	}
}

func TestHostActionsRequireHostSessionAndDeviceValidation(t *testing.T) {
	e, fake := newTestStack(t)
	hostCookie := loginHost(t, e)
	created := createTestRoom(t, e, hostCookie)

	// Host mutation endpoints reject spoofed playerId without the session cookie.
	for _, action := range []string{"start", "advance-from-reveal", "next-turn", "play-again", "back-to-lobby", "next-listen"} {
		rec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/"+action, map[string]any{
			"playerId": created.PlayerID,
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without host cookie: expected 401, got %d: %s", action, rec.Code, rec.Body.String())
		}
		var apiErr game.Error
		_ = json.Unmarshal(rec.Body.Bytes(), &apiErr)
		if apiErr.Code != "spotify_auth_required" {
			t.Fatalf("%s without host cookie: expected spotify_auth_required, got %q", action, apiErr.Code)
		}
	}

	joinRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/join", map[string]any{"nickname": "Bob"})
	var joined game.JoinRoomResult
	_ = json.Unmarshal(joinRec.Body.Bytes(), &joined)
	_ = requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/start", map[string]any{"playerId": created.PlayerID}, hostCookie)
	_ = requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/ready", map[string]any{"playerId": created.PlayerID}, hostCookie)
	_ = requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/ready", map[string]any{"playerId": joined.PlayerID}, nil)
	hostRec := requestJSONCookie(t, e, http.MethodGet, "/api/rooms/"+created.Code+"?viewerId="+created.PlayerID, nil, hostCookie)
	var hostSnap game.RoomSnapshot
	_ = json.Unmarshal(hostRec.Body.Bytes(), &hostSnap)
	if hostSnap.Turn == nil || hostSnap.Turn.HostPlayback == nil {
		t.Fatal("expected host playback")
	}
	playback := hostSnap.Turn.HostPlayback

	// Registering a device for a non-host player is rejected even with the host cookie.
	guestDev := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/device", map[string]any{
		"playerId": joined.PlayerID,
		"deviceId": "guest-device",
	}, hostCookie)
	if guestDev.Code != http.StatusForbidden {
		t.Fatalf("guest device registration: expected 403, got %d: %s", guestDev.Code, guestDev.Body.String())
	}

	// Play requires a registered device.
	playInput := map[string]any{
		"playerId":    created.PlayerID,
		"turnId":      playback.TurnID,
		"listenIndex": playback.ListenIndex,
		"deviceId":    "device-1",
	}
	noDevice := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/play", playInput, hostCookie)
	if noDevice.Code != http.StatusBadGateway {
		t.Fatalf("play without device: expected 502, got %d: %s", noDevice.Code, noDevice.Body.String())
	}

	devRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/device", map[string]any{
		"playerId": created.PlayerID,
		"deviceId": "device-1",
	}, hostCookie)
	if devRec.Code != http.StatusNoContent {
		t.Fatalf("register device: expected 204, got %d: %s", devRec.Code, devRec.Body.String())
	}

	// Device mismatch on play and pause is rejected without calling Spotify.
	mismatchPlay := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/play", map[string]any{
		"playerId":    created.PlayerID,
		"turnId":      playback.TurnID,
		"listenIndex": playback.ListenIndex,
		"deviceId":    "device-2",
	}, hostCookie)
	if mismatchPlay.Code != http.StatusBadGateway {
		t.Fatalf("mismatched play device: expected 502, got %d", mismatchPlay.Code)
	}
	mismatchPause := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/pause", map[string]any{
		"playerId": created.PlayerID,
		"deviceId": "device-2",
	}, hostCookie)
	if mismatchPause.Code != http.StatusBadGateway {
		t.Fatalf("mismatched pause device: expected 502, got %d", mismatchPause.Code)
	}
	pauseRec := requestJSONCookie(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/playback/pause", map[string]any{
		"playerId": created.PlayerID,
	}, hostCookie)
	if pauseRec.Code != http.StatusNoContent {
		t.Fatalf("pause: expected 204, got %d: %s", pauseRec.Code, pauseRec.Body.String())
	}
	fake.mu.Lock()
	if fake.pauseCalls != 1 || fake.playCalls != 0 {
		t.Fatalf("expected 1 pause and 0 plays, got pause=%d play=%d", fake.pauseCalls, fake.playCalls)
	}
	fake.mu.Unlock()
}

func TestRateLimitsReturn429AndRetryAfter(t *testing.T) {
	e, _ := newTestStack(t)

	// Login is limited to 30 per minute per IP.
	var last *httptest.ResponseRecorder
	for i := 0; i < 31; i++ {
		last = requestJSON(t, e, http.MethodGet, "/api/auth/spotify/login?returnTo=/host", nil)
	}
	if last.Code != http.StatusTooManyRequests {
		t.Fatalf("login rate limit: expected 429 on 31st request, got %d", last.Code)
	}
	var apiErr game.Error
	_ = json.Unmarshal(last.Body.Bytes(), &apiErr)
	if apiErr.Code != "rate_limited" {
		t.Fatalf("expected rate_limited, got %q", apiErr.Code)
	}
	if last.Header().Get("Retry-After") == "" {
		t.Fatal("rate limit response missing Retry-After")
	}

	// Room creation is limited separately (30 per minute per IP).
	e2, _ := newTestStack(t)
	for i := 0; i < 31; i++ {
		last = requestJSON(t, e2, http.MethodPost, "/api/rooms", map[string]any{
			"nickname": "Alice",
			"config": map[string]any{
				"targetCards": 10, "playMode": "host_plays", "gameMode": "original",
				"playlistUrl": "https://open.spotify.com/playlist/testlist",
			},
		})
	}
	if last.Code != http.StatusTooManyRequests || last.Header().Get("Retry-After") == "" {
		t.Fatalf("room creation rate limit: expected 429 + Retry-After, got %d", last.Code)
	}
}

func TestCORSAndOriginGuard(t *testing.T) {
	e, _ := newTestStackWithConfig(t, true)

	// Preflight from the configured frontend origin allows credentials.
	preflight := httptest.NewRequest(http.MethodOptions, "/api/rooms", nil)
	preflight.Header.Set(echo.HeaderOrigin, "http://localhost:5173")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	preflight.Header.Set("Access-Control-Request-Headers", "content-type")
	preflightRec := httptest.NewRecorder()
	e.ServeHTTP(preflightRec, preflight)
	if preflightRec.Code >= 400 {
		t.Fatalf("preflight: expected success, got %d: %s", preflightRec.Code, preflightRec.Body.String())
	}
	if got := preflightRec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("preflight allow-origin = %q", got)
	}
	if preflightRec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight missing allow-credentials")
	}
	if !strings.Contains(strings.ToLower(preflightRec.Header().Get("Access-Control-Allow-Headers")), "content-type") {
		t.Fatalf("preflight missing content-type header: %q", preflightRec.Header().Get("Access-Control-Allow-Headers"))
	}

	// Allowed origin passes the origin guard and still reaches auth (401).
	req := httptest.NewRequest(http.MethodPost, "/api/rooms", strings.NewReader(`{"nickname":"Alice"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set(echo.HeaderOrigin, "http://localhost:5173")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("allowed origin: expected 401 from handler, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("POST allow-origin = %q", got)
	}

	// Loopback alias is accepted for local development.
	aliasReq := httptest.NewRequest(http.MethodPost, "/api/rooms", strings.NewReader(`{"nickname":"Alice"}`))
	aliasReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	aliasReq.Header.Set(echo.HeaderOrigin, "http://127.0.0.1:5173")
	aliasRec := httptest.NewRecorder()
	e.ServeHTTP(aliasRec, aliasReq)
	if aliasRec.Code != http.StatusUnauthorized {
		t.Fatalf("loopback alias: expected 401 from handler, got %d: %s", aliasRec.Code, aliasRec.Body.String())
	}

	// Mutating requests from a foreign origin are rejected with 403.
	evilReq := httptest.NewRequest(http.MethodPost, "/api/rooms", strings.NewReader(`{"nickname":"Alice"}`))
	evilReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	evilReq.Header.Set(echo.HeaderOrigin, "https://evil.example")
	evilRec := httptest.NewRecorder()
	e.ServeHTTP(evilRec, evilReq)
	if evilRec.Code != http.StatusForbidden {
		t.Fatalf("evil origin: expected 403, got %d: %s", evilRec.Code, evilRec.Body.String())
	}
	var apiErr game.Error
	_ = json.Unmarshal(evilRec.Body.Bytes(), &apiErr)
	if apiErr.Code != "forbidden_origin" {
		t.Fatalf("expected forbidden_origin, got %q", apiErr.Code)
	}
	if evilRec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("foreign origin must not receive CORS allow-origin")
	}

	// GET from foreign origin is not blocked by the CSRF guard (and gets no CORS headers).
	getReq := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	getReq.Header.Set(echo.HeaderOrigin, "https://evil.example")
	getRec := httptest.NewRecorder()
	e.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("evil GET: expected 200, got %d", getRec.Code)
	}
	if getRec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("foreign origin must not receive CORS allow-origin on GET")
	}
}

func TestSecureCookiesUseSameSiteNone(t *testing.T) {
	e, _ := newTestStackWithConfig(t, true)

	loginReq := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/login?returnTo=/host", nil)
	loginRec := httptest.NewRecorder()
	e.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusFound {
		t.Fatalf("login: expected 302, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	stateCookie := findCookie(loginRec.Result().Cookies(), spotify.StateCookieName)
	if stateCookie == nil {
		t.Fatal("login did not set state cookie")
	}
	if stateCookie.SameSite != http.SameSiteNoneMode || !stateCookie.Secure || !stateCookie.HttpOnly {
		t.Fatalf("state cookie flags: SameSite=%v Secure=%v HttpOnly=%v", stateCookie.SameSite, stateCookie.Secure, stateCookie.HttpOnly)
	}
	location, err := url.Parse(loginRec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse authorize redirect: %v", err)
	}
	state := location.Query().Get("state")

	callbackReq := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/callback?code=test-code&state="+url.QueryEscape(state), nil)
	callbackReq.AddCookie(stateCookie)
	callbackRec := httptest.NewRecorder()
	e.ServeHTTP(callbackRec, callbackReq)
	if callbackRec.Code != http.StatusFound {
		t.Fatalf("callback: expected 302, got %d: %s", callbackRec.Code, callbackRec.Body.String())
	}
	if strings.Contains(callbackRec.Header().Get("Location"), "spotifyError") {
		t.Fatalf("callback failed: %s", callbackRec.Header().Get("Location"))
	}
	sessionCookie := findCookie(callbackRec.Result().Cookies(), spotify.SessionCookieName)
	if sessionCookie == nil {
		t.Fatal("callback did not set session cookie")
	}
	if sessionCookie.SameSite != http.SameSiteNoneMode || !sessionCookie.Secure || !sessionCookie.HttpOnly {
		t.Fatalf("session cookie flags: SameSite=%v Secure=%v HttpOnly=%v", sessionCookie.SameSite, sessionCookie.Secure, sessionCookie.HttpOnly)
	}

	// Disconnect/clear cookies keep the SameSite=None; Secure attributes.
	discRec := requestJSONCookie(t, e, http.MethodPost, "/api/auth/spotify/disconnect", map[string]any{}, sessionCookie)
	cleared := findCookie(discRec.Result().Cookies(), spotify.SessionCookieName)
	if cleared == nil || cleared.SameSite != http.SameSiteNoneMode || !cleared.Secure {
		t.Fatalf("cleared session cookie flags: %+v", cleared)
	}
}
