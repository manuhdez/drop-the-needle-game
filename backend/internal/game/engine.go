package game

import (
	"crypto/rand"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	maxPlayers      = 10
	startingTokens  = 2
	maxTokens       = 5
	maxListens      = 3
	clipDurationSec = 10
)

var playlistPattern = regexp.MustCompile(`spotify\.com/playlist/|spotify:playlist:`)

type Engine struct {
	mu    sync.Mutex
	rooms map[string]*room
}

func NewEngine() *Engine {
	return &Engine{rooms: map[string]*room{}}
}

type player struct {
	ID        string
	Nickname  string
	IsHost    bool
	IsBot     bool
	Competing bool
	Seat      int
	Tokens    int
	Timeline  []TimelineCard
	Ready     bool
}

type placement struct {
	GapIndex  int
	Correct   bool
	NameBonus bool
}

type turn struct {
	Track         Track
	ListenIndex   int
	ListenEndsAt  int64
	TimerDeadline *int64
	Placement     *placement
}

type room struct {
	Code             string
	HostID           string
	Config           GameConfig
	Phase            RoomPhase
	Players          []*player
	TurnOrder        []string
	ActiveIndex      int
	TurnNumber       int
	Deck             []Track
	Turn             *turn
	RevealState      *RevealView
	PendingWinnerIDs []string
	WinnerIDs        []string
	EndReason        *string
	LastActivity     int64
}

func nowMS() int64 {
	return time.Now().UnixMilli()
}

func randomFromAlphabet(alphabet string, length int) string {
	out := make([]byte, length)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			out[i] = alphabet[i%len(alphabet)]
			continue
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out)
}

func randomCode(existing map[string]*room) string {
	for {
		code := randomFromAlphabet(RoomCodeAlphabet, 5)
		if _, ok := existing[code]; !ok {
			return code
		}
	}
}

func uid(prefix string) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	return prefix + "_" + randomFromAlphabet(alphabet, 9)
}

func shuffle[T any](items []T) []T {
	arr := append([]T(nil), items...)
	for i := len(arr) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		j := 0
		if err == nil {
			j = int(n.Int64())
		}
		arr[i], arr[j] = arr[j], arr[i]
	}
	return arr
}

