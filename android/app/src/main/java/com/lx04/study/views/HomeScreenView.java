package com.lx04.study.views;

import android.content.Context;
import android.content.res.ColorStateList;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.graphics.drawable.RippleDrawable;
import android.text.TextUtils;
import android.view.Gravity;
import android.view.View;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import com.lx04.study.Theme;

/** Study desk and its four top-level sections on the LX04 landscape display. */
public final class HomeScreenView extends FrameLayout {
    public interface Listener {
        void onAction(String action);
        void onScroll(int y);
        default void onSectionChanged(int index) { }
    }
    public static final class Model {
        public String date = "", taskTitle = "正在同步今日任务", taskDetail = "", taskButton = "查看任务";
        public String resumeTitle = "", resumeDetail = "", petKind = "cat", syncHint = "";
        public String childName = "";
        public int done, total, stars, streak, mistakes, playlists;
        public boolean allDone, offline, updateAvailable;
    }

    private static final String[] TABS = {"桌面", "学习", "休息", "更多"};
    private static final int PAPER = 0xFFF4EFE6, CARD = 0xFFFFFBF4, BORDER = 0xFFDED0C0;
    private static final int PRIMARY = 0xFFA14229, INK = 0xFF332822, MUTED = 0xFF68574E;
    private static final int GREEN = 0xFF285B4C, SOFT_GREEN = 0xFFE3ECE1;
    private final Listener listener;
    private final View[] panels = new View[TABS.length];
    private final TextView[] tabs = new TextView[TABS.length];
    private final FrameLayout panes;
    private final ScrollView taskScroll;
    private final TextView title, clock, clockDate, clockDetail, taskTitle, taskDetail, taskCount, taskButton;
    private final TextView resumeTitle, resumeDetail, petName, stars, sync, mistakes, music, update, wake;
    private final LinearLayout clockGroup, resumeCard;
    private final ProgressRule progress;
    private final PetPortrait portrait;
    private int section;
    private boolean offline;
    private String childName = "", clockWeekday = "";

