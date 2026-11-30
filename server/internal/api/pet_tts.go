package api

// petTTSVoice only permits the three voices paired with the built-in companions.
// Keep this separate from the configurable teacher/English voices.
func petTTSVoice(kind string) (string, bool) {
	switch kind {
	case "cat":
		return "zh-CN-XiaoxiaoNeural", true
	case "dog":
		return "zh-CN-YunxiNeural", true
	case "bunny":
		return "zh-CN-XiaoyiNeural", true
	default:
		return "", false
	}
}
