# Linux kernel 安全研究流程

本项目把可再生成的内核源码、构建产物和虚拟机，与应长期保留的漏洞资料分开。

1. 在独立目录获取目标 Linux tag/commit，记录上游 commit 和配置。
2. 使用 `defconfig`/发行版配置作为基线，按研究目的启用 KASAN、KCSAN、UBSAN、KCOV 或 DEBUG_INFO。
3. 构建 `bzImage`、带符号的 `vmlinux` 和模块，并保存 `.config`、编译器版本与 commit。
4. 制作最小 initramfs 或 raw rootfs，把 PoC 放入共享目录或镜像。
5. 先用 `lab emulate` 审阅 QEMU 计划，再加 `--apply` 启动。调试时使用 `--gdb`，在另一终端执行 `gdb vmlinux` 和 `target remote :1234`。
6. 在 `research/<case>/` 保存 crash log、PoC、根因、补丁前后结果和复现说明。

建议选择 `CONFIG_DEBUG_INFO_DWARF_TOOLCHAIN_DEFAULT`、`CONFIG_GDB_SCRIPTS`、`CONFIG_KALLSYMS_ALL`、`CONFIG_KASAN`、`CONFIG_KCOV` 和 `CONFIG_PANIC_ON_OOPS`。x86_64 若需要帧指针栈展开器，应选择 `CONFIG_UNWINDER_FRAME_POINTER`；`CONFIG_DEBUG_INFO` 和 `CONFIG_FRAME_POINTER` 都是由相应选项选择的派生符号，不应在 fragment 中直接设置。

不要在可访问不可信网络或敏感宿主数据的环境中运行未知 PoC。可用 `--no-network` 关闭网络，且只在确有需要时使用 `--share`。

首次构建后的启动冒烟测试：

```bash
./scripts/build-rootfs.sh
./scripts/smoke-test.sh linux-6.6
```

日志中出现 `KSL_BOOT_OK` 表示内核、initramfs 和串口输出链路正常。
使用 `./scripts/smoke-test.sh linux-6.6 "$PWD/poc-share"` 可同时验证 9p 共享；
交互启动时共享目录会自动挂载到 guest 的 `/mnt/host`。
