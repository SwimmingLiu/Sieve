# Sieve 科研服务器清理工具设计

日期：2026-07-08

## 目标

Sieve 是一个面向 Linux 科研服务器和常见运维服务器的磁盘治理工具。它借鉴 Mole 的安全优先思路，但不照搬 macOS 清理逻辑。科研服务器上的数据集、模型权重、实验输出、虚拟环境和容器资产，很多时候恢复成本很高，有些甚至无法恢复。因此，Sieve 的第一原则不是多删，而是先判断清楚。

第一版先做 Go CLI。CLI 提供稳定的扫描、规则、计划、执行和报告能力，后续 TUI 和 Web 都复用这套内核。

## 产品原则

Sieve 不追求一次释放最多空间。它要做的是找出可回收空间，解释风险，并且只执行低风险、可审计的清理动作。

基本原则：

- 默认只观察和生成计划。
- 删除必须经过交互确认，或在非交互场景显式加 `--apply`。
- 跨用户删除需要第二层显式授权。
- Docker 清理必须显式启用。
- 科研资产默认保护。
- 所有破坏性动作都写审计日志。
- 能调用官方清理命令时，不直接 `rm`。

## 范围

第一版支持：

- 默认扫描当前用户。
- root/admin 显式扫描指定用户或所有用户。
- 用户 HOME 下的科研缓存和开发缓存。
- Ubuntu/Debian 系统缓存清理。
- 可选的 Docker 检查。
- 终端摘要、JSON 报告和 Markdown 报告。
- protected 和 allow 规则管理。
- preview 计划和可审计执行。

第一版不做：

- TUI 实现。
- Web 面板。
- 默认删除其他用户 HOME 下的缓存。
- 自动清理模型、数据集、虚拟环境、实验输出或 Docker named volume。
- Ubuntu/Debian 之外的系统层深度清理。

## 命令设计

命令围绕一次清理决策的生命周期组织。

```bash
sieve scan
sieve plan
sieve clean
sieve report
sieve history
sieve protect
sieve allow
sieve rules
sieve doctor
```

普通用户模式：

```bash
sieve scan
sieve plan
sieve clean
sieve clean --preview
sieve clean --apply
```

`sieve clean` 在交互式终端中先展示清理计划，再要求用户确认。确认后只执行符合自动清理条件的 `safe-auto` 项。非交互环境中，`sieve clean` 默认拒绝执行，并提示使用 `--preview` 或 `--apply`。`--preview` 只展示计划，不修改文件；`--apply` 表示跳过交互确认，主要用于 cron、CI 和运维脚本。

`--dry-run` 可以作为 `--preview` 的兼容别名保留，但文档和帮助信息优先展示 `--preview`。这个名字更贴近 Sieve 的产品语义：先看计划，再决定是否执行。

管理员模式必须显式开启：

```bash
sudo sieve scan --user alice
sudo sieve scan --all-users
sudo sieve plan --all-users
sudo sieve clean --all-users --preview
```

真正跨用户删除要再加一层授权：

```bash
sudo sieve clean --all-users --apply-user-cache --apply
```

Docker 默认不启用：

```bash
sieve scan --module docker
sieve plan --module docker
sieve clean --module docker --apply
```

跨用户和 Docker 属于高影响范围。即使在交互式终端里，也必须先通过对应开关扩大作用域；确认交互只确认执行，不负责隐式开启这些能力。

## 架构

Sieve 是一个 Go 单二进制，内部按职责拆包。

```text
cmd/sieve
  CLI 入口，只处理参数和展示。

internal/scanner
  发现文件、目录、缓存、容器对象和系统清理候选项。

internal/rules
  根据内置规则、用户规则、管理员规则和项目规则给候选项分级。

internal/planner
  生成清理计划，去重，估算可释放空间，并记录判断依据。

internal/executor
  执行命令动作和路径动作，所有动作都必须经过 safety。

internal/safety
  做路径校验、权限边界、符号链接检查、blocked 目录检查、活跃使用检查和跨用户策略检查。

internal/report
  输出终端表格、JSON 和 Markdown。

internal/history
  保存本地审计日志。

internal/config
  加载并合并内置、管理员、用户和项目配置。
```

数据流：

```text
Scanner -> Candidate -> Rules -> Plan -> Executor -> History
                         |
                      Report
```

