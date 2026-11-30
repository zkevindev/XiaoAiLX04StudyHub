package com.lx04.study;

import android.text.TextUtils;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import com.lx04.study.views.ScratchPadView;

import org.json.JSONArray;
import org.json.JSONObject;

/**
 * Graded and AI-generated math quiz screen.
 */
final class MathScreen {
    private MathScreen() {}

    static void show(final MainActivity a, final int requestedCount, final String requestedDifficulty,
                     final boolean aiMode, final boolean forceFresh) {
        final int count = Math.max(1, Math.min(30, requestedCount));
        final String difficulty = MathPractice.normalizeDifficulty(requestedDifficulty);
        final int requestedSchoolGrade = a.schoolGrade; final String requestedSemester = a.semester;
        final long taskId = a.activeTodoId; a.activeTodoId = -1;
        final long sourceId = MathPractice.sourceId(count, difficulty, aiMode);
        final String lessonTitle = MathPractice.lessonTitle(difficulty, aiMode);
        a.mathItems = new JSONArray(); a.mathSession = null; a.mathIdx = 0; a.mathStreak = 0; a.mathAiMode = aiMode;
        a.currentPage = "math";
        final LinearLayout page = a.makeSubPage("数学口算", aiMode ? "AI 出题中" : "加载中");
        final long generation = a.pageGeneration; final String profile = a.currentProfileKey();
        final ApiClient connection = a.api.snapshot(); final String grade = a.gradeLevel;
        final boolean useServer = a.serverOnline;
        final StudyProgressStore store = a.currentProgress();
        final StudyProgressStore.Session saved = forceFresh ? null : store.load("math", sourceId, taskId);
        LinearLayout head = (LinearLayout) page.getChildAt(0);
        final TextView meta = (TextView) head.getChildAt(2);
        final boolean[] padOpen = {false};
        final TextView padToggle = a.makeText("草稿板", 13.5f, Theme.ink(), true);
        padToggle.setPadding(a.dp(10), a.dp(4), a.dp(10), a.dp(4));
        padToggle.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), 1f, 4f));
        LinearLayout.LayoutParams padToggleLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        padToggleLp.leftMargin = a.dp(8);
        head.addView(padToggle, padToggleLp);
        TextView mistakes = a.makeText("错题本", 13.5f, Theme.accent(), true);
        mistakes.setPadding(a.dp(10), a.dp(5), a.dp(10), a.dp(5));
        mistakes.setOnClickListener(v -> {
            Runnable onExit = a.pageBack();
            a.showMistakesPage();
            a.setPageBack(() -> {
                a.activeTodoId = taskId;
                a.showMathPage(count, difficulty, aiMode, false);
                a.setPageBack(onExit);
            });
        });
        head.addView(mistakes);
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        body.setPadding(a.dp(14), a.dp(5), a.dp(14), a.dp(5));
        body.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));

        final boolean[] advancing = {false};
        TextView roundInfo = a.makeText((aiMode ? "AI 出题" : "常规题") + " · "
                + MathPractice.difficultyLabel(difficulty) + "难度", 13.5f, Theme.ink2(), true);
        roundInfo.setGravity(Gravity.CENTER_VERTICAL);
        body.addView(roundInfo, new LinearLayout.LayoutParams(-1, a.dp(28)));
        LinearLayout split = new LinearLayout(a);
        split.setOrientation(LinearLayout.HORIZONTAL);
        ScrollView questionScroll = new ScrollView(a); questionScroll.setFillViewport(true);
        LinearLayout center = new LinearLayout(a); center.setOrientation(LinearLayout.VERTICAL); center.setGravity(Gravity.CENTER);
        questionScroll.addView(center, new ScrollView.LayoutParams(-1, -2));
        split.addView(questionScroll, new LinearLayout.LayoutParams(0, -1, 1f));

        final LinearLayout padPanel = new LinearLayout(a);
        padPanel.setOrientation(LinearLayout.VERTICAL);
        padPanel.setBackground(Theme.box(a, 0xFFFFFDF7, Theme.rule(), 1f, 6f));
        padPanel.setPadding(a.dp(4), a.dp(3), a.dp(4), a.dp(4));
        padPanel.setVisibility(View.GONE);
        LinearLayout padHead = new LinearLayout(a);
        padHead.setOrientation(LinearLayout.HORIZONTAL);
        padHead.setGravity(Gravity.CENTER_VERTICAL);
        padHead.addView(a.makeText("竖式草稿", 12f, Theme.ink2(), true), new LinearLayout.LayoutParams(0, -2, 1f));
        final ScratchPadView scratchPad = new ScratchPadView(a);
        TextView undoBtn = a.makeText("撤销", 12f, Theme.ink2(), true);
        undoBtn.setPadding(a.dp(8), a.dp(3), a.dp(8), a.dp(3));
        undoBtn.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), 1f, 4f));
        undoBtn.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { scratchPad.undo(); } });
        padHead.addView(undoBtn);
        TextView clearBtn = a.makeText("清空", 12f, Theme.accent(), true);
        clearBtn.setPadding(a.dp(8), a.dp(3), a.dp(8), a.dp(3));
        clearBtn.setBackground(Theme.box(a, Theme.paperCard(), Theme.accent(), 1f, 4f));
        clearBtn.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { scratchPad.clear(); } });
        LinearLayout.LayoutParams clrLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        clrLp.leftMargin = a.dp(5);
        padHead.addView(clearBtn, clrLp);
        padPanel.addView(padHead, new LinearLayout.LayoutParams(-1, a.dp(28)));
        padPanel.addView(scratchPad, new LinearLayout.LayoutParams(-1, 0, 1f));
        LinearLayout.LayoutParams padPanelLp = new LinearLayout.LayoutParams(a.dp(236), -1);
        padPanelLp.leftMargin = a.dp(10);
        split.addView(padPanel, padPanelLp);
        body.addView(split, new LinearLayout.LayoutParams(-1, 0, 1));

        padToggle.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                padOpen[0] = !padOpen[0];
                padPanel.setVisibility(padOpen[0] ? View.VISIBLE : View.GONE);
                padToggle.setText(padOpen[0] ? "收起草稿" : "草稿板");
                padToggle.setTextColor(padOpen[0] ? 0xFFFCF9F2 : Theme.ink());
                padToggle.setBackground(Theme.box(a, padOpen[0] ? Theme.ink() : Theme.paperCard(), padOpen[0] ? Theme.ink() : Theme.rule(), 1f, 4f));
            }
        });
        final TextView hint = a.makeText(
                aiMode ? ("AI 正在按「" + MathPractice.difficultyLabel(difficulty) + "」难度为你定制题目…")
                        : "请点选正确答案，做错可请 AI 启发思路",
                12.5f, Theme.ink2(), false);
        hint.setGravity(Gravity.CENTER);
        hint.setMaxLines(1);
        hint.setEllipsize(TextUtils.TruncateAt.END);
        center.addView(hint);
        final TextView equation = a.makeText(aiMode ? "AI 出题中…" : "加载题目…", aiMode ? 28f : 38f, Theme.ink(), true);
        equation.setGravity(Gravity.CENTER);
        equation.setSingleLine(true); equation.setEllipsize(TextUtils.TruncateAt.END);
        equation.setPadding(0, a.dp(2), 0, a.dp(2)); center.addView(equation);
        final LinearLayout options = new LinearLayout(a); options.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams optBarLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, a.dp(48));
        optBarLp.leftMargin = a.dp(8); optBarLp.rightMargin = a.dp(8);
        center.addView(options, optBarLp);
        final int[] lastClearedQuestion = {-1};
        final TextView[] next = new TextView[1];
        final TextView[] aiHelp = new TextView[1];
        final String[] aiBanner = {null};
        final Runnable saveMathSession = new Runnable() {
            @Override public void run() {
                if (a.mathSession == null || a.mathItems.length() == 0) return;
                a.activeSession = store.save("math", sourceId, taskId, lessonTitle,
                        a.mathIdx, a.mathItems.length(), a.mathSession.toString(), a.mathStreak);
            }
        };
        final Runnable[] render = new Runnable[1];
        render[0] = new Runnable() { @Override public void run() {
            if (!a.isPageCurrent(generation, profile) || a.mathItems.length() == 0) return;
            advancing[0] = false;
            if (a.mathIdx >= a.mathItems.length()) {
                a.finishLesson(taskId, lessonTitle, MathPractice.resultSummary(a.mathSession));
                return;
            }
            final int questionIndex = a.mathIdx;
            if (lastClearedQuestion[0] != questionIndex) {
                lastClearedQuestion[0] = questionIndex;
                scratchPad.clear();
            }
            final JSONObject question = a.mathItems.optJSONObject(questionIndex); if (question == null) return;
            meta.setText((a.mathIdx + 1) + " / " + a.mathItems.length() + " 题");
            String expr = question.optString("expression");
            equation.setTextSize(expr.length() > 16 ? 24f : expr.length() > 11 ? 29f : 34f);
            equation.setText(expr);
            if (questionIndex == 0 && aiBanner[0] != null && !aiBanner[0].isEmpty()) {
                hint.setText(aiBanner[0]);
            } else {
                hint.setText("请仔细计算，点选正确答案");
            }
            next[0].setEnabled(true);
            aiHelp[0].setEnabled(true);
            next[0].setText(a.mathIdx + 1 >= a.mathItems.length() ? "结束本轮" : "下一题");
            options.removeAllViews(); JSONArray answers = question.optJSONArray("options");
            if (answers == null) return;
            for (int i = 0; i < answers.length(); i++) {
                final String answer = answers.optString(i), correct = question.optString("answer");
                final TextView choice = a.makeText(answer, 24, Theme.ink(), true); choice.setGravity(Gravity.CENTER); choice.setSingleLine(true); choice.setEllipsize(TextUtils.TruncateAt.END);
                choice.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), 1, 6));
                choice.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) {
                    if (!a.isPageCurrent(generation, profile) || advancing[0] || questionIndex != a.mathIdx) return;
                    if (answer.equals(correct)) {
                        advancing[0] = true; a.mathStreak++;
                        MathPractice.recordAttempt(a.mathSession, questionIndex, true);
                        choice.setBackground(Theme.box(a, Theme.ok(), Theme.ok(), 1, 6));
                        choice.setTextColor(0xFFFFFFFF); a.audio.playCorrect();
                        for (int n = 0; n < options.getChildCount(); n++) options.getChildAt(n).setEnabled(false);
                        a.mathIdx++; saveMathSession.run();
                        a.ui.postDelayed(new Runnable() { @Override public void run() {
                            if (a.isPageCurrent(generation, profile)) render[0].run();
                        } }, 500);
                    } else {
                        a.mathStreak = 0;
                        MathPractice.recordAttempt(a.mathSession, questionIndex, false);
                        saveMathSession.run();
                        choice.setBackground(Theme.box(a, Theme.accent(), Theme.accent(), 1, 6));
                        choice.setTextColor(0xFFFFFFFF); choice.setEnabled(false);
                        a.audio.playWrong();
                        hint.setText("再想想哦！提示：" + question.optString("hint"));
                        a.bg.execute(new Runnable() { @Override public void run() {
                            connection.addMistake("math", grade, question.optString("expression"), answer, correct);
                        } });
                    }
                } });
                LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, -1, 1); if (i > 0) lp.leftMargin = a.dp(10);
                options.addView(choice, lp);
            }
        } };
        LinearLayout bar = a.makeBtnBar();
        aiHelp[0] = a.makeHwBtn("请 AI 启发思路", true, false, new Runnable() { @Override public void run() {
            final JSONObject question = a.mathItems.optJSONObject(a.mathIdx); final int questionIndex = a.mathIdx;
            if (question == null || advancing[0]) return;
            hint.setText("老师正在准备解题提示…");
            final long voiceAttempt = a.voiceSessionVersion;
            a.bg.execute(new Runnable() { @Override public void run() {
                try {
                    final JSONObject result = connection.chatAsk("请启发我一步步思考这道数学题，不要直接给答案：" + question.optString("expression"), "math", grade);
                    a.ui.post(new Runnable() { @Override public void run() {
                        if (!a.isPageCurrent(generation, profile) || voiceAttempt != a.voiceSessionVersion || a.mathIdx != questionIndex || advancing[0]) return;
                        hint.setText(result.optString("answer_text")); a.audio.playUrl(connection.buildFullUrl(result.optString("audio_url")), result.optString("answer_text"), null);
                    } });
                } catch (final Exception e) {
                    a.ui.post(new Runnable() { @Override public void run() {
                        if (a.isPageCurrent(generation, profile) && voiceAttempt == a.voiceSessionVersion && a.mathIdx == questionIndex) hint.setText("提示：" + e.getMessage());
                    } });
                }
            } });
        } });
        LinearLayout.LayoutParams helpLp = a.btnLp(true); helpLp.height = a.dp(48);
        bar.addView(aiHelp[0], helpLp);
        next[0] = a.makeHwBtn("下一题", false, true, new Runnable() { @Override public void run() {
            if (!a.isPageCurrent(generation, profile) || advancing[0] || a.mathItems.length() == 0) return;
            MathPractice.recordAttempt(a.mathSession, a.mathIdx, false);
            a.mathIdx++; saveMathSession.run(); render[0].run();
        } });
        LinearLayout.LayoutParams nextLp = a.btnLp(false); nextLp.height = a.dp(48);
        bar.addView(next[0], nextLp); body.addView(bar);
        next[0].setEnabled(false);
        aiHelp[0].setEnabled(false);
        a.bg.execute(new Runnable() { @Override public void run() {
            JSONObject restoredSession = null;
            if (saved != null) {
                JSONObject candidate = MathPractice.readSession(saved.data, difficulty, aiMode);
                JSONArray candidateItems = MathPractice.questions(candidate);
                if (candidateItems != null && candidateItems.length() == saved.total && MathPractice.isUsableQuiz(candidateItems)) {
                    restoredSession = candidate;
                }
            }
            if (restoredSession != null) {
                final JSONObject finalSession = restoredSession;
                final JSONArray loaded = MathPractice.questions(finalSession);
                a.ui.post(new Runnable() { @Override public void run() {
                    if (!a.isPageCurrent(generation, profile)) return;
                    a.mathSession = finalSession; a.mathItems = loaded;
                    a.mathIdx = saved.index; a.mathStreak = saved.score;
                    saveMathSession.run();
                    render[0].run();
                } });
                return;
            }
            if (aiMode) {
                try {
                    final JSONObject res = connection.generateMathQuiz(grade, count, difficulty);
                    if (res.optInt("school_grade", -1) != requestedSchoolGrade || !requestedSemester.equals(res.optString("semester")))
                        throw new Exception("题目年级或学期不匹配，请更新服务后重试");
                    final JSONArray items = res.optJSONArray("questions");
                    if (!MathPractice.isUsableQuiz(items) || items.length() != count) {
                        throw new Exception("AI 返回的题目格式或数量无效，请重试");
                    }
                    final JSONObject freshSession = MathPractice.newSession(items, difficulty, true);
                    a.ui.post(new Runnable() { @Override public void run() {
                        if (!a.isPageCurrent(generation, profile)) return;
                        int fillers = res.optInt("regular_questions", 0);
                        aiBanner[0] = fillers > 0 ? ("AI 定制 " + res.optInt("ai_questions", items.length() - fillers) + " 题，常规补充 " + fillers + " 题")
                                : ("AI 已为你定制「" + MathPractice.difficultyLabel(difficulty) + "」难度口算题");
                        a.mathSession = freshSession; a.mathItems = items; a.mathIdx = 0; a.mathStreak = 0;
                        saveMathSession.run();
                        render[0].run();
                    } });
                } catch (final Exception e) {
                    a.ui.post(new Runnable() { @Override public void run() {
                        if (!a.isPageCurrent(generation, profile)) return;
                        meta.setText("AI 出题失败");
                        equation.setTextSize(24f);
                        equation.setText("AI 这次没能出好题");
                        String msg = e.getMessage();
                        hint.setText((msg != null && !msg.trim().isEmpty()) ? msg : "网络或服务暂时不可用，请重试或改练常规题");
                        options.removeAllViews();
                        TextView retryAi = a.makeHwBtn("重新 AI 出题", true, false, new Runnable() {
                            @Override public void run() {
                                if (!a.isPageCurrent(generation, profile)) return;
                                Runnable onExit = a.pageBack();
                                a.activeTodoId = taskId;
                                a.showMathPage(count, difficulty, true, true);
                                a.setPageBack(onExit);
                            }
                        });
                        TextView useStd = a.makeHwBtn("改做常规题", false, false, new Runnable() {
                            @Override public void run() {
                                if (!a.isPageCurrent(generation, profile)) return;
                                Runnable onExit = a.pageBack();
                                a.activeTodoId = taskId;
                                a.showMathPage(count, difficulty, false, true);
                                a.setPageBack(onExit);
                            }
                        });
                        options.addView(retryAi, new LinearLayout.LayoutParams(0, -1, 1));
                        LinearLayout.LayoutParams lp2 = new LinearLayout.LayoutParams(0, -1, 1);
                        lp2.leftMargin = a.dp(10);
                        options.addView(useStd, lp2);
                    } });
                }
                return;
            }
            JSONArray items = null;
            if (useServer) try {
                JSONObject remote = connection.getMathQuiz(grade, count, difficulty);
                if (remote.optInt("school_grade", -1) == requestedSchoolGrade && requestedSemester.equals(remote.optString("semester"))) items = remote.optJSONArray("questions");
            } catch (Exception ignored) { }
            if (!MathPractice.isUsableQuiz(items) || items.length() != count) items = GradeMath.generate(requestedSchoolGrade, requestedSemester, count, difficulty);
            final JSONArray loaded = items;
            final JSONObject freshSession = MathPractice.newSession(loaded, difficulty, false);
            a.ui.post(new Runnable() { @Override public void run() {
                if (!a.isPageCurrent(generation, profile)) return;
                a.mathSession = freshSession; a.mathItems = loaded; a.mathIdx = 0; a.mathStreak = 0;
                saveMathSession.run();
                render[0].run();
            } });
        } });
    }

}
