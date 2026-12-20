#!/usr/bin/env bash
# 把上游 Lee-xeo/Claude-Cage 的变更同步到本 fork 的双轨分支结构。
#
#   main    纯镜像上游，只允许 fast-forward
#   custom  你的全部自定义改动
#
# 用法：
#   ./sync-upstream.sh          # 有新 tag 才同步
#   ./sync-upstream.sh --check  # 只报告，不改动任何东西
#   ./sync-upstream.sh --force  # 忽略 tag 判断，直接同步
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$REPO_ROOT"

MODE="tag"
case "${1:-}" in
  --check) MODE="check" ;;
  --force) MODE="force" ;;
  "") ;;
  *) echo "用法: $0 [--check|--force]" >&2; exit 2 ;;
esac

log()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m!!\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31mxx\033[0m %s\n' "$*" >&2; exit 1; }

# ---------- 前置检查 ----------
git rev-parse --git-dir >/dev/null 2>&1 || die "不在 git 仓库里"
git remote get-url upstream >/dev/null 2>&1 || die "没有 upstream remote，先跑: git remote add upstream https://github.com/Lee-xeo/Claude-Cage.git"

# 只拦截「已跟踪文件的改动」，未跟踪文件（如本脚本）不阻塞同步
DIRTY="$(git status --porcelain --untracked-files=no)"
if [ -n "$DIRTY" ]; then
  warn "已跟踪文件有未提交改动，先提交或 stash："
  printf '%s\n' "$DIRTY" >&2
  exit 1
fi

[ -n "$(git branch --list custom)" ] || die "没有 custom 分支"

ORIGINAL_BRANCH="$(git rev-parse --abbrev-ref HEAD)"

# ---------- 拉取上游 ----------
log "拉取 upstream（含 tag）..."
git fetch upstream --tags --prune

# ---------- 判断是否需要同步 ----------
BEHIND="$(git rev-list --count main..upstream/main)"
AHEAD="$(git rev-list --count upstream/main..main)"

if [ "$AHEAD" != "0" ]; then
  die "本地 main 领先 upstream/main $AHEAD 个提交，main 已经不是纯镜像了。手动检查后再继续。"
fi

if [ "$BEHIND" = "0" ]; then
  log "main 已与上游一致（$BEHIND 个新提交），无需同步。"
  exit 0
fi

log "main 落后上游 $BEHIND 个提交"

# 找出 main 尚未包含的最新 tag
NEW_TAG=""
while read -r tag; do
  [ -z "$tag" ] && continue
  if ! git merge-base --is-ancestor "$tag" main 2>/dev/null; then
    NEW_TAG="$tag"
    break
  fi
done < <(git tag --sort=-creatordate --merged upstream/main 2>/dev/null || true)

if [ -n "$NEW_TAG" ]; then
  log "发现新 tag: $NEW_TAG"
else
  log "上游暂无 main 未包含的新 tag"
fi

# ---------- 只报告模式 ----------
if [ "$MODE" = "check" ]; then
  log "【check 模式】不改动任何东西。"
  echo
  echo "上游新增提交（前 20 条）："
  git log --oneline main..upstream/main | head -20
  echo
  echo "custom 分支已落后的提交数：$(git rev-list --count custom..upstream/main)"
  exit 0
fi

# ---------- tag 门禁 ----------
if [ "$MODE" = "tag" ] && [ -z "$NEW_TAG" ]; then
  log "没有新 tag，跳过同步（上游太活跃，按 tag 同步最省力）。"
  log "确实想立刻同步就加 --force。"
  exit 0
fi

# ---------- 同步 main（必须 fast-forward）----------
log "同步 main（fast-forward only）..."
git switch main
git merge --ff-only upstream/main || die "main 无法 fast-forward，上游可能 force-push 了。先查清楚，别硬推。"
git push origin main
log "main 已推到 origin"

# ---------- 同步 custom ----------
log "把 main 合进 custom..."
git switch custom

if git merge --no-edit main; then
  log "custom 合并成功，无冲突"
else
  warn "custom 出现冲突，已停在冲突状态。"
  warn "处理步骤："
  warn "  1. git status                 # 看哪些文件冲突"
  warn "  2. 手工解冲突后 git add <文件>"
  warn "  3. git merge --continue"
  warn "  4. git push origin custom"
  warn "rerere 已启用，之前解过的冲突会自动复用。"
  warn "想放弃这次合并: git merge --abort"
  exit 1
fi

git push origin custom
log "custom 已推到 origin"

git switch "$ORIGINAL_BRANCH"
log "同步完成。当前分支: $ORIGINAL_BRANCH"
