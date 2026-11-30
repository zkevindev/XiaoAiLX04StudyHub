# XiaoAI LX04 儿童 AI 学习桌面：整体架构

> 目标硬件：小米小爱触屏音箱 LX04（MT8167S / ARMv7 / 800×480 / Android 8.1）
>
> 当前实现：Go + SQLite 后端、独立静态家长控制台、原生 Java Launcher
> 项目定位：无游戏和短视频干扰，融合每日作业、学科练习、教材阅读与 AI 语音老师的家庭学习终端

本文描述当前代码结构和主要数据流。早期规划、尚未默认启用的能力会在对应设计文档中单独标注。

## 1. 硬件与系统基线（已实测）

| 项目 | 实测规格 / 状态 | 对设计的影响 |
| --- | --- | --- |
| SoC / CPU | MediaTek MT8167S，4 核 Cortex-A35，`armeabi-v7a`，支持 NEON / VFPv4 | 原生 Android UI 和可选轻量 KWS 在设备运行；ASR、LLM 和实时语音上游放在后端 |
| 屏幕 | 3.97 英寸横屏，800×480，240 dpi | 固定横屏、大触控目标、低信息密度，避免依赖复杂 Web 页面 |
| 内存 | 约 974 MB RAM，原厂服务占用较多 | 使用原生 Java、自定义 View、有界音频队列和按需资源释放；内存指标以真机 PSS 为准 |
| 存储 | 系统可用空间有限 | 大型媒体、教材、数据库和 TTS 缓存主要放后端；设备教材缓存校验 SHA 并限制大小 |
| 系统与权限 | Android 8.1，userdebug / Root，支持 ADB | 可安装 APK、切换 Launcher 和恢复原厂桌面；不修改只读 `/system` |
| WebView | 系统浏览器内核较旧 | 音箱端不使用 WebView 渲染学习桌面；家长控制台面向现代手机或电脑浏览器 |
| 音频 | 多路 PCM 采集与播放 | 录音优先尝试双声道并抽取左路，保持 16 kHz 时间轴；播放使用原生音频组件 |

## 2. 当前系统组成

```mermaid
flowchart LR
    subgraph LX04["LX04 · Android 8.1"]
        UI["原生 Java Launcher\n作业 / 学科 / 教材 / 桌宠"]
        AUDIO["AudioRecord / AudioTrack / MediaPlayer"]
        KWS["可选 Sherpa-ONNX KWS"]
        CACHE["私有缓存与离线队列"]
        UI <--> AUDIO
        KWS --> AUDIO
        UI <--> CACHE
    end

    subgraph SERVER["StudyHub · Go"]
        API["HTTP REST + WebSocket"]
        ADMIN["静态家长控制台\nserver/web"]
        STORE["SQLite + 文件存储"]
        LLM["多模型适配层"]
        VOICE["ASR / 实时语音 / Edge-TTS"]
        OTA["APK 与后端发布"]
        API <--> STORE
        API <--> LLM
        API <--> VOICE
        API <--> OTA
        ADMIN --> API
    end

    subgraph EXTERNAL["按需配置的外部服务"]
        MODELS["DeepSeek / 通义千问 / Kimi\n智谱 / 豆包 / OpenAI 等"]
        LIVE["OpenAI Realtime\nGemini Live / MOSS Live"]
        EDGE["Microsoft Edge-TTS"]
        WEBDAV["WebDAV 存储"]
    end

    UI <-->|"HTTP / WebSocket"| API
    AUDIO <-->|"WAV / PCM / 音频流"| API
    CACHE <-->|"同步与重试"| API
    LLM <-->|"HTTPS"| MODELS
    VOICE <-->|"WSS / HTTPS"| LIVE
    VOICE <-->|"WSS"| EDGE
    API <-->|"备份与媒体"| WebDAV
```

### 进程与部署边界

