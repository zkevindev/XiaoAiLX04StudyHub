package com.lx04.study.views;

import android.content.Context;
import android.content.res.ColorStateList;
import android.graphics.Typeface;
import android.graphics.drawable.RippleDrawable;
import android.text.TextUtils;
import android.view.Gravity;
import android.widget.LinearLayout;
import android.widget.TextView;

import com.lx04.study.Theme;

/** A landscape menu card for a lesson or book. */
public final class PageTileView extends LinearLayout {
    private final TextView detail;

    public PageTileView(Context context, String title, String subtitle, Runnable open) {
        super(context);
        setOrientation(VERTICAL);
        setPadding(dp(12), dp(9), dp(12), dp(5));
        setBackground(new RippleDrawable(ColorStateList.valueOf(Theme.ripple()),
                Theme.box(context, Theme.paperCard(), Theme.rule(), .75f, 11),
                Theme.box(context, -1, 0, 0, 11)));
        TextView heading = text(title, 17, Theme.ink());
        heading.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
        addView(heading, new LayoutParams(-1, -2));
        detail = text(subtitle, 11, Theme.ink2());
        detail.setSingleLine(false);
        detail.setMaxLines(2);
        LayoutParams detailLp = new LayoutParams(-1, 0, 1);
        detailLp.topMargin = dp(3);
        addView(detail, detailLp);
        TextView arrow = text("›", 17, Theme.ink2());
        arrow.setGravity(Gravity.END);
        arrow.setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
        addView(arrow, new LayoutParams(-1, -2));
        setOnClickListener(v -> open.run());
    }

    public void setDetail(String subtitle) {
        detail.setText(subtitle);
    }

    public static LayoutParams slot(Context context, boolean first) {
        LayoutParams lp = new LayoutParams(0, Theme.dp(context, 80), 1f);
        if (!first) lp.leftMargin = Theme.dp(context, 12);
        return lp;
    }

    private int dp(float value) {
        return Theme.dp(getContext(), value);
    }

    private TextView text(String text, float size, int color) {
        TextView view = new TextView(getContext());
        view.setText(text);
        view.setTextSize(size);
        view.setTextColor(color);
        view.setSingleLine(true);
        view.setEllipsize(TextUtils.TruncateAt.END);
        return view;
    }
}
