package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestIsCorrectGap(t *testing.T) {
	timeline := []TimelineCard{
		{Year: 1980},
		{Year: 1990},
		{Year: 2000},
	}

	cases := []struct {
		name  string
		gap   int
		year  int
		right bool
	}{
		{"before first", 0, 1975, true},
		{"too early for first", 0, 1985, false},
		{"between 80 and 90", 1, 1985, true},
		{"same as left", 1, 1980, true},
		{"same as right", 1, 1990, true},
		{"wrong middle gap", 1, 1995, false},
		{"after last", 3, 2010, true},
		{"out of range", 4, 2010, false},
		{"negative", -1, 2010, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isCorrectGap(timeline, tc.gap, tc.year); got != tc.right {
				t.Fatalf("isCorrectGap(%d, %d) = %v, want %v", tc.gap, tc.year, got, tc.right)
			}
		})
	}
}

func TestGuessMatchesNormalizesAccents(t *testing.T) {
	track := Track{Title: "Crazy in Love", Artist: "Beyoncé", Year: 2003}
	if !guessMatches("beyonce - crazy in love", track) {
		t.Fatal("expected normalized guess to match")
	}
	if guessMatches("crazy in love", track) {
		t.Fatal("expected guess without artist to not match")
	}
}

type fakePlaylistProvider struct {
	playlist PlaylistSnapshot
	err      error
	fetches  int
	lastURL  string
	stopCh   chan string
}

func (f *fakePlaylistProvider) FetchPlaylist(_ context.Context, rawURL string) (PlaylistSnapshot, error) {
	f.fetches++
	f.lastURL = rawURL
	if f.err != nil {
		return PlaylistSnapshot{}, f.err
	}
	return f.playlist, nil
}

func (f *fakePlaylistProvider) StopHostPlayback(hostSpotifyUserID, deviceID string) {
	if f.stopCh != nil {
		select {
		case f.stopCh <- hostSpotifyUserID + "|" + deviceID:
		default:
		}
	}
}

func testTracks(count int) []Track {
	tracks := make([]Track, 0, count)
	for i := 0; i < count; i++ {
		tracks = append(tracks, Track{
			ID:         fmt.Sprintf("trk%02d", i),
			URI:        fmt.Sprintf("spotify:track:trk%02d", i),
			Title:      fmt.Sprintf("Song %02d", i),
			Artist:     fmt.Sprintf("Artist %d", i%3),
			Album:      "Album",
			Year:       1980 + i,
			DurationMs: 200_000 + i*1000,
			ArtworkURL: "https://img.test/cover.jpg",
		})
	}
	return tracks
}

func newTestEngine(tracks int) (*Engine, *fakePlaylistProvider) {
	provider := &fakePlaylistProvider{
		playlist: PlaylistSnapshot{
			ID:            "pl1",
			URL:           "https://open.spotify.com/playlist/pl1",
			Name:          "Test Playlist",
			ImageURL:      "https://img.test/playlist.jpg",
			TotalTracks:   tracks,
			PlayableCount: tracks,
			Tracks:        testTracks(tracks),
		},
		stopCh: make(chan string, 8),
	}
	return NewEngine(provider), provider
}

func createRoomForTest(t *testing.T, engine *Engine, timer *int) CreateRoomResult {
	t.Helper()
	result, err := engine.CreateRoom(CreateRoomInput{
		Nickname:          "Alice",
		HostSpotifyUserID: "host-user",
		Config: CreateRoomConfig{
			TargetCards:       10,
			PlacementTimerSec: timer,
			PlayMode:          PlayModeHostPlays,
			GameMode:          GameModeOriginal,
			PlaylistURL:       "https://open.spotify.com/playlist/pl1?si=ignored",
		},
	})
	if err != nil {
		t.Fatalf("CreateRoom error: %v", err)
	}
	return result
}

func joinForTest(t *testing.T, engine *Engine, code, nickname string) JoinRoomResult {
	t.Helper()
	joined, err := engine.JoinRoom(JoinRoomInput{Code: code, Nickname: nickname})
	if err != nil {
		t.Fatalf("JoinRoom error: %v", err)
	}
	return joined
}

func startGameForTest(t *testing.T, engine *Engine, code, hostID, guestID string) {
	t.Helper()
	if _, err := engine.StartGame(RoomActionInput{Code: code, PlayerID: hostID, HostVerified: true}); err != nil {
		t.Fatalf("StartGame error: %v", err)
	}
	if _, err := engine.ReadyPlayer(RoomActionInput{Code: code, PlayerID: hostID, HostVerified: true}); err != nil {
		t.Fatalf("host ReadyPlayer error: %v", err)
	}
	if _, err := engine.ReadyPlayer(RoomActionInput{Code: code, PlayerID: guestID}); err != nil {
		t.Fatalf("guest ReadyPlayer error: %v", err)
	}
}

