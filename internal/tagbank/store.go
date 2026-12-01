package tagbank

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

const (
	SchemaVersion = 1
	MaxCustomTags = 1000
	MaxBankSize   = 512 * 1024
	filename      = "tags.json"
)

var (
	ErrInvalidBank = errors.New("invalid global tag bank")
	ErrBankLimit   = errors.New("global tag bank capacity exceeded")
)

var defaultTags = []string{
	"Phishing",
	"Account Takeover",
	"Suspicious Authentication",
	"Malware",
	"Suspicious Activity",
	"Network Activity",
	"Endpoint Activity",
	"Email Activity",
	"Data Access",
	"Data Exfiltration",
	"Reconnaissance",
	"Persistence",
	"Privilege Escalation",
	"Lateral Movement",
	"Containment",
	"Eradication",
	"Recovery",
	"False Positive",
	"Benign Activity",
	"Investigation Note",
}

type Bank struct {
	SchemaVersion int      `json:"schema_version"`
	CustomTags    []string `json:"custom_tags"`
}

type Store struct {
	mu        sync.Mutex
	directory string
}

func NewStore(directory string) (*Store, error) {
	if !filepath.IsAbs(directory) ||
		filepath.Clean(directory) != directory {
		return nil, ErrInvalidBank
	}

	return &Store{directory: directory}, nil
}

func Defaults() []string {
	return slices.Clone(defaultTags)
}

func emptyBank() Bank {
	return Bank{
		SchemaVersion: SchemaVersion,
		CustomTags:    make([]string, 0),
	}
}

func findTag(values []string, value string) (string, bool) {
	for _, existing := range values {
		if strings.EqualFold(existing, value) {
			return existing, true
		}
	}

	return "", false
}

func validate(bank Bank) error {
	if bank.SchemaVersion != SchemaVersion ||
		bank.CustomTags == nil ||
		len(bank.CustomTags) > MaxCustomTags {
		return ErrInvalidBank
	}

	for i, value := range bank.CustomTags {
		if !timeline.ValidTag(value) {
			return ErrInvalidBank
		}

		if _, found := findTag(defaultTags, value); found {
			return ErrInvalidBank
		}

		if _, found := findTag(bank.CustomTags[:i], value); found {
			return ErrInvalidBank
		}
	}

	return nil
}

func decode(data []byte) (Bank, error) {
	if len(data) == 0 ||
		len(data) > MaxBankSize ||
		strictjson.Validate(data) != nil {
		return Bank{}, ErrInvalidBank
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(data, &fields); err != nil ||
		len(fields) != 2 {
		return Bank{}, ErrInvalidBank
	}

	for _, key := range []string{
		"schema_version", "custom_tags",
	} {
		value, found := fields[key]

		if !found ||
			strings.TrimSpace(string(value)) == "null" {
			return Bank{}, ErrInvalidBank
		}
	}

	var bank Bank

	if err := json.Unmarshal(data, &bank); err != nil {
		return Bank{}, ErrInvalidBank
	}

	if err := validate(bank); err != nil {
		return Bank{}, err
	}

	return bank, nil
}

func encode(bank Bank) ([]byte, error) {
	if err := validate(bank); err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(bank, "", "    ")

	if err != nil {
		return nil, err
	}

	data = append(data, '\n')

	if len(data) > MaxBankSize {
		return nil, ErrBankLimit
	}

	return data, nil
}

func (s *Store) openRoot() (*os.Root, error) {
	info, err := os.Lstat(s.directory)

	if err != nil {
		return nil, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrInvalidBank
	}

	root, err := os.OpenRoot(s.directory)

	if err != nil {
		return nil, err
	}

	actual, err := root.Stat(".")

	if err != nil || !os.SameFile(info, actual) {
		root.Close()
		return nil, ErrInvalidBank
	}

	return root, nil
}

func readBank(root *os.Root) (Bank, error) {
	info, err := root.Lstat(filename)

	if errors.Is(err, os.ErrNotExist) {
		return emptyBank(), nil
	}

	if err != nil {
		return Bank{}, err
	}

	if !info.Mode().IsRegular() ||
		info.Size() > MaxBankSize {
		return Bank{}, ErrInvalidBank
	}

	file, err := root.Open(filename)

	if err != nil {
		return Bank{}, err
	}

	defer file.Close()

	opened, err := file.Stat()

	if err != nil ||
		!opened.Mode().IsRegular() ||
		!os.SameFile(info, opened) {
		return Bank{}, ErrInvalidBank
	}

	data, err := io.ReadAll(
		io.LimitReader(file, MaxBankSize+1),
	)

	if err != nil {
		return Bank{}, err
	}

	return decode(data)
}

func writeBank(root *os.Root, bank Bank) error {
	data, err := encode(bank)

	if err != nil {
		return err
	}

	var randomBytes [16]byte

	if _, err := rand.Read(randomBytes[:]); err != nil {
		return err
	}

	temporary := ".tags-" +
		hex.EncodeToString(randomBytes[:]) + ".tmp"

	file, err := root.OpenFile(
		temporary,
		os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0600,
	)

	if err != nil {
		return err
	}

	defer root.Remove(temporary)
	defer file.Close()

	if _, err := file.Write(data); err != nil {
		return err
	}

	if err := file.Sync(); err != nil {
		return err
	}

	if err := file.Close(); err != nil {
		return err
	}

	existing, err := root.Lstat(filename)

	if err == nil {
		if !existing.Mode().IsRegular() {
			return ErrInvalidBank
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return root.Rename(temporary, filename)
}

func (s *Store) List() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	root, err := s.openRoot()

	if errors.Is(err, os.ErrNotExist) {
		return Defaults(), nil
	}

	if err != nil {
		return nil, err
	}

	defer root.Close()

	bank, err := readBank(root)

	if err != nil {
		return nil, err
	}

	return append(Defaults(), bank.CustomTags...), nil
}

// Add returns the canonical spelling and whether a new
// custom tag was created.
func (s *Store) Add(value string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !timeline.ValidTag(value) {
		return "", false, timeline.ErrInvalidTag
	}

	root, err := s.openRoot()

	if err != nil {
		return "", false, err
	}

	defer root.Close()

	bank, err := readBank(root)

	if err != nil {
		return "", false, err
	}

	if existing, found := findTag(defaultTags, value); found {
		return existing, false, nil
	}

	if existing, found := findTag(bank.CustomTags, value); found {
		return existing, false, nil
	}

	if len(bank.CustomTags) >= MaxCustomTags {
		return "", false, ErrBankLimit
	}

	bank.CustomTags = append(bank.CustomTags, value)

	if err := writeBank(root, bank); err != nil {
		return "", false, err
	}

	return value, true, nil
}
