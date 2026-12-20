# CookIndex: Distroless test variant

The existing Dockerfile, Compose configuration, release workflow and published tags are unchanged. This opt-in variant uses Google's Debian 13 Distroless base and upstream CPython from the pinned Docker Official Python image, with only the Go application, a Go health probe and the pinned Python dependencies. The Python interpreter stays in the image because recipe import calls it; the build-only tools, Alpine, s6 and BusyBox are absent.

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

The stock Debian 13 Python runtime reports [CVE-2026-19445](https://security-tracker.debian.org/tracker/CVE-2026-19445), so this recipe uses fixed upstream CPython 3.13.18 instead. It adds only the interpreter, its standard library and libraries not supplied by the base, retaining metadata and licenses for any extra Debian libraries. Keep both pinned OCI indices current and update the tested patch version in the Dockerfile and workflow when upgrading Python.
