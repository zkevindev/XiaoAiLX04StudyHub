package com.lx04.study;

import android.app.AlertDialog;
import android.view.Gravity;
import android.content.DialogInterface;
import android.text.TextUtils;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.EditText;
import android.widget.TextView;

import com.lx04.study.views.PinyinStoryView;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;

/**
 * Pinyin Story Studio screen (annotated reading, auto-read, AI story generation, picker).
 */
final class StoryScreen {
    private StoryScreen() {}

    static void showLibrary(MainActivity a) {
        showLibrary(a, "");
    }

    private static void showLibrary(MainActivity a, String selected) {
        a.currentPage = "story_library";
        LinearLayout page = a.makeSubPage("听故事", "");
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        final long generation = a.pageGeneration;
        final String profile = a.currentProfileKey();
        final ApiClient api = a.api.snapshot();
        String[] categories = {"", "bedtime", "idiom", "science"};
        String[] labels = {"全部", "睡前", "成语", "科普"};
        LinearLayout filters = new LinearLayout(a);
        for (int i = 0; i < categories.length; i++) {
            String category = categories[i];
            filters.addView(a.makeHwBtn(labels[i], category.equals(selected), false,
                    () -> showLibrary(a, category)), a.btnLp(i == 0));
        }
        filters.addView(a.makeHwBtn("生成故事", false, false, () -> {
            EditText topic = new EditText(a);
            topic.setSingleLine(true);
            topic.setHint("想听什么故事？");
            new AlertDialog.Builder(a).setTitle("生成故事").setView(topic)
                    .setNegativeButton("取消", null).setPositiveButton("生成", (dialog, which) -> {
                        String value = topic.getText().toString().trim();
                        if (!value.isEmpty()) show(a, "", value, null, false);
                    }).show();
        }), a.btnLp(false));
        body.addView(filters);

        ScrollView scroll = new ScrollView(a);
        LinearLayout rows = new LinearLayout(a);
        rows.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(rows);
        LinearLayout.LayoutParams contentSlot = new LinearLayout.LayoutParams(-1, 0, 1);
        contentSlot.topMargin = a.dp(9);
        body.addView(scroll, contentSlot);
        TextView status = a.makeText("正在加载故事…", 14f, Theme.ink2(), false);
        rows.addView(status);
        a.bg.execute(() -> {
            try {
                JSONArray stories = api.getStories(selected);
                a.ui.post(() -> {
                    if (!a.isPageCurrent(generation, profile)) return;
                    if (stories.length() == 0) {
                        status.setText("这个分类暂时没有故事");
                        return;
                    }
                    rows.removeAllViews();
                    for (int i = 0; i < stories.length(); i++) {
                        JSONObject story = stories.optJSONObject(i);
                        if (story == null) continue;
                        LinearLayout row = new LinearLayout(a);
                        row.setGravity(Gravity.CENTER_VERTICAL);
                        row.setPadding(a.dp(12), a.dp(6), a.dp(12), a.dp(6));
                        row.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
                        row.addView(a.makeText(story.optString("title", "故事"), 17, Theme.ink(), true),
                                new LinearLayout.LayoutParams(0, -2, 1));
                        row.addView(a.makeHwBtn("去听", false, false, () -> show(a, "", "", story, false)),
                                new LinearLayout.LayoutParams(a.dp(73), a.dp(32)));
                        LinearLayout.LayoutParams rowSlot = new LinearLayout.LayoutParams(-1, a.dp(52));
                        rowSlot.bottomMargin = a.dp(7);
                        rows.addView(row, rowSlot);
                    }
                });
            } catch (Exception error) {
                a.ui.post(() -> {
                    if (a.isPageCurrent(generation, profile)) status.setText("故事加载失败，请返回后重试");
                });
            }
        });
    }

