package com.lx04.study.views;

import android.content.res.Resources;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.RadialGradient;
import android.graphics.Rect;
import android.graphics.RectF;
import android.graphics.Shader;
import android.util.LruCache;

import com.lx04.study.R;

import java.util.Arrays;

/** Transparent three-column, two-row pose atlases for home and standby. */
final class PetArtwork implements DeskPetView.PoseRenderer {
    private static final int MESH = 12;
    private static final int FEEDING_MESH = 20;
    private static final float FLOOR = .90f;
    private static final float POSE_TRANSITION_SECONDS = .12f;
    private static final LruCache<Integer, Bitmap> SHEETS = new LruCache<Integer, Bitmap>(5 * 1024 * 1024) {
        @Override protected int sizeOf(Integer key, Bitmap bitmap) {
            return bitmap.getAllocationByteCount();
        }
    };
    private final Resources resources;
    private final Paint paint = new Paint(Paint.FILTER_BITMAP_FLAG);
    private final Paint shadow = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint crumb = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Rect source = new Rect();
    private final RectF destination = new RectF();
    private final RectF cell = new RectF();
    private final PetChoreography.Frame frame = new PetChoreography.Frame();
    private final PetChoreography.Frame lastFrame = new PetChoreography.Frame();
    private final PetChoreography.Frame outgoingFrame = new PetChoreography.Frame();
    private final float[] points = new float[2 * (FEEDING_MESH + 1) * (FEEDING_MESH + 1)];
    private Bitmap stagedPose;
    private Bitmap outgoingPose;
    private final BallLayer ball = new BallLayer();
    private final DogBoneLayer bone = new DogBoneLayer();
    private final Canvas poseCanvas = new Canvas();
    private int[] alphaRow;
    private float poseFloor = FLOOR;
    private float outgoingFloor = FLOOR;
    private float blendStarted = -1f;
    private int stagedResource = -1, stagedIndex = -1;
    private boolean stagedWithoutProp, previouslyMoving;

    PetArtwork(Resources resources) {
        this.resources = resources;
        shadow.setShader(new RadialGradient(0f, 0f, 1f,
                new int[]{0x29705039, 0x1A705039, 0x00705039},
                new float[]{0f, .5f, 1f}, Shader.TileMode.CLAMP));
    }

    @Override public boolean draw(Canvas canvas, String kind, int pose, float width, float height) {
        previouslyMoving = false;
        blendStarted = -1f;
        if (!prepareStage(resourceFor(kind), pose, false, false, 0f)) return false;
        float side = Math.min(width, height);
        float ground = (height - side) * .5f + FLOOR * side;
        positionPose(width, side, ground, poseFloor);
        drawShadow(canvas, width * .5f, ground, side * .32f, side * .045f, 255);
        canvas.drawBitmap(stagedPose, null, destination, paint);
        return true;
    }

    @Override public boolean drawStage(Canvas canvas, String kind, int pose, float width, float height,
                                     float age, float elapsed, float touchX, float touchY,
                                     boolean touching, boolean moving) {
        if (!moving) return draw(canvas, kind, pose, width, height);
        int resource = resourceFor(kind);
        PetChoreography.sample(frame, pose, kind, age, elapsed, touchX, touching);
        if (pose == PetChoreography.PLAYING && ball.resource != resource
                && !ball.prepare(resource, loadSheet(resource))) return false;
        boolean dogMeal = pose == PetChoreography.EATING && resource == R.drawable.pet_cutout_dog;
        if (dogMeal && !bone.isPrepared() && !bone.prepare(loadSheet(resource))) return false;
        boolean detach = frame.pose == PetChoreography.PLAYING || (dogMeal && frame.pose == PetChoreography.EATING);
        if (!prepareStage(resource, frame.pose, detach, true, elapsed)) return false;
        float side = Math.min(width, height);
        float ground = (height - side) * .5f + FLOOR * side;
        float lift = Math.min(.20f, Math.max(0f, -frame.y)) * 3f;
        drawShadow(canvas, width * .5f + frame.x * side, ground,
                side * (.32f - lift * .12f), side * .045f, Math.round(255f - 170f * lift));
        int incomingAlpha = 255;
        if (blendStarted >= 0f) {
            float progress = (elapsed - blendStarted) / POSE_TRANSITION_SECONDS;
            if (progress >= 0f && progress < 1f) {
                float blend = progress * progress * (3f - 2f * progress);
                incomingAlpha = Math.round(blend * 255f);
                drawPose(canvas, outgoingPose, outgoingFrame, width, side, ground,
                        outgoingFloor, 255 - incomingAlpha, 0);
            } else {
                blendStarted = -1f;
            }
        }
        int mesh = frame.pose == PetChoreography.PROFILE ? 0 : frame.pose == PetChoreography.EATING ? FEEDING_MESH : MESH;
        if (mesh > 0) {
            PetMotion.vertices(points, mesh, frame.pose, kind, age, elapsed,
                    touchX, touchY - (FLOOR - poseFloor), touching);
        }
        drawPose(canvas, stagedPose, frame, width, side, ground, poseFloor, incomingAlpha, mesh);
        if (frame.ballOpacity > 0f) drawBall(canvas, width, side, ground);
        if (frame.boneAlpha > 0f) bone.draw(canvas, paint, destination, frame, width, side, ground, poseFloor);
        if (frame.pose == PetChoreography.EATING) drawCrumbs(canvas, kind, width, side, ground, age);
        lastFrame.copyFrom(frame);
        previouslyMoving = true;
        return true;
    }