## 扫描模块

第一版先做四类扫描。

```text
home-scanner
  扫描当前用户 HOME；管理员模式下可以扫描指定用户或多个用户的 HOME。

research-scanner
  识别 conda、pip、uv、Jupyter、HuggingFace、PyTorch、TensorFlow、wandb、R、Julia、MATLAB 等缓存和资产。

container-scanner
  识别 Docker dangling image、build cache、stopped container、unused image 和 volume。

system-scanner
  识别 Ubuntu/Debian 的 apt cache、systemd journal 清理机会、/tmp、/var/tmp 和异常增长日志。
```

## 风险模型

每个候选项先给一个主风险等级。

```text
safe-auto
  低风险、可再生、不是用户成果的数据。只有交互确认或显式 --apply 后才会清理。

review
  可能能清理，但需要用户确认或配置授权。

protected
  只报告，不清理。除非用户或管理员明确改规则。

blocked
  硬拒绝。即使扫描器或规则出错，执行层也不能删除。
```

每个候选项还要带几个辅助维度。

```text
regenerate_cost = low | medium | high | unknown
owner_scope = current-user | other-user | system | container
active_state = inactive | active | unknown
evidence = 命中的规则、可用命令、进程引用、配置来源
```

默认自动执行必须同时满足：

```text
risk = safe-auto
regenerate_cost = low
active_state = inactive
owner_scope = current-user，或明确授权的 system/container
处于交互式终端并通过确认，或命令带了 --apply
```

任何检测失败都按 fail-closed 处理。进程检查、权限检查、Docker 引用检查、路径身份复验或官方命令探测失败时，候选项必须降级为 `active_state=unknown` 或 `risk=review`，不能进入默认执行。

## 默认分级

默认 `safe-auto`：

- pip 和 uv 下载缓存，不包括虚拟环境。
- npm、pnpm、yarn 下载缓存，不包括 `node_modules`。
- Go build cache。
- Ubuntu/Debian 的 apt package cache。
- 通过 `journalctl` 做 systemd journal vacuum。
- Docker 模块显式启用后，未被引用的 dangling build cache 和 dangling image。

默认 `review`：

- Conda package cache、tarball 和 index cache。
- Docker stopped container。
- Docker unused image。
- Docker unused volume。
- Jupyter checkpoint。
- wandb 本地 run cache。
- pytest、mypy、ruff、pre-commit cache。
- 项目构建产物，例如 `build`、`dist`、`target`、`.next/cache`、`.turbo`。
- `node_modules`。
- 管理员策略识别出的旧临时目录。

默认 `protected`：

- HuggingFace models 和 datasets。
- PyTorch、TensorFlow 模型权重。
- Conda env 和 Python virtualenv。
- Docker named volume。
- 用户项目根目录。
- 科研语义目录：`data`、`datasets`、`raw`、`processed`、`annotations`、`labels`、`weights`、`checkpoints`、`results`、`outputs`、`runs`、`experiments`、`benchmark`、`baseline`、`pretrained`、`finetuned`、`tensorboard`、`lightning_logs`、`wandb/artifacts`、`slurm`、`sbatch`、`jobout`。
- 被配置或项目规则保护的路径。

默认 `blocked`：

- `/`、`/bin`、`/boot`、`/dev`、`/etc`、`/home` 根目录本身、`/lib`、`/lib64`、`/proc`、`/root`、`/run`、`/sbin`、`/sys`、`/usr`、`/var/lib`。
- `~/.ssh`、`~/.gnupg`、`~/.kube`、keyring、secret store 和凭据文件。
- PostgreSQL、MySQL、Redis 等数据库默认数据目录。
- 正被关键进程使用的路径。
- 解析后指向 blocked 或 protected 目标的符号链接。

`/home` 根目录不可删除；`/home/<user>/...` 可以被扫描。是否允许清理其中的缓存，由 owner_scope、跨用户授权、规则分级和 safety validator 共同决定。

## 配置

配置按层合并，越往下优先级越高。

```text
内置默认规则
管理员配置：/etc/sieve/config.toml
用户配置：~/.config/sieve/config.toml
项目配置：.sieverc 或 .sieve.toml
运行时 CLI 参数
```

规则优先级：

