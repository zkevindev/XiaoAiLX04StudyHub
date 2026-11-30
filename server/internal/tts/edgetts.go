package tts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"math/bits"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	trustedClientToken = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"
	edgeWSSBase        = "wss://speech.platform.bing.com/consumer/speech/synthesize/readaloud/edge/v1"
	chromiumFullVer    = "143.0.3650.75"
	chromiumMajorVer   = "143"
	secMSGECVersion    = "2-" + chromiumFullVer
)

var (
	skewMu    sync.RWMutex
	clockSkew float64
)

type Engine struct {
	cacheDir      string
	maxCacheBytes int64
	pruneMu       sync.Mutex
}

func NewEngine(cacheDir string) (*Engine, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	return &Engine{cacheDir: cacheDir, maxCacheBytes: defaultMaxCacheBytes}, nil
}

func (e *Engine) Synthesize(ctx context.Context, text, voice, rate string) (string, error) {
	return e.synthesize(ctx, text, voice, rate, nil, false)
}

// SynthesizeWAV returns a cached, complete PCM WAV for local speech playback.
func (e *Engine) SynthesizeWAV(ctx context.Context, text, voice, rate string) (string, error) {
	return e.synthesize(ctx, text, voice, rate, nil, true)
}

// Stream writes MP3 blocks as they arrive, using the same complete-file cache
// as Synthesize. A synthesis interrupted mid-stream never enters the cache.
func (e *Engine) Stream(ctx context.Context, text, voice, rate string, dst io.Writer) error {
	_, err := e.synthesize(ctx, text, voice, rate, dst, false)
	return err
}

func (e *Engine) synthesize(ctx context.Context, text, voice, rate string, dst io.Writer, wav bool) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("empty tts text")
	}
	if voice == "" {
		voice = "zh-CN-XiaoxiaoNeural"
	}
	if !IsValidVoiceID(voice) {
		return "", fmt.Errorf("invalid tts voice: %q", voice)
	}
	if rate == "" {
		rate = "+0%"
	}
	if !IsValidRate(rate) {
		return "", fmt.Errorf("invalid tts rate: %q", rate)
	}

	hash := sha256.Sum256([]byte(voice + "|" + rate + "|" + text))
	cacheKey := filepath.Join(e.cacheDir, hex.EncodeToString(hash[:16]))
	if wav {
		wavPath := cacheKey + ".wav"
		if st, err := os.Stat(wavPath); err == nil && st.Size() > 44 {
			return wavPath, nil
		}
		mp3Path, err := e.synthesizeMP3(ctx, text, voice, rate, cacheKey+".mp3", nil)
		if err != nil {
			return "", err
		}
		if err := cacheSpeechWAV(ctx, mp3Path, wavPath); err != nil {
			return "", err
		}
		e.pruneAfterWrite()
		return wavPath, nil
	}
	return e.synthesizeMP3(ctx, text, voice, rate, cacheKey+".mp3", dst)
}

func (e *Engine) synthesizeMP3(ctx context.Context, text, voice, rate, outPath string, dst io.Writer) (string, error) {
	if st, err := os.Stat(outPath); err == nil && st.Size() > 256 {
		if dst == nil {
			return outPath, nil
		}
		if file, err := os.Open(outPath); err == nil {
			defer file.Close()
			_, err := io.Copy(dst, file)
			return outPath, err
		}
	}

	started := false
	audio, err := edgeTTSAttempts(ctx, func() ([]byte, bool, error) {
		audio, retry, err := fetchEdgeTTSOnce(ctx, text, voice, rate, func(data []byte) error {
			if dst == nil {
				return nil
			}
			n, err := dst.Write(data)
			started = started || n > 0
			if err == nil && n != len(data) {
				return io.ErrShortWrite
			}
			return err
		})
		return audio, retry && !started, err
	})
	if err != nil {
		return "", err
	}
	if err := cacheAudio(outPath, audio); err != nil {
		if dst != nil {
			return "", nil // The complete audio has already reached the player.
		}
		return "", err
	}
	e.pruneAfterWrite()
	return outPath, nil
}

func cacheAudio(path string, audio []byte) error {
	// Each synthesis owns its temporary file, including concurrent requests for
	// the same text. Readers can only see a complete MP3 after the rename.
	tempPath := path + "." + uuid.NewString() + ".tmp"
	temp, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer os.Remove(tempPath)
	_, err = temp.Write(audio)
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tempPath, path)
}

func randomMUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

// Keep the existing two-attempt ceiling. Only the transport layer (or the
// existing clock-skew correction) may opt into the second attempt.
func edgeTTSAttempts(ctx context.Context, attempt func() ([]byte, bool, error)) ([]byte, error) {
	var lastErr error
	for tries := 0; tries < 2; tries++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		audio, retry, err := attempt()
		if canceled := ctx.Err(); canceled != nil {
			return nil, canceled
		}
		if err == nil {
			return audio, nil
		}
		lastErr = err
		if !retry {
			break
		}
	}
	return nil, lastErr
}

func retryableEdgeTransport(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return false
	}
	var closeError *websocket.CloseError
	if errors.As(err, &closeError) {
		switch closeError.Code {
		case websocket.CloseAbnormalClosure:
			return true
		default:
			return false
		}
	}
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET)
}

func edgeDialer(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error)) (websocket.Dialer, func()) {
	var stopOnCancel func() bool
	dialer := websocket.Dialer{
		HandshakeTimeout: 12 * time.Second,
		NetDialContext: func(handshakeCtx context.Context, network, address string) (net.Conn, error) {
			conn, err := dial(handshakeCtx, network, address)
			if err == nil {
				// The WebSocket dialer waits for the upgrade on the raw socket.
				// Use the request context so cancellation also works before HTTP 101.
				stopOnCancel = context.AfterFunc(ctx, func() { _ = conn.Close() })
			}
			return conn, err
		},
	}
	return dialer, func() {
		if stopOnCancel != nil {
			stopOnCancel()
		}
	}
}

func fetchEdgeTTSOnce(ctx context.Context, text, voice, rate string, onAudio func([]byte) error) ([]byte, bool, error) {
	connID := strings.ReplaceAll(uuid.NewString(), "-", "")
	url := fmt.Sprintf("%s?TrustedClientToken=%s&Sec-MS-GEC=%s&Sec-MS-GEC-Version=%s&ConnectionId=%s",
		edgeWSSBase, trustedClientToken, generateSecMSGECv2(), secMSGECVersion, connID)

	headers := http.Header{}
	headers.Set("Pragma", "no-cache")
	headers.Set("Cache-Control", "no-cache")
	headers.Set("Origin", "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold")
	headers.Set("Accept-Language", "en-US,en;q=0.9")
	headers.Set("User-Agent", fmt.Sprintf("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s.0.0.0 Safari/537.36 Edg/%s.0.0.0", chromiumMajorVer, chromiumMajorVer))
	headers.Set("Cookie", fmt.Sprintf("muid=%s;", randomMUID()))

	dialer, stopOnCancel := edgeDialer(ctx, (&net.Dialer{}).DialContext)
	defer stopOnCancel()
	conn, resp, err := dialer.DialContext(ctx, url, headers)
	if err != nil {
		if resp != nil {
			if resp.StatusCode == http.StatusForbidden {
				if dateHdr := resp.Header.Get("Date"); dateHdr != "" {
					if srvTime, perr := http.ParseTime(dateHdr); perr == nil {
						skewMu.Lock()
						clockSkew = float64(srvTime.Unix() - time.Now().UTC().Unix())
						skewMu.Unlock()
						return nil, true, fmt.Errorf("edge-tts dial HTTP 403 (adjusted skew): %w", err)
					}
				}
			}
			return nil, false, fmt.Errorf("edge-tts dial HTTP %d: %w", resp.StatusCode, err)
		}
		return nil, retryableEdgeTransport(ctx, err), fmt.Errorf("edge-tts dial: %w", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(25 * time.Second))

	ts := time.Now().UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000 (Coordinated Universal Time)")
	cfgMsg := fmt.Sprintf(
		"X-Timestamp:%s\r\nContent-Type:application/json; charset=utf-8\r\nPath:speech.config\r\n\r\n"+
			`{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"false","wordBoundaryEnabled":"false"},"outputFormat":"audio-24khz-48kbitrate-mono-mp3"}}}}`,
		ts,
	)
	if err := conn.WriteMessage(websocket.TextMessage, []byte(cfgMsg)); err != nil {
		return nil, retryableEdgeTransport(ctx, err), err
	}

	reqID := strings.ReplaceAll(uuid.NewString(), "-", "")
	escaped := html.EscapeString(text)
	ssmlLang := VoiceLocale(voice)
	ssml := fmt.Sprintf(
		"X-RequestId:%s\r\nContent-Type:application/ssml+xml\r\nX-Timestamp:%sZ\r\nPath:ssml\r\n\r\n"+
			"<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='%s'>"+
			"<voice name='%s'><prosody pitch='+0Hz' rate='%s' volume='+0%%'>%s</prosody></voice></speak>",
		reqID, ts, ssmlLang, voice, rate, escaped,
	)
	if err := conn.WriteMessage(websocket.TextMessage, []byte(ssml)); err != nil {
		return nil, retryableEdgeTransport(ctx, err), err
	}

	var buf bytes.Buffer
	marker := []byte("Path:audio\r\n")
	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return nil, retryableEdgeTransport(ctx, err), fmt.Errorf("edge-tts read: %w", err)
		}
		if msgType == websocket.TextMessage {
			if strings.Contains(string(data), "Path:turn.end") {
				break
			}
			continue
		}
		if msgType == websocket.BinaryMessage && len(data) > 2 {
			headerLen := int(data[0])<<8 | int(data[1])
			if 2+headerLen < len(data) {
				header := data[2 : 2+headerLen]
				if bytes.Contains(header, marker) {
					block := data[2+headerLen:]
					if err := onAudio(block); err != nil {
						return nil, false, err
					}
					buf.Write(block)
				}
			}
		}
	}
	if buf.Len() == 0 {
		return nil, false, fmt.Errorf("edge-tts returned empty audio")
	}
	return buf.Bytes(), false, nil
}

