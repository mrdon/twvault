package dos

import "golang.org/x/sys/windows"

// underWine reports whether the tests run under Wine, which doesn't make
// locked ranges refuse other handles' reads and writes as Windows does.
func underWine() bool {
	return windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil
}
