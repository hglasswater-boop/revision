//go:build linux

package revision

import (
	"os"
	"syscall"
)

// changeToken mirrors _posix_change_token: st_ctime_ns when present, which is
// always the case on Linux; the Python fallback (st_ctime seconds) is not
// reachable here.
func changeToken(_ string, fi os.FileInfo) *uint64 {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	token := uint64(st.Ctim.Sec)*1_000_000_000 + uint64(st.Ctim.Nsec)
	return &token
}
