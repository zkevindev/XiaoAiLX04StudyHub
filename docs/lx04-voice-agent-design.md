# LX04 实时语音对话设计与实施

入口是音箱上的「AI 老师 → 实时语音」。左侧显示当前学习伙伴、会话状态和录音诊断，右侧显示双方字幕。底部固定「静音麦克风」「打断回答」与「开始对话／结束对话」。结束后可在当前页面回看字幕，再次开始会开启新会话。

[交互原型](lx04-app-preview/voice.html)

家长后台从「AI 管理 → 实时语音」进入。选中厂商后可以保存它的模型和密钥，并直接使用电脑麦克风试聊。网页试聊只影响当前会话。点击「设为音箱默认」后，新开的 LX04 会话才会使用所选厂商。

## 设备与后端的分工

```mermaid
flowchart LR
    A["LX04<br/>原生页面、录音、播放、系统 AEC"]
    B["StudyHub · Go<br/>鉴权、VAD、轮次、字幕、取消"]
    C["现有 ASR → LLM → TTS"]
    D["OpenAI Realtime"]
    E["Gemini Live"]
    F["MOSS Live"]
    G["家长后台<br/>配置厂商、网页试聊"]
    A <-->|"WebSocket · PCM + JSON"| B
    B --> C
    B --> D
    B --> E
    B --> F
    G <-->|"家长登录 · WebSocket"| B
```