func normalize(value string) string {
	decomposed := norm.NFD.String(value)
	var b strings.Builder
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		lr := unicode.ToLower(r)
		if (lr >= 'a' && lr <= 'z') || (lr >= '0' && lr <= '9') {
			b.WriteRune(lr)
		} else {
			b.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func guessMatches(guess string, track Track) bool {
	if guess == "" {
		return false
	}
	normalized := normalize(guess)
	if normalized == "" {
		return false
	}
	return strings.Contains(normalized, normalize(track.Title)) &&
		strings.Contains(normalized, normalize(track.Artist))
}

func validateNickname(nickname string) (string, error) {
	trimmed := strings.TrimSpace(nickname)
	length := len([]rune(trimmed))
	if length < 2 || length > 16 {
		return "", newError("invalid_nickname", "Nicknames must be 2–16 characters.")
	}
	return trimmed, nil
}

func canonicalPlaylistURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if idx := strings.Index(trimmed, "?"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	return strings.TrimRight(trimmed, "/")
}

func playlistNameFromURL(url string) string {
	if !playlistPattern.MatchString(url) {
		return ""
	}
	canonical := canonicalPlaylistURL(url)
	for _, playlist := range DefaultPlaylists {
		if canonical == canonicalPlaylistURL(playlist.URL) {
			return playlist.Name
		}
	}
	return "Indie & Synth Classics"
}

func DefaultPlaylistsCopy() []DefaultPlaylist {
	out := make([]DefaultPlaylist, len(DefaultPlaylists))
	copy(out, DefaultPlaylists)
	return out
}

func isCorrectGap(timeline []TimelineCard, gapIndex, year int) bool {
	if gapIndex < 0 || gapIndex > len(timeline) {
		return false
	}
	hasLeft := gapIndex > 0
	hasRight := gapIndex < len(timeline)
	if hasLeft && timeline[gapIndex-1].Year > year {
		return false
	}
	if hasRight && year > timeline[gapIndex].Year {
		return false
	}
	return true
}

func canonicalCorrectGap(timeline []TimelineCard, year int) int {
	for gap := 0; gap <= len(timeline); gap++ {
		if isCorrectGap(timeline, gap, year) {
			return gap
		}
	}
	return 0
}

func (r *room) getPlayer(playerID string) (*player, error) {
	for _, p := range r.Players {
		if p.ID == playerID {
			return p, nil
		}
	}
	return nil, newError("player_not_found", "You are not part of this room.")
}

func (r *room) playerByID(playerID string) *player {
	for _, p := range r.Players {
		if p.ID == playerID {
			return p
		}
	}
	return nil
}

func (r *room) playerName(playerID string) string {
	if p := r.playerByID(playerID); p != nil {
		return p.Nickname
	}
	return "Player"
}

func (r *room) competingPlayers() []*player {
	out := make([]*player, 0, len(r.TurnOrder))
	for _, id := range r.TurnOrder {
		if p := r.playerByID(id); p != nil {
			out = append(out, p)
		}
	}
	return out
}

func clearRoundHighlights(r *room) {
	for _, p := range r.Players {
		for i := range p.Timeline {
			p.Timeline[i].AddedThisRound = false
		}
	}
}

func insertCard(p *player, track Track, isStarting bool) TimelineCard {
	card := TimelineCard{
		ID:             uid("card"),
		Year:           track.Year,
		Title:          track.Title,
		Artist:         track.Artist,
		IsStarting:     isStarting,
		AddedThisRound: !isStarting,
	}
	p.Timeline = append(p.Timeline, card)
	sort.SliceStable(p.Timeline, func(i, j int) bool {
		return p.Timeline[i].Year < p.Timeline[j].Year
	})
	return card
}

func dealStartingCards(r *room) {
	deck := shuffle(defaultTracks)
	usedYears := map[int]bool{}
	for _, p := range r.Players {
		p.Timeline = []TimelineCard{}
		p.Tokens = startingTokens
		if !p.Competing {
			continue
		}
		index := -1
		for i, t := range deck {
			if !usedYears[t.Year] {
				index = i
				break
			}
		}
		if index == -1 {
			index = 0
		}
		if len(deck) == 0 {
			continue
		}
		track := deck[index]
		deck = append(deck[:index], deck[index+1:]...)
		usedYears[track.Year] = true
		insertCard(p, track, true)
	}
	r.Deck = deck
	r.Turn = nil
	r.RevealState = nil
	r.WinnerIDs = []string{}
	r.PendingWinnerIDs = []string{}
	r.EndReason = nil
	r.TurnNumber = 1

	order := make([]*player, 0, len(r.Players))
	for _, p := range r.Players {
		if p.Competing {
			order = append(order, p)
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		yearA, yearB := 0, 0
		if len(order[i].Timeline) > 0 {
			yearA = order[i].Timeline[0].Year
		}
		if len(order[j].Timeline) > 0 {
			yearB = order[j].Timeline[0].Year
		}
		if yearA != yearB {
			return yearA < yearB
		}
		return order[i].Seat < order[j].Seat
	})
	r.TurnOrder = make([]string, 0, len(order))
	for _, p := range order {
		r.TurnOrder = append(r.TurnOrder, p.ID)
	}
	r.ActiveIndex = 0

	for _, p := range r.Players {
		p.Ready = p.IsBot
	}
}

func endGameByDeck(r *room) {
	players := r.competingPlayers()
	maxCards := 0
	for _, p := range players {
		if len(p.Timeline) > maxCards {
			maxCards = len(p.Timeline)
		}
	}
	winners := make([]string, 0)
	for _, p := range players {
		if len(p.Timeline) == maxCards {
			winners = append(winners, p.ID)
		}
	}
	r.WinnerIDs = winners
	reason := "deck_exhausted"
	r.EndReason = &reason
	r.Phase = PhaseEnded
	r.Turn = nil
}

func (r *room) startTurn() {
	if len(r.Deck) == 0 {
		endGameByDeck(r)
		return
	}
	track := r.Deck[0]
	r.Deck = r.Deck[1:]
	now := nowMS()
	clearRoundHighlights(r)
	var timerDeadline *int64
	if r.Config.PlacementTimerSec != nil {
		deadline := now + int64(*r.Config.PlacementTimerSec)*1000
		timerDeadline = &deadline
	}
	r.Turn = &turn{
		Track:         track,
		ListenIndex:   1,
		ListenEndsAt:  now + clipDurationSec*1000,
		TimerDeadline: timerDeadline,
	}
	r.Phase = PhaseListen
	r.RevealState = nil
	r.LastActivity = now
}

func (r *room) finalizeReveal(timeout bool) {
	t := r.Turn
	if t == nil || len(r.TurnOrder) == 0 {
		return
	}
	activeID := r.TurnOrder[r.ActiveIndex%len(r.TurnOrder)]
	active := r.playerByID(activeID)
	if active == nil {
		return
	}
	track := t.Track
	var pl *placement
	if t.Placement != nil {
		copied := *t.Placement
		pl = &copied
	}
	activeCorrect := !timeout && pl != nil && pl.Correct
	correctGap := canonicalCorrectGap(active.Timeline, track.Year)

	clearRoundHighlights(r)

	outcome := "missed"
	var insertedCardID *string

	if activeCorrect {
		card := insertCard(active, track, false)
		id := card.ID
		insertedCardID = &id
		outcome = "kept"
	} else if timeout {
		outcome = "timeout"
	}

	var chosenGap *int
	if pl != nil {
		gapVal := pl.GapIndex
		chosenGap = &gapVal
	}
	nameBonus := pl != nil && pl.NameBonus

	r.RevealState = &RevealView{
		Track:               track,
		ActivePlayerID:      active.ID,
		ActiveNickname:      active.Nickname,
		ActiveCorrect:       activeCorrect,
		ChosenGap:           chosenGap,
		CorrectGap:          correctGap,
		Outcome:             outcome,
		NameBonus:           nameBonus,
		ChallengerID:        nil,
		ChallengerNickname:  nil,
		ChallengerGap:       nil,
		ChallengerCorrect:   false,
		ActiveCardCount:     len(active.Timeline),
		ChallengerCardCount: nil,
		InsertedCardID:      insertedCardID,
		StolenIntoPlayerID:  nil,
	}

	pendingWinners := make([]string, 0)
	if len(active.Timeline) >= r.Config.TargetCards {
		pendingWinners = append(pendingWinners, active.ID)
	}
	r.PendingWinnerIDs = pendingWinners
	r.Turn = nil
	r.Phase = PhaseReveal
	r.LastActivity = nowMS()
}

func (r *room) tick() {
	now := nowMS()
	if (r.Phase == PhaseListen || r.Phase == PhasePlace) && r.Turn != nil && r.Turn.TimerDeadline != nil && now >= *r.Turn.TimerDeadline {
		r.finalizeReveal(true)
	}
}

func toPlayerView(p *player) PlayerView {
	timeline := make([]TimelineCard, len(p.Timeline))
	copy(timeline, p.Timeline)
	return PlayerView{
		ID:        p.ID,
		Nickname:  p.Nickname,
		IsHost:    p.IsHost,
		IsBot:     p.IsBot,
		Competing: p.Competing,
		Seat:      p.Seat,
		Tokens:    p.Tokens,
		Timeline:  timeline,
		Ready:     p.Ready,
	}
}

func (r *room) snapshot(viewerID *string) RoomSnapshot {
	var activePlayerID *string
	if len(r.TurnOrder) > 0 && r.Phase != PhaseEnded && r.Phase != PhaseLobby {
		id := r.TurnOrder[r.ActiveIndex%len(r.TurnOrder)]
		activePlayerID = &id
	}

	players := make([]PlayerView, 0, len(r.Players))
	for _, p := range r.Players {
		players = append(players, toPlayerView(p))
	}
	turnOrder := make([]string, len(r.TurnOrder))
	copy(turnOrder, r.TurnOrder)
	winnerIDs := make([]string, len(r.WinnerIDs))
	copy(winnerIDs, r.WinnerIDs)

	var turnView *TurnView
	if r.Turn != nil {
		var placementGap *int
		if r.Turn.Placement != nil {
			gap := r.Turn.Placement.GapIndex
			placementGap = &gap
		}
		var timerDeadline *int64
		if r.Turn.TimerDeadline != nil {
			deadline := *r.Turn.TimerDeadline
			timerDeadline = &deadline
		}
		turnView = &TurnView{
			ListenIndex:       r.Turn.ListenIndex,
			MaxListens:        maxListens,
			ListenEndsAt:      r.Turn.ListenEndsAt,
			TimerDeadline:     timerDeadline,
			ClipDurationSec:   clipDurationSec,
			PlacementGap:      placementGap,
			Challenges:        []TurnChallengeView{},
			DeclinedPlayerIDs: []string{},
		}
	}

	var reveal *RevealView
	if r.RevealState != nil {
		copied := *r.RevealState
		reveal = &copied
	}

	return RoomSnapshot{
		Code:           r.Code,
		Phase:          r.Phase,
		Config:         r.Config,
		HostID:         r.HostID,
		ViewerID:       viewerID,
		ServerNow:      nowMS(),
		Players:        players,
		TurnOrder:      turnOrder,
		ActivePlayerID: activePlayerID,
		TurnNumber:     r.TurnNumber,
		DeckSize:       len(r.Deck),
		Turn:           turnView,
		Reveal:         reveal,
		WinnerIDs:      winnerIDs,
		EndReason:      r.EndReason,
	}
}

func (e *Engine) getRoomLocked(code string) (*room, error) {
	normalizedCode := strings.ToUpper(strings.TrimSpace(code))
	r, ok := e.rooms[normalizedCode]
	if !ok {
		return nil, newError("room_not_found", "That room code does not exist.")
	}
	return r, nil
}

func copyPtr[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func (e *Engine) CreateRoom(input CreateRoomInput) (CreateRoomResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	nickname, err := validateNickname(input.Nickname)
	if err != nil {
		return CreateRoomResult{}, err
	}
	playlistName := playlistNameFromURL(input.Config.PlaylistURL)
	if playlistName == "" {
		return CreateRoomResult{}, newError("invalid_playlist", "Paste a public Spotify playlist link to continue.")
	}
	code := randomCode(e.rooms)
	host := &player{
		ID:        uid("p"),
		Nickname:  nickname,
		IsHost:    true,
		IsBot:     false,
		Competing: input.Config.PlayMode != PlayModeDJOnly,
		Seat:      0,
		Tokens:    startingTokens,
		Timeline:  []TimelineCard{},
	}
	players := []*player{host}
	config := GameConfig{
		TargetCards:       input.Config.TargetCards,
		PlacementTimerSec: copyPtr(input.Config.PlacementTimerSec),
		PlayMode:          input.Config.PlayMode,
		GameMode:          input.Config.GameMode,
		PlaylistName:      playlistName,
		PlaylistURL:       input.Config.PlaylistURL,
		DeckSize:          len(defaultTracks),
	}
	r := &room{
		Code:         code,
		HostID:       host.ID,
		Config:       config,
		Phase:        PhaseLobby,
		Players:      players,
		TurnOrder:    []string{},
		TurnNumber:   1,
		Deck:         []Track{},
		LastActivity: nowMS(),
	}
	e.rooms[code] = r
	return CreateRoomResult{Code: code, PlayerID: host.ID}, nil
}

func (e *Engine) JoinRoom(input JoinRoomInput) (JoinRoomResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	r, err := e.getRoomLocked(input.Code)
	if err != nil {
		return JoinRoomResult{}, err
	}
	if r.Phase != PhaseLobby {
		return JoinRoomResult{}, newError("game_in_progress", "That game has already started.")
	}
	nickname, err := validateNickname(input.Nickname)
	if err != nil {
		return JoinRoomResult{}, err
	}
	for _, p := range r.Players {
		if strings.EqualFold(p.Nickname, nickname) {
			return JoinRoomResult{}, newError("nickname_taken", "That nickname is already taken in this room.")
		}
	}
	competingCount := 0
	for _, p := range r.Players {
		if p.Competing {
			competingCount++
		}
	}
	if competingCount >= maxPlayers {
		return JoinRoomResult{}, newError("room_full", "This room is full.")
	}
	p := &player{
		ID:        uid("p"),
		Nickname:  nickname,
		Competing: true,
		Seat:      len(r.Players),
		Tokens:    startingTokens,
		Timeline:  []TimelineCard{},
	}
	r.Players = append(r.Players, p)
	r.LastActivity = nowMS()
	return JoinRoomResult{Code: r.Code, PlayerID: p.ID}, nil
}

func (e *Engine) GetRoom(code string, viewerID *string) (RoomSnapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	r, err := e.getRoomLocked(code)
	if err != nil {
		return RoomSnapshot{}, err
	}
	r.tick()
	return r.snapshot(copyPtr(viewerID)), nil
}

func (e *Engine) mutate(code string, playerID string, fn func(r *room, p *player) error) (RoomSnapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	r, err := e.getRoomLocked(code)
	if err != nil {
		return RoomSnapshot{}, err
	}
	r.tick()
	p, err := r.getPlayer(playerID)
	if err != nil {
		return RoomSnapshot{}, err
	}
	if err := fn(r, p); err != nil {
		return RoomSnapshot{}, err
	}
	r.LastActivity = nowMS()
	viewerID := p.ID
	return r.snapshot(&viewerID), nil
}

func (e *Engine) StartGame(input RoomActionInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if !p.IsHost {
			return newError("host_only", "Only the host can start the game.")
		}
		if r.Phase != PhaseLobby {
			return newError("invalid_phase", "The game already started.")
		}
		competing := 0
		for _, pl := range r.Players {
			if pl.Competing {
				competing++
			}
		}
		if competing < 2 {
			return newError("not_enough_players", "At least 2 competing players are needed.")
		}
		dealStartingCards(r)
		r.Phase = PhaseStarting
		return nil
	})
}

func (e *Engine) ReadyPlayer(input RoomActionInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if r.Phase != PhaseStarting {
			return newError("invalid_phase", "Not in the deal phase.")
		}
		if !p.Competing {
			return newError("not_competing", "You are not playing in this game.")
		}
		p.Ready = true
		everyoneReady := true
		for _, pl := range r.competingPlayers() {
			if !pl.Ready {
				everyoneReady = false
				break
			}
		}
		if everyoneReady {
			r.startTurn()
		}
		return nil
	})
}

