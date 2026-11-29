package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

const maxProfileSize = 16 * 1024

var (
	ErrProfileNotFound = errors.New("investigator profile not found")
	ErrProfileExists   = errors.New("investigator profile already exists")
	ErrInvalidProfile  = errors.New("invalid investigator profile")
	ErrIncorrectPIN    = errors.New("incorrect PIN")
)

type profileRecord struct {
	SchemaVersion  int          `json:"schema_version"`
	Investigator   Investigator `json:"investigator"`
	Authentication pinRecord    `json:"authentication"`
}

// Store manages the investigator's local configuration.
type Store struct {
	mu   sync.Mutex
	path string
}

// DefaultDirectory returns the application configuration directory.
func DefaultDirectory() (string, error) {
	var base string

	if runtime.GOOS == "windows" {
		base = os.Getenv("LOCALAPPDATA")

		if !filepath.IsAbs(base) {
			return "", errors.New(
				"local application data directory unavailable",
			)
		}
	} else {
		var err error

		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}

	return filepath.Join(base, "DFIR-Timeline"), nil
}

// NewStore initializes a profile storage location.
func NewStore(directory string) (*Store, error) {
	if !filepath.IsAbs(directory) {
		return nil, errors.New(
			"profile directory must be absolute",
		)
	}

	return &Store{
		path: filepath.Join(directory, "profile.json"),
	}, nil
}

// Create initializes a new investigator profile.
func (s *Store) Create(
	firstName string,
	lastName string,
	pin string,
) (Investigator, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := os.Lstat(s.path)

	if err == nil {
		return Investigator{}, ErrProfileExists
	}

	if !errors.Is(err, os.ErrNotExist) {
		return Investigator{}, err
	}

	investigator, err := NewInvestigator(
		firstName,
		lastName,
	)

	if err != nil {
		return Investigator{}, err
	}

	authentication, err := newPINRecord(pin)

	if err != nil {
		return Investigator{}, err
	}

	record := profileRecord{
		SchemaVersion:  SchemaVersion,
		Investigator:   investigator,
		Authentication: authentication,
	}

	if err := s.write(record); err != nil {
		return Investigator{}, err
	}

	return investigator, nil
}

// Load returns public investigator information only.
func (s *Store) Load() (Investigator, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.read()

	if err != nil {
		return Investigator{}, err
	}

	return record.Investigator, nil
}

// VerifyPIN validates a PIN against the stored authentication record.
func (s *Store) VerifyPIN(pin string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.read()

	if err != nil {
		return false, err
	}

	return verifyPIN(pin, record.Authentication), nil
}

// UpdateName changes the investigator's display information.
func (s *Store) UpdateName(
	firstName string,
	lastName string,
) (Investigator, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.read()

	if err != nil {
		return Investigator{}, err
	}

	investigator, err := NewInvestigator(
		firstName,
		lastName,
	)

	if err != nil {
		return Investigator{}, err
	}

	record.Investigator = investigator

	if err := s.write(record); err != nil {
		return Investigator{}, err
	}

	return investigator, nil
}

// ChangePIN replaces the PIN after verifying the existing PIN.
func (s *Store) ChangePIN(
	currentPIN string,
	newPIN string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.read()

	if err != nil {
		return err
	}

	if !verifyPIN(currentPIN, record.Authentication) {
		return ErrIncorrectPIN
	}

	authentication, err := newPINRecord(newPIN)

	if err != nil {
		return err
	}

	record.Authentication = authentication

	return s.write(record)
}

func validateRecord(record profileRecord) error {
	if record.SchemaVersion != SchemaVersion {
		return ErrInvalidProfile
	}

	investigator, err := NewInvestigator(
		record.Investigator.FirstName,
		record.Investigator.LastName,
	)

	if err != nil || investigator != record.Investigator {
		return ErrInvalidProfile
	}

	if validatePINRecord(record.Authentication) != nil {
		return ErrInvalidProfile
	}

	return nil
}

func (s *Store) read() (profileRecord, error) {
	info, err := os.Lstat(s.path)

	if errors.Is(err, os.ErrNotExist) {
		return profileRecord{}, ErrProfileNotFound
	}

	if err != nil {
		return profileRecord{}, err
	}

	if !info.Mode().IsRegular() ||
		info.Size() > maxProfileSize {
		return profileRecord{}, ErrInvalidProfile
	}

	file, err := os.Open(s.path)

	if err != nil {
		return profileRecord{}, err
	}

	defer file.Close()

	data, err := io.ReadAll(
		io.LimitReader(file, maxProfileSize+1),
	)

	if err != nil {
		return profileRecord{}, err
	}

	if len(data) > maxProfileSize {
		return profileRecord{}, ErrInvalidProfile
	}

	if err := strictjson.Validate(data); err != nil {
		return profileRecord{}, ErrInvalidProfile
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var record profileRecord

	if err := decoder.Decode(&record); err != nil {
		return profileRecord{}, ErrInvalidProfile
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return profileRecord{}, ErrInvalidProfile
	}

	if err := validateRecord(record); err != nil {
		return profileRecord{}, err
	}

	return record, nil
}

func (s *Store) write(record profileRecord) error {
	if err := validateRecord(record); err != nil {
		return err
	}

	data, err := json.MarshalIndent(record, "", "    ")

	if err != nil {
		return err
	}

	if len(data) > maxProfileSize {
		return ErrInvalidProfile
	}

	directory := filepath.Dir(s.path)

	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}

	info, err := os.Lstat(directory)

	if err != nil {
		return err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalidProfile
	}

	temporary, err := os.CreateTemp(
		directory,
		".profile-*.tmp",
	)

	if err != nil {
		return err
	}

	temporaryPath := temporary.Name()

	defer os.Remove(temporaryPath)
	defer temporary.Close()

	if _, err := temporary.Write(data); err != nil {
		return err
	}

	if err := temporary.Sync(); err != nil {
		return err
	}

	if err := temporary.Close(); err != nil {
		return err
	}

	return os.Rename(temporaryPath, s.path)
}
