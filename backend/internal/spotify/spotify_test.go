package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"drop-the-needle/backend/internal/game"
)

func newServiceForURL(t *testing.T, serverURL string) *Service {
	t.Helper()
	return NewService(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		RedirectURI:  "http://localhost:5173/api/auth/spotify/callback",
		WebOrigin:    "http://localhost:5173",
		AccountsBase: serverURL,
		APIBase:      serverURL + "/v1",
	})
}

func assertGameCode(t *testing.T, err error, want string) *game.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %q, got nil", want)
	}
	var gameErr *game.Error
	if !errors.As(err, &gameErr) {
		t.Fatalf("expected *game.Error %q, got %T: %v", want, err, err)
	}
	if gameErr.Code != want {
		t.Fatalf("expected code %q, got %q (%s)", want, gameErr.Code, gameErr.Message)
	}
	return gameErr
}

func TestPKCEChallengeRFCVector(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	const want = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got := pkceChallenge(verifier); got != want {
		t.Fatalf("pkceChallenge() = %q, want %q", got, want)
	}
	verifier2 := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	if got := pkceChallenge(verifier2); got != want {
		t.Fatalf("pkceChallenge() = %q, want %q", got, want)
	}
}

func TestSafeReturnTo(t *testing.T) {
	cases := map[string]string{
		"":                    "/host",
		"/host":               "/host",
		"/room/ABC?x=1":       "/room/ABC?x=1",
		"//evil.example":      "/host",
		"https://evil.test":   "/host",
		"/host\r\nSet-Cookie": "/host",
		"host":                "/host",
	}
	for input, want := range cases {
		if got := safeReturnTo(input); got != want {
			t.Errorf("safeReturnTo(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLoginURLBuildsPKCEAuthorizeURL(t *testing.T) {
	svc := NewService(Config{
		ClientID:     "client-id",
		RedirectURI:  "http://localhost:5173/api/auth/spotify/callback",
		AccountsBase: "https://accounts.example",
		APIBase:      "https://api.example/v1",
	})
	authURL, state := svc.LoginURL("/room/ABCDE")
	if state == "" {
		t.Fatal("expected non-empty state")
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth URL: %v", err)
	}
	if parsed.Scheme+"://"+parsed.Host+parsed.Path != "https://accounts.example/authorize" {
		t.Fatalf("unexpected authorize endpoint %s", authURL)
	}
	q := parsed.Query()
	if q.Get("client_id") != "client-id" || q.Get("response_type") != "code" {
		t.Fatalf("unexpected client/response params: %v", q)
	}
	if q.Get("redirect_uri") != "http://localhost:5173/api/auth/spotify/callback" {
		t.Fatalf("unexpected redirect_uri %q", q.Get("redirect_uri"))
	}
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") != state {
		t.Fatalf("missing PKCE/state params: %v", q)
	}
	for _, scope := range requiredScopes {
		if !strings.Contains(" "+q.Get("scope")+" ", " "+scope+" ") {
			t.Fatalf("missing scope %q in %q", scope, q.Get("scope"))
		}
	}
	svc.mu.Lock()
	pending, ok := svc.pending[state]
	svc.mu.Unlock()
	if !ok || pending.returnTo != "/room/ABCDE" {
		t.Fatalf("expected pending auth for state, got %+v ok=%v", pending, ok)
	}
	if pkceChallenge(pending.verifier) != q.Get("code_challenge") {
		t.Fatal("code_challenge does not match stored verifier")
	}

	// Unsafe returnTo is clamped.
	_, state2 := svc.LoginURL("//evil.example")
	svc.mu.Lock()
	pending2 := svc.pending[state2]
	svc.mu.Unlock()
	if pending2.returnTo != "/host" {
		t.Fatalf("expected unsafe returnTo to fall back to /host, got %q", pending2.returnTo)
	}
}

func TestLoginURLPrunesExpiredPending(t *testing.T) {
	svc := NewService(Config{ClientID: "client-id", AccountsBase: "https://accounts.example"})
	svc.mu.Lock()
	svc.pending["expired"] = pendingAuth{verifier: "v", returnTo: "/host", expiresAt: time.Now().Add(-time.Minute)}
	svc.mu.Unlock()
	svc.LoginURL("/host")
	svc.mu.Lock()
	_, stillThere := svc.pending["expired"]
	svc.mu.Unlock()
	if stillThere {
		t.Fatal("expected expired pending auth entry to be pruned")
	}
}

func TestParsePlaylistID(t *testing.T) {
	valid := map[string]string{
		"https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL?si=abc123": "47hmp4Ww23PqrcqG70WclL",
		"https://open.spotify.com/intl-es/playlist/47hmp4Ww23PqrcqG70WclL":   "47hmp4Ww23PqrcqG70WclL",
		"https://open.spotify.com/playlist/abc123/":                          "abc123",
		"https://play.spotify.com/playlist/AbC123xyz":                        "AbC123xyz",
		"spotify:playlist:47hmp4Ww23PqrcqG70WclL":                            "47hmp4Ww23PqrcqG70WclL",
		"  https://open.spotify.com/playlist/abc123?si=foo  ":                "abc123",
	}
	for input, want := range valid {
		got, err := ParsePlaylistID(input)
		if err != nil {
			t.Fatalf("ParsePlaylistID(%q) error: %v", input, err)
		}
		if got != want {
			t.Fatalf("ParsePlaylistID(%q) = %q, want %q", input, got, want)
		}
	}

	invalid := []string{
		"",
		"not a url",
		"https://example.com/playlist/abc123",
		"https://open.spotify.com/album/abc123",
		"https://open.spotify.com/playlist/",
		"https://open.spotify.com/playlist/bad-id!",
		"spotify:playlist:",
		"spotify:album:abc123",
		"ftp://open.spotify.com/playlist/abc123",
	}
	for _, input := range invalid {
		if _, err := ParsePlaylistID(input); err == nil {
			t.Fatalf("ParsePlaylistID(%q) expected error", input)
		} else {
			assertGameCode(t, err, "invalid_playlist")
		}
	}
}

func TestParseReleaseYear(t *testing.T) {
	cases := map[string]int{
		"1979":       1979,
		"1979-05":    1979,
		"1979-05-12": 1979,
		"":           0,
		"abc":        0,
		"999":        0,
		"0000":       0,
		"9999":       0,
	}
	for input, want := range cases {
		if got := parseReleaseYear(input); got != want {
			t.Errorf("parseReleaseYear(%q) = %d, want %d", input, got, want)
		}
	}
}

func rawTrack(id, name string) *spotifyTrack {
	return &spotifyTrack{
		Type:       "track",
		ID:         id,
		URI:        "spotify:track:" + id,
		Name:       name,
		DurationMs: 200_000,
		Artists: []struct {
			Name string `json:"name"`
		}{{Name: "Artist"}},
		Album: struct {
			Name        string         `json:"name"`
			AlbumType   string         `json:"album_type"`
			ReleaseDate string         `json:"release_date"`
			Images      []spotifyImage `json:"images"`
		}{
			Name:        "Album",
			AlbumType:   "album",
			ReleaseDate: "1999-01-01",
			Images:      []spotifyImage{{URL: "https://img/small.jpg", Width: 64, Height: 64}},
		},
	}
}

func TestMapTrackFiltersAndMapping(t *testing.T) {
	valid := rawTrack("t1", "  Song One  ")
	valid.Artists = append(valid.Artists,
		struct {
			Name string `json:"name"`
		}{Name: "  "},
		struct {
			Name string `json:"name"`
		}{Name: " Second "},
	)
	valid.Album.Name = "  Album Name "
	valid.Album.Images = []spotifyImage{
		{URL: "https://img/small.jpg", Width: 64, Height: 64},
		{URL: "https://img/large.jpg", Width: 640, Height: 640},
		{URL: "https://img/medium.jpg", Width: 300, Height: 300},
	}
	mapped, ok := mapTrack(valid)
	if !ok {
		t.Fatal("expected valid track to map")
	}
	if mapped.ID != "t1" || mapped.URI != "spotify:track:t1" || mapped.Title != "Song One" ||
		mapped.Artist != "Artist, Second" || mapped.Album != "Album Name" ||
		mapped.Year != 1999 || mapped.DurationMs != 200_000 ||
		mapped.ArtworkURL != "https://img/large.jpg" {
		t.Fatalf("unexpected mapped track: %+v", mapped)
	}

	cases := []struct {
		name   string
		mutate func(*spotifyTrack)
	}{
		{"nil", nil},
		{"local", func(tr *spotifyTrack) { tr.IsLocal = true }},
		{"episode", func(tr *spotifyTrack) { tr.Type = "episode"; tr.URI = "spotify:episode:e1" }},
		{"empty type", func(tr *spotifyTrack) { tr.Type = "" }},
		{"missing id", func(tr *spotifyTrack) { tr.ID = "" }},
		{"wrong uri", func(tr *spotifyTrack) { tr.URI = "spotify:local:track" }},
		{"empty title", func(tr *spotifyTrack) { tr.Name = "   " }},
		{"no artists", func(tr *spotifyTrack) { tr.Artists = nil }},
		{"blank artists", func(tr *spotifyTrack) {
			tr.Artists = []struct {
				Name string `json:"name"`
			}{{Name: " "}}
		}},
		{"too short", func(tr *spotifyTrack) { tr.DurationMs = 9_999 }},
		{"compilation", func(tr *spotifyTrack) { tr.Album.AlbumType = "compilation" }},
		{"bad date", func(tr *spotifyTrack) { tr.Album.ReleaseDate = "unknown" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.mutate == nil {
				if _, ok := mapTrack(nil); ok {
					t.Fatal("nil track should be filtered")
				}
				return
			}
			track := rawTrack("t2", "Song")
			tc.mutate(track)
			if got, ok := mapTrack(track); ok {
				t.Fatalf("expected filtered track, got %+v", got)
			}
		})
	}
}

func playlistItemJSON(track *spotifyTrack) string {
	if track == nil {
		return `{"item":null}`
	}
	data, _ := json.Marshal(map[string]any{"item": track})
	return string(data)
}

func TestFetchPlaylistPaginationFilteringAndCaching(t *testing.T) {
	var tokenCalls int32
	var apiCalls int32
	var mu sync.Mutex
	offsets := []int{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token":
			atomic.AddInt32(&tokenCalls, 1)
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "client_credentials" {
				t.Errorf("unexpected grant type %q", r.Form.Get("grant_type"))
			}
			if user, pass, ok := r.BasicAuth(); !ok || user != "client-id" || pass != "client-secret" {
				t.Errorf("expected basic auth client credentials, got ok=%v user=%q", ok, user)
			}
			if _, exists := r.Form["client_id"]; exists {
				t.Error("client_id should not be duplicated in form when using basic auth")
			}
			_, _ = w.Write([]byte(`{"access_token":"app-token","expires_in":3600,"token_type":"Bearer"}`))
		case "/v1/playlists/pl1":
			atomic.AddInt32(&apiCalls, 1)
			if r.Header.Get("Authorization") != "Bearer app-token" {
				t.Errorf("unexpected auth header %q", r.Header.Get("Authorization"))
			}
			_, _ = w.Write([]byte(`{
				"id":"pl1","name":" My Playlist ","description":" Desc ",
				"images":[{"url":"https://img/300.jpg","width":300,"height":300},{"url":"https://img/640.jpg","width":640,"height":640}],
				"tracks":{"total":102}
			}`))
		case "/v1/playlists/pl1/items":
			atomic.AddInt32(&apiCalls, 1)
			if r.Header.Get("Authorization") != "Bearer app-token" {
				t.Errorf("unexpected auth header %q", r.Header.Get("Authorization"))
			}
			if r.URL.Query().Get("limit") != "100" {
				t.Errorf("unexpected limit %q", r.URL.Query().Get("limit"))
			}
			var offset int
			_, _ = fmt.Sscanf(r.URL.Query().Get("offset"), "%d", &offset)
			mu.Lock()
			offsets = append(offsets, offset)
			mu.Unlock()
			items := make([]string, 0, 100)
			if offset == 0 {
				for i := 0; i < 100; i++ {
					switch i {
					case 0:
						items = append(items, playlistItemJSON(nil))
					case 1:
						ep := rawTrack("ep", "Episode")
						ep.Type = "episode"
						items = append(items, playlistItemJSON(ep))
					case 2:
						local := rawTrack("loc", "Local")
						local.IsLocal = true
						items = append(items, playlistItemJSON(local))
					case 3:
						short := rawTrack("short", "Short")
						short.DurationMs = 9_000
						items = append(items, playlistItemJSON(short))
					case 4:
						comp := rawTrack("comp", "Comp")
						comp.Album.AlbumType = "compilation"
						items = append(items, playlistItemJSON(comp))
					case 5:
						noArtist := rawTrack("na", "No Artist")
						noArtist.Artists = nil
						items = append(items, playlistItemJSON(noArtist))
					case 6:
						badYear := rawTrack("by", "Bad Year")
						badYear.Album.ReleaseDate = ""
						items = append(items, playlistItemJSON(badYear))
					case 7:
						noURI := rawTrack("nu", "No URI")
						noURI.URI = ""
						items = append(items, playlistItemJSON(noURI))
					default:
						items = append(items, playlistItemJSON(rawTrack(fmt.Sprintf("trk%03d", i), fmt.Sprintf("Song %d", i))))
					}
				}
			} else {
				items = append(items, playlistItemJSON(rawTrack("last1", "Last 1")), playlistItemJSON(rawTrack("last2", "Last 2")))
			}
			_, _ = fmt.Fprintf(w, `{"items":[%s],"total":102,"next":"https://evil.example/should-not-fetch"}`, strings.Join(items, ","))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := newServiceForURL(t, server.URL)
	playlist, err := svc.FetchPlaylist(context.Background(), "https://open.spotify.com/playlist/pl1?si=ignored")
	if err != nil {
		t.Fatalf("FetchPlaylist error: %v", err)
	}
	if playlist.ID != "pl1" || playlist.Name != "My Playlist" || playlist.Description != "Desc" {
		t.Fatalf("unexpected metadata: %+v", playlist)
	}
	if playlist.ImageURL != "https://img/640.jpg" || playlist.TotalTracks != 102 {
		t.Fatalf("unexpected image/total: %+v", playlist)
	}
	if playlist.URL != "https://open.spotify.com/playlist/pl1" {
		t.Fatalf("unexpected canonical URL %q", playlist.URL)
	}
	// 100 first-page entries minus 8 filtered + 2 second-page valid.
	if playlist.PlayableCount != 94 || len(playlist.Tracks) != 94 {
		t.Fatalf("expected 94 playable tracks, got count=%d len=%d", playlist.PlayableCount, len(playlist.Tracks))
	}
	if playlist.Tracks[0].ID != "trk008" || playlist.Tracks[93].ID != "last2" {
		t.Fatalf("unexpected track ordering/first-last: %q ... %q", playlist.Tracks[0].ID, playlist.Tracks[93].ID)
	}
	mu.Lock()
	gotOffsets := append([]int(nil), offsets...)
	mu.Unlock()
	if len(gotOffsets) != 2 || gotOffsets[0] != 0 || gotOffsets[1] != 100 {
		t.Fatalf("expected offset pagination [0 100], got %v", gotOffsets)
	}
	if atomic.LoadInt32(&tokenCalls) != 1 {
		t.Fatalf("expected one client credentials request, got %d", tokenCalls)
	}
	if atomic.LoadInt32(&apiCalls) != 3 {
		t.Fatalf("expected 3 API calls, got %d", apiCalls)
	}

	// Client credentials token is cached across playlist fetches.
	_, _ = svc.FetchPlaylist(context.Background(), "https://open.spotify.com/playlist/pl1")
	if atomic.LoadInt32(&tokenCalls) != 1 {
		t.Fatalf("expected app token to be cached, token calls=%d", tokenCalls)
	}
}

func TestFetchPlaylistBoundsPagination(t *testing.T) {
	var itemCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token":
			_, _ = w.Write([]byte(`{"access_token":"app-token","expires_in":3600}`))
		case "/v1/playlists/big":
			_, _ = w.Write([]byte(`{"id":"big","name":"Big","tracks":{"total":2000}}`))
		case "/v1/playlists/big/items":
			call := atomic.AddInt32(&itemCalls, 1)
			items := make([]string, 0, 100)
			for i := 0; i < 100; i++ {
				items = append(items, playlistItemJSON(rawTrack(fmt.Sprintf("p%d-%d", call, i), "Song")))
			}
			_, _ = fmt.Fprintf(w, `{"items":[%s],"total":2000}`, strings.Join(items, ","))
		}
	}))
	defer server.Close()
	svc := newServiceForURL(t, server.URL)
	playlist, err := svc.FetchPlaylist(context.Background(), "spotify:playlist:big")
	if err != nil {
		t.Fatalf("FetchPlaylist error: %v", err)
	}
	if itemCalls != 15 {
		t.Fatalf("expected pagination to be bounded to 15 pages, got %d", itemCalls)
	}
	if len(playlist.Tracks) != 1500 {
		t.Fatalf("expected 1500 tracks from 15 pages, got %d", len(playlist.Tracks))
	}
}

