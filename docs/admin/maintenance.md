# 备份、升级与搬家

## 备份与恢复

在“系统 → 维护”下载全部数据、插件和工作区里的文件。

此外，每当新版本需要升级数据库结构时，MofuBot 会在执行迁移之前自动用 `VACUUM INTO` 在数据目录的 `backups/` 文件夹下留一份一致快照（形如 `pre-s0045-20261228-033500.db`，最多保留最近 5 份），无需人工干预。

恢复时停止服务，删除数据目录里的 `mofubot.db*` 和 `plugin-store`，再把备份解压进去（若只从 `backups/pre-s*.db` 恢复数据库，删掉 `mofubot.db*` 后把对应快照复制为 `mofubot.db` 即可）。备份不含 `secret-key`，需要单独保存；它丢失后，已保存的第三方密钥无法解密。

## 升级

后台左侧版本号旁和“系统 → 维护”会自动提示新版本，并汇总当前版本到目标版本之间的全部“升级提醒”。

### 方式一：在后台一键更新（推荐）

按[部署](../operations.md#用-docker-compose-运行含可选的一键更新器)启用配套的 `mofubot updater` 辅助容器（或接入自定义外部更新器）后，在“系统 → 维护”可以直接点击更新到最新稳定版，也可以展开“选择其他版本”指定更高的版本或测试版。

- 更新器只允许拉取指定镜像仓库并核验镜像版本标签，主容器不需要接触宿主机 Docker/Podman 接口。
- 重建过程会等待正在进行的请求收尾（约 2~5 秒），新容器就绪后页面会自动刷新。
- 若自定义 CI/CD 接入，只需要让 `MOFUBOT_UPDATER_URL` 实现两个带 `Authorization: Bearer <MOFUBOT_UPDATER_TOKEN>` 校验的接口：
  - `GET /status`：返回 `{"state":"idle|updating|succeeded|failed","target_version":"...","message":"...","url":"..."}`
  - `POST /update`：接收 `{"version":"...","image":"ghcr.io/vod-studio/mofubot@sha256:...","current_version":"..."}`，返回 `202 Accepted`

### 方式二：手动拉取镜像

1. 先在后台“系统 → 维护”或[更新日志](../../CHANGELOG.md)查看“升级提醒”。
2. 在“系统 → 维护”下载一份备份。
3. 拉取新的镜像，删掉旧容器，再用原来的参数重新运行。数据在数据卷里，删除容器不会丢：

   ```bash
   docker pull ghcr.io/vod-studio/mofubot:latest
   docker rm -f mofubot
   docker run -d --name mofubot -p 8787:8787 \
     -v mofubot:/data \
     ghcr.io/vod-studio/mofubot:latest
   ```

使用 Docker Compose 时执行 `docker compose pull mofubot && docker compose up -d mofubot` 即可。

### 方式三：Watchtower / Podman 自动更新

镜像同时提供精确版本（`:0.2.31`）、次版本浮动标签（`:0.2`）和 `:latest`。你可以按自己的策略配合 Watchtower 或 Podman `auto-update`（镜像和示例配置已包含 `io.containers.autoupdate=registry` 标签）自动追补丁或追新版。

### 关于降级与回滚

数据库迁移是只追加、单向不可逆的；旧版程序会拒绝打开已被新版迁移过的数据库，因此后台不支持原地降级。如果升级后确需回退到更旧的版本：

1. 停止 MofuBot 容器。
2. 删除数据目录里的 `mofubot.db*`，将升级前自动保存在 `backups/` 下的 `pre-s*.db` 快照（或手动下载的备份）还原为 `mofubot.db`。
3. 换回旧版镜像启动。注意：回退快照会丢弃升级后新产生的对话和改动。

后台左侧显示当前安装的版本号，手机上在“更多”里，可以对照[更新日志](../../CHANGELOG.md)查看这版的变化。“系统 → 维护”还显示构建时的提交、已经运行的时间、占用的空间、迁移前自动快照和上次备份的时间。

换模型或升级之后，可以[用同一组题目对照回答](troubleshooting.md#检查回答质量)。

## 搬家

在“系统 → 维护”的“把数据搬到别的服务器”里导出一个网站的机器人、设置、聊天室、学到的说法、记忆、对话、提醒、待办、自己上传的表情、歌单、自己的音色和补充资料，到另一套部署的同一位置导入。

导入前会列出每类新增多少、已经有多少，可以只选一部分；两边都有的保留目标里的，重复导入不会多出记录，中途出错时一条都不保存。要求被忘记的人和关闭了记忆的人，导入后仍然不记。文件里有用户的对话和记忆，不含密钥与模型来源；机器人[选好的音色](../bot/voice.md)跟着语音模型走，也不带过去，要在新的部署里重选。[自己的音色](../bot/voice.md#自己的音色)带过去的是录音，在新的部署里同步或第一次说话时，再到各个账号里做出来。
