//go:build windows

package history

func Append(path string, entry Entry) error {
	return ErrUnsupportedPlatform
}
