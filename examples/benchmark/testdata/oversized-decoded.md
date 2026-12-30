# Oversized decoded profile fixture

`oversized-decoded.gz` contains 65 MiB of zero bytes, compressed with gzip.
It is smaller than the 64 MiB encoded limit and expands beyond the 64 MiB
decoded limit. The profile summary must reject it as unavailable before
attempting protobuf parsing and must publish no cost metrics.

The fixture removes compression work from the race-instrumented boundary test.
It is deliberately not a valid pprof payload: accepting it past the size guard
would produce `corrupt`, which fails the test's `unavailable` assertion.

Regenerate from the repository root with Python:

```python
import gzip
from pathlib import Path

Path("examples/benchmark/testdata/oversized-decoded.gz").write_bytes(
    gzip.compress(bytes(65 << 20), compresslevel=9, mtime=0)
)
```
