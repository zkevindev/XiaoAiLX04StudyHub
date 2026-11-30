package com.lx04.study.views;

/** Secondary articulation within the approved transparent portrait cells. */
final class PetMotion {
    private static final int IDLE = 0, PETTING = 1, EATING = 2, PLAYING = 3, SLEEPING = 4;
    private static final float GROUND = .91f;

    // The ears and tails rotate about their attachment points. Their masks end
    // before the eyes and muzzle so the expression follows the body as a solid shape.
    private static final Rig[] CAT = {
            new Rig(limb(.27f, .22f, .13f, .14f, .30f, .32f), limb(.66f, .28f, .13f, .13f, .59f, .37f),
                    limb(.82f, .59f, .17f, .26f, .71f, .80f), null),
            new Rig(limb(.23f, .28f, .14f, .12f, .29f, .39f), limb(.49f, .22f, .13f, .14f, .49f, .35f),
                    limb(.80f, .43f, .18f, .27f, .73f, .70f), null),
            new Rig(limb(.21f, .33f, .14f, .13f, .28f, .44f), limb(.61f, .28f, .15f, .14f, .55f, .38f),
                    limb(.85f, .55f, .14f, .24f, .75f, .75f), null),
            new Rig(limb(.46f, .28f, .12f, .11f, .47f, .38f), limb(.76f, .27f, .12f, .12f, .73f, .39f),
                    limb(.20f, .20f, .19f, .23f, .21f, .43f), null),
            new Rig(null, limb(.49f, .31f, .13f, .12f, .45f, .39f), null,
                    limb(.73f, .59f, .19f, .18f, .72f, .73f))
    };
    private static final Rig[] DOG = {
            new Rig(limb(.31f, .21f, .11f, .12f, .36f, .32f), limb(.67f, .18f, .12f, .12f, .62f, .31f),
                    limb(.77f, .56f, .14f, .20f, .70f, .70f), null),
            new Rig(limb(.23f, .34f, .10f, .12f, .30f, .40f), limb(.52f, .17f, .14f, .13f, .49f, .30f),
                    limb(.78f, .48f, .11f, .22f, .72f, .66f), null),
            new Rig(limb(.27f, .26f, .12f, .11f, .32f, .38f), limb(.64f, .22f, .12f, .12f, .62f, .34f),
                    limb(.77f, .42f, .13f, .16f, .72f, .60f), limb(.75f, .79f, .10f, .12f, .75f, .71f)),
            new Rig(limb(.44f, .36f, .10f, .10f, .48f, .47f), limb(.75f, .30f, .12f, .12f, .71f, .42f),
                    limb(.28f, .20f, .16f, .20f, .33f, .41f), null),
            new Rig(limb(.18f, .47f, .11f, .10f, .25f, .53f), limb(.50f, .34f, .12f, .12f, .49f, .44f), null,
                    limb(.77f, .55f, .16f, .19f, .75f, .70f))
    };
    private static final Rig[] BUNNY = {
            new Rig(limb(.38f, .24f, .15f, .23f, .40f, .41f), limb(.67f, .29f, .18f, .20f, .53f, .44f), null, null),
            new Rig(limb(.42f, .24f, .14f, .23f, .43f, .42f), limb(.73f, .38f, .19f, .14f, .57f, .48f), null, null),
            new Rig(limb(.44f, .24f, .14f, .23f, .44f, .44f), limb(.69f, .36f, .18f, .15f, .55f, .48f),
                    limb(.75f, .71f, .13f, .13f, .70f, .80f), limb(.59f, .82f, .09f, .09f, .56f, .74f)),
            new Rig(limb(.43f, .22f, .14f, .21f, .44f, .40f), limb(.64f, .27f, .18f, .17f, .52f, .42f), null, null),
            new Rig(null, limb(.63f, .46f, .17f, .11f, .49f, .44f), null,
                    limb(.76f, .63f, .16f, .17f, .75f, .75f))
    };

