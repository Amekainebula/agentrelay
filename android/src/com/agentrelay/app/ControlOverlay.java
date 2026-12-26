package com.agentrelay.app;

import android.content.Context;
import android.graphics.Color;
import android.graphics.PixelFormat;
import android.graphics.drawable.GradientDrawable;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.util.DisplayMetrics;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.WindowManager;
import android.widget.LinearLayout;
import android.widget.TextView;

/**
 * Compact, translucent, edge-docking floating indicator shown while this Android
 * device is remotely controlled. Automatically tucks into a tiny translucent
 * edge tab after a few seconds; tap to expand and reveal the Disconnect button.
 */
public final class ControlOverlay {
    private static final long AUTO_TUCK_MS = 3200L;
    private static final float ALPHA_EXPANDED = 0.90f;
    private static final float ALPHA_TUCKED = 0.42f;

    private static final Handler MAIN = new Handler(Looper.getMainLooper());
    private static WindowManager sWm;
    private static LinearLayout sRoot;
    private static View sDot;
    private static TextView sLabel;
    private static TextView sBtnDisconnect;
    private static WindowManager.LayoutParams sParams;

    private static boolean sShowing = false;
    private static boolean sExpanded = true;
    private static boolean sDesktopActive = false;
    private static boolean sDockRight = true;
    private static int sAnchorY = -1;
    private static volatile Runnable sOnDisconnect = null;
    private static long sUpdateSeq = 0;

    private static final Runnable AUTO_TUCK_TASK = () -> {
        if (sShowing && sExpanded) {
            sExpanded = false;
            applyStyleAndSnap(null);
        }
    };

    private ControlOverlay() {}

    public static boolean canDraw(Context ctx) {
        if (Build.VERSION.SDK_INT < 23) return true;
        try {
            return Settings.canDrawOverlays(ctx);
        } catch (Throwable ignored) {
            return false;
        }
    }

    public static void update(final Context ctx, final boolean visible, final boolean desktopActive, final Runnable onDisconnect) {
        final Context appCtx = ctx.getApplicationContext();
        final long seq;
        synchronized (ControlOverlay.class) {
            seq = ++sUpdateSeq;
        }
        MAIN.post(() -> {
            synchronized (ControlOverlay.class) {
                if (seq != sUpdateSeq) return;
            }
            sOnDisconnect = onDisconnect;
            if (!visible || !canDraw(appCtx)) {
                hideOnMain();
                return;
            }
            boolean modeChanged = (desktopActive != sDesktopActive);
            sDesktopActive = desktopActive;
            showOrUpdateOnMain(appCtx, modeChanged);
        });
    }

    public static void hide() {
        final long seq;
        synchronized (ControlOverlay.class) {
            seq = ++sUpdateSeq;
        }
        MAIN.post(() -> {
            synchronized (ControlOverlay.class) {
                if (seq != sUpdateSeq) return;
            }
            hideOnMain();
        });
    }

