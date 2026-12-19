package http

import (
	"crypto/subtle"
	"errors"
	stdhttp "net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"drop-the-needle/backend/internal/game"
	"drop-the-needle/backend/internal/spotify"
)

type Server struct {
	engine  *game.Engine
	spotify *spotify.Service
	limiter *rateLimiter
}

func NewServer(engine *game.Engine, spotifyService *spotify.Service) *Server {
	return &Server{engine: engine, spotify: spotifyService, limiter: newRateLimiter()}
}

func (s *Server) Register(e *echo.Echo) {
	if s.spotify != nil {
		cfg := s.spotify.Config()
		e.Use(CORSMiddleware(cfg.WebOrigin))
		// Cross-site cookies are only used for HTTPS deployments. Enforcing the
		// origin guard in local HTTP development would block LAN clients that
		// reach the Vite dev server by IP through the proxy.
		if cfg.CookieSecure {
			e.Use(OriginGuard(cfg.WebOrigin))
		}
	}
	api := e.Group("/api")

	api.GET("/health", func(c echo.Context) error {
		return c.JSON(stdhttp.StatusOK, map[string]string{"status": "ok"})
	})

	api.GET("/playlists/defaults", func(c echo.Context) error {
		return c.JSON(stdhttp.StatusOK, game.DefaultPlaylistsCopy())
	})

	api.GET("/auth/spotify/login", s.spotifyLogin, s.limit("spotify_login", 30, time.Minute))
	api.GET("/auth/spotify/callback", s.spotifyCallback, s.limit("spotify_callback", 60, time.Minute))
	api.GET("/auth/spotify/status", s.spotifyStatus)
	api.POST("/auth/spotify/disconnect", s.spotifyDisconnect)
	api.GET("/auth/spotify/playback-token", s.spotifyPlaybackToken)
	api.POST("/spotify/playlists/inspect", s.inspectPlaylist, s.limit("playlist_inspect", 60, time.Minute))

	api.POST("/rooms", s.createRoom, s.limit("create_room", 30, time.Minute))
	api.POST("/rooms/:code/join", s.joinRoom)
	api.GET("/rooms/:code", s.getRoom)
	api.POST("/rooms/:code/start", s.startGame)
	api.POST("/rooms/:code/ready", s.readyPlayer)
	api.POST("/rooms/:code/move-to-place", s.moveToPlace)
	api.POST("/rooms/:code/placement", s.submitPlacement)
	api.POST("/rooms/:code/advance-from-reveal", s.advanceFromReveal)
	api.POST("/rooms/:code/next-turn", s.nextTurn)
	api.POST("/rooms/:code/skip", s.skipSong)
	api.POST("/rooms/:code/buy", s.buyCard)
	api.POST("/rooms/:code/play-again", s.playAgain)
	api.POST("/rooms/:code/back-to-lobby", s.backToLobby)
	api.POST("/rooms/:code/leave", s.leaveRoom)

	api.POST("/rooms/:code/playback/device", s.registerPlaybackDevice)
	api.POST("/rooms/:code/playback/play", s.playTrack)
	api.POST("/rooms/:code/playback/pause", s.pauseTrack)
	api.POST("/rooms/:code/playback-started", s.playbackStarted)
	api.POST("/rooms/:code/playback-failed", s.playbackFailed)
	api.POST("/rooms/:code/next-listen", s.nextListen)
}

func (s *Server) spotifyLogin(c echo.Context) error {
	if s.spotify == nil || strings.TrimSpace(s.spotify.Config().ClientID) == "" {
		return writeGameError(c, game.NewError("spotify_unavailable", "Spotify is not configured."))
	}
	returnTo := c.QueryParam("returnTo")
	authURL, state := s.spotify.LoginURL(returnTo)
	c.SetCookie(&stdhttp.Cookie{
		Name:     spotify.StateCookieName,
		Value:    state,
		Path:     "/api/auth/spotify",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   s.spotify.Config().CookieSecure,
		SameSite: s.cookieSameSite(),
	})
	return c.Redirect(stdhttp.StatusFound, authURL)
}

func redirectWithQuery(c echo.Context, base, key, value string) error {
	parsed, err := url.Parse(base)
	if err != nil {
		return c.Redirect(stdhttp.StatusFound, "/host?"+url.Values{key: {value}}.Encode())
	}
	q := parsed.Query()
	q.Set(key, value)
	parsed.RawQuery = q.Encode()
	return c.Redirect(stdhttp.StatusFound, parsed.String())
}

