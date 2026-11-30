package com.lx04.study.views;

import android.content.Context;
import android.content.res.ColorStateList;
import android.graphics.Typeface;
import android.graphics.drawable.RippleDrawable;
import android.text.TextUtils;
import android.view.Gravity;
import android.widget.LinearLayout;
import android.widget.TextView;

import com.lx04.study.Theme;

/** Companion screen with an animated illustration and native controls. */
public final class PetCompanionView extends LinearLayout {
    private static final int PAPER = 0xFFF4EFE6, CARD = 0xFFFFFBF4, BORDER = 0xFFDED0C0;
    private static final int INK = 0xFF332822, MUTED = 0xFF68574E, GREEN = 0xFF285B4C;
    private static final String RETURN_TO_STANDBY = "回到待机";
    private final DeskPetView pet;
    private final TextView state, name, caption, overview, feed, sleep, standby;
    private final Runnable clearStandbyFeedback;

    public PetCompanionView(Context context, DeskPetView pet, Runnable back, Runnable choose, Runnable stopSpeech) {
        super(context);
        this.pet = pet;
        setOrientation(VERTICAL);
        setPadding(dp(16), dp(10), dp(16), dp(8));
        setBackgroundColor(PAPER);

        LinearLayout header = row();
        header.addView(button("‹ 返回", back), new LayoutParams(dp(68), -1));
        TextView title = label("桌宠陪伴", 24, INK, true);
        LayoutParams titleLp = new LayoutParams(0, -2, 1f);
        titleLp.leftMargin = dp(12);
        header.addView(title, titleLp);
        standby = button(RETURN_TO_STANDBY, () -> resetToStandby(stopSpeech));
        clearStandbyFeedback = () -> standby.setText(RETURN_TO_STANDBY);
        header.addView(standby, new LayoutParams(dp(100), -1));
        addView(header, new LayoutParams(-1, dp(34)));

        LinearLayout body = row();
        body.setPadding(dp(10), dp(7), dp(16), dp(7));
        body.setBackground(Theme.box(context, CARD, BORDER, .75f, 12));
        pet.setPoseRenderer(new PetArtwork(context.getResources()));
        body.addView(pet, new LayoutParams(0, -1, .48f));

        LinearLayout copy = new LinearLayout(context);
        copy.setOrientation(VERTICAL);
        copy.setGravity(Gravity.CENTER_VERTICAL);
        state = label("", 12, GREEN, true);
        state.setPadding(dp(8), dp(3), dp(8), dp(3));
        state.setBackground(Theme.box(context, 0xFFE3ECE1, 0, 0, 14));
        copy.addView(state, new LayoutParams(-2, -2));
        name = label("", 32, INK, true);
        copy.addView(name, stacked(8));
        caption = label("", 15, MUTED, false);
        caption.setMaxLines(3);
        caption.setEllipsize(TextUtils.TruncateAt.END);
        copy.addView(caption, stacked(5));
        TextView pick = button("换伙伴", () -> {
            stopSpeech.run();
            choose.run();
        });
        LayoutParams pickLp = new LayoutParams(dp(96), dp(32));
        pickLp.topMargin = dp(10);
        copy.addView(pick, pickLp);
        overview = label("", 11, MUTED, false);
        overview.setSingleLine(true);
        overview.setEllipsize(TextUtils.TruncateAt.END);
        copy.addView(overview, stacked(5));
        LayoutParams copyLp = new LayoutParams(0, -1, .52f);
        copyLp.leftMargin = dp(17);
        body.addView(copy, copyLp);
        LayoutParams bodyLp = new LayoutParams(-1, 0, 1f);
        bodyLp.topMargin = dp(8);
        addView(body, bodyLp);

        LinearLayout actions = row();
        actions.addView(button("摸摸头", pet::triggerPetting), new LayoutParams(0, -1, 1f));
        feed = button("", pet::triggerFeed);
        actions.addView(feed, actionSlot());
        actions.addView(button("玩球", pet::triggerPlay), actionSlot());
        sleep = button("睡觉", () -> {
            stopSpeech.run();
            pet.toggleSleep();
        });
        actions.addView(sleep, actionSlot());
        LayoutParams actionsLp = new LayoutParams(-1, dp(34));
        actionsLp.topMargin = dp(10);
        addView(actions, actionsLp);
        refreshPose();
    }

    public void refreshPose() {
        standby.removeCallbacks(clearStandbyFeedback);
        clearStandbyFeedback.run();
        state.setText(pet.getPoseLabel());
        name.setText(pet.getPetName());
        caption.setText(pet.getCaption());
        feed.setText("喂" + pet.getSnackName());
        sleep.setText(pet.isSleeping() ? "叫醒" : "睡觉");
    }

    private void resetToStandby(Runnable stopSpeech) {
        stopSpeech.run();
        pet.returnToIdle();
        standby.removeCallbacks(clearStandbyFeedback);
        standby.setText("已回到待机");
        standby.announceForAccessibility("已回到待机");
        standby.postDelayed(clearStandbyFeedback, 1600L);
    }

    @Override protected void onDetachedFromWindow() {
        standby.removeCallbacks(clearStandbyFeedback);
        super.onDetachedFromWindow();
    }

    public void setOverview(String value) {
        if (!TextUtils.equals(overview.getText(), value)) overview.setText(value);
    }

    private int dp(float dp) { return Theme.dp(getContext(), dp); }
    private LinearLayout row() {
        LinearLayout row = new LinearLayout(getContext());
        row.setOrientation(HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        return row;
    }
    private LayoutParams stacked(float margin) {
        LayoutParams lp = new LayoutParams(-1, -2);
        lp.topMargin = dp(margin);
        return lp;
    }
    private LayoutParams actionSlot() {
        LayoutParams lp = new LayoutParams(0, -1, 1f);
        lp.leftMargin = dp(8);
        return lp;
    }
    private TextView label(String value, float size, int color, boolean bold) {
        TextView v = new TextView(getContext());
        v.setText(value);
        v.setTextSize(size);
        v.setTextColor(color);
        if (bold) v.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
        return v;
    }
    private TextView button(String value, Runnable clicked) {
        TextView v = label(value, 13.5f, INK, true);
        v.setGravity(Gravity.CENTER);
        v.setSingleLine(true);
        v.setEllipsize(TextUtils.TruncateAt.END);
        v.setBackground(new RippleDrawable(ColorStateList.valueOf(Theme.ripple()),
                Theme.box(getContext(), CARD, BORDER, .75f, 8),
                Theme.box(getContext(), -1, 0, 0, 8)));
        v.setOnClickListener(view -> clicked.run());
        return v;
    }
}
