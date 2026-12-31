//go:build !windows && !darwin

package update

import "errors"

func MarkReady() {}
func Install(path, version string, busy func() bool) error {
	return errors.New("当前平台请手动安装")
}
