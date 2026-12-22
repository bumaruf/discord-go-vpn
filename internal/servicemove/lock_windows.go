package servicemove

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TryLock opens path sharing it with nobody, which answers ErrLocked to everyone else until
// release or the process's end, however it ends. A named mutex would let any user create it
// first and block every install; only an administrator creates files in Program Files, and
// the file's own access list keeps the others from opening it.
func TryLock(path string) (release func(), err error) {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;SY)(A;;FA;;;BA)")
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE|windows.DELETE, 0, sa,
		windows.OPEN_ALWAYS, windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	switch {
	// Access is denied for an instant while a released file is being deleted.
	case errors.Is(err, windows.ERROR_SHARING_VIOLATION), errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return nil, ErrLocked
	case err != nil:
		return nil, err
	}
	return func() { _ = windows.CloseHandle(h) }, nil
}
