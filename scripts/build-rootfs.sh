#!/bin/sh
set -eu

project_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
output=${1:-"$project_root/images/rootfs.cpio.gz"}
busybox=${BUSYBOX:-$(command -v busybox || true)}

if [ -z "$busybox" ] || [ ! -x "$busybox" ]; then
	printf '[FAIL] static BusyBox is required (set BUSYBOX=/path/to/busybox)\n' >&2
	exit 1
fi
if command -v ldd >/dev/null 2>&1 && ! ldd "$busybox" 2>&1 | grep -q 'not a dynamic executable'; then
	printf '[FAIL] BusyBox must be statically linked: %s\n' "$busybox" >&2
	exit 1
fi
if ! command -v cpio >/dev/null 2>&1; then
	printf '[FAIL] cpio is required\n' >&2
	exit 1
fi

staging=$(mktemp -d "${TMPDIR:-/tmp}/ksl-rootfs.XXXXXX")
trap 'rm -rf -- "$staging"' EXIT HUP INT TERM

mkdir -p "$staging/bin" "$staging/dev" "$staging/etc" "$staging/mnt/host" "$staging/proc" "$staging/root" "$staging/sys" "$staging/tmp"
cp "$busybox" "$staging/bin/busybox"
chmod 0755 "$staging/bin/busybox"
for applet in sh mount umount poweroff reboot sleep cat echo uname dmesg ls \
	grep hostname sync setsid cttyhack mkdir chmod cp mv rm ps hexdump; do
	ln -s busybox "$staging/bin/$applet"
done
mknod "$staging/dev/console" c 5 1
mknod "$staging/dev/null" c 1 3
chmod 0600 "$staging/dev/console"
chmod 0666 "$staging/dev/null"

cat >"$staging/init" <<'EOF'
#!/bin/sh
export PATH=/bin
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mount -t devtmpfs devtmpfs /dev 2>/dev/null || true
echo /bin/busybox > /proc/sys/kernel/core_pattern
hostname ksl 2>/dev/null || true

if mount -t 9p -o trans=virtio,version=9p2000.L hostshare /mnt/host 2>/dev/null; then
	echo "KSL_SHARE_OK"
fi

echo "KSL initramfs"
uname -a
if grep -qw 'ksl.smoke=1' /proc/cmdline; then
	echo "KSL_BOOT_OK"
	sync
	poweroff -f
fi

echo "Type 'poweroff -f' to stop the VM."
exec setsid cttyhack sh
EOF
chmod 0755 "$staging/init"

cat >"$staging/etc/motd" <<'EOF'
Linux Kernel Security Lab
This guest is for isolated kernel research. Host files may be visible under /mnt/host.
EOF

mkdir -p "$(dirname -- "$output")"
output=$(CDPATH= cd -- "$(dirname -- "$output")" && pwd)/$(basename -- "$output")
(
	cd "$staging"
	find . -print0 | LC_ALL=C sort -z | cpio --null -o --format=newc --reproducible 2>/dev/null | gzip -n -9 >"$output"
)

printf 'Built %s (%s bytes)\n' "$output" "$(wc -c <"$output")"