func assertGameErrorCode(t *testing.T, err error, want string) {
	t.Helper()
	var gameErr *Error
	if !errors.As(err, &gameErr) {
		t.Fatalf("expected *game.Error %q, got %T: %v", want, err, err)
	}
	if gameErr.Code != want {
		t.Fatalf("expected error code %q, got %q (%s)", want, gameErr.Code, gameErr.Message)
	}
}

func TestCreateRoomRequiresHostAndSnapshotsPlaylist(t *testing.T) {
	engine, provider := newTestEngine(24)
	timer := 45

	// Missing host Spotify binding is rejected before touching the network.
	_, err := engine.CreateRoom(CreateRoomInput{
		Nickname: "Alice",
		Config: CreateRoomConfig{
			TargetCards: 10, PlacementTimerSec: &timer, PlayMode: PlayModeHostPlays,
			GameMode: GameModeOriginal, PlaylistURL: "https://open.spotify.com/playlist/pl1",
		},
	})
	assertGameErrorCode(t, err, "spotify_auth_required")
	if provider.fetches != 0 {
		t.Fatalf("expected no playlist fetch without host auth, got %d", provider.fetches)
	}

	// Invalid URL is rejected.
	_, err = engine.CreateRoom(CreateRoomInput{
		Nickname:          "Alice",
		HostSpotifyUserID: "host-user",
		Config: CreateRoomConfig{
			TargetCards: 10, PlacementTimerSec: &timer, PlayMode: PlayModeHostPlays,
			GameMode: GameModeOriginal, PlaylistURL: "https://example.com/nope",
		},
	})
	assertGameErrorCode(t, err, "invalid_playlist")

	// Nil provider fails clearly.
	nilEngine := NewEngine(nil)
	_, err = nilEngine.CreateRoom(CreateRoomInput{
		Nickname:          "Alice",
		HostSpotifyUserID: "host-user",
		Config: CreateRoomConfig{
			TargetCards: 10, PlacementTimerSec: &timer, PlayMode: PlayModeHostPlays,
			GameMode: GameModeOriginal, PlaylistURL: "https://open.spotify.com/playlist/pl1",
		},
	})
	assertGameErrorCode(t, err, "spotify_unavailable")

	// Provider errors are propagated.
	engineErr, _ := newTestEngine(24)
	engineErr.playlists.(*fakePlaylistProvider).err = NewError("playlist_private", "That playlist is private or unavailable.")
	_, err = engineErr.CreateRoom(CreateRoomInput{
		Nickname:          "Alice",
		HostSpotifyUserID: "host-user",
		Config: CreateRoomConfig{
			TargetCards: 10, PlacementTimerSec: &timer, PlayMode: PlayModeHostPlays,
			GameMode: GameModeOriginal, PlaylistURL: "https://open.spotify.com/playlist/pl1",
		},
	})
	assertGameErrorCode(t, err, "playlist_private")

	// Too few playable tracks is rejected and mentions the count.
	engineSmall, _ := newTestEngine(19)
	_, err = engineSmall.CreateRoom(CreateRoomInput{
		Nickname:          "Alice",
		HostSpotifyUserID: "host-user",
		Config: CreateRoomConfig{
			TargetCards: 10, PlacementTimerSec: &timer, PlayMode: PlayModeHostPlays,
			GameMode: GameModeOriginal, PlaylistURL: "https://open.spotify.com/playlist/pl1",
		},
	})
	gameErr := func() *Error {
		var target *Error
		if errors.As(err, &target) {
			return target
		}
		return nil
	}()
	if gameErr == nil || gameErr.Code != "playlist_too_small" || !strings.Contains(gameErr.Message, "19") {
		t.Fatalf("expected playlist_too_small with 19, got %v", err)
	}

	created := createRoomForTest(t, engine, &timer)
	r := engine.rooms[created.Code]
	if r == nil {
		t.Fatal("expected room to exist")
	}
	if r.HostSpotifyUserID != "host-user" || r.HostID != created.PlayerID {
		t.Fatalf("unexpected host binding: %+v", r)
	}
	if r.Config.PlaylistName != "Test Playlist" || r.Config.PlaylistURL != "https://open.spotify.com/playlist/pl1" ||
		r.Config.PlaylistImageURL != "https://img.test/playlist.jpg" || r.Config.DeckSize != 24 {
		t.Fatalf("unexpected config: %+v", r.Config)
	}
	if len(r.Tracks) != 24 || r.Tracks[0].URI != "spotify:track:trk00" {
		t.Fatalf("expected full track snapshot, got %d tracks", len(r.Tracks))
	}
	if provider.lastURL != "https://open.spotify.com/playlist/pl1?si=ignored" {
		t.Fatalf("expected original URL sent to provider, got %q", provider.lastURL)
	}
	if !engine.IsHost(created.Code, "host-user") || engine.IsHost(created.Code, "other-user") || engine.IsHost(created.Code, "") {
		t.Fatal("unexpected IsHost results")
	}

	snapshot, err := engine.GetRoom(created.Code, &created.PlayerID, false)
	if err != nil {
		t.Fatalf("GetRoom error: %v", err)
	}
	raw, _ := json.Marshal(snapshot)
	if strings.Contains(string(raw), "spotify:track:") || strings.Contains(string(raw), "trackUri") {
		t.Fatalf("room snapshot leaked track URI: %s", raw)
	}
}

