# 发布草稿参考

## 面向普通用户的措辞

优先回答“现在能做什么、在哪里操作、解决了什么使用问题”。队列、缓存键、请求头、接口字段、转码分片等实现细节留在证据映射中，发布日志尽量省略。必要的产品名、设置名和安装组件名可以保留，并说明用途；简化措辞不能扩大效果或省略重要限制。

- “缩略图使用独立单任务队列”可写为“网盘视频的缩略图会在后台逐个生成，减少同时读取网盘文件”。
- “不同转码时间线的分片混用”可写为“修复网页播放拖动进度后可能出现的播放异常”。
- 安装方式变化应写清操作，例如“macOS 用户需在「工具」中下载安装 FFmpeg，用于生成缩略图、截图和播放部分视频”。

## 整体比较

以下命令假设 ref 已核验且对象已获取。先看两端快照的净差异，再按需追溯；提交列表用于核对范围和寻找证据，不作为日志大纲。

```bash
git diff --stat "$base_tag" "$target_sha"
git diff "$base_tag" "$target_sha"
# 按功能检查最终差异及两端源码
git diff "$base_tag" "$target_sha" -- path/to/feature
git show "$base_tag:path/to/file"
git show "$target_sha:path/to/file"
# 补充变更意图，包含没有 PR 的提交
git log --format='%H%n%B' "$base_tag..$target_sha"
```

## 构建资产

执行时以目标 ref 的 workflow 为准：

- 主程序包：`javboss-VERSION-PLATFORM.zip`；平台为 `windows-x86_64`、`linux-x86_64`、`macos-x86_64`、`macos-arm64`。
- 扩展包：`javboss-browser-extension-vEXTENSION_VERSION.zip`；版本取构建 SHA 下 `browser-extension/manifest.json`，不要套用主程序版本。
- 最后的 `publish` job 通过 `gh release create --draft --generate-notes` 创建草稿；自动生成的正文随后替换为核实过的中文日志。

## GitHub CLI

以下是分阶段示例，先完成 SKILL.md 中的前置检查并给变量赋值。文件正文用文件工具或带引号的 heredoc 写入，不插值到 shell 命令。

```bash
release_repo=Solr159/JavBoss

# 分页查 Release；草稿按 tag_name 精确匹配并确认唯一，再按 ID 读取。
# jq -s 兼容没有 --slurp 的旧版 gh。
gh api --paginate "repos/$release_repo/releases?per_page=100" | jq -s 'add'
gh api "repos/$release_repo/releases/$release_id"

# dispatch 前后读取同一条件的运行列表，并记录请求时间。
gh run list --repo "$release_repo" --workflow release-draft.yml \
  --event workflow_dispatch --branch "$release_ref" --limit 50 \
  --json databaseId,headSha,createdAt,status,conclusion,url,displayTitle

# include_extension 必须来自用户明确选择，false 也显式传入。
gh workflow run release-draft.yml --repo "$release_repo" --ref "$release_ref" \
  -f "release=$release_version" -f "publish_browser_extension=$include_extension"

gh run view "$release_run_id" --repo "$release_repo" \
  --json databaseId,headSha,status,conclusion,jobs,url

# release_prewrite_file 为刚核验的草稿 JSON；保留元数据及草稿状态。
jq --rawfile body "$release_notes_file" \
  '{tag_name, target_commitish, name, prerelease, draft: true, body: $body}' \
  "$release_prewrite_file" > "$release_payload_file"
gh api --method PATCH "repos/$release_repo/releases/$release_id" \
  --input "$release_payload_file"

# 回读验证；最终链接使用这次返回的 html_url。
gh api "repos/$release_repo/releases/$release_id"
```

`gh workflow run` 可能不返回 ID，必要时通过日志中的 `RELEASE`、扩展选项和 Release 信息确认归属；不能把 dispatch 成功当作构建成功。超时后先查询是否已生效再决定下一步。
