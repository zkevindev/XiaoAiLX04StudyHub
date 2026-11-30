package com.lx04.study.views;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Path;
import android.view.MotionEvent;
import android.view.View;

import com.lx04.study.Theme;

import java.util.ArrayList;

/**
 * Lightweight finger-drawing scratch pad for mental/column math calculation.
 */
public final class ScratchPadView extends View {
    private final Paint inkPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint gridPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint hintPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final ArrayList<Path> strokes = new ArrayList<Path>();
    private Path currentStroke;
    private float lastX, lastY;

    public ScratchPadView(Context context) {
        super(context);
        setBackgroundColor(0xFFFFFDF7);
        inkPaint.setColor(0xFF263840);
        inkPaint.setStyle(Paint.Style.STROKE);
        inkPaint.setStrokeCap(Paint.Cap.ROUND);
        inkPaint.setStrokeJoin(Paint.Join.ROUND);
        inkPaint.setStrokeWidth(Math.max(2f, Theme.dp(context, 3f)));

        gridPaint.setColor(0xFFE7DFCB);
        gridPaint.setStrokeWidth(Math.max(1f, Theme.dp(context, 0.75f)));

        hintPaint.setColor(0xFFB5AC98);
        hintPaint.setTextSize(Theme.dp(context, 12f));
        hintPaint.setTextAlign(Paint.Align.CENTER);
    }

    public void clear() {
        strokes.clear();
        currentStroke = null;
        invalidate();
    }

    public void undo() {
        if (!strokes.isEmpty()) {
            strokes.remove(strokes.size() - 1);
            invalidate();
        }
    }

    public boolean isEmpty() {
        return strokes.isEmpty() && currentStroke == null;
    }

    @Override
    protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        int w = getWidth();
        int h = getHeight();
        int step = Math.max(16, Theme.dp(getContext(), 24f));
        for (int y = step; y < h; y += step) {
            canvas.drawLine(0, y, w, y, gridPaint);
        }
        for (int x = step; x < w; x += step) {
            canvas.drawLine(x, 0, x, h, gridPaint);
        }
        if (strokes.isEmpty() && currentStroke == null) {
            canvas.drawText("用手指在这里列竖式打草稿", w / 2f, h / 2f, hintPaint);
        }
        for (int i = 0; i < strokes.size(); i++) {
            canvas.drawPath(strokes.get(i), inkPaint);
        }
        if (currentStroke != null) {
            canvas.drawPath(currentStroke, inkPaint);
        }
    }

    @Override
    public boolean onTouchEvent(MotionEvent event) {
        float x = event.getX();
        float y = event.getY();
        int action = event.getActionMasked();
        if (action == MotionEvent.ACTION_DOWN) {
            if (getParent() != null) getParent().requestDisallowInterceptTouchEvent(true);
            currentStroke = new Path();
            currentStroke.moveTo(x, y);
            lastX = x;
            lastY = y;
            invalidate();
            return true;
        } else if (action == MotionEvent.ACTION_MOVE) {
            if (currentStroke != null) {
                float midX = (lastX + x) * 0.5f;
                float midY = (lastY + y) * 0.5f;
                currentStroke.quadTo(lastX, lastY, midX, midY);
                lastX = x;
                lastY = y;
                invalidate();
            }
            return true;
        } else if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) {
            if (currentStroke != null) {
                currentStroke.lineTo(x, y);
                strokes.add(currentStroke);
                currentStroke = null;
                invalidate();
            }
            return true;
        }
        return super.onTouchEvent(event);
    }
}
