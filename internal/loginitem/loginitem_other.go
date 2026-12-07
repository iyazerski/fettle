//go:build !darwin

package loginitem

func BundleOf(string) (string, bool) { return "", false }
func Enabled() bool                  { return false }
func Enable() error                  { return nil }
func Disable() error                 { return nil }
