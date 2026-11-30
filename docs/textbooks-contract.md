# 教材功能接口契约

本文对应当前教材实现，供后端、家长控制台和 Android 修改时共同遵守。具体路由注册见 `server/internal/api/textbooks.go`，存储约束见 `server/internal/store/textbooks.go`。

## 1. 范围与原则

- 支持 `school_grade=1..9`、`subject=chinese|english`、`semester=first|second`。
- 不自动下载教材。家长主动上传或从已配置的 WebDAV 存储导入 PDF，核对版本后再发布课文。
- 单册最大 50 MiB、200 页；加密、无效或超限 PDF 会被拒绝。
- 课文草稿可编辑，只有明确发布后才提供给孩子。修改已发布课文会回到草稿状态，需要重新发布。
- 物理文件路径不通过 API 暴露。`source_url` 只是来源元数据，后端不会据此下载文件。

## 2. 数据模型

### 2.1 教材 Book

```text
{
  id: int64,
  title: string,
  school_grade: 1..9,
  semester: first|second,
  subject: chinese|english,
  publisher: string,
  edition: string,
  isbn: string,
  source_url: string,
  sha256: string,
  size_bytes: int64,
  page_count: int,
  confirmed: bool,
  pdf_url: "/api/v1/textbooks/{id}/pdf",
  lesson_count: int,
  created_at: string,
  updated_at: string
}
```

`sha256` 是实际上传文件的哈希。`lesson_count` 只统计已发布且关联词表仍有效的课文。归档教材不在正常书架中返回。

### 2.2 课文 Lesson

```text
{
  id: int64,
  textbook_id: int64,
  title: string,
  unit: string,
  page_start: int,
  page_end: int,
  printed_page_label: string,
  body_text: string,
  characters: [Word],
  words: [Word],
  status: draft|published,
  revision: int64,
  word_list_id: int64,
  source_method: manual|pdf_text|ocr|ai,
  updated_at: string
}
```

`Word` 结构为 `{word:string,pinyin:string,note:string}`。英语复用 `pinyin` 保存音标、`note` 保存释义或说明。

约束：

- `page_start/end` 是从 1 开始的 PDF 页码，必须位于教材页数内；印刷页标记是独立自由文本。
- 正文最多 10000 字，`characters` 和 `words` 每组最多 100 项，同组不能重复。
- 语文 `characters` 每项必须是一个汉字，`words` 每项为 1—16 个汉字。
- 英语词条每组允许 1—60 个字符；英文大小写不同的重复项按同一词条处理。
- 草稿允许空数组；发布前至少有一个生字、词语或英语词条。
- 发布后 `word_list_id` 绑定同学科、同年级、同学期且启用的生成词表，不修改家长原有词表。
- 更新课文使用 `revision` 做乐观并发控制。PUT 的 `expected_revision` 可选，发布时必填；版本过期返回 409。

### 2.3 阅读位置 Progress

```text
{
  textbook_id: int64,
  page: int,
  lesson_id: int64,
  updated_at_ms: int64,
  updated_at: string
}
```

- `page` 必须在教材页数范围内；`lesson_id` 为 0 或本教材已发布课文。
- PUT 使用孩子实际阅读时的 `updated_at_ms`，重试不能改成重试时间；为 0 时由服务器补当前时间。
- 时间超前服务器 5 分钟以上会被拒绝。
- 旧时间或相同时间不能覆盖较新的位置，响应为 `{applied:bool,progress:Progress}`。
- **当前阅读位置以 `textbook_id` 为键，同一 StudyHub 实例共享，不按孩子档案分表。** 多孩子或共用设备使用时应注意这一边界；本机缓存还会按连接和学习凭据隔离。

## 3. 家长接口（管理员 Cookie）

