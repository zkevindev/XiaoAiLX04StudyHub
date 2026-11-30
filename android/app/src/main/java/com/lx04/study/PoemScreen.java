package com.lx04.study;

import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;

/**
 * Poetry recitation checker screen.
 */
final class PoemScreen {
    private PoemScreen() {}

    static void show(final MainActivity a) {
        show(a, a::showHome);
    }

    static void show(final MainActivity a, Runnable goBack) {
        a.poems = new JSONArray(); a.poemIdx = 0; a.poemMasked = false;
        a.currentPage = "poem";
        final LinearLayout page = a.makeSubPage("古诗选读", "加载中", goBack);
        final long generation = a.pageGeneration; final String profile = a.currentProfileKey(); final ApiClient connection = a.api.snapshot();
        final TextView metaTv = (TextView) ((LinearLayout) page.getChildAt(0)).getChildAt(2);
        LinearLayout body = (LinearLayout) page.getChildAt(2);

        final TextView titleTv = a.makeText("", 21f, Theme.ink(), true);
        titleTv.setGravity(Gravity.CENTER);
        body.addView(titleTv);

        final TextView authorTv = a.makeText("", 13.5f, Theme.ink2(), false);
        authorTv.setGravity(Gravity.CENTER);
        authorTv.setPadding(0, a.dp(2), 0, a.dp(6));
        body.addView(authorTv);

        ScrollView scroll = new ScrollView(a);
        final TextView versesTv = a.makeText("正在加载古诗库...", 21f, Theme.ink(), true);
        versesTv.setGravity(Gravity.CENTER);
        versesTv.setLineSpacing(a.dp(6), 1f);
        scroll.addView(versesTv, new ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        body.addView(scroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        final TextView fbTv = a.makeText("点「遮住背诵」后按住背诵，AI 自动核对并奖励星星！", 14.5f, Theme.accent(), false);
        fbTv.setGravity(Gravity.CENTER);
        fbTv.setPadding(0, a.dp(4), 0, a.dp(4));
        body.addView(fbTv);

        final Runnable renderPoem = new Runnable() {
            @Override
            public void run() {
                if (!a.isPageCurrent(generation, profile)) return;
                if (a.poems.length() == 0) {
                    metaTv.setText("0 / 0"); titleTv.setText(""); authorTv.setText("");
                    versesTv.setText("当前年级和学期暂无古诗选读");
                    return;
                }
                if (a.poemIdx >= a.poems.length()) a.poemIdx = 0;
                JSONObject p = a.poems.optJSONObject(a.poemIdx);
                if (p == null) return;
                titleTv.setText("《" + p.optString("title") + "》");
                authorTv.setText(p.optString("author"));
                String content = p.optString("content");
                if (a.poemMasked) {
                    versesTv.setText(content.replaceAll("[\\u4e00-\\u9fa5]", "＿"));
                } else {
                    versesTv.setText(content);
                }
                metaTv.setText((a.poemIdx + 1) + " / " + a.poems.length());
            }
        };

        LinearLayout bar = a.makeBtnBar();
        bar.addView(a.makeHwBtn("遮住 / 显示", false, false, new Runnable() {
            @Override
            public void run() {
                a.poemMasked = !a.poemMasked;
                renderPoem.run();
            }
        }), a.btnLp(true));

        bar.addView(a.makeHwBtn("示范朗读", false, false, new Runnable() {
            @Override
            public void run() {
                JSONObject p = a.poems.optJSONObject(a.poemIdx);
                if (p != null) {
                    String s = p.optString("title") + "，" + p.optString("author") + "。" + p.optString("content").replace("\n", "");
                    a.audio.playUrl(a.api.ttsUrl(s, "zh"), null);
                }
            }
        }), a.btnLp(false));

        final TextView recBtn = a.makeHwBtn("按住背诵抽查", true, false, null);
        recBtn.setOnTouchListener(new View.OnTouchListener() {
            @Override
            public boolean onTouch(View v, MotionEvent ev) {
                if (ev.getAction() == MotionEvent.ACTION_DOWN) {
                    if (a.wakeEngine != null) a.wakeEngine.pauseForRecordingSync();
                    if (a.audio.startRecording()) {
                        recBtn.setText("正在听你背诵...");
                    } else {
                        if (a.wakeEngine != null) a.wakeEngine.setPausedByRecording(false);
                    }
                    return true;
                } else if (ev.getAction() == MotionEvent.ACTION_UP || ev.getAction() == MotionEvent.ACTION_CANCEL) {
                    recBtn.setText("AI 核对中...");
                    final File wav = a.audio.stopRecording();
                    if (a.wakeEngine != null) a.wakeEngine.setPausedByRecording(false);
                    JSONObject p = a.poems.optJSONObject(a.poemIdx);
                    final long pid = p != null ? p.optLong("id", 0) : 0;
                    final long attempt = a.voiceSessionVersion; final int selectedPoem = a.poemIdx;
                    final String pTitle = p != null ? p.optString("title", "") : "";
                    a.bg.execute(new Runnable() {
                        @Override
                        public void run() {
                            try {
                                final JSONObject res = connection.checkPoemRecitation(wav, pid);
                                final int stars = res.optInt("stars_earned", 0);
                                a.ui.post(new Runnable() {
                                    @Override
                                    public void run() {
                                        if (!a.isPageCurrent(generation, profile) || attempt != a.voiceSessionVersion || selectedPoem != a.poemIdx) return;
                                        a.syncBootstrap(false);
                                        recBtn.setText("按住背诵抽查");
                                        a.refreshHomeIndicators();
                                        fbTv.setText("得分 " + res.optInt("score") + "% · " + res.optString("feedback"));
                                        boolean passed = res.optBoolean("passed", false);
                                        if (passed) {
                                            a.audio.playCorrect();
                                        } else {
                                            a.audio.playWrong();
                                        }
                                        if (passed && a.celebrationOverlay != null) {
                                            a.celebrationOverlay.celebrate("《" + pTitle + "》背诵通关！",
                                                    "匹配度 " + res.optInt("score") + "%" + (stars > 0 ? " · 获得 +1 ★" : ""));
                                        }
                                        a.audio.playUrl(connection.buildFullUrl(res.optString("audio_url")), res.optString("feedback"), null);
                                    }
                                });
                            } catch (final Exception e) {
                                a.ui.post(new Runnable() {
                                    @Override
                                    public void run() {
                                        if (!a.isPageCurrent(generation, profile) || attempt != a.voiceSessionVersion || selectedPoem != a.poemIdx) return;
                                        recBtn.setText("按住背诵抽查");
                                        fbTv.setText("提示：" + e.getMessage());
                                    }
                                });
                            }
                        }
                    });
                    return true;
                }
                return false;
            }
        });
        bar.addView(recBtn, a.btnLp(false));

        bar.addView(a.makeHwBtn("下一首 →", false, true, new Runnable() {
            @Override
            public void run() {
                if (a.poems.length() == 0) return;
                a.poemIdx = (a.poemIdx + 1) % a.poems.length();
                a.poemMasked = false;
                fbTv.setText("点「遮住背诵」后按住背诵，AI 自动核对并奖励星星！");
                renderPoem.run();
            }
        }), a.btnLp(false));
        body.addView(bar);

        a.bg.execute(new Runnable() {
            @Override
            public void run() {
                try {
                    final JSONArray loaded = connection.getPoems(connection.getLocalGrade());
                    a.ui.post(new Runnable() { @Override public void run() {
                        if (!a.isPageCurrent(generation, profile)) return;
                        a.poems = loaded; a.poemIdx = 0; a.poemMasked = false; renderPoem.run();
                    } });
                } catch (final Exception e) {
                    a.ui.post(new Runnable() {
                        @Override public void run() { if (a.isPageCurrent(generation, profile)) versesTv.setText("加载失败：" + e.getMessage()); }
                    });
                }
            }
        });
    }
}
