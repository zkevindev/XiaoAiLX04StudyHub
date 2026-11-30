package com.lx04.study;

/** Actual year and term, independent from legacy visual/age bands. */
public final class GradeProfile {
    private static final String[] LABELS = {"学前启蒙", "一年级", "二年级", "三年级", "四年级", "五年级", "六年级", "初一", "初二", "初三"};
    private GradeProfile() {}
    public static int normalizeGrade(int year) { return year >= 0 && year <= 9 ? year : 1; }
    public static String normalizeSemester(String semester) { return "second".equals(semester) || "all".equals(semester) ? semester : "first"; }
    public static String legacyLevel(int year) {
        year = normalizeGrade(year);
        return year == 0 ? "preschool" : year <= 3 ? "primary_low" : year <= 6 ? "primary_high" : "junior";
    }
    public static String shortLabel(int year) {
        return LABELS[normalizeGrade(year)];
    }
    public static String label(int year, String semester) {
        year = normalizeGrade(year);
        if (year == 0) return LABELS[year];
        String term = normalizeSemester(semester);
        return LABELS[year] + " · " + ("second".equals(term) ? "下学期" : "all".equals(term) ? "全年复习" : "上学期");
    }
    public static String key(int year, String semester) { return "grade_" + normalizeGrade(year) + "_" + normalizeSemester(semester); }
    public static int fromLegacy(String phase, String label) {
        String value = label == null ? "" : label.trim();
        if (value.contains("学前") || value.contains("学龄前") || value.contains("幼儿")) return 0;
        String[] junior = {"初一", "初二", "初三"};
        String[] numerals = {"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"};
        for (int n = 7; n <= 9; n++) if (value.contains(junior[n-7]) || value.contains(numerals[n]+"年级") || value.contains(n+"年级")) return n;
        for (int n = 1; n <= 6; n++) if (value.contains(numerals[n]+"年级") || value.contains(n+"年级")) return n;
        if (value.matches("[0-9]")) return Integer.parseInt(value);
        if ("preschool".equals(phase)) return 0;
        if ("primary_high".equals(phase)) return 4;
        if ("junior".equals(phase)) return 7;
        return 1;
    }
}
