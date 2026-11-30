package com.lx04.study;

import android.content.Context;
import android.content.SharedPreferences;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;

public class ApiClient {
    public static final class HttpError extends Exception {
        public final int status;
        public HttpError(int status, String message) { super(message); this.status = status; }
    }
    private static final String PREF = "lx04_study_cfg";
    private final SharedPreferences sp;
    private final String frozenBaseUrl;
    private final String frozenToken, frozenGrade, frozenSemester;
    private final Integer frozenSchoolGrade;
    private final Long frozenProfileId;
    private volatile String metaDeviceId = "", metaModel = "", metaAndroid = "", metaAppVer = "", metaLocalIp = "", metaScreen = "";
    private volatile int metaAppCode = 0;
    private volatile String runtimePage = "", runtimePet = "";
    private volatile int runtimeVolumePct = -1;
    private volatile boolean runtimeNightMode = false;

    public ApiClient(Context ctx) {
        this.sp = ctx.getSharedPreferences(PREF, Context.MODE_PRIVATE);
        this.frozenBaseUrl = null;
        this.frozenToken = null; this.frozenGrade = null; this.frozenSemester = null; this.frozenSchoolGrade = null; this.frozenProfileId = null;
    }

    private ApiClient(SharedPreferences sp, String baseUrl, String token, String grade, int schoolGrade, String semester, long profileId) {
        this.sp = sp;
        this.frozenBaseUrl = baseUrl;
        this.frozenToken = token; this.frozenGrade = grade; this.frozenSchoolGrade = schoolGrade; this.frozenSemester = semester; this.frozenProfileId = profileId;
    }

    public ApiClient snapshot() {
        ApiClient copy = new ApiClient(sp, getBaseUrl(), getDeviceToken(), getLocalGrade(), getLocalSchoolGrade(), getLocalSemester(), getChildProfileId());
        copy.copyMetaFrom(this);
        return copy;
    }

    private void copyMetaFrom(ApiClient other) {
        this.metaDeviceId = other.metaDeviceId;
        this.metaModel = other.metaModel;
        this.metaAndroid = other.metaAndroid;
        this.metaAppVer = other.metaAppVer;
        this.metaAppCode = other.metaAppCode;
        this.metaLocalIp = other.metaLocalIp;
        this.metaScreen = other.metaScreen;
        this.runtimePage = other.runtimePage;
        this.runtimePet = other.runtimePet;
        this.runtimeVolumePct = other.runtimeVolumePct;
        this.runtimeNightMode = other.runtimeNightMode;
    }

    public void setDeviceMeta(String deviceId, String model, String androidVer, String appVer, int appCode, String localIp, String screen) {
        this.metaDeviceId = deviceId == null ? "" : deviceId.trim();
        this.metaModel = model == null ? "" : model.trim();
        this.metaAndroid = androidVer == null ? "" : androidVer.trim();
        this.metaAppVer = appVer == null ? "" : appVer.trim();
        this.metaAppCode = appCode;
        this.metaLocalIp = localIp == null ? "" : localIp.trim();
        this.metaScreen = screen == null ? "" : screen.trim();
    }

    public void setRuntimeStatus(String page, String pet) {
        this.runtimePage = page == null ? "" : page.trim();
        this.runtimePet = pet == null ? "" : pet.trim();
    }

    public void setRuntimeStatus(String page, String pet, int volumePct, boolean nightMode) {
        setRuntimeStatus(page, pet);
        this.runtimeVolumePct = volumePct;
        this.runtimeNightMode = nightMode;
    }

    public String getDeviceMetaQuery() {
        StringBuilder sb = new StringBuilder();
        if (!metaDeviceId.isEmpty()) sb.append("&device_id=").append(enc(metaDeviceId));
        if (!metaModel.isEmpty()) sb.append("&model=").append(enc(metaModel));
        if (!metaAndroid.isEmpty()) sb.append("&android_ver=").append(enc(metaAndroid));
        if (!metaAppVer.isEmpty()) sb.append("&app_ver=").append(enc(metaAppVer));
        if (metaAppCode > 0) sb.append("&app_code=").append(metaAppCode);
        if (!metaLocalIp.isEmpty()) sb.append("&local_ip=").append(enc(metaLocalIp));
        if (!metaScreen.isEmpty()) sb.append("&screen=").append(enc(metaScreen));
        if (!runtimePage.isEmpty()) sb.append("&page=").append(enc(runtimePage));
        if (!runtimePet.isEmpty()) sb.append("&pet=").append(enc(runtimePet));
        if (runtimeVolumePct >= 0) sb.append("&volume=").append(runtimeVolumePct);
        sb.append("&night=").append(runtimeNightMode ? "1" : "0");
        return sb.toString();
    }