func TestDealStartingCardsYearOnlyDistinctAndDeckKeepsAllTracks(t *testing.T) {
	engine, _ := newTestEngine(24)
	timer := 45
	created := createRoomForTest(t, engine, &timer)
	joined := joinForTest(t, engine, created.Code, "Bob")

	snap, err := engine.StartGame(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true})
	if err != nil {
		t.Fatalf("StartGame error: %v", err)
	}
	if snap.Phase != PhaseStarting {
		t.Fatalf("expected starting phase, got %q", snap.Phase)
	}
	r := engine.rooms[created.Code]
	if len(r.Deck) != 24 {
		t.Fatalf("starting cards must not be removed from the deck; deck has %d", len(r.Deck))
	}
	seenCards := map[string]bool{}
	seenYears := map[int]bool{}
	for _, p := range r.Players {
		if !p.Competing {
			continue
		}
		if len(p.Timeline) != 1 {
			t.Fatalf("expected one starting card, got %+v", p.Timeline)
		}
		card := p.Timeline[0]
		if !card.IsStarting || card.Title != "" || card.Artist != "" || card.Year < 1980 || card.Year > 2003 {
			t.Fatalf("unexpected starting card: %+v", card)
		}
		if seenYears[card.Year] {
			t.Fatalf("expected distinct starting years when available, duplicate %d", card.Year)
		}
		seenYears[card.Year] = true
		seenCards[card.ID] = true
	}
	if len(seenCards) != 2 || len(seenYears) != 2 {
		t.Fatalf("expected distinct starting cards/years, got cards=%d years=%d", len(seenCards), len(seenYears))
	}
	// The turn order is sorted by starting year.
	if len(snap.TurnOrder) != 2 {
		t.Fatalf("expected two players in turn order, got %v", snap.TurnOrder)
	}
	first := r.playerByID(snap.TurnOrder[0])
	second := r.playerByID(snap.TurnOrder[1])
	if first.Timeline[0].Year > second.Timeline[0].Year {
		t.Fatalf("turn order not sorted by starting year: %d > %d", first.Timeline[0].Year, second.Timeline[0].Year)
	}

	// Play again from ended resets and reshuffles the same full playlist.
	r.Phase = PhaseEnded
	if _, err := engine.PlayAgain(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true}); err != nil {
		t.Fatalf("PlayAgain error: %v", err)
	}
	if len(r.Deck) != 24 || r.Phase != PhaseStarting {
		t.Fatalf("expected reshuffled full deck after PlayAgain, deck=%d phase=%q", len(r.Deck), r.Phase)
	}
	_ = joined

	// With fewer distinct years than players, years repeat but stay valid.
	engineRepeats := NewEngine(&fakePlaylistProvider{playlist: PlaylistSnapshot{
		ID: "pl2", URL: "https://open.spotify.com/playlist/pl2", Name: "Repeats", PlayableCount: 22,
		Tracks: func() []Track {
			tracks := testTracks(22)
			for i := range tracks {
				tracks[i].Year = 1990 + i%2
			}
			return tracks
		}(),
	}})
	created2 := createRoomForTest(t, engineRepeats, &timer)
	joinForTest(t, engineRepeats, created2.Code, "Bob")
	if _, err := engineRepeats.StartGame(RoomActionInput{Code: created2.Code, PlayerID: created2.PlayerID, HostVerified: true}); err != nil {
		t.Fatalf("StartGame repeats error: %v", err)
	}
	r2 := engineRepeats.rooms[created2.Code]
	for _, p := range r2.Players {
		if !p.Competing {
			continue
		}
		year := p.Timeline[0].Year
		if year != 1990 && year != 1991 {
			t.Fatalf("unexpected repeated starting year %d", year)
		}
	}
	if len(r2.Deck) != 22 {
		t.Fatalf("expected deck to keep all 22 tracks, got %d", len(r2.Deck))
	}
}