- **Android 进程**：页面、触控、录音播放、离线缓存、可选唤醒和 OTA 安装。
- **Go 进程**：鉴权、业务数据、模型与语音上游、家长 API、设备 WebSocket、文件下载和备份。
- **静态家长控制台**：`server/web/` 中的 HTML/CSS/JS，由 Go 从 `WEB_DIR` 指定的磁盘目录提供，不嵌入二进制。
- **外部依赖**：只有启用相应功能时才需要模型、ASR 或实时语音服务；本地课程、任务、口算和已缓存内容可离线使用。

## 3. 核心数据流

### 3.1 作业、多孩子与离线同步

1. 家长在 `/admin/` 创建或批量下发作业，可绑定词表、听写、口算、教材课文或专注计时。
2. Go 按孩子档案保存任务，通过设备 WebSocket 推送变更；设备也可通过 REST 拉取。
3. Android 根据 `action_type` 和 `action_payload` 打开对应页面，完成后调用任务完成接口。
4. 断网时，任务快照和完成事件写入应用私有存储；联网、重开桌面或定时检查时重试。
5. 完成事件使用请求标识和服务端幂等规则防止重复奖励。队列按后端地址、凭据、孩子和学习档案隔离，切换服务器不能直接混传。

任务、错题、星星、心愿和设备绑定按孩子档案隔离。教材文件按教材 ID 管理，当前服务端阅读位置以教材 ID 为键，不是独立的孩子进度表。

### 3.2 课程与教材

- 内置课程由 `server/internal/curriculum/data/` 的 JSON 提供，Android 构建时复制所需数据，支持按年级和学期筛选。
- 家长上传 1—9 年级语文或英语上下册 PDF。后端用 Poppler 检查 PDF，用本地文字提取或 Tesseract OCR 生成待核对草稿。
- 只有家长明确确认教材版本、保存并发布课文后，设备才显示相应课程内容。
- PDF 保存在服务端数据目录，设备下载到私有缓存并校验 SHA-256；阅读位置先保存本机，再按原始阅读时间同步。
- 选择 AI 整理课文时只发送所选页文字，不附加孩子历史记录；禁用 AI 时仍可手工整理。

### 3.3 语音链路

**级联模式（默认）**：

```text
LX04 PCM/WAV → StudyHub ASR → 当前文本模型 → Edge-TTS → LX04 播放
```

**实时模式**：

```text
LX04 16 kHz PCM → StudyHub 会话与轮次管理
                → OpenAI Realtime / Gemini Live / MOSS Live
                → 流式 PCM 与字幕 → LX04
```

- 设备只持有 StudyHub 地址和设备令牌，上游模型密钥保存在后端。
- 普通录音优先尝试双声道并抽取左路；唤醒、提问和实时会话之间协调麦克风所有权。
- 实时会话统一处理静音、打断、取消、播放完成确认和迟到的上游结果。
- Edge-TTS 按文本、音色和语速缓存音频，默认缓存上限约 300 MiB，超限时淘汰旧文件。
- 默认 APK 不含 KWS 模型；`wakeModel` 构建通过 `WakeWordEngineFactory` 启用可选唤醒。

详见[实时语音设计与联调](docs/lx04-voice-agent-design.md)。

### 3.4 音乐、桌宠与更新

- Go 扫描 `MUSIC_DIR` 子目录形成歌单，音频通过支持 HTTP Range 的接口播放。
- 桌宠由原生 Canvas 和本地资源渲染，页面退出或后台时停止动画；角色选择可离线保存并同步。
- APK OTA 使用 stable / test 双通道，历史版本不可变保存；下载校验大小、SHA-256、包名和版本。
- 后端更新包使用 Ed25519 签名，更新前备份数据库，健康检查失败自动恢复上一版。

## 4. Go 后端

### 4.1 技术栈

| 组件 | 当前实现 |
| --- | --- |
| Go | `server/go.mod` 固定 Go 1.26.2 |
| HTTP | 标准库 `net/http`，使用带方法和路径参数的路由 |
| WebSocket | `github.com/gorilla/websocket` |
| 数据库 | SQLite，`modernc.org/sqlite`，`CGO_ENABLED=0` |
| 模型 | 统一 LLM 配置、OpenAI 兼容客户端和厂商余额适配 |
| 语音 | ASR 适配层、实时 Provider 接口、Go Edge-TTS 客户端 |
| 教材 | Poppler + Tesseract；Docker 镜像包含所需工具和中文字体 |
| 前端 | 原生 HTML/CSS/JS，无前端构建步骤 |
| 构建 | Makefile、多阶段 Dockerfile、自定义 Android 构建脚本 |

