package main

type MovieResult struct {
	Title     string `json:"title"`
	Thumbnail string `json:"thumbnail"`
	URL       string `json:"url"`
	Type      string `json:"type,omitempty"`
}

type DownloadLink struct {
	Label   string `json:"label"`
	URL     string `json:"url"`
	Season  string `json:"season,omitempty"`
	Episode string `json:"episode,omitempty"`
}

type MovieDetails struct {
	Title         string         `json:"title"`
	CleanTitle    string         `json:"cleanTitle"`
	Synopsis      string         `json:"synopsis"`
	Size          string         `json:"size,omitempty"`
	Trailer       string         `json:"trailer,omitempty"`
	DownloadLinks []DownloadLink `json:"downloadLinks"`
	Thumbnail     string         `json:"thumbnail,omitempty"`
	Year          string         `json:"year,omitempty"`
	Status        string         `json:"status,omitempty"`
	TotalEpisodes string         `json:"totalEpisodes,omitempty"`
}
