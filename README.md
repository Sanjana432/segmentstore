# SegmentStore

SegmentStore is a file-backed meter log for exploring recovery after interrupted writes. The Go engine syncs each append, validates fixed-width records, and replaces a partial tail at the next successful append. A complete invalid record stops recovery and preserves the entire file.

~~~sh
go test -race ./...
go run .
~~~

Open http://127.0.0.1:8099. In the interrupted scenario, reopen five valid records, discard seven partial bytes, and append sequence 6. Switch to the complete damaged record to see the rejecting offset. Meter history sorts event time separately from append sequence.

## Format and boundary

The version header is followed by little-endian records with sequence, event minute, meter ID, signed reading, and CRC32. Recovery walks the file in append order. It trims an incomplete final record only after validating every complete record. Tests inject each of the 21 non-empty truncated prefixes of a record and check a second reopen. A separate test compares the entire file after recovery refuses a complete checksum failure.

The replay works in a disposable directory. The storage model has a single writer, at most 100,000 records, and an in-memory scan for range queries. A failed write or sync makes that open handle refuse further appends. Data durability follows the host file system's sync contract. The small format omits directory sync, multi-process locking, archive rotation, and protection against intentional tampering.

Use the read-only inspection command on an existing segment file before attempting recovery.

~~~sh
go run . inspect readings.seg
~~~

Inspection reports the valid prefix byte count and distinguishes an incomplete tail from a complete corrupt record. The compiled CLI returns 0 for a clean segment and 2 after reporting a damaged one. Inspect a stopped writer's segment to obtain a stable result.
