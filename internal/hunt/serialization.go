package hunt

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

const MaxHuntFileSize = 16 * 1024 * 1024

var (
	ErrInvalidHuntJSON = errors.New(
		"invalid hunt JSON",
	)

	ErrHuntTooLarge = errors.New(
		"hunt record exceeds supported size",
	)
)

func Encode(record Hunt) ([]byte, error) {
	if err := record.Validate(); err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(record, "", "    ")

	if err != nil {
		return nil, err
	}

	data = append(data, '\n')

	if len(data) > MaxHuntFileSize {
		return nil, ErrHuntTooLarge
	}

	return data, nil
}

func Decode(reader io.Reader) (Hunt, error) {
	data, err := io.ReadAll(
		io.LimitReader(reader, MaxHuntFileSize+1),
	)

	if err != nil {
		return Hunt{}, err
	}

	if len(data) > MaxHuntFileSize {
		return Hunt{}, ErrHuntTooLarge
	}

	if err := strictjson.Validate(data); err != nil {
		return Hunt{}, ErrInvalidHuntJSON
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var record Hunt

	if err := decoder.Decode(&record); err != nil {
		return Hunt{}, ErrInvalidHuntJSON
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return Hunt{}, ErrInvalidHuntJSON
	}

	if err := record.Validate(); err != nil {
		return Hunt{}, err
	}

	return record, nil
}