// --- Edge-TTS v2 Sec-MS-GEC token (matching rany2/edge-tts drm.py) ---

var (
	sha256Initial = [8]uint32{
		0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A,
		0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19,
	}
	sha256State = [8]uint32{
		0xFD9FBEA2, 0x91243CE7, 0xBE499094, 0xCD2E1E0A,
		0x6C006F49, 0x04BD35AB, 0xFEB0A7E4, 0x03EFFBD2,
	}
	sha256Schedule = [14]uint32{
		0xEB24BF9E, 0x1558691F, 0xA0C09EE2, 0x0CFA32BA,
		0xA622EE8C, 0xD1DD9491, 0xC0DD25A0, 0xF9E70AB6,
		0xF0C31573, 0x7058CE4E, 0x7188E606, 0x00E5AB33,
		0xD258B060, 0x72766564,
	}
	sha256RoundConstants = [64]uint32{
		0x428A2F98, 0x71374491, 0xB5C0FBCF, 0xE9B5DBA5,
		0x3956C25B, 0x59F111F1, 0x923F82A4, 0xAB1C5ED5,
		0xD807AA98, 0x12835B01, 0x243185BE, 0x550C7DC3,
		0x72BE5D74, 0x80DEB1FE, 0x9BDC06A7, 0xC19BF174,
		0xE49B69C1, 0xEFBE4786, 0x0FC19DC6, 0x240CA1CC,
		0x2DE92C6F, 0x4A7484AA, 0x5CB0A9DC, 0x76F988DA,
		0x983E5152, 0xA831C66D, 0xB00327C8, 0xBF597FC7,
		0xC6E00BF3, 0xD5A79147, 0x06CA6351, 0x14292967,
		0x27B70A85, 0x2E1B2138, 0x4D2C6DFC, 0x53380D13,
		0x650A7354, 0x766A0ABB, 0x81C2C92E, 0x92722C85,
		0xA2BFE8A1, 0xA81A664B, 0xC24B8B70, 0xC76C51A3,
		0xD192E819, 0xD6990624, 0xF40E3585, 0x106AA070,
		0x19A4C116, 0x1E376C08, 0x2748774C, 0x34B0BCB5,
		0x391C0CB3, 0x4ED8AA4A, 0x5B9CCA4F, 0x682E6FF3,
		0x748F82EE, 0x78A5636F, 0x84C87814, 0x8CC70208,
		0x90BEFFFA, 0xA4506CEB, 0xBEF9A3F7, 0xC67178F2,
	}
	cs64Coefficients = [14][2]uint32{
		{0xE82E91B1, 0xB32700D0},
		{0x44DE24C6, 0x88DFF51D},
		{0x3BEB65BC, 0x29514038},
		{0xC89C5933, 0xB328CBDF},
		{0x8D1EC211, 0xD405B4D5},
		{0x314EF5D5, 0x26E55F3C},
		{0xE92491B1, 0x607801C6},
		{0xF0A5B9D5, 0x82B2C1FB},
		{0x06064CF3, 0xFA51A3DA},
		{0xDA79FA60, 0x207CC464},
		{0xBED20560, 0x3C3C74F3},
		{0x89F9C9F8, 0xD2D14B61},
		{0x35FA38C6, 0xBB04A2C1},
		{0xCB49E3C6, 0xC5626167},
	}
)

