package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"drop-the-needle/backend/internal/game"
)

var playlistIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

func ParsePlaylistID(rawURL string) (string, error) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return "", game.NewError("invalid_playlist", "Paste a public Spotify playlist link to continue.")
	}
	if strings.HasPrefix(raw, "spotify:playlist:") {
		id := strings.TrimSpace(strings.TrimPrefix(raw, "spotify:playlist:"))
		if idx := strings.IndexAny(id, "?#"); idx >= 0 {
			id = id[:idx]
		}
		if playlistIDPattern.MatchString(id) {
			return id, nil
		}
		return "", game.NewError("invalid_playlist", "Paste a public Spotify playlist link to continue.")
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", game.NewError("invalid_playlist", "Paste a public Spotify playlist link to continue.")
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "open.spotify.com" && host != "play.spotify.com" && host != "www.spotify.com" {
		return "", game.NewError("invalid_playlist", "Paste a public Spotify playlist link to continue.")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	for i := 0; i < len(parts)-1; i++ {
		if strings.EqualFold(parts[i], "playlist") {
			id := parts[i+1]
			if playlistIDPattern.MatchString(id) {
				return id, nil
			}
			break
		}
	}
	return "", game.NewError("invalid_playlist", "Paste a public Spotify playlist link to continue.")
}

type spotifyImage struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type playlistMetadata struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Images      []spotifyImage `json:"images"`
	Tracks      struct {
		Total int `json:"total"`
	} `json:"tracks"`
}

type spotifyTrack struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	URI        string `json:"uri"`
	Name       string `json:"name"`
	DurationMs int    `json:"duration_ms"`
	IsLocal    bool   `json:"is_local"`
	Artists    []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Name        string         `json:"name"`
		AlbumType   string         `json:"album_type"`
		ReleaseDate string         `json:"release_date"`
		Images      []spotifyImage `json:"images"`
	} `json:"album"`
}

type playlistItemsResponse struct {
	Items []struct {
		Item  *spotifyTrack `json:"item"`
		Track *spotifyTrack `json:"track,omitempty"`
	} `json:"items"`
	Total int `json:"total"`
}

func parseRetryAfter(value string) int {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(trimmed); err == nil && seconds > 0 {
		return seconds
	}
	if when, err := http.ParseTime(trimmed); err == nil {
		if seconds := int(time.Until(when).Seconds()); seconds > 0 {
			return seconds
		}
	}
	return 0
}

func mapSpotifyError(status int, retryAfter string) error {
	switch {
	case status == http.StatusNotFound:
		return game.NewError("playlist_not_found", "That Spotify playlist could not be found.")
	case status == http.StatusForbidden:
		return game.NewError("playlist_private", "That playlist is private or unavailable.")
	case status == http.StatusUnauthorized:
		return game.NewError("spotify_auth_required", "Spotify authorization is required.")
	case status == http.StatusTooManyRequests:
		retry := parseRetryAfter(retryAfter)
		message := "Spotify is rate limiting requests. Try again shortly."
		if retry > 0 {
			message = fmt.Sprintf("Spotify is rate limiting requests. Try again in %d seconds.", retry)
		}
		return &game.Error{Code: "spotify_rate_limited", Message: message, RetryAfter: retry}
	default:
		return game.NewError("spotify_unavailable", "Spotify is unavailable right now.")
	}
}