    // The chin and wrists are separate. The cat and rabbit move their paws and
    // food as one grip, while the dog's paws stay braced as it holds the bone in its mouth.
    private static final MealRig CAT_MEAL = new MealRig(
            limb(.424f, .682f, .130f, .039f, .418f, .678f),
            limb(.421f, .766f, .178f, .109f, .421f, .755f), Limb.NONE, .046f, .29f);
    private static final MealRig DOG_MEAL = new MealRig(
            limb(.496f, .648f, .137f, .046f, .498f, .621f),
            limb(.476f, .805f, .161f, .100f, .463f, .755f), Limb.NONE, -.033f, .24f);
    private static final MealRig BUNNY_MEAL = new MealRig(
            limb(.382f, .797f, .112f, .040f, .377f, .778f),
            limb(.376f, .863f, .138f, .093f, .376f, .836f),
            limb(.284f, .790f, .059f, .047f, .324f, .819f), .052f, .16f);

    private PetMotion() {}

    /** Fills row-major mesh coordinates. Times are in seconds and touch is local to the cell. */
    static void vertices(float[] out, int meshSize, int pose, String kind, float age, float elapsed,
                         float touchX, float touchY, boolean touching) {
        boolean bunny = "bunny".equals(kind);
        boolean dog = "dog".equals(kind);
        if (pose < IDLE || pose > SLEEPING) pose = IDLE;
        age = Float.isFinite(age) ? Math.max(0f, age) : 0f;
        elapsed = Float.isFinite(elapsed) ? Math.max(0f, elapsed) : 0f;
        Rig rig = (bunny ? BUNNY : dog ? DOG : CAT)[pose];
        float phase, left, right, tail = 0f, lower = 0f;
        float bite = 0f, brace = 0f, open = 0f;
        MealRig meal = null;
        switch (pose) {
            case PETTING:
                left = -.26f * pulse(age, .12f, .78f, 1.72f) + .14f * pulse(age, 2.38f, 2.74f, 3.30f);
                right = .20f * pulse(age, .30f, 1.03f, 1.98f) - .13f * pulse(age, 2.51f, 2.90f, 3.64f);
                tail = (dog ? .29f : .23f) * wag(age, .52f, 1.40f, 3.92f, dog ? 11.2f : 5.4f);
                break;
            case EATING:
                meal = bunny ? BUNNY_MEAL : dog ? DOG_MEAL : CAT_MEAL;
                bite = PetMeal.bite(kind, age);
                brace = PetMeal.brace(kind, age);
                open = PetMeal.open(kind, age);
                left = .15f * pulse(age, .35f, .79f, 1.33f) - .17f * bite;
                right = -.18f * pulse(age, .42f, .96f, 1.44f) + .13f * open;
                tail = (dog ? .26f : .19f) * wag(age, 1.53f, 2.43f, 4.50f, dog ? 9.4f : 4.0f);
                lower = -.013f * brace;
                break;
            case PLAYING:
                left = -.36f * pulse(age, .48f, .89f, 1.31f) + .24f * pulse(age, 1.11f, 1.36f, 1.76f)
                        - .27f * pulse(age, 2.08f, 2.46f, 2.94f);
                right = .39f * pulse(age, .63f, 1.01f, 1.48f) - .19f * pulse(age, 1.30f, 1.53f, 1.84f)
                        + .34f * pulse(age, 2.19f, 2.58f, 3.04f);
                tail = -.43f * pulse(age, .42f, .85f, 1.33f) + .26f * pulse(age, 1.19f, 1.48f, 1.94f)
                        - .31f * pulse(age, 2.10f, 2.46f, 2.93f) + .19f * pulse(age, 2.73f, 3.06f, 3.65f);
                break;
            case SLEEPING:
                phase = age % 9.4f;
                left = -.12f * pulse(phase, 4.97f, 5.11f, 5.38f);
                right = .17f * pulse(phase, 5.08f, 5.26f, 5.56f) - .08f * pulse(phase, 5.41f, 5.59f, 5.84f);
                lower = -.033f * (.5f - .5f * (float) Math.cos(age * (bunny ? 1.16 : 1.27)));
                break;
            default:
                phase = (elapsed + (bunny ? .85f : dog ? .35f : 0f)) % 6.8f;
                left = -.26f * pulse(phase, .90f, 1.17f, 1.54f) + .13f * pulse(phase, 1.36f, 1.60f, 1.91f);
                right = .24f * pulse(phase, 3.75f, 4.01f, 4.45f) - .11f * pulse(phase, 4.38f, 4.56f, 4.78f);
                tail = dog ? .26f * wag(phase, .20f, 1.02f, 3.38f, 9.6f)
                        : .30f * wag(phase, .63f, 1.90f, 5.25f, 3.5f);
                break;
        }
        if (touching && Float.isFinite(touchX) && pose <= PETTING) {
            float turn = Math.max(-1f, Math.min(1f, (touchX - .5f) * 2f));
            left += turn * .12f;
            right += turn * .13f;
        }
        // A rabbit's long ears carry more follow-through than the other pets' ears.
        float earScale = bunny ? 1.22f : 1f;
        left *= earScale;
        right *= earScale;

        int point = 0;
        for (int row = 0; row <= meshSize; row++) {
            float y = row / (float) meshSize;
            for (int col = 0; col <= meshSize; col++) {
                float x = col / (float) meshSize;
                float bendLeft = rig.left.weight(x, y) * left;
                float bendRight = rig.right.weight(x, y) * right;
                float bendTail = rig.tail.weight(x, y) * tail;
                float dx = -((y - rig.left.pivotY) * bendLeft + (y - rig.right.pivotY) * bendRight
                        + (y - rig.tail.pivotY) * bendTail);
                float dy = (x - rig.left.pivotX) * bendLeft + (x - rig.right.pivotX) * bendRight
                        + (x - rig.tail.pivotX) * bendTail + rig.lower.weight(x, y) * lower;
                if (meal != null) {
                    float jaw = meal.chin.weight(x, y);
                    float grip = meal.grip.weight(x, y) * (.66f * brace + .34f * bite);
                    float leaf = meal.leaf.weight(x, y) * (.54f * open - .45f * bite);
                    dx -= (x - meal.grip.pivotX) * meal.squeeze * grip + (y - meal.leaf.pivotY) * leaf;
                    dy += jaw * (.038f * open - .026f * bite) - meal.lift * grip
                            + (x - meal.leaf.pivotX) * leaf;
                }
                float edge = Math.min(Math.min(x, 1f - x), Math.min(y, GROUND - y));
                // Keep a stable edge and grounding row even in the deepest bend.
                float weight = .58f * ease(edge * 9f);
                out[point++] = x + dx * weight;
                out[point++] = y + dy * weight;
            }
        }
    }

