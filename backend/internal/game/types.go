package game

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

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return e.Message
}

func newError(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

type Track struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Year        int    `json:"year"`
	DurationSec int    `json:"durationSec"`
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

type TurnView struct {
	ListenIndex       int                 `json:"listenIndex"`
	MaxListens        int                 `json:"maxListens"`
	ListenEndsAt      int64               `json:"listenEndsAt"`
	TimerDeadline     *int64              `json:"timerDeadline"`
	ClipDurationSec   int                 `json:"clipDurationSec"`
	PlacementGap      *int                `json:"placementGap"`
	Challenges        []TurnChallengeView `json:"challenges"`
	DeclinedPlayerIDs []string            `json:"declinedPlayerIds"`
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
	Nickname string           `json:"nickname"`
	Config   CreateRoomConfig `json:"config"`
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
	Code     string `json:"code"`
	PlayerID string `json:"playerId"`
}

type SubmitPlacementInput struct {
	Code     string `json:"code"`
	PlayerID string `json:"playerId"`
	GapIndex int    `json:"gapIndex"`
	Guess    string `json:"guess"`
}

type BuyCardResult struct {
	Card     TimelineCard `json:"card"`
	Snapshot RoomSnapshot `json:"snapshot"`
}
