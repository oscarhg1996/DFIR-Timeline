package browser

import (
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// windowsSystemDirectory retrieves the system directory
// using the Windows API rather than environment variables.
func windowsSystemDirectory() (string, error) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	getSystemDirectory := kernel32.NewProc(
		"GetSystemDirectoryW",
	)

	if err := getSystemDirectory.Find(); err != nil {
		return "", errBrowserLaunch
	}

	buffer := make([]uint16, 32768)

	length, _, _ := getSystemDirectory.Call(
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
	)

	runtime.KeepAlive(buffer)

	if length == 0 || length >= uintptr(len(buffer)) {
		return "", errBrowserLaunch
	}

	directory := syscall.UTF16ToString(
		buffer[:int(length)],
	)

	if !filepath.IsAbs(directory) {
		return "", errBrowserLaunch
	}

	return directory, nil
}

// openWindows asks Windows to open the validated URL
// using the registered default browser.
func openWindows(target string) error {
	if err := validateBrowserTarget(target); err != nil {
		return err
	}

	directory, err := windowsSystemDirectory()
	if err != nil {
		return err
	}

	shell32 := syscall.NewLazyDLL(
		filepath.Join(directory, "shell32.dll"),
	)

	shellExecute := shell32.NewProc("ShellExecuteW")

	if err := shellExecute.Find(); err != nil {
		return errBrowserLaunch
	}

	operation, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return errBrowserLaunch
	}

	destination, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return errBrowserLaunch
	}

	result, _, _ := shellExecute.Call(
		0,
		uintptr(unsafe.Pointer(operation)),
		uintptr(unsafe.Pointer(destination)),
		0,
		0,
		1,
	)

	runtime.KeepAlive(operation)
	runtime.KeepAlive(destination)

	if result <= 32 {
		return errBrowserLaunch
	}

	return nil
}

// openPlatform uses the native Windows URL handler.
func openPlatform(platform string, target string) error {
	if platform != "windows" {
		return errUnsupportedPlatform
	}

	return openWindows(target)
}
