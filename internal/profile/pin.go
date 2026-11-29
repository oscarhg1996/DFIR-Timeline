package profile

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
)

const (
	pinAlgorithm  = "pbkdf2-sha256"
	pinIterations = 600000
	pinSaltLength = 32
	pinHashLength = 32
)

var errInvalidPINRecord = errors.New(
	"invalid PIN authentication record",
)

type pinRecord struct {
	Algorithm  string `json:"algorithm"`
	Salt       []byte `json:"salt"`
	PINHash    []byte `json:"pin_hash"`
	Iterations int    `json:"iterations"`
}

func newPINRecord(pin string) (pinRecord, error) {
	if !ValidPIN(pin) {
		return pinRecord{}, ErrInvalidPIN
	}

	salt := make([]byte, pinSaltLength)

	if _, err := rand.Read(salt); err != nil {
		return pinRecord{}, err
	}

	hash, err := pbkdf2.Key(
		sha256.New,
		pin,
		salt,
		pinIterations,
		pinHashLength,
	)

	if err != nil {
		return pinRecord{}, err
	}

	return pinRecord{
		Algorithm:  pinAlgorithm,
		Salt:       salt,
		PINHash:    hash,
		Iterations: pinIterations,
	}, nil
}

func validatePINRecord(record pinRecord) error {
	if record.Algorithm != pinAlgorithm ||
		record.Iterations != pinIterations ||
		len(record.Salt) != pinSaltLength ||
		len(record.PINHash) != pinHashLength {
		return errInvalidPINRecord
	}

	return nil
}

func verifyPIN(pin string, record pinRecord) bool {
	if !ValidPIN(pin) {
		return false
	}

	if validatePINRecord(record) != nil {
		return false
	}

	hash, err := pbkdf2.Key(
		sha256.New,
		pin,
		record.Salt,
		record.Iterations,
		pinHashLength,
	)

	if err != nil {
		return false
	}

	defer clear(hash)

	return subtle.ConstantTimeCompare(
		hash,
		record.PINHash,
	) == 1
}
