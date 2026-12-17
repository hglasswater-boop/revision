// The measured records are what these tests ask: they replay the answers the reference interpreters gave
// about a same-size edit with the mtime pinned back, and stop if those answers say something else than
// this package was extracted for. The numbers themselves are host timestamps and cannot be replayed -
// what is checked is the shape: which values were equal on which kind of host, and which moved.
package revision

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const (
	recordOnNt    = "evidence/gb_probe_revision_token_app_py311.txt" // CPython 3.11.9 on Windows, os.name=nt
	recordOnPosix = "evidence/gb_probe_revision_token_sys_py312.txt" // CPython 3.12.3 in WSL, os.name=posix
)

type probeRows struct {
	identity map[string]any
	before   map[string]any
	after    map[string]any
	summary  map[string]any
}

// openProbe reads one token record into its four kinds of line. A malformed line is a probe bug worth
// stopping on, not something to walk past.
func openProbe(t *testing.T, path string) probeRows {
	t.Helper()

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("open %s: %v (this record is what the extracted rule was measured from; regenerate it "+
			"with evidence/gb-probe-revision-token.py on the interpreter named beside it)", path, err)
	}

	var rows probeRows
	line := 0
	for _, raw := range strings.Split(string(text), "\n") {
		line++
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(raw), &row); err != nil {
			t.Fatalf("%s line %d is not JSON (%v): %.80s", path, line, err, raw)
		}
		switch stringValue(row["kind"]) {
		case "identity":
			rows.identity = row
		case "before":
			rows.before = row
		case "after":
			rows.after = row
		case "summary":
			rows.summary = row
		}
	}
	if rows.identity == nil || rows.before == nil || rows.after == nil || rows.summary == nil {
		t.Fatalf("%s does not hold identity/before/after/summary lines", path)
	}
	return rows
}

func stringValue(v any) string {
	text, ok := v.(string)
	if !ok {
		return ""
	}
	return text
}

// numberValue reads a JSON number. The probes write every measurement as an integer; false means the field
// was absent or null, which on nt ("unknown token") is a different answer from a wrong one.
func numberValue(t *testing.T, row map[string]any, key string) (uint64, bool) {
	t.Helper()
	value, ok := row[key]
	if !ok || value == nil {
		return 0, false
	}
	number, ok := value.(float64)
	if !ok {
		t.Fatalf("%s: %v is not a number", key, value)
	}
	return uint64(number), true
}

func TestWindowsRecordSaysCreationIsNotTheChange(t *testing.T) {
	rows := openProbe(t, recordOnNt)

	if got := stringValue(rows.identity["os_name"]); got != "nt" {
		t.Fatalf("this file is read as the Windows half but says os_name=%s", got)
	}
	if got := stringValue(rows.identity["version"]); got != "3.11.9" {
		t.Errorf("the record names interpreter %s; this package was extracted against 3.11.9 - "+
			"re-measure with evidence/gb-probe-revision-token.py if the reference moved", got)
	}

	wantSummary := map[string]bool{
		"token_known_before":            true,
		"token_moved_on_same_size_edit": true,
		"mtime_held":                    true,
		"size_held":                     true,
		"token_equals_ctime_before":     false,
		"token_equals_ctime_after":      false,
	}
	for key, want := range wantSummary {
		got, ok := rows.summary[key].(bool)
		if !ok || got != want {
			t.Errorf("the record's summary says %s=%v; the rule this package follows needs %s=%v: "+
				"on Windows st_ctime is creation time and must not stand in for ChangeTime", key, got, key, want)
		}
	}

	// The numbers behind those flags, restated so a future edit of the record cannot slip past the
	// booleans: mtime and size are equal before and after while creation stays put and the token moves.
	beforeMtime, _ := numberValue(t, rows.before, "mtime_ns")
	afterMtime, _ := numberValue(t, rows.after, "mtime_ns")
	beforeToken, hadBefore := numberValue(t, rows.before, "token")
	afterToken, hadAfter := numberValue(t, rows.after, "token")
	beforeCtime, hadCtime := numberValue(t, rows.before, "ctime_ns")
	if !hadBefore || !hadAfter || !hadCtime {
		t.Fatal("the Windows record should carry a token and a ctime; rejecting that pair is what the " +
			"extraction turned down (see evidence/test_file_revision_windows_fallback.py.reference)")
	}
	if beforeMtime != afterMtime {
		t.Fatalf("the probe did not pin the mtime back (%d then %d), so its row proves nothing", beforeMtime, afterMtime)
	}
	if beforeToken == afterToken {
		t.Error("the same-size edit did not move ChangeTime in the record, so it proves nothing")
	}
	if beforeToken == beforeCtime {
		t.Error("the record's token equals st_ctime_ns: that is creation time wearing the wrong name")
	}
}