StudyHub 参考 LiveKit 的 `AgentSession`，统一管理状态、说话轮次和事件，再把语音发给部署时选择的 Provider。Go 适配器在检测到当前轮开始时建立上游连接，把预录和后续 PCM 送给模型，并按厂商协议结束输入。模型回复以流式音频转给设备播放。每轮上游连接独立，完成后释放，用最近六轮已播完的文字对话恢复上下文。各厂商共用同一套取消规则。 [LiveKit AgentSession](https://docs.livekit.io/agents/logic/sessions/) · [LiveKit Realtime 模型](https://docs.livekit.io/agents/models/realtime/)

| 后端选择 | 本轮音频与字幕 |
| --- | --- |
| `cascade` | 使用当前配置的 ASR、文本模型和伙伴 TTS。识别后回传用户字幕，再回传助手字幕与现有 TTS 地址。 |
| `openai` | 对接 OpenAI Realtime WebSocket。后端将上行 16 kHz PCM 转成 24 kHz，提交音频后收取模型音频和双向字幕。 |
| `gemini` | 对接 Gemini Live WebSocket。后端发送 16 kHz PCM，使用显式 `activityStart` / `activityEnd` 控制轮次，转发模型的 24 kHz PCM 和可用字幕。 |
| `moss` | 对接 MOSS Live WebSocket。按每帧 20 ms 发送 16 kHz PCM，语句结束后补静音以触发厂商断句。协商 24 kHz PCM 下行，并用完整字幕快照更新显示。 |

厂商协议、模型及凭据都在后端。设备只使用 StudyHub 地址和设备令牌。每次连接固定使用一个 Provider，切换配置后新会话生效。厂商故障会在当前页提示，重新说话可重试当前 Provider。字幕是否能增量显示，取决于该路返回的事件。 [OpenAI Realtime 音频与事件](https://developers.openai.com/api/docs/guides/realtime-conversations) · [Gemini Live WebSocket](https://aistudio.google.com/api-reference/live) · [MOSS Live WebSocket](https://platform.moss.cn/docs/reference/moss-live/)

MOSS 适配器在 LX04 的输入轮结束后开始下发播放。上游协商 `playback: server`，设备实际播完仍由 StudyHub 的 `listen` 确认。手动打断时关闭本轮上游连接。MOSS 会话使用会话级记忆和 `delegation: none`，后端只回填本场已播完的短历史。

会话入口与 VAD 位于 [voice_session.go](../server/internal/api/voice_session.go)。新增厂商只需实现 [LiveProvider](../server/internal/voice/provider.go) 并注册后端配置。适配器接收 16 kHz 录音，输出 24 kHz 播放 PCM 和分角色的字幕，并使用会话的上下文取消上游 I/O。

## 设备协议

`GET /api/v1/ws/voice?school_grade=3&semester=first&pet=cat` 使用 `X-Device-Token` 鉴权。内网联调可沿用项目的 HTTP 配置，公网用 HTTPS/WSS。现有设备状态 WebSocket 继续负责待办和家长消息。

网页登录后连接同源 `GET /api/v1/admin/ws/voice?provider=openai`。网页和音箱使用同一套音频、字幕和打断协议。网页可以为本次试聊指定厂商，音箱使用后端默认厂商。浏览器麦克风需要 HTTPS 或 localhost。

- **上行音频**采用 16 kHz、16 位小端单声道 PCM，每个二进制消息 640 字节，即 20 ms。客户端只在聆听且未静音时发送。后端保留最多 240 ms 起始音频，连续 120 ms 有声进入一轮，连续 700 ms 安静或达到 12 秒时提交。
- **上行控制**为 JSON 的 `mute`、`unmute`、`interrupt`、`listen`、`end`。设备自然播完后发 `listen`。按结束直接关闭连接，后端也接受 `end`。
- **下行状态**包括 `ready`、`speech_started`、`processing`、`listening`、`interrupted` 和 `turn_error`。字幕用 `caption_partial`（带 `role`）、`transcript`、`assistant_transcript` 或 `reply`。部分字幕在同一行更新，最终字幕使用正常字色。
- **下行播放**对实时模型使用 `stream_start`、二进制 24 kHz 单声道 PCM16（每包最多 1920 字节）、`stream_end`。设备用有界队列和原生 `AudioTrack` 播放，播放头追上写入量后才通知后端。级联模式的 `reply` 带有 StudyHub 内部 TTS 地址。
- **打断与退出**会清空本地播放，后端取消当前轮并丢弃旧结果。播放完成确认前的中断回复不会写入下一轮上下文。退出页面、切后台、进夜间模式和网络断开都会释放设备会话。后端限制同时 8 个会话、每个最多 15 分钟，并使用 20 秒 WebSocket 心跳。

会话文字和录音仅保存在当前会话内存中。LX04 页面最多显示 24 条字幕，后端仅为当前连接保留最近六轮。实时模型接收用户音频与用于衔接的短历史，级联模式沿用后端配置的 ASR、模型与 TTS。级联回答仍受现有服务端 TTS 缓存策略约束。

设备流式播放队列最多 60 个音频包，PCM 载荷最多约 113 KiB。真机内存测试还要计入 Android 系统音频缓冲、Java 对象和界面资源。

## LX04 音频与 AEC

- 独占麦克风前暂停唤醒词监听。每次开始根据可用性选择通话、识别或麦克风音源。优先尝试通话双声道，单声道以及其他音源可按初始化结果回退。双声道按采样顺序抽取左路。
- 会话临时进入通话音频模式，使用 Android `AcousticEchoCanceler` 挂到录音的音频会话。页面显示实际选到的音源、声道和 AEC 开启状态，退出后恢复此前的音频路由与唤醒监听。 [Android AcousticEchoCanceler](https://developer.android.com/reference/android/media/audiofx/AcousticEchoCanceler)
- 首版采用自动轮流听说。播报和等待回复时暂停采集，静音只停止麦克风。想插话时先点「打断回答」。自然打断需要单独测试同时录放，并用外放回声与双讲识别结果决定是否开启。系统 AEC 效果不足时，可评估只在设备端集成独立 APM，以及录放参考对齐和 CPU 开销。 [WebRTC Audio Processing Module](https://webrtc.googlesource.com/src/+/refs/heads/main/api/audio/audio_processing.h)

## 后端配置和联调

通常可直接在网页保存配置。厂商设置和音箱默认厂商保存在后端，保存后供新会话使用。已保存的配置优先于部署环境变量。密钥字段留空会保留原值，网页接口只返回是否已设置。

也可以使用以下环境变量预设。Docker Compose 读取宿主机环境变量或服务器侧的 `.env`，systemd 部署可使用已有 `studyhub.env`。修改环境变量后按现有方式重启 Go 服务。

| 环境变量 | 取值 |
| --- | --- |
| `VOICE_PROVIDER` | `cascade`（默认）、`openai`、`gemini`、`moss` |
| `VOICE_OPENAI_API_KEY` | OpenAI API key，选 OpenAI 时必填 |
| `VOICE_OPENAI_MODEL` / `VOICE_OPENAI_VOICE` | 默认 `gpt-realtime` / `marin` |
| `VOICE_GEMINI_API_KEY` | Gemini API key，选 Gemini 时必填 |
| `VOICE_GEMINI_MODEL` | 账号可用、支持音频回复和历史初始化的 Live 模型，选 Gemini 时必填 |
| `VOICE_GEMINI_VOICE` | 可选音色；留空采用模型默认音色 |
| `VOICE_MOSS_API_KEY` | MOSS 开放平台 API Key，选 MOSS 时必填 |
| `VOICE_MOSS_MODEL` | 默认 `moss-live-1.0`，也可指定平台支持的快照 |
| `VOICE_MOSS_VOICE` | 可选音色 ID，留空使用平台默认音色 |

```bash
make test
make build-apk
```

1. 在后端网页选择厂商并完成配置，点击「开始对话」，允许浏览器使用麦克风。检查用户字幕、流式播报、手动打断和结束后释放麦克风。该流程只需要运行中的 StudyHub。
2. 试聊通过后按需设为音箱默认，再用同一个 APK 验证流式播放、断线重连和音箱音色。切换厂商后重复验证。
3. 在 LX04 测试通话音源。让录音运行 4 秒确认 16 kHz PCM 的实际采样数，比较双声道和单声道。记录扬声器媒体音量、切到通话后音量、底噪和可懂度。已知普通音源的单声道曾出现样本数翻倍。当前录音策略见[硬件音频基线](../ARCHITECTURE.md#1-硬件与系统基线已实测)。
4. 在 UI 和桌宠同时运行时连续聊 15 分钟，记录首页、空闲会话、流式播放中和退出后的进程 PSS、CPU、丢帧与首包延迟。单独做系统 AEC 开／关的同时录放 A/B，检查「只播助手」是否误识别，以及孩子插话时能否保住开头。自然打断作为通过双讲验收后的功能开启。 [Android 内存诊断](https://developer.android.com/tools/dumpsys#meminfo)