func TestChooseSegment(t *testing.T) {
	// Clip is capped at 10s (or track duration when shorter).
	if seg := chooseSegment(Track{DurationMs: 5_000}, nil); seg.StartMs != 0 || seg.DurationMs != 5_000 {
		t.Fatalf("short track segment = %+v, want {0 5000}", seg)
	}
	if seg := chooseSegment(Track{DurationMs: 250_000}, nil); seg.DurationMs != 10_000 || seg.StartMs < 0 || seg.StartMs > 240_000 {
		t.Fatalf("long track segment out of bounds: %+v", seg)
	}
	if seg := chooseSegment(Track{DurationMs: 0}, nil); seg.DurationMs != 10_000 || seg.StartMs != 0 {
		t.Fatalf("zero duration track segment = %+v", seg)
	}

	// Prefer a non-overlapping position whenever one exists.
	track := Track{DurationMs: 60_000}
	used := []TurnSegment{{StartMs: 20_000, DurationMs: 10_000}}
	for i := 0; i < 200; i++ {
		seg := chooseSegment(track, used)
		if seg.DurationMs != 10_000 || seg.StartMs < 0 || seg.StartMs > 50_000 {
			t.Fatalf("segment out of bounds: %+v", seg)
		}
		overlaps := seg.StartMs < 30_000 && 20_000 < seg.StartMs+seg.DurationMs
		if overlaps {
			t.Fatalf("expected non-overlapping segment, got %+v with %+v", seg, used[0])
		}
		if seg.StartMs == used[0].StartMs {
			t.Fatalf("segment repeated an existing start: %+v", seg)
		}
	}

	// For short tracks with no non-overlapping start left, pick unused starts
	// without ever repeating, until the space is exhausted.
	shortTrack := Track{DurationMs: 12_000}
	var usedShort []TurnSegment
	starts := map[int]bool{}
	for i := 0; i <= 2_000; i++ {
		seg := chooseSegment(shortTrack, usedShort)
		if seg.StartMs < 0 || seg.StartMs > 2_000 || seg.DurationMs != 10_000 {
			t.Fatalf("iteration %d got invalid short-track segment %+v", i, seg)
		}
		if starts[seg.StartMs] {
			t.Fatalf("iteration %d repeated start %d", i, seg.StartMs)
		}
		starts[seg.StartMs] = true
		usedShort = append(usedShort, seg)
	}
	if seg := chooseSegment(shortTrack, usedShort); seg.StartMs != -1 {
		t.Fatalf("expected exhausted short track to return -1 start, got %+v", seg)
	}
}