    void applyDeviceHeaders(HttpURLConnection conn) {
        if (!metaDeviceId.isEmpty()) conn.setRequestProperty("X-Device-Id", metaDeviceId);
        if (!metaModel.isEmpty()) conn.setRequestProperty("X-Device-Model", metaModel);
        if (!metaAndroid.isEmpty()) conn.setRequestProperty("X-Device-Android", metaAndroid);
        if (!metaAppVer.isEmpty()) conn.setRequestProperty("X-Device-App-Version", metaAppVer);
        if (metaAppCode > 0) conn.setRequestProperty("X-Device-App-Code", String.valueOf(metaAppCode));
        if (!metaLocalIp.isEmpty()) conn.setRequestProperty("X-Device-Local-Ip", metaLocalIp);
        if (!metaScreen.isEmpty()) conn.setRequestProperty("X-Device-Screen", metaScreen);
        if (!runtimePage.isEmpty()) conn.setRequestProperty("X-Device-Page", runtimePage);
        if (!runtimePet.isEmpty()) conn.setRequestProperty("X-Device-Pet", runtimePet);
        if (runtimeVolumePct >= 0) conn.setRequestProperty("X-Device-Volume", String.valueOf(runtimeVolumePct));
        conn.setRequestProperty("X-Device-Night", runtimeNightMode ? "1" : "0");
    }

    public String getBaseUrl() {
        if (frozenBaseUrl != null) return frozenBaseUrl;
        String u = sp.getString("base_url", "http://127.0.0.1:8765");
        if (u == null || u.trim().isEmpty()) {
            return "http://127.0.0.1:8765";
        }
        u = u.trim();
        while (u.endsWith("/")) {
            u = u.substring(0, u.length() - 1);
        }
        return u;
    }

    public void setBaseUrl(String url) {
        sp.edit().putString("base_url", url == null ? "" : url.trim()).apply();
    }

    public String getDeviceToken() {
        if (frozenToken != null) return frozenToken;
        return sp.getString("device_token", "");
    }

    public void setDeviceToken(String token) {
        sp.edit().putString("device_token", token == null ? "" : token.trim()).apply();
    }

    public String getLocalGrade() {
        return frozenGrade != null ? frozenGrade : sp.getString("grade_level", "primary_low");
    }

    public void setLocalGrade(String g) {
        sp.edit().putString("grade_level", g).apply();
    }

    public int getLocalSchoolGrade() {
        return frozenSchoolGrade != null ? frozenSchoolGrade : GradeProfile.normalizeGrade(sp.getInt("school_grade", GradeProfile.fromLegacy(getLocalGrade(), sp.getString("grade_label", ""))));
    }
    public String getLocalSemester() {
        return frozenSemester != null ? frozenSemester : GradeProfile.normalizeSemester(sp.getString("semester", "first"));
    }
    public void setLearningProfile(int schoolGrade, String semester) {
        schoolGrade = GradeProfile.normalizeGrade(schoolGrade); semester = GradeProfile.normalizeSemester(semester);
        sp.edit().putInt("school_grade", schoolGrade).putString("semester", semester)
                .putString("grade_level", GradeProfile.legacyLevel(schoolGrade))
                .putString("grade_label", GradeProfile.label(schoolGrade, semester)).apply();
    }
    private String learningQuery() { return "&school_grade=" + getLocalSchoolGrade() + "&semester=" + enc(getLocalSemester()); }
    private JSONObject learningBody(JSONObject body) throws Exception { return body.put("school_grade", getLocalSchoolGrade()).put("semester", getLocalSemester()); }
    public JSONObject getChineseCurriculum(String module) throws Exception {
        return requestJson("GET", "/api/v1/curriculum/chinese?module=" + enc(module) + learningQuery(), null);
    }

