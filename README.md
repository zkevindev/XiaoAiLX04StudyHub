# XiaoAiLX04StudyHub

将小米小爱触屏音箱 LX04（Android 8.1、800×480 横屏）改造为多学段儿童 AI 学习桌面，支持家长作业下发、语数英练习、教材阅读、语音老师、错题复习、音乐故事和桌宠陪伴。

本项目是面向小米 LX04 的独立社区项目，不是小米官方产品。音箱端使用原生 Java，后端使用 Go + SQLite，家长通过手机或电脑浏览器管理。可在支持 ADB 安装和切换桌面的设备上自建使用。

## 核心功能

- **每日作业与多孩子档案**：家长可创建单条或批量作业、编辑模板、绑定学科练习和专注时长；设备实时同步，保留最近 15 天完成记录。任务、错题、星星和设备绑定按孩子档案隔离。
- **离线打卡与断点续学**：联网后缓存当天任务和桌面设置，离线完成记录保存在本机，网络恢复后自动补传；英语、听写、口算、故事和教材阅读支持按原进度继续。
- **语数英与教材**：内置拼音、识字、词语、阅读、古诗、英语词卡和分年级口算示例。家长可上传 **1—9 年级语文或英语上下册 PDF**，确认版本、整理课文并发布后供孩子阅读和练习。
- **错题复习与成长激励**：新错题按 1 / 3 / 7 天间隔复习，三次记牢后标记掌握；支持星星、徽章和心愿兑换。
- **多平台 AI**：支持 DeepSeek、通义千问、Kimi、智谱、豆包、硅基流动、OpenAI 和自定义 OpenAI 兼容接口；提供渠道测速、模型试用、用量统计和部分平台余额查询。
- **语音老师与实时对话**：支持按住说话、可选离线唤醒、级联 ASR → LLM → TTS，以及 OpenAI Realtime、Gemini Live、MOSS Live。Edge-TTS 提供中英文音色和本地缓存。
- **音乐、故事与桌宠**：扫描 `MUSIC_DIR` 生成歌单，支持网页上传、HTTP Range 播放和睡前定时；提供故事、三只学习伙伴、夜间时钟和专注计时。
- **家庭部署与运维**：支持 Docker、HTTPS 反代、WebDAV 备份、APK OTA 双通道发布，以及带 Ed25519 验签的后端更新和回滚。
- **Octop 微信扩展**：可选接入 Octop，在微信中查询进度、布置作业、发送音箱留言、调整星星和点播故事。

### 使用边界

