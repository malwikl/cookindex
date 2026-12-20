#!/usr/bin/env bash
# Collect only the Python runtime and its additional Debian library closure.
set -euo pipefail

root=/python-rootfs
stdlib=/usr/local/lib/python3.13
target=$root$stdlib/site-packages
install -D -m 0755 /usr/local/bin/python3.13 "$root/usr/local/bin/python3.13"
install -D -m 0644 /usr/local/lib/libpython3.13.so.1.0 "$root/usr/local/lib/libpython3.13.so.1.0"
mkdir -p "$root$stdlib"
cp -a "$stdlib/." "$root$stdlib/"
rm -rf "$target" "$root$stdlib/ensurepip" "$root$stdlib/idlelib" "$root$stdlib/tkinter"
rm -f "$root$stdlib"/lib-dynload/_tkinter*.so
mkdir -p "$target"
PYTHONDONTWRITEBYTECODE=1 python3.13 -m pip install --no-cache-dir --no-compile --only-binary=lxml --target "$target" -r /tmp/requirements.txt
PYTHONPATH="$target" python3.13 -m pip check

# Use ldd only on artifacts from the pinned official image or locked Python build.
# Keep the package records and licenses for any extra Debian libraries.
{
    printf '%s\0' /usr/local/bin/python3.13 /usr/local/lib/libpython3.13.so.1.0
    find "$root$stdlib" -type f \( -name '*.so' -o -name '*.so.*' \) -print0
} | while IFS= read -r -d '' binary; do
    dependencies=$(ldd "$binary")
    if grep -Fq 'not found' <<< "$dependencies"; then
        printf 'Unresolved dependency in %s:\n%s\n' "$binary" "$dependencies" >&2
        exit 1
    fi
    printf '%s\n' "$dependencies" | awk '$2 == "=>" && $3 ~ /^\// { print $3 }'
done | sort -u | while IFS= read -r file; do
    file=$(realpath -ms "$file")
    case "$file" in
      /usr/local/lib/libpython3.13.so.1.0|"$root"/*) continue ;;
      /lib/*) path=/usr$file ;;
      /usr/lib/*) path=$file ;;
      *) printf 'Unexpected dependency: %s\n' "$file" >&2; exit 1 ;;
    esac
    [[ -e "/base$path" ]] && continue
    real=$(readlink -f "$file")
    owner=$(dpkg-query -S "$real" 2>/dev/null || dpkg-query -S "${real#/usr}" 2>/dev/null)
    pkg=${owner%%: *}
    name=${pkg%%:*}
    if [[ -e "/base/var/lib/dpkg/status.d/$name" ]]; then
        printf 'Refusing to mix versions of package %s already recorded in the base\n' "$name" >&2
        exit 1
    fi
    install -D -m 0755 "$real" "$root$path"
    mkdir -p "$root/var/lib/dpkg/status.d"
    dpkg-query -s "$pkg" > "$root/var/lib/dpkg/status.d/$name"
    install -D -m 0644 "/usr/share/doc/$name/copyright" "$root/usr/share/doc/$name/copyright"
done
find "$root$stdlib" -type d -name __pycache__ -prune -exec rm -rf '{}' +
