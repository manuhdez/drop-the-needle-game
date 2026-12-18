package game

import "os"

type DefaultPlaylist struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	IsDefault bool   `json:"isDefault,omitempty"`
}

const configuredDefaultPlaylistURL = "https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL?si=32c6d160e7274043"

func defaultPlaylistURL() string {
	if value := os.Getenv("DEFAULT_PLAYLIST_URL"); value != "" {
		return value
	}
	return configuredDefaultPlaylistURL
}

func defaultPlaylists() []DefaultPlaylist {
	return []DefaultPlaylist{
		{
			ID:        "default",
			Name:      "Default playlist",
			URL:       defaultPlaylistURL(),
			IsDefault: true,
		},
	}
}