    private static int dp(Context ctx, float v) {
        return Math.round(TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, ctx.getResources().getDisplayMetrics()));
    }

    private static void scheduleAutoTuck() {
        MAIN.removeCallbacks(AUTO_TUCK_TASK);
        MAIN.postDelayed(AUTO_TUCK_TASK, AUTO_TUCK_MS);
    }

    private static void showOrUpdateOnMain(Context ctx, boolean modeChanged) {
        try {
            if (sWm == null) {
                sWm = (WindowManager) ctx.getSystemService(Context.WINDOW_SERVICE);
            }
            if (sWm == null) return;

            if (!sShowing || sRoot == null) {
                sExpanded = true;
                buildView(ctx);
                DisplayMetrics dm = ctx.getResources().getDisplayMetrics();
                int type = Build.VERSION.SDK_INT >= 26
                        ? WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY
                        : WindowManager.LayoutParams.TYPE_PHONE;
                sParams = new WindowManager.LayoutParams(
                        WindowManager.LayoutParams.WRAP_CONTENT,
                        WindowManager.LayoutParams.WRAP_CONTENT,
                        type,
                        WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE
                                | WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL
                                | WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
                        PixelFormat.TRANSLUCENT
                );
                sParams.gravity = Gravity.TOP | Gravity.START;
                if (sAnchorY < 0) {
                    sAnchorY = Math.max(dp(ctx, 96), Math.round(dm.heightPixels * 0.22f));
                }
                sParams.x = sDockRight ? Math.max(0, dm.widthPixels - dp(ctx, 160)) : 0;
                sParams.y = sAnchorY;
                sWm.addView(sRoot, sParams);
                sShowing = true;
                applyStyleAndSnap(ctx);
                scheduleAutoTuck();
                return;
            }

            if (modeChanged) {
                applyStyleAndSnap(ctx);
            }
        } catch (Throwable ignored) {
            hideOnMain();
        }
    }

    private static void applyStyleAndSnap(Context ctxOrNull) {
        if (!sShowing || sRoot == null || sParams == null || sWm == null) return;
        Context ctx = ctxOrNull != null ? ctxOrNull : sRoot.getContext();
        int accentStroke = sDesktopActive ? Color.parseColor("#60A5FA") : Color.parseColor("#34D399");
        int dotColor = sDesktopActive ? Color.parseColor("#38BDF8") : Color.parseColor("#22C55E");

        if (sDot != null && sDot.getBackground() instanceof GradientDrawable) {
            ((GradientDrawable) sDot.getBackground()).setColor(dotColor);
        }
        if (sLabel != null) {
            sLabel.setText(sDesktopActive ? "屏幕受控" : "远控中");
            sLabel.setVisibility(sExpanded ? View.VISIBLE : View.GONE);
        }
        if (sBtnDisconnect != null) {
            sBtnDisconnect.setVisibility(sExpanded ? View.VISIBLE : View.GONE);
        }

        GradientDrawable bg = new GradientDrawable();
        if (sExpanded) {
            bg.setColor(Color.parseColor("#E00F172A"));
            bg.setCornerRadius(dp(ctx, 16));
            bg.setStroke(dp(ctx, 1.2f), accentStroke);
            sRoot.setPadding(dp(ctx, 10), dp(ctx, 5), dp(ctx, 6), dp(ctx, 5));
            sRoot.setAlpha(ALPHA_EXPANDED);
            if (sDot != null) {
                LinearLayout.LayoutParams lp = (LinearLayout.LayoutParams) sDot.getLayoutParams();
                lp.width = dp(ctx, 7);
                lp.height = dp(ctx, 7);
                lp.setMarginEnd(dp(ctx, 6));
                sDot.setLayoutParams(lp);
            }
        } else {
            bg.setColor(Color.parseColor("#C80F172A"));
            bg.setStroke(dp(ctx, 1f), accentStroke);
            float r = dp(ctx, 12);
            if (sDockRight) {
                bg.setCornerRadii(new float[]{r, r, 0, 0, 0, 0, r, r});
                sRoot.setPadding(dp(ctx, 7), dp(ctx, 11), dp(ctx, 5), dp(ctx, 11));
            } else {
                bg.setCornerRadii(new float[]{0, 0, r, r, r, r, 0, 0});
                sRoot.setPadding(dp(ctx, 5), dp(ctx, 11), dp(ctx, 7), dp(ctx, 11));
            }
            sRoot.setAlpha(ALPHA_TUCKED);
            if (sDot != null) {
                LinearLayout.LayoutParams lp = (LinearLayout.LayoutParams) sDot.getLayoutParams();
                lp.width = dp(ctx, 8);
                lp.height = dp(ctx, 8);
                lp.setMarginEnd(0);
                sDot.setLayoutParams(lp);
            }
        }
        sRoot.setBackground(bg);

        // Measure updated view size and snap cleanly to the docked edge.
        sRoot.measure(
                View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED),
                View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED)
        );
        int w = sRoot.getMeasuredWidth();
        int h = sRoot.getMeasuredHeight();
        DisplayMetrics dm = ctx.getResources().getDisplayMetrics();
        int pad = sExpanded ? dp(ctx, 8) : 0;
        sParams.x = sDockRight ? Math.max(0, dm.widthPixels - w - pad) : pad;
        int minY = dp(ctx, 48);
        int maxY = Math.max(minY, dm.heightPixels - h - dp(ctx, 48));
        if (sAnchorY < minY || sAnchorY > maxY) {
            sAnchorY = Math.max(minY, Math.min(maxY, sParams.y));
        }
        sParams.y = sAnchorY;
        try {
            sWm.updateViewLayout(sRoot, sParams);
        } catch (Throwable ignored) {}
    }

    private static void buildView(final Context ctx) {
        LinearLayout box = new LinearLayout(ctx) {
            @Override
            protected void onConfigurationChanged(android.content.res.Configuration newConfig) {
                super.onConfigurationChanged(newConfig);
                MAIN.post(() -> applyStyleAndSnap(ctx));
            }
        };
        box.setOrientation(LinearLayout.HORIZONTAL);
        box.setGravity(Gravity.CENTER_VERTICAL);
        if (Build.VERSION.SDK_INT >= 21) {
            box.setElevation(dp(ctx, 6));
        }

        View dot = new View(ctx);
        GradientDrawable dotBg = new GradientDrawable();
        dotBg.setShape(GradientDrawable.OVAL);
        dotBg.setColor(Color.parseColor("#38BDF8"));
        dot.setBackground(dotBg);
        LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(ctx, 7), dp(ctx, 7));
        dotLp.setMarginEnd(dp(ctx, 6));
        box.addView(dot, dotLp);

        TextView label = new TextView(ctx);
        label.setTextColor(Color.parseColor("#F8FAFC"));
        label.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        label.setSingleLine(true);
        label.setText("屏幕受控");
        LinearLayout.LayoutParams lblLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lblLp.setMarginEnd(dp(ctx, 7));
        box.addView(label, lblLp);

        TextView btn = new TextView(ctx);
        btn.setText("断开");
        btn.setSingleLine(true);
        btn.setTextColor(Color.parseColor("#FECACA"));
        btn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        btn.setPadding(dp(ctx, 7), dp(ctx, 2), dp(ctx, 7), dp(ctx, 2));
        GradientDrawable btnBg = new GradientDrawable();
        btnBg.setColor(Color.parseColor("#44EF4444"));
        btnBg.setCornerRadius(dp(ctx, 10));
        btnBg.setStroke(dp(ctx, 0.8f), Color.parseColor("#88F87171"));
        btn.setBackground(btnBg);
        btn.setOnClickListener(v -> {
            MAIN.removeCallbacks(AUTO_TUCK_TASK);
            Runnable cb = sOnDisconnect;
            if (cb != null) cb.run();
        });
        box.addView(btn);

        box.setOnTouchListener(new View.OnTouchListener() {
            int initX, initY;
            float downX, downY;
            boolean moved;

            @Override
            public boolean onTouch(View v, MotionEvent ev) {
                if (sParams == null || sWm == null) return false;
                switch (ev.getActionMasked()) {
                    case MotionEvent.ACTION_DOWN:
                        MAIN.removeCallbacks(AUTO_TUCK_TASK);
                        initX = sParams.x;
                        initY = sParams.y;
                        downX = ev.getRawX();
                        downY = ev.getRawY();
                        moved = false;
                        return true;
                    case MotionEvent.ACTION_MOVE:
                        int dx = Math.round(ev.getRawX() - downX);
                        int dy = Math.round(ev.getRawY() - downY);
                        if (Math.abs(dx) > 8 || Math.abs(dy) > 8) moved = true;
                        if (moved) {
                            DisplayMetrics dm = ctx.getResources().getDisplayMetrics();
                            int maxX = Math.max(0, dm.widthPixels - v.getWidth());
                            int minY = dp(ctx, 40);
                            int maxY = Math.max(minY, dm.heightPixels - v.getHeight() - dp(ctx, 40));
                            sParams.x = Math.max(0, Math.min(maxX, initX + dx));
                            sParams.y = Math.max(minY, Math.min(maxY, initY + dy));
                            sAnchorY = sParams.y;
                            sRoot.setAlpha(ALPHA_EXPANDED);
                            try { sWm.updateViewLayout(sRoot, sParams); } catch (Throwable ignored) {}
                        }
                        return true;
                    case MotionEvent.ACTION_UP:
                    case MotionEvent.ACTION_CANCEL:
                        DisplayMetrics dm = ctx.getResources().getDisplayMetrics();
                        if (moved) {
                            int centerX = sParams.x + v.getWidth() / 2;
                            sDockRight = centerX >= dm.widthPixels / 2;
                            applyStyleAndSnap(ctx);
                            if (sExpanded) scheduleAutoTuck();
                        } else {
                            sExpanded = !sExpanded;
                            applyStyleAndSnap(ctx);
                            if (sExpanded) scheduleAutoTuck();
                        }
                        return true;
                    default:
                        return false;
                }
            }
        });

        sRoot = box;
        sDot = dot;
        sLabel = label;
        sBtnDisconnect = btn;
    }

    private static void hideOnMain() {
        MAIN.removeCallbacks(AUTO_TUCK_TASK);
        if (sShowing && sWm != null && sRoot != null) {
            try { sWm.removeViewImmediate(sRoot); } catch (Throwable ignored) {}
        }
        sShowing = false;
        sRoot = null;
        sDot = null;
        sLabel = null;
        sBtnDisconnect = null;
    }
}