const (
	sha256Adjustment       uint32 = 0xC9DC06A7
	sha256Sigma0Adjustment uint32 = 0x059C0B80
	sha256Sigma1Adjustment uint32 = 0x000B92C0
	cs64Factor             uint32 = 0x82893933
	cs64Adjustment0        uint32 = 0xF2F90B1A
	cs64Adjustment1        uint32 = 0x0B1A0000
)

func rol16(v uint32) uint32  { return bits.RotateLeft32(v, 16) }
func sigma0(v uint32) uint32 { return bits.RotateLeft32(v, -7) ^ bits.RotateLeft32(v, -18) ^ (v >> 3) }
func sigma1(v uint32) uint32 {
	return bits.RotateLeft32(v, -17) ^ bits.RotateLeft32(v, -19) ^ (v >> 10)
}

func sha256Rounds(st [8]uint32, w *[64]uint32, firstRound int) [8]uint32 {
	a, b, c, d, e, f, g, h := st[0], st[1], st[2], st[3], st[4], st[5], st[6], st[7]
	for i := firstRound; i < 64; i++ {
		k := sha256RoundConstants[i]
		if firstRound == 14 && i == 14 {
			k = sha256Adjustment
		}
		s1 := bits.RotateLeft32(e, -6) ^ bits.RotateLeft32(e, -11) ^ bits.RotateLeft32(e, -25)
		ch := (e & f) ^ ((^e) & g)
		t1 := h + s1 + ch + k + w[i]
		s0 := bits.RotateLeft32(a, -2) ^ bits.RotateLeft32(a, -13) ^ bits.RotateLeft32(a, -22)
		maj := (a & b) ^ (a & c) ^ (b & c)
		t2 := s0 + maj
		h, g, f, e, d, c, b, a = g, f, e, d+t1, c, b, a, t1+t2
	}
	return [8]uint32{a, b, c, d, e, f, g, h}
}

func expandSchedule(w *[64]uint32, first int) {
	for i := first; i < 64; i++ {
		w[i] = sigma1(w[i-2]) + w[i-7] + sigma0(w[i-15]) + w[i-16]
	}
}

func v2SHA256Init(data []byte) [8]uint32 {
	var w [64]uint32
	w[14] = uint32(data[0])<<16 | uint32(data[1])<<8 | uint32(data[2])
	w[15] = binary.BigEndian.Uint32(data[3:7])
	for i := 16; i < 30; i++ {
		v := sha256Schedule[i-16]
		if i-2 >= 14 {
			s := sigma1(w[i-2])
			if i == 16 {
				s ^= sha256Sigma1Adjustment
			}
			v += s
		}
		if i-7 >= 14 {
			v += w[i-7]
		}
		if i-15 >= 14 {
			s := sigma0(w[i-15])
			if i == 29 {
				s ^= sha256Sigma0Adjustment
			}
			v += s
		}
		w[i] = v
	}
	w[30] = sigma1(w[28]) + w[23] + sigma0(w[15]) + w[14] + sha256Adjustment - sha256RoundConstants[14]
	expandSchedule(&w, 31)
	working := sha256Rounds(sha256State, &w, 14)
	var out [8]uint32
	for i := 0; i < 8; i++ {
		out[i] = sha256Initial[i] + working[i]
	}
	return out
}