func (s *Server) spotifyCallback(c echo.Context) error {
	if s.spotify == nil {
		return redirectWithQuery(c, "/host", "spotifyError", "unavailable")
	}
	cfg := s.spotify.Config()
	baseURL := cfg.WebOrigin + "/host"
	if errorCode := c.QueryParam("error"); errorCode != "" {
		s.clearStateCookie(c)
		return redirectWithQuery(c, baseURL, "spotifyError", errorCode)
	}
	state := c.QueryParam("state")
	stateCookie, err := c.Cookie(spotify.StateCookieName)
	if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(stateCookie.Value)) != 1 {
		s.clearStateCookie(c)
		return redirectWithQuery(c, baseURL, "spotifyError", "state_mismatch")
	}
	session, returnTo, err := s.spotify.Callback(c.Request().Context(), c.QueryParam("code"), state)
	s.clearStateCookie(c)
	if err != nil {
		code := "auth_failed"
		var gameErr *game.Error
		if errors.As(err, &gameErr) {
			code = gameErr.Code
		}
		if returnTo == "" {
			returnTo = "/host"
		}
		return redirectWithQuery(c, cfg.WebOrigin+returnTo, "spotifyError", code)
	}
	stdhttp.SetCookie(c.Response(), &stdhttp.Cookie{
		Name:     spotify.SessionCookieName,
		Value:    session.ID,
		Path:     "/",
		MaxAge:   cfg.CookieMaxAge,
		HttpOnly: true,
		Secure:   cfg.CookieSecure,
		SameSite: s.cookieSameSite(),
	})
	return redirectWithQuery(c, cfg.WebOrigin+returnTo, "spotify", "connected")
}

// cookieSameSite uses SameSite=None for HTTPS deployments so the SPA can send
// session cookies when it is hosted on a different origin than the API. Local
// HTTP development keeps Lax because SameSite=None requires Secure.
func (s *Server) cookieSameSite() stdhttp.SameSite {
	if s.spotify != nil && s.spotify.Config().CookieSecure {
		return stdhttp.SameSiteNoneMode
	}
	return stdhttp.SameSiteLaxMode
}

func (s *Server) clearStateCookie(c echo.Context) {
	if s.spotify == nil {
		return
	}
	c.SetCookie(&stdhttp.Cookie{
		Name:     spotify.StateCookieName,
		Value:    "",
		Path:     "/api/auth/spotify",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.spotify.Config().CookieSecure,
		SameSite: s.cookieSameSite(),
	})
}

func (s *Server) clearSessionCookie(c echo.Context) {
	if s.spotify == nil {
		return
	}
	c.SetCookie(&stdhttp.Cookie{
		Name:     spotify.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.spotify.Config().CookieSecure,
		SameSite: s.cookieSameSite(),
	})
}

func (s *Server) sessionFromRequest(c echo.Context) *spotify.Session {
	if s.spotify == nil {
		return nil
	}
	cookie, err := c.Cookie(spotify.SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil
	}
	return s.spotify.Session(cookie.Value)
}

func (s *Server) spotifyStatus(c echo.Context) error {
	if s.spotify == nil {
		return c.JSON(stdhttp.StatusOK, spotify.Status{Connected: false})
	}
	sid := ""
	if cookie, err := c.Cookie(spotify.SessionCookieName); err == nil {
		sid = cookie.Value
	}
	return c.JSON(stdhttp.StatusOK, s.spotify.Status(sid))
}

func (s *Server) spotifyDisconnect(c echo.Context) error {
	if s.spotify != nil {
		if cookie, err := c.Cookie(spotify.SessionCookieName); err == nil {
			s.spotify.Disconnect(cookie.Value)
		}
	}
	s.clearSessionCookie(c)
	return c.NoContent(stdhttp.StatusNoContent)
}

func (s *Server) requireSession(c echo.Context) (*spotify.Session, string, error) {
	session := s.sessionFromRequest(c)
	if session == nil {
		return nil, "", game.NewError("spotify_auth_required", "Connect your Spotify account first.")
	}
	cookie, err := c.Cookie(spotify.SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, "", game.NewError("spotify_auth_required", "Connect your Spotify account first.")
	}
	return session, cookie.Value, nil
}

func (s *Server) requireHostSession(c echo.Context, code string) (*spotify.Session, string, error) {
	session, sid, err := s.requireSession(c)
	if err != nil {
		return nil, "", err
	}
	if !s.engine.IsHost(code, session.Profile.ID) {
		return nil, "", game.NewError("host_only", "Only the connected host can do that.")
	}
	return session, sid, nil
}

func (s *Server) isVerifiedHost(c echo.Context, code string) bool {
	session := s.sessionFromRequest(c)
	return session != nil && s.engine.IsHost(code, session.Profile.ID)
}

func (s *Server) spotifyPlaybackToken(c echo.Context) error {
	if s.spotify == nil {
		return writeError(c, game.NewError("spotify_unavailable", "Spotify is not configured."))
	}
	session, sid, err := s.requireSession(c)
	if err != nil {
		return writeGameError(c, err)
	}
	// Spotify omits the product field for development-mode apps, so only reject
	// accounts that explicitly report a non-Premium subscription.
	if premium := session.Profile.Premium(); premium != nil && !*premium {
		return writeGameError(c, game.NewError("spotify_not_premium", "Spotify Premium is required for playback."))
	}
	token, err := s.spotify.PlaybackToken(sid)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, token)
}

