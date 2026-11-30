package com.lx04.study.views;

import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;

/** The original biscuit, lifted from the dog feeding cell with its wool texture intact. */
final class DogBoneLayer {
    // The muzzle overlaps the upper edge. These points trace only exposed biscuit pixels.
    private static final int[] EDGE = {
            124, 195, 136, 197, 144, 200, 153, 198, 161, 196, 170, 197, 182, 193,
            185, 201, 182, 207, 182, 210, 185, 216, 185, 220, 180, 223, 172, 225,
            165, 220, 148, 221, 143, 226, 137, 228, 131, 227, 126, 224, 126, 218,
            129, 212, 125, 208
    };
    private static final float CENTER_X = 155f / 320f, CENTER_Y = 211f / 320f;
    private static final float FEEDING_FLOOR = 295f / 320f;

    private Bitmap biscuit;
    private int[] collar;
    private int cellSize, left, top, width, height;

    boolean isPrepared() { return biscuit != null; }

    boolean prepare(Bitmap sheet) {
        if (biscuit != null) return true;
        if (sheet == null) return false;
        cellSize = sheet.getWidth() / 3;
        float scale = cellSize / 320f;
        left = (int) (115 * scale);
        top = (int) (184 * scale);
        width = (int) Math.ceil(196 * scale) - left;
        height = (int) Math.ceil(240 * scale) - top;
        int cellLeft = cellSize * 2;
        int[] sourcePixels = new int[width * height];
        collar = new int[sourcePixels.length];
        sheet.getPixels(sourcePixels, 0, width, cellLeft + left, top, width, height);
        int idleLeft = (int) (125 * scale), idleTop = (int) (148 * scale);
        int idleWidth = (int) Math.ceil(210 * scale) - idleLeft;
        int idleHeight = (int) Math.ceil(243 * scale) - idleTop;
        int[] idle = new int[idleWidth * idleHeight];
        // Align the unobstructed muzzle and scarf in the original standby crop to the feeding face.
        sheet.getPixels(idle, 0, idleWidth, idleLeft, idleTop, idleWidth, idleHeight);
        int[] cutout = new int[sourcePixels.length];
        for (int row = 0; row < height; row++) {
            for (int col = 0; col < width; col++) {
                int i = row * width + col;
                int pixel = sourcePixels[i];
                float x = (left + col + .5f) / scale;
                float y = (top + row + .5f) / scale;
                float coverage = outlineCoverage(x, y);
                if (coverage > 0f && (pixel >>> 16 & 255) >= 140) {
                    int alpha = Math.round((pixel >>> 24) * coverage);
                    cutout[i] = (alpha << 24) | (pixel & 0xffffff);
                }
                float blend = smooth((x - 115f) / 8f) * smooth((196f - x) / 9f)
                        * smooth((y - 184f) / 9f) * smooth((240f - y) / 9f);
                float sampleX = x + 12f;
                float sampleY = 156f + (y - 187f) * 1.55f + (x - 155f) * .055f;
                if (sampleY >= 206f && sampleX >= 182f) sampleX = 166f + (sampleX - 182f) % 13f;
                int rx = Math.max(0, Math.min(idleWidth - 1, Math.round(sampleX * scale) - idleLeft));
                int ry = Math.max(0, Math.min(idleHeight - 1, Math.round(sampleY * scale) - idleTop));
                collar[i] = blendPatch(pixel, idle[ry * idleWidth + rx], blend);
            }
        }
        biscuit = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888);
        biscuit.setPixels(cutout, 0, width, 0, 0, width, height);
        return true;
    }

    void clearFrom(Bitmap body) {
        body.setPixels(collar, 0, width, left, top, width, height);
    }

    void draw(Canvas canvas, Paint paint, RectF destination, PetChoreography.Frame frame,
              float width, float side, float ground, float poseFloor) {
        float floor = frame.pose == PetChoreography.EATING ? poseFloor : FEEDING_FLOOR;
        float x = (width - side) * .5f + (CENTER_X + frame.boneX) * side;
        float y = ground + (CENTER_Y - floor + frame.boneY) * side;
        float unit = frame.boneScale * side / cellSize;
        float l = x + (left - CENTER_X * cellSize) * unit;
        float t = y + (top - CENTER_Y * cellSize) * unit;
        destination.set(l, t, l + this.width * unit, t + height * unit);
        canvas.save();
        canvas.translate(frame.x * side, frame.y * side);
        canvas.rotate(frame.angle, width * .5f, ground);
        canvas.rotate(frame.boneAngle, x, y);
        paint.setAlpha(Math.round(frame.boneAlpha * 255f));
        canvas.drawBitmap(biscuit, null, destination, paint);
        paint.setAlpha(255);
        canvas.restore();
    }

    private static float outlineCoverage(float x, float y) {
        boolean inside = false;
        float edge = Float.POSITIVE_INFINITY;
        for (int i = 0, j = EDGE.length - 2; i < EDGE.length; j = i, i += 2) {
            float ax = EDGE[j], ay = EDGE[j + 1];
            float bx = EDGE[i], by = EDGE[i + 1];
            if ((ay > y) != (by > y) && x < ax + (bx - ax) * (y - ay) / (by - ay)) inside = !inside;
            float dx = bx - ax, dy = by - ay;
            float t = Math.max(0f, Math.min(1f, ((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy)));
            float px = x - ax - t * dx, py = y - ay - t * dy;
            edge = Math.min(edge, px * px + py * py);
        }
        float feather = .5f + (inside ? 1f : -1f) * (float) Math.sqrt(edge);
        return Math.max(0f, Math.min(1f, feather));
    }

    private static float smooth(float value) {
        float t = Math.max(0f, Math.min(1f, value));
        return t * t * (3f - 2f * t);
    }

    private static int blendPatch(int base, int patch, float coverage) {
        int r = channel(base >>> 16, patch >>> 16, coverage);
        int g = channel(base >>> 8, patch >>> 8, coverage);
        int b = channel(base, patch, coverage);
        return (base & 0xff000000) | (r << 16) | (g << 8) | b;
    }

    private static int channel(int base, int patch, float coverage) {
        return Math.round((base & 255) * (1f - coverage) + (patch & 255) * coverage);
    }
}
