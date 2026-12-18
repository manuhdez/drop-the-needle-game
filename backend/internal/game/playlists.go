package game

type DefaultPlaylist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

var DefaultPlaylists = []DefaultPlaylist{
	{
		ID:   "original",
		Name: "Original",
		URL:  "https://open.spotify.com/playlist/47hmp4Ww23PqrcqG70WclL?si=87dc57dce7434517",
	},
}