func (s *Server) inspectPlaylist(c echo.Context) error {
	if s.spotify == nil {
		return writeError(c, game.NewError("spotify_unavailable", "Spotify is not configured."))
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := c.Bind(&body); err != nil {
		return writeError(c, newBadRequestError("Invalid request body."))
	}
	playlist, err := s.spotify.InspectPlaylist(c.Request().Context(), body.URL)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, playlist)
}

func (s *Server) createRoom(c echo.Context) error {
	session, _, err := s.requireSession(c)
	if err != nil {
		return writeGameError(c, err)
	}
	// Spotify omits the product field for development-mode apps, so only reject
	// accounts that explicitly report a non-Premium subscription.
	if premium := session.Profile.Premium(); premium != nil && !*premium {
		return writeGameError(c, game.NewError("spotify_not_premium", "Spotify Premium is required to host."))
	}
	var input game.CreateRoomInput
	if err := c.Bind(&input); err != nil {
		return writeError(c, newBadRequestError("Invalid request body."))
	}
	input.HostSpotifyUserID = session.Profile.ID
	result, err := s.engine.CreateRoom(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusCreated, result)
}

func (s *Server) joinRoom(c echo.Context) error {
	var input game.JoinRoomInput
	if err := c.Bind(&input); err != nil {
		return writeError(c, newBadRequestError("Invalid request body."))
	}
	input.Code = c.Param("code")
	result, err := s.engine.JoinRoom(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, result)
}

func (s *Server) getRoom(c echo.Context) error {
	var viewerID *string
	if raw := c.QueryParam("viewerId"); raw != "" {
		viewerID = &raw
	}
	hostVerified := s.isVerifiedHost(c, c.Param("code"))
	snapshot, err := s.engine.GetRoom(c.Param("code"), viewerID, hostVerified)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) bindAction(c echo.Context) (game.RoomActionInput, error) {
	var input game.RoomActionInput
	if err := c.Bind(&input); err != nil {
		return input, newBadRequestError("Invalid request body.")
	}
	input.Code = c.Param("code")
	input.HostVerified = s.isVerifiedHost(c, input.Code)
	return input, nil
}

func (s *Server) bindHostAction(c echo.Context) (game.RoomActionInput, error) {
	input, err := s.bindAction(c)
	if err != nil {
		return input, err
	}
	if _, _, err := s.requireHostSession(c, input.Code); err != nil {
		return input, err
	}
	input.HostVerified = true
	return input, nil
}

