package update

import "golang.org/x/sys/windows"

func MarkReady() {}
func Install(path, version string, busy func() bool) error {
	if busy() {
		return ErrBusy
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// ShellExecute preserves the installer's UAC prompt. On cancellation the current app stays open.
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}