func TestAPI401RetryRefreshesAppToken(t *testing.T) {
	var tokenCalls int32
	var apiCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token":
			call := atomic.AddInt32(&tokenCalls, 1)
			_, _ = fmt.Fprintf(w, `{"access_token":"app-token-%d","expires_in":3600}`, call)
		case "/v1/playlists/retry":
			atomic.AddInt32(&apiCalls, 1)
			auth := r.Header.Get("Authorization")
			if auth == "Bearer app-token-1" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if auth != "Bearer app-token-2" {
				t.Errorf("expected retried app token, got %q", auth)
			}
			_, _ = w.Write([]byte(`{"id":"retry","name":"Retry","tracks":{"total":0}}`))
		case "/v1/playlists/retry/items":
			if r.Header.Get("Authorization") != "Bearer app-token-2" {
				t.Errorf("items call did not use refreshed token: %q", r.Header.Get("Authorization"))
			}
			_, _ = w.Write([]byte(`{"items":[],"total":0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	svc := newServiceForURL(t, server.URL)
	playlist, err := svc.FetchPlaylist(context.Background(), "https://open.spotify.com/playlist/retry")
	if err != nil {
		t.Fatalf("FetchPlaylist error: %v", err)
	}
	if playlist.Name != "Retry" {
		t.Fatalf("unexpected playlist: %+v", playlist)
	}
	if atomic.LoadInt32(&tokenCalls) != 2 || atomic.LoadInt32(&apiCalls) != 2 {
		t.Fatalf("expected token refresh and retry, tokenCalls=%d apiCalls=%d", tokenCalls, apiCalls)
	}
}

func TestMapSpotifyErrorAndRetryAfter(t *testing.T) {
	err := mapSpotifyError(http.StatusNotFound, "")
	assertGameCode(t, err, "playlist_not_found")
	err = mapSpotifyError(http.StatusForbidden, "")
	assertGameCode(t, err, "playlist_private")
	err = mapSpotifyError(http.StatusUnauthorized, "")
	assertGameCode(t, err, "spotify_auth_required")
	err = mapSpotifyError(http.StatusInternalServerError, "")
	assertGameCode(t, err, "spotify_unavailable")

	rateErr := mapSpotifyError(http.StatusTooManyRequests, "7")
	var gameErr *game.Error
	if !errors.As(rateErr, &gameErr) || gameErr.Code != "spotify_rate_limited" || gameErr.RetryAfter != 7 {
		t.Fatalf("unexpected rate limit error: %+v", rateErr)
	}
	if !strings.Contains(gameErr.Message, "7") {
		t.Fatalf("expected retry seconds in message: %q", gameErr.Message)
	}

	if got := parseRetryAfter("not-a-number"); got != 0 {
		t.Fatalf("expected 0 for invalid Retry-After, got %d", got)
	}
	if got := parseRetryAfter("-5"); got != 0 {
		t.Fatalf("expected 0 for negative Retry-After, got %d", got)
	}
	future := time.Now().Add(30 * time.Second).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(future); got < 25 || got > 35 {
		t.Fatalf("expected ~30s for HTTP-date Retry-After, got %d", got)
	}
}

func TestFetchPlaylist429PropagatesRetryAfter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token":
			_, _ = w.Write([]byte(`{"access_token":"app-token","expires_in":3600}`))
		default:
			w.Header().Set("Retry-After", "12")
			http.Error(w, "slow down", http.StatusTooManyRequests)
		}
	}))
	defer server.Close()
	svc := newServiceForURL(t, server.URL)
	_, err := svc.FetchPlaylist(context.Background(), "https://open.spotify.com/playlist/limited")
	gameErr := assertGameCode(t, err, "spotify_rate_limited")
	if gameErr.RetryAfter != 12 {
		t.Fatalf("expected RetryAfter 12, got %d", gameErr.RetryAfter)
	}
}

func TestFetchPlaylistNetworkFailureMapsUnavailable(t *testing.T) {
	svc := NewService(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AccountsBase: "http://127.0.0.1:1",
		APIBase:      "http://127.0.0.1:1/v1",
	})
	svc.httpClient = &http.Client{Timeout: 200 * time.Millisecond}
	_, err := svc.FetchPlaylist(context.Background(), "https://open.spotify.com/playlist/abc123")
	assertGameCode(t, err, "spotify_unavailable")
}

func makePlaylistServer(t *testing.T, count int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/token":
			_, _ = w.Write([]byte(`{"access_token":"app-token","expires_in":3600}`))
		case r.URL.Path == "/v1/playlists/small":
			_, _ = fmt.Fprintf(w, `{"id":"small","name":"Small","tracks":{"total":%d}}`, count)
		case r.URL.Path == "/v1/playlists/small/items":
			items := make([]string, 0, count)
			for i := 0; i < count; i++ {
				items = append(items, playlistItemJSON(rawTrack(fmt.Sprintf("t%02d", i), "Song")))
			}
			_, _ = fmt.Fprintf(w, `{"items":[%s],"total":%d}`, strings.Join(items, ","), count)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestInspectPlaylistTooSmallAndHidesTracks(t *testing.T) {
	small := makePlaylistServer(t, 3)
	svc := newServiceForURL(t, small.URL)
	_, err := svc.InspectPlaylist(context.Background(), "https://open.spotify.com/playlist/small")
	gameErr := assertGameCode(t, err, "playlist_too_small")
	if !strings.Contains(gameErr.Message, "3") {
		t.Fatalf("expected playable count in error message, got %q", gameErr.Message)
	}

	enough := makePlaylistServer(t, 20)
	svc2 := newServiceForURL(t, enough.URL)
	playlist, err := svc2.InspectPlaylist(context.Background(), "https://open.spotify.com/playlist/small")
	if err != nil {
		t.Fatalf("InspectPlaylist error: %v", err)
	}
	if playlist.PlayableCount != 20 || playlist.Tracks != nil {
		t.Fatalf("expected inspection without tracks, got %+v", playlist)
	}
	raw, _ := json.Marshal(playlist)
	if strings.Contains(string(raw), "spotify:track:") || strings.Contains(string(raw), `"tracks"`) {
		t.Fatalf("inspection leaked tracks: %s", raw)
	}
}

func TestOAuthCallbackSessionAndReplayProtection(t *testing.T) {
	var mu sync.Mutex
	var authForm url.Values
	var basicUser, basicPass string
	var tokenStatus = http.StatusOK
	profileProduct := "premium"
	var profileID = "host-user"
	var profileName = "Host User"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token":
			_ = r.ParseForm()
			mu.Lock()
			authForm = r.Form
			basicUser, basicPass, _ = r.BasicAuth()
			status := tokenStatus
			mu.Unlock()
			if status != http.StatusOK {
				http.Error(w, `{"error":"invalid_grant"}`, status)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"access_token":"host-token","refresh_token":"refresh-token","expires_in":3600,
				"token_type":"Bearer","scope":"streaming user-read-private user-read-playback-state user-modify-playback-state"
			}`))
		case "/v1/me":
			if r.Header.Get("Authorization") != "Bearer host-token" {
				http.Error(w, "bad token", http.StatusUnauthorized)
				return
			}
			mu.Lock()
			id, name, product := profileID, profileName, profileProduct
			mu.Unlock()
			if product == "" {
				_, _ = fmt.Fprintf(w, `{"id":%q,"display_name":%q}`, id, name)
				return
			}
			_, _ = fmt.Fprintf(w, `{"id":%q,"display_name":%q,"product":%q}`, id, name, product)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	svc := newServiceForURL(t, server.URL)

	_, state := svc.LoginURL("/room/ABC?x=1")
	svc.mu.Lock()
	pending := svc.pending[state]
	svc.mu.Unlock()

	session, returnTo, err := svc.Callback(context.Background(), "auth-code", state)
	if err != nil {
		t.Fatalf("Callback error: %v", err)
	}
	if returnTo != "/room/ABC?x=1" {
		t.Fatalf("unexpected returnTo %q", returnTo)
	}
	if session.ID == "" || session.Profile.ID != "host-user" || session.Profile.DisplayName != "Host User" ||
		session.Profile.Product != "premium" || session.AccessToken != "host-token" ||
		session.RefreshToken != "refresh-token" || !session.ExpiresAt.After(time.Now().Add(30*time.Minute)) {
		t.Fatalf("unexpected session: %+v", session)
	}
	if len(session.Scopes) != 4 {
		t.Fatalf("expected 4 scopes, got %v", session.Scopes)
	}

	mu.Lock()
	form := authForm
	user, pass := basicUser, basicPass
	mu.Unlock()
	if form.Get("grant_type") != "authorization_code" || form.Get("code") != "auth-code" ||
		form.Get("redirect_uri") != "http://localhost:5173/api/auth/spotify/callback" {
		t.Fatalf("unexpected token form: %v", form)
	}
	if form.Get("code_verifier") != pending.verifier || form.Get("code_verifier") == "" {
		t.Fatalf("expected stored PKCE verifier in token request, got %q", form.Get("code_verifier"))
	}
	if form.Get("client_id") != "" {
		t.Fatalf("client_id should not be sent in form with basic auth, got %q", form.Get("client_id"))
	}
	if user != "client-id" || pass != "client-secret" {
		t.Fatalf("unexpected basic auth %q/%q", user, pass)
	}

	status := svc.Status(session.ID)
	if !status.Connected || status.Premium == nil || !*status.Premium || !status.ScopesOK || status.DisplayName != "Host User" {
		t.Fatalf("unexpected status: %+v", status)
	}
	statusJSON, _ := json.Marshal(status)
	if strings.Contains(string(statusJSON), "host-token") || strings.Contains(string(statusJSON), "refresh-token") {
		t.Fatalf("status leaked tokens: %s", statusJSON)
	}

	// Single-use state: replay must fail.
	if _, _, err := svc.Callback(context.Background(), "auth-code", state); err == nil {
		t.Fatal("expected replayed state to fail")
	} else {
		assertGameCode(t, err, "spotify_auth_required")
	}

	// Missing code/state rejected.
	if _, _, err := svc.Callback(context.Background(), "", state); err == nil {
		t.Fatal("expected missing code/state to fail")
	}

	// Expired pending state rejected.
	_, expiredState := svc.LoginURL("/host")
	svc.mu.Lock()
	p := svc.pending[expiredState]
	p.expiresAt = time.Now().Add(-time.Second)
	svc.pending[expiredState] = p
	svc.mu.Unlock()
	if _, _, err := svc.Callback(context.Background(), "auth-code", expiredState); err == nil {
		t.Fatal("expected expired state to fail")
	} else {
		assertGameCode(t, err, "spotify_auth_required")
	}

	// Non-premium accounts can connect so the UI can explain the requirement.
	mu.Lock()
	profileID = "free-user"
	profileName = "Free User"
	profileProduct = "free"
	mu.Unlock()
	_, state2 := svc.LoginURL("/host")
	freeSession, _, err := svc.Callback(context.Background(), "auth-code", state2)
	if err != nil {
		t.Fatalf("non-premium callback error: %v", err)
	}
	freeStatus := svc.Status(freeSession.ID)
	if !freeStatus.Connected || freeStatus.Premium == nil || *freeStatus.Premium || freeStatus.Product != "free" {
		t.Fatalf("unexpected non-premium status: %+v", freeStatus)
	}

	// Development-mode apps no longer receive the product field. The status
	// must report premium as unknown instead of treating the account as free.
	mu.Lock()
	profileID = "unknown-user"
	profileName = "Unknown User"
	profileProduct = ""
	mu.Unlock()
	_, stateUnknown := svc.LoginURL("/host")
	unknownSession, _, err := svc.Callback(context.Background(), "auth-code", stateUnknown)
	if err != nil {
		t.Fatalf("unknown-product callback error: %v", err)
	}
	unknownStatus := svc.Status(unknownSession.ID)
	if !unknownStatus.Connected || unknownStatus.Premium != nil || unknownStatus.Product != "" {
		t.Fatalf("unexpected unknown-product status: %+v", unknownStatus)
	}
	unknownJSON, _ := json.Marshal(unknownStatus)
	if !strings.Contains(string(unknownJSON), `"premium":null`) {
		t.Fatalf("expected explicit null premium in status JSON, got %s", unknownJSON)
	}

	// Failed token exchange returns auth-required.
	mu.Lock()
	tokenStatus = http.StatusBadRequest
	mu.Unlock()
	_, state3 := svc.LoginURL("/host")
	if _, returnTo, err := svc.Callback(context.Background(), "auth-code", state3); err == nil {
		t.Fatal("expected failed token exchange")
	} else {
		assertGameCode(t, err, "spotify_auth_required")
		if returnTo != "/host" {
			t.Fatalf("expected returnTo preserved on exchange failure, got %q", returnTo)
		}
	}
}