    private void drawPose(Canvas canvas, Bitmap bitmap, PetChoreography.Frame motion,
                          float width, float side, float ground, float floor, int alpha, int mesh) {
        positionPose(width, side, ground, floor);
        float pivot = width * .5f;
        canvas.save();
        canvas.translate(motion.x * side, motion.y * side);
        canvas.rotate(motion.angle, pivot, ground);
        canvas.scale(motion.mirror ? -motion.scale : motion.scale, motion.scale, pivot, ground);
        paint.setAlpha(alpha);
        if (mesh > 0) {
            int coordinates = 2 * (mesh + 1) * (mesh + 1);
            for (int i = 0; i < coordinates; i += 2) {
                points[i] = destination.left + side * points[i];
                points[i + 1] = destination.top + side * points[i + 1];
            }
            canvas.drawBitmapMesh(bitmap, mesh, mesh, points, 0, null, 0, paint);
        } else {
            canvas.drawBitmap(bitmap, null, destination, paint);
        }
        paint.setAlpha(255);
        canvas.restore();
    }

    private boolean prepareStage(int resource, int pose, boolean withoutProp, boolean moving, float elapsed) {
        if (stagedResource == resource && stagedIndex == pose && stagedWithoutProp == withoutProp) return true;
        Bitmap sheet = loadSheet(resource);
        if (sheet == null) return false;
        // Keep one spare cell for same-pet transitions. Rapid taps reuse the two existing cells.
        if (moving && previouslyMoving && stagedResource == resource && stagedPose != null) {
            Bitmap spare = outgoingPose;
            outgoingPose = stagedPose;
            outgoingFloor = poseFloor;
            outgoingFrame.copyFrom(lastFrame);
            stagedPose = spare;
            blendStarted = elapsed;
        } else {
            blendStarted = -1f;
        }
        selectCell(sheet, pose);
        int w = source.width(), h = source.height();
        if (stagedPose == null || stagedPose.getWidth() != w || stagedPose.getHeight() != h) {
            stagedPose = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
        }
        poseCanvas.setBitmap(stagedPose);
        cell.set(0, 0, w, h);
        if (alphaRow == null || alphaRow.length != w) alphaRow = new int[w];
        // Reuse the cell bitmap, including when a transparent pose replaces another one.
        stagedPose.eraseColor(Color.TRANSPARENT);
        poseCanvas.drawBitmap(sheet, source, cell, paint);
        if (withoutProp) {
            if (pose == PetChoreography.PLAYING) ball.clearFrom(stagedPose);
            else bone.clearFrom(stagedPose);
        }
        poseFloor = findFloor(w, h);
        stagedResource = resource;
        stagedIndex = pose;
        stagedWithoutProp = withoutProp;
        return true;
    }

    private float findFloor(int width, int height) {
        // Use several opaque pixels on the lowest row so faint cutout edges
        // and isolated pixels cannot shift the character's feet.
        int required = Math.max(2, width / 50);
        for (int y = height - 1; y >= height / 2; y--) {
            stagedPose.getPixels(alphaRow, 0, width, 0, y, width, 1);
            int solid = 0;
            for (int pixel : alphaRow) {
                if ((pixel >>> 24) >= 192 && ++solid >= required) {
                    return (y + 1f) / height;
                }
            }
        }
        return FLOOR;
    }

