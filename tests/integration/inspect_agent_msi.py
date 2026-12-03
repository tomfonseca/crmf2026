"""Read-only Windows Installer database inspection. DOES NOT INSTALL an MSI."""
from __future__ import annotations

import ctypes
from ctypes import wintypes
import json
from pathlib import Path
import sys


def inspect(path: Path) -> dict[str, object]:
    if sys.platform != "win32":
        raise RuntimeError("Windows read-only MSI API required")
    msi = ctypes.WinDLL("msi.dll", winmode=0x800)
    handle = wintypes.UINT
    declarations = {
        "MsiOpenDatabaseW": ([wintypes.LPCWSTR, wintypes.LPCWSTR, ctypes.POINTER(handle)], wintypes.UINT),
        "MsiDatabaseOpenViewW": ([handle, wintypes.LPCWSTR, ctypes.POINTER(handle)], wintypes.UINT),
        "MsiViewExecute": ([handle, handle], wintypes.UINT),
        "MsiViewFetch": ([handle, ctypes.POINTER(handle)], wintypes.UINT),
        "MsiRecordGetStringW": ([handle, wintypes.UINT, wintypes.LPWSTR, ctypes.POINTER(wintypes.DWORD)], wintypes.UINT),
        "MsiCloseHandle": ([handle], wintypes.UINT),
    }
    for name, (arguments, result) in declarations.items():
        getattr(msi, name).argtypes = arguments
        getattr(msi, name).restype = result
    database = handle()
    # Null persist mode is MSIDBOPEN_READONLY. No installation/configuration API.
    if msi.MsiOpenDatabaseW(str(path.resolve()), None, ctypes.byref(database)):
        raise RuntimeError("cannot inspect laboratory MSI")

    def query(sql: str, columns: int) -> list[list[str]]:
        view = handle()
        if msi.MsiDatabaseOpenViewW(database, sql, ctypes.byref(view)):
            raise RuntimeError("MSI view unavailable")
        try:
            if msi.MsiViewExecute(view, 0):
                raise RuntimeError("MSI view execution unavailable")
            rows = []
            while True:
                record = handle()
                result = msi.MsiViewFetch(view, ctypes.byref(record))
                if result == 259:
                    return rows
                if result:
                    raise RuntimeError("MSI row unavailable")
                try:
                    row = []
                    for index in range(1, columns + 1):
                        size = wintypes.DWORD(8192)
                        buffer = ctypes.create_unicode_buffer(size.value)
                        if msi.MsiRecordGetStringW(record, index, buffer, ctypes.byref(size)):
                            raise RuntimeError("MSI field unavailable")
                        row.append(buffer.value)
                    rows.append(row)
                finally:
                    msi.MsiCloseHandle(record)
        finally:
            msi.MsiCloseHandle(view)

    try:
        services = query("SELECT `Name`,`StartType`,`StartName`,`Arguments`,`Password` FROM `ServiceInstall`", 5)
        assert services == [["CRMFAgent", "3", "NT SERVICE\\CRMFAgent", 'service --state "[CommonAppDataFolder]CRMF"', ""]], "unsafe service configuration"
        properties = dict(query("SELECT `Property`,`Value` FROM `Property`", 2))
        assert "LABORATORIO" in properties["ProductName"]
        assert not {"PAIRING_CODE", "DB_PASSWORD", "DB_USER", "API_URL"}.intersection(properties), "credential properties"
        files = query("SELECT `FileName` FROM `File`", 1)
        assert len(files) == 2 and {f[0].split("|")[-1] for f in files} == {"agent.exe", "updater.exe"}
        assert not query("SELECT `Name` FROM `_Tables` WHERE `Name`='CustomAction'", 1), "unexpected executable custom actions"
        assert not query("SELECT `Name` FROM `_Tables` WHERE `Name`='RemoveFile'", 1), "unexpected data cleanup"
        return {"read_only_inspection": True, "installed": False, "lab_only": True, "demand_start": True, "services": [row[0] for row in services], "credential_properties": False, "product_code": properties["ProductCode"]}
    finally:
        msi.MsiCloseHandle(database)


if __name__ == "__main__":
    for argument in sys.argv[1:]:
        print(json.dumps(inspect(Path(argument))))
