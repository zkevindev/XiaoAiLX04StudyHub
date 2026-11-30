package com.lx04.study.views;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.DashPathEffect;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.RectF;
import android.view.View;

/**
 * Crisp 1.6dp monochrome geometric vector icons (zero emoji).
 */
public class IconView extends View {
    public static final int ICON_TODO = 1;
    public static final int ICON_ENGLISH = 2;
    public static final int ICON_CHINESE = 3;
    public static final int ICON_MATH = 4;
    public static final int ICON_CLOCK = 5;
    public static final int ICON_MUSIC = 6;
    public static final int ICON_MIC = 7;
    public static final int ICON_GEAR = 8;

    private final int kind;
    private final Paint p;
    private final Paint dashP;

    public IconView(Context ctx, int kind, int color) {
        super(ctx);
        this.kind = kind;
        float d = ctx.getResources().getDisplayMetrics().density;
        p = new Paint(Paint.ANTI_ALIAS_FLAG);
        p.setStyle(Paint.Style.STROKE);
        p.setStrokeWidth(1.6f * d);
        p.setStrokeCap(Paint.Cap.ROUND);
        p.setStrokeJoin(Paint.Join.ROUND);
        p.setColor(color);

        dashP = new Paint(p);
        dashP.setStrokeWidth(1.0f * d);
        dashP.setPathEffect(new DashPathEffect(new float[]{2f * d, 2f * d}, 0));
    }

    public void setColor(int color) {
        p.setColor(color);
        dashP.setColor(color);
        invalidate();
    }

    @Override
    protected void onDraw(Canvas c) {
        float w = getWidth();
        float h = getHeight();
        float u = Math.min(w, h) / 24f;
        c.save();
        c.translate((w - 24f * u) / 2f, (h - 24f * u) / 2f);

        switch (kind) {
            case ICON_TODO:
                c.drawRoundRect(new RectF(3*u, 3*u, 21*u, 21*u), 2.5f*u, 2.5f*u, p);
                Path chk = new Path();
                chk.moveTo(7.5f*u, 12.2f*u);
                chk.lineTo(10.8f*u, 15.5f*u);
                chk.lineTo(16.8f*u, 8.8f*u);
                c.drawPath(chk, p);
                break;

            case ICON_ENGLISH:
                c.drawLine(4*u, 19*u, 20*u, 19*u, p);
                Path a = new Path();
                a.moveTo(6*u, 15.5f*u);
                a.lineTo(10*u, 5.5f*u);
                a.lineTo(14*u, 15.5f*u);
                c.drawPath(a, p);
                c.drawLine(7.5f*u, 12*u, 12.5f*u, 12*u, p);
                c.drawLine(15.5f*u, 11.5f*u, 20*u, 11.5f*u, p);
                c.drawLine(17.75f*u, 9.2f*u, 17.75f*u, 14.5f*u, p);
                break;

            case ICON_CHINESE:
                c.drawRect(4*u, 4*u, 20*u, 20*u, p);
                c.drawLine(12*u, 4*u, 12*u, 20*u, dashP);
                c.drawLine(4*u, 12*u, 20*u, 12*u, dashP);
                break;

            case ICON_MATH:
                c.drawLine(4.5f*u, 8.5f*u, 10.5f*u, 8.5f*u, p);
                c.drawLine(7.5f*u, 5.5f*u, 7.5f*u, 11.5f*u, p);
                c.drawLine(13.5f*u, 8.5f*u, 19.5f*u, 8.5f*u, p);
                c.drawLine(4.5f*u, 16.5f*u, 10.5f*u, 16.5f*u, p);
                c.drawLine(13.5f*u, 15f*u, 19.5f*u, 15f*u, p);
                c.drawLine(13.5f*u, 18.2f*u, 19.5f*u, 18.2f*u, p);
                break;

            case ICON_CLOCK:
                c.drawCircle(12*u, 13*u, 7.5f*u, p);
                c.drawLine(12*u, 9*u, 12*u, 13*u, p);
                c.drawLine(12*u, 13*u, 15*u, 15*u, p);
                c.drawLine(9*u, 3*u, 15*u, 3*u, p);
                break;

            case ICON_MUSIC:
                c.drawCircle(7.5f*u, 17.5f*u, 2.5f*u, p);
                c.drawCircle(17.5f*u, 15.5f*u, 2.5f*u, p);
                Path stems = new Path();
                stems.moveTo(10*u, 17.5f*u);
                stems.lineTo(10*u, 6*u);
                stems.lineTo(20*u, 4*u);
                stems.lineTo(20*u, 15.5f*u);
                c.drawPath(stems, p);
                break;

            case ICON_MIC:
                c.drawRoundRect(new RectF(9*u, 3*u, 15*u, 13.5f*u), 3*u, 3*u, p);
                c.drawArc(new RectF(6*u, 8*u, 18*u, 17.5f*u), 0, 180, false, p);
                c.drawLine(12*u, 17.5f*u, 12*u, 21*u, p);
                c.drawLine(8.5f*u, 21*u, 15.5f*u, 21*u, p);
                break;

            case ICON_GEAR:
                c.drawCircle(12*u, 12*u, 3.2f*u, p);
                c.drawCircle(12*u, 12*u, 7.2f*u, dashP);
                break;
        }
        c.restore();
    }
}
