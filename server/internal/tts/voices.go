package tts

import (
	"regexp"
	"strings"
)

// VoiceOption describes an Edge TTS neural voice supported by StudyHub.
type VoiceOption struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Locale string `json:"locale"`
	Group  string `json:"group"`
	Gender string `json:"gender"`
}

var validVoiceIDPattern = regexp.MustCompile(`^[a-z]{2}-[A-Z]{2}(?:-[a-z]+)?-[A-Za-z0-9]+Neural$`)
var validRatePattern = regexp.MustCompile(`^[+-](?:[0-9]|[1-4][0-9]|50)%$`)

// IsValidVoiceID checks whether id is a syntactically valid Edge TTS Neural voice ShortName.
func IsValidVoiceID(id string) bool {
	return validVoiceIDPattern.MatchString(strings.TrimSpace(id))
}

// IsValidRate checks whether rate is a safe Edge TTS prosody rate between -50% and +50%.
func IsValidRate(rate string) bool {
	return validRatePattern.MatchString(strings.TrimSpace(rate))
}

// VoiceLocale derives the SSML xml:lang attribute (e.g. zh-CN, zh-TW, zh-HK, en-US, en-GB)
// from an Edge TTS ShortName.
func VoiceLocale(voice string) string {
	parts := strings.Split(strings.TrimSpace(voice), "-")
	if len(parts) >= 2 && len(parts[0]) == 2 && len(parts[1]) == 2 {
		return parts[0] + "-" + parts[1]
	}
	return "zh-CN"
}

var zhVoices = []VoiceOption{
	// 普通话（中国大陆）
	{ID: "zh-CN-XiaoxiaoNeural", Label: "晓晓（女 · 温暖自然，默认推荐）", Locale: "zh-CN", Group: "普通话", Gender: "Female"},
	{ID: "zh-CN-XiaoyiNeural", Label: "晓伊（女 · 活泼童趣，适合讲故事）", Locale: "zh-CN", Group: "普通话", Gender: "Female"},
	{ID: "zh-CN-YunxiNeural", Label: "云希（男 · 阳光清晰少年音）", Locale: "zh-CN", Group: "普通话", Gender: "Male"},
	{ID: "zh-CN-YunxiaNeural", Label: "云夏（男 · 可爱童声）", Locale: "zh-CN", Group: "普通话", Gender: "Male"},
	{ID: "zh-CN-YunjianNeural", Label: "云健（男 · 热情浑厚播音风）", Locale: "zh-CN", Group: "普通话", Gender: "Male"},
	{ID: "zh-CN-YunyangNeural", Label: "云扬（男 · 专业稳重新闻播报）", Locale: "zh-CN", Group: "普通话", Gender: "Male"},
	// 方言特色
	{ID: "zh-CN-liaoning-XiaobeiNeural", Label: "晓北（女 · 东北话幽默风趣）", Locale: "zh-CN-liaoning", Group: "方言特色", Gender: "Female"},
	{ID: "zh-CN-shaanxi-XiaoniNeural", Label: "晓妮（女 · 陕西话明快活泼）", Locale: "zh-CN-shaanxi", Group: "方言特色", Gender: "Female"},
	// 台湾国语
	{ID: "zh-TW-HsiaoChenNeural", Label: "晓臻（女 · 台湾国语温柔亲切）", Locale: "zh-TW", Group: "台湾国语", Gender: "Female"},
	{ID: "zh-TW-HsiaoYuNeural", Label: "晓雨（女 · 台湾国语自然清新）", Locale: "zh-TW", Group: "台湾国语", Gender: "Female"},
	{ID: "zh-TW-YunJheNeural", Label: "云哲（男 · 台湾国语阳光温和）", Locale: "zh-TW", Group: "台湾国语", Gender: "Male"},
	// 粤语
	{ID: "zh-HK-HiuMaanNeural", Label: "晓曼（女 · 粤语亲切自然）", Locale: "zh-HK", Group: "粤语", Gender: "Female"},
	{ID: "zh-HK-HiuGaaiNeural", Label: "晓佳（女 · 粤语清晰温和）", Locale: "zh-HK", Group: "粤语", Gender: "Female"},
	{ID: "zh-HK-WanLungNeural", Label: "云龙（男 · 粤语沉稳大方）", Locale: "zh-HK", Group: "粤语", Gender: "Male"},
}