- 内置课程是基础示例，不代表完整教材或与出版社教材同步。
- 教材 PDF 由家长主动导入，项目不预装、不批量下载教材；请自行确认内容使用范围。
- 默认 APK 不包含离线唤醒模型。含模型构建需要额外下载依赖，公开分发前应核对[第三方声明](THIRD_PARTY_NOTICES.md#唤醒模型的再分发)。
- LX04 的麦克风、回声消除、内存和唤醒效果受系统固件影响，桌面预览和 JVM 测试不能替代真机验收。

## 快速启动后端

### 本机运行

安装 Go 1.26.2 或同支更高补丁版本。首次构建会下载 `server/go.mod` 固定的模块。

```bash
make test
make build-server
make run
```

打开 `http://127.0.0.1:8765/admin/`，从 `data/admin-setup-code` 读取首次设置码。`make build-server` 输出 `dist/studyhub` 和 `dist/web/`；`make run` 使用根目录 `data/` 保存运行数据。

只使用网页后台时无需设备令牌。连接音箱前，生成独立的 `DEVICE_TOKEN` 并在音箱中填写相同值：

```bash
export DEVICE_TOKEN="$(openssl rand -hex 32)"
make run
```

后端默认只监听回环地址。设备从另一台机器访问时，推荐通过 [HTTPS 反向代理](docs/https-guide.md)；可信局域网内也可显式设置 `LISTEN_ADDR=0.0.0.0:8765`。非回环监听必须配置设备令牌。

### Docker 部署

```bash
cd server
cp .env.example .env
# 在 .env 中设置 DEVICE_TOKEN，可用 openssl rand -hex 32 生成。
docker compose up -d --build
```

Compose 默认只发布到宿主机 `127.0.0.1:8765`，同机 Caddy 可直接反代。需要在可信局域网开放时，在 `server/.env` 设置 `STUDYHUB_BIND_ADDR`；公网访问仍应使用 HTTPS 反代。

首次设置码位于 `server/data/admin-setup-code`。SQLite、教材、OTA 文件和缓存均保存在挂载的 `server/data/`，不要将该目录提交到 Git。

## 构建 Android APK

需要 JDK 17—24、`zip` 和 Android SDK Command-line Tools。设置 `ANDROID_HOME`，接受 SDK 许可并安装固定版本：

```bash
sdkmanager "cmdline-tools;22.0" "platforms;android-27" "build-tools;34.0.0"
make build-apk
```

输出 `dist/lx04-study-launcher.apk`，适配 LX04 的 Android 8.1 / ARMv7。安装后在「家长」中填写后端 HTTPS 地址和设备令牌：

```bash
adb install -r dist/lx04-study-launcher.apk
```

默认构建不包含唤醒模型，仍可按住说话或进入实时语音。本地测试自动唤醒可运行：

```bash
make build-apk-with-wake-model
```

该构建额外需要 Python 3.11+ 和 `curl`，会下载固定版本的模型及运行库并校验 SHA-256，输出 `dist/lx04-study-launcher-with-wake-model.apk`。可用 `STUDYHUB_ANDROID_CACHE` 指定依赖缓存目录。

默认使用本地生成的调试密钥。正式发布时通过环境变量设置：

- `STUDYHUB_APK_KEYSTORE`
- `STUDYHUB_APK_KEY_ALIAS`
- `STUDYHUB_APK_STORE_PASSWORD`
- `STUDYHUB_APK_KEY_PASSWORD`（可选，未设置时使用 store password）

两个构建使用相同包名，覆盖安装要求签名一致。私钥和密码不要提交到仓库。

## 部署与 HTTPS

### 交叉编译和 systemd 部署

`make build-all` 可生成 Linux amd64 / arm64、macOS arm64 和前端静态文件。自动部署脚本目前构建并上传 Linux amd64：

```bash
# 先在 SSH 客户端配置密钥、服务器别名并确认主机指纹。
cp deploy-server.json.example deploy-server.json
# 在 deploy-server.json 中填写 SSH 别名或 user@host。
make deploy-server
```

脚本在远端 `/opt/lx04-studyhub/` 安装服务和静态控制台，默认只监听回环地址。目标账户需要有安装 systemd 服务的权限。设备令牌和首次设置码只从服务器私有文件读取。

前端源文件位于 `server/web/`。Go 从 `WEB_DIR` 读取静态文件，默认是进程工作目录下的 `./web`。从仓库根目录运行已编译二进制时，可使用：

```bash
WEB_DIR="$PWD/dist/web" ./dist/studyhub-darwin-arm64
```

单独托管前端时，将同站点的 `/admin/` 指向静态目录，并将 `/api/` 和 `/healthz` 反代到 Go。控制台使用同源 Cookie，子路由使用 URL 片段，可直接刷新。

公网部署请继续阅读[自动 HTTPS 部署指南](docs/https-guide.md)。已有 Caddy 站点时，不要直接运行会覆盖配置的脚本，应手动合并 `deploy/Caddyfile.example`。

## 家长账号与邮件找回

- 未预设 `ADMIN_PASSWORD` 且没有已保存密码时，使用数据目录中的 `admin-setup-code` 完成首次设置；成功后此码失效。
- 在「系统管理 → 账号与密码」中可修改密码或生成离线恢复码。改密和重置会使旧登录会话失效。
- 配置「邮件找回」后可发送测试邮件。SMTP 授权码应使用服务商的应用专用密码。
- 网页中保存的账号和邮件设置优先用于后续运行；以下环境变量可用于初始化 Docker 或 systemd 环境。

```dotenv
ADMIN_RECOVERY_EMAIL=parent@example.com
SMTP_ADDR=smtp.example.com:465
SMTP_FROM=studyhub@example.com
SMTP_USERNAME=studyhub@example.com
SMTP_PASSWORD=your-smtp-app-password
SMTP_TLS_MODE=implicit
```

`implicit` 常用 465 端口，`starttls` 常用 587 端口。实际端口和加密方式以邮件服务商说明为准。

## 后端签名更新

在开发电脑生成 Ed25519 发布密钥，私钥只留在开发电脑；将公钥放到服务器的 `server/data/server-release-public.pem`：

```bash
umask 077
openssl genpkey -algorithm Ed25519 -out deploy/studyhub-release-signing.key
openssl pkey -in deploy/studyhub-release-signing.key -pubout -out deploy/studyhub-release-public.pem
```

在服务器的 `server/.env` 设置公钥和实际上传入口，再使用当前 Compose 配置启动一次：

```dotenv
STUDYHUB_RELEASE_PUBLIC_KEY_PATH=/data/server-release-public.pem
STUDYHUB_RELEASE_ORIGIN=https://study.example.com
```

HTTPS 由反代终结时，还需设置 `STUDYHUB_RELEASE_PROXY_KEY_PATH` 为容器内共享随机密钥文件，并让反代覆盖 `X-Forwarded-Proto: https` 和 `X-StudyHub-Release-Proxy`；后者必须与密钥文件内容一致。反代应保留原始 Host。

生成更新包（默认 Linux amd64，ARM64 服务器使用 `--arch arm64`）：

```bash
python3 scripts/package_server_update.py v1.18.0 --key deploy/studyhub-release-signing.key
```

登录「系统管理 → 后端更新」，填写当前家长密码，上传 `.tar.gz` 和同名 `.sig`。更新进程验签后备份数据库并切换程序及网页；健康检查失败会恢复原版本。发布包中的数据库迁移应兼容上一版。

## WebDAV 媒体与备份

1. 在文件服务中开启 WebDAV，准备媒体、教材和独立备份目录，并为账号授予必要权限。
2. 登录「系统管理 → WebDAV 与备份」，填写地址、账号和相对目录。地址必须能从 **StudyHub 后端**访问，传输应使用 HTTPS 或可信私有网络。
3. 在「音乐与故事」中浏览、预览或导入 WebDAV 媒体；在「教材管理」中选择 WebDAV 上的 PDF，再完成版本核对和课文发布。
4. 手动或按日备份。每份 ZIP 包含一致性 SQLite 快照及快照引用的教材 PDF，由家长管理保留周期。该流程是从 StudyHub 到 WebDAV 存储的单向备份。

## Octop 微信扩展

接入说明和 Skill 位于：

- [Octop 微信机器人双向接入指南](docs/octop-wechat-guide.md)
- [Octop StudyHub Skill](.agents/skills/octop-studyhub-wechat/SKILL.md)

设备令牌与机器人令牌应分开生成。包含机器人令牌的接入指令只能发给自己的 Octop 实例，不要发到群聊、Issue 或公开日志。

## 文档与原型

- [整体架构](ARCHITECTURE.md)
- [多模型配置、统计口径与实现调研](docs/multi-llm.md)
- [实时语音设计与联调](docs/lx04-voice-agent-design.md)
- [教材接口契约](docs/textbooks-contract.md)
- [HTTPS 反向代理](docs/https-guide.md)
- [第三方依赖与素材声明](THIRD_PARTY_NOTICES.md)
- [800×480 交互原型](docs/ui-prototype.html)
- [桌宠动作预览](docs/pet-preview.html)与[黏土桌宠设计草案](docs/lx04-desk-pet-design.md)

## 本地验证

核心回归检查：

```bash
make test
node scripts/verify_parent_todos.mjs
python3 scripts/verify_learning_flow.py
python3 scripts/verify_ota_download.py
python3 scripts/verify_wake_word.py
python3 scripts/verify_voice_capture.py
python3 scripts/verify_voice_overlay.py
python3 scripts/verify_speech_playback.py
python3 scripts/verify_grade_math.py
python3 scripts/verify_chinese_learning.py
```

家长端浏览器回归：

```bash
node scripts/verify_llm_web.mjs
node scripts/verify_templates_web.mjs
node scripts/verify_review_web.mjs
node scripts/verify_ota_web.mjs
node scripts/verify_textbooks_web.mjs
```

其他设备侧检查包括 `verify_launcher_return.py`、`verify_pet_selection.py` 和 `verify_textbooks_android.py`。部分脚本需要 Chromium、Java 或本地构建工具；实时 Edge-TTS 联调需另设 `STUDYHUB_TEST_LIVE_TTS=1`。测试均使用临时数据，不应指向家庭生产数据库。

## 许可

项目自有源码使用 [Apache-2.0](LICENSE)。上游依赖、录音、模型和字体等见[第三方声明](THIRD_PARTY_NOTICES.md)。运行数据、导入教材和家庭媒体由部署者自行管理，不应提交到公开仓库。