func TestListenSegmentProtocolAndHostOnlyRules(t *testing.T) {
	originalNow := nowMS
	now := int64(1_700_000_000_000)
	nowMS = func() int64 { return now }
	defer func() { nowMS = originalNow }()

	engine, _ := newTestEngine(24)
	timer := 45
	created := createRoomForTest(t, engine, &timer)
	joined := joinForTest(t, engine, created.Code, "Bob")
	startGameForTest(t, engine, created.Code, created.PlayerID, joined.PlayerID)

	r := engine.rooms[created.Code]
	if r.Turn == nil || r.Phase != PhaseListen {
		t.Fatalf("expected active listen turn, got %+v phase=%s", r.Turn, r.Phase)
	}
	turnID := r.Turn.ID
	if err := engine.RegisterDevice(created.Code, joined.PlayerID, "guest-device"); err == nil {
		t.Fatal("expected guest device registration to fail")
	} else {
		assertGameErrorCode(t, err, "host_only")
	}
	if err := engine.RegisterDevice(created.Code, created.PlayerID, "host-device"); err != nil {
		t.Fatalf("RegisterDevice error: %v", err)
	}
	if device, err := engine.HostPlaybackDevice(created.Code, created.PlayerID); err != nil || device != "host-device" {
		t.Fatalf("HostPlaybackDevice = %q, err=%v", device, err)
	}

	verifyViewer := created.PlayerID
	guestViewer := joined.PlayerID
	hostSnap, err := engine.GetRoom(created.Code, &verifyViewer, true)
	if err != nil {
		t.Fatalf("host GetRoom error: %v", err)
	}
	guestSnap, err := engine.GetRoom(created.Code, &guestViewer, false)
	if err != nil {
		t.Fatalf("guest GetRoom error: %v", err)
	}
	// Spoofed viewer id without verified session still gets no host playback.
	spoofSnap, _ := engine.GetRoom(created.Code, &verifyViewer, false)
	if hostSnap.Turn == nil || hostSnap.Turn.HostPlayback == nil {
		t.Fatal("verified host should get hostPlayback")
	}
	if guestSnap.Turn == nil || guestSnap.Turn.HostPlayback != nil {
		t.Fatalf("guest must not get hostPlayback: %+v", guestSnap.Turn)
	}
	if spoofSnap.Turn == nil || spoofSnap.Turn.HostPlayback != nil {
		t.Fatalf("unverified viewer must not get hostPlayback: %+v", spoofSnap.Turn)
	}
	hp := hostSnap.Turn.HostPlayback
	if hp.TurnID != turnID || hp.ListenIndex != 1 || hp.PositionMs != 0 || hp.DurationMs != 10_000 ||
		hp.ListenStatus != ListenPending || hp.ListenEndsAt != 0 || !strings.HasPrefix(hp.TrackURI, "spotify:track:") {
		t.Fatalf("unexpected initial hostPlayback: %+v", hp)
	}
	if hostSnap.Turn.ListenStatus != ListenPending || hostSnap.Turn.TimerDeadline != nil || hostSnap.Turn.ListenEndsAt != 0 {
		t.Fatalf("listen 1 must stay pending with no timer: %+v", hostSnap.Turn)
	}

	// Next listen is rejected while pending/playing, and is host-only.
	if _, err := engine.NextListen(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true}); err == nil {
		t.Fatal("expected next-listen while pending to fail")
	} else {
		assertGameErrorCode(t, err, "invalid_phase")
	}
	if _, err := engine.NextListen(RoomActionInput{Code: created.Code, PlayerID: joined.PlayerID}); err == nil {
		t.Fatal("expected guest next-listen to fail")
	} else {
		assertGameErrorCode(t, err, "host_only")
	}
	if _, err := engine.MarkPlaybackStarted(PlaybackInput{Code: created.Code, PlayerID: joined.PlayerID, TurnID: turnID, ListenIndex: 1}); err == nil {
		t.Fatal("expected guest playback-started to fail")
	} else {
		assertGameErrorCode(t, err, "host_only")
	}

	// Confirming playback opens the listen window and placement timer.
	started, err := engine.MarkPlaybackStarted(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: turnID, ListenIndex: 1, HostVerified: true,
	})
	if err != nil {
		t.Fatalf("MarkPlaybackStarted error: %v", err)
	}
	if started.Turn == nil || started.Turn.ListenStatus != ListenPlaying ||
		started.Turn.ListenEndsAt != now+10_000 || started.Turn.TimerDeadline == nil ||
		*started.Turn.TimerDeadline != now+45_000 {
		t.Fatalf("unexpected started snapshot: %+v", started.Turn)
	}
	// Idempotent confirmation does not move timers.
	idempotent, err := engine.MarkPlaybackStarted(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: turnID, ListenIndex: 1, HostVerified: true,
	})
	if err != nil {
		t.Fatalf("idempotent MarkPlaybackStarted error: %v", err)
	}
	if idempotent.Turn == nil || idempotent.Turn.ListenEndsAt != now+10_000 || *idempotent.Turn.TimerDeadline != now+45_000 {
		t.Fatalf("idempotent confirmation changed timers: %+v", idempotent.Turn)
	}
	if _, err := engine.NextListen(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true}); err == nil {
		t.Fatal("expected next-listen while playing to fail")
	} else {
		assertGameErrorCode(t, err, "invalid_phase")
	}

	// Once the listen ends, the host can start listens 2 and 3.
	now += 10_000
	second, err := engine.NextListen(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true})
	if err != nil {
		t.Fatalf("NextListen 2 error: %v", err)
	}
	if second.Turn == nil || second.Turn.ListenIndex != 2 || second.Turn.ListenStatus != ListenPending ||
		second.Turn.ListenEndsAt != 0 || second.Turn.TimerDeadline == nil ||
		*second.Turn.TimerDeadline != 1_700_000_045_000 {
		t.Fatalf("unexpected listen 2 snapshot: %+v", second.Turn)
	}
	segments := r.Turn.Segments
	if len(segments) != 2 || segments[0] != (TurnSegment{StartMs: 0, DurationMs: 10_000}) {
		t.Fatalf("unexpected segments: %+v", segments)
	}
	if segments[1].StartMs < 10_000 || segments[1].StartMs > r.Turn.Track.DurationMs-10_000 || segments[1].DurationMs != 10_000 {
		t.Fatalf("listen 2 segment overlaps or is out of bounds: %+v", segments[1])
	}
	if second.Turn.HostPlayback == nil || second.Turn.HostPlayback.PositionMs != segments[1].StartMs ||
		second.Turn.HostPlayback.ListenIndex != 2 {
		t.Fatalf("unexpected listen 2 hostPlayback: %+v", second.Turn.HostPlayback)
	}
	// Confirm listen 2; timer deadline must not reset.
	if _, err := engine.MarkPlaybackStarted(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: turnID, ListenIndex: 2, HostVerified: true,
	}); err != nil {
		t.Fatalf("MarkPlaybackStarted listen 2 error: %v", err)
	}
	now += 10_000
	third, err := engine.NextListen(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true})
	if err != nil {
		t.Fatalf("NextListen 3 error: %v", err)
	}
	if third.Turn == nil || third.Turn.ListenIndex != 3 || len(r.Turn.Segments) != 3 {
		t.Fatalf("unexpected listen 3 snapshot/segments: %+v", third.Turn)
	}
	seenSegments := map[TurnSegment]bool{}
	for _, seg := range r.Turn.Segments {
		if seenSegments[seg] {
			t.Fatalf("duplicate segment %+v", seg)
		}
		seenSegments[seg] = true
	}
	if _, err := engine.MarkPlaybackStarted(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: turnID, ListenIndex: 3, HostVerified: true,
	}); err != nil {
		t.Fatalf("MarkPlaybackStarted listen 3 error: %v", err)
	}
	now += 10_000
	if _, err := engine.NextListen(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true}); err == nil {
		t.Fatal("expected fourth listen to fail")
	} else {
		assertGameErrorCode(t, err, "invalid_phase")
	}
}