```text
blocked > admin protected > user/project protected > scoped allow > built-in default > CLI include flag
```

管理员规则不能被普通用户或项目规则覆盖。普通用户只能为自己有权限的路径增加保护规则，或把本来是 `review` 的本用户路径声明为 allow。项目级规则只在项目根目录内生效，不能影响系统路径、其他用户路径或管理员保护规则。CLI flag 可以扩大扫描范围或请求包含 review 项，但不能覆盖 blocked 和 protected。

示例：

```toml
[policy]
default_action = "report"
auto_clean = ["safe-auto"]
cross_user_clean = false
privacy_mode = "path"
root_privacy_mode = "owner-summary"

[scan]
max_depth = 8
follow_symlinks = false
include_hidden = true

[modules]
python = true
conda = true
research = true
docker = false
system = false
projects = true

[[rules]]
kind = "protected"
scope = "user"
type = "glob"
value = "**/checkpoints/**"
reason = "model checkpoints"
```

## 规则管理

protected 和 allow 规则是核心能力，不是附属功能。CLI、TUI、Web 都要使用同一套规则模型。

CLI：

```bash
sieve protect add ~/datasets
sieve protect add --pattern "**/checkpoints/**"
sieve protect add --scope project "data/**"
sieve protect add --scope system "/home/*/datasets/**"
sieve protect list
sieve protect remove <rule-id>
sieve protect test ~/project/checkpoints/model.pt

sieve allow add ~/scratch
sieve allow add --pattern "**/build/**"
sieve rules list
sieve rules test ~/project/build
```

权限模型：

- 普通用户可以写入自己的用户规则。
- 普通用户可以在自己有写权限的项目中写入项目规则。
- 只有 root/admin 可以写入 system scope 规则。
- 用户不能删除或降低管理员创建的 protected 规则。
- allow 规则只能降低 `review` 项，不能降低 `protected` 或 `blocked` 项。

内部规则对象：

```json
{
  "id": "rule_01H...",
  "kind": "protected",
  "scope": "user",
  "matcher": {
    "type": "glob",
    "value": "**/checkpoints/**"
  },
  "source": "~/.config/sieve/config.toml",
  "created_by": "alice",
  "created_at": "2026-07-08T10:00:00+08:00",
  "reason": "model checkpoints"
}
```

后续 TUI 和 Web 也暴露同样的动作：保护路径、保护匹配符、允许路径、允许匹配符。这样不会出现 Web 添加的规则 CLI 不认识，或者 TUI 生成的规则无法被报告系统解释的问题。

## 安全威胁模型与硬性约束

Sieve 的高风险点不只是“删错文件”。它经常会在 root 模式下读取用户目录、执行系统命令、加载配置、写日志。如果这些输入来自用户可写位置，就可能变成越权删除、命令劫持、隐私泄漏或 TOCTOU 漏洞。因此，下面这些约束属于实现硬要求，不是优化项。

威胁模型：

- 普通用户可能误写配置，也可能在自己的 HOME 下放置恶意 `.sieverc`、伪造 plan 或假命令。
- root/admin 可能扫描 `/home/*`，但不能因此信任用户可写文件。
- 文件路径可能在扫描和删除之间被替换。
- Shell、PATH、环境变量和符号链接都可能改变实际执行对象。
- 审计日志和报告本身也可能泄漏用户隐私。

硬性约束：

- root 模式不信任用户可写的 plan、配置或脚本。root 执行 `--plan` 时，plan 文件必须由 root 拥有，所在目录不可被普通用户写入，且 schema、hash、创建 UID、扫描范围和配置快照都要匹配。
- CommandAction 不通过 shell 执行。必须使用 argv exec，命令路径必须解析为可信绝对路径。
- root 模式执行命令前要清理环境变量，只保留最小必要集合。默认清除 `PATH` 中不可信目录、`HOME`、`XDG_*`、`PYTHONPATH`、`LD_*`、`DYLD_*` 等会影响命令行为的变量。
- 用户级命令必须在目标用户上下文中运行，不能用 root 的 HOME 代替用户 HOME。
- PathAction 不能只依赖 “stat 后 os.RemoveAll”。目录删除要防 TOCTOU：优先使用 fd-anchored/openat/unlinkat 方案，或先把目标原子 rename 到 Sieve 私有隔离目录，再删除隔离目录。
- 项目配置只能使用项目根内的相对路径。拒绝绝对路径、`..`、跨挂载点、符号链接逃逸和指向项目外的 allow 规则。
- 配置文件必须校验 owner、mode、symlink 和所在目录权限。root 模式下，用户 HOME 内的 `.sieverc` 只能增加保护，不能降低风险等级。
- history 和 report 要安全创建。禁止跟随符号链接写日志；root 日志目录必须由 root 拥有且不可被普通用户写入；跨用户记录默认脱敏。
- system/journal 清理需要管理员 retention policy 授权。没有 `journal_keep_days`、`journal_max_size` 或同等策略时，只报告不执行 vacuum。
- Docker 清理按 system/container 高影响范围处理。docker group 用户可以影响系统级资源，因此 Docker 模块始终需要显式启用和确认。

