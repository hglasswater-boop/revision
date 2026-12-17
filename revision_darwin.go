//go:build darwin

package revision

import (
	"os"
	"syscall"
)

// changeToken mirrors _posix_change_token on macOS: st_ctime_ns via Ctimespec.
// BSD-family hosts can be added the same way once they matter.
func changeToken(_ string, fi os.FileInfo) *uint64 {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	token := uint64(st.Ctimespec.Sec)*1_000_000_000 + uint64(st.Ctimespec.Nsec)
	return &token
}
