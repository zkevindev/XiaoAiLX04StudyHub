package com.lx04.study.views;

import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.os.SystemClock;
import android.text.TextPaint;
import android.text.TextUtils;
import android.view.View;

import com.lx04.study.Theme;

/** A brief completion check followed by a quiet, readable confirmation. */
public class CelebrationOverlayView extends View {
    private static final long INTRO_MS = 520L, REWARD_PULSE_MS = 230L, VISIBLE_MS = 3600L;
    private static final int MINT = 0xFFE0EAE0, GOLD_PAPER = 0xFFF7E8C7, GOLD_INK = 0xFF78500E;
    private static final int[] SPARK_COLORS = {0xFF6F9E88, 0xFFD5A146, 0xFFC97D62};

    private final Paint fill = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint stroke = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final TextPaint titlePaint = new TextPaint(Paint.ANTI_ALIAS_FLAG);
    private final TextPaint detailPaint = new TextPaint(Paint.ANTI_ALIAS_FLAG);
    private final TextPaint statusPaint = new TextPaint(Paint.ANTI_ALIAS_FLAG);
    private final RectF card = new RectF();
    private final RectF chip = new RectF();
    private final Path star = new Path();
    private final float[] sparkX = new float[12], sparkY = new float[12];
    private final Runnable hide = this::dismiss;
    private final float density;

    private boolean active, task, resolved, motion;
    private int stars;
    private long startMs, rewardMs = -1L;
    private String headline = "", detail = "", status = "";
    private String fittedHeadline = "", fittedDetail = "";

