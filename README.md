# Sieve

> Linux Mole. 面向运维服务器和科研服务器的保守型清理工具。

[![CI](https://github.com/SwimmingLiu/Sieve/actions/workflows/ci.yml/badge.svg)](https://github.com/SwimmingLiu/Sieve/actions/workflows/ci.yml)
[![Release](https://github.com/SwimmingLiu/Sieve/actions/workflows/release.yml/badge.svg)](https://github.com/SwimmingLiu/Sieve/actions/workflows/release.yml)
[![GitHub release](https://img.shields.io/github/v/release/SwimmingLiu/Sieve?include_prereleases)](https://github.com/SwimmingLiu/Sieve/releases)
[![License](https://img.shields.io/github/license/SwimmingLiu/Sieve)](./LICENSE)

![Sieve preview](./docs/assets/sieve-hero.png)

Sieve 是一个 Linux 端清理 CLI，灵感来自 [tw93/Mole](https://github.com/tw93/Mole)。它不是激进的“一键清理”，而是先扫描、再生成计划、先预览、再显式执行。默认保护科研数据、项目目录、数据集和跨用户路径，更适合长期运行的运维服务器、GPU 服务器、共享科研服务器。

## 特性

- **预览优先**：`clean` 必须显式选择 `--preview` 或 `--apply`，不会静默删除。
- **计划可审计**：`plan` 会生成带哈希的清理计划，执行基于计划而不是临时扫描结果。
- **保守规则引擎**：默认只清理严格安全的当前用户路径，`review`、`protected`、`blocked` 不会被删除。
- **科研场景友好**：不按“长时间未访问”删除数据集，避免误伤长期保存的实验数据。
- **路径保护**：支持 protected 路径/匹配符的设计，当前 CLI 核心已按保护模型执行，配置写入能力会在后续 TUI/Web 中完善。
- **执行留痕**：preview、deleted、skipped、error 都会写入 JSONL history。
- **Linux only**：当前发布只面向 Linux `amd64` 和 `arm64`。

## 安装

从 GitHub Release 下载对应架构的安装包：

```bash
VERSION=v0.1.0
ARCH=x86_64 # 可选：x86_64 / arm64

curl -LO "https://github.com/SwimmingLiu/Sieve/releases/download/${VERSION}/sieve_${VERSION#v}_Linux_${ARCH}.tar.gz"
curl -LO "https://github.com/SwimmingLiu/Sieve/releases/download/${VERSION}/sieve_${VERSION#v}_checksums.txt"
sha256sum -c "sieve_${VERSION#v}_checksums.txt" --ignore-missing

tar -xzf "sieve_${VERSION#v}_Linux_${ARCH}.tar.gz"
sudo install -m 0755 sieve /usr/local/bin/sieve
sieve doctor
```

如果输出如下，说明 CLI 可以正常运行：

```text
sieve doctor: ok
```

## 快速开始

扫描当前用户 home 目录，并输出 JSON：

```bash
sieve scan
```

生成一份可复核的清理计划：

```bash
sieve plan --out /tmp/sieve-plan.json
```

把计划渲染成人类可读报告：

```bash
sieve report --plan /tmp/sieve-plan.json
```

先预览，不修改任何文件：

```bash
sieve clean --plan /tmp/sieve-plan.json --preview
```

确认后再执行：

```bash
sieve clean --plan /tmp/sieve-plan.json --apply
```

指定审计历史文件：

```bash
sieve clean --plan /tmp/sieve-plan.json --preview --history /tmp/sieve-history.jsonl
```

`--dry-run` 仍兼容保留，但推荐使用更贴近语义的 `--preview`。

## 安全模型

Sieve 的核心判断很简单：清理工具的第一职责不是“释放最多空间”，而是“不误删重要数据”。

- `clean --apply` 会在删除前验证路径安全和文件身份。
- 删除动作使用 quarantine rename，并在移除前再次确认目标。
- 非当前用户路径、系统路径、容器路径默认跳过。
- 命令型动作有 allowlist 限制，当前没有启用真实命令执行器。
- root 可以支持扫描其他用户的设计目标，但跨用户清理必须走更严格的授权和保护策略。
- `protect`、`allow`、`rules` 当前是只读/禁用状态，等待安全的配置写入锁实现后开放。

## 常用命令

```bash
sieve scan
sieve plan --out /tmp/sieve-plan.json
sieve report --plan /tmp/sieve-plan.json
sieve report --plan /tmp/sieve-plan.json --format json
sieve clean --plan /tmp/sieve-plan.json --preview
sieve clean --plan /tmp/sieve-plan.json --apply
sieve doctor
```

## 路线图

- CLI：先稳定扫描、计划、报告、预览、执行和审计链路。
- TUI：补充交互式确认、候选项查看、protected 路径维护。
- Web：面向多人共享服务器，提供审计、规则、授权和可视化管理。
- Docker：支持识别部分容器实验环境，但默认不进入危险的容器清理动作。

## 开发

本地构建：

```bash
rtk go build ./cmd/sieve
```

提交前建议跑完整检查：

```bash
rtk scripts/check_static_safety.sh
rtk scripts/check_static_safety_test.sh
rtk go test ./...
rtk go vet ./...
```

## 发布

项目使用 GitHub Actions 和 GoReleaser 发布 Linux 安装包。推送版本 tag 后会自动构建 `amd64`、`arm64` 归档和 checksums：

```bash
git tag v0.1.0
git push origin v0.1.0
```

Release 页面：[github.com/SwimmingLiu/Sieve/releases](https://github.com/SwimmingLiu/Sieve/releases)
