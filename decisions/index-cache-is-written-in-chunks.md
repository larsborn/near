# The index cache is a stream of chunks, and the old single-value cache is still read

Date: 2027-01-01
Status: accepted

## Decision
`index.gob` is a gob stream of several values: an `indexCache` header (`Format = 2`,
`NDirs`) followed by the directories as `[]cacheDir` values of about 1 MB each
(`writeCache`, `readCache`). The map is no longer a field of one big value.

A cache in the earlier form — one `indexCache` with the whole map in `Dirs` — is still
read, marked as unsaved, and rewritten in chunks by the next save. It is *not* refused and
rebuilt, unlike the formats before it. A streamed cache that ends early is refused
(`errCacheShort`), which leads to a rebuild like any other unreadable cache.

The file keeps its name; it is still gob.

## Why
The user saw NEAR at 2 GB. Measured on their index (8.86 M names, 978 k directories,
329 MB cache): the index settles at about 890 MB, but gob builds the complete encoding of
a value in memory before writing its first byte, so every save allocated 1750 MB and took
the process to 2.3–2.4 GB — every two minutes while the watcher reports changes, which on
a whole machine is always. The collector's headroom then kept the process around 1.6–1.8 GB
between saves; the running instance's peak working set was 3.47 GB.

Streamed, a save allocates about 30 MB and the process stays at 0.94 GB. Loading got
cheaper too, because the map is made at its final size instead of growing through a dozen
rehashes: 1.6 GB allocated instead of 2.9 GB, peak 1.22 GB instead of 1.43 GB.

Reading the old form once instead of rebuilding: a rebuild walks every fixed drive, and the
only thing wrong with the old file is how it was written.

## Consequences
- A NEAR older than this cannot read the new file: it sees a header without directories
  and rebuilds.
- The one start that reads an old cache still has the old peak.
- `saveCache` holds the index read lock for the whole write as before (about 0.9 s on that
  index).

## Where
`search.go` (`indexCache`, `cacheDir`, `writeCache`, `readCache`, `saveCache`,
`LoadCache`), `indexcache_test.go`.