这些限制会让实现更麻烦，但它们挡的是清理工具最容易出问题的地方：root 信任了用户文件、命令被 PATH 劫持、扫描后路径被替换、日志泄漏了用户目录结构。

## 执行安全

Sieve 执行的是计划，不是扫描器刚吐出来的原始结果。

```bash
sieve plan --out plan.json
sieve clean --plan plan.json --apply
```

执行前必须检查：

- plan hash 和 schema version。
- Sieve 版本兼容性。
- plan 文件 owner、mode、所在目录权限，以及创建者 UID。
- 候选路径是否仍然存在。
- 候选路径的身份是否匹配 plan 中记录的 dev、inode、owner、mode 和 mtime。
- 当前风险分级是否仍允许执行。
- active_state 是否仍为 inactive。
- 跨用户和 Docker 策略是否已经显式授权。

执行动作分两种：

```text
CommandAction
  调用官方工具，例如 pip、uv、apt、journalctl、docker、conda。

PathAction
  删除明确路径。必须先通过 safety validator。
```

`CommandAction` 也必须有安全边界，不能因为使用官方命令就跳过规则：

- 每个命令必须来自内置 allowlist。
- 每个命令要声明作用范围、执行用户、环境变量、preview 或估算方式。
- root 处理用户缓存时，不能默认以 root 的 HOME 执行用户级命令；需要切换到目标用户上下文，或降级为 PathAction。
- Docker、apt、journalctl 这类系统命令只能在对应模块显式启用且策略允许时执行。
- 执行命令时不得经过 shell 拼接；必须使用 argv exec 和可信绝对路径。
- 命令探测失败、版本不支持、输出不可解析时，不执行清理，候选项降级为 review。

所有删除都必须经过 `internal/safety` 和 `internal/executor`。`scanner` 和 `rules` 包不能调用删除 API。

安全校验要求：

- 拒绝空路径和相对路径。
- 拒绝包含 `..` 路径组件的路径。
- 拒绝控制字符。
- 规范化并校验绝对路径。
- 拒绝 blocked root 和 protected 路径。
- 默认不跟随符号链接。
- 符号链接目标解析到 blocked 或 protected 时拒绝。
- 删除前检查活跃进程使用。
- 删除前重新 stat 路径，确认 dev、inode、owner、mode、mtime 与 plan 记录一致；不一致时拒绝执行并要求重新 plan。
- 目录删除必须防 TOCTOU，不能只在复验后直接对原路径递归删除。
- 优先使用官方清理命令，直接删除只作为后备。

审计日志必须写入：

```text
用户模式：~/.local/state/sieve/history.jsonl
root 模式：/var/log/sieve/history.jsonl
```

每条日志记录 actor、时间、命令、扫描范围、plan hash、动作、规则依据、执行结果、错误和估算释放空间。root 模式下，history 也要遵守隐私策略：默认记录用户、模块、规则 ID 和脱敏路径；只有管理员显式设置 `history_privacy = "path"` 时才记录完整跨用户路径。

## 隐私

root 扫描可能暴露用户私有路径。报告需要支持三种隐私模式。

```text
path
  显示完整路径。当前用户模式默认使用。

owner-summary
  按用户和模块聚合。root 模式默认使用。

redacted
  在用户 HOME 或配置的项目根之后隐藏路径细节。
```

跨用户报告不读取文件内容，也不检查数据 payload。它只使用路径、大小、owner、mtime、atime（如果可靠）和规则依据这类元信息。

