package com.lx04.study;

import org.json.JSONArray;
import org.json.JSONObject;

public final class MathPractice {
    public static final String EASY = "easy";
    public static final String STANDARD = "standard";
    public static final String HARD = "hard";

    private MathPractice() {
    }

    public static String normalizeDifficulty(String value) {
        if (EASY.equals(value) || HARD.equals(value)) return value;
        return STANDARD;
    }

    public static String difficultyLabel(String value) {
        if (EASY.equals(value)) return "轻松";
        if (HARD.equals(value)) return "挑战";
        return "标准";
    }

    public static String lessonTitle(String difficulty, boolean ai) {
        return (ai ? "AI 口算 · " : "数学口算 · ") + difficultyLabel(difficulty);
    }

    public static long sourceId(int count, String difficulty, boolean ai) {
        int offset = EASY.equals(normalizeDifficulty(difficulty)) ? 1000 : HARD.equals(normalizeDifficulty(difficulty)) ? 2000 : 0;
        return (ai ? 10000 : 0) + offset + count;
    }

    public static int countFromSourceId(long sourceId) {
        return (int) (sourceId % 1000);
    }

    public static String difficultyFromSourceId(long sourceId) {
        int value = (int) (sourceId % 10000);
        if (value >= 2000) return HARD;
        if (value >= 1000) return EASY;
        return STANDARD;
    }

    public static boolean isAiSource(long sourceId) {
        return sourceId >= 10000;
    }

    public static JSONObject newSession(JSONArray questions, String difficulty, boolean ai) {
        JSONObject data = new JSONObject();
        try {
            data.put("version", 1);
            data.put("questions", questions);
            data.put("difficulty", normalizeDifficulty(difficulty));
            data.put("ai", ai);
            data.put("first_try_correct", 0);
            data.put("accuracy_known", true);
            data.put("attempted", new JSONArray());
        } catch (Exception ignored) {
        }
        return data;
    }

    public static JSONObject readSession(String raw, String difficulty, boolean ai) {
        if (raw != null) {
            try {
                JSONObject data = new JSONObject(raw);
                if (data.optJSONArray("questions") != null) return data;
            } catch (Exception ignored) {
            }
            try {
                JSONObject legacy = newSession(new JSONArray(raw), difficulty, ai);
                legacy.put("accuracy_known", false);
                return legacy;
            } catch (Exception ignored) {
            }
        }
        return null;
    }

    public static JSONArray questions(JSONObject data) {
        return data == null ? null : data.optJSONArray("questions");
    }

    public static void recordAttempt(JSONObject data, int questionIndex, boolean correct) {
        JSONArray questions = questions(data);
        if (questions == null || questionIndex < 0 || questionIndex >= questions.length()) return;
        try {
            JSONArray attempted = data.optJSONArray("attempted");
            if (attempted == null) {
                attempted = new JSONArray();
                data.put("attempted", attempted);
            }
            while (attempted.length() <= questionIndex) attempted.put(false);
            if (attempted.optBoolean(questionIndex)) return;
            attempted.put(questionIndex, true);
            if (correct) data.put("first_try_correct", firstTryCorrect(data) + 1);
        } catch (Exception ignored) {
        }
    }

    public static int firstTryCorrect(JSONObject data) {
        return data == null ? 0 : Math.max(0, Math.min(totalQuestions(data), data.optInt("first_try_correct", 0)));
    }

    public static int totalQuestions(JSONObject data) {
        JSONArray questions = questions(data);
        return questions == null ? 0 : questions.length();
    }

    public static int accuracyPercent(JSONObject data) {
        int total = totalQuestions(data);
        return total == 0 ? 0 : Math.round(firstTryCorrect(data) * 100f / total);
    }

    public static String resultSummary(JSONObject data) {
        if (data != null && !data.optBoolean("accuracy_known", true)) return "本轮已完成 · 包含升级前进度，下一轮开始统计正确率";
        return "正确率 " + accuracyPercent(data) + "% · 首次答对 " + firstTryCorrect(data) + " / " + totalQuestions(data) + " 题";
    }

    public static boolean hasAttempted(JSONObject data) {
        JSONArray attempted = data == null ? null : data.optJSONArray("attempted");
        if (attempted != null) for (int i = 0; i < attempted.length(); i++) if (attempted.optBoolean(i)) return true;
        return false;
    }

    public static boolean isUsableQuiz(JSONArray questions) {
        if (questions == null || questions.length() == 0) return false;
        for (int i = 0; i < questions.length(); i++) {
            JSONObject question = questions.optJSONObject(i);
            if (question == null || question.optString("expression").trim().isEmpty()) return false;
            String answer = question.optString("answer");
            JSONArray options = question.optJSONArray("options");
            if (answer.isEmpty() || options == null || options.length() != 3) return false;
            int matches = 0;
            java.util.HashSet<String> unique = new java.util.HashSet<>();
            for (int j = 0; j < options.length(); j++) {
                String option = options.optString(j);
                unique.add(option);
                if (answer.equals(option)) matches++;
            }
            if (matches != 1 || unique.size() != 3) return false;
        }
        return true;
    }
}