    /** Read-only profile override for an explicitly selected textbook/task. */
    public ApiClient forLearningProfile(int year, String term) {
        if (year < 0 || year > 9 || !("first".equals(term) || "second".equals(term) || "all".equals(term))) throw new IllegalArgumentException("教材年级或学期无效");
        ApiClient copy = new ApiClient(sp, getBaseUrl(), getDeviceToken(), GradeProfile.legacyLevel(year), year, term, getChildProfileId());
        copy.copyMetaFrom(this);
        return copy;
    }
    public long getChildProfileId() {
        return frozenProfileId != null ? frozenProfileId : Math.max(1L, sp.getLong("child_profile_id", 1L));
    }
    public String getChildProfileName() {
        return sp.getString("child_profile_name", "");
    }
    public String getChildProfileScope() {
        long id = getChildProfileId();
        return id <= 1L ? "" : ("p" + id + ":");
    }
    public void setChildProfile(long id, String name) {
        long safeId = id > 0 ? id : 1L;
        String safeName = name == null ? "" : name.trim();
        sp.edit().putLong("child_profile_id", safeId).putString("child_profile_name", safeName).apply();
    }
    public int getPreferredBrightnessPct() {
        return sp.getInt("preferred_brightness_pct", -1);
    }
    public void setPreferredBrightnessPct(int pct) {
        int val = pct < 0 ? -1 : Math.max(5, Math.min(100, pct));
        sp.edit().putInt("preferred_brightness_pct", val).apply();
    }
    public JSONObject getTextbooks() throws Exception { return requestJson("GET", "/api/v1/textbooks?school_grade=" + getLocalSchoolGrade() + "&semester=all", null); }
    public JSONObject getTextbook(long id) throws Exception { return requestJson("GET", "/api/v1/textbooks/" + id, null); }
    public JSONObject getTextbookProgress(long id) throws Exception { return requestJson("GET", "/api/v1/textbooks/" + id + "/progress", null); }
    public JSONObject putTextbookProgress(long id, int page, long lessonId, long originalReadingTime) throws Exception {
        return requestJson("PUT", "/api/v1/textbooks/" + id + "/progress", new JSONObject().put("page", page).put("lesson_id", lessonId).put("updated_at_ms", originalReadingTime), 10000);
    }
    public File downloadTextbookPdf(long id, String pdfPath, File destination, String sha256, long sizeBytes) throws Exception {
        if (id <= 0 || !("/api/v1/textbooks/" + id + "/pdf").equals(pdfPath)) throw new IllegalArgumentException("教材下载地址无效");
        HttpURLConnection conn = (HttpURLConnection)new URL(getBaseUrl() + pdfPath).openConnection();
        conn.setInstanceFollowRedirects(false); conn.setConnectTimeout(8000); conn.setReadTimeout(15000);
        String token = getDeviceToken(); if (!token.isEmpty()) conn.setRequestProperty("X-Device-Token", token);
        try {
            int code = conn.getResponseCode();
            if(code != 200) throw new HttpError(code, "教材下载失败（" + code + "）");
            long length=conn.getContentLengthLong();if(length>TextbookCache.MAX_BYTES||length>sizeBytes)throw new java.io.IOException("教材大小超出限制");
            try(InputStream input=conn.getInputStream()){return TextbookCache.copyPdf(input,destination,sha256,sizeBytes);}
        } finally {conn.disconnect();}
    }

    public String getMathDifficulty() {
        return MathPractice.normalizeDifficulty(sp.getString("math_difficulty", MathPractice.STANDARD));
    }

    public void setMathDifficulty(String difficulty) {
        sp.edit().putString("math_difficulty", MathPractice.normalizeDifficulty(difficulty)).apply();
    }

    public boolean getKeepScreenOn() {
        return sp.getBoolean("keep_screen_on", true);
    }

    public void setKeepScreenOn(boolean on) {
        sp.edit().putBoolean("keep_screen_on", on).apply();
    }

