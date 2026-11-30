package com.lx04.study.views;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.DashPathEffect;
import android.graphics.Paint;
import android.graphics.Typeface;
import android.view.View;

import com.lx04.study.Theme;

/**
 * Traditional Chinese Tianzige (田字格) dictation view with pinyin line and mask toggle.
 */
public class TianzigeView extends View {
    private String word = "";
    private String[] pinyins = new String[0];
    private boolean masked = false;
    private boolean showPinyin = true;

    private final Paint borderPaint;
    private final Paint fillPaint;
    private final Paint dashPaint;
    private final Paint charPaint;
    private final Paint pinyinPaint;

    public TianzigeView(Context ctx) {
        super(ctx);
        float d = ctx.getResources().getDisplayMetrics().density;

        borderPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        borderPaint.setStyle(Paint.Style.STROKE);
        borderPaint.setStrokeWidth(1.5f * d);

        fillPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        fillPaint.setStyle(Paint.Style.FILL);

        dashPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        dashPaint.setStyle(Paint.Style.STROKE);
        dashPaint.setStrokeWidth(1f * d);
        dashPaint.setPathEffect(new DashPathEffect(new float[]{4f * d, 3f * d}, 0));

        charPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        charPaint.setTextAlign(Paint.Align.CENTER);
        charPaint.setTypeface(Typeface.SERIF);

        pinyinPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        pinyinPaint.setTextAlign(Paint.Align.CENTER);
        pinyinPaint.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
    }

    public void setContent(String word, String pinyinStr, boolean showPinyin) {
        this.word = word == null ? "" : word.trim();
        this.showPinyin = showPinyin;
        if (pinyinStr != null && !pinyinStr.trim().isEmpty()) {
            this.pinyins = pinyinStr.trim().split("\\s+");
        } else {
            this.pinyins = new String[0];
        }
        invalidate();
    }

    public void setMasked(boolean masked) {
        this.masked = masked;
        invalidate();
    }

    public boolean isMasked() {
        return masked;
    }

    @Override
    protected void onDraw(Canvas c) {
        int n = Math.max(1, Math.min(word.length(), 6));
        float w = getWidth();
        float h = getHeight();
        float d = getResources().getDisplayMetrics().density;

        borderPaint.setColor(Theme.accent());
        fillPaint.setColor(Theme.paperCard());
        dashPaint.setColor(Theme.guide());
        charPaint.setColor(Theme.ink());
        pinyinPaint.setColor(Theme.accent());

        float pinyinH = showPinyin ? 32f * d : 0f;
        float gap = 12f * d;
        float maxBoxW = (w - gap * (n - 1) - 16f * d) / n;
        float maxBoxH = h - pinyinH - 8f * d;
        float boxSize = Math.min(Math.min(maxBoxW, maxBoxH), 116f * d);
        if (boxSize < 44f * d) boxSize = 44f * d;

        float totalW = n * boxSize + (n - 1) * gap;
        float startX = (w - totalW) / 2f;
        float boxTop = (h - (boxSize + pinyinH)) / 2f + pinyinH;

        charPaint.setTextSize(boxSize * 0.70f);
        pinyinPaint.setTextSize(20f * d);
        Paint.FontMetrics fm = charPaint.getFontMetrics();
        float textCenterOffset = -(fm.ascent + fm.descent) / 2f;

        for (int i = 0; i < n; i++) {
            float left = startX + i * (boxSize + gap);
            float right = left + boxSize;
            float bottom = boxTop + boxSize;
            float cx = (left + right) / 2f;
            float cy = (boxTop + bottom) / 2f;

            if (showPinyin && i < pinyins.length) {
                c.drawText(pinyins[i], cx, boxTop - 7f * d, pinyinPaint);
            }

            c.drawRect(left, boxTop, right, bottom, fillPaint);
            c.drawLine(cx, boxTop, cx, bottom, dashPaint);
            c.drawLine(left, cy, right, cy, dashPaint);
            c.drawRect(left, boxTop, right, bottom, borderPaint);

            if (!masked && i < word.length()) {
                c.drawText(String.valueOf(word.charAt(i)), cx, cy + textCenterOffset, charPaint);
            }
        }
    }
}
