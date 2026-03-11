package model

type AudioInfo struct {
	ID string
	Info
}

type Info struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
}
