# Images

本机的 initramfs 和磁盘镜像放在这里；大文件默认不纳入 Git。

运行 `./scripts/build-rootfs.sh` 可用静态 BusyBox 生成默认的
`rootfs.cpio.gz`。加入内核参数 `ksl.smoke=1` 可执行自动启动检查。