    private static Limb limb(float x, float y, float width, float height, float pivotX, float pivotY) {
        return new Limb(x, y, width, height, pivotX, pivotY);
    }

    private static float wag(float time, float start, float peak, float end, float speed) {
        return pulse(time, start, peak, end) * (float) Math.sin((time - start) * speed);
    }

    private static float pulse(float time, float start, float peak, float end) {
        if (time <= start || time >= end) return 0f;
        if (time < peak) return ease((time - start) / (peak - start));
        return ease((end - time) / (end - peak));
    }

    private static float ease(float value) {
        float t = Math.max(0f, Math.min(1f, value));
        return t * t * (3f - 2f * t);
    }

    private static final class Limb {
        static final Limb NONE = new Limb(0f, 0f, 0f, 0f, 0f, 0f);
        final float x, y, invWidth, invHeight, pivotX, pivotY;

        Limb(float x, float y, float width, float height, float pivotX, float pivotY) {
            this.x = x;
            this.y = y;
            invWidth = width > 0f ? 1f / width : 0f;
            invHeight = height > 0f ? 1f / height : 0f;
            this.pivotX = pivotX;
            this.pivotY = pivotY;
        }

        float weight(float px, float py) {
            if (invWidth == 0f) return 0f;
            float dx = (px - x) * invWidth;
            float dy = (py - y) * invHeight;
            return ease(1.35f * (1f - dx * dx - dy * dy));
        }
    }

    private static final class Rig {
        final Limb left, right, tail, lower;

        Rig(Limb left, Limb right, Limb tail, Limb lower) {
            this.left = left == null ? Limb.NONE : left;
            this.right = right == null ? Limb.NONE : right;
            this.tail = tail == null ? Limb.NONE : tail;
            this.lower = lower == null ? Limb.NONE : lower;
        }
    }

    private static final class MealRig {
        final Limb chin, grip, leaf;
        final float lift, squeeze;

        MealRig(Limb chin, Limb grip, Limb leaf, float lift, float squeeze) {
            this.chin = chin;
            this.grip = grip;
            this.leaf = leaf;
            this.lift = lift;
            this.squeeze = squeeze;
        }
    }
}