隐私策略同时适用于 report 和 history。否则 report 已经脱敏，审计日志却写入完整路径，仍然会泄漏用户信息。

## 输出格式

终端输出面向 SSH 下的人工使用。

JSON 输出面向脚本、TUI 和 Web：

```json
{
  "summary": {
    "total_reclaimable": 1234567890,
    "safe_auto": 345678901,
    "review": 567890123,
    "protected": 320000000
  },
  "candidates": [
    {
      "path": "/home/alice/.cache/pip",
      "module": "python",
      "risk": "safe-auto",
      "regenerate_cost": "low",
      "active_state": "inactive",
      "owner_scope": "current-user",
      "owner": "alice",
      "action": "pip cache purge",
      "reason": "pip download cache; not a virtualenv; no active process"
    }
  ]
}
```

Markdown 输出面向管理员报告、工单、邮件和聊天系统。

## 测试策略

测试重点是防误删，而不是只验证功能能跑。

单元测试：

- path validator。
- glob matcher。
- 规则优先级。
- 风险分级。
- 配置合并。
- plan 生成。
- history 序列化。

属性测试和 fuzz 测试：

- 危险路径永远不能通过 validator。
- 被接受的路径必须是绝对路径，不能有控制字符或 `..` 组件。
- 符号链接 fixture 不能绕过 blocked/protected 规则。

集成测试：

- 构造 alice、bob 这样的 fake home。
- 构造 pip、conda、HuggingFace、wandb、项目目录和 Docker-like fixture。
- preview 不修改任何文件。
- `clean --apply` 只删除符合条件的 `safe-auto`。
- protected 和 blocked fixture 永远不删除。
- admin `--all-users` 默认不删除 other-user 路径，除非显式授权。
- plan 执行前如果路径身份变化，必须拒绝删除。

命令测试：

- JSON schema 稳定。
- Markdown report 可以生成。
- exit code 语义稳定。
- 成功和失败动作都会写 history。

官方命令 mock 测试：

- `pip`、`uv`、`conda`、`docker`、`journalctl`、`apt` 必须通过 fake binary 或 mock runner 测试。
- 测试调用参数、执行用户、环境变量和失败降级。
- CI 中禁止调用真实系统清理命令。

静态检查：

- `scanner` 和 `rules` 包不能调用 `os.Remove` 或 `os.RemoveAll`。
- 只有 `safety` 和 `executor` 包可以使用破坏性 API。
- 任何直接删除 helper 都必须有 blocked/protected 路径测试。

回归语料：

```text
testdata/lab-home/
  alice/.cache/pip/
  alice/miniconda3/envs/project-a/
  alice/project/data/
  alice/project/checkpoints/
  alice/project/.pytest_cache/
  alice/project/build/
  bob/.cache/huggingface/
  bob/scratch/tmp-run/
```

预期分级：

```text
.cache/pip            safe-auto
project/.pytest_cache review 或 safe-auto，取决于策略
project/build         review，除非 .sieverc 允许
project/data          protected
project/checkpoints   protected
miniconda3/envs       protected
.cache/huggingface    protected
.ssh                  blocked
```

## 交付阶段

Phase 1：CLI core

- scan、plan、clean、report、history、protect、allow、rules、doctor。
- 当前用户模式。
- 显式 admin scan 模式。
- Ubuntu/Debian 系统支持。
- 可选 Docker 模块。
- JSON 和 Markdown 报告。

Phase 2：TUI

- 按风险、用户、模块、大小浏览候选项。
- 在候选列表里保护或允许路径。
- 预览 plan 并执行安全动作。

Phase 3：Web

- 管理员磁盘用量和可回收空间面板。
- 用户自助查看个人清理候选项。
- 规则管理 UI。
- 报告导出和可选审批流程。

## 第一版明确决策

- 第一版不做 Podman。先做 Docker，因为科研服务器上 Docker 更常见；等 container 接口稳定后再加 Podman。
- Conda cache 默认是 `review`。第一版可以允许管理员配置把部分 conda cache subtype 调整为 `safe-auto`，但内置默认保持保守。
- root 报告默认使用 `owner-summary`。需要完整路径时，可以通过 `--privacy path` 或管理员配置开启。跨用户扫描默认不暴露详细用户路径。
