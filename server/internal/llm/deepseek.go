package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"net/http"
	"strings"
	"time"
)

type Options struct {
	APIKey           string
	BaseURL          string
	Model            string
	ProfileID        int64
	Provider         string
	Purpose          string
	OnUsage          func(Usage)
	OnText           func(string) error // Optional accumulated answer for callers that display partial text.
	StreamCompatible bool               // Also request SSE from compatible providers when OnText is set.
}

type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func BuildSystemPrompt(gradeLevel, subject string) string {
	gradeGuide := map[string]string{
		"preschool":    "对象是学龄前儿童（3-6岁）。请用极其简单温暖、生动有趣的短句回答，不超过50字，避免专业术语。",
		"primary_low":  "对象是小学低年级学生（1-3年级）。语气耐心鼓励，用生活例子解释，回答控制在80字以内，适合语音朗读，不用Markdown符号。",
		"primary_high": "对象是小学高年级学生（4-6年级）。清晰有条理地讲解，适当引导思考，回答控制在140字以内，适合语音朗读，不用Markdown符号。",
		"junior":       "对象是初中生。回答逻辑清晰、直击考点与解题思路，控制在200字以内，适合语音朗读，不用Markdown符号。",
	}[gradeLevel]
	if gradeGuide == "" {
		gradeGuide = "对象是中小学生。语气友善清晰，控制在120字以内，适合语音朗读，不要输出星号或Markdown格式。"
	}

	subjectGuide := ""
	switch subject {
	case "math":
		subjectGuide = "学科是数学：采用苏格拉底启发式教学，先提示第一步思路或拆分方法，鼓励孩子自己算，不要直接丢出冷冰冰的最终答案。"
	case "english":
		subjectGuide = "学科是英语：注重发音、词义和简单例句，多鼓励开口说英语。"
	case "chinese":
		subjectGuide = "学科是语文：讲解字词含义、偏旁记忆法或古诗画面感，通俗易懂。"
	}

	return fmt.Sprintf(
		"你是「小智老师」，一台专门陪伴孩子学习的桌面语音助手。%s %s 严格遵守儿童内容安全原则，只输出适合朗读的纯文本，不要使用任何表情符号、星号或Markdown列表。",
		gradeGuide, subjectGuide,
	)
}

type ChatTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (c *Client) Ask(ctx context.Context, opts Options, gradeLevel, subject, userText string) (string, error) {
	return c.AskWithHistory(ctx, opts, gradeLevel, subject, nil, userText)
}

func (c *Client) AskWithHistory(ctx context.Context, opts Options, gradeLevel, subject string, history []ChatTurn, userText string) (string, error) {
	return c.AskWithHistoryForProfile(ctx, opts, curriculum.ResolveProfile(gradeLevel, "", "", ""), subject, history, userText)
}
func BuildSystemPromptForProfile(p curriculum.Profile, subject string) string {
	return BuildSystemPrompt(p.LegacyLevel(), subject) + " 当前实际学习阶段：" + p.Description() + "。只按当前年级与学期解释；基础练习不等同于完整教材，不宣称覆盖全部课程。"
}
func (c *Client) AskForProfile(ctx context.Context, opts Options, p curriculum.Profile, subject, userText string) (string, error) {
	return c.AskWithHistoryForProfile(ctx, opts, p, subject, nil, userText)
}
func (c *Client) AskWithHistoryForProfile(ctx context.Context, opts Options, p curriculum.Profile, subject string, history []ChatTurn, userText string, facts ...string) (string, error) {
	prompt := BuildSystemPromptForProfile(p, subject)
	for _, fact := range facts {
		if fact != "" {
			prompt += "\n\n以下是本次查到的学习数据，请依据数据回答，不要猜测。\n" + fact
		}
	}
	msgs := make([]chatMessage, 0, len(history)+2)
	msgs = append(msgs, chatMessage{Role: "system", Content: prompt})
	for _, h := range history {
		if h.Role == "user" || h.Role == "assistant" {
			msgs = append(msgs, chatMessage{Role: h.Role, Content: h.Content})
		}
	}
	msgs = append(msgs, chatMessage{Role: "user", Content: userText})
	return c.callChat(ctx, withDefaultPurpose(opts, "chat"), msgs, 0.6, 400)
}