    public String buildFullUrl(String pathOrUrl) {
        if (pathOrUrl == null || pathOrUrl.isEmpty()) return "";
        String full = pathOrUrl.startsWith("http") ? pathOrUrl : getBaseUrl() + pathOrUrl;
        String tok = getDeviceToken();
        if (tok != null && !tok.isEmpty() && !full.contains("token=")) {
            full += (full.contains("?") ? "&" : "?") + "token=" + enc(tok);
        }
        return full;
    }

    public String ttsUrl(String text, String lang) {
        return buildFullUrl("/api/v1/tts?lang=" + enc(lang) + "&text=" + enc(text));
    }

    public String petTtsUrl(String text, String kind) {
        if (!"dog".equals(kind) && !"bunny".equals(kind)) kind = "cat";
        return buildFullUrl("/api/v1/tts?lang=zh&pet=" + enc(kind) + "&text=" + enc(text));
    }
    public JSONObject setDevicePet(String kind) throws Exception {
        return requestJson("PUT", "/api/v1/device/pet", new JSONObject().put("kind", kind), 10000);
    }

    public JSONObject getBootstrap() throws Exception {
        return requestJson("GET", "/api/v1/bootstrap", null);
    }

    public JSONObject getTodos() throws Exception {
        return requestJson("GET", "/api/v1/todos", null);
    }

    public JSONObject setTodoStatus(long id, String status) throws Exception {
        JSONObject body = new JSONObject();
        body.put("status", status);
        return requestJson("PATCH", "/api/v1/todos/" + id, body);
    }

    public JSONObject completeTodo(OfflineTodoStore.Entry entry) throws Exception {
        JSONObject body = new JSONObject().put("request_id", entry.requestId).put("completed_at", entry.completedAt);
        return requestJson("POST", "/api/v1/todos/" + entry.todoId + "/complete", body, 10000);
    }

    public JSONObject getEnglishWords(long listId, String grade) throws Exception {
        String q = "/api/v1/english/words?grade=" + enc(grade) + learningQuery();
        if (listId > 0) q += "&list_id=" + listId;
        return requestJson("GET", q, null);
    }

    public JSONObject getChineseDictation(long listId, String grade) throws Exception {
        String q = "/api/v1/chinese/dictation?grade=" + enc(grade) + learningQuery();
        if (listId > 0) q += "&list_id=" + listId;
        return requestJson("GET", q, null);
    }

    public JSONObject getMathQuiz(String grade, int count) throws Exception {
        return getMathQuiz(grade, count, MathPractice.STANDARD);
    }

    public JSONObject getMathQuiz(String grade, int count, String difficulty) throws Exception {
        return requestJson("GET", "/api/v1/math/quiz?grade=" + enc(grade) + "&count=" + count
                + "&difficulty=" + enc(MathPractice.normalizeDifficulty(difficulty)) + learningQuery(), null);
    }

    public JSONObject generateMathQuiz(String grade, int count, String difficulty) throws Exception {
        JSONObject body = new JSONObject();
        body.put("grade_level", grade);
        body.put("count", count);
        body.put("difficulty", MathPractice.normalizeDifficulty(difficulty));
        return requestJson("POST", "/api/v1/math/generate", learningBody(body), 50000);
    }

    public void addMistake(String subject, String grade, String question, String userAns, String correctAns) {
        try {
            JSONObject body = new JSONObject();
            body.put("subject", subject);
            body.put("grade_level", grade);
            body.put("question", question);
            body.put("user_answer", userAns);
            body.put("correct_answer", correctAns);
            requestJson("POST", "/api/v1/math/mistake", learningBody(body));
        } catch (Exception ignored) {
        }
    }

    public JSONObject chatAsk(String text, String subject, String grade) throws Exception {
        JSONObject body = new JSONObject();
        body.put("text", text);
        body.put("subject", subject);
        body.put("grade_level", grade);
        return requestJson("POST", "/api/v1/chat/ask", learningBody(body));
    }

    public JSONObject voiceAsk(File wavFile, String subject, String grade) throws Exception {
        return uploadAudio("/api/v1/voice/ask", wavFile, "subject", subject, "grade_level", grade, null, null);
    }

    public JSONObject englishShadowing(File wavFile, String targetWord) throws Exception {
        return uploadAudio("/api/v1/english/shadowing", wavFile, "target", targetWord, null, null, null, null);
    }

