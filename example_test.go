package mmdb_test

import (
	"fmt"
	"path/filepath"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	reader, err := mmdb.Open(filepath.Join("testdata", "conformance", "dbs", "synth_ipv4_24.mmdb"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = reader.Close() }()

	record, found, prefixLen, err := reader.GetWithPrefixLen("192.0.2.10")
	if err != nil {
		panic(err)
	}
	if !found {
		fmt.Println("not found")
		return
	}

	city, _ := record.Path("city", "names", "en")
	cityName, _ := city.AsString()
	country, _ := record.Path("country", "iso_code")
	isoCode, _ := country.AsString()

	fmt.Printf("%s, %s (/%d)\n", cityName, isoCode, prefixLen)
	// Output: Aurelia, XA (/25)
}
