package com.lx04.study.views;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Typeface;
import android.view.View;

import com.lx04.study.Theme;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.ArrayList;
import java.util.List;

/**
 * Picture-book style Ruby Pinyin + Hanzi story reader view for Grade 1-3 independent reading.
 * Renders exact toned pinyin centered directly above each Chinese character with automatic line wrapping.
 */
public class PinyinStoryView extends View {
    private static class Token {
        final String ch;
        final String py;
        final boolean hasPy;
        Token(String c, String p) {
            this.ch = c;
            this.py = p == null ? "" : p;
            this.hasPy = !this.py.isEmpty();
        }
    }

    private final Paint pChar = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint pPy = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final List<Token> tokens = new ArrayList<Token>();
    private boolean showPinyin = true;
    private int measuredHeightPx = 120;

    public PinyinStoryView(Context ctx) {
        super(ctx);
        float sp = getResources().getDisplayMetrics().scaledDensity;
        pChar.setTextSize(23f * sp);
        pChar.setColor(Theme.ink());
        pChar.setTextAlign(Paint.Align.CENTER);
        pChar.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));

        pPy.setTextSize(11.5f * sp);
        pPy.setColor(Theme.accent());
        pPy.setTextAlign(Paint.Align.CENTER);
        pPy.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL));
    }

    public void setShowPinyin(boolean show) {
        this.showPinyin = show;
        requestLayout();
        invalidate();
    }

    public boolean isShowPinyin() {
        return showPinyin;
    }

    public void setRubyTokens(JSONArray arr, String fallbackText) {
        tokens.clear();
        if (arr != null && arr.length() > 0) {
            for (int i = 0; i < arr.length(); i++) {
                JSONObject o = arr.optJSONObject(i);
                if (o != null) {
                    tokens.add(new Token(o.optString("c", ""), o.optString("p", "")));
                }
            }
        } else if (fallbackText != null) {
            for (int i = 0; i < fallbackText.length(); i++) {
                tokens.add(new Token(String.valueOf(fallbackText.charAt(i)), ""));
            }
        }
        requestLayout();
        invalidate();
    }

    private float cellWidth(Token t, float hanW, float punctW) {
        if (t.hasPy) {
            float pyW = showPinyin ? pPy.measureText(t.py) + dp(4) : 0f;
            return Math.max(hanW, pyW);
        }
        float w = pChar.measureText(t.ch);
        return Math.max(punctW, w + dp(2));
    }

    private float dp(float v) {
        return v * getResources().getDisplayMetrics().density;
    }

    @Override
    protected void onMeasure(int widthMeasureSpec, int heightMeasureSpec) {
        int width = MeasureSpec.getSize(widthMeasureSpec);
        if (width <= 0) width = (int) dp(480);

        float padX = dp(6);
        float maxW = width - padX * 2f;
        float hanW = dp(31);
        float punctW = dp(14);
        float lineH = showPinyin ? dp(45) : dp(32);

        int lines = 1;
        float x = 0f;
        for (int i = 0; i < tokens.size(); i++) {
            Token t = tokens.get(i);
            if ("\n".equals(t.ch)) {
                lines++;
                x = 0f;
                continue;
            }
            float cw = cellWidth(t, hanW, punctW);
            // Keep closing punctuation on same line if slightly over
            boolean isPunct = !t.hasPy && "，。！？；：、”’）》".contains(t.ch);
            if (x > 0 && x + cw > maxW && !isPunct) {
                lines++;
                x = 0f;
            }
            x += cw;
        }
        measuredHeightPx = (int) Math.ceil(lines * lineH + dp(12));
        setMeasuredDimension(width, Math.max((int) dp(80), measuredHeightPx));
    }

    @Override
    protected void onDraw(Canvas c) {
        super.onDraw(c);
        if (tokens.isEmpty()) return;

        float padX = dp(6);
        float maxW = getWidth() - padX * 2f;
        float hanW = dp(31);
        float punctW = dp(14);
        float lineH = showPinyin ? dp(45) : dp(32);
        float pyOffset = dp(13);
        float chOffset = showPinyin ? dp(36) : dp(24);

        float x = padX;
        float y = dp(4);
        for (int i = 0; i < tokens.size(); i++) {
            Token t = tokens.get(i);
            if ("\n".equals(t.ch)) {
                y += lineH;
                x = padX;
                continue;
            }
            float cw = cellWidth(t, hanW, punctW);
            boolean isPunct = !t.hasPy && "，。！？；：、”’）》".contains(t.ch);
            if (x > padX && (x - padX) + cw > maxW && !isPunct) {
                y += lineH;
                x = padX;
            }
            float cx = x + cw * 0.5f;
            if (showPinyin && t.hasPy) {
                c.drawText(t.py, cx, y + pyOffset, pPy);
            }
            c.drawText(t.ch, cx, y + chOffset, pChar);
            x += cw;
        }
    }
}
