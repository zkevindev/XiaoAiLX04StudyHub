# Octop 微信机器人接入指南（v1.15）

通过 Octop，家长可以直接在微信里对话完成：
- 查今日作业进度、错题与星星罐（支持多孩子按姓名查询，如「查一下妹妹今天的作业」）
- 转发老师微信群作业，一键智能拆解任务与词表下发到 LX04
- 给指定音箱发家长语音留言 / 点播睡前注音故事
- 查看多台学习设备在线状态与 IP
- 远程控制音箱：**音量调到 50%**、**进入夜间模式**、**退出夜间模式**、**停止播放**
- 开启「实时事件提醒」后，孩子语音回复、今日作业全通关或兑换心愿会实时推送通知

## 零门槛一键接入 / 升级（推荐）
1. 打开 StudyHub 家长后台 → **家长设置 → 微信与日报**。
2. 点击 **「一键生成令牌」** → 点击页面底部 **「保存设置并同步到音箱」**。
3. 点击 **「复制给 Octop 的接入指令」**，直接粘贴发送给微信里的 Octop 即可自动安装/升级最新 `v1.15` 技能并完成连通性自检。

设备令牌用于音箱。给 Octop 使用新生成的机器人令牌，只把带令牌的接入指令提供给你的 Octop 实例。

> 接入指令包含机器人令牌，等同于访问凭据。不要发到群聊、公开频道、GitHub Issue 或日志中；误发后应立即在家长后台重新生成令牌，并撤销或替换旧配置。

## 手动脚本调用参考
技能脚本位于 `octop-studyhub-wechat/scripts/studyhub_bot.sh`：
```bash
./scripts/studyhub_bot.sh summary [YYYY-MM-DD] [孩子姓名]
./scripts/studyhub_bot.sh todos [YYYY-MM-DD] [孩子姓名]
./scripts/studyhub_bot.sh assign "1.口算15道 2.听写春天、花朵" "" "妹妹"
./scripts/studyhub_bot.sh message "记得喝水休息5分钟" "妈妈" "书房小爱"
./scripts/studyhub_bot.sh stars 2 "主动整理书包" "妹妹"
./scripts/studyhub_bot.sh story "小恐龙学刷牙" "bedtime" "卧室小爱"
./scripts/studyhub_bot.sh devices
./scripts/studyhub_bot.sh profiles
./scripts/studyhub_bot.sh control volume 50 "卧室小爱"
./scripts/studyhub_bot.sh control night_mode true "卧室小爱"
./scripts/studyhub_bot.sh command "把音箱音量调到40%"
```