func TestNextListenRequiresTenSecondsInTimedMode(t *testing.T) {
	originalNow := nowMS
	now := int64(1_700_000_000_000)
	nowMS = func() int64 { return now }
	defer func() { nowMS = originalNow }()

	engine, provider := newTestEngine(24)
	timer := 20
	created := createRoomForTest(t, engine, &timer)
	joined := joinForTest(t, engine, created.Code, "Bob")
	startGameForTest(t, engine, created.Code, created.PlayerID, joined.PlayerID)
	r := engine.rooms[created.Code]
	turnID := r.Turn.ID
	if err := engine.RegisterDevice(created.Code, created.PlayerID, "host-device"); err != nil {
		t.Fatalf("RegisterDevice error: %v", err)
	}
	if _, err := engine.MarkPlaybackStarted(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: turnID, ListenIndex: 1, HostVerified: true,
	}); err != nil {
		t.Fatalf("MarkPlaybackStarted error: %v", err)
	}
	// Listen ended (10s) but only 9s remain on the 20s placement timer.
	now += 11_000
	if _, err := engine.NextListen(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true}); err == nil {
		t.Fatal("expected next-listen with <10s remaining to fail")
	} else {
		assertGameErrorCode(t, err, "invalid_phase")
	}

	// Timeout finalizes the reveal and asks the Spotify service to pause.
	now += 10_000
	if _, err := engine.GetRoom(created.Code, &created.PlayerID, true); err != nil {
		t.Fatalf("GetRoom error: %v", err)
	}
	if r.Phase != PhaseReveal || r.RevealState == nil || r.RevealState.Outcome != "timeout" {
		t.Fatalf("expected timeout reveal, phase=%q reveal=%+v", r.Phase, r.RevealState)
	}
	select {
	case stop := <-provider.stopCh:
		if stop != "host-user|host-device" {
			t.Fatalf("unexpected stop call %q", stop)
		}
	case <-time.After(time.Second):
		t.Fatal("expected server-side pause on timeout")
	}
}

