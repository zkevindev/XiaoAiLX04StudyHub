package com.lx04.study.views;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Typeface;
import android.view.View;

import com.lx04.study.Theme;

/**
 * English 4-line exercise notebook view (四线三格).
 */
public class EnglishLineView extends View {
    private String word = "";
    private final Paint guidePaint;
    private final Paint midPaint;
    private final Paint basePaint;
    private final Paint textPaint;

    public EnglishLineView(Context ctx) {
        super(ctx);
        float d = ctx.getResources().getDisplayMetrics().density;
        guidePaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        guidePaint.setStrokeWidth(1f * d);
        midPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        midPaint.setStrokeWidth(1f * d);
        basePaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        basePaint.setStrokeWidth(1.4f * d);

        textPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        textPaint.setTextAlign(Paint.Align.CENTER);
        textPaint.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
    }

    public void setWord(String word) {
        this.word = word == null ? "" : word;
        invalidate();
    }

    @Override
    protected void onDraw(Canvas c) {
        float w = getWidth();
        float h = getHeight();
        float d = getResources().getDisplayMetrics().density;

        guidePaint.setColor(Theme.guide());
        midPaint.setColor(Theme.rule());
        basePaint.setColor(Theme.accent());
        textPaint.setColor(Theme.ink());

        float pad = 24f * d;
        float topLine = h * 0.20f;
        float midLine = h * 0.43f;
        float baseLine = h * 0.72f;
        float botLine = h * 0.90f;

        c.drawLine(pad, topLine, w - pad, topLine, guidePaint);
        c.drawLine(pad, midLine, w - pad, midLine, midPaint);
        c.drawLine(pad, baseLine, w - pad, baseLine, basePaint);
        c.drawLine(pad, botLine, w - pad, botLine, guidePaint);

        float textSize = Math.min(h * 0.62f, 56f * d);
        textPaint.setTextSize(textSize);
        float tw = textPaint.measureText(word);
        if (tw > w - pad * 2.4f && tw > 0) {
            textPaint.setTextSize(textSize * ((w - pad * 2.4f) / tw));
        }
        c.drawText(word, w / 2f, baseLine - 2f * d, textPaint);
    }
}