func (e *Engine) MoveToPlace(input RoomActionInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if r.Phase != PhaseListen {
			return newError("invalid_phase", "Not in listening phase.")
		}
		if len(r.TurnOrder) == 0 || r.TurnOrder[r.ActiveIndex%len(r.TurnOrder)] != p.ID {
			return newError("not_active_player", "It is not your turn.")
		}
		r.Phase = PhasePlace
		return nil
	})
}

func (e *Engine) SubmitPlacement(input SubmitPlacementInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if r.Phase != PhasePlace || r.Turn == nil {
			return newError("invalid_phase", "Not in placing phase.")
		}
		if len(r.TurnOrder) == 0 || r.TurnOrder[r.ActiveIndex%len(r.TurnOrder)] != p.ID {
			return newError("not_active_player", "It is not your turn.")
		}
		if input.GapIndex < 0 || input.GapIndex > len(p.Timeline) {
			return newError("invalid_gap", "Pick a valid gap in your timeline.")
		}
		correct := isCorrectGap(p.Timeline, input.GapIndex, r.Turn.Track.Year)
		nameBonus := guessMatches(input.Guess, r.Turn.Track)
		if nameBonus {
			p.Tokens = min(maxTokens, p.Tokens+1)
		}
		r.Turn.Placement = &placement{
			GapIndex:  input.GapIndex,
			Correct:   correct,
			NameBonus: nameBonus,
		}
		r.finalizeReveal(false)
		return nil
	})
}