func TestPlaybackFailureVoidsTurnAndPreservesPlayer(t *testing.T) {
	engine, _ := newTestEngine(24)
	timer := 45
	created := createRoomForTest(t, engine, &timer)
	joined := joinForTest(t, engine, created.Code, "Bob")
	startGameForTest(t, engine, created.Code, created.PlayerID, joined.PlayerID)
	r := engine.rooms[created.Code]
	originalTurnID := r.Turn.ID
	activeIndex := r.ActiveIndex
	if err := engine.RegisterDevice(created.Code, created.PlayerID, "host-device"); err != nil {
		t.Fatalf("RegisterDevice error: %v", err)
	}

	if _, err := engine.MarkPlaybackFailed(PlaybackInput{
		Code: created.Code, PlayerID: joined.PlayerID, TurnID: originalTurnID, ListenIndex: 1,
	}); err == nil {
		t.Fatal("expected guest playback-failed to fail")
	} else {
		assertGameErrorCode(t, err, "host_only")
	}
	if _, err := engine.MarkPlaybackFailed(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: "wrong-turn", ListenIndex: 1,
	}); err == nil {
		t.Fatal("expected stale playback-failed to fail")
	} else {
		assertGameErrorCode(t, err, "invalid_phase")
	}
	if _, err := engine.MarkPlaybackFailed(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: originalTurnID, ListenIndex: 2,
	}); err == nil {
		t.Fatal("expected listen-index mismatch to fail")
	} else {
		assertGameErrorCode(t, err, "invalid_phase")
	}

	failed, err := engine.MarkPlaybackFailed(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: originalTurnID, ListenIndex: 1, HostVerified: true,
	})
	if err != nil {
		t.Fatalf("MarkPlaybackFailed error: %v", err)
	}
	if failed.Phase != PhaseListen || failed.Reveal != nil || failed.Turn == nil {
		t.Fatalf("expected next unseen listen turn, got %+v", failed)
	}
	if r.Turn.ID == originalTurnID || r.Turn.ListenIndex != 1 || r.Turn.ListenStatus != ListenPending {
		t.Fatalf("expected a fresh pending turn, got %+v", r.Turn)
	}
	if r.ActiveIndex != activeIndex {
		t.Fatalf("expected active player to stay the same, got %d want %d", r.ActiveIndex, activeIndex)
	}
	if len(r.Deck) != 22 {
		t.Fatalf("expected two turns drawn from a 24-track deck, got %d left", len(r.Deck))
	}
	for _, p := range r.Players {
		if len(p.Timeline) != 1 || p.Tokens != startingTokens {
			t.Fatalf("playback failure must not award cards/tokens: %+v", p)
		}
	}
	if failed.Turn.HostPlayback == nil || failed.Turn.HostPlayback.TurnID != r.Turn.ID {
		t.Fatalf("expected hostPlayback for new turn, got %+v", failed.Turn.HostPlayback)
	}

	// Exhausting the deck on playback failure ends the game by deck rules.
	r.Deck = []Track{}
	ended, err := engine.MarkPlaybackFailed(PlaybackInput{
		Code: created.Code, PlayerID: created.PlayerID, TurnID: r.Turn.ID, ListenIndex: 1, HostVerified: true,
	})
	if err != nil {
		t.Fatalf("MarkPlaybackFailed deck exhaustion error: %v", err)
	}
	if ended.Phase != PhaseEnded || ended.Turn != nil || ended.EndReason == nil || *ended.EndReason != "deck_exhausted" {
		t.Fatalf("expected deck_exhausted end, got phase=%q turn=%+v reason=%v", ended.Phase, ended.Turn, ended.EndReason)
	}
	if len(ended.WinnerIDs) == 0 {
		t.Fatal("expected winner(s) on deck exhaustion")
	}
}

