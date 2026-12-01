//go:build windows

package incident

import (
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

func openEvidencePlatform(target string) error {
	if !filepath.IsAbs(target) {
		return ErrEvidenceOpenFailed
	}

	kernel32 := syscall.NewLazyDLL("kernel32.dll")

	systemDirectory := kernel32.NewProc(
		"GetSystemDirectoryW",
	)

	if err := systemDirectory.Find(); err != nil {
		return ErrEvidenceOpenFailed
	}

	buffer := make([]uint16, 32768)

	length, _, _ := systemDirectory.Call(
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
	)

	runtime.KeepAlive(buffer)

	if length == 0 || length >= uintptr(len(buffer)) {
		return ErrEvidenceOpenFailed
	}

	directory := syscall.UTF16ToString(
		buffer[:int(length)],
	)

	if !filepath.IsAbs(directory) {
		return ErrEvidenceOpenFailed
	}

	shell32 := syscall.NewLazyDLL(
		filepath.Join(directory, "shell32.dll"),
	)

	shellExecute := shell32.NewProc("ShellExecuteW")

	if err := shellExecute.Find(); err != nil {
		return ErrEvidenceOpenFailed
	}

	operation, err := syscall.UTF16PtrFromString("open")

	if err != nil {
		return ErrEvidenceOpenFailed
	}

	destination, err := syscall.UTF16PtrFromString(target)

	if err != nil {
		return ErrEvidenceOpenFailed
	}

	workingDirectory, err := syscall.UTF16PtrFromString(
		directory,
	)

	if err != nil {
		return ErrEvidenceOpenFailed
	}

	result, _, _ := shellExecute.Call(
		0,
		uintptr(unsafe.Pointer(operation)),
		uintptr(unsafe.Pointer(destination)),
		0,
		uintptr(unsafe.Pointer(workingDirectory)),
		1,
	)

	runtime.KeepAlive(operation)
	runtime.KeepAlive(destination)
	runtime.KeepAlive(workingDirectory)

	if result <= 32 {
		return ErrEvidenceOpenFailed
	}

	return nil
}
