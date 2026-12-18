package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	"drop-the-needle/backend/internal/game"
)

func newTestServer() *echo.Echo {
	e := echo.New()
	NewServer(game.NewEngine()).Register(e)
	return e
}

func requestJSON(t *testing.T, e *echo.Echo, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	e := newTestServer()
	rec := requestJSON(t, e, http.MethodGet, "/api/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateJoinAndGetRoom(t *testing.T) {
	e := newTestServer()
	timer := 45
	createRec := requestJSON(t, e, http.MethodPost, "/api/rooms", map[string]any{
		"nickname": "Alice",
		"config": map[string]any{
			"targetCards":       10,
			"placementTimerSec": timer,
			"playMode":          "host_plays",
			"gameMode":          "original",
			"playlistUrl":       "https://open.spotify.com/playlist/abc123",
		},
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created game.CreateRoomResult
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Code == "" || created.PlayerID == "" {
		t.Fatalf("expected code and playerId, got %+v", created)
	}

	joinRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/join", map[string]any{
		"nickname": "Bob",
	})
	if joinRec.Code != http.StatusOK {
		t.Fatalf("join: expected 200, got %d: %s", joinRec.Code, joinRec.Body.String())
	}
	var joined game.JoinRoomResult
	if err := json.Unmarshal(joinRec.Body.Bytes(), &joined); err != nil {
		t.Fatalf("decode join: %v", err)
	}

	dupRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/join", map[string]any{
		"nickname": "bob",
	})
	if dupRec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate nickname: expected 400, got %d", dupRec.Code)
	}
	var dupErr game.Error
	if err := json.Unmarshal(dupRec.Body.Bytes(), &dupErr); err != nil {
		t.Fatalf("decode duplicate error: %v", err)
	}
	if dupErr.Code != "nickname_taken" {
		t.Fatalf("expected nickname_taken, got %q", dupErr.Code)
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
	if snapshot.ViewerID == nil || *snapshot.ViewerID != joined.PlayerID {
		t.Fatalf("expected viewerId %q, got %v", joined.PlayerID, snapshot.ViewerID)
	}
	if snapshot.Config.DeckSize != 26 {
		t.Fatalf("expected deck size 26, got %d", snapshot.Config.DeckSize)
	}
	if len(snapshot.Players) != 2 {
		t.Fatalf("expected only host and joined player, got %d players", len(snapshot.Players))
	}
}

func TestDefaultPlaylists(t *testing.T) {
	e := newTestServer()
	rec := requestJSON(t, e, http.MethodGet, "/api/playlists/defaults", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var playlists []game.DefaultPlaylist
	if err := json.Unmarshal(rec.Body.Bytes(), &playlists); err != nil {
		t.Fatalf("decode playlists: %v", err)
	}
	if len(playlists) != 1 || playlists[0].Name != "Original" {
		t.Fatalf("expected first default playlist named Original, got %+v", playlists)
	}
	if playlists[0].URL != "https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL?si=87dc57dce7434517" {
		t.Fatalf("unexpected default playlist URL: %q", playlists[0].URL)
	}

	createRec := requestJSON(t, e, http.MethodPost, "/api/rooms", map[string]any{
		"nickname": "Alice",
		"config": map[string]any{
			"targetCards": 10,
			"playMode":    "host_plays",
			"gameMode":    "original",
			"playlistUrl": "https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL",
		},
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create with default playlist: expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created game.CreateRoomResult
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	getRec := requestJSON(t, e, http.MethodGet, "/api/rooms/"+created.Code, nil)
	var snapshot game.RoomSnapshot
	if err := json.Unmarshal(getRec.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if snapshot.Config.PlaylistName != "Original" {
		t.Fatalf("expected playlist name Original, got %q", snapshot.Config.PlaylistName)
	}
}

func TestPlacementGoesStraightToReveal(t *testing.T) {
	e := newTestServer()
	timer := 45
	createRec := requestJSON(t, e, http.MethodPost, "/api/rooms", map[string]any{
		"nickname": "Alice",
		"config": map[string]any{
			"targetCards":       10,
			"placementTimerSec": timer,
			"playMode":          "host_plays",
			"gameMode":          "original",
			"playlistUrl":       "https://open.spotify.com/playlist/abc123",
		},
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created game.CreateRoomResult
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	joinRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/join", map[string]any{
		"nickname": "Bob",
	})
	if joinRec.Code != http.StatusOK {
		t.Fatalf("join: expected 200, got %d: %s", joinRec.Code, joinRec.Body.String())
	}
	var joined game.JoinRoomResult
	if err := json.Unmarshal(joinRec.Body.Bytes(), &joined); err != nil {
		t.Fatalf("decode join: %v", err)
	}

	startRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/start", map[string]any{
		"playerId": created.PlayerID,
	})
	if startRec.Code != http.StatusOK {
		t.Fatalf("start: expected 200, got %d: %s", startRec.Code, startRec.Body.String())
	}

	for _, playerID := range []string{created.PlayerID, joined.PlayerID} {
		readyRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/ready", map[string]any{
			"playerId": playerID,
		})
		if readyRec.Code != http.StatusOK {
			t.Fatalf("ready: expected 200, got %d: %s", readyRec.Code, readyRec.Body.String())
		}
	}

	getRec := requestJSON(t, e, http.MethodGet, "/api/rooms/"+created.Code, nil)
	var snapshot game.RoomSnapshot
	if err := json.Unmarshal(getRec.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if snapshot.Phase != game.PhaseListen || snapshot.ActivePlayerID == nil {
		t.Fatalf("expected listen phase with active player, got %q", snapshot.Phase)
	}
	activeID := *snapshot.ActivePlayerID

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
	if err := json.Unmarshal(placeRec.Body.Bytes(), &revealed); err != nil {
		t.Fatalf("decode placement snapshot: %v", err)
	}
	if revealed.Phase != game.PhaseReveal {
		t.Fatalf("expected reveal phase immediately after placement, got %q", revealed.Phase)
	}
	if revealed.Reveal == nil {
		t.Fatal("expected reveal state after placement")
	}
	if revealed.Reveal.Outcome == "stolen" {
		t.Fatal("expected no stolen outcome without challenges")
	}

	challengeRec := requestJSON(t, e, http.MethodPost, "/api/rooms/"+created.Code+"/challenge", map[string]any{
		"playerId": joined.PlayerID,
		"gapIndex": 0,
	})
	if challengeRec.Code != http.StatusNotFound {
		t.Fatalf("challenge route: expected 404, got %d", challengeRec.Code)
	}
}

func TestUnknownRoomReturnsNotFound(t *testing.T) {
	e := newTestServer()
	rec := requestJSON(t, e, http.MethodGet, "/api/rooms/ZZZZZ", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestInvalidPlaylist(t *testing.T) {
	e := newTestServer()
	rec := requestJSON(t, e, http.MethodPost, "/api/rooms", map[string]any{
		"nickname": "Alice",
		"config": map[string]any{
			"targetCards": 10,
			"playMode":    "host_plays",
			"gameMode":    "original",
			"playlistUrl": "https://example.com/nope",
		},
	})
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
