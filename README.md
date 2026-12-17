# revision: the change-token tuple `github_backup/file_revision.py` derives, as a Go package

Detects the edit that size and mtime both miss. The tuple is `(size, mtime_ns, change_token)`, and the
token is deliberately host-local, exactly like the Python module:

| file | the question | the reference answer it follows |
| --- | --- | --- |
| `revision.go` | what is the tuple, and what does an unknown token mean? | `file_revision.revision()` / `revision_token_for_path()`. A nil token means unknown, not unchanged: every caller must treat it as changed (fail closed), which mirrors the module's broad `except` returning None. |
| `revision_windows.go` | what is "changed" on Windows? | `_windows_change_token`: `CreateFileW(0x80, OPEN_EXISTING, FILE_FLAG_BACKUP_SEMANTICS)` then `GetFileInformationByHandleEx(FileBasicInfo)` -> `ChangeTime * 100`. Not `st_ctime`: the module's own comment says Windows' `st_ctime` "historically represents creation time", and its test (`evidence/test_file_revision_windows_fallback.py.reference`) refuses it even when the native query failed. |
| `revision_linux.go` / `revision_darwin.go` | and on POSIX hosts? | `_posix_change_token` is `st_ctime_ns` - no separate query exists there, so a write moves it by itself. |
| `revision_other.go` | unsupported hosts? | nil, like the reference's failure path: safe but pessimistic. |

Tokens are unsigned: NTFS ChangeTime counts from 1601, so current values exceed `int64` (Python keeps
them as bigint). And tokens are only comparable against tokens taken on the **same kind of host** -
that calendar is 11,644,473,600 s (369 years) ahead of the Unix one, and the records below show it
directly: the nt record's `token` and `ctime_ns` describe the same instant and differ by exactly that
offset, because Python converts `st_ctime` to Unix nanoseconds while the token stays on 1601.

The application this exists for is [github_backup-go](https://github.com/hglasswater-boop/github_backup-go);
its `internal/contenthash`, `internal/executor`, `internal/movedetect`, `internal/remotecache`,
`internal/scoped` and `internal/staged` consume `Get`.

## The measured records

Two interpreters were asked the same question - write a file, pin its mtime back, rewrite it at the same
size, report the tuple - and both answers are kept in `evidence/`:

| record | interpreter | what it proves |
| --- | --- | --- |
| `gb_probe_revision_token_app_py311.txt` | CPython 3.11.9 on Windows (the authority, `os.name=nt`) | `token_known_before=true`, `token_moved_on_same_size_edit=true`, `mtime_held=true`, `size_held=true`, and `token_equals_ctime_{before,after}=false`: the token is **not** `st_ctime_ns` here (13441984064701345500 vs creation 1797510464701345500 - two different calendars wearing similar-looking numbers). |
| `gb_probe_revision_token_sys_py312.txt` | CPython 3.12.3 in WSL (`os.name=posix`) | `token == st_ctime_ns` exactly, before and after; the write moves it on its own. |
| `file_revision.py.reference` | source text | the module as extracted (same path it has in the app: `src/github_backup/file_revision.py`). |
| `test_file_revision_windows_fallback.py.reference` | app test suite | the fail-closed rule this package keeps: with `os.name=nt` patched and `_windows_change_token` forced to None, the answer is None even though the stat object carries `st_ctime_ns=999`. |
| `gb-probe-revision-token.py` | both hosts | the script that produced the two token records; re-running it is how these rules get checked when something moves. |

`token_records_test.go` replays those records - the shape, not the timestamps: which fields were equal on
which kind of host, which moved, and which band each token belongs to. `token_creation_windows_test.go`
is the live half: on any Windows host it creates a file, waits, rewrites it at the same size, and asserts
the tuple's token equals `ChangeTime*100` read through a second `GetFileInformationByHandleEx` while
refusing `CreationTime*100`. Verified by mutation: pointing `revision_windows.go` at `info.CreationTime`
makes that test fail with both numbers named. When the host does not separate the two timestamps - CI's
virtualized disk hands out file times at a coarse tick, and both writes landed inside one tick on run
50055589120 - the test says so and skips rather than pretending; the record tests stay the contract.

## Gates

CI runs ubuntu + windows (`go vet`, tests, `-race` where a C toolchain exists). The extraction itself was
also checked once from this repo against Go on WSL2 (vet, tests twice, `-race`): all clean, 2026-12-17.
