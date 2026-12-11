# Native library source imports

This change imports Tern 0.3.0, Rill 0.1.0 and Spool 0.1.0 from pinned upstream source commits. Scurry and NoeQLx 1.0.0 were already indexed; their existing immutable releases are not overwritten.

| Coordinate | Upstream commit | Archive size | Files |
|---|---|---:|---:|
| noqeri/tern@0.3.0 | [4a4fe26ed977](https://github.com/EMN90909/Tern/tree/4a4fe26ed977c79028d9195c67a6d69578b232cc) | 106524 | 19 |
| noqeri/rill@0.1.0 | [0233f2293837](https://github.com/EMN90909/Rill/tree/0233f22938370952683b32261cfa6e9a3259b075) | 102940 | 18 |
| noqeri/spool@0.1.0 | [eb4107c128bc](https://github.com/EMN90909/Spool/tree/eb4107c128bc39ff4f6a28cc97e761a88072a581) | 103964 | 19 |

Archives use the existing deterministic gzip/tar `.ndl` wire format (stored DEFLATE blocks, zero timestamps, safe relative paths). Library source and relevant assets are preserved; Rill/Spool package manifests are added based on upstream manifests, Rill's workspace-only path dependencies are removed from its installable manifest and preserved separately, and Tern's entry is changed from its development example to its library module. These are selected source distributions, not complete repository snapshots. No compiler/runtime benchmarks or production qualification are claimed. NoeQLx's existing publication is unchanged, and its PostgreSQL TLS support is not implied.

Validate the full committed catalog with `python3 scripts/verify_registry.py`. SDK resolution, native compilation and live registry synchronization are separate gates.
