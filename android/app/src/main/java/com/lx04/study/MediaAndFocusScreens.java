package com.lx04.study;

import android.app.AlertDialog;
import android.content.DialogInterface;
import android.text.TextUtils;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import com.lx04.study.views.DialTimerView;
import com.lx04.study.views.HomeScreenView.PetPortrait;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.Locale;

/**
 * Focus timer, music player, and Star Jar / Wish List screens.
 */
final class MediaAndFocusScreens {
    private MediaAndFocusScreens() {}

    static void showFocus(final MainActivity a, int minutes, String label) {
        final long requestedTask = a.activeTodoId; a.activeTodoId = -1;
        if (a.focusRunning && requestedTask > 0 && requestedTask != a.focusTodoId) {
            final int requestedMinutes = minutes; final String requestedLabel = label;
            new AlertDialog.Builder(a).setTitle("正在进行另一项专注")
                    .setMessage("要结束当前计时，改为这项任务吗？")
                    .setPositiveButton("切换任务", new DialogInterface.OnClickListener() {
                        @Override public void onClick(DialogInterface d, int which) {
                            a.focusRunning = false; a.focusRemainSec = 0; a.activeTodoId = requestedTask;
                            a.showFocusPage(requestedMinutes, requestedLabel);
                        }
                    }).setNegativeButton("继续当前专注", null).show();
            return;
        }
        a.currentPage = "focus";
        if (!a.focusRunning && (a.focusRemainSec <= 0 || requestedTask != a.focusTodoId
                || (requestedTask <= 0 && !label.equals(a.focusTaskLabel)))) {
            a.focusTodoId = requestedTask;
            a.focusTotalSec = Math.max(1, minutes) * 60;
            a.focusRemainSec = a.focusTotalSec;
            a.focusTaskLabel = label;
        }

        LinearLayout page = a.makeSubPage("专注计时", "");
        LinearLayout body = (LinearLayout) page.getChildAt(2);

        LinearLayout row = new LinearLayout(a);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(a.dp(18), a.dp(12), a.dp(16), a.dp(12));
        row.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        body.addView(row, new LinearLayout.LayoutParams(-1, 0, 1f));

        a.activeDialView = new DialTimerView(a);
        LinearLayout.LayoutParams dialLp = new LinearLayout.LayoutParams(a.dp(200), a.dp(200));
        dialLp.rightMargin = a.dp(24);
        row.addView(a.activeDialView, dialLp);

        LinearLayout info = new LinearLayout(a);
        info.setOrientation(LinearLayout.VERTICAL);
        info.addView(a.makeText(a.focusTaskLabel, 20f, Theme.ink(), true));
        info.addView(a.makeText("结束后自动铃声提醒并记录打卡", 14f, Theme.ink2(), false));

        LinearLayout presets = new LinearLayout(a);
        presets.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams preLp = new LinearLayout.LayoutParams(-1, -2);
        preLp.topMargin = a.dp(12);
        int[] mins = new int[]{15, 20, 25, 40};
        for (int i = 0; i < mins.length; i++) {
            final int m = mins[i];
            TextView pb = a.makeHwBtn(m + " 分钟", false, false, null);
            pb.setTextSize(12.5f);
            pb.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    a.focusRunning = false;
                    a.focusTotalSec = m * 60;
                    a.focusRemainSec = a.focusTotalSec;
                    updateDialUI(a);
                }
            });
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, a.dp(32), 1f);
            if (i > 0) lp.leftMargin = a.dp(6);
            presets.addView(pb, lp);
        }
        if (a.focusTodoId <= 0) info.addView(presets, preLp);
        row.addView(info, new LinearLayout.LayoutParams(0, -2, 1f));

        LinearLayout bar = a.makeBtnBar();
        bar.addView(a.makeHwBtn("重置", false, false, new Runnable() {
            @Override
            public void run() {
                a.focusRunning = false;
                a.focusRemainSec = a.focusTotalSec;
                updateDialUI(a);
            }
        }), a.btnLp(true));

        final TextView startBtn = a.makeHwBtn(a.focusRunning ? "暂停计时" : "开始专注", true, false, null);
        startBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                a.focusRunning = !a.focusRunning;
                startBtn.setText(a.focusRunning ? "暂停计时" : "继续专注");
            }
        });
        bar.addView(startBtn, a.btnLp(false));
        info.addView(bar);

        updateDialUI(a);
    }

    static void updateDialUI(MainActivity a) {
        if (a.activeDialView == null) return;
        int m = a.focusRemainSec / 60;
        int s = a.focusRemainSec % 60;
        float ratio = a.focusTotalSec > 0 ? (float) a.focusRemainSec / a.focusTotalSec : 0f;
        a.activeDialView.setTimer(ratio, String.format(Locale.US, "%02d:%02d", m, s));
    }

    static void showMusic(final MainActivity a) {
        a.currentPage = "music";
        if (a.musicRequireTodos) {
            for (int i = 0; i < a.todos.length(); i++) {
                JSONObject t = a.todos.optJSONObject(i);
                if (t != null && !"done".equals(t.optString("status"))) {
                    a.toast("请先完成今日作业再听音乐哦");
                    a.showTodoPage();
                    return;
                }
            }
        }

        LinearLayout page = a.makeSubPage("音乐熏听", "");
        LinearLayout header = (LinearLayout) page.getChildAt(0);
        header.addView(a.makeHwBtn("睡前定时", false, false, () -> {
            String[] durations = {"关闭定时", "15 分钟", "30 分钟", "45 分钟", "60 分钟"};
            new AlertDialog.Builder(a).setTitle("睡前定时").setItems(durations, (dialog, selected) -> {
                a.musicSleepDeadlineMs = selected == 0 ? 0 : System.currentTimeMillis() + selected * 15 * 60 * 1000L;
                a.toast(selected == 0 ? "已关闭睡前定时" : "将在 " + durations[selected] + "后停止播放");
            }).show();
        }), new LinearLayout.LayoutParams(a.dp(100), a.dp(32)));
        LinearLayout body = (LinearLayout) page.getChildAt(2);

        LinearLayout cols = new LinearLayout(a);
        body.addView(cols, new LinearLayout.LayoutParams(-1, 0, 1f));
        LinearLayout sidebar = new LinearLayout(a);
        sidebar.setOrientation(LinearLayout.VERTICAL);
        sidebar.setPadding(a.dp(12), a.dp(10), a.dp(12), a.dp(8));
        sidebar.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        sidebar.addView(a.makeText("歌单", 19, Theme.ink(), true));
        ScrollView playlistScroll = new ScrollView(a);
        final LinearLayout plTabs = new LinearLayout(a);
        plTabs.setOrientation(LinearLayout.VERTICAL);
        playlistScroll.addView(plTabs);
        sidebar.addView(playlistScroll, new LinearLayout.LayoutParams(-1, 0, 1f));
        cols.addView(sidebar, new LinearLayout.LayoutParams(0, -1, .33f));

        ScrollView scroll = new ScrollView(a);
        scroll.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        final LinearLayout trackList = new LinearLayout(a);
        trackList.setPadding(a.dp(14), a.dp(10), a.dp(14), a.dp(8));
        trackList.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(trackList);
        LinearLayout.LayoutParams trackPane = new LinearLayout.LayoutParams(0, -1, .67f);
        trackPane.leftMargin = a.dp(10);
        cols.addView(scroll, trackPane);

        a.musicNowLabel = a.makeText("当前：" + a.currentTrackName, 14f, Theme.ink2(), false);
        a.musicNowLabel.setSingleLine(true);
        a.musicNowLabel.setEllipsize(TextUtils.TruncateAt.END);
        a.musicNowLabel.setPadding(0, a.dp(4), 0, a.dp(4));
        body.addView(a.musicNowLabel);

        final Runnable renderMusic = new Runnable() {
            @Override
            public void run() {
                plTabs.removeAllViews();
                trackList.removeAllViews();
                if (a.playlists.length() == 0) {
                    trackList.addView(a.makeText("暂无歌单，请在家长后台上传音频或挂载宿主机音乐目录。", 15f, Theme.ink2(), false));
                    return;
                }
                if (a.currentPlaylistIdx >= a.playlists.length()) a.currentPlaylistIdx = 0;
                for (int i = 0; i < a.playlists.length(); i++) {
                    final int idx = i;
                    JSONObject pl = a.playlists.optJSONObject(i);
                    boolean sel = (i == a.currentPlaylistIdx);
                    TextView tab = a.makeText(pl.optString("name"), 14.5f, sel ? 0xFFFCF9F2 : Theme.ink(), sel);
                    tab.setGravity(Gravity.CENTER);
                    tab.setSingleLine(true);
                    tab.setEllipsize(TextUtils.TruncateAt.END);
                    tab.setBackground(Theme.box(a, sel ? Theme.accent() : Theme.paperCard(), Theme.rule(), .75f, 8));
                    tab.setOnClickListener(new View.OnClickListener() {
                        @Override public void onClick(View v) { a.currentPlaylistIdx = idx; a.showMusicPage(); }
                    });
                    LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(-1, a.dp(32));
                    lp.topMargin = a.dp(7);
                    plTabs.addView(tab, lp);
                }
                JSONObject curPl = a.playlists.optJSONObject(a.currentPlaylistIdx);
                if (curPl != null) trackList.addView(a.makeText(curPl.optString("name"), 19, Theme.ink(), true));
                final JSONArray tracks = curPl != null ? curPl.optJSONArray("tracks") : null;
                if (tracks == null || tracks.length() == 0) {
                    TextView empty = a.makeText("该歌单暂无歌曲，可在家长网页后台上传 MP3。", 15f, Theme.ink2(), false);
                    empty.setPadding(0, a.dp(18), 0, a.dp(18));
                    trackList.addView(empty);
                    return;
                }
                for (int i = 0; i < tracks.length(); i++) {
                    final int ti = i;
                    final JSONObject tr = tracks.optJSONObject(i);
                    LinearLayout row = new LinearLayout(a);
                    row.setOrientation(LinearLayout.HORIZONTAL);
                    row.setGravity(Gravity.CENTER_VERTICAL);
                    row.setPadding(a.dp(4), a.dp(10), a.dp(4), a.dp(10));
                    boolean isCur = (ti == a.currentTrackIdx);
                    TextView name = a.makeText((ti + 1) + ". " + tr.optString("name"), 17f, isCur ? Theme.accent() : Theme.ink(), isCur);
                    row.addView(name, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
                    row.addView(a.makeText("播放 ›", 14f, Theme.ink2(), false));
                    row.setOnClickListener(new View.OnClickListener() {
                        @Override
                        public void onClick(View v) {
                            playTrackAt(a, tracks, ti);
                        }
                    });
                    trackList.addView(row);
                    trackList.addView(a.hairlineH());
                }
            }
        };

        LinearLayout bar = a.makeBtnBar();
        a.musicPlayBtn = a.makeHwBtn(a.audio.isPlaying() ? "暂停" : "播放", true, false, new Runnable() {
            @Override
            public void run() {
                if (a.currentTrackIdx < 0) {
                    JSONObject curPl = a.playlists.optJSONObject(a.currentPlaylistIdx);
                    JSONArray trs = curPl != null ? curPl.optJSONArray("tracks") : null;
                    if (trs != null && trs.length() > 0) playTrackAt(a, trs, 0);
                } else {
                    boolean playing = a.audio.togglePause();
                    a.musicPlayBtn.setText(playing ? "暂停" : "播放");
                }
            }
        });
        bar.addView(a.musicPlayBtn, a.btnLp(true));

        bar.addView(a.makeHwBtn("下一首", false, false, new Runnable() {
            @Override
            public void run() {
                JSONObject curPl = a.playlists.optJSONObject(a.currentPlaylistIdx);
                JSONArray trs = curPl != null ? curPl.optJSONArray("tracks") : null;
                if (trs != null && trs.length() > 0) {
                    playTrackAt(a, trs, (a.currentTrackIdx + 1) % trs.length());
                }
            }
        }), a.btnLp(false));

        body.addView(bar);

        a.bg.execute(new Runnable() {
            @Override
            public void run() {
                try {
                    a.playlists = a.api.getMusicPlaylists();
                    a.ui.post(renderMusic);
                } catch (final Exception e) {
                    a.ui.post(new Runnable() {
                        @Override public void run() { a.toast("歌单加载失败: " + e.getMessage()); }
                    });
                }
            }
        });
    }

    static void playTrackAt(final MainActivity a, JSONArray tracks, int idx) {
        JSONObject tr = tracks.optJSONObject(idx);
        if (tr == null) return;
        a.currentTrackIdx = idx;
        a.currentTrackName = tr.optString("name");
        if (a.musicNowLabel != null) a.musicNowLabel.setText("正在播放：" + a.currentTrackName);
        if (a.musicPlayBtn != null) a.musicPlayBtn.setText("暂停");
        final long track = ++a.musicPlaybackGeneration, attempt = a.voiceSessionVersion;
        final long generation = a.pageGeneration; final String profile = a.currentProfileKey();
        a.audio.playMusicUrl(a.api.buildFullUrl(tr.optString("stream_url")), new AudioHelper.PlayCallback() {
            @Override
            public void onState(final boolean playing, final String error) {
                a.ui.post(new Runnable() {
                    @Override
                    public void run() {
                        if (!a.isPageCurrent(generation, profile) || track != a.musicPlaybackGeneration || attempt != a.voiceSessionVersion || !"music".equals(a.currentPage)) return;
                        if (a.musicPlayBtn != null) a.musicPlayBtn.setText(playing ? "暂停" : "播放");
                        if (error != null) a.toast(error);
                    }
                });
            }
        });
    }

    static void showStars(final MainActivity a) {
        a.currentPage = "stars";
        LinearLayout page = a.makeSubPage("成长星星", "");
        LinearLayout body = (LinearLayout) page.getChildAt(2);

        LinearLayout cols = new LinearLayout(a);
        cols.setOrientation(LinearLayout.HORIZONTAL);
        body.addView(cols, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        // Left: Star Jar & Badges
        final LinearLayout left = new LinearLayout(a);
        left.setOrientation(LinearLayout.VERTICAL);
        left.setGravity(Gravity.CENTER_HORIZONTAL);
        left.setPadding(a.dp(10), a.dp(10), a.dp(10), a.dp(8));
        left.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        cols.addView(left, new LinearLayout.LayoutParams(0, -1, .34f));

        PetPortrait mascot = new PetPortrait(a);
        mascot.bind(a.currentPetKind(), false);
        mascot.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        left.addView(mascot, new LinearLayout.LayoutParams(-1, 0, 1));
        final TextView starBig = a.makeText(a.starsTotal + " 颗星星", 24f, Theme.ink(), true);
        left.addView(starBig);
        final TextView streakTv = a.makeText("连续打卡 " + a.streakDays + " 天", 15f, Theme.ink2(), true);
        streakTv.setPadding(0, a.dp(4), 0, a.dp(10));
        left.addView(streakTv);
        left.addView(a.hairlineH());

        TextView badgeHdr = a.makeText("已获得勋章", 13.5f, Theme.ink2(), false);
        badgeHdr.setPadding(0, a.dp(8), 0, a.dp(6));
        left.addView(badgeHdr);

        final LinearLayout badgesBox = new LinearLayout(a);
        badgesBox.setOrientation(LinearLayout.VERTICAL);
        badgesBox.setGravity(Gravity.CENTER_HORIZONTAL);
        left.addView(badgesBox);

        // Right: Wish List
        ScrollView scroll = new ScrollView(a);
        final LinearLayout wishList = new LinearLayout(a);
        wishList.setOrientation(LinearLayout.VERTICAL);
        wishList.setPadding(a.dp(14), a.dp(10), a.dp(14), a.dp(8));
        scroll.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        scroll.addView(wishList);
        LinearLayout.LayoutParams wishPane = new LinearLayout.LayoutParams(0, -1, .66f);
        wishPane.leftMargin = a.dp(10);
        cols.addView(scroll, wishPane);

        wishList.addView(a.makeText("正在加载心愿单...", 15f, Theme.ink2(), false));

        a.bg.execute(new Runnable() {
            @Override
            public void run() {
                try {
                    final JSONObject s = a.api.getStars();
                    a.starsTotal = s.optInt("total_stars", a.starsTotal);
                    a.streakDays = s.optInt("streak_days", a.streakDays);
                    a.ui.post(new Runnable() {
                        @Override
                        public void run() {
                            a.refreshHomeIndicators();
                            starBig.setText(a.starsTotal + " 颗星星");
                            streakTv.setText("今日 +" + s.optInt("today_stars", 0) + " ★ · 连签 " + a.streakDays + " 天");

                            badgesBox.removeAllViews();
                            JSONArray bgs = s.optJSONArray("badges");
                            if (bgs == null || bgs.length() == 0) {
                                badgesBox.addView(a.makeText("完成作业解锁首枚勋章", 13f, Theme.ink2(), false));
                            } else {
                                for (int i = 0; i < Math.min(bgs.length(), 4); i++) {
                                    TextView bt = a.makeText("★ " + bgs.optString(i), 13.5f, Theme.ink(), true);
                                    bt.setPadding(a.dp(10), a.dp(3), a.dp(10), a.dp(3));
                                    bt.setBackground(Theme.box(a, 0xFFFAF1DF, 0xFFE6CF9E, 1f, 4f));
                                    LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                                    lp.topMargin = a.dp(4);
                                    badgesBox.addView(bt, lp);
                                }
                            }

                            wishList.removeAllViews();
                            JSONArray rws = s.optJSONArray("rewards");
                            if (rws == null || rws.length() == 0) {
                                wishList.addView(a.makeText("家长后台可添加孩子的心愿奖励哦", 15f, Theme.ink2(), false));
                            } else {
                                for (int i = 0; i < rws.length(); i++) {
                                    JSONObject r = rws.optJSONObject(i);
                                    if (r == null) continue;
                                    int cost = Math.max(1, r.optInt("star_cost", 10));
                                    boolean unlocked = a.starsTotal >= cost;
                                    LinearLayout row = new LinearLayout(a);
                                    row.setOrientation(LinearLayout.VERTICAL);
                                    row.setPadding(0, a.dp(8), 0, a.dp(8));

                                    LinearLayout top = new LinearLayout(a);
                                    top.setOrientation(LinearLayout.HORIZONTAL);
                                    top.addView(a.makeText(r.optString("title"), 16.5f, Theme.ink(), true),
                                            new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
                                    top.addView(a.makeText(
                                            unlocked ? "可兑换!" : (a.starsTotal + " / " + cost + " ★"),
                                            14f, unlocked ? Theme.ok() : Theme.accent(), true));
                                    row.addView(top);

                                    // Crisp progress bar
                                    FrameLayout barBg = new FrameLayout(a);
                                    barBg.setBackground(Theme.box(a, Theme.rule(), 0, 0, 3f));
                                    LinearLayout.LayoutParams bgLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, a.dp(7));
                                    bgLp.topMargin = a.dp(6);
                                    float ratio = Math.min(1f, a.starsTotal / (float) cost);
                                    LinearLayout fillWrap = new LinearLayout(a);
                                    fillWrap.setOrientation(LinearLayout.HORIZONTAL);
                                    View fill = new View(a);
                                    fill.setBackground(Theme.box(a, unlocked ? Theme.ok() : 0xFFD48806, 0, 0, 3f));
                                    fillWrap.addView(fill, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, Math.max(0.02f, ratio)));
                                    if (ratio < 1f) {
                                        fillWrap.addView(new View(a), new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f - ratio));
                                    }
                                    barBg.addView(fillWrap, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
                                    row.addView(barBg, bgLp);

                                    wishList.addView(row);
                                    wishList.addView(a.hairlineH());
                                }
                            }
                        }
                    });
                } catch (final Exception e) {
                    a.ui.post(new Runnable() {
                        @Override public void run() { a.toast("加载星星失败: " + e.getMessage()); }
                    });
                }
            }
        });
    }
}
