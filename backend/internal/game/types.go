package game

import "context"

type PlayMode string

const (
	PlayModeHostPlays PlayMode = "host_plays"
	PlayModeDJOnly    PlayMode = "dj_only"
)

type GameMode string

const (
	GameModeOriginal GameMode = "original"
	GameModePro      GameMode = "pro"
	GameModeExpert   GameMode = "expert"
	GameModeCoop     GameMode = "coop"
)

type RoomPhase string

const (
	PhaseLobby     RoomPhase = "lobby"
	PhaseStarting  RoomPhase = "starting"
	PhaseListen    RoomPhase = "listen"
	PhasePlace     RoomPhase = "place"
	PhaseReveal    RoomPhase = "reveal"
	PhaseStandings RoomPhase = "standings"
	PhaseEnded     RoomPhase = "ended"
)

const RoomCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

type ListenStatus string

const (
	ListenPending ListenStatus = "pending"
	ListenPlaying ListenStatus = "playing"
	ListenEnded   ListenStatus = "ended"
)

type Error struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	RetryAfter int    `json:"retryAfter,omitempty"`
}

func (e *Error) Error() string {
	return e.Message
}

func NewError(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

func newError(code, message string) *Error {
	return NewError(code, message)
}

type Track struct {
	ID         string `json:"id"`
	URI        string `json:"-"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album,omitempty"`
	Year       int    `json:"year"`
	DurationMs int    `json:"durationMs"`
	ArtworkURL string `json:"artworkUrl,omitempty"`
}

type PlaylistSnapshot struct {
	ID            string  `json:"id"`
	URL           string  `json:"url,omitempty"`
	Name          string  `json:"name"`
	Description   string  `json:"description,omitempty"`
	ImageURL      string  `json:"imageUrl,omitempty"`
	TotalTracks   int     `json:"totalTracks"`
	PlayableCount int     `json:"playableCount"`
	Tracks        []Track `json:"-"`
}

type PlaylistProvider interface {
	FetchPlaylist(ctx context.Context, rawURL string) (PlaylistSnapshot, error)
}

// PlaybackStopper is an optional capability a PlaylistProvider can implement so
// the engine can ask the Spotify service to pause the host device when a turn
// ends, even if the host browser's local stop timer does not fire.
type PlaybackStopper interface {
	StopHostPlayback(hostSpotifyUserID, deviceID string)
}

type TimelineCard struct {
	ID             string `json:"id"`
	Year           int    `json:"year"`
	Title          string `json:"title"`
	Artist         string `json:"artist"`
	IsStarting     bool   `json:"isStarting"`
	AddedThisRound bool   `json:"addedThisRound"`
}

type GameConfig struct {
	TargetCards       int      `json:"targetCards"`
	PlacementTimerSec *int     `json:"placementTimerSec"`
	PlayMode          PlayMode `json:"playMode"`
	GameMode          GameMode `json:"gameMode"`
	PlaylistName      string   `json:"playlistName"`
	PlaylistURL       string   `json:"playlistUrl"`
	PlaylistImageURL  string   `json:"playlistImageUrl,omitempty"`
	DeckSize          int      `json:"deckSize"`
}

type PlayerView struct {
	ID        string         `json:"id"`
	Nickname  string         `json:"nickname"`
	IsHost    bool           `json:"isHost"`
	IsBot     bool           `json:"isBot"`
	Competing bool           `json:"competing"`
	Seat      int            `json:"seat"`
	Tokens    int            `json:"tokens"`
	Timeline  []TimelineCard `json:"timeline"`
	Ready     bool           `json:"ready"`
}

type TurnChallengeView struct {
	PlayerID string `json:"playerId"`
	Nickname string `json:"nickname"`
	GapIndex int    `json:"gapIndex"`
}

type HostPlaybackView struct {
	TurnID       string       `json:"turnId"`
	ListenIndex  int          `json:"listenIndex"`
	TrackURI     string       `json:"trackUri"`
	PositionMs   int          `json:"positionMs"`
	DurationMs   int          `json:"durationMs"`
	ListenStatus ListenStatus `json:"listenStatus"`
	ListenEndsAt int64        `json:"listenEndsAt"`
}

type TurnView struct {
	ID                string              `json:"id"`
	ListenIndex       int                 `json:"listenIndex"`
	MaxListens        int                 `json:"maxListens"`
	ListenStatus      ListenStatus        `json:"listenStatus"`
	ListenEndsAt      int64               `json:"listenEndsAt"`
	TimerDeadline     *int64              `json:"timerDeadline"`
	ClipDurationSec   int                 `json:"clipDurationSec"`
	PlacementGap      *int                `json:"placementGap"`
	Challenges        []TurnChallengeView `json:"challenges"`
	DeclinedPlayerIDs []string            `json:"declinedPlayerIds"`
	HostPlayback      *HostPlaybackView   `json:"hostPlayback,omitempty"`
}

type RevealView struct {
	Track               Track   `json:"track"`
	ActivePlayerID      string  `json:"activePlayerId"`
	ActiveNickname      string  `json:"activeNickname"`
	ActiveCorrect       bool    `json:"activeCorrect"`
	ChosenGap           *int    `json:"chosenGap"`
	CorrectGap          int     `json:"correctGap"`
	Outcome             string  `json:"outcome"`
	NameBonus           bool    `json:"nameBonus"`
	ChallengerID        *string `json:"challengerId"`
	ChallengerNickname  *string `json:"challengerNickname"`
	ChallengerGap       *int    `json:"challengerGap"`
	ChallengerCorrect   bool    `json:"challengerCorrect"`
	ActiveCardCount     int     `json:"activeCardCount"`
	ChallengerCardCount *int    `json:"challengerCardCount"`
	InsertedCardID      *string `json:"insertedCardId"`
	StolenIntoPlayerID  *string `json:"stolenIntoPlayerId"`
}

type RoomSnapshot struct {
	Code           string       `json:"code"`
	Phase          RoomPhase    `json:"phase"`
	Config         GameConfig   `json:"config"`
	HostID         string       `json:"hostId"`
	ViewerID       *string      `json:"viewerId"`
	ServerNow      int64        `json:"serverNow"`
	Players        []PlayerView `json:"players"`
	TurnOrder      []string     `json:"turnOrder"`
	ActivePlayerID *string      `json:"activePlayerId"`
	TurnNumber     int          `json:"turnNumber"`
	DeckSize       int          `json:"deckSize"`
	Turn           *TurnView    `json:"turn"`
	Reveal         *RevealView  `json:"reveal"`
	WinnerIDs      []string     `json:"winnerIds"`
	EndReason      *string      `json:"endReason"`
}

type CreateRoomConfig struct {
	TargetCards       int      `json:"targetCards"`
	PlacementTimerSec *int     `json:"placementTimerSec"`
	PlayMode          PlayMode `json:"playMode"`
	GameMode          GameMode `json:"gameMode"`
	PlaylistURL       string   `json:"playlistUrl"`
}

type CreateRoomInput struct {
	Nickname          string           `json:"nickname"`
	Config            CreateRoomConfig `json:"config"`
	HostSpotifyUserID string           `json:"-"`
}

type CreateRoomResult struct {
	Code     string `json:"code"`
	PlayerID string `json:"playerId"`
}

type JoinRoomInput struct {
	Code     string `json:"code"`
	Nickname string `json:"nickname"`
}

type JoinRoomResult struct {
	Code     string `json:"code"`
	PlayerID string `json:"playerId"`
}

type RoomActionInput struct {
	Code         string `json:"code"`
	PlayerID     string `json:"playerId"`
	HostVerified bool   `json:"-"`
}

type PlaybackInput struct {
	Code         string `json:"code"`
	PlayerID     string `json:"playerId"`
	TurnID       string `json:"turnId"`
	ListenIndex  int    `json:"listenIndex"`
	DeviceID     string `json:"deviceId,omitempty"`
	HostVerified bool   `json:"-"`
}

type SubmitPlacementInput struct {
	Code         string `json:"code"`
	PlayerID     string `json:"playerId"`
	GapIndex     int    `json:"gapIndex"`
	Guess        string `json:"guess,omitempty"`
	HostVerified bool   `json:"-"`
}

type BuyCardResult struct {
	Card     TimelineCard `json:"card"`
	Snapshot RoomSnapshot `json:"snapshot"`
}