func (e *Engine) AdvanceFromReveal(input RoomActionInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if !p.IsHost {
			return newError("host_only", "Only the host can advance from the reveal.")
		}
		if r.Phase != PhaseReveal {
			return newError("invalid_phase", "No reveal on screen.")
		}
		if len(r.PendingWinnerIDs) > 0 {
			r.WinnerIDs = append([]string(nil), r.PendingWinnerIDs...)
			r.PendingWinnerIDs = []string{}
			reason := "target"
			r.EndReason = &reason
			r.Phase = PhaseEnded
		} else {
			r.Phase = PhaseStandings
		}
		return nil
	})
}

func (e *Engine) NextTurn(input RoomActionInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if !p.IsHost {
			return newError("host_only", "Only the host can start the next turn.")
		}
		if r.Phase != PhaseStandings {
			return newError("invalid_phase", "Not between turns.")
		}
		if len(r.PendingWinnerIDs) > 0 {
			r.WinnerIDs = append([]string(nil), r.PendingWinnerIDs...)
			r.PendingWinnerIDs = []string{}
			reason := "target"
			r.EndReason = &reason
			r.Phase = PhaseEnded
		} else if len(r.Deck) == 0 {
			endGameByDeck(r)
		} else {
			if len(r.TurnOrder) == 0 {
				return newError("invalid_phase", "No players in turn order.")
			}
			r.ActiveIndex = (r.ActiveIndex + 1) % len(r.TurnOrder)
			r.TurnNumber++
			r.startTurn()
		}
		return nil
	})
}

