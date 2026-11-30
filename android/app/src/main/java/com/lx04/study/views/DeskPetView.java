package com.lx04.study.views;

import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.os.SystemClock;
import android.view.MotionEvent;
import android.view.View;

import java.util.Random;

/**
 * Shared companion states and stage for the illustrated pets.
 */
public class DeskPetView extends View {
    public interface InteractionListener {
        void onPetSpeech(String text, boolean speakAloud);
    }
    interface PoseRenderer {
        boolean draw(Canvas canvas, String kind, int pose, float width, float height);
        boolean drawStage(Canvas canvas, String kind, int pose, float width, float height,
                          float age, float elapsed, float touchX, float touchY, boolean touching, boolean moving);
    }

    private static final int MOOD_IDLE = 0, MOOD_HAPPY = 1, MOOD_EATING = 2;
    private static final int MOOD_PLAYING = 3, MOOD_SLEEP = 4;
    private static final long PETTING_MS = 4200L, EATING_MS = 5400L, PLAYING_MS = 6200L;
    private static final String[] CAT_CAPTIONS = {
            "喵，我陪你。", "呼噜，真舒服！", "小鱼干真香！", "看我扑球！", "我眯一会儿。"
    };
    private static final String[] DOG_CAPTIONS = {
            "汪，我在这儿。", "汪！摸摸真舒服。", "咔嚓，小骨头真脆！", "我来接球！", "我缩成一团睡啦。"
    };
    private static final String[] BUNNY_CAPTIONS = {
            "来我旁边坐坐。", "耳朵也放松啦。", "胡萝卜脆脆的！", "嘿，我跳起来啦！", "耳朵歇一会儿。"
    };
    private static final float SCENE_W = 720f, SCENE_H = 350f, GROUND = 280f;
    private static final int INK = 0xFF725044, CREAM = 0xFFFFFBF2;
    private static final int BLUSH = 0xFFF4ABA0, SAGE = 0xFF9DBFA8;

    private static final class Fx {
        float x, y, vx, vy, life, duration, size;
        int kind, color;
    }

    private final Paint fill = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint stroke = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint text = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path path = new Path();
    private final RectF rect = new RectF();
    private final Random rng = new Random();
    private final Fx[] particles = new Fx[24];
    private final String[] bubbleLines = new String[2];
    private final float fontScale;
    private int bubbleLineCount;
    private String petKind = "cat";
    private int mood = MOOD_IDLE;
    private boolean crownUnlocked, active, touching;
    private long lastInteractMs = SystemClock.uptimeMillis();
    private long animStartMs = lastInteractMs, moodStartMs, moodUntilMs, lastFrameMs, nextZMs;
    private float snackProgress = 1f, gazeX, gazeY;
    private float portraitTouchX = .5f, portraitTouchY = .5f;
    private String bubbleText = CAT_CAPTIONS[MOOD_IDLE];
    private InteractionListener listener;
    private PoseRenderer poseRenderer;

    private final Runnable frameTick = new Runnable() {
        @Override public void run() {
            if (active && isShown() && getWindowVisibility() == VISIBLE) invalidate();
        }
    };

    public DeskPetView(Context context) {
        super(context);
        stroke.setStyle(Paint.Style.STROKE);
        stroke.setStrokeCap(Paint.Cap.ROUND);
        stroke.setStrokeJoin(Paint.Join.ROUND);
        text.setTextAlign(Paint.Align.CENTER);
        text.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
        fontScale = Math.min(1.3f, getResources().getDisplayMetrics().scaledDensity
                / getResources().getDisplayMetrics().density);
        for (int i = 0; i < particles.length; i++) particles[i] = new Fx();
        setFocusable(true);
        setClickable(true);
        updateDescription();
        wrapBubble();
    }

    public void setInteractionListener(InteractionListener listener) { this.listener = listener; }
    void setPoseRenderer(PoseRenderer renderer) { poseRenderer = renderer; }

    public void setPetKind(String kind) {
        if (("cat".equals(kind) || "dog".equals(kind) || "bunny".equals(kind)) && !petKind.equals(kind)) {
            petKind = kind;
            resetInteraction();
            say(poseCaption(), false);
        }
        updateDescription();
        invalidate();
    }

    public String getPetKind() { return petKind; }
    public String getPetName() { return nameFor(petKind); }
    public static String nameFor(String kind) {
        return "dog".equals(kind) ? "豆包" : ("bunny".equals(kind) ? "棉棉" : "小橘");
    }
    public String getSnackName() {
        return "dog".equals(petKind) ? "小骨头" : ("bunny".equals(petKind) ? "胡萝卜" : "小鱼干");
    }
    public void setCrownUnlocked(boolean unlocked) {
        if (crownUnlocked == unlocked) return;
        crownUnlocked = unlocked;
        invalidate();
    }
    String getCaption() { return bubbleText; }
    boolean isSleeping() { return mood == MOOD_SLEEP; }
    String getPoseLabel() {
        switch (mood) {
            case MOOD_HAPPY: return "摸头中";
            case MOOD_EATING: return "吃零食";
            case MOOD_PLAYING: return "玩球中";
            case MOOD_SLEEP: return "睡觉中";
            default: return "待机";
        }
    }