    static void show(final MainActivity a, final String initialCat, final String autoGenTopic,
                     final JSONObject directStory, final boolean autoPlayDirect) {
        boolean fromLibrary = "story_library".equals(a.currentPage);
        a.activeTodoId = -1;
        a.currentPage = "story";
        a.storyAutoReading = false;
        a.audio.stopPlayback();

        final LinearLayout page = fromLibrary ? a.makeSubPage("听故事", "", () -> showLibrary(a))
                : a.makeSubPage("听故事", "");
        final long generation = a.pageGeneration; final String profile = a.currentProfileKey();
        final ApiClient connection = a.api.snapshot();
        LinearLayout head = (LinearLayout) page.getChildAt(0);
        final TextView titleHead = (TextView) head.getChildAt(1);
        final TextView metaTv = (TextView) head.getChildAt(2);

        final TextView pyToggle = a.makeText(a.storyShowPinyin ? "拼音:开" : "拼音:关", 13f, Theme.accent(), true);
        pyToggle.setPadding(a.dp(9), a.dp(4), a.dp(9), a.dp(4));
        pyToggle.setBackground(Theme.box(a, Theme.paperCard(), Theme.accent(), 1f, 4f));
        LinearLayout.LayoutParams ptLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        ptLp.leftMargin = a.dp(8);
        head.addView(pyToggle, ptLp);

        LinearLayout body = (LinearLayout) page.getChildAt(2);

        final ScrollView scroll = new ScrollView(a);
        scroll.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        final PinyinStoryView storyView = new PinyinStoryView(a);
        storyView.setShowPinyin(a.storyShowPinyin);
        scroll.addView(storyView, new ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        body.addView(scroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        final TextView statusTv = a.makeText("支持逐段注音跟读，也可按住右下角按钮定制专属 AI 故事", 13.5f, Theme.ink2(), false);
        statusTv.setSingleLine(true);
        statusTv.setEllipsize(TextUtils.TruncateAt.END);
        statusTv.setPadding(0, a.dp(3), 0, a.dp(3));
        body.addView(statusTv);

        final TextView[] playBtnRef = new TextView[1];
        final TextView[] nextBtnRef = new TextView[1];
        final Runnable[] renderParaRef = new Runnable[1];
        final Runnable[] playCurrentParaRef = new Runnable[1];

        pyToggle.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                a.storyShowPinyin = !a.storyShowPinyin;
                pyToggle.setText(a.storyShowPinyin ? "拼音:开" : "拼音:关");
                storyView.setShowPinyin(a.storyShowPinyin);
            }
        });

        renderParaRef[0] = new Runnable() {
            @Override
            public void run() {
                if (!a.isPageCurrent(generation, profile) || a.activeStory == null) return;
                titleHead.setText("《" + a.activeStory.optString("title", "故事") + "》");
                JSONArray paras = a.activeStory.optJSONArray("paragraphs");
                JSONArray rubys = a.activeStory.optJSONArray("ruby_paragraphs");
                int total = paras != null ? paras.length() : 0;
                if (total == 0) {
                    metaTv.setText("0 / 0");
                    return;
                }
                if (a.storyParaIdx < 0) a.storyParaIdx = 0;
                if (a.storyParaIdx >= total) return;
                a.saveStoryProgress();
                if (nextBtnRef[0] != null) nextBtnRef[0].setText(a.storyParaIdx + 1 >= total ? "读完本篇" : "下一段");
                metaTv.setText("第 " + (a.storyParaIdx + 1) + "/" + total + " 段");
                JSONArray rubyArr = (rubys != null && a.storyParaIdx < rubys.length()) ? rubys.optJSONArray(a.storyParaIdx) : null;
                storyView.setRubyTokens(rubyArr, paras.optString(a.storyParaIdx, ""));
                scroll.scrollTo(0, 0);
            }
        };

