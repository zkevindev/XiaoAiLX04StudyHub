# 多模型接入与用量

家长后台的「AI 管理 → 渠道管理」支持保存多个上游渠道。渠道行内可测试连接或测速，可下拉选择单个模型、手动填写模型 ID，或批量测速该渠道返回的全部模型。批量测速最多同时测试 3 个模型，每个模型默认发送 1 次文本对话请求；可随时停止并保留已完成结果。测速会计入该渠道用量。音箱当前使用的渠道通过「设为当前」切换，渠道默认模型可单独编辑。

模型试用按渠道和模型保留独立会话。支持流式输出的模型会边生成边显示，回复下方显示首字耗时和总耗时。生成时可以先输入新问题，点击「打断并发送」才会结束当前回复并发送新问题，已收到的文字会留在会话中。

天气问答先从 Open-Meteo 获取数据，再由所选模型生成回复，调用用途记为「天气问答」。「最近三天」包含今天和前两天，「未来三天」包含今天和之后两天。可用性按成功和失败计算，取消单列。

## 配置和兼容性

预设 DeepSeek、通义千问、Kimi、智谱、豆包、硅基流动和 OpenAI；自定义接入支持 OpenAI Chat Completions 格式，可连接兼容网关。模型名称应使用平台控制台已开通的名称，豆包也可填写推理接入点 ID。预填名称只是配置起点，实际可用性以测试连接结果为准。

原有 DeepSeek 设置保留为编号 0 的配置，不复制或覆盖密钥；新配置保存在独立表中，未主动切换时继续使用原有配置。配置列表不会返回 API Key；编辑时留空会保留原密钥，变更平台或服务地址则需要重新输入。浏览器不持久保存密钥。

所有 AI 功能共用一次读取的当前配置：AI 老师、语音问答、口算出题、作业解析、故事、生字候选、英语跟读和古诗点评。语音识别与语音合成仍由各自配置负责。

## 两类统计

- **本系统用量**：从启用统计起，逐次记录请求时间、配置编号、平台、模型、用途、调用结果、耗时及平台返回的输入、输出和缓存 Token。数据保留 90 天；页面提供今天、7 天和 30 天视图，按北京时间计算。用量表不保存问题、回答、录音或密钥。输入缓存命中属于输入 Token 的组成部分，不额外叠加到总量。
- **平台账户余额**：手动查询 DeepSeek、Kimi 官方国内端点的可用余额及赠金/代金券、充值/现金余额。该余额覆盖整个平台账户，与本系统用量口径不同；不同币种分别展示。自定义代理及未适配平台显示查询说明和官方控制台入口。请求失败不会显示为零余额。

未返回完整 Token 字段的请求记为「未返回用量」。取消或失败也可能消耗 Token，不将它们推断为免费。历史调用无法从本系统补录，不以字符数推算 Token，也不凭固定价格冒充真实费用。

## 图表阅读

每日趋势可切换调用次数与已知 Token，点选日期查看当天结果和未返回用量的请求。结果分布区分成功、失败和取消；Token 结构中的缓存命中只表示输入 Token 的子集。模型排行可按调用次数或已知 Token 切换，用途分布展示每种学习功能的调用。

所有图表使用同一次汇总响应，后端以事务快照保证总计与分组一致。无调用时显示空状态；有调用但未返回 Token 时展示调用和缺失提示，不生成推测 Token 或费用曲线。

## 开源实现调研（2026-11-26）

以下 Star 数只是调研当日约数，会随时间变化；链接固定到对应代码版本，用于说明实现思路而非依赖关系。

| 项目 | 当日 GitHub 约数 | 参考位置和做法 |
| --- | ---: | --- |
| [New API](https://github.com/QuantumNous/new-api) | 52.5k stars | [缓存用量归一化](https://github.com/QuantumNous/new-api/blob/81c1fd20efade39a5d5692c8018dfef4cfb30e1d/relay/channel/openai/usage.go)、[余额适配](https://github.com/QuantumNous/new-api/blob/81c1fd20efade39a5d5692c8018dfef4cfb30e1d/controller/channel_balance.go)：平台字段和查询能力分别处理。 |
| [One API](https://github.com/songquanpeng/one-api) | 37.5k stars | [Go 适配接口](https://github.com/songquanpeng/one-api/blob/8df4a2670b98266bd287c698243fff327d9748cf/relay/adaptor/interface.go)：平台请求转换与业务接口分开。 |
| [Bifrost](https://github.com/maximhq/bifrost) | 10.0k stars | [用量结算](https://github.com/maximhq/bifrost/blob/53c2fcc22acd5ec4a02b4bd03da9bcb34856c055/plugins/governance/tracker.go)：区分调用结果和已返回的消费，用量数据有明确的存在状态，每次实际请求单独核算。 |

在现有单二进制 Go 服务中采用上述分层思路：学习业务调用统一模型客户端，配置管理、余额查询和用量存储分别实现。自定义兼容地址也可连接这些网关，由网关处理更多原生协议与路由。

官方接口参考：[DeepSeek 余额](https://api-docs.deepseek.com/api/get-user-balance.md)、[Kimi 余额](https://platform.kimi.com/docs/api/balance)、[百炼模型用量](https://help.aliyun.com/zh/model-studio/model-usage-statistics)、[硅基流动接口停用公告](https://docs.siliconflow.cn/docs/release-notes/overview?release=api-service-adjustment-userinfo-endpoint-deprecation)。硅基流动旧 `/user/info` 已于 2026-08-14 停止服务，因此本项目不调用该旧接口。
