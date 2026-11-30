package com.lx04.study;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.ArrayList;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Random;
import java.util.Set;

/** Offline fallback multi-grade math quiz generator so kids can practice even without server connectivity. */
public final class LocalMath {
    private static final Random RNG = new Random();

    private LocalMath() {
    }

    public static JSONArray generate(String grade, int count) {
        return generate(grade, count, MathPractice.STANDARD);
    }

    public static JSONArray generate(String grade, int count, String difficulty) {
        String level = MathPractice.normalizeDifficulty(difficulty);
        JSONArray arr = new JSONArray();
        Set<String> seen = new HashSet<>();
        if (count <= 0 || count > 30) count = 10;
        while (arr.length() < count) {
            JSONObject q = one(grade, level);
            if (seen.add(q.optString("expression"))) arr.put(q);
        }
        return arr;
    }

    private static JSONObject one(String grade, String difficulty) {
        boolean easy = MathPractice.EASY.equals(difficulty);
        boolean hard = MathPractice.HARD.equals(difficulty);
        if ("preschool".equals(grade)) {
            if (hard && RNG.nextInt(2) == 0) {
                int a = rand(2, 12), b = rand(1, 8), c = rand(1, a + b);
                return build(a + " + " + b + " - " + c + " = ?", a + b - c, "先算前面的加法，再减去最后一个数");
            }
            int limit = easy ? 5 : hard ? 20 : 10;
            int a = rand(0, limit);
            if (RNG.nextBoolean()) {
                int b = rand(0, limit - a);
                return build(a + " + " + b + " = ?", a + b, "用手指或小木棒数一数");
            }
            int b = rand(0, a);
            return build(a + " - " + b + " = ?", a - b, "从大数往回倒数");
        }

        if ("primary_high".equals(grade)) {
            if (easy) {
                if (RNG.nextBoolean()) {
                    int a = rand(10, 80), b = rand(2, 20);
                    return build(a + " + " + b + " = ?", a + b, "先加个位，再加十位");
                }
                int a = rand(2, 9), b = rand(2, 9);
                return build(a + " × " + b + " = ?", a * b, "想一想乘法口诀");
            }
            if (hard) {
                int kind = RNG.nextInt(3);
                if (kind == 0) {
                    int a = rand(105, 399), b = rand(12, 29);
                    return build(a + " × " + b + " = ?", a * b, "把乘数拆成整十数和个位数，分别相乘再相加");
                } else if (kind == 1) {
                    int b = rand(11, 25), answer = rand(12, 40);
                    return build(b * answer + " ÷ " + b + " = ?", answer, "用商乘除数，检查是否等于被除数");
                }
                int a = rand(30, 90), b = rand(20, 80), c = rand(11, 19);
                return build("(" + a + " + " + b + ") × " + c + " = ?", (a + b) * c, "先算括号，再把乘数拆开计算");
            }
            int kind = RNG.nextInt(3);
            if (kind == 0) {
                int a = rand(12, 81), b = rand(2, 9);
                return build(a + " × " + b + " = ?", a * b, "把两位数拆成整十数和个位数分别相乘");
            } else if (kind == 1) {
                int b = rand(2, 9), answer = rand(4, 28);
                return build(b * answer + " ÷ " + b + " = ?", answer, "想一想乘法口诀");
            }
            int a = rand(10, 39), b = rand(10, 34), c = rand(2, 9);
            return build("(" + a + " + " + b + ") × " + c + " = ?", (a + b) * c, "先算括号里的加法再乘");
        }
        if ("junior".equals(grade)) {
            int a = easy ? rand(1, 3) : hard ? rand(4, 12) : rand(2, 6);
            int x = easy ? rand(1, 8) : hard ? rand(-15, 15) : rand(-7, 7);
            if (x == 0) x = 3;
            int b = easy ? rand(0, 9) : hard ? rand(-20, 20) : rand(-6, 6);
            return equation(a, b, x);
        }
        if (easy) {
            int kind = RNG.nextInt(3);
            if (kind == 0) {
                int a = rand(1, 15), b = rand(1, 20 - a);
                return build(a + " + " + b + " = ?", a + b, "先凑成十，再接着数");
            } else if (kind == 1) {
                int a = rand(5, 20), b = rand(1, a);
                return build(a + " - " + b + " = ?", a - b, "从大数往回数");
            }
            int a = rand(1, 5), b = rand(1, 5);
            return build(a + " × " + b + " = ?", a * b, "把相同加数连加几次");
        }
        if (hard) {
            int kind = RNG.nextInt(4);
            if (kind == 0) {
                int a = rand(35, 150), b = rand(20, 180), c = rand(10, a + b);
                return build(a + " + " + b + " - " + c + " = ?", a + b - c, "按从左到右的顺序计算");
            } else if (kind == 1) {
                int a = rand(3, 12), b = rand(3, 12);
                return build(a + " × " + b + " = ?", a * b, "把其中一个数拆成十和几再计算");
            } else if (kind == 2) {
                int b = rand(2, 12), answer = rand(2, 12);
                return build(b * answer + " ÷ " + b + " = ?", answer, "想哪个数乘除数等于被除数");
            }
            int a = rand(80, 299), b = rand(35, 199);
            return build(a + " + " + b + " = ?", a + b, "把每一位分别对齐，满十向前一位进一");
        }
        int kind = RNG.nextInt(3);
        if (kind == 0) {
            int a = rand(15, 69), b = rand(8, Math.min(42, 100 - a));
            return build(a + " + " + b + " = ?", a + b, "个位相加满十向十位进一");
        } else if (kind == 1) {
            int a = rand(25, 89), b = rand(5, a - 5);
            return build(a + " - " + b + " = ?", a - b, "个位不够减向十位借一当十");
        }
        int a = rand(2, 9), b = rand(2, 9);
        return build(a + " × " + b + " = ?", a * b, "想一想九九乘法口诀表");
    }

    private static JSONObject equation(int a, int b, int x) {
        String sign = b < 0 ? " - " : " + ";
        String expression = "解方程: " + a + "x" + sign + Math.abs(b) + " = " + (a * x + b);
        return build(expression, x, "先移项变号，再两边除以 x 的系数", true);
    }

    private static int rand(int min, int max) {
        return min + RNG.nextInt(max - min + 1);
    }

    private static JSONObject build(String expr, int ans, String hint) {
        return build(expr, ans, hint, false);
    }

    private static JSONObject build(String expr, int ans, String hint, boolean allowNegative) {
        int[] deltas = (!allowNegative && ans >= 0 && ans <= 15)
                ? new int[]{-3, -2, -1, 1, 2, 3, 4}
                : new int[]{-10, -2, -1, 1, 2, 10};
        Set<Integer> used = new HashSet<>();
        used.add(ans);
        List<Integer> opts = new ArrayList<>();
        opts.add(ans);
        while (opts.size() < 3) {
            int cand = ans + deltas[RNG.nextInt(deltas.length)];
            if (!allowNegative && ans >= 0 && cand < 0) continue;
            if (used.add(cand)) opts.add(cand);
        }
        Collections.shuffle(opts, RNG);
        JSONObject obj = new JSONObject();
        try {
            obj.put("expression", expr);
            obj.put("answer", String.valueOf(ans));
            obj.put("hint", hint);
            JSONArray oa = new JSONArray();
            for (int v : opts) oa.put(String.valueOf(v));
            obj.put("options", oa);
        } catch (Exception ignored) {
        }
        return obj;
    }
}
