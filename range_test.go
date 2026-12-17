package revision

import (
	"errors"
	"math"
	"os"
	"testing"
	"time"
)

type timedInfo struct{ mtime time.Time }

func (i timedInfo) Name() string       { return "test" }
func (i timedInfo) Size() int64        { return 0 }
func (i timedInfo) Mode() os.FileMode  { return 0600 }
func (i timedInfo) ModTime() time.Time { return i.mtime }
func (i timedInfo) IsDir() bool        { return false }
func (i timedInfo) Sys() any           { return nil }

func TestMtimeNanosecondBounds(t *testing.T) {
	for _, want := range []int64{math.MinInt64, -1, 0, 1, math.MaxInt64} {
		got, err := MtimeNs(timedInfo{time.Unix(0, want)})
		if err != nil || got != want {
			t.Fatal(want, got, err)
		}
	}
	for _, outside := range []time.Time{time.Unix(9223372036, 854775808), time.Unix(-9223372037, 145224191), time.Date(2300, 1, 1, 0, 0, 0, 0, time.UTC)} {
		if _, err := MtimeNs(timedInfo{outside}); !errors.Is(err, ErrTimestampRange) {
			t.Fatal("out-of-range timestamp accepted", outside, err)
		}
	}
}
