//go:build !linux && !windows && !darwin

package revision

import "os"

// changeToken is not implemented on this POSIX host yet (bsd family, aix).
// Returning nil makes every caller treat the file as changed, which is safe
// but pessimistic; add a proper implementation before running here.
func changeToken(_ string, _ os.FileInfo) *uint64 { return nil }
