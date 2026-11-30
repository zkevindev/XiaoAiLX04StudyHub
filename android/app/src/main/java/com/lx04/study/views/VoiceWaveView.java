package com.lx04.study.views;

import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.LinearGradient;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.Shader;
import android.os.SystemClock;
import android.view.View;

/** Traveling microphone waveform with a fixed span and level-driven height. */
public final class VoiceWaveView extends View {
    private static final int SEGMENTS = 34;
    private static final long FRAME_MS = 36L;
    private static final long SAMPLE_TIMEOUT_MS = 460L;
    private static final float TWO_PI = (float) (2 * Math.PI);

    private final Paint stroke = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path wave = new Path();
    private final float[] taper = new float[SEGMENTS + 1];
    private final float density;
    private final int color;
    private float left, width, middle, maxHeight;
    private float target, level, phase, echoPhase;
    private long lastInput, lastFrame;
    private boolean framePosted;
    private final Runnable frameTick = this::advanceFrame;

    public VoiceWaveView(Context context, int color) {
        super(context);
        density = getResources().getDisplayMetrics().density;
        this.color = color;
        stroke.setColor(color);
        stroke.setStyle(Paint.Style.STROKE);
        stroke.setStrokeCap(Paint.Cap.ROUND);
        stroke.setStrokeJoin(Paint.Join.ROUND);
        for (int i = 1; i < SEGMENTS; i++) {
            float envelope = (float) Math.sin(Math.PI * i / SEGMENTS);
            taper[i] = envelope * envelope;
        }
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_YES);
    }

    public void setLevel(int percent) {
        if (!visible()) return;
        long now = SystemClock.uptimeMillis();
        int gate = target > 0f ? 2 : 4;
        target = percent <= gate ? 0f : (float) Math.sqrt((Math.min(100, percent) - 2f) / 98f);
        lastInput = now;
        if (!ValueAnimator.areAnimatorsEnabled()) {
            stopFrames();
            phase = echoPhase = 0f;
            level = target;
            invalidate();
        } else if (!framePosted && (target > 0f || level > 0f)) {
            lastFrame = now - FRAME_MS;
            advanceFrame();
        }
    }

    public void clear() {
        stopFrames();
        target = level = phase = echoPhase = 0f;
        invalidate();
    }

    private boolean visible() {
        return isAttachedToWindow() && isShown() && getWindowVisibility() == VISIBLE;
    }

    private void stopFrames() {
        removeCallbacks(frameTick);
        framePosted = false;
    }

    private void advanceFrame() {
        framePosted = false;
        if (!visible()) {
            clear();
            return;
        }
        long now = SystemClock.uptimeMillis();
        if (now - lastInput >= SAMPLE_TIMEOUT_MS) target = 0f;
        if (!ValueAnimator.areAnimatorsEnabled()) {
            level = target;
            phase = echoPhase = 0f;
            invalidate();
            return;
        }
        float dt = Math.min(90f, now - lastFrame);
        lastFrame = now;
        float response = target > level ? 66f : 125f;
        level += (target - level) * (1f - (float) Math.exp(-dt / response));
        if (target == 0f && level < .012f) level = 0f;
        phase = (phase + dt * .0045f) % TWO_PI;
        echoPhase = (echoPhase + dt * .0033f) % TWO_PI;
        invalidate();
        if (target > 0f || level > 0f) framePosted = postDelayed(frameTick, FRAME_MS);
    }

    @Override protected void onVisibilityChanged(View changedView, int visibility) {
        super.onVisibilityChanged(changedView, visibility);
        if (visibility != VISIBLE && frameTick != null) clear();
    }

    @Override protected void onWindowVisibilityChanged(int visibility) {
        super.onWindowVisibilityChanged(visibility);
        if (visibility != VISIBLE && frameTick != null) clear();
    }

    @Override protected void onDetachedFromWindow() {
        clear();
        super.onDetachedFromWindow();
    }

    @Override protected void onSizeChanged(int w, int h, int oldw, int oldh) {
        super.onSizeChanged(w, h, oldw, oldh);
        width = Math.min(w * .92f, 216f * density);
        left = (w - width) * .5f;
        middle = h * .5f;
        maxHeight = Math.max(0f, (h - 4f * density) * .44f);
        if (width > 0f) {
            int clear = color & 0x00FFFFFF;
            stroke.setShader(new LinearGradient(left, 0f, left + width, 0f,
                    new int[]{clear, color, color, clear}, new float[]{0f, .17f, .83f, 1f}, Shader.TileMode.CLAMP));
        }
    }

    @Override protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        if (width <= 0f || maxHeight <= 0f) return;
        if (level == 0f) {
            drawWave(canvas, .25f, maxHeight * .085f, 1.92f, 46, 1.20f);
            return;
        }
        float amplitude = maxHeight * level;
        drawWave(canvas, echoPhase - 1.35f, amplitude * .61f, 1.25f, Math.round(68f * level), 1.20f);
        drawWave(canvas, phase, amplitude, 1.92f, Math.round(60f + 170f * Math.min(1f, level * 2.8f)), 1.85f);
    }

    private void drawWave(Canvas canvas, float rotation, float amplitude, float cycles, int alpha, float weight) {
        wave.rewind();
        wave.moveTo(left, middle);
        float previousX = left, previousY = middle;
        for (int i = 1; i <= SEGMENTS; i++) {
            float fraction = i / (float) SEGMENTS;
            float x = left + fraction * width;
            float angle = TWO_PI * fraction * cycles - rotation;
            float oscillation = (float) (.82 * Math.sin(angle) + .18 * Math.sin(2f * angle + .8f));
            float y = middle + amplitude * taper[i] * oscillation;
            wave.quadTo(previousX, previousY, i == SEGMENTS ? x : (previousX + x) * .5f,
                    i == SEGMENTS ? y : (previousY + y) * .5f);
            previousX = x;
            previousY = y;
        }
        stroke.setStrokeWidth(weight * density);
        stroke.setAlpha(alpha);
        canvas.drawPath(wave, stroke);
    }
}
