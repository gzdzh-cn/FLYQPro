//go:build (!darwin && !windows) || ios

package clip

func Write([]byte) error              { return invalid }
func Read() ([]string, []byte, error) { return nil, nil, nil }