func (s *Service) apiGet(ctx context.Context, endpoint string, out any) error {
	token, err := s.clientToken(ctx)
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return game.NewError("spotify_unavailable", "Spotify is unavailable right now.")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := s.httpClient.Do(req)
		if err != nil {
			return game.NewError("spotify_unavailable", "Spotify is unavailable right now.")
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			s.mu.Lock()
			s.appTok = appToken{}
			s.mu.Unlock()
			token, err = s.clientToken(ctx)
			if err != nil {
				return err
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			retryAfter := resp.Header.Get("Retry-After")
			resp.Body.Close()
			return mapSpotifyError(resp.StatusCode, retryAfter)
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
		resp.Body.Close()
		if err != nil {
			return game.NewError("spotify_unavailable", "Spotify returned an unreadable response.")
		}
		return nil
	}
	return game.NewError("spotify_unavailable", "Spotify is unavailable right now.")
}

func parseReleaseYear(date string) int {
	if len(date) < 4 {
		return 0
	}
	year, err := strconv.Atoi(date[:4])
	if err != nil || year < 1000 || year > time.Now().Year()+2 {
		return 0
	}
	return year
}

func mapTrack(raw *spotifyTrack) (game.Track, bool) {
	if raw == nil || raw.IsLocal {
		return game.Track{}, false
	}
	if !strings.EqualFold(raw.Type, "track") {
		return game.Track{}, false
	}
	if raw.ID == "" || !strings.HasPrefix(raw.URI, "spotify:track:") {
		return game.Track{}, false
	}
	if strings.TrimSpace(raw.Name) == "" || len(raw.Artists) == 0 || raw.DurationMs < 10_000 {
		return game.Track{}, false
	}
	if strings.EqualFold(raw.Album.AlbumType, "compilation") {
		return game.Track{}, false
	}
	year := parseReleaseYear(raw.Album.ReleaseDate)
	if year == 0 {
		return game.Track{}, false
	}
	artists := make([]string, 0, len(raw.Artists))
	for _, artist := range raw.Artists {
		name := strings.TrimSpace(artist.Name)
		if name != "" {
			artists = append(artists, name)
		}
	}
	if len(artists) == 0 {
		return game.Track{}, false
	}
	artwork := ""
	largest := 0
	for _, image := range raw.Album.Images {
		if image.URL == "" {
			continue
		}
		area := image.Width * image.Height
		if artwork == "" || area > largest {
			artwork = image.URL
			largest = area
		}
	}
	return game.Track{
		ID:         raw.ID,
		URI:        raw.URI,
		Title:      strings.TrimSpace(raw.Name),
		Artist:     strings.Join(artists, ", "),
		Album:      strings.TrimSpace(raw.Album.Name),
		Year:       year,
		DurationMs: raw.DurationMs,
		ArtworkURL: artwork,
	}, true
}

// FetchPlaylist inspects a public Spotify playlist and returns its playable tracks.
func (s *Service) FetchPlaylist(ctx context.Context, rawURL string) (game.PlaylistSnapshot, error) {
	id, err := ParsePlaylistID(rawURL)
	if err != nil {
		return game.PlaylistSnapshot{}, err
	}
	metaEndpoint := fmt.Sprintf("%s/playlists/%s", s.cfg.APIBase, url.PathEscape(id))
	var meta playlistMetadata
	if err := s.apiGet(ctx, metaEndpoint, &meta); err != nil {
		return game.PlaylistSnapshot{}, err
	}

	tracks := make([]game.Track, 0, meta.Tracks.Total)
	const pageSize = 100
	const maxPages = 15
	totalSeen := 0
	for page := 0; page < maxPages; page++ {
		offset := page * pageSize
		itemsEndpoint := fmt.Sprintf("%s/playlists/%s/items?limit=%d&offset=%d",
			s.cfg.APIBase, url.PathEscape(id), pageSize, offset)
		var response playlistItemsResponse
		if err := s.apiGet(ctx, itemsEndpoint, &response); err != nil {
			return game.PlaylistSnapshot{}, err
		}
		totalSeen = offset + len(response.Items)
		for _, entry := range response.Items {
			raw := entry.Item
			if raw == nil {
				raw = entry.Track
			}
			if mapped, ok := mapTrack(raw); ok {
				tracks = append(tracks, mapped)
			}
		}
		if len(response.Items) < pageSize {
			break
		}
	}

	totalTracks := meta.Tracks.Total
	if totalTracks == 0 {
		totalTracks = totalSeen
	}
	imageURL := ""
	largestImage := 0
	for _, image := range meta.Images {
		if image.URL == "" {
			continue
		}
		area := image.Width * image.Height
		if imageURL == "" || area > largestImage {
			imageURL = image.URL
			largestImage = area
		}
	}
	name := strings.TrimSpace(meta.Name)
	if name == "" {
		name = "Spotify playlist"
	}
	return game.PlaylistSnapshot{
		ID:            id,
		URL:           "https://open.spotify.com/playlist/" + id,
		Name:          name,
		Description:   strings.TrimSpace(meta.Description),
		ImageURL:      imageURL,
		TotalTracks:   totalTracks,
		PlayableCount: len(tracks),
		Tracks:        tracks,
	}, nil
}

// InspectPlaylist returns playlist metadata without exposing tracks to the client.
func (s *Service) InspectPlaylist(ctx context.Context, rawURL string) (game.PlaylistSnapshot, error) {
	playlist, err := s.FetchPlaylist(ctx, rawURL)
	if err != nil {
		return game.PlaylistSnapshot{}, err
	}
	playable := len(playlist.Tracks)
	if playable < 20 {
		return game.PlaylistSnapshot{}, game.NewError(
			"playlist_too_small",
			fmt.Sprintf("Playlist has %d playable tracks; at least 20 are needed.", playable),
		)
	}
	playlist.PlayableCount = playable
	playlist.Tracks = nil
	return playlist, nil
}