Dockerfile 当前使用 `golang:1.26.2-alpine` 构建，运行镜像基于 `alpine:3.23`。由于包含 PDF/OCR 工具、中文字体和语言模型，不应再按早期极简镜像估算体积。

### 4.2 鉴权边界

- **家长接口**：管理员 Cookie 会话，首次设置码、离线恢复码和可选邮件找回分别处理。
- **设备接口**：`X-Device-Token`；部分音频场景兼容查询参数令牌，公网仍必须使用 HTTPS/WSS。
- **机器人接口**：独立 `STUDYHUB_BOT_TOKEN`，不与设备令牌复用。
- **监听保护**：`LISTEN_ADDR` 不是回环地址时，配置校验要求非空 `DEVICE_TOKEN`。
- **上游密钥**：管理接口只返回是否已设置，不向浏览器回传已保存密钥。

### 4.3 代表性接口

完整路由以 `server/internal/api/` 的注册代码为准，下表只列主要入口：

| 方法与路径 | 用途 |
| --- | --- |
| `GET /api/v1/bootstrap` | 设备初始化状态与当前学习档案 |
| `GET /api/v1/ws/device` | 设备事件、任务和家长消息推送 |
| `GET/POST/PATCH/DELETE /api/v1/todos...` | 作业查询、创建、更新、完成和删除 |
| `POST /api/v1/todos/batch` | 原子批量下发作业 |
| `POST /api/v1/voice/ask`、`POST /api/v1/chat/ask` | 级联语音问答和文本问答 |
| `GET /api/v1/ws/voice` | 设备实时语音会话 |
| `GET /api/v1/admin/ws/voice` | 家长网页实时语音试聊 |
| `GET /api/v1/curriculum/chinese` | 按学习档案获取语文课程内容 |
| `GET /api/v1/math/quiz`、`POST /api/v1/math/generate` | 常规和 AI 口算题 |
| `GET /api/v1/review/task/{id}` | 当日错题复习内容 |
| `GET /api/v1/textbooks...` | 教材书架、课文、PDF 和阅读位置 |
| `GET /api/v1/music/playlists` | 歌单与曲目 |
| `GET /api/v1/ota/latest`、`GET /api/v1/ota/download` | 设备 OTA 检查与下载 |
| `GET/POST/PUT /api/v1/admin/llm...` | 模型渠道、试用、测速和用量 |
| `GET/PUT /api/v1/admin/webdav...` | WebDAV 配置、连接测试和备份 |
| `GET/POST /api/v1/bot...` | Octop 机器人扩展 |

### 4.4 数据与文件布局

默认 Docker 数据根目录为 `/data`，本机 `make run` 使用仓库根目录 `data/`：

| 路径 | 内容 |
| --- | --- |
| `studyhub.db` | 账号、孩子档案、任务、课程设置、错题、星星、设备和用量 |
| `textbooks/` | 家长导入的教材 PDF |
| `ota/releases/` | 不可变 APK 历史版本和元数据 |
| `tts_cache/` | Edge-TTS 音频缓存 |
| `music/` | 默认本地歌单，可通过 `MUSIC_DIR` 改到其他挂载目录 |
| `admin-setup-code` | 首次设置码，设置成功后失效 |

数据库结构由 `server/internal/store/` 的迁移函数维护，不在文档中复制易过时的建表语句。SQLite 快照通过一致性备份生成，不能直接复制写入中的数据库文件代替备份。

## 5. Android 客户端

