package com.lx04.study.views;

import static com.lx04.study.views.PetChoreography.ease;
import static com.lx04.study.views.PetChoreography.hold;

/** Feeding timing shared by the body, mouth, paws and food. Times are in seconds. */
final class PetMeal {
    private static final float[][] CONTACTS = {
            {1.08f, 1.42f, 1.76f, 2.53f, 2.88f, 3.58f},
            {1.13f, 1.57f, 1.89f, 2.68f, 3.13f, 3.74f},
            {.98f, 1.26f, 1.54f, 1.85f, 2.46f, 2.70f, 2.95f, 3.45f, 3.68f}
    };

    private PetMeal() {}

    static void sample(PetChoreography.Frame out, String kind, float age) {
        int pet = species(kind);
        float sniff = hold(age, .02f, .38f, .51f, .96f);
        float bite = bite(kind, age);
        float brace = brace(kind, age);
        float swallow = hold(age, 3.91f, 4.27f, 4.38f, 4.83f);
        float satisfied = hold(age, 4.66f, 4.99f, 5.12f, 5.4f);
        if (age < .42f) out.pose = PetChoreography.PROFILE;
        if (age >= 4.7f) out.pose = PetChoreography.PETTING;
        out.x = -.027f * sniff - .008f * brace + .009f * satisfied;
        out.y = .016f * sniff + .004f * brace + (pet == 1 ? .007f : .003f) * bite - .015f * swallow;
        out.angle = -6.7f * sniff - (pet == 1 ? 3.6f : pet == 2 ? 1.8f : 2.4f) * bite
                + (pet == 1 ? 5f : 3.3f) * swallow - 2.5f * satisfied;

        if (pet == 1) {
            float pickup = ease((age - .44f) / .52f);
            float open = open(kind, age);
            out.boneAlpha = ease((age - .20f) / .20f) * (1f - ease((age - 4.05f) / .40f));
            out.boneX = -.082f * (1f - pickup) - .007f * bite;
            out.boneY = .133f * (1f - pickup) + .014f * open - .010f * bite - .035f * swallow;
            out.boneAngle = -18f * (1f - pickup) + 7f * bite - 4f * open;
            // The first few bites trim the ends, then the last piece is swallowed.
            out.boneScale = 1f - .13f * ease((age - 1.89f) / .18f)
                    - .15f * ease((age - 3.13f) / .20f) - .28f * ease((age - 3.74f) / .32f);
        }
    }

    static float bite(String kind, float age) {
        int pet = species(kind);
        float[] times = CONTACTS[pet];
        float approach = pet == 2 ? .054f : pet == 1 ? .095f : .083f;
        float release = pet == 2 ? .112f : pet == 1 ? .158f : .142f;
        for (int i = 0; i < times.length; i++) {
            float delta = age - times[i];
            if (delta < -approach || delta > release) continue;
            float strength = i == 0 || i == times.length - 1 || i % 3 == 0 ? 1f : .73f;
            return strength * (delta < 0f ? ease(1f + delta / approach) : 1f - ease(delta / release));
        }
        return 0f;
    }

    static float open(String kind, float age) {
        int pet = species(kind);
        return bite(kind, age + (pet == 2 ? .072f : .126f)) * (1f - bite(kind, age));
    }

    static float brace(String kind, float age) {
        int pet = species(kind);
        float[] times = CONTACTS[pet];
        int pause = pet == 2 ? 4 : 3;
        return hold(age, .44f, .83f, times[pause - 1], times[pause - 1] + .34f)
                + hold(age, times[pause] - .31f, times[pause] - .12f, times[times.length - 1], 4.19f);
    }

    static float crumbAge(String kind, float age) {
        float[] times = CONTACTS[species(kind)];
        for (int i = times.length - 1; i >= 0; i--) {
            if ((i == 0 || i == times.length - 1 || i % 3 == 0) && age >= times[i]) return age - times[i];
        }
        return -1f;
    }

    private static int species(String kind) {
        return "dog".equals(kind) ? 1 : "bunny".equals(kind) ? 2 : 0;
    }

}
