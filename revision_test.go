package revision

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGetSizeAndMtimeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.bin")
	payload := make([]byte, 4097)
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	// Fixed wall time in whole microseconds: both NTFS and ext4 store it
	// exactly, so the tuple must echo it back bit for bit.
	want := time.Unix(1234567890, 500_000)
	if err := os.Chtimes(path, want, want); err != nil {
		t.Fatal(err)
	}
	got, err := Get(path)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Size != int64(len(payload)) {
		t.Fatalf("size %d want %d", got.Size, len(payload))
	}
	if got.MtimeNs != want.UnixNano() {
		t.Fatalf("mtime_ns %d want %d", got.MtimeNs, want.UnixNano())
	}
}

func TestMissingPathIsAnError(t *testing.T) {
	if _, err := Get(filepath.Join(t.TempDir(), "nope.bin")); err == nil {
		t.Fatal("missing path must return an error, like os.stat")
	}
}

// TestSameSizeEditIsDetectedByToken is the point of the whole tuple: when a
// file keeps its size and even its mtime, only the change token moves. This
// mirrors why the Python code reads ChangeTime instead of st_ctime on Windows.
func TestSameSizeEditIsDetectedByToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.bin")
	if err := os.WriteFile(path, []byte("v1-payload!!"), 0o644); err != nil {
		t.Fatal(err)
	}
	keep := time.Unix(1500000000, 0)
	if err := os.Chtimes(path, keep, keep); err != nil {
		t.Fatal(err)
	}
	before, err := Get(path)
	if err != nil {
		t.Fatalf("Get before: %v", err)
	}
	if before.Token == nil {
		t.Skip("host has no change-time support (mirrors revision_other.go)")
	}
	if before.MtimeNs != keep.UnixNano() {
		t.Fatalf("baseline mtime %d want %d", before.MtimeNs, keep.UnixNano())
	}

	// Rewrite with an identical length, then restore the exact mtime. Size and
	// mtime must look untouched; only the token may move. The Windows system
	// clock can hold one ChangeTime value across fast successive operations,
	// so retry briefly until time visibly moves (mirrors how real backups are
	// seconds apart anyway).
	for attempt := 0; ; attempt++ {
		if err := os.WriteFile(path, []byte("v2-payload!!"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, keep, keep); err != nil {
			t.Fatal(err)
		}
		var after Info
		after, err = Get(path)
		if err != nil {
			t.Fatalf("Get after: %v", err)
		}
		if after.Size != before.Size || after.MtimeNs != before.MtimeNs {
			t.Fatalf("size/mtime must be indistinguishable: %+v vs %+v", after, before)
		}
		if after.Token == nil {
			t.Fatal("token vanished on a supporting host")
		}
		if *after.Token != *before.Token {
			return // detected
		}
		if attempt >= 20 {
			t.Fatal("same-size edit with restored mtime must change the token")
		}
		time.Sleep(25 * time.Millisecond)
	}
}