        playCurrentParaRef[0] = new Runnable() {
            @Override
            public void run() {
                if (!a.isPageCurrent(generation, profile) || a.activeStory == null) return;
                JSONArray urls = a.activeStory.optJSONArray("tts_urls");
                if (urls == null || urls.length() == 0) return;
                if (a.storyParaIdx >= urls.length()) {
                    a.storyAutoReading = false;
                    if (playBtnRef[0] != null) playBtnRef[0].setText("重新朗读");
                    statusTv.setText("故事讲完啦，可以点「选故事」或按住定制新故事哦！");
                    return;
                }
                renderParaRef[0].run();
                a.storyAutoReading = true;
                if (playBtnRef[0] != null) playBtnRef[0].setText("暂停朗读");
                statusTv.setText("正在注音朗读第 " + (a.storyParaIdx + 1) + " / " + urls.length() + " 段...");
                final long playback = ++a.storyPlaybackGeneration;
                String u = connection.buildFullUrl(urls.optString(a.storyParaIdx));
                a.audio.playUrl(u, a.activeStory.optJSONArray("paragraphs") == null ? "" : a.activeStory.optJSONArray("paragraphs").optString(a.storyParaIdx), new AudioHelper.PlayCallback() {
                    @Override
                    public void onState(final boolean playing, final String error) {
                        a.ui.post(new Runnable() {
                            @Override
                            public void run() {
                                if (!a.isPageCurrent(generation, profile) || playback != a.storyPlaybackGeneration) return;
                                if (playing && a.storyParaIdx + 1 < urls.length()) {
                                    a.audio.prefetchSpeech(connection.buildFullUrl(urls.optString(a.storyParaIdx + 1)));
                                }
                                if (error != null) {
                                    a.storyAutoReading = false;
                                    if (playBtnRef[0] != null) playBtnRef[0].setText("开始朗读");
                                    statusTv.setText("朗读出错：" + error);
                                    return;
                                }
                                if (!playing && a.storyAutoReading) {
                                    a.storyParaIdx++;
                                    JSONArray u2 = a.activeStory != null ? a.activeStory.optJSONArray("tts_urls") : null;
                                    if (u2 != null && a.storyParaIdx < u2.length()) {
                                        a.saveStoryProgress();
                                        a.ui.postDelayed(new Runnable() { @Override public void run() {
                                            if (a.isPageCurrent(generation, profile) && a.storyAutoReading && playback == a.storyPlaybackGeneration) playCurrentParaRef[0].run();
                                        } }, 180);
                                    } else {
                                        a.storyAutoReading = false;
                                        if (playBtnRef[0] != null) playBtnRef[0].setText("再听一遍");
                                        a.clearStoryProgress();
                                        if (nextBtnRef[0] != null) nextBtnRef[0].setText("回到首页");
                                        statusTv.setText("故事讲完啦！");
                                    }
                                }
                            }
                        });
                    }
                });
            }
        };

        LinearLayout bar = a.makeBtnBar();
        bar.addView(a.makeHwBtn("选故事", false, false, new Runnable() {
            @Override
            public void run() {
                showPickerDialog(a, renderParaRef[0], playCurrentParaRef[0]);
            }
        }), a.btnLp(true));

        playBtnRef[0] = a.makeHwBtn("开始朗读", true, false, new Runnable() {
            @Override
            public void run() {
                if (!a.isPageCurrent(generation, profile) || a.activeStory == null) return;
                if (a.storyAutoReading) {
                    a.storyAutoReading = false;
                    a.storyPlaybackGeneration++;
                    a.audio.stopPlayback();
                    playBtnRef[0].setText("继续朗读");
                    statusTv.setText("已暂停朗读，可以自己看着拼音读一读哦");
                } else {
                    JSONArray urls = a.activeStory.optJSONArray("tts_urls");
                    if (urls != null && a.storyParaIdx >= urls.length()) a.storyParaIdx = 0;
                    playCurrentParaRef[0].run();
                }
            }
        });
        a.activeStoryPlayButton = playBtnRef[0];
        bar.addView(playBtnRef[0], a.btnLp(false));