func TestPlaybackTargetAndDeviceValidation(t *testing.T) {
	engine, _ := newTestEngine(24)
	timer := 45
	created := createRoomForTest(t, engine, &timer)
	joined := joinForTest(t, engine, created.Code, "Bob")
	startGameForTest(t, engine, created.Code, created.PlayerID, joined.PlayerID)
	r := engine.rooms[created.Code]

	if _, err := engine.HostPlaybackDevice(created.Code, created.PlayerID); err == nil {
		t.Fatal("expected error when no device is registered")
	} else {
		assertGameErrorCode(t, err, "playback_failed")
	}
	if _, err := engine.HostPlaybackDevice(created.Code, joined.PlayerID); err == nil {
		t.Fatal("expected error for guest device lookup")
	} else {
		assertGameErrorCode(t, err, "host_only")
	}
	if err := engine.RegisterDevice(created.Code, created.PlayerID, " dev-42 "); err != nil {
		t.Fatalf("RegisterDevice error: %v", err)
	}
	if device, err := engine.HostPlaybackDevice(created.Code, created.PlayerID); err != nil || device != "dev-42" {
		t.Fatalf("HostPlaybackDevice = %q, err=%v", device, err)
	}
	target, err := engine.PlaybackTarget(created.Code, r.Turn.ID, 1)
	if err != nil {
		t.Fatalf("PlaybackTarget error: %v", err)
	}
	if target.TrackURI != r.Turn.Track.URI || target.PositionMs != 0 || target.DurationMs != 10_000 {
		t.Fatalf("unexpected playback target: %+v", target)
	}
	if _, err := engine.PlaybackTarget(created.Code, "nope", 1); err == nil {
		t.Fatal("expected wrong turn id to fail")
	} else {
		assertGameErrorCode(t, err, "invalid_phase")
	}
	if _, err := engine.PlaybackTarget(created.Code, r.Turn.ID, 2); err == nil {
		t.Fatal("expected wrong listen index to fail")
	} else {
		assertGameErrorCode(t, err, "invalid_phase")
	}

	// Clear device by registering empty string.
	if err := engine.RegisterDevice(created.Code, created.PlayerID, ""); err != nil {
		t.Fatalf("clear device error: %v", err)
	}
	if _, err := engine.HostPlaybackDevice(created.Code, created.PlayerID); err == nil {
		t.Fatal("expected error after clearing device")
	}

	// Reveal JSON exposes album/artwork but never the track URI.
	if err := engine.RegisterDevice(created.Code, created.PlayerID, "dev-42"); err != nil {
		t.Fatalf("RegisterDevice error: %v", err)
	}
	activeID := r.TurnOrder[r.ActiveIndex]
	if _, err := engine.MoveToPlace(RoomActionInput{Code: created.Code, PlayerID: activeID}); err != nil {
		t.Fatalf("MoveToPlace error: %v", err)
	}
	placed, err := engine.SubmitPlacement(SubmitPlacementInput{Code: created.Code, PlayerID: activeID, GapIndex: 0})
	if err != nil {
		t.Fatalf("SubmitPlacement error: %v", err)
	}
	if placed.Reveal == nil || placed.Reveal.Track.Album == "" || placed.Reveal.Track.ArtworkURL == "" {
		t.Fatalf("expected reveal artwork/album, got %+v", placed.Reveal)
	}
	raw, _ := json.Marshal(placed)
	if strings.Contains(string(raw), "spotify:track:") || strings.Contains(string(raw), "trackUri") {
		t.Fatalf("reveal leaked track URI: %s", raw)
	}
}

func TestMoveToPlaceAndBackToLobbyStopPlayback(t *testing.T) {
	originalNow := nowMS
	now := int64(1_700_000_000_000)
	nowMS = func() int64 { return now }
	defer func() { nowMS = originalNow }()

	engine, provider := newTestEngine(24)
	timer := 45
	created := createRoomForTest(t, engine, &timer)
	joined := joinForTest(t, engine, created.Code, "Bob")
	startGameForTest(t, engine, created.Code, created.PlayerID, joined.PlayerID)
	r := engine.rooms[created.Code]
	if err := engine.RegisterDevice(created.Code, created.PlayerID, "host-device"); err != nil {
		t.Fatalf("RegisterDevice error: %v", err)
	}
	activeID := r.TurnOrder[r.ActiveIndex]
	if _, err := engine.MoveToPlace(RoomActionInput{Code: created.Code, PlayerID: activeID}); err != nil {
		t.Fatalf("MoveToPlace error: %v", err)
	}
	select {
	case stop := <-provider.stopCh:
		if stop != "host-user|host-device" {
			t.Fatalf("unexpected stop call %q", stop)
		}
	case <-time.After(time.Second):
		t.Fatal("expected server-side pause on move-to-place")
	}

	// Back to lobby also stops playback and preserves the registered device.
	if r.Phase != PhasePlace {
		t.Fatalf("expected place phase, got %q", r.Phase)
	}
	if _, err := engine.BackToLobby(RoomActionInput{Code: created.Code, PlayerID: created.PlayerID, HostVerified: true}); err != nil {
		t.Fatalf("BackToLobby error: %v", err)
	}
	select {
	case stop := <-provider.stopCh:
		if stop != "host-user|host-device" {
			t.Fatalf("unexpected stop call %q", stop)
		}
	case <-time.After(time.Second):
		t.Fatal("expected server-side pause on back-to-lobby")
	}
	if r.HostDeviceID != "host-device" {
		t.Fatalf("back-to-lobby should preserve HostDeviceID, got %q", r.HostDeviceID)
	}
	_ = now
}
