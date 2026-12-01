package folderpicker

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	apartmentThreaded = 0x2
	disableOLE1DDE    = 0x4
	inProcessServer   = 0x1

	fosNoChangeDir   = 0x00000008
	fosPickFolders   = 0x00000020
	fosForceFileSys  = 0x00000040
	fosPathMustExist = 0x00000800
	fosDontAddRecent = 0x02000000

	sigdnFileSysPath = 0x80058000
	cancelledHRESULT = 0x800704C7
)

var ErrCancelled = errors.New(
	"directory selection cancelled",
)

var ole32 = syscall.NewLazyDLL("ole32.dll")

var (
	coInitializeEx   = ole32.NewProc("CoInitializeEx")
	coUninitialize   = ole32.NewProc("CoUninitialize")
	coCreateInstance = ole32.NewProc("CoCreateInstance")
	coTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

var clsidFileOpenDialog = syscall.GUID{
	Data1: 0xDC1C5A9C,
	Data2: 0xE88A,
	Data3: 0x4DDE,
	Data4: [8]byte{
		0xA5, 0xA1, 0x60, 0xF8,
		0x2A, 0x20, 0xAE, 0xF7,
	},
}

var iidFileOpenDialog = syscall.GUID{
	Data1: 0xD57C7288,
	Data2: 0xD4AD,
	Data3: 0x4768,
	Data4: [8]byte{
		0xBE, 0x02, 0x9D, 0x96,
		0x95, 0x32, 0xD9, 0x60,
	},
}

type comObject struct {
	vtable *[32]uintptr
}

func checkHRESULT(result uintptr) error {
	code := uint32(result)

	if code == cancelledHRESULT {
		return ErrCancelled
	}

	if code&0x80000000 != 0 {
		return fmt.Errorf(
			"Windows COM operation failed: 0x%08X",
			code,
		)
	}

	return nil
}

func (object *comObject) release() {
	syscall.SyscallN(
		object.vtable[2],
		uintptr(unsafe.Pointer(object)),
	)
}

// PickDirectory opens a native Windows folder selection
// dialog. It does not write configuration or investigation
// data. The returned path requires separate validation.
func PickDirectory() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	result, _, _ := coInitializeEx.Call(
		0,
		apartmentThreaded|disableOLE1DDE,
	)

	if err := checkHRESULT(result); err != nil {
		return "", err
	}

	defer coUninitialize.Call()

	var dialog *comObject

	result, _, _ = coCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		inProcessServer,
		uintptr(unsafe.Pointer(&iidFileOpenDialog)),
		uintptr(unsafe.Pointer(&dialog)),
	)

	if err := checkHRESULT(result); err != nil {
		return "", err
	}

	if dialog == nil {
		return "", errors.New("folder dialog unavailable")
	}

	defer dialog.release()

	// IFileDialog::GetOptions
	var options uint32

	result, _, _ = syscall.SyscallN(
		dialog.vtable[10],
		uintptr(unsafe.Pointer(dialog)),
		uintptr(unsafe.Pointer(&options)),
	)

	if err := checkHRESULT(result); err != nil {
		return "", err
	}

	options |= fosNoChangeDir |
		fosPickFolders |
		fosForceFileSys |
		fosPathMustExist |
		fosDontAddRecent

	// IFileDialog::SetOptions
	result, _, _ = syscall.SyscallN(
		dialog.vtable[9],
		uintptr(unsafe.Pointer(dialog)),
		uintptr(options),
	)

	if err := checkHRESULT(result); err != nil {
		return "", err
	}

	title, err := syscall.UTF16PtrFromString(
		"Select DFIR-Timeline Investigation Storage",
	)

	if err != nil {
		return "", err
	}

	// IFileDialog::SetTitle
	result, _, _ = syscall.SyscallN(
		dialog.vtable[17],
		uintptr(unsafe.Pointer(dialog)),
		uintptr(unsafe.Pointer(title)),
	)

	if err := checkHRESULT(result); err != nil {
		return "", err
	}

	// IModalWindow::Show
	result, _, _ = syscall.SyscallN(
		dialog.vtable[3],
		uintptr(unsafe.Pointer(dialog)),
		0,
	)

	if err := checkHRESULT(result); err != nil {
		return "", err
	}

	// IFileDialog::GetResult
	var item *comObject

	result, _, _ = syscall.SyscallN(
		dialog.vtable[20],
		uintptr(unsafe.Pointer(dialog)),
		uintptr(unsafe.Pointer(&item)),
	)

	if err := checkHRESULT(result); err != nil {
		return "", err
	}

	if item == nil {
		return "", errors.New("no directory selected")
	}

	defer item.release()

	// IShellItem::GetDisplayName
	var path *uint16

	result, _, _ = syscall.SyscallN(
		item.vtable[5],
		uintptr(unsafe.Pointer(item)),
		sigdnFileSysPath,
		uintptr(unsafe.Pointer(&path)),
	)

	if err := checkHRESULT(result); err != nil {
		return "", err
	}

	if path == nil {
		return "", errors.New("selected path unavailable")
	}

	defer coTaskMemFree.Call(
		uintptr(unsafe.Pointer(path)),
	)

	characters := make([]uint16, 0, 260)

	for index := 0; index < 32768; index++ {
		character := *(*uint16)(
			unsafe.Add(
				unsafe.Pointer(path),
				index*2,
			),
		)

		if character == 0 {
			directory := syscall.UTF16ToString(characters)

			if directory == "" {
				return "", errors.New("empty selected path")
			}

			return directory, nil
		}

		characters = append(characters, character)
	}

	return "", errors.New("selected path exceeds limit")
}