func (s *Server) startGame(c echo.Context) error {
	input, err := s.bindHostAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.StartGame(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) readyPlayer(c echo.Context) error {
	input, err := s.bindAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.ReadyPlayer(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) moveToPlace(c echo.Context) error {
	input, err := s.bindAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.MoveToPlace(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) submitPlacement(c echo.Context) error {
	var input game.SubmitPlacementInput
	if err := c.Bind(&input); err != nil {
		return writeError(c, newBadRequestError("Invalid request body."))
	}
	input.Code = c.Param("code")
	input.HostVerified = s.isVerifiedHost(c, input.Code)
	snapshot, err := s.engine.SubmitPlacement(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) advanceFromReveal(c echo.Context) error {
	input, err := s.bindHostAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.AdvanceFromReveal(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) nextTurn(c echo.Context) error {
	input, err := s.bindHostAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.NextTurn(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) skipSong(c echo.Context) error {
	input, err := s.bindAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.SkipSong(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) buyCard(c echo.Context) error {
	input, err := s.bindAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	result, err := s.engine.BuyCard(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, result)
}

func (s *Server) playAgain(c echo.Context) error {
	input, err := s.bindHostAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.PlayAgain(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) backToLobby(c echo.Context) error {
	input, err := s.bindHostAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.BackToLobby(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) leaveRoom(c echo.Context) error {
	input, err := s.bindAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	if err := s.engine.LeaveRoom(input); err != nil {
		return writeGameError(c, err)
	}
	return c.NoContent(stdhttp.StatusNoContent)
}

func (s *Server) registerPlaybackDevice(c echo.Context) error {
	var input struct {
		PlayerID string `json:"playerId"`
		DeviceID string `json:"deviceId"`
	}
	if err := c.Bind(&input); err != nil {
		return writeError(c, newBadRequestError("Invalid request body."))
	}
	code := c.Param("code")
	if _, _, err := s.requireHostSession(c, code); err != nil {
		return writeGameError(c, err)
	}
	if err := s.engine.RegisterDevice(code, input.PlayerID, input.DeviceID); err != nil {
		return writeGameError(c, err)
	}
	return c.NoContent(stdhttp.StatusNoContent)
}

func (s *Server) bindHostPlayback(c echo.Context) (game.PlaybackInput, error) {
	var input game.PlaybackInput
	if err := c.Bind(&input); err != nil {
		return input, newBadRequestError("Invalid request body.")
	}
	input.Code = c.Param("code")
	return input, nil
}

func (s *Server) playTrack(c echo.Context) error {
	input, err := s.bindHostPlayback(c)
	if err != nil {
		return writeGameError(c, err)
	}
	_, sid, err := s.requireHostSession(c, input.Code)
	if err != nil {
		return writeGameError(c, err)
	}
	if s.spotify == nil {
		return writeGameError(c, game.NewError("spotify_unavailable", "Spotify is not configured."))
	}
	deviceID, err := s.engine.HostPlaybackDevice(input.Code, input.PlayerID)
	if err != nil {
		return writeGameError(c, err)
	}
	if input.DeviceID != "" && input.DeviceID != deviceID {
		return writeGameError(c, game.NewError("playback_failed", "The Spotify device changed. Wait for it to reconnect."))
	}
	target, err := s.engine.PlaybackTarget(input.Code, input.TurnID, input.ListenIndex)
	if err != nil {
		return writeGameError(c, err)
	}
	if err := s.spotify.Play(sid, deviceID, target.TrackURI, target.PositionMs); err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, target)
}

func (s *Server) pauseTrack(c echo.Context) error {
	input, err := s.bindHostPlayback(c)
	if err != nil {
		return writeGameError(c, err)
	}
	_, sid, err := s.requireHostSession(c, input.Code)
	if err != nil {
		return writeGameError(c, err)
	}
	if s.spotify == nil {
		return writeGameError(c, game.NewError("spotify_unavailable", "Spotify is not configured."))
	}
	deviceID, err := s.engine.HostPlaybackDevice(input.Code, input.PlayerID)
	if err != nil {
		return writeGameError(c, err)
	}
	if input.DeviceID != "" && input.DeviceID != deviceID {
		return writeGameError(c, game.NewError("playback_failed", "The Spotify device changed. Wait for it to reconnect."))
	}
	if err := s.spotify.Pause(sid, deviceID); err != nil {
		return writeGameError(c, err)
	}
	return c.NoContent(stdhttp.StatusNoContent)
}

func (s *Server) playbackStarted(c echo.Context) error {
	input, err := s.bindHostPlayback(c)
	if err != nil {
		return writeGameError(c, err)
	}
	if _, _, err := s.requireHostSession(c, input.Code); err != nil {
		return writeGameError(c, err)
	}
	input.HostVerified = true
	snapshot, err := s.engine.MarkPlaybackStarted(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) playbackFailed(c echo.Context) error {
	input, err := s.bindHostPlayback(c)
	if err != nil {
		return writeGameError(c, err)
	}
	if _, _, err := s.requireHostSession(c, input.Code); err != nil {
		return writeGameError(c, err)
	}
	input.HostVerified = true
	snapshot, err := s.engine.MarkPlaybackFailed(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) nextListen(c echo.Context) error {
	input, err := s.bindHostAction(c)
	if err != nil {
		return writeGameError(c, err)
	}
	snapshot, err := s.engine.NextListen(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func newBadRequestError(message string) *game.Error {
	return &game.Error{Code: "invalid_request", Message: message}
}

func writeError(c echo.Context, err *game.Error) error {
	return c.JSON(stdhttp.StatusBadRequest, err)
}

func writeGameError(c echo.Context, err error) error {
	var gameErr *game.Error
	if errors.As(err, &gameErr) {
		status := stdhttp.StatusBadRequest
		switch gameErr.Code {
		case "room_not_found", "player_not_found", "playlist_not_found":
			status = stdhttp.StatusNotFound
		case "host_only", "not_active_player", "playlist_private", "spotify_not_premium", "forbidden_origin":
			status = stdhttp.StatusForbidden
		case "spotify_auth_required":
			status = stdhttp.StatusUnauthorized
		case "rate_limited", "spotify_rate_limited":
			status = stdhttp.StatusTooManyRequests
		case "spotify_unavailable", "playback_failed":
			status = stdhttp.StatusBadGateway
		case "invalid_request", "invalid_playlist", "playlist_too_small":
			status = stdhttp.StatusBadRequest
		}
		if gameErr.RetryAfter > 0 {
			c.Response().Header().Set("Retry-After", strconv.Itoa(gameErr.RetryAfter))
		}
		return c.JSON(status, gameErr)
	}
	return c.JSON(stdhttp.StatusInternalServerError, &game.Error{
		Code:    "internal_error",
		Message: "Something went wrong. Please try again.",
	})
}