func (e *Engine) SkipSong(input RoomActionInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if r.Phase != PhaseListen || r.Turn == nil {
			return newError("invalid_phase", "You can only skip while listening.")
		}
		if len(r.TurnOrder) == 0 || r.TurnOrder[r.ActiveIndex%len(r.TurnOrder)] != p.ID {
			return newError("not_active_player", "It is not your turn.")
		}
		if p.Tokens < 1 {
			return newError("no_tokens", "You need a token to skip.")
		}
		if len(r.Deck) == 0 {
			return newError("deck_empty", "No songs left in the deck.")
		}
		p.Tokens--
		track := r.Deck[0]
		r.Deck = r.Deck[1:]
		now := nowMS()
		r.Turn.Track = track
		r.Turn.ListenIndex = 1
		r.Turn.ListenEndsAt = now + clipDurationSec*1000
		if r.Config.PlacementTimerSec != nil {
			deadline := now + int64(*r.Config.PlacementTimerSec)*1000
			r.Turn.TimerDeadline = &deadline
		} else {
			r.Turn.TimerDeadline = nil
		}
		return nil
	})
}

func (e *Engine) BuyCard(input RoomActionInput) (BuyCardResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	r, err := e.getRoomLocked(input.Code)
	if err != nil {
		return BuyCardResult{}, err
	}
	r.tick()
	p, err := r.getPlayer(input.PlayerID)
	if err != nil {
		return BuyCardResult{}, err
	}
	if !p.Competing {
		return BuyCardResult{}, newError("not_competing", "Only players can buy cards.")
	}
	allowed := r.Phase == PhaseListen || r.Phase == PhasePlace ||
		r.Phase == PhaseStandings || r.Phase == PhaseReveal
	if !allowed {
		return BuyCardResult{}, newError("invalid_phase", "Cards cannot be bought right now.")
	}
	if p.Tokens < 3 {
		return BuyCardResult{}, newError("no_tokens", "You need 3 tokens to buy a card.")
	}
	if len(r.Deck) == 0 {
		return BuyCardResult{}, newError("deck_empty", "No songs left in the deck.")
	}
	p.Tokens -= 3
	track := r.Deck[0]
	r.Deck = r.Deck[1:]
	clearRoundHighlights(r)
	card := insertCard(p, track, false)
	if len(p.Timeline) >= r.Config.TargetCards {
		r.WinnerIDs = []string{p.ID}
		reason := "target"
		r.EndReason = &reason
		r.Phase = PhaseEnded
		r.Turn = nil
	}
	r.LastActivity = nowMS()
	viewerID := p.ID
	return BuyCardResult{Card: card, Snapshot: r.snapshot(&viewerID)}, nil
}