var enVoices = []VoiceOption{
	// 美式英语
	{ID: "en-US-AriaNeural", Label: "Aria（女 · 美式清晰自信，默认）", Locale: "en-US", Group: "美式英语", Gender: "Female"},
	{ID: "en-US-AnaNeural", Label: "Ana（女 · 美式可爱童声）", Locale: "en-US", Group: "美式英语", Gender: "Female"},
	{ID: "en-US-JennyNeural", Label: "Jenny（女 · 美式亲切自然）", Locale: "en-US", Group: "美式英语", Gender: "Female"},
	{ID: "en-US-AvaNeural", Label: "Ava（女 · 美式温柔富有表现力）", Locale: "en-US", Group: "美式英语", Gender: "Female"},
	{ID: "en-US-EmmaNeural", Label: "Emma（女 · 美式明快清晰）", Locale: "en-US", Group: "美式英语", Gender: "Female"},
	{ID: "en-US-MichelleNeural", Label: "Michelle（女 · 美式温和悦耳）", Locale: "en-US", Group: "美式英语", Gender: "Female"},
	{ID: "en-US-GuyNeural", Label: "Guy（男 · 美式热情播音）", Locale: "en-US", Group: "美式英语", Gender: "Male"},
	{ID: "en-US-AndrewNeural", Label: "Andrew（男 · 美式温暖自信）", Locale: "en-US", Group: "美式英语", Gender: "Male"},
	{ID: "en-US-BrianNeural", Label: "Brian（男 · 美式随和真诚）", Locale: "en-US", Group: "美式英语", Gender: "Male"},
	{ID: "en-US-ChristopherNeural", Label: "Christopher（男 · 美式沉稳标准）", Locale: "en-US", Group: "美式英语", Gender: "Male"},
	{ID: "en-US-EricNeural", Label: "Eric（男 · 美式清晰理性）", Locale: "en-US", Group: "美式英语", Gender: "Male"},
	{ID: "en-US-RogerNeural", Label: "Roger（男 · 美式活泼生动）", Locale: "en-US", Group: "美式英语", Gender: "Male"},
	{ID: "en-US-SteffanNeural", Label: "Steffan（男 · 美式沉稳清晰）", Locale: "en-US", Group: "美式英语", Gender: "Male"},
	// 美式多语种（中英混读自然）
	{ID: "en-US-AvaMultilingualNeural", Label: "Ava 多语种（女 · 中英自然混读）", Locale: "en-US", Group: "美式多语种", Gender: "Female"},
	{ID: "en-US-EmmaMultilingualNeural", Label: "Emma 多语种（女 · 中英自然混读）", Locale: "en-US", Group: "美式多语种", Gender: "Female"},
	{ID: "en-US-AndrewMultilingualNeural", Label: "Andrew 多语种（男 · 中英自然混读）", Locale: "en-US", Group: "美式多语种", Gender: "Male"},
	{ID: "en-US-BrianMultilingualNeural", Label: "Brian 多语种（男 · 中英自然混读）", Locale: "en-US", Group: "美式多语种", Gender: "Male"},
	// 英式英语
	{ID: "en-GB-SoniaNeural", Label: "Sonia（女 · 英式标准女声）", Locale: "en-GB", Group: "英式英语", Gender: "Female"},
	{ID: "en-GB-MaisieNeural", Label: "Maisie（女 · 英式甜美童声）", Locale: "en-GB", Group: "英式英语", Gender: "Female"},
	{ID: "en-GB-LibbyNeural", Label: "Libby（女 · 英式亲切自然）", Locale: "en-GB", Group: "英式英语", Gender: "Female"},
	{ID: "en-GB-RyanNeural", Label: "Ryan（男 · 英式清晰男声）", Locale: "en-GB", Group: "英式英语", Gender: "Male"},
	{ID: "en-GB-ThomasNeural", Label: "Thomas（男 · 英式温和稳重）", Locale: "en-GB", Group: "英式英语", Gender: "Male"},
	// 澳式与加式英语
	{ID: "en-AU-NatashaNeural", Label: "Natasha（女 · 澳式亲切女声）", Locale: "en-AU", Group: "澳式与加式英语", Gender: "Female"},
	{ID: "en-AU-WilliamMultilingualNeural", Label: "William 多语种（男 · 澳式自然男声）", Locale: "en-AU", Group: "澳式与加式英语", Gender: "Male"},
	{ID: "en-CA-ClaraNeural", Label: "Clara（女 · 加式清新女声）", Locale: "en-CA", Group: "澳式与加式英语", Gender: "Female"},
	{ID: "en-CA-LiamNeural", Label: "Liam（男 · 加式阳光男声）", Locale: "en-CA", Group: "澳式与加式英语", Gender: "Male"},
}

// ZhVoices returns a copy of all curated Edge TTS Chinese voices.
func ZhVoices() []VoiceOption {
	out := make([]VoiceOption, len(zhVoices))
	copy(out, zhVoices)
	return out
}

// EnVoices returns a copy of all curated Edge TTS English voices.
func EnVoices() []VoiceOption {
	out := make([]VoiceOption, len(enVoices))
	copy(out, enVoices)
	return out
}
