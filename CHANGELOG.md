# Changelog

本项目使用语义化版本号。

## 1.0.0

首个稳定版本，完成 Linux Kernel CTF Lab 的核心工作流。

### 功能

- 本地 workspace profile 的创建、切换、状态查询和配置管理；
- Linux Git 源码 clone、update、研究分支以及 patch 导入导出；
- `defconfig → fragment → olddefconfig → audit` 可复现配置流水线；
- x86_64/arm64 构建参数支持和独立 `O=` 输出目录；
- 静态 BusyBox 最小 initramfs 的确定性构建；
- QEMU plan/apply、安全无网络模式、GDB、端口转发和 9p 共享；
- QEMU 启动冒烟测试和 9p 自动挂载；
- 构建及运行日志、镜像哈希、工具版本和退出状态元数据；
- research case 基础管理；
- 完整的安装、命令、CTF 工作流、调试及故障排查手册。

### 已验证基线

- Linux 6.6.45 x86_64；
- KASAN、KCOV、DWARF 调试信息和 GDB scripts；
- BusyBox initramfs；
- QEMU TCG 无网络启动、自动关机和 9p host share；
- Go 单元/工作流测试及静态检查。

### 范围说明

- workspace profiles、内核源码、构建产物、镜像和日志是本机数据，默认不提交；
- arm64 命令参数已经支持，但未列入 1.0 的端到端验证基线；
- research 分析过程以人工操作和记录为主；
- `bootstrap` 的自动安装流程主要面向 Debian/Ubuntu。