func (c *Client) Playground(ctx context.Context, opts Options, history []ChatTurn, userText string) (string, error) {
	msgs := make([]chatMessage, 0, len(history)+2)
	msgs = append(msgs, chatMessage{Role: "system", Content: "你是家长用来试用所选模型的助手。直接回答问题。这次对话只出现在家长后台，不会发给孩子，也不要自称小智老师。"})
	for _, turn := range history {
		if turn.Role == "user" || turn.Role == "assistant" {
			msgs = append(msgs, chatMessage{Role: turn.Role, Content: turn.Content})
		}
	}
	msgs = append(msgs, chatMessage{Role: "user", Content: userText})
	return c.callChat(ctx, withDefaultPurpose(opts, "admin_chat"), msgs, 0.6, 800)
}

// WeatherReply gives the selected model the facts retrieved for this turn only.
func (c *Client) WeatherReply(ctx context.Context, opts Options, question, data string) (string, error) {
	opts.Purpose = "weather_summary"
	messages := []chatMessage{
		{Role: "system", Content: "你负责回答用户的天气问题。只能根据下列 Open-Meteo 数据或查询状态回答。使用简洁自然的中文纯文本，保留地点、日期、天气和温度，涉及多天时每一天单独成行。过去日期的数据是归档预报，请称为归档预报，勿称为实况或观测数据。不改变或编造数据。缺少城市时询问城市，地点未找到时请用户填写完整城市名。\n\n" + data},
		{Role: "user", Content: question},
	}
	return c.callChat(ctx, opts, messages, 0.2, 800)
}

type ParsedHomework struct {
	Todos []struct {
		Title        string `json:"title"`
		Subject      string `json:"subject"`
		ActionType   string `json:"action_type"`
		EstimatedMin int    `json:"estimated_min"`
	} `json:"todos"`
	ChineseWords []struct {
		Word   string `json:"word"`
		Pinyin string `json:"pinyin"`
		Note   string `json:"note"`
	} `json:"chinese_words"`
	EnglishWords []struct {
		Word     string `json:"word"`
		Phonetic string `json:"phonetic"`
		Meaning  string `json:"meaning"`
		Example  string `json:"example"`
	} `json:"english_words"`
}

func (c *Client) ParseHomework(ctx context.Context, opts Options, gradeLabel, rawText string) (ParsedHomework, error) {
	var out ParsedHomework
	sys := fmt.Sprintf(`你是一位协助家长整理%s微信群作业的智能助手。请把家长粘贴的原始作业文字解析成严格合法的 JSON（不要输出任何 Markdown 代码块或多余文字），结构如下：
{
  "todos": [
    {"title":"简短清晰的任务标题","subject":"chinese|english|math|focus|general","action_type":"chinese_dictation|english_words|math_quiz|focus_timer|plain","estimated_min":15}
  ],
  "chinese_words": [
    {"word":"词语","pinyin":"带声调拼音，字间空格如 chūn nuǎn huā kāi","note":"不超过18字的儿童易懂释义"}
  ],
  "english_words": [
    {"word":"apple","phonetic":"/ˈæpl/","meaning":"n. 苹果","example":"I like eating a red apple."}
  ]
}
规则：
1. 如果作业里提到具体语文生字/听写词语，务必全部提取进 chinese_words，并生成对应的 chinese_dictation 任务；
2. 如果提到具体英语单词，务必全部提取进 english_words，并生成对应的 english_words 任务；
3. 如果提到口算/计算题，生成 math_quiz 任务；如果提到阅读/专注若干分钟，生成 focus_timer 任务；其他生成 plain 任务；
4. 没有涉及的数组留空 []。`, gradeLabel)

	raw, err := c.callChat(ctx, withDefaultPurpose(opts, "homework_parse"), []chatMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: rawText},
	}, 0.2, 1400)
	if err != nil {
		return out, err
	}
	clean := strings.TrimSpace(raw)
	if i := strings.Index(clean, "{"); i >= 0 {
		clean = clean[i:]
	}
	if j := strings.LastIndex(clean, "}"); j >= 0 {
		clean = clean[:j+1]
	}
	if err := json.Unmarshal([]byte(clean), &out); err != nil {
		return out, fmt.Errorf("AI 解析结果不是有效 JSON: %w", err)
	}
	return out, nil
}

