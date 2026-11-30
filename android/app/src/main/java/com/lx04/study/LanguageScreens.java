package com.lx04.study;

import android.graphics.Typeface;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import com.lx04.study.views.EnglishLineView;
import com.lx04.study.views.PinyinStoryView;
import com.lx04.study.views.TianzigeView;
import com.lx04.study.views.PageTileView;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;

/**
 * English word cards, Chinese hub/foundation lessons, and Tianzige dictation screens.
 */
final class LanguageScreens {
    private LanguageScreens() {}

    static void showEnglish(final MainActivity a, final long listId) {
        final ApiClient textbookConnection = a.pendingEnglishProfile; a.pendingEnglishProfile = null;
        final long taskId = a.activeTodoId; a.activeTodoId = -1;
        a.enItems = new JSONArray(); a.enIdx = 0;
        a.currentPage = "en";
        final LinearLayout page = a.makeSubPage(textbookConnection == null ? "英语 · 四线格词卡"
                : "英语教材 · " + GradeProfile.shortLabel(textbookConnection.getLocalSchoolGrade()) + ("second".equals(textbookConnection.getLocalSemester()) ? "下册" : "上册"), "加载中");
        if (textbookConnection != null) {
            a.activeScopedConnection = textbookConnection;
            a.activeScopedProgress = a.getTextbookProgress(textbookConnection);
        }
        final long generation = a.pageGeneration; final String profile = a.currentProfileKey();
        final ApiClient connection = textbookConnection != null ? textbookConnection.snapshot() : a.api.snapshot();
        final TextView[] next = new TextView[1];
        LinearLayout head = (LinearLayout) page.getChildAt(0);
        final TextView metaTv = (TextView) head.getChildAt(2);
        if (a.schoolGrade >= 1) {
            TextView bookSwitch = a.makeText("我的教材 ›", 13.5f, Theme.accent(), true);
            bookSwitch.setPadding(a.dp(10), a.dp(4), a.dp(10), a.dp(4));
            bookSwitch.setBackground(Theme.box(a, Theme.paperCard(), Theme.accent(), 1f, 4f));
            LinearLayout.LayoutParams bsLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            bsLp.leftMargin = a.dp(8);
            bookSwitch.setOnClickListener(v -> a.showTextbooks(() -> {
                a.activeTodoId = taskId;
                a.pendingEnglishProfile = textbookConnection;
                showEnglish(a, listId);
            }));
            head.addView(bookSwitch, bsLp);
        }
        LinearLayout body = (LinearLayout) page.getChildAt(2);

        final EnglishLineView lineView = new EnglishLineView(a);
        body.addView(lineView, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, a.dp(100)));

        final TextView phTv = a.makeText("", 16f, Theme.ink2(), false);
        phTv.setGravity(Gravity.CENTER);
        phTv.setTypeface(Typeface.MONOSPACE);
        body.addView(phTv);

        final TextView meanTv = a.makeText("", 20f, Theme.ink(), true);
        meanTv.setGravity(Gravity.CENTER);
        meanTv.setPadding(0, a.dp(2), 0, a.dp(2));
        body.addView(meanTv);

