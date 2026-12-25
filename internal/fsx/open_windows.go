package fsx

import (
	"context"
	"errors"
	"os"
	"syscall"
	"unsafe"
)

const (
	errorSharingViolation syscall.Errno = 32
	errorLockViolation    syscall.Errno = 33
	errorMoreData         uintptr       = 234
)

// BeingWritten reports whether another program holds the file open without allowing
// others to read it, which is typical while a file is being written.
func BeingWritten(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return errors.Is(err, errorSharingViolation) || errors.Is(err, errorLockViolation)
	}
	f.Close()
	return false
}

var (
	rstrtmgr              = syscall.NewLazyDLL("rstrtmgr.dll")
	procRmStartSession    = rstrtmgr.NewProc("RmStartSession")
	procRmEndSession      = rstrtmgr.NewProc("RmEndSession")
	procRmRegisterResouce = rstrtmgr.NewProc("RmRegisterResources")
	procRmGetList         = rstrtmgr.NewProc("RmGetList")
)

// OpenFiles reports which of the given files are in use by some process. It asks the
// Restart Manager, which only reports and never disturbs the programs. The process names
// are not read yet (step 11); "" stands for an unknown process.
func OpenFiles(ctx context.Context, paths []string) (map[string][]string, error) {
	open := map[string][]string{}
	if len(paths) == 0 {
		return open, nil
	}
	if err := rstrtmgr.Load(); err != nil {
		return open, err
	}
	for _, p := range paths {
		if ctx.Err() != nil {
			return open, ctx.Err()
		}
		if inUse(p) {
			open[p] = []string{""}
		}
	}
	return open, nil
}

func inUse(path string) bool {
	var session uint32
	key := make([]uint16, 33) // CCH_RM_SESSION_KEY + 1
	if r, _, _ := procRmStartSession.Call(uintptr(unsafe.Pointer(&session)), 0, uintptr(unsafe.Pointer(&key[0]))); r != 0 {
		return false
	}
	defer procRmEndSession.Call(uintptr(session))

	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	names := []*uint16{name}
	if r, _, _ := procRmRegisterResouce.Call(uintptr(session), 1, uintptr(unsafe.Pointer(&names[0])), 0, 0, 0, 0); r != 0 {
		return false
	}
	var needed, count uint32
	var reasons uint32
	r, _, _ := procRmGetList.Call(uintptr(session), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&reasons)))
	return (r == errorMoreData || r == 0) && needed > 0
}
