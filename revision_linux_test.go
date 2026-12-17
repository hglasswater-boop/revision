//go:build linux

package revision

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestTokenMatchesCTimeNS(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.bin")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Get(path)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Token == nil {
		t.Fatal("POSIX hosts must always produce a change token")
	}
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		t.Fatal(err)
	}
	want := uint64(st.Ctim.Sec)*1_000_000_000 + uint64(st.Ctim.Nsec)
	if *got.Token != want {
		t.Fatalf("token %d want st_ctime_ns %d", *got.Token, want)
	}
}
