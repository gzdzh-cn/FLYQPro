//go:build !windows

package clip

import (
	"errors"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func WriteText(text string) error {
	if !application.Get().Clipboard.SetText(text) {
		return errors.New("系统剪贴板写入失败")
	}
	return nil
}