    private String poseCaption() {
        String[] captions = "dog".equals(petKind) ? DOG_CAPTIONS
                : "bunny".equals(petKind) ? BUNNY_CAPTIONS : CAT_CAPTIONS;
        return captions[mood];
    }

    public void startAnim(int done, int total, int stars) {
        resetInteraction();
        active = true;
        crownUnlocked = total > 0 && done >= total;
        if (crownUnlocked) say("今天的任务做完啦！", false);
        else if (total > 0) say("还有 " + Math.max(0, total - done) + " 项任务。", false);
        else if (stars > 0) say("已经攒了 " + stars + " 颗星。", false);
        else say(poseCaption(), false);
        invalidate();
    }

    public void resumeAnim() { active = true; lastFrameMs = 0L; invalidate(); }
    public void stopAnim() { active = false; lastFrameMs = 0L; removeCallbacks(frameTick); }

    private void resetInteraction() {
        mood = MOOD_IDLE;
        moodUntilMs = 0L;
        lastInteractMs = moodStartMs = SystemClock.uptimeMillis();
        lastFrameMs = 0L;
        snackProgress = 1f;
        touching = false;
        gazeX = gazeY = 0f;
        portraitTouchX = portraitTouchY = .5f;
        for (Fx fx : particles) fx.life = fx.duration;
    }

    public void cyclePetKind() {
        setPetKind("cat".equals(petKind) ? "dog" : ("dog".equals(petKind) ? "bunny" : "cat"));
        beginMood(MOOD_HAPPY, PETTING_MS);
        spawnBurst(1, 8);
        say("你好，我是" + getPetName() + "。", true);
    }
    public void triggerPetting() {
        beginMood(MOOD_HAPPY, PETTING_MS);
        spawnBurst(0, 8);
        say(poseCaption(), true);
    }
    public void triggerFeed() {
        beginMood(MOOD_EATING, EATING_MS);
        snackProgress = 0f;
        if (poseRenderer == null) spawnBurst(1, 5);
        say(poseCaption(), true);
    }
    public void triggerPlay() {
        beginMood(MOOD_PLAYING, PLAYING_MS);
        if (poseRenderer == null) spawnBurst(1, 7);
        say(poseCaption(), true);
    }
    public void returnToIdle() {
        resetInteraction();
        say(poseCaption(), false);
        invalidate();
    }
    void toggleSleep() {
        if (isSleeping()) returnToIdle();
        else startSleep(SystemClock.uptimeMillis());
    }
    private void startSleep(long now) {
        mood = MOOD_SLEEP;
        moodStartMs = now;
        nextZMs = now + 700L;
        say(poseCaption(), false);
        invalidate();
    }
    private void beginMood(int next, long duration) {
        lastInteractMs = moodStartMs = SystemClock.uptimeMillis();
        moodUntilMs = moodStartMs + duration;
        mood = next;
        snackProgress = 1f;
        invalidate();
    }
    private void say(String message, boolean aloud) {
        bubbleText = message;
        wrapBubble();
        updateDescription();
        if (listener != null) listener.onPetSpeech(message, aloud);
    }
    private void updateDescription() {
        String touchHint = isSleeping() ? "轻触叫醒。" : "轻触摸摸头。";
        setContentDescription(getPetName() + "，" + getPoseLabel() + "。" + touchHint + bubbleText);
    }

    @Override public boolean performClick() {
        super.performClick();
        triggerPetting();
        return true;
    }
    @Override public boolean onTouchEvent(MotionEvent event) {
        float scale = sceneScale();
        if (scale <= 0f) return false;
        float x = (event.getX() - (getWidth() - SCENE_W * scale) / 2f) / scale;
        float y = (event.getY() - (getHeight() - SCENE_H * scale) / 2f) / scale;
        boolean inside = poseRenderer != null
                ? event.getX() >= 0 && event.getX() < getWidth() && event.getY() >= 0 && event.getY() < getHeight()
                : x >= 230f && x <= 490f && y >= 12f && y <= 294f;
        switch (event.getActionMasked()) {
            case MotionEvent.ACTION_DOWN:
                if (!inside) return false;
                touching = true;
                if (poseRenderer != null) trackPortraitTouch(event.getX(), event.getY());
                gazeX = Math.max(-3f, Math.min(3f, (x - 360f) / 24f));
                gazeY = Math.max(-2f, Math.min(2f, (y - 164f) / 30f));
                invalidate();
                return true;
            case MotionEvent.ACTION_MOVE:
                if (!inside) touching = false;
                else if (touching && poseRenderer != null) trackPortraitTouch(event.getX(), event.getY());
                invalidate();
                return true;
            case MotionEvent.ACTION_UP:
                boolean click = touching && inside;
                touching = false;
                if (click) performClick();
                invalidate();
                return true;
            case MotionEvent.ACTION_CANCEL:
                touching = false;
                invalidate();
                return true;
            default: return false;
        }
    }

