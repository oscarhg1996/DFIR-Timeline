package timeline

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	MaxAttachmentsPerEvent  = 20
	MaxAttachmentSize       = 100 * 1024 * 1024
	MaxAttachmentNameLength = 200
)

var ErrInvalidAttachment = errors.New("invalid evidence attachment")

var attachmentHashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Attachment struct {
	ID           string `json:"attachment_id"`
	OriginalName string `json:"original_name"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
}

func ValidAttachmentName(name string) bool {
	if !validText(name, MaxAttachmentNameLength, true, false) ||
		len(name) > 240 ||
		name == "." ||
		name == ".." ||
		strings.TrimSpace(name) != name ||
		strings.HasSuffix(name, ".") ||
		strings.ContainsAny(name, `/\:*?"<>|`) {
		return false
	}

	for _, char := range name {
		if unicode.Is(unicode.Cf, char) {
			return false
		}
	}

	base := strings.ToUpper(
		strings.TrimSpace(strings.SplitN(name, ".", 2)[0]),
	)

	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}

	if strings.HasPrefix(base, "COM") ||
		strings.HasPrefix(base, "LPT") {
		switch base[3:] {
		case "1", "2", "3", "4", "5", "6", "7", "8", "9",
			"\u00b9", "\u00b2", "\u00b3":
			return false
		}
	}

	return true
}

func (a Attachment) Validate() error {
	if !idPattern.MatchString(a.ID) ||
		!ValidAttachmentName(a.OriginalName) ||
		a.Size < 0 ||
		a.Size > MaxAttachmentSize ||
		!attachmentHashPattern.MatchString(a.SHA256) {
		return ErrInvalidAttachment
	}

	return nil
}

func (a Attachment) RelativePath() (string, error) {
	if err := a.Validate(); err != nil {
		return "", err
	}

	return "evidence/" + a.ID + "/" + a.OriginalName, nil
}

func ValidateAttachments(values []Attachment) error {
	if len(values) > MaxAttachmentsPerEvent {
		return ErrInvalidAttachment
	}

	seen := make(map[string]bool)

	for _, value := range values {
		if err := value.Validate(); err != nil {
			return err
		}

		if seen[value.ID] {
			return ErrInvalidAttachment
		}

		seen[value.ID] = true
	}

	return nil
}

func cloneAttachments(values []Attachment) []Attachment {
	if len(values) == 0 {
		return nil
	}

	return slices.Clone(values)
}