    public JSONObject checkEnglishRead(File wavFile, String word) throws Exception {
        return uploadAudio("/api/v1/english/check-read", wavFile, "word", word, null, null, null, null);
    }

    public JSONObject reviewMistake(long id, boolean remembered) throws Exception {
        JSONObject body = new JSONObject();
        body.put("remembered", remembered);
        return requestJson("POST", "/api/v1/mistakes/" + id + "/review?grade=" + enc(getLocalGrade()) + learningQuery(), body);
    }

    public void uploadDiagnostics(String report) throws Exception {
        JSONObject body = new JSONObject();
        body.put("device_id", metaDeviceId);
        body.put("report", report == null ? "" : report);
        requestJson("POST", "/api/v1/device/diagnostics", body, 10000);
    }

    public JSONArray getMusicPlaylists() throws Exception {
        JSONObject res = requestJson("GET", "/api/v1/music/playlists", null);
        JSONArray arr = res.optJSONArray("playlists");
        return arr != null ? arr : new JSONArray();
    }

    public JSONObject getStars() throws Exception {
        return requestJson("GET", "/api/v1/stars", null);
    }

    public JSONObject getOtaLatest() throws Exception {
        return requestJson("GET", "/api/v1/ota/latest", null);
    }

    public JSONObject reportOtaStatus(int targetCode, String status, int progress, String message) throws Exception {
        JSONObject body = new JSONObject();
        body.put("target_code", targetCode);
        body.put("status", status);
        body.put("progress", progress);
        body.put("message", message == null ? "" : message);
        return requestJson("POST", "/api/v1/ota/status", body, 10000);
    }

    public JSONArray getPoems(String grade) throws Exception {
        JSONObject res = requestJson("GET", "/api/v1/poems?grade=" + enc(grade) + learningQuery(), null);
        JSONArray arr = res.optJSONArray("items");
        return arr != null ? arr : new JSONArray();
    }

    public JSONObject checkPoemRecitation(File wavFile, long poemId) throws Exception {
        return uploadAudio("/api/v1/poems/check", wavFile, "poem_id", String.valueOf(poemId), null, null, null, null);
    }

    public JSONArray getUnreviewedMistakes() throws Exception {
        JSONObject res = requestJson("GET", "/api/v1/mistakes?grade=" + enc(getLocalGrade()) + learningQuery(), null);
        JSONArray arr = res.optJSONArray("items");
        return arr != null ? arr : new JSONArray();
    }

    public JSONArray getReviewTaskMistakes(long todoId) throws Exception {
        JSONObject res = requestJson("GET", "/api/v1/review/task/" + todoId + "?grade=" + enc(getLocalGrade()) + learningQuery(), null);
        JSONArray arr = res.optJSONArray("items");
        return arr != null ? arr : new JSONArray();
    }

    public JSONObject resolveMistake(long id) throws Exception {
        return requestJson("POST", "/api/v1/mistakes/" + id + "/resolve?grade=" + enc(getLocalGrade()) + learningQuery(), new JSONObject());
    }

    public JSONObject replyParentMessage(File wavFile, long messageId) throws Exception {
        return uploadAudio("/api/v1/messages/reply", wavFile, "message_id", String.valueOf(messageId), null, null, null, null);
    }

    public JSONArray getStories(String category) throws Exception {
        String q = "/api/v1/stories?scope=shared" + learningQuery();
        if (category != null && !category.isEmpty()) q += "&category=" + enc(category);
        JSONObject res = requestJson("GET", q, null);
        JSONArray arr = res.optJSONArray("items");
        return arr != null ? arr : new JSONArray();
    }

    public JSONObject generateStoryText(String topic, String category) throws Exception {
        JSONObject body = new JSONObject();
        body.put("topic", topic);
        body.put("category", category);
        return requestJson("POST", "/api/v1/stories/generate", learningBody(body));
    }

    public JSONObject generateStoryVoice(File wavFile, String category) throws Exception {
        return uploadAudio("/api/v1/stories/generate", wavFile, "category", category, null, null, null, null);
    }

    private JSONObject requestJson(String method, String path, JSONObject body) throws Exception {
        return requestJson(method, path, body, 35000);
    }

