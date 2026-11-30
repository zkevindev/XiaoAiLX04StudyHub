package com.lx04.study;

import android.Manifest;
import android.content.pm.PackageManager;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import com.lx04.study.views.HomeScreenView.PetPortrait;
import com.lx04.study.views.VoiceWaveView;

/** Native landscape screen for the device-to-StudyHub voice session. */
final class VoiceScreen implements VoiceSession.Listener {
    static final int REQUEST_MIC = 430;
    private final MainActivity host;
    private final String pet, petName;
    private final TextView status, diagnostics, primary, mute, send, interrupt;
    private final VoiceWaveView micLevel;
    private final LinearLayout captions;
    private final ScrollView scroll;
    private TextView userDraft, assistantDraft;
    private VoiceSession session;
    private boolean disposed, stopping, muted;

    VoiceScreen(MainActivity host, LinearLayout body, String pet) {
        this.host = host;
        this.pet = "dog".equals(pet) || "bunny".equals(pet) ? pet : "cat";
        petName = "dog".equals(this.pet) ? "豆包" : "bunny".equals(this.pet) ? "棉棉" : "小橘";

        LinearLayout columns = new LinearLayout(host);
        LinearLayout companion = card();
        companion.setGravity(Gravity.CENTER_HORIZONTAL);
        PetPortrait art = new PetPortrait(host);
        art.bind(this.pet, false);
        art.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        companion.addView(art, new LinearLayout.LayoutParams(-1, 0, 1));
        TextView name = host.makeText(petName, 20, Theme.ink(), true);
        name.setGravity(Gravity.CENTER);
        name.setPadding(0, host.dp(7), 0, 0);
        companion.addView(name);
        status = host.makeText("点「开始对话」和" + petName + "聊聊天", 13, Theme.ink2(), false);
        status.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        status.setGravity(Gravity.CENTER);
        status.setPadding(0, host.dp(5), 0, 0);
        companion.addView(status);
        diagnostics = host.makeText("", 10, Theme.ink2(), false);
        diagnostics.setGravity(Gravity.CENTER);
        companion.addView(diagnostics);
        micLevel = new VoiceWaveView(host, Theme.ok());
        micLevel.setContentDescription("麦克风输入电平");
        companion.addView(micLevel, new LinearLayout.LayoutParams(-1, host.dp(28)));
        columns.addView(companion, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 2));

        LinearLayout conversation = card();
        conversation.addView(host.makeText("对话字幕", 16, Theme.ink(), true));
        scroll = new ScrollView(host);
        captions = new LinearLayout(host);
        captions.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(captions);
        conversation.addView(scroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));
        LinearLayout.LayoutParams right = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 3);
        right.leftMargin = host.dp(10);
        columns.addView(conversation, right);
        body.addView(columns, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));

        LinearLayout bar = host.makeBtnBar();
        mute = host.makeHwBtn("静音麦克风", false, false, () -> {
            if (session == null || stopping) return;
            muted = !muted;
            if (muted) micLevel.clear();
            muteLabel();
            session.mute(muted);
        });
        interrupt = host.makeHwBtn("打断回答", false, false, () -> {
            if (session == null || stopping) return;
            userDraft = assistantDraft = null;
            session.interrupt();
        });
        send = host.makeHwBtn("说完了", false, false, () -> {
            if (session != null && !stopping) session.finishInput();
        });
        primary = host.makeHwBtn("开始对话", true, false, () -> {
            if (session == null) start();
            else stop();
        });
        bar.addView(mute, host.btnLp(true));
        bar.addView(send, host.btnLp(false));
        bar.addView(interrupt, host.btnLp(false));
        bar.addView(primary, host.btnLp(false));
        body.addView(bar);
        enable(mute, false);
        enable(send, false);
        enable(interrupt, false);
    }

    private LinearLayout card() {
        LinearLayout layout = new LinearLayout(host);
        layout.setOrientation(LinearLayout.VERTICAL);
        layout.setPadding(host.dp(12), host.dp(10), host.dp(12), host.dp(10));
        layout.setBackground(Theme.box(host, Theme.paperCard(), Theme.rule(), 1, 10));
        return layout;
    }

    private void start() {
        if (disposed) return;
        if (host.checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            host.requestPermissions(new String[]{Manifest.permission.RECORD_AUDIO}, REQUEST_MIC);
            return;
        }
        if (!host.claimVoiceMic(this)) {
            status("请稍等，麦克风正在释放", false);
            return;
        }
        captions.removeAllViews();
        userDraft = assistantDraft = null;
        diagnostics.setText("");
        micLevel.clear();
        muted = false;
        muteLabel();
        primary.setText("结束对话");
        status("正在连接…", false);
        session = new VoiceSession(host, host.voiceWakeEngine(), host.api.snapshot(),
                "school_grade=" + host.schoolGrade + "&semester=" + host.semester, pet, this);
        session.start();
    }

    void permissionResult(boolean granted) {
        status(granted ? "已允许录音，点「开始对话」" : "请允许麦克风权限后开始对话", false);
    }

    void stop() {
        if (session == null || stopping) return;
        stopping = true;
        micLevel.clear();
        enable(primary, false);
        enable(mute, false);
        enable(send, false);
        status("正在结束…", false);
        session.end();
    }

    void dispose() {
        stop();
        disposed = true;
    }

    @Override public void audioInput(String description) {
        if (disposed || stopping) return;
        diagnostics.setText(description);
        enable(mute, true);
    }

    @Override public void audioLevel(int level) {
        if (!disposed && !stopping && !muted) micLevel.setLevel(level);
    }

    @Override public void canFinishInput(boolean ready) {
        if (!disposed) enable(send, ready && !stopping);
    }

    @Override public void status(String text, boolean canInterrupt) {
        if (disposed) return;
        status.setText(text);
        enable(interrupt, canInterrupt && !stopping);
    }

    @Override public void speechStarted() {
        userDraft = assistantDraft = null;
    }

    @Override public void caption(boolean assistant, String text, boolean partial) {
        if (disposed || stopping || text.isEmpty()) return;
        TextView line = assistant ? assistantDraft : userDraft;
        if (line == null) {
            line = host.makeText("", 16, Theme.ink(), false);
            line.setPadding(host.dp(10), host.dp(6), host.dp(10), host.dp(6));
            line.setLineSpacing(host.dp(2), 1f);
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            lp.topMargin = host.dp(6);
            line.setBackground(Theme.box(host, Theme.paper(), Theme.rule(), 0.6f, 7));
            captions.addView(line, lp);
            if (captions.getChildCount() > 24) captions.removeViewAt(0);
        }
        line.setText((assistant ? petName : "你") + "\n" + text);
        line.setTextColor(partial ? Theme.ink2() : Theme.ink());
        if (assistant) assistantDraft = partial ? line : null;
        else userDraft = partial ? line : null;
        scroll.post(() -> scroll.fullScroll(View.FOCUS_DOWN));
    }

    @Override public void finished(String text) {
        session = null;
        stopping = false;
        host.releaseVoiceMic(this);
        if (disposed) return;
        diagnostics.setText("");
        micLevel.clear();
        userDraft = assistantDraft = null;
        muted = false;
        muteLabel();
        enable(mute, false);
        enable(send, false);
        enable(primary, true);
        primary.setText("开始对话");
        status(text, false);
    }

    private void muteLabel() { mute.setText(muted ? "取消静音" : "静音麦克风"); }

    private static void enable(TextView view, boolean value) {
        view.setEnabled(value);
        view.setAlpha(value ? 1f : .45f);
    }
}
