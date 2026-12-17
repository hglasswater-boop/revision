//go:build windows

package revision

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

type fileBasicInfo struct {
	CreationTime     int64
	LastAccessTime   int64
	LastWriteTime    int64
	ChangeTime       int64
	FileAttributes   uint32
	_reservedPadding uint32
}

var kernel32GetFileInformationByHandleEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetFileInformationByHandleEx")

// changeToken mirrors _windows_change_token: read NTFS ChangeTime through a
// handle without opening the file for IO. Python's os.stat st_ctime on Windows
// is creation time and must not be used here. Every failure — including a
// failed syscall resolution, which LazyProc reports by panicking — yields nil
// so callers fail closed, matching Python's broad except.
func changeToken(path string, _ os.FileInfo) *uint64 {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	handle, err := windows.CreateFile(
		pathPtr,
		0x80, // FILE_READ_ATTRIBUTES exactly like Python; broader access (GENERIC_READ) would fail on ACLs Python can read
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS, // required for directories too
		0,
	)
	if err != nil || handle == windows.InvalidHandle {
		return nil
	}
	defer windows.CloseHandle(handle)

	// Like Python's broad except: a missing export must degrade to unknown,
	// never panic (LazyProc.Call panics when unresolved).
	// Like Python's broad except: lazy procedure resolution panics when the
	// export cannot be found; convert that into an unknown token instead.
	var out *uint64
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				out = nil
			}
		}()
		var info fileBasicInfo
		ret, _, errno := kernel32GetFileInformationByHandleEx.Call(
			uintptr(handle),
			0, // FileBasicInfo
			uintptr(unsafe.Pointer(&info)),
			uintptr(unsafe.Sizeof(info)),
		)
		if ret == 0 {
			_ = errno
			return
		}
		token := uint64(info.ChangeTime) * 100 // 100ns ticks since 1601 -> ns (matches Python bigint math)
		out = &token
	}()
	return out
}
