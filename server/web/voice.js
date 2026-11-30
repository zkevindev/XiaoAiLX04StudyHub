(() => {
  const root = '/api/v1/admin/voice';
  const select = $('voiceProvider');
  const model = $('voiceModel');
  const name = $('voiceName');
  const apiKey = $('voiceApiKey');
  const transcript = $('voiceTranscript');
  const signal = $('voiceSignal');
  const phaseNames = {
    '待机': 'idle', '连接中': 'connecting', '收听中': 'listening', '处理中': 'thinking',
    '回答中': 'speaking', '打断中': 'thinking', '已静音': 'muted', '已结束': 'ended', '已断开': 'error',
  };
  const drafts = new Map();
  const confirmedCaptions = new Map();
  let settings, session;
  let active = false, busy = false, dirty = false, revision = 0;

  function chosen() { return settings?.providers.find(item => item.id === select.value); }
  function trialReady(provider) { return provider?.configured || provider?.trial_configured; }

  function controls() {
    const provider = chosen();
    const locked = busy || !!session;
    select.disabled = !settings || locked;
    $('voiceConfigToggle').disabled = locked;
    model.disabled = name.disabled = apiKey.disabled = locked;
    $('voiceSave').disabled = !provider || provider.id === 'cascade' || locked || !dirty;
    $('voiceMakeDefault').disabled = !provider?.configured || locked || dirty || settings.default_provider === provider.id;
    $('voiceStart').disabled = !trialReady(provider) || locked || dirty;
    $('voiceStart').hidden = !!session;
    $('voiceStart').lastElementChild.textContent = ['ended', 'error'].includes($('voiceTrial').dataset.phase) ? '再聊一次' : '开始对话';
    $('voiceEnd').hidden = $('voiceEnd').disabled = !session;
    $('voiceCommit').hidden = $('voiceCommit').disabled = !session?.speaking || session.muted || session.committing;
    $('voiceMute').hidden = $('voiceMute').disabled = !session?.ready;
    $('voiceMute').lastElementChild.textContent = session?.muted ? '取消静音' : '静音麦克风';
    $('voiceMute').setAttribute('aria-pressed', String(!!session?.muted));
    $('voiceInterrupt').hidden = $('voiceInterrupt').disabled = !session?.interruptible;
    $('voiceInterrupt').lastElementChild.textContent = $('voiceTrial').dataset.phase === 'thinking' ? '取消本轮' : '打断回答';
  }

  function showConfig(open) {
    $('voiceConfig').hidden = !open;
    $('voiceConfigToggle').setAttribute('aria-expanded', String(open));
  }

  function renderProvider() {
    const p = chosen();
    if (!p) return;
    const cascade = p.id === 'cascade';
    $('voiceProviderFields').hidden = cascade;
    model.required = !cascade;
    name.required = p.id === 'openai';
    model.value = p.model || '';
    name.value = p.voice || '';
    apiKey.value = '';
    $('voiceKeyHint').textContent = p.has_key ? '已配置。留空保留现有密钥。' : '密钥保存到后端。';
    $('voiceProviderNote').textContent = cascade
      ? '沿用家长设置里的语音识别、语音合成和 AI 渠道配置。'
      : p.id === 'moss'
        ? 'MOSS Live 可用当前模型与 API Key 试聊。音色留空时使用厂商默认音色。'
        : (p.configured ? '配置已就绪，可以开始试聊。' : '填写模型和 API Key 后保存。');
    if (!session && $('voiceTrial').dataset.phase === 'idle') {
      $('voiceConnectionStatus').textContent = trialReady(p) ? '点开始对话，再开口说话。'
        : cascade ? '先在家长设置中配置语音识别。' : '在厂商设置中保存模型和 API Key 后即可试聊。';
    }
    dirty = false;
    controls();
  }

  function renderSettings(data, preferred) {
    settings = data;
    select.replaceChildren();
    for (const p of data.providers) {
      select.add(new Option(p.name + (trialReady(p) ? '' : ' · 待配置'), p.id));
    }
    const fallback = data.providers.find(p => p.id === data.default_provider && trialReady(p))
      || data.providers.find(trialReady);
    select.value = data.providers.some(p => p.id === preferred) ? preferred : fallback?.id || data.default_provider;
    if (!select.value) select.selectedIndex = 0;
    const defaultName = data.providers.find(item => item.id === data.default_provider)?.name || '待设置';
    $('voiceDefault').textContent = '音箱默认 · ' + defaultName;
    renderProvider();
    if (!trialReady(chosen())) showConfig(true);
  }

  async function refresh() {
    const version = ++revision;
    $('voiceConfigStatus').textContent = '正在读取厂商配置…';
    try {
      const data = await api(root, { cache: 'no-store' });
      if (active && version === revision) {
        renderSettings(data, select.value);
        $('voiceConfigStatus').textContent = '';
      }
    } catch (error) {
      if (active && version === revision) state('已断开', error.message);
    }
  }

  async function save(path, data, success) {
    const version = revision;
    const id = select.value;
    busy = true;
    controls();
    $('voiceConfigStatus').textContent = '正在保存…';
    try {
      const updated = await api(root + path, {
        method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data),
      });
      if (active && version === revision) {
        renderSettings(updated, id);
        $('voiceConfigStatus').textContent = success;
      }
    } catch (error) {
      if (active && version === revision) $('voiceConfigStatus').textContent = error.message;
    } finally {
      busy = false;
      controls();
    }
  }

  function state(label, status) {
    $('voiceTrial').dataset.phase = phaseNames[label] || 'idle';
    $('voiceState').textContent = label;
    $('voiceConnectionStatus').textContent = status;
    microphoneStatus();
    controls();
  }

  function microphoneStatus() {
    const live = !!session?.sending;
    signal.dataset.capturing = String(live);
    if (!live) signal.style.removeProperty('--voice-level');
    const indicator = $('voiceMicState');
    indicator.dataset.live = String(live);
    const label = live ? '麦克风收音中'
      : session?.muted ? '麦克风已静音'
      : session?.ready && document.hidden ? '后台暂停采音'
      : session?.ready ? '麦克风暂停采音' : '麦克风关闭';
    indicator.lastChild.nodeValue = label;
  }

  function updateCaptionStatus() {
    $('voiceCaptionStatus').textContent = drafts.size ? '字幕更新中' : '';
  }

  function stopCaption(key) {
    const line = drafts.get(key || 'assistant') || confirmedCaptions.get(key);
    if (line) {
      line.dataset.partial = 'false';
      line.dataset.stopped = 'true';
      if (!line.lastElementChild.querySelector('small')) {
        const note = document.createElement('small');
        note.textContent = '回复已打断';
        line.lastElementChild.append(note);
      }
    }
    if (key) {
      drafts.delete(key);
      if (line) confirmedCaptions.set(key, line);
    } else drafts.clear();
    updateCaptionStatus();
  }

  function caption(speaker, text, partial, key = speaker) {
    if (!text) return;
    const follow = transcript.scrollHeight - transcript.scrollTop - transcript.clientHeight < 48;
    $('voiceEmpty')?.remove();
    let line = confirmedCaptions.get(key) || drafts.get(key);
    if (!line) {
      line = document.createElement('div');
      line.className = 'voice-line';
      line.dataset.speaker = speaker;
      line.dataset.captionKey = key;
      const title = document.createElement('strong');
      title.textContent = speaker === 'you' ? '你' : chosen()?.name || '助手';
      line.append(title, document.createElement('p'));
      transcript.append(line);
      if (transcript.childElementCount > 40) {
        const first = transcript.firstElementChild;
        drafts.delete(first.dataset.captionKey);
        confirmedCaptions.delete(first.dataset.captionKey);
        first.remove();
      }
    }
    line.dataset.partial = String(partial);
    line.lastElementChild.textContent = text;
    if (partial) drafts.set(key, line);
    else {
      drafts.delete(key);
      if (key !== speaker) confirmedCaptions.set(key, line);
    }
    updateCaptionStatus();
    if (follow) transcript.scrollTop = transcript.scrollHeight;
  }

  function finish(current, label, status) {
    if (current !== session) return;
    session = null;
    current.close();
    drafts.clear();
    confirmedCaptions.clear();
    updateCaptionStatus();
    $('voiceEchoStatus').textContent = '';
    state(label, status);
  }

  class BrowserVoiceSession {
    constructor(provider) {
      this.provider = provider;
      this.sources = new Set();
      this.ready = this.capture = this.sending = this.muted = this.interruptible = this.interrupting = false;
      this.closed = false;
      this.stream = this.ending = false;
      this.speaking = this.committing = this.audioCapped = false;
      this.captureAfter = 0;
      this.nextMeterUpdate = 0;
      this.playAt = 0;
      this.fetchAudio = null;
    }

    async start() {
      if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia || !window.AudioContext) {
        throw new Error('请通过 HTTPS 或 localhost 打开控制台，再使用麦克风。');
      }
      const audio = new AudioContext();
      this.audio = audio;
      await audio.resume();
      if (this.closed) return;
      const mic = await navigator.mediaDevices.getUserMedia({ audio: {
        channelCount: 1, echoCancellation: true, noiseSuppression: true,
      } });
      if (this.closed) { mic.getTracks().forEach(track => track.stop()); return; }
      this.mic = mic;
      const track = mic.getAudioTracks()[0];
      const echo = track?.getSettings?.().echoCancellation;
      $('voiceEchoStatus').textContent = echo === true || typeof echo === 'string'
        ? '回声消除（AEC）已启用'
        : echo === false
          ? '浏览器未启用回声消除（AEC）'
          : '浏览器未报告回声消除状态';
      track?.addEventListener('ended', () => this.fail('麦克风已断开，请重新选择设备后开始。'), { once: true });
      this.setCapture(false);
      await audio.audioWorklet.addModule(new URL('./voice-input.js?v=1', location.href));
      if (this.closed) return;
      this.input = new AudioWorkletNode(audio, 'studyhub-voice-input');
      audio.createMediaStreamSource(mic).connect(this.input);
      this.input.connect(audio.destination);
      this.input.port.onmessage = ({ data }) => {
        if (!this.sending || this.closed || this.ws?.readyState !== WebSocket.OPEN) return;
        this.showLevel(data);
        if (this.ws.bufferedAmount > 96000) this.fail('网络发送积压，请重新开始。');
        else this.ws.send(data);
      };

      const url = new URL('/api/v1/admin/ws/voice', location.href);
      url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
      url.searchParams.set('provider', this.provider);
      this.configureSocketURL(url);
      if (activeChildProfileId > 1) url.searchParams.set('profile_id', activeChildProfileId);
      const ws = this.ws = new WebSocket(url);
      ws.binaryType = 'arraybuffer';
      ws.onmessage = ({ data }) => {
        if (this.closed) return;
        try {
          if (typeof data === 'string') this.receive(JSON.parse(data));
          else this.receivePCM(data);
        } catch (_) { this.fail('实时语音数据异常，请重新开始。'); }
      };
      ws.onclose = () => this.fail('语音连接已断开，请检查后端配置后重试。');
      this.connectionTimer = setTimeout(() => this.fail('连接语音服务超时，请重试。'), 12000);
    }

    fail(status) { finish(this, '已断开', status); }

    configureSocketURL() {}

    send(type, data = {}) {
      if (this.ws?.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify({ type, ...data }));
    }

    setCapture(capture) {
      this.capture = capture;
      clearTimeout(this.captureTimer);
      const remaining = this.captureAfter - performance.now();
      const allowed = capture && !this.muted && !document.hidden && !this.closed;
      const enabled = allowed && remaining <= 0;
      this.sending = enabled;
      this.mic?.getAudioTracks().forEach(track => { track.enabled = enabled; });
      this.input?.port.postMessage(enabled);
      if (session === this) microphoneStatus();
      if (allowed && remaining > 0) this.captureTimer = setTimeout(() => this.setCapture(this.capture), remaining);
    }

    showLevel(frame) {
      const now = performance.now();
      if (now < this.nextMeterUpdate) return;
      this.nextMeterUpdate = now + 100;
      const samples = new Int16Array(frame);
      let squared = 0;
      for (const sample of samples) squared += sample * sample;
      const rms = Math.sqrt(squared / samples.length) / 32768;
      signal.style.setProperty('--voice-level', String(Math.min(1, rms * 14)));
    }

    startClock() {
      const timer = $('voiceDuration');
      const start = performance.now();
      const tick = () => {
        const elapsed = Math.floor((performance.now() - start) / 1000);
        timer.textContent = [Math.floor(elapsed / 60), elapsed % 60].map(n => String(n).padStart(2, '0')).join(':');
      };
      timer.hidden = false;
      tick();
      this.durationTimer = setInterval(tick, 1000);
    }

    listen(message) {
      this.speaking = this.committing = false;
      this.interruptible = false;
      this.setCapture(true);
      state(this.muted ? '已静音' : '收听中', message || (this.muted ? '麦克风已暂停。' : '正在听，可以开口说话。'));
    }

    mute() {
      if (!this.ready) return;
      this.muted = !this.muted;
      if (this.muted) this.speaking = false;
      this.setCapture(this.capture);
      this.send(this.muted ? 'mute' : 'unmute');
      if (this.capture) this.listen();
      else controls();
    }

    commit() {
      if (!this.speaking || this.committing) return;
      this.committing = true;
      this.setCapture(false);
      this.send('commit');
      controls();
    }

    visibilityChanged() {
      if (document.hidden) this.commit();
      else this.audio?.resume().catch(() => {});
      this.setCapture(this.capture);
    }

    interrupt() {
      if (!this.interruptible || this.interrupting) return;
      this.interrupting = true;
      this.interruptible = false;
      this.setCapture(false);
      this.stopAudio();
      stopCaption();
      state('打断中', '正在停止本轮回答。');
      this.send('interrupt');
    }

    receive(event) {
      if (this.interrupting && event.type !== 'interrupted') return;
      switch (event.type) {
        case 'ready':
          clearTimeout(this.connectionTimer);
          this.ready = true;
          this.startClock();
          this.listen();
          break;
        case 'interrupted':
          this.interrupting = false;
          this.listen();
          break;
        case 'listening': this.listen(); break;
        case 'speech_started':
          drafts.clear();
          updateCaptionStatus();
          this.speaking = true;
          if (document.hidden) this.commit();
          state('收听中', '正在听你说，讲完可以点「说完了」。');
          break;
        case 'processing':
          this.speaking = this.committing = false;
          this.setCapture(false);
          this.interruptible = true;
          state('处理中', '正在组织回复…');
          break;
        case 'caption_partial': caption(event.role === 'user' ? 'you' : 'assistant', event.text, true); break;
        case 'transcript': caption('you', event.text, false); break;
        case 'assistant_transcript': caption('assistant', event.text, false); break;
        case 'reply':
          caption('assistant', event.text, false);
          void this.playTTS(event.audio_url);
          break;
        case 'stream_start':
          this.setCapture(false);
          this.speaking = this.committing = false;
          this.audioCapped = false;
          this.stream = true;
          this.interruptible = true;
          state('回答中', '正在播报语音…');
          break;
        case 'stream_end':
          this.stream = false;
          this.ending = true;
          this.donePlaying();
          break;
        case 'turn_error':
          this.stopAudio();
          drafts.clear();
          updateCaptionStatus();
          this.listen();
          state(this.muted ? '已静音' : '收听中', event.text || '本轮失败，请再说一次。');
          break;
      }
    }

    receivePCM(data) {
      if (!this.stream || this.interrupting || this.audioCapped) return;
      if (!data.byteLength || data.byteLength > 1920) throw new Error();
      this.queue(this.decodePCM(data));
    }

    decodePCM(data) {
      if (data.byteLength % 2) throw new Error();
      const buffer = this.audio.createBuffer(1, data.byteLength / 2, 24000);
      const output = buffer.getChannelData(0);
      const input = new DataView(data);
      for (let i = 0; i < output.length; i++) output[i] = input.getInt16(i * 2, true) / 32768;
      return buffer;
    }

    queue(buffer) {
      const now = this.audio.currentTime;
      if (this.playAt - now > 30) {
        this.audioCapped = true;
        state('回答中', '剩余回答请看字幕，已缓冲的语音会继续播放。');
        return;
      }
      this.enqueueBuffer(buffer);
    }

    enqueueBuffer(buffer) {
      const { source } = this.schedule(buffer, source => {
        if (!this.sources.delete(source)) return;
        if (!this.sources.size) this.captureAfter = performance.now() + 250;
        this.donePlaying();
      });
      this.sources.add(source);
    }

    schedule(buffer, onEnded) {
      const now = this.audio.currentTime;
      const source = this.audio.createBufferSource();
      source.buffer = buffer;
      source.connect(this.audio.destination);
      source.onended = () => {
        source.disconnect();
        onEnded(source);
      };
      // Add a short buffer at startup or after an underrun. Queue the rest continuously.
      if (this.playAt <= now) this.playAt = now + .04;
      const start = this.playAt;
      this.playAt = start + buffer.duration;
      source.start(start);
      return { source, start, end: this.playAt };
    }

    async loadAudio(path, signal) {
      if (typeof path !== 'string' || !path.startsWith('/api/v1/tts?')) throw new Error();
      const response = await fetch(path, { signal });
      if (!response.ok) throw new Error();
      return this.audio.decodeAudioData(await response.arrayBuffer());
    }

    async playTTS(path) {
      const request = new AbortController();
      this.fetchAudio = request;
      state('处理中', '正在准备回复的语音…');
      try {
        const buffer = await this.loadAudio(path, request.signal);
        if (this.closed || request.signal.aborted) return;
        this.queue(buffer);
        state('回答中', '正在播报语音…');
      } catch (_) {
        if (!this.closed && !request.signal.aborted) state('收听中', '语音加载失败，字幕已保留。');
      } finally {
        if (this.fetchAudio === request) {
          this.fetchAudio = null;
          this.ending = true;
          this.donePlaying();
        }
      }
    }

    donePlaying() {
      if (!this.ending || this.sources.size) return;
      this.ending = false;
      this.interruptible = false;
      controls();
      this.send('listen');
    }

    stopAudio() {
      this.fetchAudio?.abort();
      this.fetchAudio = null;
      if (this.sources.size) this.captureAfter = performance.now() + 250;
      for (const source of this.sources) {
        source.onended = null;
        source.stop();
        source.disconnect();
      }
      this.sources.clear();
      this.playAt = 0;
      this.stream = this.ending = this.audioCapped = false;
    }

    close() {
      this.closed = true;
      clearTimeout(this.connectionTimer);
      clearInterval(this.durationTimer);
      this.setCapture(false);
      this.stopAudio();
      this.mic?.getTracks().forEach(track => track.stop());
      this.input?.disconnect();
      if (this.ws?.readyState === WebSocket.OPEN) this.send('end');
      this.ws?.close();
      this.audio?.close().catch(() => {});
    }
  }

  class CascadeBrowserVoiceSession extends BrowserVoiceSession {
    constructor() {
      super('cascade');
      this.segmentStream = null;
      this.playbackNotice = '';
    }

    configureSocketURL(url) {
      url.searchParams.set('cascade_stream', '1');
    }

    receive(event) {
      if (this.interrupting && event.type !== 'interrupted') return;
      switch (event.type) {
        case 'stream_start':
          if (event.audio_format !== 'mp3_segments') break;
          if (this.segmentStream) return;
          this.segmentStream = { requests: new AbortController(), segments: [], nextFetch: 0, nextPlay: 0, failed: false };
          break;
        case 'audio_segment':
          if (this.stream && this.segmentStream) {
            this.segmentStream.segments.push({ url: event.audio_url });
            this.prefetch(this.segmentStream);
          }
          return;
        case 'stream_end':
          if (this.segmentStream && event.text) this.showPlaybackNotice(event.text);
          break;
        case 'listening': {
          const notice = this.playbackNotice;
          this.playbackNotice = '';
          this.listen(notice);
          return;
        }
      }
      super.receive(event);
    }

    showPlaybackNotice(message) {
      this.playbackNotice = message;
      state('回答中', message);
    }

    prefetch(stream) {
      // Keep two segments ahead of the one playing. Count decoded audio and in-flight requests together.
      const queued = Math.max(0, this.sources.size - 1);
      const limit = stream.nextPlay + 2 - queued;
      while (stream.nextFetch < stream.segments.length && stream.nextFetch < limit) {
        const segment = stream.segments[stream.nextFetch++];
        void this.loadAudio(segment.url, stream.requests.signal).then(
          buffer => this.segmentReady(stream, segment, buffer),
          () => this.segmentReady(stream, segment, null),
        );
      }
    }

    segmentReady(stream, segment, buffer) {
      if (this.segmentStream !== stream) return;
      segment.buffer = buffer;
      while (stream.nextPlay < stream.segments.length) {
        const next = stream.segments[stream.nextPlay];
        if (next.buffer === undefined) break;
        stream.segments[stream.nextPlay++] = null;
        if (next.buffer) this.enqueueBuffer(next.buffer);
        else {
          stream.failed = true;
          if (!this.playbackNotice) this.showPlaybackNotice('有分段语音未能播放，字幕已保留。');
        }
      }
      this.donePlaying();
    }

    donePlaying() {
      const stream = this.segmentStream;
      if (!stream) {
        super.donePlaying();
        return;
      }
      this.prefetch(stream);
      if (!this.ending || this.sources.size || stream.nextPlay < stream.segments.length) return;
      this.segmentStream = null;
      this.ending = false;
      this.interruptible = false;
      controls();
      this.send(stream.failed ? 'listen_without_history' : 'listen');
    }

    stopAudio() {
      this.segmentStream?.requests.abort();
      this.segmentStream = null;
      this.playbackNotice = '';
      super.stopAudio();
    }
  }

  class MOSSBrowserVoiceSession extends BrowserVoiceSession {
    constructor() {
      super('moss');
      this.replies = new Map();
      this.activeReply = null;
      this.pendingChunk = null;
    }

    configureSocketURL(url) {
      url.searchParams.set('duplex', '1');
    }

    mute() {
      if (!this.ready) return;
      this.muted = !this.muted;
      this.syncMic();
      if (this.activeReply) controls();
      else this.listen();
    }

    visibilityChanged() {
      if (!document.hidden) this.audio?.resume().catch(() => {});
      if (this.ready) this.syncMic();
    }

    syncMic() {
      this.send(this.muted || document.hidden ? 'mute' : 'unmute');
      this.setCapture(true);
    }

    interrupt() {
      if (this.activeReply) this.stopReply(this.activeReply, 'client_stop');
    }

    receive(event) {
      if (this.pendingChunk && event.type !== 'session_error') throw new Error();
      switch (event.type) {
        case 'ready':
          if (event.duplex !== true) {
            this.fail('后端还未启用 MOSS 双向对话，请刷新页面后重试。');
            return;
          }
          super.receive(event);
          if (document.hidden) this.send('mute');
          break;
        case 'speech_started':
          if (!this.activeReply && !this.muted) state('收听中', '正在听你说…');
          break;
        case 'processing':
          if (!this.activeReply) state('处理中', '正在组织回复…');
          break;
        case 'caption_partial':
        case 'transcript':
        case 'assistant_transcript':
          this.receiveCaption(event);
          break;
        case 'stream_start':
          this.beginReply(this.getReply(event));
          break;
        case 'audio_chunk':
          if (typeof event.chunk_id !== 'string' || !event.chunk_id) throw new Error();
          this.pendingChunk = { reply: this.getReply(event), id: event.chunk_id };
          break;
        case 'stream_end': {
          const reply = this.getReply(event);
          reply.ending = true;
          this.finishPlayback(reply);
          break;
        }
        case 'stream_stop':
          this.stopReply(this.getReply(event), event.reason || 'server_stop');
          break;
        case 'response_ended':
          this.finishResponse(event);
          break;
        case 'turn_error':
          if (this.activeReply) state('回答中', event.text || '本轮回答遇到问题。');
          else state(this.muted ? '已静音' : '收听中', event.text || '本轮失败，请再说一次。');
          break;
        case 'session_error':
          this.fail(event.text || 'MOSS Live 连接已结束，请重新开始。');
          break;
      }
    }

    receiveCaption(event) {
      const speaker = event.role === 'user' || event.type === 'transcript' ? 'you' : 'assistant';
      const key = event.caption_id ? speaker + ':' + event.caption_id : speaker;
      if (speaker === 'assistant' && event.run_id && event.turn_id) {
        const reply = this.getReply(event);
        if (reply.stopped) return;
        reply.captionKey = key;
      }
      caption(speaker, event.text, event.type === 'caption_partial', key);
    }

    finishResponse(event) {
      if (event.status !== 'completed') {
        const reply = event.run_id && event.turn_id ? this.getReply(event) : null;
        const key = reply?.captionKey || (event.caption_id && 'assistant:' + event.caption_id);
        if (key && event.text) caption('assistant', event.text, false, key);
        if (reply) this.stopReply(reply);
        if (key) stopCaption(key);
      }
      if (!this.activeReply) this.listen();
    }

    getReply({ run_id, turn_id, caption_id }) {
      if (typeof run_id !== 'string' || !run_id || typeof turn_id !== 'string' || !turn_id) throw new Error();
      const key = JSON.stringify([run_id, turn_id]);
      let reply = this.replies.get(key);
      if (!reply) {
        if (this.replies.size >= 512) {
          const expired = [...this.replies].find(([, item]) => item.closed);
          if (!expired) throw new Error();
          this.replies.delete(expired[0]);
        }
        reply = { ref: { run_id, turn_id }, chunks: new Map() };
        this.replies.set(key, reply);
      }
      if (caption_id) reply.captionKey = 'assistant:' + caption_id;
      return reply;
    }

    beginReply(reply) {
      if (reply.closed || reply.started) return;
      reply.started = true;
      this.activeReply = reply;
      this.interruptible = true;
      state('回答中', '正在播报，可以直接开口打断。');
    }

    receivePCM(data) {
      const chunk = this.pendingChunk;
      this.pendingChunk = null;
      if (!chunk || data.byteLength > 512 * 1024) throw new Error();
      const { reply, id } = chunk;
      if (reply.closed) return;
      this.beginReply(reply);
      if (!data.byteLength) {
        // An empty chunk completes when the audible chunk ahead of it finishes.
        let previous;
        for (const entry of reply.chunks.values()) previous = entry;
        if (previous) previous.ids.push(id);
        else this.ackChunks(reply, [id]);
        return;
      }
      const buffer = this.decodePCM(data);
      if (this.playAt - this.audio.currentTime + buffer.duration > 30) {
        this.stopReply(reply, 'buffer_limit');
        state(this.activeReply ? '回答中' : this.muted ? '已静音' : '收听中', '语音播放积压，已保留收到的字幕。');
        return;
      }
      const ids = [id];
      const { source, start, end } = this.schedule(buffer, source => {
        if (!reply.chunks.delete(source)) return;
        this.ackChunks(reply, ids);
        this.finishPlayback(reply);
      });
      reply.chunks.set(source, { ids, start, end });
    }

    ackChunks(reply, ids) {
      for (const id of ids) this.send('playback_chunk_completed', { ...reply.ref, chunk_id: id });
    }

    finishPlayback(reply) {
      if (reply.closed || !reply.ending || reply.chunks.size) return;
      reply.closed = true;
      this.send('playback_completed', reply.ref);
      this.leaveReply(reply);
    }

    stopReply(reply, reason) {
      if (reply.closed) return;
      reply.closed = reply.stopped = true;
      const now = this.audio.currentTime;
      let played = 0;
      for (const [source, { ids, start, end }] of reply.chunks) {
        source.onended = null;
        if (end <= now) {
          if (reason) this.ackChunks(reply, ids);
        } else {
          played += Math.max(0, now - start);
          source.stop();
        }
        source.disconnect();
      }
      reply.chunks.clear();
      this.playAt = now;
      for (const item of this.replies.values()) {
        for (const { end } of item.chunks.values()) this.playAt = Math.max(this.playAt, end);
      }
      if (reason) this.send('playback_stopped', { ...reply.ref, reason, played_audio_ms: Math.floor(played * 1000) });
      if (reply.captionKey) stopCaption(reply.captionKey);
      this.leaveReply(reply);
    }

    leaveReply(reply) {
      if (this.activeReply !== reply) return;
      this.activeReply = null;
      for (const item of this.replies.values()) {
        if (item.started && !item.closed) this.activeReply = item;
      }
      if (!this.activeReply) this.listen();
    }

    stopAudio() {
      for (const { chunks } of this.replies.values()) {
        for (const source of chunks.keys()) {
          source.onended = null;
          source.stop();
          source.disconnect();
        }
      }
      this.replies.clear();
      this.activeReply = this.pendingChunk = null;
      super.stopAudio();
    }
  }

  select.addEventListener('change', () => {
    if (['error', 'ended'].includes($('voiceTrial').dataset.phase)) {
      $('voiceDuration').hidden = true;
      state('待机', '');
    }
    renderProvider();
    if (!trialReady(chosen())) showConfig(true);
    $('voiceConfigStatus').textContent = '';
  });
  $('voiceConfigToggle').addEventListener('click', () => showConfig($('voiceConfig').hidden));
  for (const input of [model, name, apiKey]) input.addEventListener('input', () => { dirty = true; controls(); });
  $('voiceProviderForm').addEventListener('submit', event => {
    event.preventDefault();
    if (busy || session || !dirty || !chosen()) return;
    void save('/providers/' + encodeURIComponent(select.value),
      { model: model.value, voice: name.value, api_key: apiKey.value }, '厂商配置已保存。');
  });
  $('voiceMakeDefault').addEventListener('click', () => void save('/default', { provider: select.value }, '音箱的新会话将使用此厂商。'));
  $('voiceStart').addEventListener('click', async () => {
    if ($('voiceStart').disabled) return;
    const current = session = select.value === 'moss' ? new MOSSBrowserVoiceSession()
      : select.value === 'cascade' ? new CascadeBrowserVoiceSession() : new BrowserVoiceSession(select.value);
    const empty = document.createElement('p');
    empty.id = 'voiceEmpty';
    empty.className = 'voice-empty';
    empty.textContent = '开口说话，字幕会显示在这里。';
    transcript.replaceChildren(empty);
    drafts.clear();
    confirmedCaptions.clear();
    updateCaptionStatus();
    $('voiceDuration').hidden = true;
    showConfig(false);
    state('连接中', '请允许网页使用麦克风。');
    try { await current.start(); }
    catch (error) {
      const reason = error.name === 'NotAllowedError' ? '麦克风权限未授予，请在浏览器设置中允许。' : error.message;
      finish(current, '待机', reason || '网页语音启动失败。');
    }
  });
  $('voiceMute').addEventListener('click', () => session?.mute());
  $('voiceCommit').addEventListener('click', () => session?.commit());
  $('voiceInterrupt').addEventListener('click', () => session?.interrupt());
  const stop = () => { if (session) finish(session, '已结束', '对话已结束。'); };
  $('voiceEnd').addEventListener('click', stop);
  document.addEventListener('console:navigate', ({ detail }) => {
    active = detail.page === 'voice' && !detail.pane;
    if (active && !session) void refresh();
    if (!active) {
      revision++;
      apiKey.value = '';
      stop();
    }
  });
  document.addEventListener('console:logout', () => {
    active = false;
    revision++;
    settings = null;
    apiKey.value = '';
    showConfig(false);
    stop();
    transcript.replaceChildren();
    controls();
  });
  document.addEventListener('console:profile', stop);
  window.addEventListener('pagehide', stop);
  document.addEventListener('visibilitychange', () => session?.visibilityChanged());
})();