func TestPosixRecordUsesCTimeAsTheToken(t *testing.T) {
	rows := openProbe(t, recordOnPosix)

	if got := stringValue(rows.identity["os_name"]); got != "posix" {
		t.Fatalf("this file is read as the POSIX half but says os_name=%s", got)
	}

	beforeToken, hadBefore := numberValue(t, rows.before, "token")
	beforeCtime, hadCtime := numberValue(t, rows.before, "ctime_ns")
	afterToken, hadAfter := numberValue(t, rows.after, "token")
	afterCtime, hadAfterCtime := numberValue(t, rows.after, "ctime_ns")
	if !hadBefore || !hadCtime || !hadAfter || !hadAfterCtime {
		t.Fatal("the POSIX record must carry token and ctime values; on that host they are the same number")
	}
	if beforeToken != beforeCtime || afterToken != afterCtime {
		t.Errorf("the record's token differs from st_ctime_ns (%d/%d then %d/%d); _posix_change_token reads "+
			"exactly that field, so a difference belongs to the probe or the platform - re-measure",
			beforeToken, beforeCtime, afterToken, afterCtime)
	}
	if beforeToken == afterToken {
		t.Error("st_ctime did not move across the edit in the record, so it proves nothing")
	}
}

// TestTokenCalendarsAreNotCrossHostComparable keeps the unit trap visible: posix tokens are nanoseconds
// since 1970 and nt tokens are nanoseconds since 1601 (11644473600 s apart). Any code that compared a
// token taken on one kind of host with one taken on the other would be wrong at the unit level, not at
// an edge-case level - the records themselves sit in two different bands.
func TestTokenCalendarsAreNotCrossHostComparable(t *testing.T) {
	ntText, err := os.ReadFile(recordOnNt)
	if err != nil {
		t.Fatalf("%v", err)
	}
	posixText, err := os.ReadFile(recordOnPosix)
	if err != nil {
		t.Fatalf("%v", err)
	}

	const unixBandStart uint64 = 1_700_000_000_000_000_000 // ns as of 2023-ish on the Unix calendar
	const offsetSeconds uint64 = 11_644_473_600            // 1601..1970 in seconds
	const ntBandStart uint64 = unixBandStart + offsetSeconds*1_000_000_000

	var ntToken, posixToken uint64
	for _, line := range strings.Split(string(ntText), "\n") {
		if strings.Contains(line, `"kind": "before"`) {
			var row map[string]any
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				t.Fatalf("nt before row: %v", err)
			}
			ntToken, _ = numberValue(t, row, "token")
		}
	}
	for _, line := range strings.Split(string(posixText), "\n") {
		if strings.Contains(line, `"kind": "before"`) {
			var row map[string]any
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				t.Fatalf("posix before row: %v", err)
			}
			posixToken, _ = numberValue(t, row, "token")
		}
	}
	if ntToken == 0 || posixToken == 0 {
		t.Fatal("no token was read from the two records")
	}
	if posixToken >= unixBandStart && posixToken < ntBandStart {
		t.Logf("the POSIX token sits on the Unix calendar (%d)", posixToken)
	} else {
		t.Errorf("posix token %d is not in the Unix band; the record or the calendar changed shape", posixToken)
	}
	if ntToken >= ntBandStart {
		t.Logf("the Windows token sits on the 1601 calendar (%d)", ntToken)
	} else {
		t.Errorf("nt token %d is not above the 1601 offset; it would need a signed comparison and this "+
			"package says unsigned (Python keeps these as bigint)", ntToken)
	}
}