    public HomeScreenView(Context context, boolean wakeAvailable, Listener listener) {
        super(context);
        this.listener = listener;
        setBackgroundColor(PAPER);
        LinearLayout shell = column();
        shell.setPadding(dp(16), dp(10), dp(16), dp(8));
        addView(shell, new FrameLayout.LayoutParams(-1, -1));

        LinearLayout header = row();
        title = label("学习桌", 24, INK, true);
        oneLine(title);
        header.addView(title, new LinearLayout.LayoutParams(0, -2, 1f));
        clockGroup = row();
        clock = label("", 21f, INK, false);
        oneLine(clock);
        clock.setTypeface(Typeface.create(Typeface.MONOSPACE, Typeface.BOLD));
        clock.setGravity(Gravity.CENTER_VERTICAL);
        int clockWidth = (int) Math.ceil(clock.getPaint().measureText("00:00:00"));
        clockGroup.addView(clock, new LinearLayout.LayoutParams(clockWidth, -1));
        LinearLayout clockDetails = column();
        clockDetails.setGravity(Gravity.CENTER_VERTICAL);
        clockDate = label("", 12.5f, INK, true);
        oneLine(clockDate);
        clockDetails.addView(clockDate);
        clockDetail = label("", 11.5f, MUTED, false);
        oneLine(clockDetail);
        clockDetails.addView(clockDetail);
        LinearLayout.LayoutParams clockDetailLp = new LinearLayout.LayoutParams(0, -1, 1f);
        clockDetailLp.leftMargin = dp(8);
        clockGroup.addView(clockDetails, clockDetailLp);
        clockGroup.setOnClickListener(v -> action("sync"));
        header.addView(clockGroup, new LinearLayout.LayoutParams(0, -1, 2.4f));
        header.addView(button("AI 老师", "ai", true), new LinearLayout.LayoutParams(dp(100), dp(34)));
        shell.addView(header, new LinearLayout.LayoutParams(-1, dp(42)));

        panes = new FrameLayout(context);
        LinearLayout.LayoutParams bodyLp = new LinearLayout.LayoutParams(-1, 0, 1f);
        bodyLp.topMargin = dp(8);
        shell.addView(panes, bodyLp);

        LinearLayout desk = row();
        desk.setGravity(Gravity.TOP);
        taskScroll = new ScrollView(context);
        taskScroll.setVerticalScrollBarEnabled(false);
        taskScroll.setOnScrollChangeListener((v, x, y, oldX, oldY) -> {
            if (section == 0 && listener != null) listener.onScroll(y);
        });
        desk.addView(taskScroll, new LinearLayout.LayoutParams(0, -1, 1.72f));
        LinearLayout tasks = column();
        taskScroll.addView(tasks, new ScrollView.LayoutParams(-1, -2));
        LinearLayout today = column();
        today.setPadding(dp(15), dp(10), dp(15), dp(8));
        today.setBackground(card(CARD, BORDER, 12));
        LinearLayout lead = row();
        lead.addView(label("今日作业", 15, INK, true), new LinearLayout.LayoutParams(0, -2, 1));
        taskCount = label("", 11.5f, GREEN, true);
        oneLine(taskCount);
        taskCount.setPadding(dp(8), dp(3), dp(8), dp(3));
        taskCount.setBackground(card(SOFT_GREEN, SOFT_GREEN, 14));
        lead.addView(taskCount);
        today.addView(lead);
        taskTitle = label("", 22, INK, true);
        oneLine(taskTitle);
        today.addView(taskTitle, stacked(5));
        taskDetail = label("", 13, MUTED, false);
        taskDetail.setMaxLines(2);
        taskDetail.setEllipsize(TextUtils.TruncateAt.END);
        today.addView(taskDetail, stacked(3));
        progress = new ProgressRule(context);
        LinearLayout.LayoutParams bar = new LinearLayout.LayoutParams(-1, dp(6));
        bar.topMargin = dp(8);
        today.addView(progress, bar);
        LinearLayout actions = row();
        taskButton = button("开始任务", "next", true);
        actions.addView(taskButton, new LinearLayout.LayoutParams(0, dp(32), 1f));
        LinearLayout.LayoutParams all = new LinearLayout.LayoutParams(0, dp(32), .8f);
        all.leftMargin = dp(8);
        actions.addView(button("全部作业", "todos", false), all);
        actions.addView(new View(context), new LinearLayout.LayoutParams(0, 1, .52f));
        today.addView(actions, stacked(6));
        tasks.addView(today);

        resumeCard = row();
        resumeCard.setPadding(dp(14), dp(6), dp(12), dp(6));
        resumeCard.setBackground(card(CARD, BORDER, 12));
        LinearLayout resume = column();
        resumeTitle = label("", 15, INK, true);
        oneLine(resumeTitle);
        resumeDetail = label("", 12, MUTED, false);
        oneLine(resumeDetail);
        resume.addView(resumeTitle);
        resume.addView(resumeDetail, stacked(2));
        resumeCard.addView(resume, new LinearLayout.LayoutParams(0, -2, 1f));
        resumeCard.addView(button("继续", "resume", false), new LinearLayout.LayoutParams(dp(64), dp(32)));
        tasks.addView(resumeCard, stacked(10));

        LinearLayout companion = column();
        companion.setPadding(dp(9), dp(8), dp(9), dp(8));
        companion.setBackground(card(CARD, BORDER, 12));
        portrait = new PetPortrait(context);
        portrait.setBackground(card(0xFFFBEED4, 0xFFFBEED4, 12));
        portrait.setClipToOutline(true);
        portrait.setOnClickListener(v -> action("pet"));
        companion.addView(portrait, new LinearLayout.LayoutParams(-1, 0, 1f));
        LinearLayout petFooter = row();
        petName = label("", 16, INK, true);
        petFooter.addView(petName, new LinearLayout.LayoutParams(0, -2, 1f));
        petFooter.addView(button("摸摸它", "pet", false), new LinearLayout.LayoutParams(dp(68), dp(32)));
        companion.addView(petFooter, stacked(3));
        LinearLayout.LayoutParams companionLp = new LinearLayout.LayoutParams(0, -1, 1f);
        companionLp.leftMargin = dp(12);
        desk.addView(companion, companionLp);
        installPanel(0, desk);

        LinearLayout learn = grid(1);
        LinearLayout row = gridRow(learn);
        tile(row, "今日作业", "查看今日清单", "todos");
        tile(row, "语文", "拼音、识字与阅读", "cn");
        tile(row, "英语", "词卡和跟读", "en");
        tile(row, "数学", "练习与口算", "math");
        row = gridRow(learn);
        tile(row, "我的教材", "阅读与练习", "textbooks");
        mistakes = tile(row, "错题本", "回顾错题", "mistakes");
        tile(row, "AI 老师", "开口问问题", "ai");
        row.addView(new View(context), weightedTile());

        LinearLayout rest = grid(2);
        row = gridRow(rest);
        tile(row, "专注计时", "为一件小事专注", "focus");
        tile(row, "听故事", "听听喜欢的故事", "story");
        music = tile(row, "音乐熏听", "挑一张喜欢的歌单", "music");
        row = gridRow(rest);
        tile(row, "桌宠陪伴", "和你的伙伴玩一会儿", "pet");
        tile(row, "夜间时钟", "进入夜间模式", "night");
        tile(row, "护眼休息", "让眼睛放松一下", "eyes");

        LinearLayout more = grid(3);
        row = gridRow(more);
        stars = tile(row, "成长星星", "", "stars");
        tile(row, "亮度与音量", "调整设备", "controls");
        sync = tile(row, "打卡同步", "", "sync");
        if (wakeAvailable) {
            wake = tile(row, "语音唤醒", "查看检测状态", "wake");
        } else {
            tile(row, "语音提问", "按住说话或开始对话", "ai");
            wake = null;
        }
        row = gridRow(more);
        tile(row, "家长设置", "连接、档案和偏好", "parents");
        update = tile(row, "检查更新", "无线 OTA", "update");
        tile(row, "切换小爱桌面", "返回原厂桌面", "switch");
        row.addView(new View(context), weightedTile());

        LinearLayout navigation = row();
        for (int i = 0; i < TABS.length; i++) {
            final int destination = i;
            TextView tab = button(TABS[i], "", false);
            tab.setOnClickListener(v -> {
                selectSection(destination);
                if (listener != null) listener.onSectionChanged(destination);
            });
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, -1, 1f);
            if (i > 0) lp.leftMargin = dp(8);
            navigation.addView(tab, lp);
            tabs[i] = tab;
        }
        LinearLayout.LayoutParams nav = new LinearLayout.LayoutParams(-1, dp(33));
        nav.topMargin = dp(12);
        shell.addView(navigation, nav);
        selectSection(0);
    }

    public void selectSection(int index) {
        section = index >= 0 && index < TABS.length ? index : 0;
        for (int i = 0; i < TABS.length; i++) {
            boolean selected = i == section;
            panels[i].setVisibility(selected ? VISIBLE : GONE);
            tabs[i].setBackground(touchBackground(selected ? SOFT_GREEN : CARD,
                    selected ? SOFT_GREEN : BORDER, 8));
            tabs[i].setTextColor(selected ? GREEN : INK);
            tabs[i].setSelected(selected);
        }
        updateTitle();
    }

    public void restoreScroll(final int y) {
        taskScroll.post(() -> taskScroll.scrollTo(0, Math.max(0, y)));
    }

    public void setClock(String time, String date, String weekday) {
        if (!TextUtils.equals(clock.getText(), time)) clock.setText(time);
        if (!TextUtils.equals(clockDate.getText(), date)) clockDate.setText(date);
        clockWeekday = weekday;
        updateClockDetail();
    }

    private void updateClockDetail() {
        String display = clockWeekday;
        if (offline) display = display.isEmpty() ? "离线" : "离线 · " + display;
        if (!TextUtils.equals(clockDetail.getText(), display)) clockDetail.setText(display);
    }

    public void setWakeStatus(String status) {
        if (wake != null && !TextUtils.equals(wake.getText(), status)) wake.setText(status);
    }

    public void bind(Model m) {
        childName = m.childName == null ? "" : m.childName.trim();
        updateTitle();
        offline = m.offline;
        if (clock.getText().length() == 0 && !TextUtils.equals(clockDate.getText(), m.date)) clockDate.setText(m.date);
        updateClockDetail();
        clockGroup.setContentDescription("打卡同步：" + m.syncHint);
        taskTitle.setText(m.taskTitle);
        taskDetail.setText(m.taskDetail);
        taskButton.setText(m.taskButton);
        taskCount.setText(m.total > 0 ? "已完成 " + m.done + " / " + m.total : "暂无任务");
        progress.bind(m.done, m.total);
        resumeCard.setVisibility(m.resumeTitle.isEmpty() ? GONE : VISIBLE);
        resumeTitle.setText(m.resumeTitle);
        resumeDetail.setText(m.resumeDetail);
        portrait.bind(m.petKind, m.allDone);
        petName.setText(DeskPetView.nameFor(m.petKind));
        stars.setText(m.stars + " 颗 · 连续 " + m.streak + " 天");
        sync.setText(m.syncHint);
        mistakes.setText(m.mistakes > 0 ? m.mistakes + " 道待复习" : "回顾错题");
        music.setText(m.playlists > 0 ? m.playlists + " 张歌单" : "挑一张喜欢的歌单");
        update.setText(m.updateAvailable ? "有新版本可安装" : "无线 OTA");
    }

    private void updateTitle() {
        if (section != 0) {
            title.setText(TABS[section]);
        } else {
            title.setText("学习桌");
            title.setContentDescription(childName.isEmpty() || "默认宝贝".equals(childName)
                    ? "学习桌" : childName + "的学习桌");
        }
        if (section != 0) title.setContentDescription(TABS[section]);
    }

    private void installPanel(int index, View panel) {
        panels[index] = panel;
        panes.addView(panel, new FrameLayout.LayoutParams(-1, -1));
    }

    private LinearLayout grid(int index) {
        ScrollView scroll = new ScrollView(getContext());
        scroll.setVerticalScrollBarEnabled(false);
        LinearLayout column = column();
        scroll.addView(column, new ScrollView.LayoutParams(-1, -2));
        installPanel(index, scroll);
        return column;
    }

    private LinearLayout gridRow(LinearLayout grid) {
        LinearLayout row = row();
        LinearLayout.LayoutParams lp = stacked(grid.getChildCount() == 0 ? 0 : 10);
        grid.addView(row, lp);
        return row;
    }

    private TextView tile(LinearLayout row, String heading, String description, String action) {
        LinearLayout tile = column();
        tile.setMinimumHeight(dp(79));
        tile.setGravity(Gravity.CENTER_VERTICAL);
        tile.setPadding(dp(10), dp(9), dp(10), dp(9));
        tile.setBackground(touchBackground(CARD, BORDER, 12));
        tile.setOnClickListener(v -> action(action));
        tile.addView(label(heading, 14.5f, INK, true));
        TextView sub = label(description, 11.5f, MUTED, false);
        sub.setMaxLines(2);
        sub.setEllipsize(TextUtils.TruncateAt.END);
        tile.addView(sub, stacked(4));
        LinearLayout.LayoutParams lp = weightedTile();
        if (row.getChildCount() != 0) lp.leftMargin = dp(8);
        row.addView(tile, lp);
        return sub;
    }

    private void action(String action) { if (listener != null) listener.onAction(action); }
    private int dp(float size) { return Theme.dp(getContext(), size); }
    private LinearLayout.LayoutParams stacked(float margin) {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(-1, -2);
        lp.topMargin = dp(margin);
        return lp;
    }
    private LinearLayout.LayoutParams weightedTile() { return new LinearLayout.LayoutParams(0, -2, 1f); }
    private LinearLayout column() {
        LinearLayout l = new LinearLayout(getContext());
        l.setOrientation(LinearLayout.VERTICAL);
        return l;
    }
    private LinearLayout row() {
        LinearLayout l = new LinearLayout(getContext());
        l.setOrientation(LinearLayout.HORIZONTAL);
        l.setGravity(Gravity.CENTER_VERTICAL);
        return l;
    }
    private TextView label(String value, float size, int color, boolean bold) {
        TextView text = new TextView(getContext());
        text.setText(value);
        text.setTextSize(size);
        text.setTextColor(color);
        if (bold) text.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
        return text;
    }
    private static void oneLine(TextView text) {
        text.setSingleLine(true);
        text.setEllipsize(TextUtils.TruncateAt.END);
    }
    private TextView button(String value, String action, boolean primary) {
        TextView button = label(value, 13.5f, primary ? 0xFFFFFBF4 : INK, true);
        oneLine(button);
        button.setGravity(Gravity.CENTER);
        button.setPadding(dp(4), 0, dp(4), 0);
        button.setBackground(touchBackground(primary ? PRIMARY : CARD, primary ? PRIMARY : BORDER, 8));
        button.setOnClickListener(v -> action(action));
        return button;
    }
    private android.graphics.drawable.GradientDrawable card(int fill, int border, float radius) {
        return Theme.box(getContext(), fill, border, .75f, radius);
    }
    private RippleDrawable touchBackground(int fill, int border, float radius) {
        return new RippleDrawable(ColorStateList.valueOf(Theme.ripple()), card(fill, border, radius),
                Theme.box(getContext(), -1, 0, 0, radius));
    }

    private static final class ProgressRule extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF bar = new RectF();
        private int done, total;
        ProgressRule(Context context) { super(context); }
        void bind(int done, int total) {
            this.done = Math.max(0, done);
            this.total = Math.max(0, total);
            setContentDescription("今日作业完成 " + done + " 项，共 " + total + " 项");
            invalidate();
        }
        @Override protected void onDraw(Canvas canvas) {
            float radius = getHeight() / 2f;
            paint.setColor(BORDER);
            bar.set(0, 0, getWidth(), getHeight());
            canvas.drawRoundRect(bar, radius, radius, paint);
            if (total > 0 && done > 0) {
                bar.right = Math.min(1f, (float) done / total) * getWidth();
                paint.setColor(GREEN);
                canvas.drawRoundRect(bar, radius, radius, paint);
            }
        }
    }

    public static final class PetPortrait extends View {
        private final DeskPetView art;
        public PetPortrait(Context context) {
            super(context);
            art = new DeskPetView(context);
            art.setPoseRenderer(new PetArtwork(context.getResources()));
        }
        public void bind(String kind, boolean crown) {
            art.setPetKind(kind);
            art.setCrownUnlocked(crown);
            setContentDescription(art.getPetName());
            invalidate();
        }
        @Override protected void onDraw(Canvas canvas) { art.drawPortrait(canvas, getWidth(), getHeight()); }
    }
}
