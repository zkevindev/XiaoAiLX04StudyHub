package com.lx04.study;

import android.content.Context;
import android.graphics.drawable.GradientDrawable;

/**
 * Paper-and-Hardware minimalist design system for LX04 (800x480).
 * Warm paper tones, 1px hairline rules, single accent color, zero AI candy gradients.
 */
public final class Theme {
    public static int paper() {
        return 0xFFF4EFE6;
    }

    public static int paperCard() {
        return 0xFFFFFBF4;
    }

    public static int ink() {
        return 0xFF332822;
    }

    public static int ink2() {
        return 0xFF68574E;
    }

    public static int rule() {
        return 0xFFDED0C0;
    }

    public static int accent() {
        return 0xFFA14229;
    }

    public static int guide() {
        return 0xFFE3B5A8;
    }

    public static int ok() {
        return 0xFF285B4C;
    }

    public static int raised() {
        return 0xFFEEE5D7;
    }

    public static int accentSoft() {
        return 0xFFF0DDD4;
    }

    public static int onAccent() {
        return 0xFFFFFDFC;
    }

    public static int progressTrack() {
        return 0xFFDED0C0;
    }

    public static int ripple() {
        return 0x14000000;
    }

    public static int dp(Context ctx, float dp) {
        return Math.round(dp * ctx.getResources().getDisplayMetrics().density);
    }

    public static GradientDrawable box(Context ctx, int fillColor, int strokeColor, float strokeDp, float radiusDp) {
        GradientDrawable d = new GradientDrawable();
        d.setColor(fillColor);
        if (strokeDp > 0) {
            d.setStroke(Math.max(1, dp(ctx, strokeDp)), strokeColor);
        }
        if (radiusDp > 0) {
            d.setCornerRadius(dp(ctx, radiusDp));
        }
        return d;
    }
}
