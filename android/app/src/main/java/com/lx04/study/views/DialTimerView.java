package com.lx04.study.views;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.view.View;

import com.lx04.study.Theme;

/**
 * Braun-inspired minimalist hardware dial timer view.
 */
public class DialTimerView extends View {
    private float progress = 1f;
    private String timeText = "20:00";

    private final Paint fillPaint;
    private final Paint ringBgPaint;
    private final Paint ringFgPaint;
    private final Paint outerPaint;
    private final Paint textPaint;

    public DialTimerView(Context ctx) {
        super(ctx);
        float d = ctx.getResources().getDisplayMetrics().density;

        fillPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        fillPaint.setStyle(Paint.Style.FILL);

        outerPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        outerPaint.setStyle(Paint.Style.STROKE);
        outerPaint.setStrokeWidth(2f * d);

        ringBgPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        ringBgPaint.setStyle(Paint.Style.STROKE);
        ringBgPaint.setStrokeWidth(6f * d);

        ringFgPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        ringFgPaint.setStyle(Paint.Style.STROKE);
        ringFgPaint.setStrokeWidth(6f * d);
        ringFgPaint.setStrokeCap(Paint.Cap.BUTT);

        textPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        textPaint.setTextAlign(Paint.Align.CENTER);
        textPaint.setTypeface(Typeface.create(Typeface.MONOSPACE, Typeface.BOLD));
    }

    public void setTimer(float progress, String timeText) {
        this.progress = Math.max(0f, Math.min(1f, progress));
        this.timeText = timeText;
        invalidate();
    }

    @Override
    protected void onDraw(Canvas c) {
        float w = getWidth();
        float h = getHeight();
        float d = getResources().getDisplayMetrics().density;
        float r = Math.min(w, h) / 2f - 4f * d;
        float cx = w / 2f;
        float cy = h / 2f;

        fillPaint.setColor(Theme.paperCard());
        outerPaint.setColor(Theme.ink());
        ringBgPaint.setColor(Theme.rule());
        ringFgPaint.setColor(Theme.accent());
        textPaint.setColor(Theme.ink());

        c.drawCircle(cx, cy, r, fillPaint);
        c.drawCircle(cx, cy, r, outerPaint);

        float arcR = r - 9f * d;
        RectF oval = new RectF(cx - arcR, cy - arcR, cx + arcR, cy + arcR);
        c.drawArc(oval, 0, 360, false, ringBgPaint);
        c.drawArc(oval, -90, 360f * progress, false, ringFgPaint);

        textPaint.setTextSize(r * 0.42f);
        Paint.FontMetrics fm = textPaint.getFontMetrics();
        float off = -(fm.ascent + fm.descent) / 2f;
        c.drawText(timeText, cx, cy + off, textPaint);
    }
}
