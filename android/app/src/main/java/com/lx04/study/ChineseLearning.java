package com.lx04.study;

import android.content.Context;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;

/** Shared, explicitly graded foundation cards, not a complete textbook. */
public final class ChineseLearning {
    private ChineseLearning() { }
    public static String[] modules(int grade) {
        return grade <= 2 ? new String[]{"pinyin", "characters", "words", "reading"}
                : new String[]{"characters", "words", "reading"};
    }
    public static String title(String module, int grade) {
        if ("pinyin".equals(module)) return grade <= 1 ? "拼音认读" : "拼音巩固";
        if ("characters".equals(module)) return grade <= 2 ? "汉字认读" : "字词辨认";
        if ("words".equals(module)) return "词语积累";
        if ("reading".equals(module)) return grade <= 1 ? "短句阅读" : "短文阅读";
        return "语文基础";
    }
    public static String kind(String module) { return "cn_" + module; }
    public static long sourceId(String module) {
        if ("pinyin".equals(module)) return 1;
        if ("characters".equals(module)) return 2;
        if ("words".equals(module)) return 3;
        if ("reading".equals(module)) return 4;
        throw new IllegalArgumentException("Unknown Chinese module");
    }
    public static boolean validModule(String module) {
        return "pinyin".equals(module) || "characters".equals(module) || "words".equals(module) || "reading".equals(module);
    }
    public static JSONArray select(JSONObject data, int grade, String semester, String module) {
        JSONArray out = new JSONArray();
        if (!validModule(module) || data == null) return out;
        JSONArray items = data.optJSONArray("items");
        if (items == null) return out;
        for (int i = 0; i < items.length(); i++) {
            JSONObject item = items.optJSONObject(i); if (item == null) continue;
            String term = item.optString("semester", "all");
            if (item.optInt("school_grade", -1) == grade && module.equals(item.optString("module"))
                    && ("all".equals(semester) || "all".equals(term) || semester.equals(term))) out.put(item);
        }
        return out;
    }
    public static JSONObject readAsset(Context context) throws Exception {
        try (InputStream in = context.getAssets().open("curriculum/chinese.json"); ByteArrayOutputStream out = new ByteArrayOutputStream()) {
            byte[] bytes = new byte[8192]; int n;
            while ((n = in.read(bytes)) != -1) out.write(bytes, 0, n);
            return new JSONObject(new String(out.toByteArray(), StandardCharsets.UTF_8));
        }
    }
    public static JSONArray local(Context context, int grade, String semester, String module) {
        try { return select(readAsset(context), grade, semester, module); } catch (Exception ignored) { return new JSONArray(); }
    }
    public static JSONArray ruby(String text, String pinyin) {
        if (text == null) return null;
        String normalized = pinyin == null ? "" : pinyin.replaceAll("[\\p{P}\\p{S}]+", " ").trim();
        String[] syllables = normalized.isEmpty() ? new String[0] : normalized.split("\\s+");
        int han = 0; for (int i = 0; i < text.length(); i++) if (text.charAt(i) >= '\u4e00' && text.charAt(i) <= '\u9fff') han++;
        if (han != syllables.length) return null; // Missing annotations must not be shifted onto another character.
        JSONArray tokens = new JSONArray(); int next = 0;
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i); JSONObject token = new JSONObject();
            try { token.put("c", String.valueOf(c)); token.put("p", c >= '\u4e00' && c <= '\u9fff' ? syllables[next++] : ""); } catch (Exception ignored) { }
            tokens.put(token);
        }
        return tokens;
    }
    public static String initialAudio(JSONObject item) {
        if (item == null || !"initial".equals(item.optString("type"))) return "";
        String initial = item.optString("display");
        String call;
        switch (initial) {
            case "b": call = "bo1"; break;
            case "p": call = "po1"; break;
            case "m": call = "mo1"; break;
            case "f": call = "fo1"; break;
            case "d": call = "de1"; break;
            case "t": call = "te1"; break;
            case "n": call = "ne1"; break;
            case "l": call = "le1"; break;
            case "g": call = "ge1"; break;
            case "k": call = "ke1"; break;
            case "h": call = "he1"; break;
            case "j": call = "ji1"; break;
            case "q": call = "qi1"; break;
            case "x": call = "xi1"; break;
            case "zh": call = "zhi1"; break;
            case "ch": call = "chi1"; break;
            case "sh": call = "shi1"; break;
            case "r": call = "ri1"; break;
            case "z": call = "zi1"; break;
            case "c": call = "ci1"; break;
            case "s": call = "si1"; break;
            case "y": call = "yi1"; break;
            case "w": call = "wu1"; break;
            default: return "";
        }
        return "pinyin/initials/" + initial + ".mp3";
    }
    public static String speech(JSONObject item) {
        // Example playback remains separate from recorded initial call-reading audio.
        return item == null ? "" : item.optString("tts_text", "").trim();
    }
}
