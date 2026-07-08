package history

import (
	"errors"
	"time"
)

var ErrUnsupportedPlatform = errors.New("history: unsupported platform")

type Entry struct {
	Time     time.Time `json:"time"`
	Actor    string    `json:"actor"`
	Command  string    `json:"command"`
	PlanHash string    `json:"plan_hash"`
	Result   string    `json:"result"`
	Path     string    `json:"path"`
}