func TestRefreshSingleflightAndFailureCleanup(t *testing.T) {
	var refreshCalls int32
	var failRefresh int32
	var mu sync.Mutex
	var refreshForm url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/token" {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseForm()
		mu.Lock()
		refreshForm = r.Form
		mu.Unlock()
		call := atomic.AddInt32(&refreshCalls, 1)
		time.Sleep(25 * time.Millisecond)
		if atomic.LoadInt32(&failRefresh) == 1 {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprintf(w, `{"access_token":"new-token-%d","refresh_token":"new-refresh","expires_in":3600}`, call)
	}))
	defer server.Close()
	svc := newServiceForURL(t, server.URL)

	sid := "sid-1"
	svc.mu.Lock()
	svc.sessions[sid] = &Session{
		ID:           sid,
		Profile:      Profile{ID: "u1", DisplayName: "User", Product: "premium"},
		AccessToken:  "old-token",
		RefreshToken: "old-refresh",
		ExpiresAt:    time.Now().Add(time.Minute), // inside 60s refresh window
	}
	svc.mu.Unlock()

	const workers = 8
	tokens := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			token, _, err := svc.AccessToken(sid)
			tokens[index] = token
			errs[index] = err
		}(i)
	}
	wg.Wait()
	if atomic.LoadInt32(&refreshCalls) != 1 {
		t.Fatalf("expected single refresh request, got %d", refreshCalls)
	}
	for i := 0; i < workers; i++ {
		if errs[i] != nil || tokens[i] != "new-token-1" {
			t.Fatalf("worker %d got token=%q err=%v", i, tokens[i], errs[i])
		}
	}
	mu.Lock()
	form := refreshForm
	mu.Unlock()
	if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "old-refresh" {
		t.Fatalf("unexpected refresh form: %v", form)
	}
	stored := svc.Session(sid)
	if stored == nil || stored.RefreshToken != "new-refresh" || stored.AccessToken != "new-token-1" {
		t.Fatalf("session was not updated after refresh: %+v", stored)
	}

	// A cached fresh token does not trigger another refresh.
	if token, _, err := svc.AccessToken(sid); err != nil || token != "new-token-1" {
		t.Fatalf("expected cached token, got %q err=%v", token, err)
	}
	if atomic.LoadInt32(&refreshCalls) != 1 {
		t.Fatalf("expected no extra refresh, got %d", refreshCalls)
	}

	// Failed refresh deletes the session and asks the user to reconnect.
	atomic.StoreInt32(&failRefresh, 1)
	svc.mu.Lock()
	svc.sessions[sid].ExpiresAt = time.Now().Add(-time.Minute)
	svc.mu.Unlock()
	if _, _, err := svc.AccessToken(sid); err == nil {
		t.Fatal("expected refresh failure")
	} else {
		assertGameCode(t, err, "spotify_auth_required")
	}
	if svc.Session(sid) != nil {
		t.Fatal("expected session to be deleted after refresh failure")
	}
	if svc.Status(sid).Connected {
		t.Fatal("status should be disconnected after refresh failure")
	}

	// Missing refresh token also cleans up.
	svc2 := newServiceForURL(t, server.URL)
	svc2.mu.Lock()
	svc2.sessions["sid-2"] = &Session{
		ID:          "sid-2",
		Profile:     Profile{ID: "u2"},
		AccessToken: "expired",
		ExpiresAt:   time.Now().Add(-time.Minute),
	}
	svc2.mu.Unlock()
	if _, _, err := svc2.AccessToken("sid-2"); err == nil {
		t.Fatal("expected error for missing refresh token")
	} else {
		assertGameCode(t, err, "spotify_auth_required")
	}
	if svc2.Session("sid-2") != nil {
		t.Fatal("expected session without refresh token to be removed")
	}
}