func v2SHA256Digest(data []byte) [32]byte {
	totalLen := 57 + len(data)
	padZeros := (55 - totalLen) % 64
	if padZeros < 0 {
		padZeros += 64
	}
	padded := make([]byte, 0, len(data)-7+1+padZeros+8)
	padded = append(padded, data[7:]...)
	padded = append(padded, 0x80)
	padded = append(padded, make([]byte, padZeros)...)
	var lenBuf [8]byte
	binary.BigEndian.PutUint64(lenBuf[:], uint64(totalLen)*8)
	padded = append(padded, lenBuf[:]...)

	st := v2SHA256Init(data[:7])
	for off := 0; off < len(padded); off += 64 {
		var w [64]uint32
		for i := 0; i < 16; i++ {
			w[i] = binary.BigEndian.Uint32(padded[off+i*4 : off+i*4+4])
		}
		expandSchedule(&w, 16)
		working := sha256Rounds(st, &w, 0)
		for i := 0; i < 8; i++ {
			st[i] += working[i]
		}
	}
	var out [32]byte
	for i := 0; i < 8; i++ {
		binary.BigEndian.PutUint32(out[i*4:i*4+4], st[i])
	}
	return out
}

func v2CS64Digest(data []byte, digest [32]byte) [8]byte {
	keyA := binary.LittleEndian.Uint32(digest[0:4]) | 1
	keyB := binary.LittleEndian.Uint32(digest[4:8]) | 1
	factors := [2]uint32{keyA * cs64Factor, keyB * cs64Factor}

	terms := make([]uint32, 0, 32)
	offsets := make([]uint32, 0, 32)
	for i, c := range cs64Coefficients {
		terms = append(terms, c[0]*factors[i%2])
		offsets = append(offsets, c[1])
	}

	buf := make([]byte, 1+len(data))
	buf[0] = 0
	copy(buf[1:], data)
	for len(buf)%4 != 0 {
		buf = append(buf, 0)
	}
	wordCount := len(buf) / 4
	if wordCount%2 == 1 {
		buf = append(buf, 0, 0, 0, 0)
		wordCount++
	}
	for i := 0; i < wordCount; i++ {
		w := binary.LittleEndian.Uint32(buf[i*4 : i*4+4])
		var term, offset uint32
		if i%2 == 0 {
			term = w * keyA
			offset = rol16(w) * 0xEF0569FB
		} else {
			term = w * keyB
			offset = rol16(w) * 0xC31713DB
		}
		if i == 0 {
			term += cs64Adjustment0 * factors[0]
			offset += cs64Adjustment1
		}
		terms = append(terms, term)
		offsets = append(offsets, offset)
	}

	var swapAcc, swapLast, state, acc uint32
	for i := 0; i < len(terms); i += 2 {
		x, y := terms[i], terms[i+1]
		t := rol16(offsets[i] + x)
		q := t * 0x76F50F34
		swapAcc += rol16(q)*0xC3EFEA97 + q
		t = rol16(offsets[i+1] + y)
		q = t * 0x1881CE3C
		swapLast = rol16(q)*0x35BD1EC9 + q
		swapAcc += swapLast

		state = state*keyA + x
		state = rol16(state) * 0xCF98B111
		state = rol16(state) * 0x87085B9F
		state = rol16(state) * 0x12CEB96D
		state = rol16(state) * 0x257E1D83
		acc += state
		t = state*keyB + y
		t = rol16(t) * 0xA27416F5
		t = rol16(t) * 0xD38396FF
		state = rol16(rol16(t)*0x7C932B89) * 0xBFA49F69
		acc += state
	}

	var out [8]byte
	binary.LittleEndian.PutUint32(out[0:4], swapLast^state)
	binary.LittleEndian.PutUint32(out[4:8], swapAcc^acc)
	return out
}

func generateSecMSGECv2() string {
	const winEpoch = 11644473600
	skewMu.RLock()
	skew := clockSkew
	skewMu.RUnlock()

	ticks := int64(float64(time.Now().UTC().Unix()) + skew)
	ticks += winEpoch
	ticks -= ticks % 300
	ticks *= 10_000_000

	strToHash := []byte(fmt.Sprintf("%d%s", ticks, trustedClientToken))
	digest := v2SHA256Digest(strToHash)
	cs64 := v2CS64Digest(strToHash, digest)
	return strings.ToUpper(hex.EncodeToString(cs64[:])) + "-" + strings.ToUpper(hex.EncodeToString(digest[:]))
}
