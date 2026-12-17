//go:build windows

package revision

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTokenAvailableOnNTFS(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.bin")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Get(path)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Token == nil {
		t.Fatal("ChangeTime query failed on NTFS; fail-closed paths would fire constantly")
	}
	// The token is nanoseconds since 1601. The offset from the Unix epoch is
	// exactly 11644473600s, so today's values sit near 1.34e19 — only unsigned
	// math holds them, and a unit mistake lands orders of magnitude off.
	since1601 := uint64(time.Now().Unix()+11_644_473_600) * 1_000_000_000
	low := since1601 - 3600*1_000_000_000
	high := since1601 + 3600*1_000_000_000
	if *got.Token < low || *got.Token > high {
		t.Fatalf("token %d outside plausible ns-since-1601 range", *got.Token)
	}
}