| 方法与路径 | 行为 |
| --- | --- |
| `GET /api/v1/admin/textbooks` | 返回 `{items:[Book],capabilities:{pdf_import,text_extraction,ocr}}` |
| `POST /api/v1/admin/textbooks/import` | multipart 导入 PDF，返回 201 Book，`confirmed=false` |
| `GET /api/v1/admin/textbooks/{id}` | 返回 `{book,lessons,progress}`，包含草稿 |
| `PATCH /api/v1/admin/textbooks/{id}` | 修改 `title,publisher,edition,isbn,source_url,confirmed` |
| `DELETE /api/v1/admin/textbooks/{id}` | 归档教材并停用生成词表，保留物理 PDF 和关联历史 |
| `POST /api/v1/admin/textbooks/{id}/extract` | 提取连续 1—5 页，返回未保存草稿 |
| `POST /api/v1/admin/textbooks/{id}/lessons` | 创建课文草稿，返回 201 Lesson |
| `PUT /api/v1/admin/textbooks/{id}/lessons/{lessonId}` | 更新为草稿，可带 `expected_revision` |
| `POST /api/v1/admin/textbooks/{id}/lessons/{lessonId}/publish` | 明确确认并发布当前修订 |

导入表单字段为 `file,title,school_grade,semester,subject,publisher,edition,isbn,source_url`。`school_grade` 缺省为 1，`subject` 缺省为 `chinese`，`semester` 必须为 `first` 或 `second`。不能原地替换 PDF；新版教材应重新导入。

提取接口请求为 `{page_start,page_end,title?,unit?}`，响应为：

```text
{
  text: string,
  method: pdf_text|ocr|manual_required,
  warning: string,
  draft: Lesson
}
```

提取和 OCR 在后端本地运行。配置 AI 后，可仅用所选原文整理候选字词；AI 失败时保留本地原文和候选，不伪造成功结果。`manual_required` 表示需要手工整理，对应草稿仍按 `manual` 处理。所有结果都需要家长复核。

发布请求为 `{confirmed:true,expected_revision:int}`，要求教材已确认。发布事务只创建或更新该课文生成的词表及绑定；重复发布当前已发布修订时保持幂等。

## 4. 设备与家长共享接口

设备使用 `X-Device-Token`，家长使用管理员 Cookie：

| 方法与路径 | 行为 |
| --- | --- |
| `GET /api/v1/textbooks?school_grade=1&semester=first|second|all` | 返回已确认、未归档教材；按学习档案筛选 |
| `GET /api/v1/textbooks/{id}` | 返回教材、已发布课文和阅读位置 |
| `GET /api/v1/textbooks/{id}/pdf` | 返回 PDF，支持 Range、ETag 和 inline Content-Disposition |
| `GET /api/v1/textbooks/{id}/progress` | 返回阅读位置 |
| `PUT /api/v1/textbooks/{id}/progress` | 按时间单调更新阅读位置 |

设备不能读取未确认或已归档教材。管理员可通过详情和 PDF 接口预览未确认教材。PDF 响应使用私有缓存策略，文件名由服务端生成，不接受路径穿越。

## 5. 作业集成

家长在教材页面明确点击下发后，控制台仍调用现有 `POST /api/v1/todos`，不绕过任务权限和校验：

- 语文：`subject=chinese`、`action_type=chinese_dictation`
- 英语：`subject=english`、`action_type=english_words`

`action_payload` 是 JSON 字符串，包含：

```text
{
  list_id: word_list_id,
  school_grade: book.school_grade,
  semester: book.semester,
  textbook_id: book.id,
  lesson_id: lesson.id
}
```

Android 使用固定教材学习范围的 `ApiClient.forLearningProfile`，不修改全局年级设置。教材课文练习和作业打卡保持原有离线、重试和星星规则；仅浏览教材不自动认定掌握或奖励星星。

## 6. PDF 与 Android 实现约束

### 后端

`server/internal/textbookpdf` 固定：

- `MaxBytes = 50 << 20`
- `MaxPages = 200`
- `MaxExtractPages = 5`

外部工具为 Poppler `pdfinfo/pdftotext/pdftoppm` 和 Tesseract `chi_sim`。缺少工具时通过 capabilities 和错误响应明确提示，家长仍可手工整理。

### Android

- PDF 以 SHA 命名保存在应用私有缓存，路径不包含令牌；下载后校验 SHA 和 50 MiB 上限。
- 阅读器按页渲染，离开页面时关闭并回收资源。
- 阅读位置先写本机，再尝试同步；重试保留原始 `updated_at_ms`，旧响应不能覆盖新位置。
- 所有异步回调检查连接、学习档案和页面代次，避免旧教材或旧页面结果污染当前界面。
- 从阅读器返回书架保留教材选择；教材版本变化或失效时清理对应缓存并提示家长。