- **系统兼容**：`minSdkVersion 26`、`targetSdkVersion 27`，原生 Java，无 WebView 和大型 UI 框架。
- **首页**：今日任务优先，底部在学习、故事音乐、成长和更多入口间切换；普通返回保留位置，完成任务后回到任务区。
- **自定义控件**：田字格、四线三格、专注表盘、桌宠、进度刻度和学习页面组件。
- **本地状态**：任务快照、离线完成队列、学习断点、教材缓存、宠物选择和 OTA 状态分别保存。
- **生命周期**：换页、切后台、熄屏和夜间模式会停止相应音频、录音、动画或网络会话，忽略旧回调。
- **返回学习桌面**：前台服务监听亮屏和解锁，提供可拖动的返回入口；主动切回原厂小爱后保留用户选择。
- **构建变体**：`noWakeModel` 为默认公开构建，`wakeModel` 额外打包 Sherpa-ONNX 运行库和模型。

主要源码位于：

- `MainActivity.java`：页面、生命周期和整体协调
- `ApiClient.java`、`DeviceWsClient.java`：后端访问和实时同步
- `AudioHelper.java`、`VoiceSession.java`、`VoiceSocket.java`：录音、播放和语音协议
- `TextbookScreens.java`、`TextbookCache.java`：教材阅读和缓存
- `OfflineTodoStore.java`、`StudyProgressStore.java`：离线任务与学习进度
- `OtaUpdater.java`、`SettingsAndOtaController.java`：更新和家长设置
- `views/`：首页、桌宠和学习控件

## 6. 仓库结构

```text
XiaoAiLX04StudyHub/
├── README.md
├── ARCHITECTURE.md
├── Makefile
├── server/
│   ├── cmd/studyhub/main.go
│   ├── internal/
│   │   ├── api/                 # HTTP / WebSocket 路由与业务处理
│   │   ├── store/               # SQLite 迁移、查询和备份
│   │   ├── llm/                 # 多模型与 OpenAI 兼容客户端
│   │   ├── voice/               # 实时语音 Provider
│   │   ├── asr/                 # ASR 适配层
│   │   ├── tts/                 # Edge-TTS 与缓存
│   │   ├── curriculum/          # 内置课程与年级学期规则
│   │   ├── textbookpdf/         # PDF 检查、文字提取与 OCR
│   │   ├── release/             # 后端签名更新与监督进程
│   │   └── webdav/              # WebDAV 客户端
│   ├── web/                     # 家长控制台
│   ├── asr_sidecar/             # 可选本地 ASR 服务
│   ├── Dockerfile
│   └── docker-compose.yml
├── android/
│   ├── app/src/main/            # Java、Manifest、资源与离线课程
│   ├── app/src/noWakeModel/
│   ├── app/src/wakeModel/
│   ├── build.sh
│   └── prepare_dependencies.py
├── scripts/                     # 构建、部署、预览与回归脚本
├── deploy/                      # Caddy、systemd 与证书代理示例
├── docs/                        # 设计文档和静态原型
└── .agents/skills/              # 可选 Octop 微信接入 Skill
```

## 7. 安全与运维约束

- 公网只暴露 HTTPS 反代端口，Go 默认监听回环地址；不要在公网直接开放 8765。
- `.env`、`deploy-server.json`、数据库、签名私钥、APK 密钥和 `server/data/` 均被 Git 忽略。
- 家长密码、设备令牌、机器人令牌和上游模型密钥分别管理，不写入文档、截图或日志。
- 教材、学习记录和备份包含家庭数据，公开仓库只保留源码、示例和必要素材。
- 反向代理需要正确覆盖 HTTPS 协议头；后端签名更新另有独立代理密钥校验。
- WebDAV 用于远程媒体、教材导入和单向备份，不作为数据库主备同步或自动故障切换机制。

## 8. 验证方式

- `make test`：Go 业务、权限、迁移、文件和接口回归。
- `scripts/verify_*`：Android 实际类的 JVM 检查、家长端脚本和浏览器回归。
- 静态预览：首页、桌宠和交互原型用于电脑端排版检查，不替代 LX04 真机验收。
- 真机重点：双声道录音、AEC、唤醒恢复、长时间内存、熄屏返回、OTA 安装和弱网同步。
