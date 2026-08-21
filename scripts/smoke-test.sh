#!/bin/sh
set -eu

project_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
workspace=${1:-}
share=${2:-}
limit=${KSL_SMOKE_TIMEOUT:-120}

if [ ! -x "$project_root/bin/lab" ]; then
	"$project_root/scripts/build-go.sh"
fi
if [ ! -f "$project_root/images/rootfs.cpio.gz" ]; then
	"$project_root/scripts/build-rootfs.sh"
fi
if [ -z "$workspace" ]; then
	workspace=$("$project_root/bin/lab" workspace current)
fi

log_dir="$project_root/output/emulate/$workspace"
log="$log_dir/smoke-$(date +%Y%m%d-%H%M%S).log"
mkdir -p "$log_dir"

set +e
if [ -n "$share" ]; then
	timeout "${limit}s" "$project_root/bin/lab" emulate --workspace "$workspace" \
		--share "$share" --no-network \
		--append "console=ttyS0 rdinit=/init panic=-1 ksl.smoke=1" \
		--apply >"$log" 2>&1
else
	timeout "${limit}s" "$project_root/bin/lab" emulate --workspace "$workspace" \
		--no-network --append "console=ttyS0 rdinit=/init panic=-1 ksl.smoke=1" \
		--apply >"$log" 2>&1
fi
status=$?
set -e

if [ "$status" -ne 0 ] || ! grep -q '^KSL_BOOT_OK' "$log"; then
	printf '[FAIL] QEMU smoke test failed (exit %s): %s\n' "$status" "$log" >&2
	tail -n 40 "$log" >&2
	exit 1
fi
if [ -n "$share" ] && ! grep -q '^KSL_SHARE_OK' "$log"; then
	printf '[FAIL] host share was not mounted: %s\n' "$log" >&2
	exit 1
fi

printf '[ OK ] QEMU boot completed: %s\n' "$log"
