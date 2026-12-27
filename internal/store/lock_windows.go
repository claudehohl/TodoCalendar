package store

import (
	"errors"
	"syscall"
)

// ERROR_SHARING_VIOLATION, which package syscall does not name.
const sharingViolation syscall.Errno = 32

// lock opens a lock file that it shares with nobody: a second instance
// cannot open it. Windows closes it when the process ends, however it ends,
// so a crash leaves no stale lock.
func lock(path string) (func(), error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, sharingViolation) {
		return nil, ErrLocked
	}
	if err != nil {
		return nil, err
	}
	return func() { syscall.CloseHandle(h) }, nil
}