    private void trackPortraitTouch(float x, float y) {
        float side = Math.min(getWidth(), getHeight());
        portraitTouchX = Math.max(0f, Math.min(1f, (x - (getWidth() - side) / 2f) / side));
        portraitTouchY = Math.max(0f, Math.min(1f, (y - (getHeight() - side) / 2f) / side));
    }

    @Override protected void onAttachedToWindow() { super.onAttachedToWindow(); invalidate(); }
    @Override protected void onDetachedFromWindow() { removeCallbacks(frameTick); lastFrameMs = 0L; super.onDetachedFromWindow(); }
    @Override protected void onWindowVisibilityChanged(int visibility) {
        super.onWindowVisibilityChanged(visibility);
        if (visibility == VISIBLE) { lastFrameMs = 0L; invalidate(); }
        else if (frameTick != null) removeCallbacks(frameTick);
    }
    @Override protected void onVisibilityChanged(View changed, int visibility) {
        super.onVisibilityChanged(changed, visibility);
        // View's constructor can call this before our Runnable is initialized.
        if (frameTick == null) return;
        if (isShown()) { lastFrameMs = 0L; invalidate(); }
        else removeCallbacks(frameTick);
    }
    private float sceneScale() { return Math.min(getWidth() / SCENE_W, getHeight() / SCENE_H); }

    @Override protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        long now = SystemClock.uptimeMillis();
        if (poseRenderer != null) {
            if (active) updateMood(now);
            boolean visible = active && isShown() && getWindowVisibility() == VISIBLE;
            boolean moving = visible && ValueAnimator.areAnimatorsEnabled();
            drawIllustratedPose(canvas, now, moving);
            removeCallbacks(frameTick);
            if (moving) {
                postDelayed(frameTick, isSleeping() ? 90L : (mood == MOOD_IDLE && !touching ? 65L : 40L));
            } else if (visible && !isSleeping()) {
                long deadline = mood == MOOD_IDLE ? lastInteractMs + 90001L : moodUntilMs;
                postDelayed(frameTick, Math.max(1L, deadline - now));
            }
            return;
        }
        float scale = sceneScale();
        if (scale <= 0f) return;
        float dt = lastFrameMs == 0L || !active ? 0f : Math.min(0.1f, (now - lastFrameMs) / 1000f);
        lastFrameMs = now;
        float t = (now - animStartMs) / 1000f;
        float age = (now - moodStartMs) / 1000f;
        updateMood(now);
        gazeX *= Math.max(0f, 1f - dt * 2f);
        gazeY *= Math.max(0f, 1f - dt * 2f);
        float ground = Math.min(GROUND, 330f - bubbleHeight());
        // Keep the bunny's ears inside the card even with two enlarged speech lines.
        float petScale = Math.min(1f, (ground - 48f) / 232f);
        canvas.save();
        canvas.translate((getWidth() - SCENE_W * scale) / 2f, (getHeight() - SCENE_H * scale) / 2f);
        canvas.scale(scale, scale);
        drawCard(canvas, t, ground);

        float hop = 0f, sway = 0f, squash = (float) Math.sin(t * 2.5f) * 0.012f;
        if (mood == MOOD_HAPPY) { hop = -Math.abs((float) Math.sin(age * 6.5f)) * 13f; squash += (float) Math.sin(age * 13f) * 0.035f; }
        if (mood == MOOD_PLAYING) { hop = -Math.abs((float) Math.sin(age * 6.3f)) * 22f; sway = (float) Math.sin(age * 3.1f) * 34f; }
        if (mood == MOOD_EATING) squash += (float) Math.sin(age * 12f) * 0.018f;
        if (mood == MOOD_SLEEP) squash = -0.10f + (float) Math.sin(t * 1.8f) * 0.014f;
        ellipse(canvas, 285f + sway - hop * 0.2f, ground - 5f, 435f + sway + hop * 0.2f, ground + 12f, 0xFFD8E4D3);

        canvas.save();
        canvas.translate(360f + sway, ground + hop);
        canvas.scale(petScale * (1f - squash * 0.5f + (touching ? 0.025f : 0f)), petScale * (1f + squash));
        drawPet(canvas, t, age);
        canvas.restore();

