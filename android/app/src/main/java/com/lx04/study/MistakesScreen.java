package com.lx04.study;

import android.graphics.Typeface;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

/** General mistake notebook and scheduled 1/3/7-day review sessions. */
final class MistakesScreen {
    private MistakesScreen() {}

    private static JSONArray loadMistakes(ApiClient connection, long reviewTodoId) throws Exception {
        return reviewTodoId > 0 ? connection.getReviewTaskMistakes(reviewTodoId) : connection.getUnreviewedMistakes();
    }

    static void showOverview(MainActivity a) {
        showOverview(a, null);
    }

    private static void showOverview(MainActivity a, Runnable onExit) {
        a.currentPage = "mistake_overview";
        LinearLayout page = onExit == null ? a.makeSubPage("错题本", a.gradeLabel)
                : a.makeSubPage("错题本", a.gradeLabel, onExit);
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        long generation = a.pageGeneration;
        String profile = a.currentProfileKey();
        ApiClient api = a.api.snapshot();

        ScrollView scroll = new ScrollView(a);
        LinearLayout rows = new LinearLayout(a);
        rows.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(rows);
        body.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1));
        TextView status = a.makeText("正在加载错题…", 15, Theme.ink2(), true);
        rows.addView(status);
        a.bg.execute(() -> {
            try {
                JSONArray mistakes = api.getUnreviewedMistakes();
                a.ui.post(() -> {
                    if (!a.isPageCurrent(generation, profile)) return;
                    rows.removeAllViews();
                    if (mistakes.length() == 0) {
                        rows.addView(a.makeText("目前没有待复习的错题", 19, Theme.ink(), true));
                        return;
                    }
                    Runnable previous = a.pageBack();
                    Runnable returnToList = () -> showOverview(a, previous);
                    addReviewRow(a, rows, "待复习 " + mistakes.length() + " 题", "回顾曾经出错的题", "去复习",
                            () -> show(a, -1, -1, returnToList));
                    for (int i = 0; i < mistakes.length(); i++) {
                        JSONObject mistake = mistakes.optJSONObject(i);
                        if (mistake == null) continue;
                        addReviewRow(a, rows, mistake.optString("question"),
                                "chinese".equals(mistake.optString("subject")) ? "语文" : "数学", "回顾",
                                () -> show(a, -1, mistake.optLong("id"), returnToList));
                    }
                });
            } catch (Exception error) {
                a.ui.post(() -> {
                    if (a.isPageCurrent(generation, profile)) status.setText("错题加载失败，请返回后重试");
                });
            }
        });
    }

    private static void addReviewRow(MainActivity a, LinearLayout rows, String title, String detail, String action, Runnable open) {
        LinearLayout row = new LinearLayout(a);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(a.dp(12), a.dp(7), a.dp(12), a.dp(7));
        row.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        LinearLayout copy = new LinearLayout(a);
        copy.setOrientation(LinearLayout.VERTICAL);
        copy.addView(a.makeText(title, 17, Theme.ink(), true));
        copy.addView(a.makeText(detail, 12, Theme.ink2(), false));
        row.addView(copy, new LinearLayout.LayoutParams(0, -2, 1));
        row.addView(a.makeHwBtn(action, false, false, open), new LinearLayout.LayoutParams(a.dp(79), a.dp(32)));
        LinearLayout.LayoutParams slot = new LinearLayout.LayoutParams(-1, -2);
        slot.bottomMargin = a.dp(7);
        rows.addView(row, slot);
    }

    static void show(final MainActivity a, final long reviewTodoId) {
        show(a, reviewTodoId, -1, null);
    }

    private static void show(final MainActivity a, final long reviewTodoId, long selectedId, Runnable goBack) {
        a.mistakesList = new JSONArray(); a.mistakeIdx = 0;
        a.currentPage = "mistakes";
        final boolean scheduledReview = reviewTodoId > 0;
        String title = scheduledReview ? "今日错题复习" : "错题复习";
        final LinearLayout page = goBack == null ? a.makeSubPage(title, "加载中") : a.makeSubPage(title, "加载中", goBack);
        final long generation = a.pageGeneration; final String profile = a.currentProfileKey(); final ApiClient connection = a.api.snapshot();
        final TextView metaTv = (TextView) ((LinearLayout) page.getChildAt(0)).getChildAt(2);
        LinearLayout body = (LinearLayout) page.getChildAt(2);

        LinearLayout center = new LinearLayout(a);
        center.setOrientation(LinearLayout.VERTICAL);
        center.setGravity(Gravity.CENTER);
        center.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        body.addView(center, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        final TextView hintTv = a.makeText(scheduledReview ? "按 1 / 3 / 7 天节奏复习，三次记牢就会移出错题本。" : "把曾经做错的题再做对一次，就能消灭错题拿星星！", 15f, Theme.ink2(), false);
        hintTv.setGravity(Gravity.CENTER);
        center.addView(hintTv);

        final TextView eqTv = a.makeText("加载错题中...", 40f, Theme.ink(), true);
        eqTv.setTypeface(Typeface.create(Typeface.MONOSPACE, Typeface.BOLD));
        eqTv.setPadding(0, a.dp(8), 0, a.dp(10));
        eqTv.setGravity(Gravity.CENTER);
        center.addView(eqTv);

        final LinearLayout optRow = new LinearLayout(a);
        optRow.setOrientation(LinearLayout.HORIZONTAL);
        optRow.setGravity(Gravity.CENTER);
        center.addView(optRow, new LinearLayout.LayoutParams(a.dp(410), a.dp(54)));

        final Runnable[] renderRef = new Runnable[1];
        renderRef[0] = new Runnable() {
            @Override
            public void run() {
                if (!a.isPageCurrent(generation, profile)) return;
                optRow.removeAllViews();
                if (a.mistakesList.length() == 0) {
                    metaTv.setText("0 题");
                    optRow.removeAllViews();
                    if (scheduledReview) {
                        eqTv.setText("这一组复习完成");
                        hintTv.setText("下一次会按复习计划自动安排");
                        a.ui.postDelayed(new Runnable() {
                            @Override public void run() {
                                if (a.isPageCurrent(generation, profile)) a.finishLesson(reviewTodoId, "今日错题复习", "本轮到期错题已复习");
                            }
                        }, 700);
                    } else {
                        eqTv.setText("太棒啦，错题已清空！");
                        hintTv.setText("今天没有待消灭的错题，继续保持哦！");
                    }
                    return;
                }
                if (a.mistakeIdx >= a.mistakesList.length()) a.mistakeIdx = 0;
                final JSONObject m = a.mistakesList.optJSONObject(a.mistakeIdx);
                if (m == null) return;
                final long mId = m.optLong("id");
                final String qStr = m.optString("question");
                final String ansStr = m.optString("correct_answer");
                final String prevWrong = m.optString("user_answer");
                final String subj = m.optString("subject", "math");

                metaTv.setText("剩余 " + a.mistakesList.length() + " 题" + (scheduledReview ? " · 第 " + Math.min(3, m.optInt("review_count") + 1) + " / 3 轮" : ""));
                if ("chinese".equals(subj)) {
                    eqTv.setTextSize(30f);
                    eqTv.setText(ansStr.isEmpty() ? qStr : ansStr);
                    hintTv.setText(qStr + " · 在纸上再写一遍，写会了就点「已会写」消灭错字！");

                    TextView hearBtn = a.makeHwBtn("听读一遍", false, false, new Runnable() {
                        @Override public void run() {
                            String w = ansStr.isEmpty() ? qStr : ansStr;
                            a.audio.playUrl(connection.ttsUrl("请复习生字词：" + w + "。" + w, "zh"), w, null);
                        }
                    });
                    TextView doneBtn = a.makeHwBtn("已会写 · 消灭错字 ✓", true, false, new Runnable() {
                        @Override public void run() {
                            a.bg.execute(new Runnable() {
                                @Override public void run() {
                                    try {
                                        final JSONObject res = connection.reviewMistake(mId, true);
                                        final int earned = res.optInt("stars_earned", 0);
                                        final boolean resolved = res.optBoolean("resolved", true);
                                        final int nextDays = res.optInt("next_interval_days", 1);
                                        final JSONArray remaining = loadMistakes(connection, reviewTodoId);
                                        a.ui.post(new Runnable() {
                                            @Override public void run() {
                                                if (!a.isPageCurrent(generation, profile)) return;
                                                if (earned > 0) a.starsTotal += earned;
                                                a.unreviewedMistakes = res.optInt("remaining", remaining.length()); a.mistakesList = remaining;
                                                if (!resolved && a.mistakesList.length() > 1) a.mistakeIdx = (a.mistakeIdx + 1) % a.mistakesList.length();
                                                a.refreshHomeIndicators();
                                                if (a.celebrationOverlay != null) {
                                                    a.celebrationOverlay.celebrate(
                                                            resolved ? "错字已经掌握" : "本次复习完成",
                                                            resolved ? (ansStr + (earned > 0 ? " · +1 ★" : "")) : nextDays + " 天后再复习，看看是否还记得");
                                                }
                                                a.audio.playCorrect();
                                                a.ui.postDelayed(renderRef[0], 1100);
                                            }
                                        });
                                    } catch (Exception ignored) { }
                                }
                            });
                        }
                    });
                    optRow.addView(hearBtn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f));
                    LinearLayout.LayoutParams dLp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1.4f);
                    dLp.leftMargin = a.dp(10);
                    optRow.addView(doneBtn, dLp);
                    return;
                }

                eqTv.setTextSize(40f);
                eqTv.setText(qStr);
                hintTv.setText((m.optBoolean("legacy_unclassified", false) ? "旧记录 · 未细分年级。" : "") + "上次误选了「" + prevWrong + "」，这次仔细算算看！");

                // Build 3 choices including correct answer & plausible distractors
                List<String> choices = new ArrayList<String>();
                choices.add(ansStr);
                try {
                    int ansInt = Integer.parseInt(ansStr.trim());
                    int[] offsets = new int[]{1, -1, 2, -2, 3, -3, 10};
                    for (int off : offsets) {
                        if (choices.size() >= 3) break;
                        String cand = String.valueOf(Math.max(0, ansInt + off));
                        if (!choices.contains(cand)) choices.add(cand);
                    }
                } catch (Exception e) {
                    if (!prevWrong.isEmpty() && !choices.contains(prevWrong)) choices.add(prevWrong);
                    while (choices.size() < 3) choices.add(ansStr + "?");
                }
                Collections.shuffle(choices);

                for (int i = 0; i < choices.size(); i++) {
                    final String opt = choices.get(i);
                    final TextView ob = a.makeText(opt, 26f, Theme.ink(), true);
                    ob.setGravity(Gravity.CENTER);
                    ob.setTypeface(Typeface.create(Typeface.MONOSPACE, Typeface.BOLD));
                    ob.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), 1.2f, 5f));
                    ob.setOnClickListener(new View.OnClickListener() {
                        @Override
                        public void onClick(View v) {
                            if (opt.equals(ansStr)) {
                                ob.setBackground(Theme.box(a, Theme.ok(), Theme.ok(), 1f, 5f));
                                ob.setTextColor(0xFFFCF9F2);
                                a.bg.execute(new Runnable() {
                                    @Override
                                    public void run() {
                                        try {
                                            final JSONObject res = connection.reviewMistake(mId, true);
                                            final int earned = res.optInt("stars_earned", 0);
                                            final boolean resolved = res.optBoolean("resolved", true);
                                            final int nextDays = res.optInt("next_interval_days", 1);
                                            final JSONArray remaining = loadMistakes(connection, reviewTodoId);
                                            a.ui.post(new Runnable() {
                                                @Override
                                                public void run() {
                                                    if (!a.isPageCurrent(generation, profile)) return;
                                                    if (earned > 0) a.starsTotal += earned;
                                                    a.unreviewedMistakes = res.optInt("remaining", remaining.length()); a.mistakesList = remaining;
                                                    if (!resolved && a.mistakesList.length() > 1) a.mistakeIdx = (a.mistakeIdx + 1) % a.mistakesList.length();
                                                    a.refreshHomeIndicators();
                                                    if (a.celebrationOverlay != null) {
                                                        a.celebrationOverlay.celebrate(
                                                                resolved ? "错题已经掌握" : "本次复习完成",
                                                                resolved ? (qStr + " = " + ansStr + (earned > 0 ? " · +1 ★" : "")) : nextDays + " 天后再复习，看看是否还记得");
                                                    }
                                                    a.audio.playCorrect();
                                                    a.ui.postDelayed(renderRef[0], 1100);
                                                }
                                            });
                                        } catch (Exception ignored) {
                                        }
                                    }
                                });
                            } else {
                                ob.setBackground(Theme.box(a, Theme.accent(), Theme.accent(), 1f, 5f));
                                ob.setTextColor(0xFFFCF9F2);
                                a.audio.playWrong();
                                hintTv.setText("再想想哦，点下方「请 AI 讲解思路」帮你拆解一下！");
                                a.bg.execute(new Runnable() {
                                    @Override public void run() { try { connection.reviewMistake(mId, false); } catch (Exception ignored) { } }
                                });
                            }
                        }
                    });
                    LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f);
                    if (i > 0) lp.leftMargin = a.dp(10);
                    optRow.addView(ob, lp);
                }
            }
        };

        LinearLayout bar = a.makeBtnBar();
        bar.addView(a.makeHwBtn("请 AI 讲解思路", true, false, new Runnable() {
            @Override
            public void run() {
                if (a.mistakesList.length() == 0) return;
                JSONObject m = a.mistakesList.optJSONObject(a.mistakeIdx);
                if (m == null) return;
                final long attempt = a.voiceSessionVersion; final int selectedMistake = a.mistakeIdx; final String grade = a.gradeLevel;
                final String q = "我之前把这道题算错了：" + m.optString("question") + "，请用一步步启发的办法教我怎么算。";
                hintTv.setText("AI 老师正在为你讲思路...");
                a.bg.execute(new Runnable() {
                    @Override
                    public void run() {
                        try {
                            final JSONObject res = connection.chatAsk(q, "math", grade);
                            a.ui.post(new Runnable() {
                                @Override
                                public void run() {
                                    if (!a.isPageCurrent(generation, profile) || attempt != a.voiceSessionVersion || selectedMistake != a.mistakeIdx) return;
                                    hintTv.setText(res.optString("answer_text"));
                                    a.audio.playUrl(connection.buildFullUrl(res.optString("audio_url")), res.optString("answer_text"), null);
                                }
                            });
                        } catch (final Exception e) {
                            a.ui.post(new Runnable() {
                                @Override public void run() { if (a.isPageCurrent(generation, profile) && attempt == a.voiceSessionVersion && selectedMistake == a.mistakeIdx) hintTv.setText("讲解失败：" + e.getMessage()); }
                            });
                        }
                    }
                });
            }
        }), a.btnLp(true));

        bar.addView(a.makeHwBtn("换一道错题 →", false, true, new Runnable() {
            @Override
            public void run() {
                if (a.mistakesList.length() <= 1) return;
                a.mistakeIdx = (a.mistakeIdx + 1) % a.mistakesList.length();
                renderRef[0].run();
            }
        }), a.btnLp(false));
        body.addView(bar);

        a.bg.execute(new Runnable() {
            @Override
            public void run() {
                try {
                    final JSONArray loaded = loadMistakes(connection, reviewTodoId);
                    a.ui.post(new Runnable() {
                        @Override
                        public void run() {
                            if (!a.isPageCurrent(generation, profile)) return;
                            a.mistakesList = loaded; a.unreviewedMistakes = loaded.length(); a.mistakeIdx = 0;
                            for (int i = 0; selectedId > 0 && i < loaded.length(); i++) {
                                JSONObject item = loaded.optJSONObject(i);
                                if (item != null && item.optLong("id") == selectedId) { a.mistakeIdx = i; break; }
                            }
                            a.refreshHomeIndicators();
                            renderRef[0].run();
                        }
                    });
                } catch (final Exception e) {
                    a.ui.post(new Runnable() {
                        @Override public void run() { eqTv.setText("加载失败：" + e.getMessage()); }
                    });
                }
            }
        });
    }
}
