//go:build !unix

package mmdb

import "os"

// openInput opens path for reading. Open refuses anything that is not a regular file.
func openInput(path string) (*os.File, error) {
	return os.Open(path)
}
