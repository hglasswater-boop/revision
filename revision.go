// Package revision mirrors github_backup/file_revision.py: it derives the
// (size, mtime_ns, change_token) tuple used to detect same-size/same-mtime
// edits. The token unit convention is host-local on purpose, exactly like the
// Python code: POSIX hosts report st_ctime_ns (Unix epoch), Windows hosts
// report NTFS ChangeTime converted from 100ns ticks since 1601. Tokens are
// only ever compared against tokens taken on the same kind of host.
package revision

import (
	"errors"
	"fmt"
	"math"
	"os"
)

// Info is the tuple file_revision() returns. Token == nil means unknown and
// happens when the platform change-time query is unavailable or fails: native
// failures on Windows, unsupported hosts in revision_other.go. Callers must
// treat an unknown token as "changed" (fail closed), never as "unchanged".
//
// Tokens are unsigned 64-bit nanoseconds. NTFS ChangeTime is counted since
// 1601, so current values exceed int64 (Python stores them as bigint); a
// signed int64 would overflow. Wrapping past MaxUint64 ns (~5700 years from
// 1601) is not reachable here. POSIX ctime_ns fits either way; pre-1970
// timestamps wrap in the same deterministic way on every run, so comparisons
// stay correct — but compare tokens only within one host kind, exactly like
// the Python code does.
type Info struct {
	Size    int64
	MtimeNs int64
	Token   *uint64
}

// Get stats a path and builds the tuple. Like Python, a stat failure is an
// error, not a zeroed tuple.
func Get(path string) (Info, error) {
	fi, err := os.Stat(path) // follows symlinks, matching os.stat
	if err != nil {
		return Info{}, fmt.Errorf("revision: stat %s: %w", path, err)
	}
	return FromInfo(path, fi)
}

// FromInfo reuses an already captured stat, as Python's revision functions do.
func FromInfo(path string, fi os.FileInfo) (Info, error) {
	mtime, err := MtimeNs(fi)
	if err != nil {
		return Info{}, err
	}
	return Info{
		Size:    fi.Size(),
		MtimeNs: mtime,
		Token:   changeToken(path, fi),
	}, nil
}

var ErrTimestampRange = errors.New("revision: modification time exceeds int64 nanoseconds")

// MtimeNs validates time.Time before conversion; UnixNano silently wraps for
// dates outside 1677..2262, whereas Python integers retain the full timestamp.
func MtimeNs(fi os.FileInfo) (int64, error) {
	t := fi.ModTime()
	seconds, nanos := t.Unix(), int64(t.Nanosecond())
	const billion int64 = 1000000000
	const minSecond int64 = math.MinInt64 / billion
	const maxSecond int64 = math.MaxInt64 / billion
	if seconds < minSecond-1 || seconds > maxSecond {
		return 0, ErrTimestampRange
	}
	if seconds == minSecond-1 {
		const minimumNanos int64 = billion + math.MinInt64%billion
		if nanos < minimumNanos {
			return 0, ErrTimestampRange
		}
		return math.MinInt64 + (nanos - minimumNanos), nil
	}
	if seconds == maxSecond && nanos > math.MaxInt64%billion {
		return 0, ErrTimestampRange
	}
	return seconds*billion + nanos, nil
}
