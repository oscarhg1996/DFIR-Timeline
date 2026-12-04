//go:build !windows && !darwin

package folderpicker

import "errors"

var ErrCancelled = errors.New(
	"directory selection cancelled",
)

func PickDirectory() (string, error) {
	return "", errors.New(
		"native directory selection unavailable on this platform",
	)
}
