//go:build windows

package setupelevation

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Native prerequisite query, BEFORE CLR/staging. Does not install/download a
// runtime, configure services, repair registry or accept a publisher by metadata.
func Requirements() error {
	version := windows.RtlGetVersion()
	if version.MajorVersion < 10 || version.BuildNumber < 14393 {
		return ErrElevation
	}
	// .NET Framework4.8 minimum Release across supported Windows SKUs. Fixed HKLM
	// system view, never PATH/WINDIR/COMPLUS/DOTNET environment or adjacent config.
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\NET Framework Setup\NDP\v4\Full`, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err != nil {
		return ErrElevation
	}
	release, kind, queryErr := key.GetIntegerValue("Release")
	closeErr := key.Close()
	if queryErr != nil || closeErr != nil || kind != registry.DWORD || release < 528040 {
		return ErrElevation
	}
	return nil
}
