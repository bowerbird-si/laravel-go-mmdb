package mmdb_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(mmdb.Version != "")
	// Output: true
}
