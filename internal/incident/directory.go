package incident

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const MaxDirectoryTitleLength = 48

var (
	ErrInvalidStorageLocation = errors.New(
		"invalid incident storage location",
	)

	ErrUnsupportedPlatform = errors.New(
		"default incident storage is not configured for this platform",
	)

	ErrIncidentDirectoryExists = errors.New(
		"incident directory already exists",
	)
)

// DefaultStorageDirectory returns the platform-specific
// default incident storage location.
func DefaultStorageDirectory() (string, error) {
	switch runtime.GOOS {
	case "windows":
		return `C:\DFIR-Timeline\Incidents`, nil

	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		if !filepath.IsAbs(home) {
			return "", ErrInvalidStorageLocation
		}

		return filepath.Join(
			home, "DFIR-Timeline", "Incidents",
		), nil

	default:
		return "", ErrUnsupportedPlatform
	}
}

// directoryTitle creates a readable, restricted folder component.
// The original incident title is not modified.
func directoryTitle(title string) string {
	var result strings.Builder

	previousSeparator := false

	for _, char := range title {
		if result.Len() >= MaxDirectoryTitleLength {
			break
		}

		valid := (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9')

		if valid {
			result.WriteRune(char)
			previousSeparator = false
			continue
		}

		if result.Len() > 0 && !previousSeparator {
			result.WriteByte('-')
			previousSeparator = true
		}
	}

	value := strings.Trim(result.String(), "-")

	if value == "" {
		return "Incident"
	}

	return value
}

// DirectoryName generates a safe incident directory name.
func DirectoryName(record Incident) (string, error) {
	if err := record.Validate(); err != nil {
		return "", err
	}

	return directoryTitle(record.Metadata.Title) +
		"-" + record.ID, nil
}

// validateStorageLocation performs lexical path validation.
// Filesystem containment is enforced separately.
func validateStorageLocation(directory string) error {
	if directory == "" ||
		strings.ContainsRune(directory, 0) ||
		!filepath.IsAbs(directory) {
		return ErrInvalidStorageLocation
	}

	if filepath.Clean(directory) != directory {
		return ErrInvalidStorageLocation
	}

	if filepath.Dir(directory) == directory {
		return ErrInvalidStorageLocation
	}

	if runtime.GOOS == "windows" {
		volume := filepath.VolumeName(directory)

		// Initially support ordinary drive-letter paths only.
		if len(volume) != 2 || volume[1] != ':' ||
			!((volume[0] >= 'A' && volume[0] <= 'Z') ||
				(volume[0] >= 'a' && volume[0] <= 'z')) {
			return ErrInvalidStorageLocation
		}

		if strings.ContainsAny(
			directory[len(volume):],
			`:<>|?*"`,
		) {
			return ErrInvalidStorageLocation
		}

		for _, component := range strings.Split(
			directory[len(volume):], `\`,
		) {
			if strings.HasSuffix(component, ".") ||
				strings.HasSuffix(component, " ") {
				return ErrInvalidStorageLocation
			}

			base := strings.SplitN(component, ".", 2)[0]
			base = strings.ToUpper(base)

			switch base {
			case "CON", "PRN", "AUX", "NUL",
				"CONIN$", "CONOUT$":
				return ErrInvalidStorageLocation
			}

			if len(base) == 4 &&
				(strings.HasPrefix(base, "COM") ||
					strings.HasPrefix(base, "LPT")) &&
				base[3] >= '1' && base[3] <= '9' {
				return ErrInvalidStorageLocation
			}
		}
	}

	return nil
}
