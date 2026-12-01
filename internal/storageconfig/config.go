package storageconfig

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

const (
	SchemaVersion = 1
	MaxConfigSize = 16 * 1024
	ModeDefault   = "default"
	ModeCustom    = "custom"
)

var ErrInvalidConfig = errors.New(
	"invalid storage configuration",
)

type Config struct {
	SchemaVersion int    `json:"schema_version"`
	Mode          string `json:"mode"`
	Directory     string `json:"directory"`
}

func Default() Config {
	return Config{
		SchemaVersion: SchemaVersion,
		Mode:          ModeDefault,
	}
}

func Validate(config Config) error {
	if config.SchemaVersion != SchemaVersion {
		return ErrInvalidConfig
	}

	switch config.Mode {
	case ModeDefault:
		if config.Directory != "" {
			return ErrInvalidConfig
		}

	case ModeCustom:
		directory := config.Directory

		if directory == "" ||
			len(directory) > 4096 ||
			!utf8.ValidString(directory) ||
			strings.TrimSpace(directory) != directory ||
			!filepath.IsAbs(directory) ||
			filepath.Clean(directory) != directory ||
			strings.ContainsRune(directory, unicode.ReplacementChar) {
			return ErrInvalidConfig
		}

		for _, character := range directory {
			if unicode.IsControl(character) {
				return ErrInvalidConfig
			}
		}

		volumeRoot := filepath.VolumeName(directory) +
			string(filepath.Separator)

		if directory == volumeRoot {
			return ErrInvalidConfig
		}

	default:
		return ErrInvalidConfig
	}

	return nil
}

func Encode(config Config) ([]byte, error) {
	if err := Validate(config); err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(config, "", "    ")

	if err != nil {
		return nil, err
	}

	if len(data) > MaxConfigSize {
		return nil, ErrInvalidConfig
	}

	return data, nil
}

func Decode(data []byte) (Config, error) {
	if len(data) == 0 ||
		len(data) > MaxConfigSize ||
		strictjson.Validate(data) != nil {
		return Config{}, ErrInvalidConfig
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(data, &fields); err != nil {
		return Config{}, ErrInvalidConfig
	}

	if len(fields) != 3 {
		return Config{}, ErrInvalidConfig
	}

	for _, key := range []string{
		"schema_version",
		"mode",
		"directory",
	} {
		value, exists := fields[key]

		if !exists || strings.TrimSpace(string(value)) == "null" {
			return Config{}, ErrInvalidConfig
		}
	}

	var config Config

	if err := json.Unmarshal(data, &config); err != nil {
		return Config{}, ErrInvalidConfig
	}

	if err := Validate(config); err != nil {
		return Config{}, err
	}

	return config, nil
}
