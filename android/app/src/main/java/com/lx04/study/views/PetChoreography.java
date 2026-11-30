package com.lx04.study.views;

/** Animates the whole illustrated pose around its ground contact point. */
final class PetChoreography {
    static final int IDLE = 0, PETTING = 1, EATING = 2, PLAYING = 3, SLEEPING = 4, PROFILE = 5;

    static final class Frame {
        int pose;
        boolean mirror;
        float x, y, angle, scale;
        float ballX, ballLift, ballOpacity;
        float boneX, boneY, boneAngle, boneScale, boneAlpha;

        void copyFrom(Frame frame) {
            pose = frame.pose;
            mirror = frame.mirror;
            x = frame.x;
            y = frame.y;
            angle = frame.angle;
            scale = frame.scale;
        }
    }

    private PetChoreography() {}

    static void sample(Frame out, int pose, String kind, float age, float elapsed,
                       float touchX, boolean touching) {
        boolean bunny = "bunny".equals(kind);
        boolean dog = "dog".equals(kind);
        out.pose = pose;
        out.mirror = false;
        out.x = out.y = out.angle = 0f;
        out.scale = 1f;
        out.ballX = out.ballLift = out.ballOpacity = 0f;
        out.boneAlpha = 0f;

        switch (pose) {
            case IDLE: {
                float glance = (elapsed + (bunny ? 2.1f : dog ? 1.3f : 0f)) % 14f;
                if (!touching && glance >= 7f && glance < 8.25f) {
                    out.pose = PROFILE;
                    float shift = hold(glance, 7f, 7.35f, 7.9f, 8.25f);
                    out.x = -.035f * shift;
                    out.angle = -3.5f * shift;
                } else if (touching) {
                    float follow = Math.max(-1f, Math.min(1f, (touchX - .5f) * 2f));
                    out.angle = 5.5f * follow;
                    out.x = .018f * follow;
                }
                break;
            }
            case PETTING: {
                float nuzzle = hold(age, .08f, .72f, 1.30f, 2.16f)
                        + .56f * hold(age, 2.25f, 2.82f, 3.0f, 3.72f);
                out.x = -.042f * nuzzle;
                out.angle = (bunny ? -8f : dog ? -11f : -10f) * nuzzle;
                out.y = .010f * nuzzle;
                break;
            }
            case EATING:
                PetMeal.sample(out, kind, age);
                break;
            case PLAYING: {
                if (age < .52f || age >= 3.82f) {
                    out.pose = PROFILE;
                    out.mirror = true;
                }
                float crouch = hold(age, .12f, .48f, .53f, .65f);
                float firstAir = arc(age, .59f, 1.14f);
                float secondAir = arc(age, 2.20f, 2.67f);
                float landing = hold(age, 1.10f, 1.19f, 1.23f, 1.48f)
                        + .7f * hold(age, 2.64f, 2.74f, 2.79f, 3.03f);
                float approach = ease((age - .51f) / .55f) - ease((age - 3.32f) / 1.42f);
                float jump = bunny ? .155f : dog ? .092f : .119f;
                out.x = .066f * approach - .028f * crouch + .021f * secondAir;
                out.y = .015f * crouch + .012f * landing - jump * (firstAir + .69f * secondAir);
                out.angle = 6f * crouch - 6f * firstAir - 4f * secondAir + 6f * landing;
                out.scale = 1f - .035f * crouch - .105f * Math.max(firstAir, secondAir) - .035f * landing;
                float roll = .66f * ease((age - 1.05f) / .74f) + .34f * ease((age - 2.59f) / .82f);
                out.ballX = (bunny ? .139f : dog ? .116f : .098f) * roll + .055f * (1f - ease(age / .48f));
                out.ballLift = .055f * arc(age, 1.05f, 1.53f) + .031f * arc(age, 2.59f, 2.98f);
                out.ballOpacity = ease(age / .24f) * (1f - ease((age - 5.33f) / .60f));
                break;
            }
            case SLEEPING: {
                if (age < .39f) out.pose = PROFILE;
                float settle = hold(age, .12f, .62f, .78f, 1.34f);
                out.y = .016f * settle;
                out.angle = -4f * settle;
                break;
            }
        }
    }

    static float hold(float time, float start, float full, float rest, float end) {
        return ease((time - start) / (full - start)) * (1f - ease((time - rest) / (end - rest)));
    }

    private static float arc(float time, float start, float end) {
        float t = Math.max(0f, Math.min(1f, (time - start) / (end - start)));
        return 4f * t * (1f - t);
    }

    static float ease(float value) {
        float t = Math.max(0f, Math.min(1f, value));
        return t * t * (3f - 2f * t);
    }
}