        nextBtnRef[0] = a.makeHwBtn("下一段", false, false, new Runnable() {
            @Override
            public void run() {
                if (!a.isPageCurrent(generation, profile) || a.activeStory == null) return;
                JSONArray paras = a.activeStory.optJSONArray("paragraphs");
                if (paras == null || paras.length() == 0) return;
                if (a.storyParaIdx >= paras.length()) { a.homeScrollY = 0; a.showHome(); return; }
                a.storyParaIdx++;
                if (a.storyParaIdx >= paras.length()) {
                    a.storyAutoReading = false; a.storyPlaybackGeneration++; a.audio.stopPlayback();
                    a.clearStoryProgress(); playBtnRef[0].setText("再听一遍"); nextBtnRef[0].setText("回到首页");
                    statusTv.setText("故事读完啦！可以回到学习桌休息一下。"); return;
                }
                if (a.storyAutoReading) {
                    playCurrentParaRef[0].run();
                } else {
                    renderParaRef[0].run();
                }
            }
        });
        bar.addView(nextBtnRef[0], a.btnLp(false));

        final TextView genBtn = a.makeHwBtn("按住定制故事", false, true, null);
        genBtn.setOnTouchListener(new View.OnTouchListener() {
            @Override
            public boolean onTouch(View v, MotionEvent ev) {
                if (ev.getAction() == MotionEvent.ACTION_DOWN) {
                    a.storyAutoReading = false;
                    a.storyPlaybackGeneration++;
                    a.audio.stopPlayback();
                    if (a.wakeEngine != null) a.wakeEngine.pauseForRecordingSync();
                    if (a.audio.startRecording()) {
                        genBtn.setText("说出想听的故事...");
                        statusTv.setText("正在听你想听什么故事（例如：爱吃草莓的小恐龙）...");
                    } else {
                        if (a.wakeEngine != null) a.wakeEngine.setPausedByRecording(false);
                    }
                    return true;
                } else if (ev.getAction() == MotionEvent.ACTION_UP || ev.getAction() == MotionEvent.ACTION_CANCEL) {
                    genBtn.setText("AI 创作中...");
                    statusTv.setText("AI 故事大王正在为你创作并标注拼音，请稍等几秒...");
                    final File wav = a.audio.stopRecording();
                    if (a.wakeEngine != null) a.wakeEngine.setPausedByRecording(false);
                    a.bg.execute(new Runnable() {
                        @Override
                        public void run() {
                            try {
                                final JSONObject created = connection.generateStoryVoice(wav, "custom");
                                final JSONArray generatedLibrary = connection.getStories("");
                                a.ui.post(new Runnable() {
                                    @Override
                                    public void run() {
                                        if (!a.isPageCurrent(generation, profile)) return;
                                        genBtn.setText("按住定制故事");
                                        a.storiesList = generatedLibrary;
                                        a.selectStoryItem(created);
                                        playCurrentParaRef[0].run();
                                    }
                                });
                            } catch (final Exception e) {
                                a.ui.post(new Runnable() {
                                    @Override
                                    public void run() {
                                        if (!a.isPageCurrent(generation, profile)) return;
                                        genBtn.setText("按住定制故事");
                                        statusTv.setText("创作失败：" + e.getMessage());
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
        bar.addView(genBtn, a.btnLp(false));
        body.addView(bar);

        if (directStory != null) {
            a.selectStoryItem(directStory);
            renderParaRef[0].run();
            if (autoPlayDirect) playCurrentParaRef[0].run();
            else statusTv.setText("已接上第 " + (a.storyParaIdx + 1) + " 段，点「开始朗读」继续。");
            a.bg.execute(new Runnable() { @Override public void run() {
                try {
                    final JSONArray library = connection.getStories("");
                    a.ui.post(new Runnable() { @Override public void run() { if (a.isPageCurrent(generation, profile)) a.storiesList = library; } });
                } catch (Exception ignored) { }
            } });
            return;
        }

        if (autoGenTopic != null && !autoGenTopic.isEmpty()) {
            statusTv.setText("AI 故事大王正在现编故事并自动标注拼音...");
            a.bg.execute(new Runnable() {
                @Override
                public void run() {
                    try {
                        final JSONObject created = connection.generateStoryText(autoGenTopic, "custom");
                        final JSONArray generatedLibrary = connection.getStories("");
                        a.ui.post(new Runnable() {
                            @Override
                            public void run() {
                                if (!a.isPageCurrent(generation, profile)) return;
                                a.storiesList = generatedLibrary;
                                a.selectStoryItem(created);
                                playCurrentParaRef[0].run();
                            }
                        });
                    } catch (final Exception e) {
                        a.ui.post(new Runnable() {
                            @Override public void run() { if (a.isPageCurrent(generation, profile)) statusTv.setText("生成失败：" + e.getMessage()); }
                        });
                    }
                }
            });
            return;
        }

        statusTv.setText("正在加载注音故事库...");
        a.bg.execute(new Runnable() {
            @Override
            public void run() {
                try {
                    JSONArray library = connection.getStories(initialCat);
                    if (library.length() == 0 && initialCat != null && !initialCat.isEmpty()) library = connection.getStories("");
                    final JSONArray loadedStories = library;
                    a.ui.post(new Runnable() {
                        @Override
                        public void run() {
                            if (!a.isPageCurrent(generation, profile)) return;
                            a.storiesList = loadedStories;
                            if (a.storiesList.length() > 0) {
                                JSONObject selected = a.storiesList.optJSONObject(0);
                                StudyProgressStore.Session last = a.currentProgress().latest("story");
                                if (last != null) for (int i = 0; i < a.storiesList.length(); i++) {
                                    JSONObject candidate = a.storiesList.optJSONObject(i);
                                    if (candidate != null && candidate.optLong("id") == last.sourceId) selected = candidate;
                                }
                                a.selectStoryItem(selected);
                                renderParaRef[0].run();
                                if (initialCat != null && !initialCat.isEmpty()) {
                                    playCurrentParaRef[0].run();
                                } else {
                                    statusTv.setText("共 " + a.storiesList.length() + " 个注音故事 · 点「开始朗读」或「选故事」");
                                }
                            } else {
                                statusTv.setText("暂无故事，按住右下角按钮让 AI 现编一个吧！");
                            }
                        }
                    });
                } catch (final Exception e) {
                    a.ui.post(new Runnable() {
                        @Override public void run() {
                            if (!a.isPageCurrent(generation, profile)) return;
                            StudyProgressStore.Session saved = a.currentProgress().latest("story");
                            if (saved != null) {
                                try { a.selectStoryItem(new JSONObject(saved.data)); renderParaRef[0].run(); statusTv.setText("已恢复上次阅读，当前网络暂不可用。"); return; } catch (Exception ignored) { }
                            }
                            statusTv.setText("加载失败：" + e.getMessage());
                        }
                    });
                }
            }
        });
    }

    static void showPickerDialog(final MainActivity a, final Runnable renderPara, final Runnable playCurrent) {
        if (a.storiesList.length() == 0) {
            a.toast("正在加载故事列表...");
            return;
        }
        final String[] names = new String[a.storiesList.length()];
        for (int i = 0; i < a.storiesList.length(); i++) {
            JSONObject s = a.storiesList.optJSONObject(i);
            String cat = s != null ? s.optString("category", "") : "";
            String tag = "bedtime".equals(cat) ? "[睡前] " : ("idiom".equals(cat) ? "[成语] " : ("science".equals(cat) ? "[科普] " : "[AI] "));
            names[i] = tag + (s != null ? s.optString("title", "") : "");
        }
        new AlertDialog.Builder(a)
                .setTitle("选择想听的注音故事")
                .setItems(names, new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface dialog, int which) {
                        a.storyAutoReading = false;
                        a.audio.stopPlayback();
                        a.storyPlaybackGeneration++;
                        a.selectStoryItem(a.storiesList.optJSONObject(which));
                        renderPara.run();
                        playCurrent.run();
                    }
                })
                .setNegativeButton("取消", null)
                .show();
    }
}
