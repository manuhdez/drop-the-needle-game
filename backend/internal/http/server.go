package http

import (
	"errors"
	stdhttp "net/http"

	"github.com/labstack/echo/v4"

	"drop-the-needle/backend/internal/game"
)

type Server struct {
	engine *game.Engine
}

func NewServer(engine *game.Engine) *Server {
	return &Server{engine: engine}
}

func (s *Server) Register(e *echo.Echo) {
	api := e.Group("/api")

	api.GET("/health", func(c echo.Context) error {
		return c.JSON(stdhttp.StatusOK, map[string]string{"status": "ok"})
	})

	api.GET("/playlists/defaults", func(c echo.Context) error {
		return c.JSON(stdhttp.StatusOK, game.DefaultPlaylistsCopy())
	})

	api.POST("/rooms", s.createRoom)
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
}

func (s *Server) createRoom(c echo.Context) error {
	var input game.CreateRoomInput
	if err := c.Bind(&input); err != nil {
		return writeError(c, newBadRequestError("Invalid request body."))
	}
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
	snapshot, err := s.engine.GetRoom(c.Param("code"), viewerID)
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
	return input, nil
}

func (s *Server) startGame(c echo.Context) error {
	input, err := s.bindAction(c)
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
	snapshot, err := s.engine.SubmitPlacement(input)
	if err != nil {
		return writeGameError(c, err)
	}
	return c.JSON(stdhttp.StatusOK, snapshot)
}

func (s *Server) advanceFromReveal(c echo.Context) error {
	input, err := s.bindAction(c)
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
	input, err := s.bindAction(c)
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
	input, err := s.bindAction(c)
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
	input, err := s.bindAction(c)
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
		case "room_not_found", "player_not_found":
			status = stdhttp.StatusNotFound
		case "host_only", "not_active_player":
			status = stdhttp.StatusForbidden
		case "invalid_request":
			status = stdhttp.StatusBadRequest
		}
		return c.JSON(status, gameErr)
	}
	return c.JSON(stdhttp.StatusInternalServerError, &game.Error{
		Code:    "internal_error",
		Message: "Something went wrong. Please try again.",
	})
}
