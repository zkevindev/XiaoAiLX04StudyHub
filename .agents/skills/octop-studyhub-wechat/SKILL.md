---
name: octop-studyhub-wechat
description: >-
  Connect an Octop WeChat/WeCom AI Expert to XiaoAI LX04 StudyHub so parents can
  query daily homework progress, mistakes, and stars, assign homework from forwarded
  teacher messages, send voice messages to specific LX04 speakers, award stars,
  play bedtime stories, manage multiple child profiles, and remotely control speaker
  volume or night mode directly from WeChat.
  Use this skill whenever the user asks about their child's homework, progress,
  mistakes, stars, wants to assign homework, send a message to an LX04 speaker,
  play a story, check online devices, switch children, or control speaker volume/night mode.
---

# LX04 StudyHub 微信机器人技能（v1.15）

复制 `config.env.example` 为 `config.env`，填写 StudyHub 地址和机器人令牌后，即可调用 `./scripts/studyhub_bot.sh`：

- 查询今日学习日报 / 作业进度 / 星星 / 错题：`./scripts/studyhub_bot.sh summary [YYYY-MM-DD] [孩子姓名]`
- 查看作业清单：`./scripts/studyhub_bot.sh todos [YYYY-MM-DD] [孩子姓名]`
- 布置作业（支持转发老师微信群长段文字与指定孩子姓名）：`./scripts/studyhub_bot.sh assign "<作业内容>" [YYYY-MM-DD] [孩子姓名]`
- 给 LX04 音箱发家长语音留言（可指定设备名）：`./scripts/studyhub_bot.sh message "<留言内容>" "<称呼>" [设备名称]`
- 奖惩星星：`./scripts/studyhub_bot.sh stars <增减数字> "<原因>" [孩子姓名]`
- 远程播放或现编睡前注音故事（可指定设备名）：`./scripts/studyhub_bot.sh story "<主题>" [分类] [设备名称]`
- 查看多台学习设备状态：`./scripts/studyhub_bot.sh devices`
- 远程控制音箱（音量 / 夜间模式 / 停播）：`./scripts/studyhub_bot.sh control <volume|night_mode|stop_audio> [值] [设备名称]`
- 查看多孩子档案列表：`./scripts/studyhub_bot.sh profiles`
- 自然语言一站式指令（自动识别孩子姓名、设备查询、调音量、夜间模式等）：`./scripts/studyhub_bot.sh command "<家长原话>"`

回复家长时优先展示返回 JSON 中的 `reply` 字段，切勿泄露任何 Token。