        if (mood == MOOD_EATING && snackProgress < 1f) {
            snackProgress = Math.min(1f, snackProgress + dt * 1.6f);
            float u = snackProgress;
            drawSnack(canvas, 210f + u * (150f + sway), ground - (60f + 38f * u) * petScale - (float) Math.sin(u * Math.PI) * 60f);
        }
        if (mood == MOOD_PLAYING) drawBall(canvas, 480f + (float) Math.sin(age * 3.1f) * 46f,
                ground - 15f - Math.abs((float) Math.sin(age * 5.5f)) * 90f, age * 110f);
        if (mood == MOOD_SLEEP && now >= nextZMs) { spawnZ(416f, ground - 168f * petScale); nextZMs = now + 1050L; }
        drawParticles(canvas, dt);
        drawBubble(canvas);
        canvas.restore();

        removeCallbacks(frameTick);
        if (active && isShown() && getWindowVisibility() == VISIBLE) postDelayed(frameTick, mood == MOOD_SLEEP ? 100L : 33L);
    }

    private void updateMood(long now) {
        if (mood != MOOD_IDLE && mood != MOOD_SLEEP && now >= moodUntilMs) {
            mood = MOOD_IDLE;
            say(poseCaption(), false);
        }
        if (mood == MOOD_IDLE && now - lastInteractMs > 90000L) startSleep(now);
    }

    private void drawIllustratedPose(Canvas canvas, long now, boolean moving) {
        float width = getWidth(), height = getHeight();
        if (!poseRenderer.drawStage(canvas, petKind, mood, width, height, (now - moodStartMs) / 1000f,
                (now - animStartMs) / 1000f, portraitTouchX, portraitTouchY, touching, moving)) {
            drawStickerPortrait(canvas, width, height);
            return;
        }
        drawIllustrationCrown(canvas, width, height);
        float dt = !moving || lastFrameMs == 0L ? 0f : Math.min(.1f, (now - lastFrameMs) / 1000f);
        lastFrameMs = moving ? now : 0L;
        if (!moving) return;
        float side = Math.min(width, height);
        canvas.save();
        canvas.translate(width / 2f, height / 2f);
        canvas.scale(side / 320f, side / 320f);
        canvas.translate(-360f, -175f);
        if (mood == MOOD_SLEEP && now >= nextZMs) {
            spawnZ(420f, 112f);
            nextZMs = now + 1900L;
        }
        drawParticles(canvas, dt);
        canvas.restore();
    }

    private void drawCard(Canvas c, float t, float ground) {
        rounded(c, 20, 2, 700, 348, 28, 0xFFFFFDF7, 0xFFEADFD1, 1.4f);
        drawPaw(c, 54, 27, 0.64f, 0xFFBC9276);
        label(c, "学习小伙伴", 127, 33, 18, INK);
        String state = mood == MOOD_SLEEP ? "做个好梦" : mood == MOOD_HAPPY ? "好开心呀" :
                mood == MOOD_EATING ? "啊呜啊呜" : mood == MOOD_PLAYING ? "元气满满" : "陪伴中";
        rounded(c, 558, 14, 680, 44, 15, 0xFFEDF3E9, 0, 0);
        ellipse(c, 574, 26, 580, 32, SAGE);
        label(c, state, 632, 35, 17, 0xFF5E7965);
        ellipse(c, 252, ground - 201, 466, ground + 6, "bunny".equals(petKind) ? 0xFFF0EAF5 : 0xFFFFEFDC);
        ellipse(c, 275, ground - 20, 449, ground + 10, 0xFFE7EDDC);
        float drift = (float) Math.sin(t * 1.7f) * 3f;
        drawStar(c, 207, 121 + drift, 10, 0xFFEAC273, 1f);
        drawStar(c, 519, 162 - drift, 7, 0xFFE9C291, 1f);
        ellipse(c, 494, 94, 500, 100, 0xFFE9C7B3);
        ellipse(c, 226, 215, 232, 221, 0xFFD5DDBD);
        drawPaw(c, 530, 236, 0.7f, 0xFFE9DCCE);
        line(c, 183, 267, 183, 240, 0xFFABC1A0, 2.5f);
        ellipse(c, 168, 239, 184, 249, 0xFFB9CFA9);
        ellipse(c, 183, 230, 198, 241, 0xFFD0DDBB);
        label(c, getPetName(), 555, 116, 25, INK);
        label(c, "陪你一起长大", 555, 141, 16, 0xFF9A8778);
    }

    /** Static portrait for the home card; does not schedule animation frames. */
    public void drawPortrait(Canvas c, float width, float height) {
        if (!drawIllustration(c, MOOD_IDLE, width, height)) drawStickerPortrait(c, width, height);
    }

    private boolean drawIllustration(Canvas c, int pose, float width, float height) {
        if (poseRenderer == null || !poseRenderer.draw(c, petKind, pose, width, height)) return false;
        drawIllustrationCrown(c, width, height);
        return true;
    }

    private void drawIllustrationCrown(Canvas c, float width, float height) {
        if (crownUnlocked) {
            c.save();
            float side = Math.min(width, height);
            c.translate((width + side) / 2f - 20f, (height - side) / 2f + 24f);
            c.scale(0.65f, 0.65f);
            drawCrown(c, 0f, 0f);
            c.restore();
        }
    }

    private void drawStickerPortrait(Canvas c, float width, float height) {
        float scale = Math.min(width / 185f, height / 240f);
        c.save();
        c.translate(width / 2f, height - 8f * scale);
        c.scale(scale, scale);
        drawPet(c, 0f, 0f);
        c.restore();
    }

    private void drawPet(Canvas c, float t, float age) {
        boolean bunny = "bunny".equals(petKind), dog = "dog".equals(petKind);
        boolean excited = mood == MOOD_HAPPY || mood == MOOD_PLAYING;
        int fur = bunny ? 0xFFFFF9EF : dog ? 0xFFE9B579 : 0xFFF3B578;
        int accent = bunny ? 0xFFC7B5D8 : dog ? 0xFFD88C64 : 0xFF9BBDA7;
        float wag = (float) Math.sin(t * (excited ? 12f : 3f));

        if (bunny) ovalSticker(c, 31, -37, 59, -11, CREAM);
        else {
            path.reset(); path.moveTo(32, -24);
            path.cubicTo(73, -18, 85 + wag * 5, -63, 65 + wag * 9, -67);
            stroke.setColor(0xFFFFFEFA); stroke.setStrokeWidth(22); c.drawPath(path, stroke);
            stroke.setColor(INK); stroke.setStrokeWidth(16); c.drawPath(path, stroke);
            stroke.setColor(fur); stroke.setStrokeWidth(10); c.drawPath(path, stroke);
        }
        path.reset(); path.moveTo(-32, -64);
        path.cubicTo(-54, -47, -48, -7, -28, -3);
        path.cubicTo(-12, 3, 18, 3, 33, -4);
        path.cubicTo(49, -13, 49, -47, 31, -64); path.close();
        sticker(c, fur);
        ellipse(c, -25, -51, 25, -5, CREAM);
        ovalSticker(c, -39, -13, -5, 6, CREAM);
        ovalSticker(c, 5, -13, 39, 6, CREAM);
        line(c, -27, -3, -27, 1, 0xFFD6BCA7, 1.6f);
        line(c, 27, -3, 27, 1, 0xFFD6BCA7, 1.6f);

        // The oversized face tilts independently of the little body.
        c.save();
        float tilt = mood == MOOD_SLEEP ? -7f : excited ? (float) Math.sin(age * 6.5f) * 5f : (float) Math.sin(t * 1.5f) * 2f;
        c.rotate(tilt, 0, -105);
        if (bunny) {
            drawBunnyEar(c, -32, -155, -12f + wag * 3f, fur);
            drawBunnyEar(c, 29, -155, 13f - wag * 4f, fur);
        } else {
            drawEar(c, -1, fur, dog ? 0xFFD98D69 : BLUSH, wag);
            drawEar(c, 1, fur, dog ? 0xFFD98D69 : BLUSH, -wag);
        }
        path.reset(); path.moveTo(0, -172);
        path.cubicTo(-39, -176, -66, -157, -69, -126);
        path.cubicTo(-79, -88, -49, -64, 0, -64);
        path.cubicTo(49, -64, 79, -88, 69, -126);
        path.cubicTo(66, -157, 39, -176, 0, -172); path.close();
        sticker(c, fur);

        if (dog) {
            path.reset(); path.moveTo(-63, -110);
            path.cubicTo(-45, -125, -25, -100, 0, -109);
            path.cubicTo(25, -100, 45, -125, 63, -110);
            path.cubicTo(59, -78, 29, -67, 0, -67);
            path.cubicTo(-29, -67, -59, -78, -63, -110); path.close();
            fill.setColor(CREAM); c.drawPath(path, fill);
            ellipse(c, -37, -145, -22, -138, CREAM);
            ellipse(c, 22, -145, 37, -138, CREAM);
        } else if (!bunny) {
            line(c, -15, -163, -12, -150, 0xFFD88B55, 5f);
            line(c, 0, -166, 0, -151, 0xFFD88B55, 5f);
            line(c, 15, -163, 12, -150, 0xFFD88B55, 5f);
        }
        float puff = mood == MOOD_EATING && snackProgress >= 1f ? Math.abs((float) Math.sin(age * 12f)) * 3 : 0;
        ellipse(c, -58 - puff, -108, -33, -95 + puff, BLUSH);
        ellipse(c, 33, -108, 58 + puff, -95 + puff, BLUSH);
        line(c, -51, -105, -49, -101, 0xFFD88A85, 1.4f);
        line(c, 49, -105, 51, -101, 0xFFD88A85, 1.4f);
        boolean blink = t % 4.7f > 4.53f;
        drawEye(c, -27, -122, excited, blink || mood == MOOD_SLEEP || (mood == MOOD_EATING && snackProgress >= 1f));
        drawEye(c, 27, -122, excited, blink || mood == MOOD_SLEEP || (mood == MOOD_EATING && snackProgress >= 1f));

        path.reset(); path.moveTo(-4, -108); path.quadTo(0, -111, 4, -108);
        path.quadTo(4, -105, 0, -103); path.quadTo(-4, -105, -4, -108); path.close();
        fill.setColor(dog ? INK : 0xFFD88E86); c.drawPath(path, fill);
        if (mood == MOOD_EATING && snackProgress < 1f) ovalSticker(c, -7, -100, 7, -85, 0xFFC77E70);
        else {
            path.reset(); path.moveTo(-11, -100);
            path.cubicTo(-10, -92, -2, -92, 0, -101);
            path.cubicTo(2, -92, 10, -92, 11, -100);
            stroke.setColor(INK); stroke.setStrokeWidth(2.7f); c.drawPath(path, stroke);
            if (dog && excited) ellipse(c, -5, -95, 5, -85, 0xFFEEA39C);
        }
        if (!bunny && !dog) {
            line(c, -57, -102, -73, -106, INK, 1.7f);
            line(c, -58, -95, -73, -93, INK, 1.7f);
            line(c, 57, -102, 73, -106, INK, 1.7f);
            line(c, 58, -95, 73, -93, INK, 1.7f);
        }
        if (crownUnlocked) drawCrown(c, 0, bunny ? -177 : -184);
        c.restore();

        rounded(c, -27, -63, 27, -52, 5, accent, INK, 2f);
        drawStar(c, 0, -45, 8, 0xFFECC36E, 1f);
        for (int side = -1; side <= 1; side += 2) {
            c.save(); c.translate(side * 36, excited ? -45 : -32);
            c.rotate(side * (excited ? -28f + (float) Math.sin(age * 8f) * 12f : 16f));
            ovalSticker(c, -10, -16, 10, 10, fur);
            ellipse(c, -5, -11, 5, -3, CREAM);
            c.restore();
        }
    }

    private void drawEar(Canvas c, int side, int fur, int inner, float wiggle) {
        c.save(); c.scale(side, 1); c.rotate(wiggle * 2, 42, -155);
        path.reset(); path.moveTo(21, -162); path.quadTo(42, -207, 54, -194);
        path.quadTo(65, -184, 64, -145); path.close(); sticker(c, fur);
        path.reset(); path.moveTo(35, -166); path.quadTo(45, -189, 50, -183);
        path.quadTo(56, -173, 56, -159); path.close(); fill.setColor(inner); c.drawPath(path, fill);
        c.restore();
    }
    private void drawBunnyEar(Canvas c, float x, float y, float angle, int fur) {
        c.save(); c.translate(x, y); c.rotate(angle);
        path.reset(); path.moveTo(-12, 8);
        path.cubicTo(-21, -25, -18, -70, -3, -71);
        path.cubicTo(16, -73, 18, -30, 10, 6); path.close(); sticker(c, fur);
        ellipse(c, -8, -60, 6, -8, 0xFFF4C4C3);
        c.restore();
    }
    private void drawEye(Canvas c, float x, float y, boolean happy, boolean closed) {
        if (happy || closed) {
            path.reset(); path.moveTo(x - 9, y + (happy ? 2 : -1));
            path.quadTo(x, y + (happy ? -12 : 9), x + 9, y + (happy ? 2 : -1));
            stroke.setColor(INK); stroke.setStrokeWidth(3.8f); c.drawPath(path, stroke);
        } else {
            ellipse(c, x - 8 + gazeX, y - 10 + gazeY, x + 8 + gazeX, y + 10 + gazeY, 0xFF593E35);
            ellipse(c, x - 5 + gazeX, y - 7 + gazeY, x + 1 + gazeX, y - 1 + gazeY, 0xFFFFFEFA);
            ellipse(c, x + 2 + gazeX, y + 3 + gazeY, x + 5 + gazeX, y + 6 + gazeY, 0xFFFFE6CD);
        }
    }
    private void drawCrown(Canvas c, float x, float y) {
        c.save(); c.translate(x, y); c.rotate(-9);
        path.reset(); path.moveTo(-19, 4); path.lineTo(-23, -17); path.quadTo(-22, -20, -19, -17);
        path.lineTo(-9, -8); path.lineTo(-2, -24); path.quadTo(0, -27, 2, -24);
        path.lineTo(9, -8); path.lineTo(19, -17); path.quadTo(22, -20, 23, -17);
        path.lineTo(19, 4); path.close(); sticker(c, 0xFFF2CD73);
        ellipse(c, -3, -6, 3, 0, 0xFFEAA095);
        c.restore();
    }
    private void drawSnack(Canvas c, float x, float y) {
        c.save(); c.translate(x, y); c.rotate(-15);
        if ("bunny".equals(petKind)) {
            path.reset(); path.moveTo(-12, -7); path.quadTo(-2, -12, 15, 2);
            path.quadTo(-6, 12, -12, 7); path.close(); sticker(c, 0xFFF0AC67);
            line(c, -11, 0, -20, -9, 0xFF8AAC7E, 4);
            line(c, -11, 0, -22, 3, 0xFF8AAC7E, 4);
        } else if ("dog".equals(petKind)) {
            rounded(c, -14, -5, 14, 5, 4, CREAM, INK, 2);
            ellipse(c, -19, -10, -10, 1, CREAM); ellipse(c, -19, -1, -10, 10, CREAM);
            ellipse(c, 10, -10, 19, 1, CREAM); ellipse(c, 10, -1, 19, 10, CREAM);
        } else {
            path.reset(); path.moveTo(-12, 0); path.cubicTo(-7, -12, 8, -11, 13, 0);
            path.cubicTo(8, 11, -7, 12, -12, 0); path.lineTo(-22, -8);
            path.lineTo(-22, 8); path.close(); sticker(c, 0xFFE3B984);
            ellipse(c, 4, -3, 7, 0, INK);
        }
        c.restore();
    }
    private void drawBall(Canvas c, float x, float y, float angle) {
        c.save(); c.translate(x, y); c.rotate(angle);
        ovalSticker(c, -14, -14, 14, 14, 0xFFE3A598);
        line(c, -10, -7, 9, 8, CREAM, 2); line(c, -12, 0, 3, 12, CREAM, 2);
        line(c, -4, -12, 12, 0, CREAM, 2);
        c.restore();
    }
    private void drawPaw(Canvas c, float x, float y, float s, int color) {
        c.save(); c.translate(x, y); c.scale(s, s); c.rotate(-16);
        ellipse(c, -8, -2, 8, 10, color);
        ellipse(c, -14, -12, -7, -3, color); ellipse(c, -5, -17, 2, -7, color);
        ellipse(c, 5, -14, 12, -5, color); c.restore();
    }

    private void spawnBurst(int kind, int count) {
        for (Fx fx : particles) {
            if (count == 0) break;
            if (fx.life < fx.duration) continue;
            float side = count % 2 == 0 ? -1f : 1f;
            fx.x = 360f + side * (85f + rng.nextFloat() * 22f);
            fx.y = 178f + rng.nextFloat() * 32f;
            fx.vx = side * (8f + rng.nextFloat() * 14f);
            fx.vy = -35f - rng.nextFloat() * 38f;
            fx.life = 0; fx.duration = 1.1f + rng.nextFloat() * 0.8f;
            fx.size = 8f + rng.nextFloat() * 5f;
            fx.kind = kind; fx.color = kind == 0 ? 0xFFE9A49A : 0xFFE7BD6C;
            count--;
        }
    }
    private void spawnZ(float x, float y) {
        for (Fx fx : particles) if (fx.life >= fx.duration) {
            fx.x = x; fx.y = y; fx.vx = 9; fx.vy = -19;
            fx.life = 0; fx.duration = 2.4f; fx.size = 14; fx.kind = 2;
            return;
        }
    }
    private void drawParticles(Canvas c, float dt) {
        for (Fx fx : particles) {
            if (fx.life >= fx.duration) continue;
            fx.life += dt; fx.x += fx.vx * dt; fx.y += fx.vy * dt;
            float alpha = Math.max(0, 1f - fx.life / fx.duration);
            if (fx.kind == 0) drawHeart(c, fx.x, fx.y, fx.size, fx.color, alpha);
            else if (fx.kind == 1) drawStar(c, fx.x, fx.y, fx.size, fx.color, alpha);
            else {
                text.setColor(0xFF9C8BAC); text.setAlpha((int) (220 * alpha));
                text.setTextSize(fx.size); c.drawText("z", fx.x, fx.y, text); text.setAlpha(255);
            }
        }
    }
    private void drawHeart(Canvas c, float x, float y, float r, int color, float alpha) {
        path.reset(); path.moveTo(x, y + r * 0.65f);
        path.cubicTo(x - r * 1.5f, y - r * 0.2f, x - r * 0.6f, y - r, x, y - r * 0.4f);
        path.cubicTo(x + r * 0.6f, y - r, x + r * 1.5f, y - r * 0.2f, x, y + r * 0.65f);
        path.close(); fill.setColor(color); fill.setAlpha((int) (255 * alpha)); c.drawPath(path, fill); fill.setAlpha(255);
    }
    private void drawStar(Canvas c, float x, float y, float r, int color, float alpha) {
        path.reset();
        for (int i = 0; i < 10; i++) {
            double a = -Math.PI / 2 + i * Math.PI / 5;
            float radius = i % 2 == 0 ? r : r * 0.48f;
            float px = x + (float) Math.cos(a) * radius, py = y + (float) Math.sin(a) * radius;
            if (i == 0) path.moveTo(px, py); else path.lineTo(px, py);
        }
        path.close(); fill.setColor(color); fill.setAlpha((int) (255 * alpha)); c.drawPath(path, fill); fill.setAlpha(255);
    }

    private void wrapBubble() {
        text.setTextSize(22f * fontScale);
        int start = 0; bubbleLineCount = 0;
        while (start < bubbleText.length() && bubbleLineCount < bubbleLines.length) {
            int count = text.breakText(bubbleText, start, bubbleText.length(), true, 590, null);
            if (count == 0) break;
            bubbleLines[bubbleLineCount++] = bubbleText.substring(start, start + count);
            start += count;
        }
        if (start < bubbleText.length() && bubbleLineCount > 0) {
            String last = bubbleLines[bubbleLineCount - 1];
            int count = text.breakText(last, true, 590 - text.measureText("…"), null);
            bubbleLines[bubbleLineCount - 1] = last.substring(0, count) + "…";
        }
    }
    private float bubbleHeight() { return bubbleLineCount * 26f * fontScale + 12f; }

    private void drawBubble(Canvas c) {
        text.setTextSize(22f * fontScale);
        float width = 0;
        for (int i = 0; i < bubbleLineCount; i++) width = Math.max(width, text.measureText(bubbleLines[i]));
        width = Math.min(622, width + 32);
        float height = bubbleHeight();
        rounded(c, 360 - width / 2, 342 - height, 360 + width / 2, 342, 15, 0xFFFFF2E5, 0, 0);
        path.reset(); path.moveTo(350, 343 - height); path.lineTo(360, 336 - height);
        path.lineTo(367, 343 - height); path.close(); fill.setColor(0xFFFFF2E5); c.drawPath(path, fill);
        for (int i = 0; i < bubbleLineCount; i++) label(c, bubbleLines[i], 360,
                342 - height + 6f + 21f * fontScale + i * 26f * fontScale, 22, INK);
    }

    // Reuse paints, paths and bounds: drawing a frame allocates no temporary geometry.
    private void sticker(Canvas c, int color) {
        stroke.setColor(0xFFFFFEFA); stroke.setStrokeWidth(10); c.drawPath(path, stroke);
        fill.setColor(color); c.drawPath(path, fill);
        stroke.setColor(INK); stroke.setStrokeWidth(2.8f); c.drawPath(path, stroke);
    }
    private void ovalSticker(Canvas c, float l, float t, float r, float b, int color) {
        rect.set(l, t, r, b);
        stroke.setColor(0xFFFFFEFA); stroke.setStrokeWidth(8); c.drawOval(rect, stroke);
        fill.setColor(color); c.drawOval(rect, fill);
        stroke.setColor(INK); stroke.setStrokeWidth(2.6f); c.drawOval(rect, stroke);
    }
    private void ellipse(Canvas c, float l, float t, float r, float b, int color) {
        rect.set(l, t, r, b); fill.setColor(color); c.drawOval(rect, fill);
    }
    private void rounded(Canvas c, float l, float t, float r, float b, float radius, int color, int border, float weight) {
        rect.set(l, t, r, b); fill.setColor(color); c.drawRoundRect(rect, radius, radius, fill);
        if (weight > 0) { stroke.setColor(border); stroke.setStrokeWidth(weight); c.drawRoundRect(rect, radius, radius, stroke); }
    }
    private void line(Canvas c, float x1, float y1, float x2, float y2, int color, float weight) {
        stroke.setColor(color); stroke.setStrokeWidth(weight); c.drawLine(x1, y1, x2, y2, stroke);
    }
    private void label(Canvas c, String value, float x, float y, float size, int color) {
        text.setColor(color); text.setTextSize(size * fontScale); c.drawText(value, x, y, text);
    }
}
