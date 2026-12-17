//go:build windows

// TestTheTokenIsNotCreationTime is the live half of what the measured Windows record says: the file is
// created, then written again at the same size so only ChangeTime moves, and the tuple's token is compared
// against the CreationTime read through the same struct by this test itself (not through changeToken's
// code path). The reference is explicit about it - src/github_backup/file_revision.py comments that "st_ctime
// historically represents creation time, not the NTFS ChangeTime we need" - and its own test suite keeps
// the same shape (evidence/test_file_revision_windows_fallback.py.reference refuses st_ctime_ns even when
// the native query failed). If someone ever "simplifies" changeToken to os.Stat's ctime, this is what stops them.
package revision

import (
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type basicInfoHere struct {
	CreationTime   int64
	LastAccessTime int64
	LastWriteTime  int64
	ChangeTime     int64
	Attributes     uint32
	padding        uint32
}

func readBasicInfo(t *testing.T, path string) basicInfoHere {
	t.Helper()

	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("UTF16PtrFromString(%s): %v", path, err)
	}
	handle, err := windows.CreateFile(pathPtr, 0x80,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil || handle == windows.InvalidHandle {
		t.Fatalf("CreateFile(%s): %v", path, err)
	}
	defer windows.CloseHandle(handle)

	getInfo := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetFileInformationByHandleEx")
	var info basicInfoHere
	ret, _, errno := getInfo.Call(uintptr(handle), 0, uintptr(unsafe.Pointer(&info)),
		uintptr(unsafe.Sizeof(info)))
	if ret == 0 {
		t.Fatalf("GetFileInformationByHandleEx(FileBasicInfo): %v", errno)
	}
	return info
}

func TestTheTokenIsNotCreationTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "same-size.bin")
	if err := os.WriteFile(path, []byte("first-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A second write of the same length moves ChangeTime only; creation stays where it was made. The
	// short wait is not politeness: on CI's virtualized disks the kernel hands out file timestamps at a
	// coarse tick, and both writes landed inside one tick there - ChangeTime then equals CreationTime and
	// nothing below can tell "right code" from "st_ctime code" apart (measured on run 50055589120).
	time.Sleep(150 * time.Millisecond)
	if err := os.WriteFile(path, []byte("second-content"), 0o644); err != nil {
		t.Fatal(err)
	}

	info := readBasicInfo(t, path)
	got, err := Get(path)
	if err != nil {
		t.Fatalf("Get(%s): %v", path, err)
	}
	if got.Token == nil {
		t.Skip("host has no change-time support; mirroring revision_other.go")
	}

	changeNs := uint64(info.ChangeTime) * 100
	if *got.Token != changeNs {
		t.Errorf("the token is %d but NTFS ChangeTime answers %d", *got.Token, changeNs)
	}
	if info.ChangeTime <= info.CreationTime {
		t.Skipf("this filesystem did not separate ChangeTime (%d) from CreationTime (%d), so the refusal "+
			"below proves nothing here; on real NTFS the rewrite moves ChangeTime",
			info.ChangeTime, info.CreationTime)
	}
	creationNs := uint64(info.CreationTime) * 100
	if *got.Token == creationNs {
		t.Errorf("the token is the CreationTime (%d ns since 1601): that is st_ctime wearing the wrong "+
			"name and cannot detect a same-size edit", creationNs)
	}
}