        final TextView exTv = a.makeText("", 15.5f, Theme.ink2(), false);
        exTv.setGravity(Gravity.CENTER);
        body.addView(exTv, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        final Runnable renderCard = new Runnable() {
            @Override
            public void run() {
                if (a.enItems.length() == 0) {
                    lineView.setWord(""); phTv.setText(""); exTv.setText("");
                    meanTv.setText("当前年级和学期暂无可用词卡");
                    metaTv.setText("0 / 0");
                    if (next[0] != null) next[0].setEnabled(false);
                    return;
                }
                if (a.enIdx >= a.enItems.length()) { a.finishLesson(taskId, a.enTitle); return; }
                if (next[0] != null) next[0].setText(a.enIdx + 1 >= a.enItems.length() ? (taskId > 0 ? "完成任务" : "完成本轮") : "下一个词");
                JSONObject it = a.enItems.optJSONObject(a.enIdx);
                if (it == null) return;
                lineView.setWord(it.optString("word"));
                phTv.setText(it.optString("phonetic"));
                meanTv.setText(it.optString("meaning"));
                exTv.setText(it.optString("example"));
                metaTv.setText((a.enIdx + 1) + " / " + a.enItems.length());
            }
        };

        LinearLayout bar = a.makeBtnBar();
        bar.addView(a.makeHwBtn("标准发音", false, false, new Runnable() {
            @Override
            public void run() {
                JSONObject it = a.enItems.optJSONObject(a.enIdx);
                if (it != null) {
                    String speak = it.optString("word") + ". " + it.optString("example");
                    a.audio.playUrl(a.api.ttsUrl(speak, "en"), null);
                }
            }
        }), a.btnLp(true));

        final TextView followBtn = a.makeHwBtn("按住跟读", true, false, null);
        followBtn.setOnTouchListener(new View.OnTouchListener() {
            @Override
            public boolean onTouch(View v, MotionEvent ev) {
                if (ev.getAction() == MotionEvent.ACTION_DOWN) {
                    if (a.wakeEngine != null) a.wakeEngine.pauseForRecordingSync();
                    if (a.audio.startRecording()) {
                        followBtn.setText("正在听跟读...");
                    } else {
                        if (a.wakeEngine != null) a.wakeEngine.setPausedByRecording(false);
                    }
                    return true;
                } else if (ev.getAction() == MotionEvent.ACTION_UP || ev.getAction() == MotionEvent.ACTION_CANCEL) {
                    followBtn.setText("评测中...");
                    final File wav = a.audio.stopRecording();
                    if (a.wakeEngine != null) a.wakeEngine.setPausedByRecording(false);
                    JSONObject it = a.enItems.optJSONObject(a.enIdx);
                    final long attempt = a.voiceSessionVersion; final int selectedWord = a.enIdx;
                    final String target = it != null ? it.optString("word") : "";
                    a.bg.execute(new Runnable() {
                        @Override
                        public void run() {
                            try {
                                final JSONObject res = connection.checkEnglishRead(wav, target);
                                a.ui.post(new Runnable() {
                                    @Override
                                    public void run() {
                                        if (!a.isPageCurrent(generation, profile) || attempt != a.voiceSessionVersion || selectedWord != a.enIdx) return;
                                        followBtn.setText("按住跟读");
                                        int score = res.optInt("score", 0);
                                        boolean passed = res.optBoolean("passed", false);
                                        int earned = res.optInt("stars_earned", 0);
                                        String spoken = res.optString("spoken", "");
                                        String fb = res.optString("feedback", "");
                                        exTv.setText((passed ? "✓ " : "") + "跟读 " + score + " 分"
                                                + (spoken.isEmpty() ? "" : "（识别：" + spoken + "）")
                                                + " · " + fb);
                                        if (passed) {
                                            a.audio.playCorrect();
                                        } else {
                                            a.audio.playWrong();
                                        }
                                        if (earned > 0) {
                                            a.starsTotal += earned;
                                            a.refreshHomeIndicators();
                                            if (a.celebrationOverlay != null) {
                                                a.celebrationOverlay.celebrate("英语跟读过关！", target + " · " + score + " 分 · +1 ★");
                                            }
                                        }
                                        a.audio.playUrl(connection.buildFullUrl(res.optString("audio_url")), fb, null);
                                    }
                                });
                            } catch (final Exception e) {
                                a.ui.post(new Runnable() {
                                    @Override
                                    public void run() {
                                        if (!a.isPageCurrent(generation, profile) || attempt != a.voiceSessionVersion || selectedWord != a.enIdx) return;
                                        followBtn.setText("按住跟读");
                                        a.toast(e.getMessage());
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
        bar.addView(followBtn, a.btnLp(false));

        next[0] = a.makeHwBtn("下一个词", false, true, new Runnable() {
            @Override
            public void run() {
                if (a.enItems.length() == 0) return;
                if (!a.isPageCurrent(generation, profile)) return;
                a.enIdx++;
                a.saveLessonCheckpoint(a.enIdx, 0);
                if (a.enIdx >= a.enItems.length()) { a.finishLesson(taskId, a.enTitle); return; }
                renderCard.run();
                JSONObject it = a.enItems.optJSONObject(a.enIdx);
                if (it != null) a.audio.playUrl(a.api.ttsUrl(it.optString("word"), "en"), null);
            }
        });
        bar.addView(next[0], a.btnLp(false));
        body.addView(bar);

        a.loadWordLessonAsync("en", listId, taskId, generation, profile, new MainActivity.WordLessonReady() {
            @Override public void loaded(JSONArray items, String title, int index) {
                a.enItems = items; a.enTitle = title; a.enIdx = index;
                next[0].setEnabled(items.length() > 0);
                renderCard.run();
            }
        });
    }

    static void showChineseHub(final MainActivity a) {
        a.activeTodoId = -1;
        a.currentPage = "cn_hub";
        LinearLayout page = a.makeSubPage("语文", a.gradeLabel);
        LinearLayout header = (LinearLayout) page.getChildAt(0);
        TextView books = a.makeHwBtn("我的教材", false, false, () -> a.showTextbooks(a::showChineseHub));
        LinearLayout.LayoutParams bookSlot = new LinearLayout.LayoutParams(a.dp(96), a.dp(32));
        bookSlot.leftMargin = a.dp(8);
        header.addView(books, bookSlot);

        ScrollView scroll = new ScrollView(a);
        LinearLayout cards = new LinearLayout(a);
        cards.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(cards);
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        body.addView(scroll, new LinearLayout.LayoutParams(-1, -1));

        JSONObject bank = null;
        try { bank = ChineseLearning.readAsset(a); } catch (Exception ignored) { }
        java.util.ArrayList<PageTileView> lessons = new java.util.ArrayList<>();
        for (String module : ChineseLearning.modules(a.schoolGrade)) {
            int count = ChineseLearning.select(bank, a.schoolGrade, a.semester, module).length();
            if (count == 0) continue;
            String title = ChineseLearning.title(module, a.schoolGrade);
            lessons.add(new PageTileView(a, title, count + " 张学习卡", () -> a.showChineseLesson(module)));
        }
        lessons.add(new PageTileView(a, "词语听写", "听完写在纸上",
                () -> showChineseDictation(a, 0, a::showChineseHub)));
        lessons.add(new PageTileView(a, "古诗选读", "听读与遮住背诵", () -> PoemScreen.show(a, a::showChineseHub)));
        for (int i = 0; i < lessons.size(); i += 3) {
            LinearLayout row = new LinearLayout(a);
            LinearLayout.LayoutParams rowLp = new LinearLayout.LayoutParams(-1, -2);
            if (i > 0) rowLp.topMargin = a.dp(11);
            for (int col = 0; col < 3; col++) {
                row.addView(i + col < lessons.size() ? lessons.get(i + col) : new View(a),
                        PageTileView.slot(a, col == 0));
            }
            cards.addView(row, rowLp);
        }
    }

    static void showChineseLesson(final MainActivity a, final String module) {
        if (!ChineseLearning.validModule(module)) return;
        a.activeTodoId = -1; a.currentPage = "cn_" + module;
        final int year = a.schoolGrade; final String term = a.semester;
        final String title = ChineseLearning.title(module, year), kind = ChineseLearning.kind(module);
        final long sourceId = ChineseLearning.sourceId(module);
        final LinearLayout page = a.makeSubPage(title, "加载中", a::showChineseHub);
        final long generation = a.pageGeneration; final String profile = a.currentProfileKey(); final ApiClient connection = a.api.snapshot();
        final StudyProgressStore store = a.currentProgress(); final StudyProgressStore.Session saved = store.load(kind, sourceId, -1);
        LinearLayout head = (LinearLayout) page.getChildAt(0); final TextView meta = (TextView) head.getChildAt(2);
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        final ScrollView scroll = new ScrollView(a); final LinearLayout content = new LinearLayout(a); content.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(content); body.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1));
        final JSONArray[] items = {new JSONArray()}; final int[] index = {0};
        final TextView[] previous = new TextView[1], speak = new TextView[1], exampleSpeak = new TextView[1], next = new TextView[1];
        final Runnable save = new Runnable() { @Override public void run() {
            if (items[0].length() > 0) a.activeSession = store.save(kind, sourceId, -1, title + " · " + a.gradeLabel, index[0], items[0].length(), items[0].toString(), 0);
        } };
        final Runnable[] render = new Runnable[1];
        render[0] = new Runnable() { @Override public void run() {
            if (!a.isPageCurrent(generation, profile)) return;
            content.removeAllViews();
            if (items[0].length() == 0) {
                meta.setText("0 / 0"); content.addView(a.makeText("当前年级和学期暂无这类基础卡片。请返回选择其他内容。", 18f, Theme.ink2(), false));
                previous[0].setEnabled(false); speak[0].setEnabled(false); if (exampleSpeak[0] != null) exampleSpeak[0].setEnabled(false); next[0].setEnabled(false); return;
            }
            if (index[0] >= items[0].length()) { a.finishLesson(-1, title, "本组浏览完成 · 共 " + items[0].length() + " 张卡片，可再读一遍巩固"); return; }
            JSONObject item = items[0].optJSONObject(index[0]); if (item == null) return;
            meta.setText((index[0] + 1) + " / " + items[0].length());
            String initialAudio = ChineseLearning.initialAudio(item);
            previous[0].setEnabled(index[0] > 0);
            speak[0].setEnabled(!initialAudio.isEmpty() || !ChineseLearning.speech(item).isEmpty());
            speak[0].setText(!initialAudio.isEmpty() ? "听声母" : ("pinyin".equals(module) ? "听示例" : "听一听"));
            if (exampleSpeak[0] != null) {
                exampleSpeak[0].setVisibility(initialAudio.isEmpty() ? View.GONE : View.VISIBLE);
                exampleSpeak[0].setEnabled(!ChineseLearning.speech(item).isEmpty());
            }
            next[0].setEnabled(true);
            next[0].setText(index[0] + 1 == items[0].length() ? "读完本组" : "下一张");
            TextView caption = a.makeText(item.optString("title", title), 14f, Theme.ink2(), true); caption.setPadding(0, a.dp(4), 0, a.dp(5)); content.addView(caption);
            String display = item.optString("display"), py = item.optString("pinyin");
            if ("pinyin".equals(module)) {
                TextView letters = a.makeText(display, 46f, Theme.ink(), true); letters.setGravity(Gravity.CENTER); content.addView(letters);
                String ex = item.optString("example"), exPy = item.optString("example_pinyin");
                TextView example = a.makeText("读音示例：" + ex + (exPy.isEmpty() ? "" : "  " + exPy), 23f, Theme.accent(), true); example.setGravity(Gravity.CENTER); content.addView(example);
            } else if (("characters".equals(module) || "words".equals(module)) && display.length() <= 6) {
                TianzigeView grid = new TianzigeView(a); grid.setContent(display, py, true); content.addView(grid, new LinearLayout.LayoutParams(-1, a.dp(150)));
                int strokes = item.optInt("stroke_count", 0); if (strokes > 0) content.addView(a.makeText("笔画数：" + strokes, 14f, Theme.ink2(), false));
            } else {
                PinyinStoryView paragraph = new PinyinStoryView(a); paragraph.setShowPinyin(year <= 2); paragraph.setRubyTokens(ChineseLearning.ruby(display, py), display); content.addView(paragraph, new LinearLayout.LayoutParams(-1, -2));
            }
            TextView note = a.makeText(item.optString("note", ""), 16f, Theme.ink2(), false); note.setPadding(0, a.dp(6), 0, a.dp(8)); content.addView(note);
            final String answer = item.optString("answer", ""); String prompt = item.optString("prompt", "");
            if (!prompt.isEmpty()) {
                content.addView(a.makeText("想一想：" + prompt, 16f, Theme.ink(), true));
                final TextView feedback = a.makeText("读完再想一想，也可点选答案核对。", 14f, Theme.ink2(), false);
                JSONArray choices = item.optJSONArray("choices");
                if (choices != null) for (int i = 0; i < choices.length(); i++) {
                    final String choice = choices.optString(i);
                    TextView option = a.makeHwBtn(choice, false, false, new Runnable() { @Override public void run() {
                        boolean ok = choice.equals(answer);
                        if (ok) a.audio.playCorrect(); else a.audio.playWrong();
                        feedback.setText(ok ? "答对了，再读一遍记得更牢。" : "再读一读原文。参考答案：" + answer);
                    } });
                    content.addView(option, new LinearLayout.LayoutParams(-1, a.dp(48)));
                }
                content.addView(feedback);
            }
            save.run(); scroll.scrollTo(0, 0);
        } };
        LinearLayout bar = a.makeBtnBar();
        previous[0] = a.makeHwBtn("上一张", false, false, new Runnable() { @Override public void run() { if (index[0] > 0) { a.audio.stopSpeechPlayback(); index[0]--; render[0].run(); } } });
        speak[0] = a.makeHwBtn("pinyin".equals(module) ? "听示例" : "听一听", true, false, new Runnable() { @Override public void run() {
            if (!a.isPageCurrent(generation, profile)) return;
            JSONObject item = items[0].optJSONObject(index[0]);
            String asset = ChineseLearning.initialAudio(item);
            if (!asset.isEmpty()) {
                a.audio.playAsset(asset, "声母 " + item.optString("display") + " 呼读", null);
                return;
            }
            String text = ChineseLearning.speech(item); if (!text.isEmpty()) a.audio.playUrl(connection.ttsUrl(text, "zh"), text, null);
        } });
        if ("pinyin".equals(module)) {
            exampleSpeak[0] = a.makeHwBtn("听例字", false, false, new Runnable() { @Override public void run() {
                if (!a.isPageCurrent(generation, profile)) return;
                String text = ChineseLearning.speech(items[0].optJSONObject(index[0])); if (!text.isEmpty()) a.audio.playUrl(connection.ttsUrl(text, "zh"), text, null);
            } });
        }
        next[0] = a.makeHwBtn("下一张", false, false, new Runnable() { @Override public void run() {
            if (!a.isPageCurrent(generation, profile) || items[0].length() == 0) return;
            a.audio.stopSpeechPlayback(); index[0]++; save.run(); render[0].run();
        } });
        bar.addView(previous[0], a.btnLp(true)); bar.addView(speak[0], a.btnLp(false));
        if (exampleSpeak[0] != null) bar.addView(exampleSpeak[0], a.btnLp(false));
        bar.addView(next[0], a.btnLp(false)); body.addView(bar);
        previous[0].setEnabled(false); speak[0].setEnabled(false); if (exampleSpeak[0] != null) exampleSpeak[0].setEnabled(false); next[0].setEnabled(false);
        a.bg.execute(new Runnable() { @Override public void run() {
            JSONArray loaded = null; int at = 0;
            if (saved != null) try { loaded = new JSONArray(saved.data); at = saved.index; } catch (Exception ignored) { }
            if (loaded == null) {
                loaded = ChineseLearning.local(a, year, term, module);
                if (a.serverOnline) try {
                    JSONObject remote = connection.getChineseCurriculum(module);
                    JSONArray fresh = ChineseLearning.select(remote, year, term, module);
                    if (fresh.length() > 0) loaded = fresh;
                } catch (Exception ignored) { }
            }
            final JSONArray ready = loaded; final int resume = at;
            a.ui.post(new Runnable() { @Override public void run() {
                if (!a.isPageCurrent(generation, profile)) return;
                items[0] = ready == null ? new JSONArray() : ready; index[0] = Math.min(resume, items[0].length()); render[0].run();
            } });
        } });
    }

    static void showChineseDictation(final MainActivity a, final long listId) {
        showChineseDictation(a, listId, null);
    }

    private static void showChineseDictation(final MainActivity a, final long listId, Runnable onExit) {
        final ApiClient textbookConnection = a.pendingChineseProfile; a.pendingChineseProfile = null;
        final long taskId = a.activeTodoId; a.activeTodoId = -1;
        a.cnItems = new JSONArray(); a.cnIdx = 0;
        a.currentPage = "cn";
        String title = textbookConnection == null ? "词语听写"
                : "教材听写 · " + GradeProfile.shortLabel(textbookConnection.getLocalSchoolGrade()) + ("second".equals(textbookConnection.getLocalSemester()) ? "下册" : "上册");
        final LinearLayout page = onExit == null ? a.makeSubPage(title, "加载中") : a.makeSubPage(title, "加载中", onExit);
        if (textbookConnection != null) {
            a.activeScopedConnection = textbookConnection;
            a.activeScopedProgress = a.getTextbookProgress(textbookConnection);
        }
        final long generation = a.pageGeneration; final String profile = a.currentProfileKey();
        final ApiClient mistakeConnection = textbookConnection != null ? textbookConnection.snapshot() : a.api.snapshot();
        final String mistakeGrade = a.gradeLevel;
        final int[] wrongCount = {0};
        final java.util.HashSet<Integer> markedWrong = new java.util.HashSet<Integer>();
        final TextView[] next = new TextView[1];
        final TextView[] wrongBtn = new TextView[1];
        final boolean[] autoMode = {false};
        final int[] intervalSec = {12};
        final int[] countdown = {0};
        final long[] autoToken = {0};
        final Runnable[] pendingTick = {null};
        LinearLayout head = (LinearLayout) page.getChildAt(0);
        final TextView metaTv = (TextView) head.getChildAt(2);

        final TextView autoBtn = a.makeText("自动报词", 13f, Theme.ink(), true);
        autoBtn.setPadding(a.dp(9), a.dp(4), a.dp(9), a.dp(4));
        autoBtn.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), 1f, 4f));
        LinearLayout.LayoutParams abLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        abLp.leftMargin = a.dp(8);
        head.addView(autoBtn, abLp);

        final TextView intervalBtn = a.makeText("12秒", 12.5f, Theme.ink2(), true);
        intervalBtn.setPadding(a.dp(8), a.dp(4), a.dp(8), a.dp(4));
        intervalBtn.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), 1f, 4f));
        LinearLayout.LayoutParams ivLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        ivLp.leftMargin = a.dp(5);
        head.addView(intervalBtn, ivLp);

        TextView poemSwitch = a.makeText("古诗 ›", 13f, Theme.accent(), true);
        poemSwitch.setPadding(a.dp(9), a.dp(4), a.dp(9), a.dp(4));
        poemSwitch.setBackground(Theme.box(a, Theme.paperCard(), Theme.accent(), 1f, 4f));
        LinearLayout.LayoutParams psLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        psLp.leftMargin = a.dp(6);
        head.addView(poemSwitch, psLp);
        LinearLayout body = (LinearLayout) page.getChildAt(2);

        final TianzigeView tz = new TianzigeView(a);
        tz.setContent("", "", false);
        body.addView(tz, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        final TextView noteTv = a.makeText("点「遮住汉字」进入纯语音听写，或点右上角「自动报词」解放双手", 15f, Theme.ink2(), false);
        noteTv.setGravity(Gravity.CENTER);
        noteTv.setPadding(0, a.dp(4), 0, a.dp(6));
        body.addView(noteTv);

        final Runnable cancelAutoPending = new Runnable() {
            @Override public void run() {
                autoToken[0]++;
                if (pendingTick[0] != null) {
                    a.ui.removeCallbacks(pendingTick[0]);
                    pendingTick[0] = null;
                }
            }
        };
        final Runnable updateAutoButton = new Runnable() {
            @Override public void run() {
                autoBtn.setText(autoMode[0] ? "⏸ 暂停自动" : "自动报词");
                autoBtn.setTextColor(autoMode[0] ? 0xFFFCF9F2 : Theme.ink());
                autoBtn.setBackground(Theme.box(a, autoMode[0] ? Theme.accent() : Theme.paperCard(),
                        autoMode[0] ? Theme.accent() : Theme.rule(), 1f, 4f));
            }
        };
        final Runnable stopAuto = new Runnable() {
            @Override public void run() {
                autoMode[0] = false;
                cancelAutoPending.run();
                updateAutoButton.run();
            }
        };

        Runnable leave = a.pageBack();
        a.setPageBack(() -> { stopAuto.run(); leave.run(); });
        poemSwitch.setOnClickListener(v -> {
            stopAuto.run();
            PoemScreen.show(a, () -> {
                a.activeTodoId = taskId;
                a.pendingChineseProfile = textbookConnection;
                showChineseDictation(a, listId, leave);
            });
        });
        intervalBtn.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                intervalSec[0] = intervalSec[0] == 8 ? 12 : (intervalSec[0] == 12 ? 15 : 8);
                intervalBtn.setText(intervalSec[0] + "秒");
                a.toast("自动报词间隔已设为每词 " + intervalSec[0] + " 秒");
            }
        });

        final Runnable renderItem = new Runnable() {
            @Override
            public void run() {
                if (a.cnItems.length() == 0) {
                    metaTv.setText("0 / 0"); tz.setContent("", "", false);
                    noteTv.setText("当前年级暂无可用听写内容，请返回语文基础学习，或请家长核对词表。");
                    if (next[0] != null) next[0].setEnabled(false);
                    return;
                }
                if (a.cnIdx >= a.cnItems.length()) {
                    stopAuto.run();
                    String summary = wrongCount[0] > 0
                            ? ("本轮听写完成 · 记入错字 " + wrongCount[0] + " 个，可在错题本复习")
                            : "本轮听写完成 · 全部掌握！";
                    a.finishLesson(taskId, a.cnTitle, summary);
                    return;
                }
                if (next[0] != null) next[0].setText(a.cnIdx + 1 >= a.cnItems.length() ? (taskId > 0 ? "完成任务" : "完成本轮") : "下一个词");
                JSONObject it = a.cnItems.optJSONObject(a.cnIdx);
                if (it == null) return;
                boolean showPy = textbookConnection != null ? textbookConnection.getLocalSchoolGrade() <= 6 : !"junior".equals(a.gradeLevel);
                tz.setContent(it.optString("word"), it.optString("pinyin"), showPy);
                boolean alreadyMarked = markedWrong.contains(a.cnIdx);
                if (wrongBtn[0] != null) {
                    wrongBtn[0].setEnabled(!alreadyMarked);
                    wrongBtn[0].setText(alreadyMarked ? "已记错字" : "写错了");
                }
                if (!autoMode[0]) {
                    noteTv.setText(tz.isMasked() ? "听写遮罩已开启 · 请在纸上写出听到的词语" : (alreadyMarked ? "已记入错题本，稍后可在错题本复习" : it.optString("note", "")));
                }
                metaTv.setText((a.cnIdx + 1) + " / " + a.cnItems.length());
            }
        };

        final Runnable[] runAutoWord = new Runnable[1];
        runAutoWord[0] = new Runnable() {
            @Override public void run() {
                if (!autoMode[0] || !a.isPageCurrent(generation, profile) || a.cnItems.length() == 0 || a.cnIdx >= a.cnItems.length()) {
                    stopAuto.run();
                    return;
                }
                cancelAutoPending.run();
                final long myToken = autoToken[0];
                final int myIdx = a.cnIdx;
                if (!tz.isMasked()) {
                    tz.setMasked(true);
                    a.saveLessonCheckpoint(a.cnIdx, 1);
                }
                renderItem.run();
                JSONObject it = a.cnItems.optJSONObject(myIdx);
                if (it == null) { stopAuto.run(); return; }
                String w = it.optString("word");
                noteTv.setText("自动报词中 · 正在报读第 " + (myIdx + 1) + " 个词，请认真书写…");
                String speak = "第" + (myIdx + 1) + "个词，" + w + "。再读一遍，" + w + "。";
                a.audio.playUrl(a.api.ttsUrl(speak, "zh"), new AudioHelper.PlayCallback() {
                    @Override public void onState(boolean playing, String error) {
                        if (playing) return;
                        a.ui.post(new Runnable() {
                            @Override public void run() {
                                if (!autoMode[0] || myToken != autoToken[0] || myIdx != a.cnIdx || !a.isPageCurrent(generation, profile)) return;
                                countdown[0] = intervalSec[0];
                                pendingTick[0] = new Runnable() {
                                    @Override public void run() {
                                        if (!autoMode[0] || myToken != autoToken[0] || myIdx != a.cnIdx || !a.isPageCurrent(generation, profile)) return;
                                        if (countdown[0] <= 0) {
                                            pendingTick[0] = null;
                                            a.cnIdx++;
                                            a.saveLessonCheckpoint(a.cnIdx, tz.isMasked() ? 1 : 0);
                                            if (a.cnIdx >= a.cnItems.length()) {
                                                stopAuto.run();
                                                String summary = wrongCount[0] > 0
                                                        ? ("本轮听写完成 · 记入错字 " + wrongCount[0] + " 个，可在错题本复习")
                                                        : "本轮听写完成 · 全部掌握！";
                                                a.finishLesson(taskId, a.cnTitle, summary);
                                                return;
                                            }
                                            runAutoWord[0].run();
                                            return;
                                        }
                                        noteTv.setText("自动报词中 · 书写倒计时 " + countdown[0] + " 秒（点右上角可暂停）");
                                        countdown[0]--;
                                        a.ui.postDelayed(this, 1000L);
                                    }
                                };
                                a.ui.post(pendingTick[0]);
                            }
                        });
                    }
                });
            }
        };

        autoBtn.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                if (!a.isPageCurrent(generation, profile)) return;
                if (autoMode[0]) {
                    stopAuto.run();
                    a.audio.stopSpeechPlayback();
                    renderItem.run();
                    a.toast("已暂停自动报词");
                } else {
                    if (a.cnItems.length() == 0 || a.cnIdx >= a.cnItems.length()) {
                        a.toast("当前没有可听写的词语");
                        return;
                    }
                    autoMode[0] = true;
                    updateAutoButton.run();
                    runAutoWord[0].run();
                }
            }
        });

        LinearLayout bar = a.makeBtnBar();
        bar.addView(a.makeHwBtn("遮住/显示", false, false, new Runnable() {
            @Override
            public void run() {
                tz.setMasked(!tz.isMasked());
                a.saveLessonCheckpoint(a.cnIdx, tz.isMasked() ? 1 : 0);
                renderItem.run();
            }
        }), a.btnLp(true));

        bar.addView(a.makeHwBtn("报读两遍", true, false, new Runnable() {
            @Override
            public void run() {
                if (autoMode[0]) {
                    runAutoWord[0].run();
                    return;
                }
                JSONObject it = a.cnItems.optJSONObject(a.cnIdx);
                if (it != null) {
                    String w = it.optString("word");
                    String speak = "请听写，" + w + "。再读一遍，" + w + "。";
                    a.audio.playUrl(a.api.ttsUrl(speak, "zh"), null);
                }
            }
        }), a.btnLp(false));

        wrongBtn[0] = a.makeHwBtn("写错了", false, false, new Runnable() {
            @Override
            public void run() {
                if (a.cnItems.length() == 0 || !a.isPageCurrent(generation, profile)) return;
                if (autoMode[0]) stopAuto.run();
                final int idx = a.cnIdx;
                if (markedWrong.contains(idx)) return;
                final JSONObject it = a.cnItems.optJSONObject(idx);
                if (it == null) return;
                final String w = it.optString("word", "").trim();
                if (w.isEmpty()) return;
                final String py = it.optString("pinyin", "").trim();
                markedWrong.add(idx);
                wrongCount[0]++;
                if (tz.isMasked()) tz.setMasked(false);
                a.audio.playWrong();
                renderItem.run();
                a.toast("已记入错题本：「" + w + "」");
                final String qText = "听写词语：" + w + (py.isEmpty() ? "" : "（" + py + "）");
                a.bg.execute(new Runnable() {
                    @Override public void run() {
                        mistakeConnection.addMistake("chinese", mistakeGrade, qText, "听写未写对", w);
                    }
                });
            }
        });
        bar.addView(wrongBtn[0], a.btnLp(false));

        next[0] = a.makeHwBtn("下一个词", false, true, new Runnable() {
            @Override
            public void run() {
                if (a.cnItems.length() == 0) return;
                if (!a.isPageCurrent(generation, profile)) return;
                cancelAutoPending.run();
                a.cnIdx++;
                a.saveLessonCheckpoint(a.cnIdx, tz.isMasked() ? 1 : 0);
                if (a.cnIdx >= a.cnItems.length()) {
                    stopAuto.run();
                    String summary = wrongCount[0] > 0
                            ? ("本轮听写完成 · 记入错字 " + wrongCount[0] + " 个，可在错题本复习")
                            : "本轮听写完成 · 全部掌握！";
                    a.finishLesson(taskId, a.cnTitle, summary);
                    return;
                }
                if (autoMode[0]) {
                    runAutoWord[0].run();
                    return;
                }
                renderItem.run();
                JSONObject it = a.cnItems.optJSONObject(a.cnIdx);
                if (it != null) {
                    String w = it.optString("word");
                    a.audio.playUrl(a.api.ttsUrl("下一个词，" + w + "。" + w, "zh"), null);
                }
            }
        });
        bar.addView(next[0], a.btnLp(false));
        body.addView(bar);

        a.loadWordLessonAsync("cn", listId, taskId, generation, profile, new MainActivity.WordLessonReady() {
            @Override public void loaded(JSONArray items, String title, int index) {
                a.cnItems = items; a.cnTitle = title; a.cnIdx = index;
                if (a.activeSession != null) tz.setMasked(a.activeSession.score > 0);
                next[0].setEnabled(items.length() > 0);
                renderItem.run();
            }
        });
    }
}
