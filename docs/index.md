# laravel-go-mmdb

Independent Go implementation of the behaviour of [`maxmind-db/reader`](https://github.com/maxmind/MaxMind-DB-Reader-php) for reading MaxMind DB (`.mmdb`) binary databases in Go and Laravel for Go.

| If you want to… | Read |
| --- | --- |
| Install the module and run your first IP lookup | [Getting started](getting-started.md) |
| Inspect decoded values, `Uint128`, metadata, and IPv4/IPv6 prefix lengths | [Reading databases and data types](reading-and-types.md) |
| Configure a shared reader and reload databases in Laravel for Go | [Laravel integration](laravel.md) |
| Copy complete end-to-end recipes for struct decoding, CIDR prefixes, and concurrency | [Cookbook](cookbook.md) |
| Map PHP `maxmind-db/reader` v1.15.0 calls to Go and review deliberate differences | [Migrating from PHP](migrating-from-php.md) |
| Diagnose sentinel errors, invalid IP formats, and resource limits | [Troubleshooting](troubleshooting.md) |
| Review in-memory reading, resource bounds, strict validation, and fuzzing | [Security](security.md) |

Community package, not affiliated with Laravel.