func TestPlayerRequestsForceRefreshOn401AndMapErrors(t *testing.T) {
	var mu sync.Mutex
	var playAuth []string
	var playBodies []string
	var pauseQueries []string
	var refreshCalls int
	playStatus := http.StatusUnauthorized
	pauseStatus := http.StatusNoContent
	pauseRetryAfter := ""

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "refresh_token" {
				t.Errorf("unexpected grant type %q", r.Form.Get("grant_type"))
			}
			mu.Lock()
			refreshCalls++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"access_token":"fresh-token","expires_in":3600}`))
		case "/v1/me/player/play":
			if r.Method != http.MethodPut {
				t.Errorf("play method = %s", r.Method)
			}
			if r.URL.Query().Get("device_id") != "dev-1" {
				t.Errorf("play device_id = %q", r.URL.Query().Get("device_id"))
			}
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			playAuth = append(playAuth, r.Header.Get("Authorization"))
			playBodies = append(playBodies, string(body))
			status := playStatus
			mu.Unlock()
			if status == http.StatusUnauthorized && r.Header.Get("Authorization") != "Bearer fresh-token" {
				http.Error(w, "unauthorized", status)
				return
			} else if status != http.StatusUnauthorized && status != http.StatusNoContent {
				http.Error(w, "fail", status)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/v1/me/player/pause":
			if r.Method != http.MethodPut {
				t.Errorf("pause method = %s", r.Method)
			}
			mu.Lock()
			pauseQueries = append(pauseQueries, r.URL.RawQuery)
			status := pauseStatus
			retry := pauseRetryAfter
			mu.Unlock()
			if retry != "" {
				w.Header().Set("Retry-After", retry)
			}
			if status >= 300 {
				http.Error(w, "fail", status)
				return
			}
			w.WriteHeader(status)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	svc := newServiceForURL(t, server.URL)
	sid := "sid"
	svc.mu.Lock()
	svc.sessions[sid] = &Session{
		ID:           sid,
		Profile:      Profile{ID: "u1", Product: "premium"},
		AccessToken:  "stale-token",
		RefreshToken: "refresh",
		ExpiresAt:    time.Now().Add(time.Hour), // still fresh by clock; forced refresh on 401
	}
	svc.mu.Unlock()

	// First attempt returns 401, forces refresh even though expiry is in the future, retries once.
	mu.Lock()
	playStatus = http.StatusUnauthorized
	mu.Unlock()
	err := svc.Play(sid, "dev-1", "spotify:track:abc", 1234)
	if err != nil {
		t.Fatalf("Play error: %v", err)
	}
	mu.Lock()
	auths := append([]string(nil), playAuth...)
	bodies := append([]string(nil), playBodies...)
	refreshes := refreshCalls
	mu.Unlock()
	if refreshes != 1 {
		t.Fatalf("expected one forced refresh, got %d", refreshes)
	}
	if len(auths) != 2 || auths[0] != "Bearer stale-token" || auths[1] != "Bearer fresh-token" {
		t.Fatalf("unexpected play auth attempts: %v", auths)
	}
	if len(bodies) != 2 || !strings.Contains(bodies[1], `"uris":["spotify:track:abc"]`) || !strings.Contains(bodies[1], `"position_ms":1234`) {
		t.Fatalf("unexpected play bodies: %v", bodies)
	}

	// Pause request uses device query and returns error mapping.
	if err := svc.Pause(sid, "dev-1"); err != nil {
		t.Fatalf("Pause error: %v", err)
	}
	mu.Lock()
	pauseQueriesCopy := append([]string(nil), pauseQueries...)
	mu.Unlock()
	if len(pauseQueriesCopy) != 1 || !strings.Contains(pauseQueriesCopy[0], "device_id=dev-1") {
		t.Fatalf("unexpected pause queries: %v", pauseQueriesCopy)
	}

	mu.Lock()
	pauseStatus = http.StatusTooManyRequests
	pauseRetryAfter = "9"
	mu.Unlock()
	err = svc.Pause(sid, "dev-1")
	gameErr := assertGameCode(t, err, "spotify_rate_limited")
	if gameErr.RetryAfter != 9 {
		t.Fatalf("expected RetryAfter 9, got %d", gameErr.RetryAfter)
	}

	mu.Lock()
	pauseStatus = http.StatusForbidden
	pauseRetryAfter = ""
	mu.Unlock()
	assertGameCode(t, svc.Pause(sid, "dev-1"), "spotify_not_premium")

	mu.Lock()
	pauseStatus = http.StatusInternalServerError
	mu.Unlock()
	assertGameCode(t, svc.Pause(sid, "dev-1"), "playback_failed")

	if err := svc.Play(sid, "", "spotify:track:abc", 0); err == nil {
		t.Fatal("expected error without device id")
	} else {
		assertGameCode(t, err, "playback_failed")
	}
}

func TestPlaybackTokenAndDisconnect(t *testing.T) {
	svc := NewService(Config{ClientID: "client-id"})
	if _, err := svc.PlaybackToken("missing"); err == nil {
		t.Fatal("expected error for missing session")
	} else {
		assertGameCode(t, err, "spotify_auth_required")
	}
	svc.mu.Lock()
	svc.sessions["sid"] = &Session{
		ID:          "sid",
		Profile:     Profile{ID: "u1"},
		AccessToken: "access",
		ExpiresAt:   time.Now().Add(time.Hour),
	}
	svc.mu.Unlock()
	token, err := svc.PlaybackToken("sid")
	if err != nil {
		t.Fatalf("PlaybackToken error: %v", err)
	}
	if token.AccessToken != "access" || token.ExpiresAt <= time.Now().UnixMilli() {
		t.Fatalf("unexpected playback token: %+v", token)
	}
	svc.Disconnect("sid")
	if svc.Session("sid") != nil {
		t.Fatal("Disconnect should delete session")
	}
	svc.Disconnect("")
}

func TestStopHostPlaybackPausesMatchingUsersDevice(t *testing.T) {
	var mu sync.Mutex
	var pauseCalls []string
	var pauseAuth []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/me/player/pause" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		pauseCalls = append(pauseCalls, r.URL.RawQuery)
		pauseAuth = append(pauseAuth, r.Header.Get("Authorization"))
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	svc := newServiceForURL(t, server.URL)
	svc.mu.Lock()
	svc.sessions["host-sid"] = &Session{
		ID:          "host-sid",
		Profile:     Profile{ID: "host-user"},
		AccessToken: "host-token",
		ExpiresAt:   time.Now().Add(time.Hour),
	}
	svc.sessions["other-sid"] = &Session{
		ID:          "other-sid",
		Profile:     Profile{ID: "other-user"},
		AccessToken: "other-token",
		ExpiresAt:   time.Now().Add(time.Hour),
	}
	svc.mu.Unlock()

	svc.StopHostPlayback("host-user", "dev-9")
	mu.Lock()
	calls := append([]string(nil), pauseCalls...)
	auth := append([]string(nil), pauseAuth...)
	mu.Unlock()
	if len(calls) != 1 || !strings.Contains(calls[0], "device_id=dev-9") || auth[0] != "Bearer host-token" {
		t.Fatalf("unexpected pause call: queries=%v auth=%v", calls, auth)
	}

	// Unknown user / empty device are no-ops.
	svc.StopHostPlayback("missing", "dev-9")
	svc.StopHostPlayback("host-user", "")
	mu.Lock()
	countAfter := len(pauseCalls)
	mu.Unlock()
	if countAfter != 1 {
		t.Fatalf("expected no additional pause calls, got %d", countAfter)
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("SPOTIFY_CLIENT_ID", "cid")
	t.Setenv("SPOTIFY_CLIENT_SECRET", "csecret")
	t.Setenv("SPOTIFY_REDIRECT_URI", "https://example.com/api/auth/spotify/callback")
	t.Setenv("WEB_ORIGIN", "https://example.com/")
	t.Setenv("SPOTIFY_ACCOUNTS_BASE_URL", "https://accounts.example/")
	t.Setenv("SPOTIFY_API_BASE_URL", "https://api.example/v1/")
	t.Setenv("COOKIE_SECURE", "true")
	cfg := ConfigFromEnv()
	if cfg.ClientID != "cid" || cfg.ClientSecret != "csecret" ||
		cfg.RedirectURI != "https://example.com/api/auth/spotify/callback" ||
		cfg.WebOrigin != "https://example.com" ||
		cfg.AccountsBase != "https://accounts.example" ||
		cfg.APIBase != "https://api.example/v1" || !cfg.CookieSecure {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