    private void drawShadow(Canvas canvas, float x, float y, float width, float height, int alpha) {
        canvas.save();
        canvas.translate(x, y);
        canvas.scale(width, height);
        shadow.setAlpha(alpha);
        canvas.drawCircle(0f, 0f, 1f, shadow);
        canvas.restore();
    }

    private void drawBall(Canvas canvas, float width, float side, float ground) {
        Rect crop = ball.crop;
        float unit = side / ball.cellSize;
        float x = (width - side) * .5f + ball.centerX * unit + frame.ballX * side;
        float y = ground - (ball.bottom - ball.centerY) * unit - frame.ballLift * side;
        float left = x - (ball.centerX - crop.left) * unit;
        float top = y - (ball.centerY - crop.top) * unit;
        int alpha = Math.round(255f * frame.ballOpacity);
        drawShadow(canvas, x, ground, ball.radius * unit * .89f, side * .018f, alpha);
        destination.set(left, top, left + crop.width() * unit, top + crop.height() * unit);
        canvas.save();
        canvas.rotate((float) Math.toDegrees(frame.ballX * ball.cellSize / ball.radius), x, y);
        paint.setAlpha(alpha);
        canvas.drawBitmap(ball.bitmap, null, destination, paint);
        paint.setAlpha(255);
        canvas.restore();
    }

    private void drawCrumbs(Canvas canvas, String kind, float width, float side, float ground, float age) {
        float time = PetMeal.crumbAge(kind, age) / .34f;
        if (time < 0f || time >= 1f) return;
        boolean bunny = "bunny".equals(kind);
        boolean dog = "dog".equals(kind);
        float x = (width - side) * .5f + (bunny ? .354f : dog ? .485f + frame.boneX : .425f) * side;
        float y = ground + ((bunny ? .794f : dog ? .657f + frame.boneY : .678f) - poseFloor) * side;
        canvas.save();
        canvas.translate(frame.x * side, frame.y * side);
        canvas.rotate(frame.angle, width * .5f, ground);
        crumb.setColor(bunny ? 0xFFE59B53 : dog ? 0xFFD5AC78 : 0xFFD58E55);
        crumb.setAlpha(Math.round(210f * (1f - time)));
        for (int i = 0; i < (dog ? 3 : 2); i++) {
            float progress = Math.min(1f, time * (1.6f - .23f * i));
            float distance = (.027f + .097f * progress) * side;
            float fall = (.022f - (.075f + .018f * i) * progress + .145f * progress * progress) * side;
            float direction = bunny || i != 1 ? -1f : 1f;
            canvas.drawCircle(x + direction * distance, y + fall, side * (.008f - .0014f * i), crumb);
        }
        canvas.restore();
    }

    private static int resourceFor(String kind) {
        return "dog".equals(kind) ? R.drawable.pet_cutout_dog
                : "bunny".equals(kind) ? R.drawable.pet_cutout_bunny : R.drawable.pet_cutout_cat;
    }

    private Bitmap loadSheet(int resource) {
        Bitmap sheet = SHEETS.get(resource);
        if (sheet == null) {
            try {
                sheet = BitmapFactory.decodeResource(resources, resource);
            } catch (Resources.NotFoundException ignored) {
                return null;
            }
            if (sheet == null) return null;
            SHEETS.put(resource, sheet);
        }
        return sheet;
    }

    private void selectCell(Bitmap sheet, int pose) {
        int cellWidth = sheet.getWidth() / 3;
        int cellHeight = sheet.getHeight() / 2;
        int left = pose % 3 * cellWidth;
        int top = pose / 3 * cellHeight;
        source.set(left, top, left + cellWidth, top + cellHeight);
    }

    private void positionPose(float width, float side, float ground, float floor) {
        float x = (width - side) / 2f;
        float y = ground - floor * side;
        destination.set(x, y, x + side, y + side);
    }

    /** The play pose is the only atlas cell with a prop that moves independently. */
    private static final class BallLayer {
        private final Rect crop = new Rect();
        private Bitmap bitmap;
        private int[] pixels, bodyPixels;
        private int resource = -1, cellSize, bottom;
        private float centerX, centerY, radius;