func (e *Engine) PlayAgain(input RoomActionInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if !p.IsHost {
			return newError("host_only", "Only the host can restart.")
		}
		if r.Phase != PhaseEnded {
			return newError("invalid_phase", "The game is still running.")
		}
		dealStartingCards(r)
		r.Phase = PhaseStarting
		return nil
	})
}

func (e *Engine) BackToLobby(input RoomActionInput) (RoomSnapshot, error) {
	return e.mutate(input.Code, input.PlayerID, func(r *room, p *player) error {
		if !p.IsHost {
			return newError("host_only", "Only the host can return to lobby.")
		}
		r.Phase = PhaseLobby
		r.Turn = nil
		r.RevealState = nil
		r.WinnerIDs = []string{}
		r.PendingWinnerIDs = []string{}
		r.EndReason = nil
		r.TurnOrder = []string{}
		r.ActiveIndex = 0
		r.TurnNumber = 1
		r.Deck = []Track{}
		for _, pl := range r.Players {
			pl.Timeline = []TimelineCard{}
			pl.Tokens = startingTokens
			pl.Ready = pl.IsBot
		}
		return nil
	})
}

func (e *Engine) LeaveRoom(input RoomActionInput) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	r, err := e.getRoomLocked(input.Code)
	if err != nil {
		return err
	}
	p, err := r.getPlayer(input.PlayerID)
	if err != nil {
		return err
	}
	if p.IsHost {
		delete(e.rooms, r.Code)
		return nil
	}
	players := make([]*player, 0, len(r.Players)-1)
	for _, pl := range r.Players {
		if pl.ID != p.ID {
			players = append(players, pl)
		}
	}
	r.Players = players
	turnOrder := make([]string, 0, len(r.TurnOrder))
	for _, id := range r.TurnOrder {
		if id != p.ID {
			turnOrder = append(turnOrder, id)
		}
	}
	r.TurnOrder = turnOrder
	if r.Phase != PhaseLobby && r.Phase != PhaseEnded {
		remaining := r.competingPlayers()
		if len(remaining) < 2 && len(remaining) > 0 {
			r.WinnerIDs = []string{remaining[0].ID}
			reason := "target"
			r.EndReason = &reason
			r.Phase = PhaseEnded
			r.Turn = nil
		} else if len(r.TurnOrder) > 0 {
			r.ActiveIndex = r.ActiveIndex % len(r.TurnOrder)
		}
	}
	r.LastActivity = nowMS()
	return nil
}
