"""Measure what the reference's file_revision tuple means on each host (revision token probe).

The point is the difference between st_ctime and the change token:

  * On nt, os.stat's st_ctime is CREATION time (the app's own comment in
    src/github_backup/file_revision.py says so) and _windows_change_token asks NTFS
    ChangeTime instead. After an edit that keeps the size AND pins the mtime back,
    the token must move, st_mtime_ns must not, and the token must not be st_ctime_ns.
  * On POSIX there is no separate query: _posix_change_token is st_ctime_ns, which a
    write moves by itself.

One script answers both hosts without branching except how the reference itself
branches (os.name). The token logic below is copied verbatim from
src/github_backup/file_revision.py so that this probe measures the same code shape;
it deliberately does not import the app package. Emit one JSON record per line.
"""

import json
import os
import sys
import tempfile

FIXED_MTIME = 1500000000


def emit(record):
    print(json.dumps(record, sort_keys=True))


def windows_change_token(absolute_path):
    # verbatim from file_revision._windows_change_token
    if os.name != "nt":
        return None
    try:
        import ctypes
        from ctypes import wintypes

        class FILE_BASIC_INFO(ctypes.Structure):
            _fields_ = [
                ("CreationTime", ctypes.c_longlong),
                ("LastAccessTime", ctypes.c_longlong),
                ("LastWriteTime", ctypes.c_longlong),
                ("ChangeTime", ctypes.c_longlong),
                ("FileAttributes", wintypes.DWORD),
            ]

        kernel32 = ctypes.WinDLL("kernel32", use_last_error=True)
        kernel32.CreateFileW.restype = wintypes.HANDLE
        kernel32.CreateFileW.argtypes = [
            wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD,
            ctypes.c_void_p, wintypes.DWORD, wintypes.DWORD, wintypes.HANDLE,
        ]
        kernel32.GetFileInformationByHandleEx.restype = wintypes.BOOL
        kernel32.GetFileInformationByHandleEx.argtypes = [
            wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD,
        ]
        kernel32.CloseHandle.argtypes = [wintypes.HANDLE]

        handle = kernel32.CreateFileW(
            absolute_path, 0x0080, 0x00000001 | 0x00000002 | 0x00000004,
            None, 3, 0x02000000, None,
        )
        invalid_handle = ctypes.c_void_p(-1).value
        if handle is None or handle == invalid_handle:
            return None
        try:
            info = FILE_BASIC_INFO()
            if not kernel32.GetFileInformationByHandleEx(handle, 0, ctypes.byref(info), ctypes.sizeof(info)):
                return None
            return int(info.ChangeTime) * 100
        finally:
            kernel32.CloseHandle(handle)
    except Exception:
        return None


def revision_token(path, st):
    # verbatim shape of file_revision.revision_token_for_path
    if os.name == "nt":
        return windows_change_token(path)
    value = getattr(st, "st_ctime_ns", None)
    if value is not None:
        return int(value)
    value = getattr(st, "st_ctime", None)
    return int(value * 1_000_000_000) if value is not None else None


def snapshot(path):
    st = os.stat(path)
    return {
        "size": int(st.st_size),
        "mtime_ns": int(getattr(st, "st_mtime_ns", int(st.st_mtime * 1_000_000_000))),
        "ctime_ns": int(getattr(st, "st_ctime_ns", int(st.st_ctime * 1_000_000_000))) if hasattr(st, "st_ctime") else None,
        "token": revision_token(path, st),
    }


def main():
    emit({
        "kind": "identity",
        "implementation": sys.implementation.name,
        "version": ".".join(str(p) for p in sys.version_info[:3]),
        "os_name": os.name,
        "sys_platform": sys.platform,
    })

    root = tempfile.mkdtemp(prefix="gb-revision-")
    path = os.path.join(root, "x.bin")
    with open(path, "wb") as handle:
        handle.write(b"A" * 64)
    os.utime(path, (FIXED_MTIME, FIXED_MTIME))

    before = snapshot(path)
    emit({"kind": "before", **before})

    # Same size, same mtime back on purpose: only the change may move.
    with open(path, "r+b") as handle:
        handle.seek(0)
        handle.write(b"B" * 64)
        handle.flush()
    os.utime(path, (FIXED_MTIME, FIXED_MTIME))

    after = snapshot(path)
    emit({"kind": "after", **after})

    token_known = before["token"] is not None and after["token"] is not None
    summary = {
        "kind": "summary",
        "token_known_before": before["token"] is not None,
        "token_moved_on_same_size_edit": token_known and after["token"] != before["token"],
        "mtime_held": before["mtime_ns"] == after["mtime_ns"] == FIXED_MTIME * 1_000_000_000,
        "token_equals_ctime_before": before["token"] == before["ctime_ns"],
        "token_equals_ctime_after": after["token"] == after["ctime_ns"],
        "size_held": before["size"] == after["size"] == 64,
    }
    emit(summary)


if __name__ == "__main__":
    main()
