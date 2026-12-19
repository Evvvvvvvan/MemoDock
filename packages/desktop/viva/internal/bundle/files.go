//go:build !windows || !memodock_bundle

package bundle

import "os"

const Embedded = false

func ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
