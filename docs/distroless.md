# CookIndex: Distroless test variant

The existing Dockerfile, Compose configuration, release workflow and published tags are unchanged. This opt-in variant uses a Debian 13 Python runtime with only the Go application, a Go health probe and the pinned Python dependencies. The Python interpreter stays in the image because recipe import calls it; the build-only tools, Alpine, s6 and BusyBox are absent.

```sh
export GOPRIVATE=github.com/malwikl/uikittest
docker build --pull -f Dockerfile.distroless --build-arg GOPRIVATE \
  --secret id=uikittest_key,src=/path/to/read-only-key \
  -t cookindex:distroless-candidate .
docker compose -f compose.distroless.yml up -d --wait
```

A configured go_netrc BuildKit secret can be used instead of the SSH key. Do not copy credentials into the build context or image.

Test in isolation first (for example a separate Compose project and a free COOKINDEX_PORT). When using bind mounts, set ownership/permissions on the host for the nonzero UID/GID used by Compose, default 1000:1000. The sample reads PUID/PGID as Compose input only and applies them through `user:`; there is no runtime ownership or UMASK script. Reuse /data, /import and /config paths as applicable, and keep the database override if set. Snapshot SQLite while the existing app is stopped or use a consistent SQLite backup; never share a live writable database with the candidate. A separate Compose project gets separate named volumes; use restored copies to test upgrades. The first run should validate health, a real recipe import, restart and persistence before any production change.

Security CI builds one candidate per architecture without publishing, checks the committed Go module graph and the installed Python distributions, tests the runtime, and scans the same candidate with Grype and the existing blocking policy. Log reports are CI artifacts only. Keep both base digests updated. Do not promote any candidate while the tests or scans are incomplete or red.


## Alternative candidate: fixed upstream CPython on the same Debian 13 base

The Google Python base currently reports CVE-2026-19445 in Debian's 3.13 runtime. The optional fixed-Python recipe uses the same Google Distroless Debian 13 family with the Docker Official Image's upstream CPython 3.13.18. It copies only the runtime, pinned Python requirements and additional ELF dependencies not already present in the base, preserving Debian package metadata and licenses. No duplicate Debian CPython, shell, pip or package manager is added. No scan exceptions are used.

Build with `-f Dockerfile.distroless.fixed-python` and tag `cookindex:distroless-fixed-python`, then use `COOKINDEX_DISTROLESS_IMAGE=cookindex:distroless-fixed-python docker compose -f compose.distroless.yml up -d --wait`. The two native builds must still pass actual import/Compose checks and the scans before use beyond a trial. Keep both pinned OCI indices current; the Python patch version assertion in the image and workflow must track the verified official image.