    public CelebrationOverlayView(Context context) {
        super(context);
        density = getResources().getDisplayMetrics().density;
        float fontScale = Math.min(1.30f, getResources().getDisplayMetrics().scaledDensity / density);
        titlePaint.setTextAlign(Paint.Align.CENTER);
        titlePaint.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
        titlePaint.setTextSize(22f * fontScale);
        detailPaint.setTextAlign(Paint.Align.CENTER);
        detailPaint.setTextSize(14f * fontScale);
        statusPaint.setTextAlign(Paint.Align.CENTER);
        statusPaint.setTypeface(titlePaint.getTypeface());
        statusPaint.setTextSize(12f * fontScale);
        stroke.setStyle(Paint.Style.STROKE);
        stroke.setStrokeCap(Paint.Cap.ROUND);
        for (int i = 0; i < sparkX.length; i++) {
            double angle = Math.PI * 2.0 * i / sparkX.length;
            sparkX[i] = (float) Math.cos(angle);
            sparkY[i] = (float) Math.sin(angle);
        }
        for (int i = 0; i < 10; i++) {
            double angle = -Math.PI / 2.0 + i * Math.PI / 5.0;
            float radius = (i & 1) == 0 ? 1f : .48f;
            float x = (float) Math.cos(angle) * radius, y = (float) Math.sin(angle) * radius;
            if (i == 0) star.moveTo(x, y);
            else star.lineTo(x, y);
        }
        star.close();
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_YES);
        setAccessibilityLiveRegion(ACCESSIBILITY_LIVE_REGION_POLITE);
        setFocusable(true);
        setOnClickListener(view -> dismiss());
        setVisibility(GONE);
    }

    public void celebrate(String headline, String subline) {
        show(headline, subline, false);
    }

    public void celebrateTask(String headline, String subline) {
        show(headline, subline, true);
    }

    private void show(String headline, String subline, boolean task) {
        removeCallbacks(hide);
        this.headline = headline == null ? "" : headline;
        detail = subline == null ? "" : subline;
        this.task = task;
        resolved = false;
        stars = 0;
        rewardMs = -1L;
        status = task ? "已存到音箱 · 待同步" : "";
        fittedHeadline = TextUtils.ellipsize(this.headline, titlePaint, 302f,
                TextUtils.TruncateAt.END).toString();
        fittedDetail = TextUtils.ellipsize(detail, detailPaint, 298f,
                TextUtils.TruncateAt.END).toString();
        updateDescription();
        startMs = SystemClock.uptimeMillis();
        motion = ValueAnimator.areAnimatorsEnabled();
        active = true;
        setVisibility(VISIBLE);
        bringToFront();
        postDelayed(hide, VISIBLE_MS);
        invalidate();
    }

    /** Updates the displayed task without replaying its completion feedback. */
    public void settleTask(boolean completed, int earnedStars) {
        if (!active || !task || resolved) return;
        resolved = true;
        stars = completed ? Math.max(0, earnedStars) : 0;
        if (stars > 0) {
            status = "获得 " + stars + " 颗星星";
            rewardMs = SystemClock.uptimeMillis();
        } else {
            status = completed ? "打卡已同步" : "已同步家长更新";
        }
        updateDescription();
        invalidate();
    }

    public void dismiss() {
        active = false;
        removeCallbacks(hide);
        setVisibility(GONE);
    }

    private void updateDescription() {
        setContentDescription(headline + (detail.isEmpty() ? "" : "，" + detail)
                + (status.isEmpty() ? "" : "，" + status));
    }

    @Override protected void onDetachedFromWindow() {
        if (active) dismiss();
        super.onDetachedFromWindow();
    }

    @Override protected void onWindowVisibilityChanged(int visibility) {
        super.onWindowVisibilityChanged(visibility);
        if (visibility != VISIBLE && active) dismiss();
    }

    @Override protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        if (!active) return;
        long now = SystemClock.uptimeMillis();
        boolean animate = motion && ValueAnimator.areAnimatorsEnabled();
        float intro = animate ? unit((now - startMs) / (float) INTRO_MS) : 1f;
        float reward = animate && rewardMs >= 0L ? unit((now - rewardMs) / (float) REWARD_PULSE_MS) : 1f;
        float width = getWidth(), height = getHeight();
        float size = Math.min(density, Math.min(width / 398f, height / 216f));
        if (size <= 0f) return;

        fill.setColor(0xFF332822);
        fill.setAlpha(Math.round(66f * easeOut(intro)));
        canvas.drawRect(0f, 0f, width, height, fill);
        canvas.save();
        canvas.translate(width / 2f, height / 2f + size * (1f - easeOut(intro)) * 9f);
        float scale = size * (.955f + .045f * easeOut(intro) + .014f * pulse(intro));
        canvas.scale(scale, scale);

        card.set(-174f, task ? -94f : -80f, 174f, task ? 94f : 80f);
        fill.setColor(Theme.paperCard());
        canvas.drawRoundRect(card, 14f, 14f, fill);
        stroke.setColor(Theme.rule());
        stroke.setStrokeWidth(1.25f);
        canvas.drawRoundRect(card, 14f, 14f, stroke);

        float badgeY = task ? -47f : -33f;
        if (intro < 1f) drawSparks(canvas, badgeY, intro);
        drawCheck(canvas, badgeY, intro);

        titlePaint.setColor(Theme.ink());
        detailPaint.setColor(Theme.ink2());
        canvas.drawText(fittedHeadline, 0f, task ? 14f : 28f, titlePaint);
        canvas.drawText(fittedDetail, 0f, task ? 41f : 55f, detailPaint);
        if (task) drawStatus(canvas, reward);
        canvas.restore();

        if (intro < 1f || reward < 1f) postInvalidateOnAnimation();
    }

    private void drawSparks(Canvas canvas, float y, float progress) {
        float burst = easeOut(unit((progress - .12f) / .88f));
        float opacity = unit((progress - .10f) * 6f) * (1f - burst);
        if (opacity <= 0f) return;
        for (int i = 0; i < sparkX.length; i++) {
            float distance = 25f + burst * (i % 2 == 0 ? 20f : 15f);
            float x = sparkX[i] * distance;
            float dy = y + sparkY[i] * distance;
            fill.setColor(SPARK_COLORS[i % SPARK_COLORS.length]);
            fill.setAlpha(Math.round(212f * opacity));
            canvas.drawCircle(x, dy, i % 2 == 0 ? 2f : 1.35f, fill);
        }
    }

    private void drawCheck(Canvas canvas, float y, float progress) {
        float stamp = easeOut(unit(progress * 2f));
        fill.setColor(MINT);
        canvas.drawCircle(0f, y, 23f + stamp * 3f, fill);
        stroke.setColor(Theme.ok());
        stroke.setStrokeWidth(3.3f);
        float check = unit((progress - .15f) / .64f);
        float shortLine = unit(check / .40f);
        float longLine = unit((check - .40f) / .60f);
        if (shortLine > 0f) {
            canvas.drawLine(-10f, y + 1f, -10f + 7f * shortLine, y + 1f + 7f * shortLine, stroke);
        }
        if (longLine > 0f) {
            canvas.drawLine(-3f, y + 8f, -3f + 14f * longLine, y + 8f - 16f * longLine, stroke);
        }
    }

    private void drawStatus(Canvas canvas, float progress) {
        float width = statusPaint.measureText(status);
        float padding = stars > 0 ? 21f : 13f;
        canvas.save();
        canvas.translate(0f, 66f);
        float scale = 1f + .075f * pulse(progress);
        canvas.scale(scale, scale);
        chip.set(-width / 2f - padding, -12f, width / 2f + padding, 12f);
        fill.setColor(stars > 0 ? GOLD_PAPER : MINT);
        canvas.drawRoundRect(chip, 12f, 12f, fill);
        statusPaint.setColor(stars > 0 ? GOLD_INK : Theme.ok());
        canvas.drawText(status, stars > 0 ? 7f : 0f, 4.5f, statusPaint);
        if (stars > 0) {
            canvas.translate(-width / 2f - 4f, -.5f);
            canvas.scale(6f, 6f);
            fill.setColor(GOLD_INK);
            canvas.drawPath(star, fill);
        }
        canvas.restore();
    }

    private static float unit(float value) {
        return Math.max(0f, Math.min(1f, value));
    }

    private static float easeOut(float value) {
        float remaining = 1f - value;
        return 1f - remaining * remaining * remaining;
    }

    private static float pulse(float value) {
        return 4f * value * (1f - value);
    }
}
