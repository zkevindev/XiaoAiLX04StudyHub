# 第三方依赖与素材

项目自有源码使用根目录的 Apache-2.0 许可。第三方依赖和素材沿用各自的许可。

| 内容 | 项目中的用法 | 来源与许可 |
| --- | --- | --- |
| sherpa-onnx 2.0.3 | 仅含唤醒模型的构建会提取 AAR 中的 Java 和 ARMv7 运行库 | [上游发布](https://github.com/k2-fsa/sherpa-onnx/releases/tag/v2.0.3) · [Apache-2.0](https://github.com/k2-fsa/sherpa-onnx/blob/v2.0.3/LICENSE) |
| ONNX Runtime | 随上游 AAR 获取 | [MIT](https://github.com/microsoft/onnxruntime/blob/main/LICENSE) · [上游第三方声明](https://github.com/microsoft/onnxruntime/blob/main/ThirdPartyNotices.txt) |
| Kotlin stdlib 2.0.21 | 仅含唤醒模型的构建从 Maven Central 获取 | [构件 POM](https://repo.maven.apache.org/maven2/org/jetbrains/kotlin/kotlin-stdlib/2.0.21/kotlin-stdlib-2.0.21.pom) · [Apache-2.0](https://github.com/JetBrains/kotlin/blob/v2.0.21/license/LICENSE.txt) |
| WenetSpeech Zipformer 中文唤醒模型 | 可选构建从上游获取 int8 权重和词表 | [模型发布说明](https://k2-fsa.github.io/sherpa/onnx/kws/pretrained_models/index.html#sherpa-onnx-kws-zipformer-wenetspeech-3-3m-2024-01-01-chinese) · [授权核对](#唤醒模型的再分发) |
| 拼音声母音频 | APK 的离线呼读音频，保留原来源和许可 | [NOTICE](android/app/src/main/assets/pinyin/initials/NOTICE) · [Unlicense](android/app/src/main/assets/pinyin/initials/LICENSE) |
| Noto Sans SC | HTML 交互原型中的字体子集 | [SIL Open Font License](docs/lx04-app-preview/assets/NotoSansSC-OFL.txt) |
| Go 依赖 | 模块及版本由 go.mod 和 go.sum 固定 | [模块清单](server/go.mod) |

课程 JSON 包含项目的基础学习示例和带作者署名的公版古诗。模板使用演示作业和奖项。课本 PDF、导入的媒体及家庭运行数据由部署者自行管理。项目适配小米 LX04，为独立社区项目。

## 唤醒模型的再分发

2026 年 11 月 30 日核对了 `sherpa-onnx-kws-zipformer-wenetspeech-3.3M-2024-01-01`。官方归档及发布者的 ModelScope README 均标注 Apache-2.0。归档没有独立的 `LICENSE` 或 `NOTICE`。[官方模型文档](https://k2-fsa.github.io/sherpa/onnx/kws/pretrained_models/index.html#sherpa-onnx-kws-zipformer-wenetspeech-3-3m-2024-01-01-chinese) · [发布者模型页](https://modelscope.cn/models/pkufool/sherpa-onnx-kws-zipformer-wenetspeech-3.3M-2024-01-01)

上游明确答复覆盖 GigaSpeech 和中英双语两款模型。对于本项目所用中文权重和 `tokens.txt` 是否能随 APK 再分发，讨论中未找到直接确认。训练集官网同时写明非商业下载用途和原音频权利归属。数据集的下载条款本身不足以判定训练后权重的许可。[上游讨论 #3802](https://github.com/k2-fsa/sherpa-onnx/issues/3802) · [WenetSpeech 数据集条款](https://wenet-e2e.github.io/WenetSpeech/#license)

公开 APK 采用默认的无模型构建。若日后明确确认上述权重和词表的适用许可，分发 Apache-2.0 组件时应附完整许可文本并按适用条款保留声明。[Apache-2.0 第 4 条](https://www.apache.org/licenses/LICENSE-2.0#redistribution)