    private JSONObject requestJson(String method, String path, JSONObject body, int readTimeout) throws Exception {
        HttpURLConnection conn = (HttpURLConnection) new URL(getBaseUrl() + path).openConnection();
        try {
            conn.setConnectTimeout(6000);
            conn.setReadTimeout(readTimeout);
            conn.setRequestMethod(method);
            String tok = getDeviceToken();
            if (tok != null && !tok.isEmpty()) conn.setRequestProperty("X-Device-Token", tok);
            applyDeviceHeaders(conn);
            if (body != null) {
                conn.setDoOutput(true);
                conn.setRequestProperty("Content-Type", "application/json; charset=utf-8");
                byte[] bytes = body.toString().getBytes(StandardCharsets.UTF_8);
                try (OutputStream os = conn.getOutputStream()) { os.write(bytes); }
            }
            int code = conn.getResponseCode();
            String resp;
            try (InputStream input = code >= 400 ? conn.getErrorStream() : conn.getInputStream()) { resp = readAll(input).trim(); }
            JSONObject obj = resp.startsWith("{") ? new JSONObject(resp) : new JSONObject();
            if (code >= 400) throw new HttpError(code, obj.optString("error", "HTTP " + code));
            return obj;
        } finally { conn.disconnect(); }
    }

    private JSONObject uploadAudio(String path, File wavFile, String k1, String v1, String k2, String v2, String k3, String v3) throws Exception {
        String boundary = "----LX04Boundary" + System.currentTimeMillis();
        HttpURLConnection conn = (HttpURLConnection) new URL(getBaseUrl() + path).openConnection();
        conn.setConnectTimeout(8000);
        conn.setReadTimeout(45000);
        conn.setDoOutput(true);
        conn.setRequestMethod("POST");
        String tok = getDeviceToken();
        if (tok != null && !tok.isEmpty()) {
            conn.setRequestProperty("X-Device-Token", tok);
        }
        conn.setRequestProperty("Content-Type", "multipart/form-data; boundary=" + boundary);

        try (DataOutputStream dos = new DataOutputStream(conn.getOutputStream())) {
            writeFormField(dos, boundary, k1, v1);
            writeFormField(dos, boundary, k2, v2);
            writeFormField(dos, boundary, k3, v3);
            writeFormField(dos, boundary, "school_grade", String.valueOf(getLocalSchoolGrade()));
            writeFormField(dos, boundary, "semester", getLocalSemester());
            dos.writeBytes("--" + boundary + "\r\n");
            dos.writeBytes("Content-Disposition: form-data; name=\"audio\"; filename=\"voice.wav\"\r\n");
            dos.writeBytes("Content-Type: audio/wav\r\n\r\n");
            try (FileInputStream fis = new FileInputStream(wavFile)) {
                byte[] buf = new byte[4096];
                int n;
                while ((n = fis.read(buf)) != -1) {
                    dos.write(buf, 0, n);
                }
            }
            dos.writeBytes("\r\n--" + boundary + "--\r\n");
            dos.flush();
        }
        int code = conn.getResponseCode();
        InputStream is = code >= 400 ? conn.getErrorStream() : conn.getInputStream();
        String resp = readAll(is);
        conn.disconnect();
        JSONObject obj = resp.startsWith("{") ? new JSONObject(resp) : new JSONObject();
        if (code >= 400) {
            throw new Exception(obj.optString("error", "HTTP " + code));
        }
        return obj;
    }

    private static void writeFormField(DataOutputStream dos, String boundary, String k, String v) throws Exception {
        if (k == null || v == null) return;
        dos.writeBytes("--" + boundary + "\r\n");
        dos.writeBytes("Content-Disposition: form-data; name=\"" + k + "\"\r\n\r\n");
        dos.write(v.getBytes(StandardCharsets.UTF_8));
        dos.writeBytes("\r\n");
    }

    private static String readAll(InputStream is) throws Exception {
        if (is == null) return "";
        ByteArrayOutputStream baos = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        while ((n = is.read(buf)) != -1) {
            baos.write(buf, 0, n);
        }
        return new String(baos.toByteArray(), StandardCharsets.UTF_8);
    }

    private static String enc(String s) {
        try {
            return URLEncoder.encode(s == null ? "" : s, "UTF-8");
        } catch (Exception e) {
            return "";
        }
    }
}