// ParseHomeworkFromImage sends a photo of teacher homework / textbook word table to a multimodal LLM.
func (c *Client) ParseHomeworkFromImage(ctx context.Context, opts Options, gradeLabel, mimeType string, imageBytes []byte, extraNote string) (ParsedHomework, error) {
	var out ParsedHomework
	if mimeType == "" {
		mimeType = "image/jpeg"
	}
	sys := fmt.Sprintf(`你是一位小学家长作业整理助手，孩子当前为%s。
请仔细识别图片中的黑板作业、作业本、微信截图或课本生字/单词表，整理为严格合法的 JSON（不要输出任何 Markdown 代码块或多余文字）：
{
  "todos": [
    {"title":"简明任务名","subject":"chinese|english|math|focus|general","action_type":"chinese_dictation|english_words|math_quiz|focus_timer|plain","estimated_min":15}
  ],
  "chinese_words": [
    {"word":"春暖花开","pinyin":"chūn nuǎn huā kāi","note":"形容春天温暖"}
  ],
  "english_words": [
    {"word":"apple","phonetic":"/ˈæpl/","meaning":"n. 苹果","example":"I like eating a red apple."}
  ]
}
规则：
1. 若图片含语文生字/听写词语，务必全部提取进 chinese_words 并附准确带声调拼音，同时生成对应的 chinese_dictation 任务；
2. 若图片含英语单词，务必全部提取进 english_words，同时生成对应的 english_words 任务；
3. 若图片含口算/计算题，生成 math_quiz 任务；含阅读/专注时长生成 focus_timer；其他生成 plain；
4. 没有涉及的数组留空 []。`, gradeLabel)

	userText := "请识别图片中的作业或词表内容，按要求的 JSON 格式整理输出。"
	if strings.TrimSpace(extraNote) != "" {
		userText += "\n家长补充说明：" + strings.TrimSpace(extraNote)
	}
	dataURI := "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(imageBytes)
	msgs := []map[string]any{
		{"role": "system", "content": sys},
		{
			"role": "user",
			"content": []map[string]any{
				{"type": "text", "text": userText},
				{"type": "image_url", "image_url": map[string]string{"url": dataURI}},
			},
		},
	}
	raw, err := c.callChatRaw(ctx, withDefaultPurpose(opts, "homework_photo_parse"), msgs, 0.2, 1600)
	if err != nil {
		return out, err
	}
	clean := strings.TrimSpace(raw)
	if i := strings.Index(clean, "{"); i >= 0 {
		clean = clean[i:]
	}
	if j := strings.LastIndex(clean, "}"); j >= 0 {
		clean = clean[:j+1]
	}
	if err := json.Unmarshal([]byte(clean), &out); err != nil {
		return out, fmt.Errorf("AI 识图结果不是有效 JSON（请确认当前模型支持图片识别，如 Qwen-VL / GPT-4o / Kimi / 豆包视觉模型）: %w", err)
	}
	return out, nil
}

type GeneratedStory struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Moral   string `json:"moral"`
}

func (c *Client) GenerateStory(ctx context.Context, opts Options, gradeLevel, topic, category string) (GeneratedStory, error) {
	return c.GenerateStoryForProfile(ctx, opts, curriculum.ResolveProfile(gradeLevel, "", "", ""), topic, category)
}
func (c *Client) GenerateStoryForProfile(ctx context.Context, opts Options, p curriculum.Profile, topic, category string) (GeneratedStory, error) {
	var out GeneratedStory
	ageDesc := p.Description() + "的孩子；这是共享兴趣故事，不是教材课文"
	styleHint := "温暖生动、画面感强、结尾舒缓适合睡前听"
	if category == "science" {
		styleHint = "趣味科普童话，把自然或科学知识藏进好玩的情节里"
	} else if category == "idiom" {
		styleHint = "生动有趣的成语/历史启蒙故事"
	}

	sys := fmt.Sprintf(`你是一位深受孩子喜爱的儿童故事大王。请为%s创作一个原创中文故事，风格：%s。
严格输出合法 JSON（不要 Markdown 代码块、不要表情符号、不要星号）：
{
  "title": "简短好听的故事标题（不超过12字）",
  "content": "故事正文，共4到5个自然段，用 \\n 分段，总字数260到340字，适合温柔语音朗读",
  "moral": "一句温暖正向的小收获或小知识（不超过22字）"
}`, ageDesc, styleHint)

	raw, err := c.callChat(ctx, withDefaultPurpose(opts, "story_generate"), []chatMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: "请讲一个关于这个主题的故事：" + topic},
	}, 0.8, 900)
	if err != nil {
		return out, err
	}
	clean := strings.TrimSpace(raw)
	if i := strings.Index(clean, "{"); i >= 0 {
		clean = clean[i:]
	}
	if j := strings.LastIndex(clean, "}"); j >= 0 {
		clean = clean[:j+1]
	}
	if err := json.Unmarshal([]byte(clean), &out); err != nil {
		return out, fmt.Errorf("AI 故事生成格式异常: %w", err)
	}
	if strings.TrimSpace(out.Title) == "" {
		out.Title = "奇妙小故事"
	}
	return out, nil
}
