# LX04 小橘桌宠设计方案

> 状态：设计草案，尚未作为当前版本的默认实现。现有猫、狗、兔仍使用原生 Canvas 和资源绘制；本文描述的黏土精灵图、分层口型与素材打包流程需要另行实施和真机验收。

先在桌宠待机页试做黏土小橘。**用 Blender 在电脑上渲染动态贴图，由 LX04 的原生 Canvas 播放。** 先接入完整的五种动作，再把待机姿势的眼睛和嘴巴拆成图层，让小橘能看向手指，在自己的语音播报期间张嘴。素材、动画和交互逻辑可以先在电脑上验证，帧率、内存和唤醒表现留到 LX04 真机验收。

## 现有能力

| 项目 | 可直接利用的能力 |
| --- | --- |
| 硬件和系统 | LX04 是 800×480 横屏，运行 Android 8.1 / API 27，设备 ABI 为 `armeabi-v7a`。 [硬件基线](../ARCHITECTURE.md#1-硬件与系统基线已实测) |
| 桌宠待机页 | `MainActivity` 管理桌宠待机、交互按钮和独立配音。`DeskPetView` 管理姿势、触摸、气泡、粒子和皇冠。 [MainActivity](../android/app/src/main/java/com/lx04/study/MainActivity.java) · [DeskPetView](../android/app/src/main/java/com/lx04/study/views/DeskPetView.java) |
| 角色素材 | Blender 脚本可以生成 192×192 透明 WebP 单帧，已有 `idle`、`pet`、`feed`、`play`、`sleep` 五种动作。 [小橘渲染脚本](../scripts/render_clay_cat.py) |
| 配音 | 桌宠台词通过 `ApiClient.petTtsUrl()` 取音频，由 `AudioHelper` 的 `MediaPlayer` 播放。 [ApiClient](../android/app/src/main/java/com/lx04/study/ApiClient.java) · [AudioHelper](../android/app/src/main/java/com/lx04/study/AudioHelper.java) |

## 交互和画面

以暖橘色、哑光黏土和圆润轮廓表现小橘。待机页顶部显示时钟、作业进度和星星，中间显示角色与气泡，底部放置交互按钮。角色的缩放和触摸命中使用待机页已有的场景坐标，大字体下根据气泡高度给角色留出空间。首页使用静态头像。 [现有角色动作预览](pet-preview.html)

| 场景 | 显示与反馈 |
| --- | --- |
| 进入待机 | 小橘轻微呼吸、摇尾或眨眼。第一次解码完成前显示现有 Canvas 小橘。 |
| 摸头 | 点小橘或「摸摸头」时立即出现动作和文字气泡。身体前倾、眯眼，卡片上的爱心粒子即时反馈。 |
| 喂食 | 小橘抱起小鱼干并咀嚼。黏土喂食画面直接使用烘焙进素材的小鱼干。 |
| 玩耍 | 小橘跳跃，Canvas 绘制卡片内的小球。 |
| 睡觉 | 连续 90 秒未与桌宠互动时切到睡眠循环。一次有效触摸唤醒，并触发对应动作。 |
| 播报 | 桌宠专属 TTS 实际开始播放时，在可叠加脸部的待机姿势上播放开合嘴动画。桌宠操作的文字和动作可以离线触发。 |
| 完成作业 | 作业全部完成且任务数大于零时显示皇冠和祝贺气泡。皇冠绘制在角色上方的预留位置。 |
| 回到学习 | 点击「回去学习」、返回键或切换到其它页面时，结束桌宠画面调度和本轮桌宠口型。 |

动作与语音独立计时。摸头、喂食和玩耍的身体片段播一轮后回到待机姿势。动作片段期间使用自带表情，语音若仍在播放，回到待机姿势后接续口型。喂食自带咀嚼嘴型。重复操作以最新一次为准，动作和台词沿用各自的本地计时与播放控制。

```mermaid
stateDiagram-v2
    state "页面隐藏" as Hidden
    state "待机循环" as Idle
    state "摸头 喂食 玩耍" as Action
    state "睡眠循环" as Sleep
    [*] --> Hidden
    Hidden --> Idle: 进入待机页
    Idle --> Action: 有效触摸或按键
    Action --> Idle: 动作播完
    Action --> Action: 新操作
    Idle --> Sleep: 无互动 90 秒
    Sleep --> Action: 有效触摸或按键
    Idle --> Hidden: 退出页面或熄屏
    Action --> Hidden: 退出页面或熄屏
    Sleep --> Hidden: 退出页面或熄屏
```

## 素材制作与打包

### 五种动作精灵图

1. 使用已有 Blender 脚本输出五种动作的透明单帧。先检查五张姿势预览，再批量出帧。统一取景、光照和角色脚底基准。跳跃可在原画布内上下位移，避免自动裁切造成播放抖动。
2. 把每种动作拼成一张**静态 WebP 精灵图**。每格 192×192 像素，按从左到右、从上到下排，最多每行 6 格。运行时使用帧序号计算取样矩形。打包预览中检查每格边缘在缩放时的透明度和相邻帧串色。
3. 在 `android/app/src/main/assets/pet/cat/` 放置 `idle.webp`、`pet.webp`、`feed.webp`、`play.webp`、`sleep.webp` 和 `manifest.json`。素材清单记录格式版本、帧格尺寸、帧列数、共同的脚底基准坐标，以及每个动作的文件名、有效帧数、帧率和循环方式。生成清单和精灵图时以同一份动作表为准。

| 素材动作 | 参考帧数 | 初始播放帧率 | 播放方式 |
| --- | --- | --- | --- |
| `idle` | 24 | 14 fps | 循环 |
| `pet` | 20 | 15 fps | 一次 |
| `feed` | 22 | 16 fps | 一次 |
| `play` | 22 | 16 fps | 一次 |
| `sleep` | 18 | 10 fps | 循环 |

脚本当前输出的是各个 WebP 单帧，精灵图和清单的打包是实施任务。APK 内使用 `BitmapFactory` 读取精灵图。Android 的 `ImageDecoder` 从 API 28 起提供系统动图解码接口。 [BitmapFactory 解码选项](https://developer.android.com/reference/android/graphics/BitmapFactory.Options) · [ImageDecoder](https://developer.android.com/reference/android/graphics/ImageDecoder)

### 待机表情图层

另导出待机用的无眼、无嘴底图，再导出开眼、闭眼、闭嘴、小开口和大开口图层。保持待机动画中**面部朝向及图层锚点固定**，把呼吸、摇动放在身体、耳朵或尾巴上。现有待机脚本会转动和移动头部，制作分层底图时需调整相应关键姿势。图层锚点以角色源图像素坐标记录，底图、眼睛和嘴巴使用同一套缩放与平移。测试两张表情极端帧，确保五官对齐且脸上没有重复笔画。

先支持定时眨眼、触摸时小幅移动瞳孔和说话时开合嘴。以后若需要动作片段里也能自由切嘴型，可以为相应动作逐帧导出脸部锚点和分层底图。

## Android 接入

### 绘制与生命周期

- 由 `DeskPetView` 管理动作状态和触摸。在角色绘制位置接入精灵图，把素材的脚底基准对齐到场景地面。精灵图自带身体位移与变形，Canvas 程序动画的跳跃、摇摆和挤压应用到原有画法。卡片、气泡、粒子与按钮复用现有实现。
- 首次显示待机页后异步解码，优先准备 `idle`，再按需读取当前动作。主线程负责接收已解码的位图和绘制。动作触发时若对应素材尚未就绪，该轮使用现有 Canvas 动作，下次触发时再使用已加载素材。素材缺失或解码失败时也走 Canvas。换动作、换伙伴、退出或转后台时，丢弃已失去使用场景的异步结果。
- 以 `SystemClock.uptimeMillis()` 计算帧索引。循环素材按帧数取余，小橘一次性素材的动作时长由帧数除以帧率得出，播完回到待机。绘制时重用 `Rect`、`RectF` 和 `Paint`，在帧循环中计算取样区域和当帧表情。
- `onPause`、窗口不可见、退出待机或进入夜间模式时停止下一帧调度并清理本轮口型。退出待机或换走小橘时，释放待机页的解码位图引用。返回可见状态后按当前场景恢复。首页卡片走 `drawPortrait()` 静态渲染，待机素材按需加载。 [页面与待机生命周期](../android/app/src/main/java/com/lx04/study/MainActivity.java) · [首页静态头像](../android/app/src/main/java/com/lx04/study/views/HomeScreenView.java)
- 角色身份沿用 `cat`，由 `PetSelectionStore` 和现有 `/api/v1/device/pet` 保存和同步。猫、狗、兔在同一「换伙伴」入口切换，狗和兔使用现有 Canvas 渲染。 [选择存储](../android/app/src/main/java/com/lx04/study/PetSelectionStore.java) · [设备桌宠接口](../server/internal/api/device_pet.go)

### 桌宠口型

1. `MainActivity` 通过 `onPetSpeech` 提交桌宠台词。给该次请求记录播放编号和角色，收到开始事件时核对编号、角色和页面可见性。气泡在用户操作时立即显示。
2. 用本次 `AudioHelper.PlayCallback` 的 `onState(true, null)` 驱动嘴巴。这个回调在 `MediaPlayer.start()` 之后触发。全局 `PlaybackLifecycleListener` 可能在 `prepareAsync()` 前报告活跃，当前用于唤醒词暂停。
3. 为桌宠播报补齐**按播放实例**通知的停止和替换事件，将播完、错误、主动停止、其它音频接管统一收口。换伙伴、退出待机、熄屏后也立即清理口型。新播报开始前清理旧口型，迟到的旧播放回调按编号忽略。
4. 首版在语音播放期间循环少量嘴型，关口由播放事件驱动。若要贴合响度，再从播报音频取得振幅时间序列并随播放时间采样。音素级口型需要额外的音素时间戳或对应模型。

用每次播放的回调绑定口型，音乐、故事和课文朗读各自走已有的播放路径。断网、合成失败或有气泡但无需朗读时，小橘以动作和气泡反馈。 [音频实现](../android/app/src/main/java/com/lx04/study/AudioHelper.java)

## 资源预算与真机验收

下面的数字作为首轮验收目标，统一用同一台 LX04、相同系统设置和相同页面比较现有 Canvas 版与新渲染版。

| 指标 | 首轮目标和测法 |
| --- | --- |
| APK 素材增量 | 小橘贴图和清单合计先按 ≤5 MiB 预算。以最终 APK 内文件大小为准。 |
| 解码后位图 | 同时持有待机图、当前动作图和小尺寸表情贴图，目标 ≤8 MiB。192×192 的 `ARGB_8888` 单帧约 144 KiB，满 24 格的图约 3.38 MiB。限制解码并发和在途位图，记录实际分配大小。 |
| 进程内存 | 在待机稳定后比较总 PSS，首轮目标增量 ≤15 MiB。反复换伙伴、回到学习和重进待机 20 次后，比较相同场景的稳定 PSS，排查持续增长。 |
| 画面节奏 | 待机 14 fps，睡眠 10 fps，短动作 15–16 fps 作为素材播放目标。录一段完整交互，结合 `gfxinfo` 确认动画中没有明显卡顿、跳帧或位置抖动。 |
| 交互和稳定性 | 连续待机 30 分钟，测试从摸头到喂食的快速切换、夜间切换、熄屏亮屏各一次，再测唤醒词、语音播报及学习页返回。确认声音与画面能及时收尾。 |

位图预算描述的是解码后的素材内存，PSS 是进程实测，需分开记录。真机比较时先测首页和原版待机，再测新版待机、播放动作及返回首页，同一状态各采两到三次。 [Android dumpsys](https://developer.android.com/tools/dumpsys)

```bash
adb devices -l
adb shell dumpsys gfxinfo com.lx04.study reset
# 在 LX04 上运行一轮待机、交互、回到学习再进入待机。
adb shell dumpsys gfxinfo com.lx04.study framestats
adb shell dumpsys meminfo com.lx04.study
```

## 实施顺序

| 阶段 | 工作内容 | 完成条件 |
| --- | --- | --- |
| 1　电脑端素材 | 跑 Blender 预览，出五种角色动作，完成精灵图与清单打包。 | 五种预览可辨识，透明边缘干净，帧数和尺寸可自动核对。 |
| 2　Android 画面 | 接入 `DeskPetView` 的角色绘制，处理加载失败、换伙伴、静态头像和退出。 | 在 JVM 预览或模拟器中能切五种动作，缺少素材时能回落到 Canvas。 |
| 3　桌宠语音 | 导出待机脸部图层，接专属 TTS 的实际开始、结束和取消事件。 | 测试覆盖播放准备期、播报结束、被替换、换伙伴、退出和无音频时的嘴型。 |
| 4　LX04 验收 | 通过测试 APK 上机，记录帧时序、PSS、待机和唤醒表现。 | 完成上表真机用例，确定日常待机适合使用的素材分辨率和播放帧率。 |

### 设备未到手时的验证

现有预览和回归脚本可作为基线。从仓库根目录运行。桌宠预览使用 Java2D 适配层执行当前 `DeskPetView`，会把结果写入 `docs/pet-preview/`。需要保留原图时在临时副本中运行。生成 GIF 预览时加 `--animate`，并准备 ffmpeg。

```bash
python3 scripts/preview_desk_pet.py
python3 scripts/verify_pet_selection.py
python3 scripts/verify_speech_playback.py
```

装好 Blender 后，可先生成五张材质和姿势预览。结果位于 `android/build/clay-cat-render/`。完整渲染还需要 `cwebp` 或 ffmpeg 来输出 WebP 单帧。

```bash
blender --background --python scripts/render_clay_cat.py -- --previews-only
blender --background --python scripts/render_clay_cat.py
```

接入后，在现有 JVM 预览中加入资源加载适配，检查首尾帧、循环边界、缺图回落及大字体裁切。扩展播放器替身测试，覆盖旧回调晚到、播放失败、切换到音乐和主动停止。能启动 Android 模拟器时，再检查 APK 中的资产路径和 800×480 页面布局。真机验收由上节指标和用例判定。
