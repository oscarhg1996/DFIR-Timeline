package storageconfig

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	driveFixed   = 3
	reparsePoint = 0x400
)

var ErrInvalidLocation = errors.New(
	"invalid or unavailable storage location",
)

var getDriveType = syscall.NewLazyDLL(
	"kernel32.dll",
).NewProc("GetDriveTypeW")

// InspectLocation checks an explicitly selected existing
// local storage directory.
func InspectLocation(directory string) error {
	config := Config{
		SchemaVersion: SchemaVersion,
		Mode:          ModeCustom,
		Directory:     directory,
	}

	if Validate(config) != nil {
		return ErrInvalidLocation
	}

	volume := filepath.VolumeName(directory)

	// Accept conventional drive-letter paths only.
	if len(volume) != 2 ||
		volume[1] != ':' ||
		!((volume[0] >= 'A' && volume[0] <= 'Z') ||
			(volume[0] >= 'a' && volume[0] <= 'z')) {
		return ErrInvalidLocation
	}

	if strings.Contains(directory[2:], ":") {
		return ErrInvalidLocation
	}

	anchor := volume + `\`

	drivePath, err := syscall.UTF16PtrFromString(anchor)

	if err != nil {
		return ErrInvalidLocation
	}

	driveType, _, _ := getDriveType.Call(
		uintptr(unsafe.Pointer(drivePath)),
	)

	if driveType != driveFixed {
		return ErrInvalidLocation
	}

	relative, err := filepath.Rel(anchor, directory)

	if err != nil ||
		relative == "." ||
		!filepath.IsLocal(relative) {
		return ErrInvalidLocation
	}

	current := anchor

	// Reject reparse points throughout the selected path.
	for _, component := range strings.Split(relative, `\`) {
		if component == "" ||
			strings.TrimRight(component, " .") != component ||
			!filepath.IsLocal(component) ||
			strings.ContainsAny(component, `<>:"|?*`) {
			return ErrInvalidLocation
		}

		current = filepath.Join(current, component)

		pointer, err := syscall.UTF16PtrFromString(current)

		if err != nil {
			return ErrInvalidLocation
		}

		attributes, err := syscall.GetFileAttributes(pointer)

		if err != nil ||
			attributes&reparsePoint != 0 ||
			attributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0 {
			return ErrInvalidLocation
		}
	}

	info, err := os.Lstat(directory)

	if err != nil ||
		!info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalidLocation
	}

	root, err := os.OpenRoot(directory)

	if err != nil {
		return ErrInvalidLocation
	}

	defer root.Close()

	// Do not accept an individual investigation directory
	// as the parent storage location.
	_, err = root.Lstat("incident.json")

	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return ErrInvalidLocation
	}

	return nil
}

func probeWriteAccess(root *os.Root) error {
	var randomBytes [16]byte

	if _, err := rand.Read(randomBytes[:]); err != nil {
		return err
	}

	name := ".storage-probe-" +
		hex.EncodeToString(randomBytes[:]) + ".tmp"

	file, err := root.OpenFile(
		name,
		os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0600,
	)

	if err != nil {
		return ErrInvalidLocation
	}

	_, writeErr := file.Write([]byte("storage validation\n"))
	syncErr := file.Sync()
	closeErr := file.Close()
	removeErr := root.Remove(name)

	if err := errors.Join(
		writeErr,
		syncErr,
		closeErr,
		removeErr,
	); err != nil {
		return errors.Join(ErrInvalidLocation, err)
	}

	return nil
}

// ValidateLocation checks the directory and its write access.
// Callers must check protected directory separation first.
func ValidateLocation(directory string) error {
	if err := InspectLocation(directory); err != nil {
		return err
	}

	root, err := os.OpenRoot(directory)

	if err != nil {
		return ErrInvalidLocation
	}

	defer root.Close()

	return probeWriteAccess(root)
}