        boolean prepare(int resource, Bitmap sheet) {
            if (sheet == null) return false;
            boolean dog = resource == R.drawable.pet_cutout_dog;
            boolean bunny = resource == R.drawable.pet_cutout_bunny;
            cellSize = sheet.getWidth() / 3;
            // Measured on the transparent 320×320 play cells. Keep the paw color
            // where its silhouette meets the rim of the cat or dog ball.
            float scale = cellSize / 320f;
            centerX = (dog ? 233.7f : bunny ? 200.1f : 247.5f) * scale;
            centerY = (dog ? 244f : bunny ? 239.9f : 253.5f) * scale;
            radius = (dog || bunny ? 32f : 26f) * scale;
            float rim = radius + (dog ? 1.65f : bunny ? 1.3f : 2.7f) * scale;
            crop.set((int) (centerX - rim), (int) (centerY - rim),
                    (int) Math.ceil(centerX + rim), (int) Math.ceil(centerY + rim));
            int width = crop.width(), height = crop.height();
            if (bitmap == null || bitmap.getWidth() != width || bitmap.getHeight() != height) {
                bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888);
                pixels = new int[width * height];
                bodyPixels = new int[pixels.length];
            }
            sheet.getPixels(pixels, 0, width, crop.left, sheet.getHeight() / 2 + crop.top, width, height);
            bottom = crop.top;
            float solid = radius - (dog ? 4f : 6f) * scale;
            for (int row = 0; row < height; row++) {
                float dy = crop.top + row + .5f - centerY;
                for (int col = 0; col < width; col++) {
                    float dx = crop.left + col + .5f - centerX;
                    float distance = dx * dx + dy * dy;
                    int i = row * width + col;
                    int pixel = pixels[i];
                    boolean visible = (pixel >>> 24) > 0 && distance <= rim * rim;
                    boolean separated = bunny || distance <= solid * solid || dy > 7f * scale
                            || isBallColor(pixel, dog);
                    if (!visible || !separated) {
                        pixels[i] = 0;
                    } else if ((pixel >>> 24) >= 128) {
                        bottom = Math.max(bottom, crop.top + row + 1);
                    }
                }
            }
            if (dog) fillDogBallRim(width, height, scale);
            else bitmap.setPixels(pixels, 0, width, 0, 0, width, height);
            this.resource = resource;
            return true;
        }

        private void fillDogBallRim(int width, int height, float scale) {
            System.arraycopy(pixels, 0, bodyPixels, 0, pixels.length);
            for (int row = 0; row < height; row++) {
                for (int col = 0; col < width; col++) {
                    int i = row * width + col;
                    float x = crop.left + col + .5f - centerX;
                    float y = crop.top + row + .5f - centerY;
                    float distance = (float) Math.sqrt(x * x + y * y);
                    int alpha = Math.min(255, (int) ((radius + .5f - distance) * 255f));
                    if (alpha <= (pixels[i] >>> 24) || distance <= 7f * scale) continue;

                    // Extend the adjacent wool texture into the rim hidden by the paw.
                    float inward = 1f - 7f * scale / distance;
                    int sampleX = (int) (centerX + inward * x) - crop.left;
                    int sampleY = (int) (centerY + inward * y) - crop.top;
                    int sample = pixels[sampleY * width + sampleX];
                    if ((sample >>> 24) >= 192) bodyPixels[i] = (alpha << 24) | (sample & 0xFFFFFF);
                }
            }
            bitmap.setPixels(bodyPixels, 0, width, 0, 0, width, height);
        }

        private boolean isBallColor(int pixel, boolean dog) {
            int red = (pixel >>> 16) & 255;
            int green = (pixel >>> 8) & 255;
            int blue = pixel & 255;
            return dog ? blue - red > 6 && green - red > 5 : green + 3 >= red;
        }

        void clearFrom(Bitmap body) {
            int width = crop.width(), height = crop.height();
            body.getPixels(bodyPixels, 0, width, crop.left, crop.top, width, height);
            for (int i = 0; i < pixels.length; i++) {
                if (pixels[i] != 0) bodyPixels[i] = 0;
            }
            body.setPixels(bodyPixels, 0, width, crop.left, crop.top, width, height);
            if (resource == R.drawable.pet_cutout_dog) {
                // The far paw is mostly hidden behind the baked-in ball. Its
                // visible tip would float once the ball moves away.
                int left = cellSize * 242 / 320, top = cellSize * 210 / 320;
                int tipWidth = cellSize * 279 / 320 - left;
                int tipHeight = cellSize * 252 / 320 - top;
                Arrays.fill(bodyPixels, 0, tipWidth * tipHeight, 0);
                body.setPixels(bodyPixels, 0, tipWidth, left, top, tipWidth, tipHeight);
            }
        }
    }
}
