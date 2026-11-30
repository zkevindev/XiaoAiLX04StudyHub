package com.lx04.study;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.res.ColorStateList;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Typeface;
import android.graphics.drawable.RippleDrawable;
import android.net.ConnectivityManager;
import android.net.Network;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.text.InputType;
import android.text.TextUtils;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowManager;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.SeekBar;
import android.widget.TextView;
import android.widget.Toast;

import com.lx04.study.views.CelebrationOverlayView;
import com.lx04.study.views.DeskPetView;
import com.lx04.study.views.PetCompanionView;
import com.lx04.study.views.DialTimerView;
import com.lx04.study.views.EnglishLineView;
import com.lx04.study.views.IconView;
import com.lx04.study.views.HomeScreenView;
import com.lx04.study.views.PinyinStoryView;
import com.lx04.study.views.TianzigeView;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;
import java.text.SimpleDateFormat;
import java.time.LocalDate;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.Date;
import java.util.Locale;
import java.util.Random;
import java.util.HashSet;
import java.util.Set;
import java.util.ArrayList;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * XiaoAI LX04 Native Study Launcher (800x480 / 533x320dp).
 * Paper-and-hardware aesthetic with Daily TODO, English, Chinese Tianzige, Math, Focus Timer, Music, and DeepSeek AI.
 */
public class MainActivity extends Activity {
    private static final DateTimeFormatter DESKTOP_DATE = DateTimeFormatter.ofPattern("yyyy年M月d日", Locale.CHINA);

    ApiClient api;
    private TextbookScreens activeTextbooks;
    private Runnable textbookExit, pageBack;
    ApiClient pendingChineseProfile, pendingEnglishProfile, activeScopedConnection;
    StudyProgressStore activeScopedProgress;
    private StudyProgressStore finishingScopedProgress;
    AudioHelper audio;
    WakeWordEngine wakeEngine;
    private AlertDialog voiceDialog;
    private TextView voiceOverlayQ;
    TextView activeStoryPlayButton;
    volatile long voiceSessionVersion;
    DeviceWsClient wsClient;
    final Handler ui = new Handler(Looper.getMainLooper());
    final ExecutorService bg = Executors.newFixedThreadPool(3);
    private final ExecutorService completionWorker = Executors.newSingleThreadExecutor();
    private final ExecutorService outboxWorker = Executors.newSingleThreadExecutor();
    private ConnectivityManager connectivity;
    private ConnectivityManager.NetworkCallback networkCallback;

    // State
    String gradeLevel = "primary_low";
    int schoolGrade = 1;
    String semester = "first";
    String gradeLabel = "一年级";
    String childProfileName = "";
    private String wakeWord = "小屁同学";
    private String wakeWordPinyin = "xiao pi tong xue";
    private boolean wakeWordEnabled = true;
    private boolean kwsListening = false;
    private String wakeStatusNote = "正在准备";
    private boolean vadRecordingActive = false;
    boolean serverOnline = false;
    boolean musicRequireTodos = false;
    int starsTotal = 0;
    int streakDays = 0;
    int unreviewedMistakes = 0;
    private int remoteOtaCode = 0;
    private String remoteOtaName = "";
    private boolean nightModeEnabled = true;
    private String nightModeStart = "21:30";
    private String nightModeEnd = "06:30";
    private int eyeCareMinutes = 20;
    private boolean nightModeActive = false;
    private long nightWakeSuppressedUntilMs = 0L;
    private JSONArray studySchedules = new JSONArray();
    private final Set<String> firedSchedulesToday = new HashSet<String>();
    private String lastScheduleCheckMinute = "";
    private int activeStudySeconds = 0;
    private int petIdleSeconds = 60;
    private String petKind = "cat";
    private PetSelectionStore petSelection;
    private String petSelectionScope = "", petAckScope = "";
    private long petMutationVersion, petAcknowledgedVersion = -1;
    long musicPlaybackGeneration;
    private boolean petSyncInFlight;
    boolean petOverlayActive = false;
    private long lastUserTouchMs = System.currentTimeMillis();
    JSONArray todos = new JSONArray();
    long activeTodoId = -1;
    long focusTodoId = -1;
    long pageGeneration, storyPlaybackGeneration;
    private String renderedPage = "", progressProfile = "";
    private VoiceScreen voiceScreen, voiceMicOwner;
    private StudyProgressStore progressStore;
    private OfflineTodoStore offlineStore;
    private String offlineScope = "", displayedTodoDate = "";
    private LinearLayout activeTodoList;
    private TextView activeTodoProgress;
    private Runnable activeSyncStatus;
    private final Set<String> pendingBootstraps = new HashSet<>(), syncingOutboxes = new HashSet<>();
    StudyProgressStore.Session activeSession;
    private HomeScreenView homeScreen;
    int homeScrollY;
    private int homeSection;
    private int musicPlaylistCount;
    private final Set<String> pendingTodoUpdates = new HashSet<>();
    private long finishingTaskId = -1;
    private String finishingProfile = "", finishResultSummary = "";
    private TextView finishStatus, finishRetry;
    private boolean finishSucceeded, activityResumed, destroyed;
    private Runnable pendingHomeReturn;
    private long finishReturnDelayMs = 1500L;


    // Root views
    private FrameLayout outerRoot;
    private LinearLayout root;
    private FrameLayout stage;
    CelebrationOverlayView celebrationOverlay;
    private PetCompanionView petOverlay;
    private DeskPetView deskPetView;
    private LinearLayout nightOverlay;
    private TextView nightClockView, nightDateView;

    // Home dynamic refs

    // Poems & Mistakes & Stories state
    JSONArray poems = new JSONArray();
    int poemIdx = 0;
    boolean poemMasked = false;
    JSONArray mistakesList = new JSONArray();
    int mistakeIdx = 0;
    JSONArray storiesList = new JSONArray();
    JSONObject activeStory = null;
    int storyParaIdx = 0;
    boolean storyAutoReading = false;
    boolean storyShowPinyin = true;

    // English state
    JSONArray enItems = new JSONArray();
    int enIdx = 0;
    String enTitle = "英语词卡";

    // Chinese state
    JSONArray cnItems = new JSONArray();
    int cnIdx = 0;
    String cnTitle = "语文听写";

    // Math state
    JSONArray mathItems = new JSONArray();
    JSONObject mathSession = null;
    int mathIdx = 0;
    int mathStreak = 0;
    boolean mathAiMode = false;

    // AI state
    private String lastAiQ = "你可以直接喊「小屁同学」，或按住下方按钮提问。";
    private String lastAiA = "你好！我是你的 AI 学习伙伴，无论是英语单词、古诗意思还是数学题思路，都可以直接开口问我。";
    private String lastAiAudioUrl = "";
    private long pendingAiTextAttempt = -1L;
    private TextView activeAiQTv, activeAiATv, activeAiHoldBtn;

    // Focus timer state
    int focusTotalSec = 20 * 60;
    int focusRemainSec = 20 * 60;
    boolean focusRunning = false;
    String focusTaskLabel = "专注学习时段";
    DialTimerView activeDialView;

    // Music state
    JSONArray playlists = new JSONArray();
    int currentPlaylistIdx = 0;
    int currentTrackIdx = -1;
    String currentTrackName = "未选择曲目";
    long musicSleepDeadlineMs = 0;
    TextView musicNowLabel, musicPlayBtn;

    String currentPage = "home";

    private final Runnable clockTicker = new Runnable() {
        @Override
        public void run() {
            updateClockText();
            if (focusRunning) {
                if (focusRemainSec > 0) {
                    focusRemainSec--;
                    updateDialUI();
                } else {
                    focusRunning = false;
                    if ("focus".equals(currentPage)) {
                        if (focusTodoId > 0) showTaskCompletion(focusTodoId, focusTaskLabel);
                        else finishLesson(-1, focusTaskLabel);
                    } else {
                        audio.playChime();
                        if (focusTodoId > 0) completeTodoAsync(focusTodoId);
                        else toast("专注计时完成！");
                    }
                    updateDialUI();
                }
            }
            if (musicSleepDeadlineMs > 0 && System.currentTimeMillis() >= musicSleepDeadlineMs) {
                musicSleepDeadlineMs = 0;
                audio.stopPlayback();
                if (musicPlayBtn != null) musicPlayBtn.setText("播放");
                toast("已到达睡前定时，音乐已停止");
            }
            checkNightSchedule();
            checkStudySchedules();
            if (!nightModeActive && eyeCareMinutes > 0 && !"home".equals(currentPage) && !petOverlayActive) {
                activeStudySeconds++;
                if (activeStudySeconds >= eyeCareMinutes * 60) {
                    activeStudySeconds = 0;
                    showEyeCareDialog();
                }
            }
            if (petIdleSeconds > 0 && !petOverlayActive && !nightModeActive
                    && "home".equals(currentPage) && !audio.isPlaying() && !audio.isPlaybackPending() && !vadRecordingActive
                    && (System.currentTimeMillis() - lastUserTouchMs >= petIdleSeconds * 1000L)) {
                enterPetStandby();
            }
            ui.postDelayed(this, 1000);
        }
    };

    private final Runnable syncTicker = new Runnable() {
        @Override
        public void run() {
            syncBootstrap(false);
            flushPendingCompletions(false);
            ui.postDelayed(this, 15000);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        DeviceDiagnostics.installCrashHandler(this);
        DeviceDiagnostics.log("LIFECYCLE", "onCreate start");
        api = new ApiClient(this);
        DeviceMeta.populate(this, api);
        OtaUpdater.reportInstallationResult(this, api, getLocalVersionCode());
        audio = new AudioHelper(this);
        gradeLevel = api.getLocalGrade();
        schoolGrade = api.getLocalSchoolGrade(); semester = api.getLocalSemester(); gradeLabel = GradeProfile.label(schoolGrade, semester);
        childProfileName = api.getChildProfileName();
        petKind = petChoice().kind("cat");
        restoreOfflineState(true);

        wakeEngine = WakeWordEngineFactory.create(this, new WakeWordEngine.Callback() {
            @Override
            public void onWakeDetected(String keyword) {
                handleWakeWordTriggered(keyword);
            }

            @Override
            public void onStateChanged(boolean listening, String statusNote) {
                kwsListening = listening; wakeStatusNote = statusNote;
                refreshWakeIndicator();
            }
        });
        audio.setPlaybackLifecycleListener(new AudioHelper.PlaybackLifecycleListener() {
            @Override
            public void onPlaybackActiveChanged(boolean active) {
                if (wakeEngine != null) {
                    wakeEngine.setPlaybackSpeech(audio.getPlaybackText());
                    wakeEngine.setPausedByPlayback(active);
                }
            }
        });

        applyImmersive();
        applyPreferredBrightness();
        if (api.getKeepScreenOn()) {
            getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }

        buildShell();
        showHome();
        syncBootstrap(true);
        if (wakeEngine != null) wakeEngine.configureAndStart(wakeWord, wakeWordPinyin, wakeWordEnabled);
        wsClient = new DeviceWsClient(api, new DeviceWsClient.Listener() {
            @Override
            public void onEvent(JSONObject ev) {
                handleWsEvent(ev);
            }

            @Override
            public void onConnectionChanged(boolean connected) {
                DeviceDiagnostics.log("WS", connected ? "connected" : "disconnected");
                if (connected && !destroyed) {
                    syncBootstrap(false);
                    flushPendingCompletions(true);
                    DeviceDiagnostics.uploadAsync(MainActivity.this, api, bg);
                }
            }
        });
        wsClient.start();
        watchNetwork();
        ui.post(clockTicker);
        ui.postDelayed(syncTicker, 15000);
    }

    @Override
    protected void onResume() {
        super.onResume();
        activityResumed = true;
        new LauncherReturnState(this).studyResumed();
        SwitchOverlayService.refresh(this);
        applyImmersive();
        if (api != null) { syncBootstrap(false); flushPendingCompletions(true); }
        if (finishSucceeded && "finish".equals(currentPage)) scheduleHomeReturn();
        if (petOverlayActive && deskPetView != null) deskPetView.resumeAnim();
        if (wakeEngine != null && !nightModeActive) {
            wakeEngine.setPausedByLifecycle(false);
        }
    }

    @Override
    protected void onPause() {
        activityResumed = false;
        stopVoicePage();
        new LauncherReturnState(this).studyPaused();
        SwitchOverlayService.refresh(this);
        cancelHomeReturn();
        if (celebrationOverlay != null) celebrationOverlay.dismiss();
        if ("story".equals(currentPage)) {
            storyAutoReading = false;
            storyPlaybackGeneration++;
            audio.stopPlayback();
        }
        if (deskPetView != null) deskPetView.stopAnim();
        if (wakeEngine != null) {
            wakeEngine.setPausedByLifecycle(true);
        }
        dismissVoiceOverlay();
        cancelVoiceInteraction();
        audio.stopSpeechPlayback();
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        destroyed = true;
        stopVoicePage();
        dismissVoiceOverlay();
        if (deskPetView != null) deskPetView.stopAnim();
        ui.removeCallbacksAndMessages(null);
        if (wsClient != null) {
            wsClient.stop();
        }
        if (wakeEngine != null) {
            wakeEngine.release();
        }
        audio.close();
        bg.shutdownNow();
        completionWorker.shutdown();
        outboxWorker.shutdownNow();
        if (connectivity != null && networkCallback != null) {
            try { connectivity.unregisterNetworkCallback(networkCallback); } catch (Exception ignored) { }
        }
        super.onDestroy();
    }

    @Override
    public boolean dispatchTouchEvent(MotionEvent ev) {
        if (ev.getAction() == MotionEvent.ACTION_DOWN) {
            lastUserTouchMs = System.currentTimeMillis();
        }
        return super.dispatchTouchEvent(ev);
    }

    @Override
    public void onBackPressed() {
        if (petOverlayActive) {
            exitPetStandby();
            return;
        }
        if (nightModeActive) {
            exitNightMode();
            return;
        }
        if (pageBack != null) {
            pageBack.run();
        } else if (!"home".equals(currentPage)) {
            showHome();
        } else if (homeScreen != null && homeSection != 0) {
            homeSection = 0;
            homeScreen.selectSection(0);
        }
    }

    private void applyImmersive() {
        getWindow().getDecorView().setSystemUiVisibility(
                View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                        | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
                        | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                        | View.SYSTEM_UI_FLAG_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY);
    }

    @Override public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (hasFocus) applyImmersive();
    }

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        if (!Intent.ACTION_MAIN.equals(intent.getAction()) || !intent.hasCategory(Intent.CATEGORY_HOME)) return;
        if (nightModeActive) exitNightMode();
        if (petOverlayActive) exitPetStandby();
        homeSection = 0;
        if (homeScreen == null) showHome();
        else homeScreen.selectSection(0);
    }

    void buildShell() {
        root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(Theme.paper());

        stage = new FrameLayout(this);
        root.addView(stage, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        outerRoot = new FrameLayout(this);
        outerRoot.addView(root, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // The same companion screen serves the manual and idle standby entry points.
        deskPetView = new DeskPetView(this);
        deskPetView.setPetKind(petKind);
        petOverlay = new PetCompanionView(this, deskPetView, this::exitPetStandby,
                this::showPetPicker, audio::stopSpeechPlayback);
        petOverlay.setVisibility(View.GONE);
        deskPetView.setInteractionListener((text, speakAloud) -> {
            petOverlay.refreshPose();
            if (speakAloud && !nightModeActive && serverOnline) {
                audio.playUrl(api.petTtsUrl(text, deskPetView.getPetKind()), null);
            }
        });
        outerRoot.addView(petOverlay, new FrameLayout.LayoutParams(-1, -1));

        celebrationOverlay = new CelebrationOverlayView(this);
        outerRoot.addView(celebrationOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // Night Eye-Care Dark Clock Overlay
        nightOverlay = new LinearLayout(this);
        nightOverlay.setOrientation(LinearLayout.VERTICAL);
        nightOverlay.setGravity(Gravity.CENTER);
        nightOverlay.setBackgroundColor(0xFF0D0C0B);
        nightOverlay.setVisibility(View.GONE);
        nightClockView = makeText("21:30", 96f, 0xFFD4B483, true);
        nightClockView.setIncludeFontPadding(false);
        nightClockView.setGravity(Gravity.CENTER);
        nightOverlay.addView(nightClockView);
        nightDateView = makeText("", 18f, 0xFF8C7A5B, false);
        nightDateView.setGravity(Gravity.CENTER);
        nightDateView.setPadding(0, dp(6), 0, dp(18));
        nightOverlay.addView(nightDateView);
        TextView exitNight = makeHwBtn("退出夜间", false, true, this::exitNightMode);
        nightOverlay.addView(exitNight, new LinearLayout.LayoutParams(dp(112), dp(32)));
        nightOverlay.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                exitNightMode();
            }
        });
        outerRoot.addView(nightOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        setContentView(outerRoot);
    }

    // ==================== HOME PAGE ====================

    void showHome() {
        currentPage = "home";
        beginPage();
        activeTodoId = -1;
        stage.removeAllViews();
        homeScreen = new HomeScreenView(this, wakeEngine != null, new HomeScreenView.Listener() {
            @Override public void onScroll(int y) { homeScrollY = y; }
            @Override public void onAction(String action) { handleHomeAction(action); }
            @Override public void onSectionChanged(int index) { homeSection = index; }
        });
        stage.addView(homeScreen, new FrameLayout.LayoutParams(-1, -1));
        homeScreen.selectSection(homeSection);
        refreshHomeIndicators();
        homeScreen.restoreScroll(homeScrollY);
        updateClockText();
    }

    private void handleHomeAction(String action) {
        activeTodoId = -1;
        if ("next".equals(action)) {
            JSONObject next = nextPendingTodo();
            if (next != null) launchTodo(next);
            else if (queuedCompletionCount() > 0) showTodoSyncStatus();
            else if (todos.length() > 0) enterPetStandby();
            else showMathPage(10);
        } else if ("todos".equals(action)) showTodoPage();
        else if ("sync".equals(action)) showTodoSyncStatus();
        else if ("resume".equals(action)) resumeLearning(progress().latest());
        else if ("en".equals(action)) showEnglishPage(0);
        else if ("cn".equals(action)) showChineseHub();
        else if ("textbooks".equals(action)) showTextbooks(this::showHome);
        else if ("mistakes".equals(action)) showMistakesPage();
        else if ("math".equals(action)) showMathOptions();
        else if ("focus".equals(action)) showFocusPage(20, "专注学习时段");
        else if ("story".equals(action)) StoryScreen.showLibrary(this);
        else if ("music".equals(action)) showMusicPage();
        else if ("stars".equals(action)) showStarsPage();
        else if ("pet".equals(action)) enterPetStandby();
        else if ("ai".equals(action)) showAiPage();
        else if ("night".equals(action)) enterNightMode(true);
        else if ("eyes".equals(action)) showEyeCareDialog();
        else if ("controls".equals(action)) showBrightnessAndVolumeDialog();
        else if ("wake".equals(action)) showWakeDiagnostics();
        else if ("parents".equals(action)) openParentGate();
        else if ("update".equals(action)) SettingsAndOtaController.checkAndPromptOta(this);
        else if ("switch".equals(action)) SettingsAndOtaController.confirmStockLauncher(this, this::showHome);
    }

    private JSONObject nextPendingTodo() {
        for (int i = 0; i < todos.length(); i++) {
            JSONObject item = todos.optJSONObject(i);
            if (item != null && !"done".equals(item.optString("status"))) return item;
        }
        return null;
    }

    private void launchTodo(JSONObject item) {
        if (item == null || "done".equals(item.optString("status"))) { showTodoPage(); return; }
        activeTodoId = item.optLong("id", -1);
        if (pendingTodoUpdates.contains(profileKey() + ":" + activeTodoId)) {
            activeTodoId = -1; toast("这项任务正在保存，请稍候。"); return;
        }
        StudyProgressStore.Session completed = progress().load("task", activeTodoId, activeTodoId);
        if (completed != null && completed.atEnd()) {
            long id = activeTodoId; activeTodoId = -1;
            showTaskCompletion(id, item.optString("title")); return;
        }
        JSONObject payload = parseJsonQuiet(item.optString("action_payload", "{}"));
        String type = item.optString("action_type");
        if ("english_words".equals(type)) {
            String term = payload.optString("semester");
            int sg = payload.optInt("school_grade", -1);
            if (sg >= 1 && sg <= 9 && ("first".equals(term) || "second".equals(term))) showTextbookEnglish(payload.optLong("list_id", 0), sg, term);
            else showEnglishPage(payload.optLong("list_id", 0));
        }
        else if ("chinese_dictation".equals(type)) {
            String term = payload.optString("semester");
            int sg = payload.optInt("school_grade", -1);
            if (sg >= 1 && sg <= 9 && ("first".equals(term) || "second".equals(term))) showTextbookDictation(payload.optLong("list_id", 0), sg, term);
            else showChinesePage(payload.optLong("list_id", 0));
        }
        else if ("math_quiz".equals(type)) {
            int cnt = payload.optInt("count", 10);
            String diff = payload.optString("difficulty", "");
            boolean useAi = "ai".equals(payload.optString("source")) || payload.optBoolean("ai", false);
            StudyProgressStore.Session existing = progress().latest("math", activeTodoId);
            if (existing != null) {
                showMathPage(MathPractice.countFromSourceId(existing.sourceId),
                        MathPractice.difficultyFromSourceId(existing.sourceId),
                        MathPractice.isAiSource(existing.sourceId), false);
            } else {
                showMathPage(cnt, diff.isEmpty() ? api.getMathDifficulty() : diff, useAi, false);
            }
        }
        else if ("mistake_review".equals(type)) showMistakeReviewTask(activeTodoId);
        else if ("focus_timer".equals(type)) showFocusPage(payload.optInt("minutes", item.optInt("estimated_min", 15)), item.optString("title"));
        else { activeTodoId = -1; showTodoPage(); }
    }

    private StudyProgressStore progress() {
        String scope = profileKey();
        if (progressStore == null || !scope.equals(progressProfile)) {
            progressProfile = scope; progressStore = new StudyProgressStore(this, scope);
        }
        return progressStore;
    }
    private String profileKey() { return StudyProgressStore.profileKey(api.getBaseUrl(), api.getChildProfileScope() + gradeLevel + ":" + GradeProfile.key(schoolGrade, semester), api.getDeviceToken()); }
    private String connectionScope() { String ps = api.getChildProfileScope(); return StudyProgressStore.profileKey(api.getBaseUrl(), ps.isEmpty() ? "todos" : ("todos:" + ps), api.getDeviceToken()); }
    private OfflineTodoStore offline() {
        String scope = connectionScope();
        if (offlineStore == null || !scope.equals(offlineScope)) { offlineScope = scope; offlineStore = new OfflineTodoStore(this, scope); }
        return offlineStore;
    }
    private boolean isCurrent(long generation, String profile) {
        return !destroyed && generation == pageGeneration && profile.equals(profileKey());
    }
    private void cancelHomeReturn() {
        if (pendingHomeReturn != null) { ui.removeCallbacks(pendingHomeReturn); pendingHomeReturn = null; }
    }
    private void beginPage() {
        if (voiceScreen != null) {
            voiceScreen.dispose();
            voiceScreen = null;
        }
        activeTextbooks = null; activeScopedConnection = null; activeScopedProgress = null; finishingScopedProgress = null;
        textbookExit = null;
        pageBack = null;
        dismissVoiceOverlay();
        cancelVoiceInteraction();
        cancelHomeReturn();
        if (celebrationOverlay != null) celebrationOverlay.dismiss();
        if ("story".equals(renderedPage)) { storyAutoReading = false; storyPlaybackGeneration++; }
        audio.stopSpeechPlayback();
        pageGeneration++;
        activeSession = null; activeDialView = null; homeScreen = null; activeTodoList = null; activeStoryPlayButton = null;
        activeTodoProgress = null;
        activeSyncStatus = null;
        if (!"finish".equals(currentPage)) { finishingTaskId = -1; finishStatus = null; finishRetry = null; finishSucceeded = false; }
        renderedPage = currentPage;
    }
    private void saveCheckpoint(int index, int score) {
        if (activeSession == null) return;
        StudyProgressStore.Session s = activeSession;
        StudyProgressStore target = ("cn".equals(s.kind) || "en".equals(s.kind)) && activeScopedProgress != null ? activeScopedProgress : progress();
        activeSession = target.save(s.kind, s.sourceId, s.taskId, s.title, index, s.total, s.data, score);
    }
    private void resumeLearning(StudyProgressStore.Session s) {
        if (s == null) { toast("还没有未完成的学习记录"); return; }
        if (s.taskId > 0) {
            for (int i = 0; i < todos.length(); i++) {
                JSONObject item = todos.optJSONObject(i);
                if (item != null && item.optLong("id") == s.taskId) { launchTodo(item); return; }
            }
            toast("这项任务已经结束或已被移除"); return;
        }
        activeTodoId = -1;
        if ("en".equals(s.kind)) showEnglishPage(s.sourceId);
        else if ("cn".equals(s.kind)) showChinesePage(s.sourceId);
        else if (s.kind.startsWith("cn_") && ChineseLearning.validModule(s.kind.substring(3))) showChineseLesson(s.kind.substring(3));
        else if ("math".equals(s.kind)) showMathPage(
                MathPractice.countFromSourceId(s.sourceId),
                MathPractice.difficultyFromSourceId(s.sourceId),
                MathPractice.isAiSource(s.sourceId), false);
        else if ("story".equals(s.kind)) {
            try { showStoryPage("", "", new JSONObject(s.data), false); }
            catch (Exception e) { progress().clear(s.kind, s.sourceId, s.taskId); toast("故事记录已更新，请重新选择"); }
        }
    }
    private void bindHome() {
        if (homeScreen == null || !"home".equals(currentPage)) return;
        HomeScreenView.Model m = new HomeScreenView.Model();
        m.childName = childProfileName;
        m.date = DESKTOP_DATE.format(LocalDate.now());
        m.syncHint = syncSummary();
        m.offline = !serverOnline;
        m.updateAvailable = remoteOtaCode > getLocalVersionCode();
        m.stars = starsTotal; m.streak = streakDays; m.petKind = petKind;
        m.mistakes = unreviewedMistakes; m.playlists = musicPlaylistCount; m.total = todos.length();
        for (int i = 0; i < todos.length(); i++) {
            JSONObject item = todos.optJSONObject(i);
            if (item != null && "done".equals(item.optString("status"))) m.done++;
        }
        JSONObject next = nextPendingTodo(); m.allDone = m.total > 0 && next == null;
        if (next != null) {
            m.taskTitle = next.optString("title", "今日任务");
            m.taskDetail = "约 " + next.optInt("estimated_min", 15) + " 分钟，完成这一小步就很棒。";
            m.taskButton = "plain".equals(next.optString("action_type")) ? "去打卡" : "开始任务";
            if ("mistake_review".equals(next.optString("action_type"))) {
                JSONObject review = parseJsonQuiet(next.optString("action_payload", "{}"));
                m.taskDetail = "今天到期 " + review.optInt("count", 0) + " 题，按 1 / 3 / 7 天节奏巩固。";
                m.taskButton = "开始复习";
            }
        } else if (m.allDone) {
            m.taskTitle = "今天全部完成啦"; m.taskDetail = "收好小皇冠，休息一会儿吧。"; m.taskButton = "去陪小伙伴";
            if (queuedCompletionCount() > 0) { m.taskDetail = "打卡已存在音箱，星星同步后到账。"; m.taskButton = "查看同步"; }
        } else {
            m.taskTitle = "选一个小练习"; m.taskDetail = "今天还没有任务，可以先练一组口算。"; m.taskButton = "练一组口算";
            if (!serverOnline) {
                m.taskTitle = hasTodayCache() ? "今天暂时没有作业" : "还未缓存今日清单";
                m.taskDetail = hasTodayCache() ? "本机清单为空，联网后接收家长新作业。" : "联网刷新一次，就能离线查看和打卡。";
            }
        }
        StudyProgressStore.Session last = progress().latest();
        if (last != null && last.taskId > 0 && findTodo(last.taskId) == null) last = null;
        if (last != null && next != null && last.taskId == next.optLong("id")) {
            m.taskButton = last.atEnd() ? "保存打卡" : "继续任务";
            m.taskDetail = last.atEnd() ? "本轮已做完，继续保存完成结果。" : "上次到第 " + (last.index + 1) + " / " + last.total + " 项，接着来。";
        } else if (last != null) {
            m.resumeTitle = "接着上次：" + last.title;
            m.resumeDetail = last.atEnd() ? "本轮已结束，继续完成收尾" : "第 " + (last.index + 1) + " / " + last.total + ("story".equals(last.kind) ? " 段" : " 项");
        }
        homeScreen.bind(m);
    }

    private void updateClockText() {
        if (api != null && !OfflineTodoStore.day(offline().now()).equals(displayedTodoDate)) {
            restoreOfflineState(false); refreshHomeIndicators(); syncBootstrap(false);
        }
        Date now = new Date();
        String time = new SimpleDateFormat("HH:mm:ss", Locale.CHINA).format(now);
        String hm = time.substring(0, 5);
        String md = new SimpleDateFormat("M月d日 · EEEE", Locale.CHINA).format(now);
        if (nightClockView != null) {
            nightClockView.setText(hm);
            nightDateView.setText(md);
        }
        if (homeScreen != null) {
            String date = DESKTOP_DATE.format(now.toInstant().atZone(ZoneId.systemDefault()));
            String weekday = new SimpleDateFormat("EEE", Locale.CHINA).format(now);
            homeScreen.setClock(time, date, weekday);
        }
        if (petOverlayActive && petOverlay != null && deskPetView != null) {
            int total = todos.length(), done = 0;
            for (int i = 0; i < total; i++) {
                JSONObject item = todos.optJSONObject(i);
                if (item != null && "done".equals(item.optString("status"))) done++;
            }
            petOverlay.setOverview(hm + "  ·  作业 " + done + "/" + total + "  ·  星星 " + starsTotal);
            deskPetView.setCrownUnlocked(total > 0 && done >= total);
        }
    }

    private void refreshWakeIndicator() {
        if (homeScreen != null && wakeEngine != null) {
            String status = vadRecordingActive ? "请说…" : (kwsListening ? "聆听中" : wakeStatusNote);
            homeScreen.setWakeStatus(wakeWord + " · " + status);
        }
    }

    private void showWakeDiagnostics() {
        currentPage = "wake";
        LinearLayout page = makeSubPage("语音唤醒检测", "");
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(dp(17), dp(11), dp(17), dp(11));
        box.setBackground(Theme.box(this, Theme.paperCard(), Theme.rule(), .75f, 12));
        ((LinearLayout) page.getChildAt(2)).addView(box, new LinearLayout.LayoutParams(-1, 0, 1));
        box.addView(makeText(wakeWord, 27, Theme.ink(), true));
        final TextView info = makeText("", 14, Theme.ink2(), false);
        ScrollView details = new ScrollView(this);
        details.addView(info);
        box.addView(details, new LinearLayout.LayoutParams(-1, 0, 1));
        long generation = pageGeneration;
        String profile = profileKey();
        ui.post(new Runnable() {
            @Override public void run() {
                if (!isCurrent(generation, profile)) return;
                String status = wakeEngine == null ? "正在准备" : wakeEngine.diagnosticText();
                if (!TextUtils.equals(info.getText(), status)) info.setText(status);
                ui.postDelayed(this, 650);
            }
        });
        LinearLayout actions = makeBtnBar();
        actions.addView(makeHwBtn("重新监听", true, false, () -> {
            if (wakeEngine == null) return;
            wakeEngine.setPausedByLifecycle(!activityResumed || nightModeActive);
            wakeEngine.setPlaybackSpeech(audio.getPlaybackText());
            wakeEngine.setPausedByPlayback(audio.isPlaying());
            wakeEngine.setPausedByRecording(audio.isRecording() || vadRecordingActive || voiceMicOwner != null);
            wakeEngine.configureAndStart(wakeWord, wakeWordPinyin, wakeWordEnabled);
            wakeEngine.restart();
        }), btnLp(true));
        actions.addView(makeHwBtn("打开 AI 老师", false, false, () -> {
            showAiPage();
            setPageBack(this::showWakeDiagnostics);
        }), btnLp(false));
        box.addView(actions);
    }

    void refreshHomeIndicators() {
        refreshWakeIndicator();
        bindHome();
        if ("todo".equals(currentPage) && activeTodoList != null) renderTodoRows(activeTodoList);
        if (activeSyncStatus != null) activeSyncStatus.run();
    }

    // ==================== 01. DAILY TODO PAGE ====================

    void showTodoPage() {
        currentPage = "todo";
        LinearLayout page = makeSubPage("今日作业", new SimpleDateFormat("M 月 d 日", Locale.CHINA).format(new Date()));
        LinearLayout body = (LinearLayout) page.getChildAt(2);

        LinearLayout summary = new LinearLayout(this);
        summary.setGravity(Gravity.CENTER_VERTICAL);
        activeTodoProgress = makeText("", 12f, Theme.ok(), true);
        activeTodoProgress.setPadding(dp(8), dp(4), dp(8), dp(4));
        activeTodoProgress.setBackground(Theme.box(this, 0xFFE2EBE0, 0, 0, 11));
        summary.addView(activeTodoProgress);
        summary.addView(new View(this), new LinearLayout.LayoutParams(0, 1, 1f));
        summary.addView(makeHwBtn("同步状态", false, false, this::showTodoSyncStatus),
                new LinearLayout.LayoutParams(dp(96), dp(32)));
        LinearLayout.LayoutParams summaryLp = new LinearLayout.LayoutParams(-1, dp(32));
        summaryLp.bottomMargin = dp(7);
        body.addView(summary, summaryLp);

        ScrollView scroll = new ScrollView(this);
        final LinearLayout list = new LinearLayout(this);
        activeTodoList = list;
        list.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(list, new ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        body.addView(scroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        renderTodoRows(list);

        LinearLayout bar = makeBtnBar();
        bar.addView(makeHwBtn("语音播报今日作业", false, false,
                () -> audio.playUrl(api.ttsUrl(todayHomeworkSpeech(todos), "zh"), null)), btnLp(true));
        bar.addView(makeHwBtn("刷新 / 同步", false, true, new Runnable() {
            @Override
            public void run() {
                syncBootstrap(true);
                flushPendingCompletions(true);
            }
        }), btnLp(false));
        body.addView(bar);
    }

    private static String todayHomeworkSpeech(JSONArray todos) {
        StringBuilder speech = new StringBuilder("今天的作业是这样安排的。");
        int pending = 0;
        for (int i = 0; i < todos.length(); i++) {
            JSONObject task = todos.optJSONObject(i);
            if (task == null || "done".equals(task.optString("status"))) continue;
            if (pending > 0) speech.append('，');
            String title = task.optString("title").replaceFirst("[\\s\\p{Z}、。！？；：，.!?,;:…]+$", "").trim();
            speech.append('第').append(++pending).append("项是").append(title.isEmpty() ? "未命名作业" : title);
        }
        return pending == 0 ? "今天的作业全部完成啦，真棒！" : speech.append('。').toString();
    }

    private void renderTodoRows(final LinearLayout list) {
        list.removeAllViews();
        int completed = 0;
        for (int i = 0; i < todos.length(); i++) {
            JSONObject item = todos.optJSONObject(i);
            if (item != null && "done".equals(item.optString("status"))) completed++;
        }
        if (activeTodoProgress != null) activeTodoProgress.setText("已完成 " + completed + " / " + todos.length());
        if (todos.length() == 0) {
            TextView empty = makeText(serverOnline || hasTodayCache() ? "今天还没有作业，联网后可接收家长下发的新任务。" : "还没有缓存今天的清单，联网刷新一次后即可离线打卡。", 15f, Theme.ink2(), false);
            empty.setPadding(0, dp(24), 0, dp(24));
            empty.setGravity(Gravity.CENTER);
            list.addView(empty);
            return;
        }
        for (int i = 0; i < todos.length(); i++) {
            final JSONObject t = todos.optJSONObject(i);
            if (t == null) continue;
            final long id = t.optLong("id");
            final boolean isDone = "done".equals(t.optString("status"));
            final String syncState = t.optString("_sync_state");
            final String title = t.optString("title");
            final String action = t.optString("action_type", "plain");
            final int estMin = t.optInt("estimated_min", 15);

            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setPadding(dp(10), dp(5), dp(10), dp(5));
            row.setMinimumHeight(dp(50));
            row.setBackground(Theme.box(this, Theme.paperCard(), Theme.rule(), .75f, 12));

            TextView chk = makeText(isDone ? "✓" : "", 16f, 0xFFFCF9F2, true);
            chk.setGravity(Gravity.CENTER);
            chk.setBackground(Theme.box(this, isDone ? Theme.ink() : Theme.paperCard(), Theme.ink(), 1.5f, 4f));
            chk.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    if (!syncState.isEmpty()) { showTodoSyncStatus(); return; }
                    toggleTodoStatus(id, isDone ? "pending" : "done");
                }
            });
            chk.setContentDescription((isDone ? "撤销完成 " : "完成 ") + title);
            LinearLayout.LayoutParams chkLp = new LinearLayout.LayoutParams(dp(34), dp(34));
            chkLp.rightMargin = dp(12);
            row.addView(chk, chkLp);

            LinearLayout info = new LinearLayout(this);
            info.setOrientation(LinearLayout.VERTICAL);
            TextView tvTitle = makeText(title, 18f, isDone ? Theme.ink2() : Theme.ink(), !isDone);
            if (isDone) tvTitle.setPaintFlags(tvTitle.getPaintFlags() | Paint.STRIKE_THRU_TEXT_FLAG);
            info.addView(tvTitle);
            String sub = "约 " + estMin + " 分钟" + (isDone && !t.optString("completed_at").isEmpty() ? " · 完成于 " + t.optString("completed_at") : "");
            if (!syncState.isEmpty()) sub += "attention".equals(syncState) ? " · 同步需处理" : " · 待同步";
            info.addView(makeText(sub, 13.5f, Theme.ink2(), false));
            row.addView(info, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            if (!"plain".equals(action)) {
                String goText = "去完成 →";
                if ("chinese_dictation".equals(action)) goText = "去听写 →";
                else if ("english_words".equals(action)) goText = "去读词 →";
                else if ("math_quiz".equals(action)) goText = "去口算 →";
                else if ("focus_timer".equals(action)) goText = "开始计时";

                TextView goBtn = makeText(goText, 14.5f, isDone ? Theme.ink2() : Theme.accent(), true);
                goBtn.setPadding(dp(12), dp(7), dp(12), dp(7));
                goBtn.setBackground(Theme.box(this, Theme.paperCard(), isDone ? Theme.rule() : Theme.accent(), .75f, 8));
                goBtn.setOnClickListener(new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        launchTodo(t);
                    }
                });
                row.addView(goBtn);
            }

            LinearLayout.LayoutParams rowLp = new LinearLayout.LayoutParams(-1, -2);
            rowLp.bottomMargin = dp(6);
            list.addView(row, rowLp);
        }
    }

    private void toggleTodoStatus(final long id, final String nextStatus) {
        if ("done".equals(nextStatus)) { showTaskCompletion(id, findTodoTitle(id)); return; }
        if (!serverOnline) { toast("撤销打卡需要联网，离线时可以继续完成其他任务"); return; }
        final ApiClient connection = api.snapshot(); final String profile = profileKey();
        final OfflineTodoStore local = offline();
        final String requestKey = profile + ":" + id;
        if (!pendingTodoUpdates.add(requestKey)) return;
        bg.execute(new Runnable() {
            @Override public void run() {
                try {
                    final JSONObject result = connection.setTodoStatus(id, nextStatus);
                    local.updateResult(result);
                    ui.post(new Runnable() { @Override public void run() {
                        pendingTodoUpdates.remove(requestKey);
                        if (destroyed || !profile.equals(profileKey())) return;
                        restoreOfflineState(false);
                        refreshHomeIndicators();
                    } });
                } catch (final Exception e) {
                    ui.post(new Runnable() { @Override public void run() {
                        pendingTodoUpdates.remove(requestKey);
                        if (!destroyed && profile.equals(profileKey())) toast("更新失败：" + e.getMessage());
                    } });
                }
            }
        });
    }

    void finishLesson(final long taskId, final String title) {
        finishLesson(taskId, title, null);
    }

    void finishLesson(final long taskId, final String title, String summary) {
        audio.stopPlayback();
        final StudyProgressStore.Session ended = activeSession;
        final ApiClient endedConnection = activeScopedConnection;
        if (taskId > 0) { showTaskCompletion(taskId, title, summary); return; }
        if (ended != null) (activeScopedProgress != null ? activeScopedProgress : progress()).clear(ended.kind, ended.sourceId, ended.taskId);
        currentPage = "finish";
        LinearLayout page = makeSubPage("本轮练习完成", title);
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        body.setGravity(Gravity.CENTER);
        String resultTitle = summary != null && !summary.isEmpty() ? summary.split(" · ", 2)[0] : "这一小步，完成啦！";
        TextView done = makeText(resultTitle, 30f, Theme.ink(), true); body.addView(done);
        String noteText = (summary != null && summary.contains(" · ")) ? summary.split(" · ", 2)[1] : "休息一下，也可以再练一组。";
        TextView note = makeText(noteText, 15f, Theme.ink2(), false);
        note.setPadding(0, dp(12), 0, dp(16)); body.addView(note);
        LinearLayout bar = makeBtnBar();
        bar.addView(makeHwBtn("回到首页", true, false, new Runnable() {
            @Override public void run() { homeScrollY = 0; showHome(); }
        }), btnLp(true));
        if (ended != null) bar.addView(makeHwBtn("再练一组", false, false, new Runnable() {
            @Override public void run() {
                activeTodoId = -1;
                if ("en".equals(ended.kind)) showEnglishPage(ended.sourceId);
                else if ("cn".equals(ended.kind)) { if (endedConnection != null) { if (seedTextbookRepeat(ended, endedConnection)) showTextbookDictation(ended.sourceId, endedConnection.getLocalSchoolGrade(), endedConnection.getLocalSemester()); else toast("连接已变化，请重新选择教材"); } else showChinesePage(ended.sourceId); }
                else if (ended.kind.startsWith("cn_") && ChineseLearning.validModule(ended.kind.substring(3))) showChineseLesson(ended.kind.substring(3));
                else if ("math".equals(ended.kind)) showMathPage(
                        MathPractice.countFromSourceId(ended.sourceId),
                        MathPractice.difficultyFromSourceId(ended.sourceId),
                        MathPractice.isAiSource(ended.sourceId), true);
            }
        }), btnLp(false));
        body.addView(bar, new LinearLayout.LayoutParams(dp(330), dp(52)));
        audio.playChime();
    }

    private void showTaskCompletion(final long id, String title) { showTaskCompletion(id, title, null); }

    private void showTaskCompletion(final long id, String title, String summary) {
        final StudyProgressStore scopedCompleted = activeScopedProgress;
        audio.stopPlayback(); currentPage = "finish"; finishSucceeded = false;
        LinearLayout page = makeSubPage("任务完成", title);
        finishingScopedProgress = scopedCompleted;
        finishingTaskId = id; finishingProfile = profileKey();
        finishResultSummary = summary == null ? "" : summary;
        LinearLayout body = (LinearLayout) page.getChildAt(2); body.setGravity(Gravity.CENTER);
        finishReturnDelayMs = summary != null && !summary.isEmpty() ? 3000L : 1500L;
        String resultTitle = summary != null && !summary.isEmpty() ? summary.split(" · ", 2)[0] : "完成啦！";
        body.addView(makeText(resultTitle, 30f, Theme.ink(), true));
        if (summary != null && summary.contains(" · ")) body.addView(makeText(summary.split(" · ", 2)[1], 16f, Theme.ink2(), false));
        finishStatus = makeText("正在保存打卡和星星…", 17f, Theme.ink2(), false);
        finishStatus.setGravity(Gravity.CENTER); finishStatus.setPadding(dp(10), dp(14), dp(10), dp(18));
        body.addView(finishStatus);
        finishRetry = makeHwBtn("重新保存", true, false, new Runnable() {
            @Override public void run() { completeTodoAsync(id); }
        });
        finishRetry.setVisibility(View.GONE);
        body.addView(finishRetry, new LinearLayout.LayoutParams(dp(180), dp(48)));
        completeTodoAsync(id);
    }

    private JSONObject findTodo(long id) {
        for (int i = 0; i < todos.length(); i++) {
            JSONObject item = todos.optJSONObject(i);
            if (item != null && item.optLong("id") == id) return item;
        }
        return null;
    }

    private void completeTodoAsync(final long id) {
        final String profile = profileKey(), requestKey = profile + ":" + id;
        if (!pendingTodoUpdates.add(requestKey)) return;
        final OfflineTodoStore local = offline(); final StudyProgressStore lessons = finishingScopedProgress != null ? finishingScopedProgress : progress();
        final JSONObject item = findTodo(id);
        final long completedAt = local.now();
        if ("finish".equals(currentPage) && finishingTaskId == id) {
            finishStatus.setText("正在记下这次完成…"); finishRetry.setVisibility(View.GONE);
        }
        completionWorker.execute(new Runnable() {
            @Override public void run() {
                try {
                    local.enqueue(item, completedAt);
                    lessons.clearTask(id);
                    ui.post(new Runnable() { @Override public void run() {
                        pendingTodoUpdates.remove(requestKey);
                        if (destroyed || !profile.equals(profileKey())) return;
                        restoreOfflineState(false);
                        if (focusTodoId == id) focusTodoId = -1;
                        refreshHomeIndicators();
                        if ("finish".equals(currentPage) && finishingTaskId == id && profile.equals(finishingProfile)) {
                            boolean newlySaved = !finishSucceeded;
                            finishSucceeded = true;
                            finishStatus.setText("已记在音箱，正在等待同步。星星同步后到账。");
                            if (newlySaved && activityResumed && !nightModeActive && !petOverlayActive) {
                                audio.stopPlayback();
                                audio.playTaskComplete();
                                if (celebrationOverlay != null) {
                                    if (finishResultSummary.isEmpty()) celebrationOverlay.celebrateTask("完成啦！", findTodoTitle(id));
                                    else {
                                        String[] lines = finishResultSummary.split(" · ", 2);
                                        celebrationOverlay.celebrateTask(lines[0], lines.length > 1 ? lines[1] : "本轮已完成");
                                    }
                                }
                            }
                            scheduleHomeReturn();
                        } else if ("home".equals(currentPage)) toast("打卡已记在音箱，将自动同步");
                        flushPendingCompletions(true);
                    } });
                } catch (final Exception e) {
                    ui.post(new Runnable() { @Override public void run() {
                        pendingTodoUpdates.remove(requestKey);
                        if (destroyed || !profile.equals(profileKey())) return;
                        if ("finish".equals(currentPage) && finishingTaskId == id) {
                            finishStatus.setText("本机还未保存成功，请点下方重试。");
                            finishRetry.setVisibility(View.VISIBLE);
                        } else toast("本机保存失败，请重试：" + e.getMessage());
                    } });
                }
            }
        });
    }

    private void flushPendingCompletions(final boolean force) {
        if (destroyed) return;
        final String scope = connectionScope();
        if (syncingOutboxes.contains(scope)) return;
        final OfflineTodoStore local = offline(); final ApiClient connection = api.snapshot();
        final ArrayList<OfflineTodoStore.Entry> entries;
        try { entries = local.entries(); } catch (Exception e) { return; }
        if (entries.isEmpty()) return;
        syncingOutboxes.add(scope);
        outboxWorker.execute(new Runnable() {
            @Override public void run() {
                boolean changed = false;
                for (final OfflineTodoStore.Entry entry : entries) {
                    if (Thread.currentThread().isInterrupted()) break;
                    if (!force && (entry.blocked || entry.retryAfter > local.now())) continue;
                    try {
                        final JSONObject result = connection.completeTodo(entry);
                        local.acknowledge(entry, result); changed = true;
                        ui.post(new Runnable() { @Override public void run() {
                            if (destroyed || !scope.equals(connectionScope())) return;
                            serverOnline = true;
                            restoreOfflineState(false); refreshHomeIndicators();
                            if ("finish".equals(currentPage) && finishingTaskId == entry.todoId
                                    && finishSucceeded && profileKey().equals(finishingProfile)) {
                                int earned = result.optInt("stars_earned");
                                boolean completed = "done".equals(result.optString("status"));
                                finishStatus.setText(completed
                                        ? (earned > 0 ? "打卡已同步，获得 " + earned + " 颗星星！" : "打卡已同步，准备回到学习桌。")
                                        : "已按家长更新后的任务状态同步。");
                                if (celebrationOverlay != null) celebrationOverlay.settleTask(completed, earned);
                            } else if (!"done".equals(result.optString("status"))) toast("家长更新了任务状态，已同步最新清单");
                        } });
                    } catch (final Exception e) {
                        final boolean blocked = e instanceof ApiClient.HttpError && ((ApiClient.HttpError)e).status >= 400 && ((ApiClient.HttpError)e).status < 500
                                && ((ApiClient.HttpError)e).status != 408 && ((ApiClient.HttpError)e).status != 429;
                        try { local.failed(entry, e.getMessage(), blocked, local.now()); } catch (Exception ignored) { }
                        ui.post(new Runnable() { @Override public void run() {
                            if (destroyed || !scope.equals(connectionScope())) return;
                            if (!(e instanceof ApiClient.HttpError)) serverOnline = false;
                            restoreOfflineState(false); refreshHomeIndicators();
                        } });
                        // Connection/auth failures affect the rest of this batch too.
                        if (!blocked || (e instanceof ApiClient.HttpError && ((ApiClient.HttpError)e).status == 401)) break;
                    }
                }
                final boolean synced = changed;
                ui.post(new Runnable() { @Override public void run() {
                    syncingOutboxes.remove(scope);
                    if (destroyed || !scope.equals(connectionScope())) return;
                    refreshHomeIndicators();
                    if (synced) syncBootstrap(false);
                } });
            }
        });
    }

    private void scheduleHomeReturn() {
        cancelHomeReturn();
        if (!activityResumed || !finishSucceeded || !"finish".equals(currentPage)) return;
        final long generation = pageGeneration; final String profile = profileKey();
        pendingHomeReturn = new Runnable() {
            @Override public void run() {
                pendingHomeReturn = null;
                if (!isCurrent(generation, profile) || !"finish".equals(currentPage) || !finishSucceeded) return;
                if (celebrationOverlay != null) celebrationOverlay.dismiss();
                homeScrollY = 0; showHome();
            }
        };
        ui.postDelayed(pendingHomeReturn, finishReturnDelayMs);
    }

    private String findTodoTitle(long id) {
        for (int i = 0; i < todos.length(); i++) {
            JSONObject t = todos.optJSONObject(i);
            if (t != null && t.optLong("id") == id) return t.optString("title", "");
        }
        return "";
    }

    // ==================== 00. AI TEACHER (DEEPSEEK + WAKE WORD) ====================

    private void handleWakeWordTriggered(String keyword) {
        if (!activityResumed || nightModeActive || vadRecordingActive || audio.isRecording() || voiceMicOwner != null) {
            if (wakeEngine != null) wakeEngine.cancelPendingWake();
            return;
        }
        if (storyAutoReading) {
            storyAutoReading = false; storyPlaybackGeneration++;
            if (activeStoryPlayButton != null) activeStoryPlayButton.setText("继续朗读");
        }
        audio.stopPlayback();
        audio.playChime();
        showVoiceOverlay();
    }

    private boolean isVoiceOverlay(TextView question) {
        return voiceDialog != null && voiceDialog.isShowing() && voiceOverlayQ == question;
    }
    private boolean isVoiceTarget(TextView question) {
        if (voiceDialog != null && voiceDialog.isShowing()) return voiceOverlayQ == question;
        return !petOverlayActive && !nightModeActive && "ai".equals(currentPage) && activeAiQTv == question;
    }
    private void cancelVoiceInteraction() {
        voiceSessionVersion++;
        if (vadRecordingActive || ("ai".equals(renderedPage) && audio != null && audio.isRecording())) {
            audio.stopRecording(); vadRecordingActive = false;
            if (wakeEngine != null) wakeEngine.setPausedByRecording(false);
            refreshWakeIndicator();
        }
    }
    private void dismissVoiceOverlay() {
        final AlertDialog dialog = voiceDialog;
        if (dialog != null) { clearVoiceOverlay(dialog); dialog.dismiss(); }
    }
    private void clearVoiceOverlay(AlertDialog dialog) {
        if (voiceDialog != dialog) return;
        voiceDialog = null; voiceOverlayQ = null; cancelVoiceInteraction();
        audio.stopPlayback();
        if (wakeEngine != null) { wakeEngine.cancelPendingWake(); wakeEngine.setPausedByRecording(false); }
        refreshWakeIndicator();
    }
    private void showVoiceOverlay() {
        dismissVoiceOverlay(); voiceSessionVersion++;
        LinearLayout card = new LinearLayout(this); card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(16), dp(8), dp(16), dp(12));
        card.setBackground(Theme.box(this, Theme.paperCard(), Theme.rule(), 1, 12));
        LinearLayout heading = new LinearLayout(this); heading.setGravity(Gravity.CENTER_VERTICAL);
        TextView title = makeText("我在，请说", 19f, Theme.ink(), true);
        heading.addView(title, new LinearLayout.LayoutParams(0, dp(48), 1)); title.setGravity(Gravity.CENTER_VERTICAL);
        TextView close = makeHwBtn("关闭", false, false, new Runnable() { @Override public void run() { dismissVoiceOverlay(); } });
        heading.addView(close, new LinearLayout.LayoutParams(dp(64), dp(48))); card.addView(heading);
        final TextView qTv = makeText("正在准备听你说…", 14f, Theme.ink2(), false);
        qTv.setMaxLines(2); qTv.setEllipsize(TextUtils.TruncateAt.END); card.addView(qTv);
        final TextView aTv = makeText("可以直接提问，也可以说“开始口算”或“今天有什么作业”。", 16f, Theme.ink(), false);
        aTv.setMaxLines(3); aTv.setEllipsize(TextUtils.TruncateAt.END); aTv.setPadding(0, dp(6), 0, dp(10)); card.addView(aTv);
        LinearLayout actions = new LinearLayout(this);
        final TextView talk = makeHwBtn("正在听（点此发送）", true, false, null);
        talk.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) {
            if (vadRecordingActive) audio.stopRecording(); else startHandsFreeVoiceAsk(qTv, aTv, talk, false);
        } });
        actions.addView(talk, new LinearLayout.LayoutParams(0, dp(48), 1));
        TextView open = makeHwBtn("打开 AI 老师", false, false, new Runnable() { @Override public void run() {
            dismissVoiceOverlay(); showAiPage();
        } });
        LinearLayout.LayoutParams openLp = new LinearLayout.LayoutParams(0, dp(48), 1); openLp.leftMargin = dp(8);
        actions.addView(open, openLp); card.addView(actions);
        final AlertDialog dialog = new AlertDialog.Builder(this).setView(card).create();
        voiceDialog = dialog; voiceOverlayQ = qTv;
        dialog.setOnDismissListener(new DialogInterface.OnDismissListener() { @Override public void onDismiss(DialogInterface d) { clearVoiceOverlay(dialog); } });
        dialog.setCanceledOnTouchOutside(true); dialog.show();
        if (dialog.getWindow() != null) {
            dialog.getWindow().setBackgroundDrawable(new android.graphics.drawable.ColorDrawable(Color.TRANSPARENT));
            dialog.getWindow().setGravity(Gravity.BOTTOM);
            dialog.getWindow().setLayout(Math.min(getResources().getDisplayMetrics().widthPixels - dp(16), dp(500)), ViewGroup.LayoutParams.WRAP_CONTENT);
            WindowManager.LayoutParams lp = dialog.getWindow().getAttributes(); lp.dimAmount = 0.12f; lp.y = dp(6); dialog.getWindow().setAttributes(lp);
        }
        ui.postDelayed(new Runnable() { @Override public void run() {
            if (isVoiceOverlay(qTv)) startHandsFreeVoiceAsk(qTv, aTv, talk, false);
        } }, 260);
    }

    private void showAiPage() {
        showAiPage(false);
    }

    private void showVoicePage() {
        currentPage = "voice";
        LinearLayout page = makeSubPage("实时语音", gradeLabel, this::showAiPage);
        voiceScreen = new VoiceScreen(this, (LinearLayout) page.getChildAt(2), petKind);
    }

    boolean claimVoiceMic(VoiceScreen screen) {
        if (screen != voiceScreen || voiceMicOwner != null || !activityResumed || nightModeActive
                || petOverlayActive || audio.isRecording()) return false;
        audio.stopPlayback();
        voiceMicOwner = screen;
        if (wakeEngine != null) wakeEngine.setPausedByRecording(true);
        return true;
    }

    WakeWordEngine voiceWakeEngine() { return wakeEngine; }

    void releaseVoiceMic(VoiceScreen screen) {
        if (voiceMicOwner != screen) return;
        voiceMicOwner = null;
        if (wakeEngine != null) wakeEngine.setPausedByRecording(audio.isRecording() || vadRecordingActive);
    }

    private void stopVoicePage() {
        if (voiceScreen != null) voiceScreen.stop();
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == VoiceScreen.REQUEST_MIC && voiceScreen != null) {
            voiceScreen.permissionResult(grantResults.length > 0 && grantResults[0] == android.content.pm.PackageManager.PERMISSION_GRANTED);
        }
    }

    private void showAiPage(boolean autoListen) {
        currentPage = "ai";
        LinearLayout page = makeSubPage("AI 老师", "");
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        LinearLayout columns = new LinearLayout(this);
        body.addView(columns, new LinearLayout.LayoutParams(-1, 0, 1f));
        LinearLayout conversation = new LinearLayout(this);
        conversation.setOrientation(LinearLayout.VERTICAL);
        conversation.setPadding(dp(15), dp(12), dp(14), dp(10));
        conversation.setBackground(Theme.box(this, Theme.paperCard(), Theme.rule(), .75f, 12));
        conversation.addView(makeText("想问什么？", 27f, Theme.ink(), true));
        columns.addView(conversation, new LinearLayout.LayoutParams(0, -1, .62f));

        LinearLayout examples = new LinearLayout(this);
        examples.setOrientation(LinearLayout.VERTICAL);
        examples.setPadding(dp(12), dp(12), dp(12), dp(10));
        examples.setBackground(Theme.box(this, Theme.paperCard(), Theme.rule(), .75f, 12));
        examples.addView(makeText("可以这样问", 17f, Theme.ink(), true));
        LinearLayout.LayoutParams examplePane = new LinearLayout.LayoutParams(0, -1, .38f);
        examplePane.leftMargin = dp(10);
        columns.addView(examples, examplePane);

        ScrollView scroll = new ScrollView(this);
        LinearLayout logBox = new LinearLayout(this);
        logBox.setOrientation(LinearLayout.VERTICAL);
        logBox.setPadding(0, dp(4), 0, dp(6));

        final TextView qTv = makeText("问：" + lastAiQ, 18f, Theme.ink(), true);
        qTv.setPadding(dp(10), dp(4), dp(4), dp(4));
        LinearLayout qWrap = new LinearLayout(this);
        qWrap.setOrientation(LinearLayout.HORIZONTAL);
        View qBar = new View(this);
        qBar.setBackgroundColor(Theme.ink());
        qWrap.addView(qBar, new LinearLayout.LayoutParams(dp(3f), ViewGroup.LayoutParams.MATCH_PARENT));
        qWrap.addView(qTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        logBox.addView(qWrap);

        final TextView aTv = makeText(lastAiA, 18f, Theme.ink(), false);
        aTv.setLineSpacing(dp(5), 1f);
        aTv.setPadding(dp(10), dp(4), dp(4), dp(4));
        LinearLayout aWrap = new LinearLayout(this);
        aWrap.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams aLp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        aLp.topMargin = dp(10);
        View aBar = new View(this);
        aBar.setBackgroundColor(Theme.accent());
        aWrap.addView(aBar, new LinearLayout.LayoutParams(dp(3f), ViewGroup.LayoutParams.MATCH_PARENT));
        aWrap.addView(aTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        logBox.addView(aWrap, aLp);

        scroll.addView(logBox);
        conversation.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1f));

        String[] samples = {"月亮怎么变了？", "复习今天的作业", "帮我出几道口算"};
        for (String question : samples) {
            TextView example = makeHwBtn(question, false, false, () -> askDeepSeekText(question, "general", qTv, aTv));
            example.setTextSize(13f);
            LinearLayout.LayoutParams slot = new LinearLayout.LayoutParams(-1, dp(34));
            slot.topMargin = dp(8);
            examples.addView(example, slot);
        }

        LinearLayout bar = makeBtnBar();
        bar.addView(makeHwBtn("再读一遍", false, false, () -> {
            // The last successful answer may still be in memory while a new answer is pending.
            if (audio.isRecording() || lastAiA.isEmpty() || !lastAiA.contentEquals(aTv.getText())) return;
            String url = lastAiAudioUrl.isEmpty() ? api.ttsUrl(lastAiA, "zh") : api.buildFullUrl(lastAiAudioUrl);
            audio.playTeacherReply(url, lastAiA, (playing, error) -> {
                if (error != null && isVoiceTarget(qTv)) toast("播报暂时不可用，可点「再读一遍」重试");
            });
        }), btnLp(true));
        bar.addView(makeHwBtn("换简单说法", false, false, () ->
                askDeepSeekText("请把刚才的回答换一种更简单易懂的说法讲给我听：" + lastAiQ, "general", qTv, aTv)), btnLp(false));
        conversation.addView(bar);

        // Hold-to-talk (or tap to stop during hands-free VAD)
        final TextView holdBtn = makeHwBtn("按住说话提问", true, false, null);
        activeAiQTv = qTv;
        activeAiATv = aTv;
        activeAiHoldBtn = holdBtn;

        holdBtn.setOnTouchListener(new View.OnTouchListener() {
            @Override
            public boolean onTouch(View v, MotionEvent ev) {
                if (vadRecordingActive) {
                    if (ev.getAction() == MotionEvent.ACTION_UP) {
                        audio.stopRecording();
                    }
                    return true;
                }
                if (ev.getAction() == MotionEvent.ACTION_DOWN) {
                    if (voiceMicOwner != null) { toast("请稍等，麦克风正在释放"); return true; }
                    cancelVoiceInteraction(); audio.stopSpeechPlayback();
                    if (wakeEngine != null) wakeEngine.pauseForRecordingSync();
                    if (audio.startRecording()) {
                        holdBtn.setText("正在听，松手发送...");
                    } else {
                        if (wakeEngine != null) wakeEngine.setPausedByRecording(false);
                        toast("麦克风初始化失败，请确认录音权限");
                    }
                    return true;
                } else if (ev.getAction() == MotionEvent.ACTION_UP || ev.getAction() == MotionEvent.ACTION_CANCEL) {
                    holdBtn.setText("识别并思考中...");
                    final File wav = audio.stopRecording();
                    if (wakeEngine != null) wakeEngine.setPausedByRecording(false);
                    submitVoiceQuestion(wav, qTv, aTv, holdBtn);
                    return true;
                }
                return false;
            }
        });
        LinearLayout voiceActions = makeBtnBar();
        holdBtn.setText("按住说话");
        voiceActions.addView(holdBtn, btnLp(true));
        voiceActions.addView(makeHwBtn("实时语音对话 ›", false, false, this::showVoicePage), btnLp(false));
        conversation.addView(voiceActions);

        if (autoListen) {
            ui.postDelayed(new Runnable() {
                @Override
                public void run() {
                    startHandsFreeVoiceAsk(qTv, aTv, holdBtn, false);
                }
            }, 260);
        }
    }

    private void startHandsFreeVoiceAsk(final TextView qTv, final TextView aTv, final TextView holdBtn, final boolean isFollowUp) {
        if (!activityResumed || nightModeActive || voiceMicOwner != null || !isVoiceTarget(qTv)) {
            if (wakeEngine != null) wakeEngine.cancelPendingWake();
            return;
        }
        final long attempt = ++voiceSessionVersion;
        audio.stopSpeechPlayback();
        if (wakeEngine != null) wakeEngine.pauseForRecordingSync();
        vadRecordingActive = true;
        refreshWakeIndicator();
        if (isFollowUp) {
            holdBtn.setText("继续追问中（点此发送）");
        } else {
            qTv.setText("问：正在听你说...");
            aTv.setText("我在！请直接说出你的问题或指令（如：开始专注20分钟、今天有什么作业）。");
            holdBtn.setText("正在听（点此发送）");
        }

        boolean ok = audio.startAutoVadRecording(new AudioHelper.VadCallback() {
            @Override
            public void onSpeechStart() {
                if (attempt != voiceSessionVersion || !isVoiceTarget(qTv)) return;
                qTv.setText("问：听到你的声音啦，请继续说...");
            }

            @Override
            public void onLevel(double rms) {
            }

            @Override
            public void onFinished(File wavFile, boolean heardSpeech) {
                if (attempt != voiceSessionVersion || !isVoiceTarget(qTv)) return;
                vadRecordingActive = false;
                refreshWakeIndicator();
                if (!heardSpeech || wavFile == null || wavFile.length() < 4000) {
                    holdBtn.setText("按住说话提问");
                    if (!isFollowUp) {
                        qTv.setText("问：没有听到声音");
                        aTv.setText("没关系，随时再叫「" + wakeWord + "」，或按住下方按钮问我哦。");
                    }
                    if (wakeEngine != null) wakeEngine.setPausedByRecording(false);
                    if (isVoiceOverlay(qTv)) ui.postDelayed(new Runnable() { @Override public void run() {
                        if (attempt == voiceSessionVersion && isVoiceOverlay(qTv) && !vadRecordingActive) dismissVoiceOverlay();
                    } }, 1200);
                    return;
                }
                holdBtn.setText("识别并思考中...");
                qTv.setText("问：正在识别语音...");
                if (wakeEngine != null) wakeEngine.setPausedByRecording(false);
                submitVoiceQuestion(wavFile, qTv, aTv, holdBtn);
            }
        });
        if (!ok) {
            vadRecordingActive = false;
            refreshWakeIndicator();
            holdBtn.setText("按住说话提问");
            if (wakeEngine != null) wakeEngine.setPausedByRecording(false);
            if (!isFollowUp) toast("麦克风初始化失败");
        }
    }

    private void submitVoiceQuestion(final File wav, final TextView qTv, final TextView aTv, final TextView holdBtn) {
        if (!activityResumed || !isVoiceTarget(qTv)) return;
        final long generation = pageGeneration, attempt = voiceSessionVersion;
        final String profile = profileKey(), grade = gradeLevel;
        final ApiClient connection = api.snapshot(); holdBtn.setEnabled(false);
        bg.execute(new Runnable() { @Override public void run() {
            if (destroyed || attempt != voiceSessionVersion) return;
            try {
                final JSONObject res = connection.voiceAsk(wav, "general", grade);
                final JSONObject cmd = res.optJSONObject("command");
                final boolean followUp = res.optBoolean("follow_up", false);
                ui.post(new Runnable() { @Override public void run() {
                    if (!isCurrent(generation, profile) || attempt != voiceSessionVersion || !isVoiceTarget(qTv)) return;
                    lastAiQ = res.optString("transcript", "语音提问"); lastAiA = res.optString("answer_text", ""); lastAiAudioUrl = res.optString("audio_url", "");
                    holdBtn.setEnabled(true); holdBtn.setText(isVoiceOverlay(qTv) ? "再说一次" : "按住说话提问");
                    qTv.setText("问：" + lastAiQ); aTv.setText(lastAiA);
                    final String replyAudio = lastAiAudioUrl;
                    if (cmd != null) {
                        dismissVoiceOverlay(); if (petOverlayActive) exitPetStandby(); executeVoiceCommand(cmd);
                        if (!replyAudio.isEmpty() && !"play_music".equals(cmd.optString("action"))) audio.playUrl(connection.buildFullUrl(replyAudio), lastAiA, null);
                        return;
                    }
                    if (replyAudio.isEmpty()) return;
                    final boolean overlay = isVoiceOverlay(qTv);
                    AudioHelper.PlayCallback playback = new AudioHelper.PlayCallback() {
                        @Override public void onState(boolean playing, String error) {
                            if (error != null && !overlay && attempt == voiceSessionVersion && isVoiceTarget(qTv))
                                toast("播报暂时不可用，可点「再读一遍」重试");
                            if (!playing && error == null && followUp && attempt == voiceSessionVersion && isVoiceTarget(qTv)) {
                                ui.postDelayed(new Runnable() { @Override public void run() {
                                    if (activityResumed && attempt == voiceSessionVersion && isVoiceTarget(qTv) && !audio.isPlaying() && !vadRecordingActive)
                                        startHandsFreeVoiceAsk(qTv, aTv, holdBtn, true);
                                } }, 350);
                            }
                        }
                    };
                    String url = connection.buildFullUrl(replyAudio);
                    if (overlay) audio.playUrl(url, lastAiA, playback);
                    else audio.playTeacherReply(url, lastAiA, playback);
                } });
            } catch (final Exception e) {
                ui.post(new Runnable() { @Override public void run() {
                    if (!isCurrent(generation, profile) || attempt != voiceSessionVersion || !isVoiceTarget(qTv)) return;
                    holdBtn.setEnabled(true); holdBtn.setText(isVoiceOverlay(qTv) ? "再说一次" : "按住说话提问"); aTv.setText("提示：" + e.getMessage());
                } });
            }
        } });
    }

    private void executeVoiceCommand(JSONObject cmd) {
        String action = cmd.optString("action", "");
        if ("open_todo".equals(action)) {
            showTodoPage();
        } else if ("start_focus".equals(action)) {
            int mins = cmd.optInt("minutes", 20);
            showFocusPage(mins, "语音专注计时");
            focusRunning = true;
            updateDialUI();
        } else if ("open_math".equals(action)) {
            String diff = cmd.optString("difficulty", "");
            boolean useAi = cmd.optBoolean("ai", false);
            if (!diff.isEmpty()) api.setMathDifficulty(diff);
            showMathPage(cmd.optInt("count", 10), diff.isEmpty() ? api.getMathDifficulty() : diff, useAi, true);
        } else if ("open_chinese".equals(action)) {
            showChineseHub();
        } else if ("open_english".equals(action)) {
            showEnglishPage(0);
        } else if ("open_stars".equals(action)) {
            showStarsPage();
        } else if ("open_poem".equals(action)) {
            showPoemPage();
        } else if ("open_mistakes".equals(action)) {
            showMistakesPage();
        } else if ("enter_night".equals(action)) {
            enterNightMode(true);
        } else if ("open_story".equals(action)) {
            showStoryPage(cmd.optString("playlist", ""), cmd.optString("topic", ""), null);
        } else if ("open_pet".equals(action)) {
            enterPetStandby();
        } else if ("stop_music".equals(action)) {
            audio.stopPlayback();
            if (musicPlayBtn != null) musicPlayBtn.setText("播放");
        } else if ("play_music".equals(action)) {
            final String hint = cmd.optString("playlist", "");
            showMusicPage();
            bg.execute(new Runnable() {
                @Override
                public void run() {
                    try {
                        playlists = api.getMusicPlaylists();
                        int targetPl = 0;
                        if (!hint.isEmpty()) {
                            for (int i = 0; i < playlists.length(); i++) {
                                JSONObject pl = playlists.optJSONObject(i);
                                if (pl != null && pl.optString("name").contains(hint)) {
                                    targetPl = i;
                                    break;
                                }
                            }
                        }
                        final int pick = targetPl;
                        ui.post(new Runnable() {
                            @Override
                            public void run() {
                                currentPlaylistIdx = pick;
                                JSONObject pl = playlists.optJSONObject(pick);
                                JSONArray trs = pl != null ? pl.optJSONArray("tracks") : null;
                                if (trs != null && trs.length() > 0) {
                                    playTrackAt(trs, 0);
                                } else {
                                    toast("该歌单还没有音乐，请在家长后台上传 MP3");
                                }
                            }
                        });
                    } catch (Exception ignored) {
                    }
                }
            });
        }
    }

    private void askDeepSeekText(final String question, final String subject, final TextView qTv, final TextView aTv) {
        if (pendingAiTextAttempt == voiceSessionVersion && question.equals(lastAiQ)) return;
        cancelVoiceInteraction(); audio.stopSpeechPlayback();
        final long generation = pageGeneration, attempt = voiceSessionVersion;
        final String profile = profileKey(), grade = gradeLevel; final ApiClient connection = api.snapshot();
        pendingAiTextAttempt = attempt;
        lastAiQ = question; qTv.setText("问：" + question); aTv.setText("小智老师正在思考...");
        bg.execute(new Runnable() { @Override public void run() {
            if (destroyed || attempt != voiceSessionVersion) return;
            try {
                final JSONObject res = connection.chatAsk(question, subject, grade);
                ui.post(new Runnable() { @Override public void run() {
                    if (!isCurrent(generation, profile) || attempt != voiceSessionVersion || !isVoiceTarget(qTv)) return;
                    pendingAiTextAttempt = -1L;
                    lastAiA = res.optString("answer_text", ""); lastAiAudioUrl = res.optString("audio_url", "");
                    aTv.setText(lastAiA);
                    if (!lastAiAudioUrl.isEmpty()) audio.playTeacherReply(connection.buildFullUrl(lastAiAudioUrl), lastAiA, (playing, error) -> {
                        if (error != null && attempt == voiceSessionVersion && isVoiceTarget(qTv))
                            toast("播报暂时不可用，可点「再读一遍」重试");
                    });
                } });
            } catch (final Exception e) {
                ui.post(new Runnable() { @Override public void run() {
                    if (isCurrent(generation, profile) && attempt == voiceSessionVersion && isVoiceTarget(qTv)) {
                        pendingAiTextAttempt = -1L;
                        aTv.setText("提示：" + e.getMessage());
                    }
                } });
            }
        } });
    }

    interface WordLessonReady { void loaded(JSONArray items, String title, int index); }

    private void loadWordLesson(final String kind, final long sourceId, final long taskId,
            final long generation, final String profile, final WordLessonReady ready) {
        final StudyProgressStore store = ("cn".equals(kind) || "en".equals(kind)) && activeScopedProgress != null ? activeScopedProgress : progress();
        final StudyProgressStore.Session saved = store.load(kind, sourceId, taskId);
        final ApiClient connection = ("cn".equals(kind) || "en".equals(kind)) && activeScopedConnection != null ? activeScopedConnection.snapshot() : api.snapshot();
        final String grade = gradeLevel;
        bg.execute(new Runnable() {
            @Override public void run() {
                JSONArray items = null; String title = saved != null ? saved.title : ("en".equals(kind) ? "英语词卡" : "语文听写");
                String error = null;
                try {
                    if (saved != null && saved.atEnd() && sourceId <= 0) items = new JSONArray(saved.data);
                    else {
                        JSONObject result = "en".equals(kind) ? connection.getEnglishWords(sourceId, grade) : connection.getChineseDictation(sourceId, grade);
                        items = result.optJSONArray("items"); title = result.optString("title", title);
                    }
                } catch (Exception e) {
                    boolean allowOffline = !(e instanceof ApiClient.HttpError) || ((ApiClient.HttpError)e).status >= 500;
                    if (allowOffline && saved != null) { try { items = new JSONArray(saved.data); } catch (Exception ignored) { } }
                    if (items == null) error = e.getMessage();
                }
                final JSONArray loaded = items == null ? new JSONArray() : items;
                final String loadedTitle = title, failure = error;
                ui.post(new Runnable() {
                    @Override public void run() {
                        if (!isCurrent(generation, profile)) return;
                        int index = 0;
                        if (loaded.length() == 0 && saved != null) store.clear(kind, sourceId, taskId);
                        if (saved != null && saved.data.equals(loaded.toString())) index = Math.min(saved.index, loaded.length());
                        if (loaded.length() > 0) {
                            activeSession = store.save(kind, sourceId, taskId, loadedTitle, index, loaded.length(), loaded.toString(), saved != null ? saved.score : 0);
                        }
                        if (failure != null) toast("加载失败：" + failure);
                        ready.loaded(loaded, loadedTitle, index);
                    }
                });
            }
        });
    }

    // ==================== 02. ENGLISH & CHINESE PAGES ====================

    private void showEnglishPage(final long listId) {
        LanguageScreens.showEnglish(this, listId);
    }

    void showChineseHub() {
        LanguageScreens.showChineseHub(this);
    }

    void showTextbooks(Runnable onExit) {
        activeTodoId = -1; currentPage = "textbooks";
        String gradeShort = GradeProfile.shortLabel(schoolGrade);
        LinearLayout page = makeSubPage("我的教材 · " + gradeShort, "语文 / 英语", this::backFromTextbooks);
        textbookExit = onExit;
        LinearLayout body = (LinearLayout)page.getChildAt(2);
        if (schoolGrade < 1 || schoolGrade > 9) { body.addView(makeText("教材学习支持 1—9 年级语文与英语上下册。学前启蒙可继续使用基础学习与家长听写词表。", 19f, Theme.ink2(), false)); return; }
        final long generation = pageGeneration; final String profile = profileKey(), scope = connectionScope(); final ApiClient connection = api.snapshot();
        activeTextbooks = new TextbookScreens(this, connection, scope, schoolGrade, semester, new TextbookScreens.Host() {
            @Override public boolean active() { return isCurrent(generation, profile); }
            @Override public boolean sameConnection() { return !destroyed && scope.equals(connectionScope()); }
            @Override public void stopSpeech() { audio.stopSpeechPlayback(); }
            @Override public void speak(String text, String lang) { if (isCurrent(generation, profile) && !text.isEmpty()) audio.playUrl(connection.ttsUrl(text, "en".equals(lang) ? "en" : "zh"), text, null); }
            @Override public void dictation(long listId, int year, String term) { if (isCurrent(generation, profile)) { activeTodoId = -1; showTextbookDictation(listId, year, term); } }
            @Override public void englishPractice(long listId, int year, String term) { if (isCurrent(generation, profile)) { activeTodoId = -1; showTextbookEnglish(listId, year, term); } }
            @Override public void message(String message) { if (isCurrent(generation, profile)) toast(message); }
        });
        body.addView(activeTextbooks, new LinearLayout.LayoutParams(-1, -1));
    }

    private void backFromTextbooks() {
        if (activeTextbooks != null && activeTextbooks.back()) return;
        if (textbookExit != null) textbookExit.run();
        else showHome();
    }

    private StudyProgressStore textbookProgress(ApiClient connection) {
        String scope = StudyProgressStore.profileKey(connection.getBaseUrl(), connection.getChildProfileScope() + "textbook:" + GradeProfile.key(connection.getLocalSchoolGrade(), connection.getLocalSemester()), connection.getDeviceToken());
        return new StudyProgressStore(this, scope);
    }
    private boolean seedTextbookRepeat(StudyProgressStore.Session ended, ApiClient connection) {
        if (ended == null || connection == null || (!"cn".equals(ended.kind) && !"en".equals(ended.kind)) || !connection.getBaseUrl().equals(api.getBaseUrl()) || !connection.getDeviceToken().equals(api.getDeviceToken())) return false;
        textbookProgress(connection).save(ended.kind, ended.sourceId, -1, ended.title, 0, ended.total, ended.data, 0);
        return true;
    }

    private void showTextbookDictation(long listId, int year, String term) {
        if (listId <= 0 || year < 1 || year > 9 || !("first".equals(term) || "second".equals(term))) { toast("本课听写内容尚未发布"); return; }
        pendingChineseProfile = api.forLearningProfile(year, term);
        showChinesePage(listId);
    }

    private void showTextbookEnglish(long listId, int year, String term) {
        if (listId <= 0 || year < 1 || year > 9 || !("first".equals(term) || "second".equals(term))) { toast("本课英语词卡尚未发布"); return; }
        pendingEnglishProfile = api.forLearningProfile(year, term);
        showEnglishPage(listId);
    }

    void showChineseLesson(final String module) {
        LanguageScreens.showChineseLesson(this, module);
    }

    void showChinesePage(final long listId) {
        LanguageScreens.showChineseDictation(this, listId);
    }

    // ==================== 04-09. SUBJECT, MEDIA & STORY SCREENS ====================

    private void showMathPage(final int requestedCount) {
        showMathPage(requestedCount, api.getMathDifficulty(), false, false);
    }

    private void showMathOptions() {
        showMathOptions(10);
    }

    private void showMathOptions(int count) {
        currentPage = "math_options";
        LinearLayout page = makeSubPage("口算练习", gradeLabel, this::showHome);
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(16), dp(12), dp(16), dp(14));
        card.setBackground(Theme.box(this, Theme.paperCard(), Theme.rule(), .75f, 12));
        body.addView(card, new LinearLayout.LayoutParams(-1, -2));
        card.addView(makeText("这次练什么？", 22, Theme.ink(), true));

        final String[] levels = {MathPractice.EASY, MathPractice.STANDARD, MathPractice.HARD};
        final String[] difficulty = {MathPractice.normalizeDifficulty(api.getMathDifficulty())};
        final int[] questionCount = {count};
        LinearLayout levelRow = mathOptionRow(card, "难度");
        for (String level : levels) {
            TextView choice = makeHwBtn(MathPractice.difficultyLabel(level), difficulty[0].equals(level), false, null);
            levelRow.addView(choice, mathOptionSlot(76));
            choice.setOnClickListener(v -> {
                difficulty[0] = level;
                for (int i = 0; i < levels.length; i++) {
                    markMathOption((TextView) levelRow.getChildAt(i + 1), level.equals(levels[i]));
                }
            });
            markMathOption(choice, difficulty[0].equals(level));
        }

        LinearLayout countRow = mathOptionRow(card, "题量");
        for (int option : new int[]{10, 20}) {
            TextView choice = makeHwBtn(option + " 题", questionCount[0] == option, false, null);
            countRow.addView(choice, mathOptionSlot(76));
            choice.setOnClickListener(v -> {
                questionCount[0] = option;
                markMathOption((TextView) countRow.getChildAt(1), option == 10);
                markMathOption((TextView) countRow.getChildAt(2), option == 20);
            });
            markMathOption(choice, questionCount[0] == option);
        }
        Runnable returnOptions = () -> showMathOptions(questionCount[0]);
        LinearLayout actions = new LinearLayout(this);
        LinearLayout.LayoutParams actionsLp = new LinearLayout.LayoutParams(-1, dp(34));
        actionsLp.topMargin = dp(20);
        card.addView(actions, actionsLp);
        actions.addView(makeHwBtn("开始常规题", true, false,
                () -> startMathFromOptions(questionCount[0], difficulty[0], false, returnOptions)), mathOptionSlot(130));
        actions.addView(makeHwBtn("AI 出题", false, false,
                () -> startMathFromOptions(questionCount[0], difficulty[0], true, returnOptions)), mathOptionSlot(105));
        actions.addView(makeHwBtn("错题本", false, false, () -> {
            showMistakesPage();
            setPageBack(returnOptions);
        }), mathOptionSlot(100));
    }

    private LinearLayout mathOptionRow(LinearLayout card, String title) {
        LinearLayout row = new LinearLayout(this);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.addView(makeText(title, 15, Theme.ink(), true), new LinearLayout.LayoutParams(dp(55), -2));
        LinearLayout.LayoutParams rowLp = new LinearLayout.LayoutParams(-1, dp(34));
        rowLp.topMargin = dp(12);
        card.addView(row, rowLp);
        return row;
    }

    private LinearLayout.LayoutParams mathOptionSlot(int width) {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(dp(width), dp(32));
        lp.rightMargin = dp(8);
        return lp;
    }

    private void markMathOption(TextView choice, boolean selected) {
        choice.setSelected(selected);
        choice.setTextColor(selected ? Theme.onAccent() : Theme.ink());
        choice.setBackground(Theme.box(this, selected ? Theme.accent() : Theme.paperCard(), Theme.rule(), .75f, 8));
    }

    private void startMathFromOptions(int count, String difficulty, boolean aiMode, Runnable onBack) {
        api.setMathDifficulty(difficulty);
        showMathPage(count, difficulty, aiMode, false);
        setPageBack(onBack);
    }

    void showMathPage(final int requestedCount, final String requestedDifficulty,
                      final boolean aiMode, final boolean forceFresh) {
        MathScreen.show(this, requestedCount, requestedDifficulty, aiMode, forceFresh);
    }

    void showFocusPage(int minutes, String label) {
        MediaAndFocusScreens.showFocus(this, minutes, label);
    }

    private void updateDialUI() {
        MediaAndFocusScreens.updateDialUI(this);
    }

    void showMusicPage() {
        MediaAndFocusScreens.showMusic(this);
    }

    private void playTrackAt(JSONArray tracks, int idx) {
        MediaAndFocusScreens.playTrackAt(this, tracks, idx);
    }

    void showStarsPage() {
        MediaAndFocusScreens.showStars(this);
    }

    void showPoemPage() {
        PoemScreen.show(this);
    }

    void showMistakesPage() {
        activeTodoId = -1;
        MistakesScreen.showOverview(this);
    }

    void showMistakeReviewTask(long todoId) {
        activeTodoId = todoId;
        MistakesScreen.show(this, todoId);
    }

    private void showStoryPage(final String initialCat, final String autoGenTopic, final JSONObject directStory) {
        showStoryPage(initialCat, autoGenTopic, directStory, true);
    }

    private void showStoryPage(final String initialCat, final String autoGenTopic, final JSONObject directStory, final boolean autoPlayDirect) {
        StoryScreen.show(this, initialCat, autoGenTopic, directStory, autoPlayDirect);
    }

    private void selectStory(JSONObject story) {
        storyPlaybackGeneration++;
        activeStory = story; storyParaIdx = 0;
        if (story == null) return;
        StudyProgressStore.Session saved = progress().load("story", Math.max(0, story.optLong("id")), -1);
        if (saved != null && !saved.atEnd()) {
            try {
                JSONArray before = new JSONObject(saved.data).optJSONArray("paragraphs"), after = story.optJSONArray("paragraphs");
                if (before != null && after != null && before.toString().equals(after.toString())) storyParaIdx = Math.min(saved.index, after.length() - 1);
            } catch (Exception ignored) { }
        }
    }

    private void saveStoryCheckpoint() {
        if (activeStory == null || !"story".equals(currentPage)) return;
        JSONArray paragraphs = activeStory.optJSONArray("paragraphs");
        if (paragraphs == null || paragraphs.length() == 0 || storyParaIdx >= paragraphs.length()) return;
        activeSession = progress().save("story", Math.max(0, activeStory.optLong("id")), -1,
                activeStory.optString("title", "注音故事"), Math.max(0, storyParaIdx), paragraphs.length(), activeStory.toString(), 0);
    }

    private void clearStoryCheckpoint() {
        if (activeStory != null) progress().clear("story", Math.max(0, activeStory.optLong("id")), -1);
        activeSession = null;
    }

    // ==================== 10. REAL-TIME WS EVENTS, NIGHT CLOCK & EYE CARE ====================

    private void handleWsEvent(JSONObject ev) {
        String type = ev.optString("type", "");
        String msg = ev.optString("message", "");
        String ttsUrl = ev.optString("tts_url", "");

        if ("parent_message".equals(type)) {
            stopVoicePage();
            cancelVoiceInteraction(); audio.stopSpeechPlayback();
            JSONObject data = ev.optJSONObject("data");
            long msgId = data != null ? data.optLong("id", 0) : 0;
            String sender = data != null ? data.optString("sender", "爸爸妈妈") : "爸爸妈妈";
            if (nightModeActive) exitNightMode();
            if (petOverlayActive) exitPetStandby();
            audio.playChime();
            if (!ttsUrl.isEmpty()) {
                audio.playUrl(api.buildFullUrl(ttsUrl), msg, null);
            }
            showParentMessageDialog(sender, msg, msgId);
            return;
        }

        if ("device_control".equals(type)) {
            JSONObject data = ev.optJSONObject("data");
            if (data != null) applyRemoteControl(data, ttsUrl);
            return;
        }

        if ("play_story".equals(type)) {
            JSONObject storyData = ev.optJSONObject("data");
            if (storyData != null) {
                if (nightModeActive) exitNightMode();
                if (petOverlayActive) exitPetStandby();
                showStoryPage("", "", storyData);
            }
            return;
        }

        if ("todo_created".equals(type) || "todo_updated".equals(type) || "todo_deleted".equals(type)
                || "settings_updated".equals(type) || "ota_available".equals(type)) {
            syncBootstrap(false);
            if (!msg.isEmpty()) {
                toast(msg);
            }
            if (!ttsUrl.isEmpty() && !nightModeActive) {
                stopVoicePage();
                audio.playUrl(api.buildFullUrl(ttsUrl), msg, null);
            }
        }
    }

    private void showParentMessageDialog(final String sender, final String content, final long msgId) {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(dp(18), dp(14), dp(18), dp(8));

        TextView msgTv = makeText(content, 20f, Theme.ink(), true);
        msgTv.setLineSpacing(dp(4), 1f);
        box.addView(msgTv);

        final TextView replyStatus = makeText("可以按住下方按钮，直接语音回复" + sender + "哦！", 14f, Theme.ink2(), false);
        replyStatus.setPadding(0, dp(10), 0, dp(10));
        box.addView(replyStatus);

        final TextView holdReply = makeHwBtn("按住语音回复" + sender, true, false, null);
        holdReply.setOnTouchListener(new View.OnTouchListener() {
            @Override
            public boolean onTouch(View v, MotionEvent ev) {
                if (voiceMicOwner != null) return true;
                if (ev.getAction() == MotionEvent.ACTION_DOWN) {
                    if (wakeEngine != null) wakeEngine.pauseForRecordingSync();
                    if (audio.startRecording()) {
                        holdReply.setText("正在录音，松手发送...");
                    } else {
                        if (wakeEngine != null) wakeEngine.setPausedByRecording(false);
                    }
                    return true;
                } else if (ev.getAction() == MotionEvent.ACTION_UP || ev.getAction() == MotionEvent.ACTION_CANCEL) {
                    holdReply.setText("正在发送给" + sender + "...");
                    final File wav = audio.stopRecording();
                    if (wakeEngine != null) wakeEngine.setPausedByRecording(false);
                    bg.execute(new Runnable() {
                        @Override
                        public void run() {
                            try {
                                final JSONObject res = api.replyParentMessage(wav, msgId);
                                ui.post(new Runnable() {
                                    @Override
                                    public void run() {
                                        holdReply.setText("已发送语音回复 ✓");
                                        replyStatus.setText("你的回复：「" + res.optString("reply_text") + "」已发给" + sender + "！");
                                        audio.playChime();
                                    }
                                });
                            } catch (final Exception e) {
                                ui.post(new Runnable() {
                                    @Override
                                    public void run() {
                                        holdReply.setText("按住语音回复" + sender);
                                        replyStatus.setText("发送失败：" + e.getMessage());
                                    }
                                });
                            }
                        }
                    });
                    return true;
                }
                return false;
            }
        });
        box.addView(holdReply, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(44)));

        new AlertDialog.Builder(this)
                .setTitle("来自" + sender + "的留言")
                .setView(box)
                .setPositiveButton("知道啦", null)
                .show();
    }

    private void enterPetStandby() {
        if (petOverlay == null || deskPetView == null || nightModeActive) return;
        if (celebrationOverlay != null) celebrationOverlay.dismiss();
        stopVoicePage();
        cancelVoiceInteraction(); audio.stopSpeechPlayback();
        if (storyAutoReading) { storyAutoReading = false; storyPlaybackGeneration++; if (activeStoryPlayButton != null) activeStoryPlayButton.setText("继续朗读"); }
        petOverlayActive = true;
        int total = todos.length(), done = 0;
        for (int i = 0; i < total; i++) {
            JSONObject t = todos.optJSONObject(i);
            if (t != null && "done".equals(t.optString("status"))) done++;
        }
        deskPetView.setPetKind(petKind);
        deskPetView.startAnim(done, total, starsTotal);
        petOverlay.refreshPose();
        updateClockText();
        root.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        petOverlay.setVisibility(View.VISIBLE);
        petOverlay.bringToFront();
    }

    void exitPetStandby() {
        if (petOverlay == null) return;
        petOverlayActive = false;
        lastUserTouchMs = System.currentTimeMillis();
        if (deskPetView != null) deskPetView.stopAnim();
        audio.stopSpeechPlayback();
        petOverlay.setVisibility(View.GONE);
        root.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);
        bindHome();
    }

    private void showPetPicker() {
        final String[] kinds = {"cat", "dog", "bunny"};
        final String[] names = {"小橘", "豆包", "棉棉"};
        int selected = "dog".equals(petKind) ? 1 : ("bunny".equals(petKind) ? 2 : 0);
        new AlertDialog.Builder(this).setTitle("换伙伴")
                .setSingleChoiceItems(names, selected, (dialog, which) -> {
                    choosePet(kinds[which]);
                    dialog.dismiss();
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private void applyPreferredBrightness() {
        if (nightModeActive) return;
        int pct = api != null ? api.getPreferredBrightnessPct() : -1;
        WindowManager.LayoutParams lp = getWindow().getAttributes();
        lp.screenBrightness = pct < 0
                ? WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE
                : Math.max(0.05f, Math.min(1.0f, pct / 100f));
        getWindow().setAttributes(lp);
    }

    private void showBrightnessAndVolumeDialog() {
        currentPage = "controls";
        LinearLayout page = makeSubPage("亮度与音量", "");
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(dp(20), dp(18), dp(20), dp(12));
        box.setBackground(Theme.box(this, Theme.paperCard(), Theme.rule(), .75f, 12));
        ((LinearLayout) page.getChildAt(2)).addView(box, new LinearLayout.LayoutParams(-1, -2));

        int curBright = api.getPreferredBrightnessPct();
        final TextView bLabel = makeText(curBright < 0 ? "屏幕亮度：跟随系统" : ("屏幕亮度：" + curBright + "%"), 15f, Theme.ink(), true);
        box.addView(bLabel);

        final SeekBar bBar = new SeekBar(this);
        bBar.setMax(95);
        bBar.setProgress(curBright < 0 ? 65 : Math.max(0, Math.min(95, curBright - 5)));
        bBar.setOnSeekBarChangeListener(new SeekBar.OnSeekBarChangeListener() {
            @Override public void onProgressChanged(SeekBar seekBar, int progress, boolean fromUser) {
                if (!fromUser) return;
                int pct = progress + 5;
                api.setPreferredBrightnessPct(pct);
                bLabel.setText("屏幕亮度：" + pct + "%");
                applyPreferredBrightness();
            }
            @Override public void onStartTrackingTouch(SeekBar seekBar) {}
            @Override public void onStopTrackingTouch(SeekBar seekBar) {}
        });
        LinearLayout.LayoutParams blp = new LinearLayout.LayoutParams(-1, -2);
        blp.topMargin = dp(6); blp.bottomMargin = dp(10);
        box.addView(bBar, blp);

        final android.media.AudioManager am = (android.media.AudioManager) getSystemService(AUDIO_SERVICE);
        final int maxVol = am != null ? Math.max(1, am.getStreamMaxVolume(android.media.AudioManager.STREAM_MUSIC)) : 15;
        final int curVol = am != null ? am.getStreamVolume(android.media.AudioManager.STREAM_MUSIC) : 8;
        final TextView vLabel = makeText("媒体音量：" + (int) Math.round(curVol * 100.0 / maxVol) + "%", 15f, Theme.ink(), true);
        LinearLayout.LayoutParams vllp = new LinearLayout.LayoutParams(-1, -2);
        vllp.topMargin = dp(4);
        box.addView(vLabel, vllp);

        SeekBar vBar = new SeekBar(this);
        vBar.setMax(maxVol);
        vBar.setProgress(curVol);
        vBar.setOnSeekBarChangeListener(new SeekBar.OnSeekBarChangeListener() {
            @Override public void onProgressChanged(SeekBar seekBar, int progress, boolean fromUser) {
                if (!fromUser || am == null) return;
                try { am.setStreamVolume(android.media.AudioManager.STREAM_MUSIC, progress, 0); } catch (Exception ignored) { }
                vLabel.setText("媒体音量：" + (int) Math.round(progress * 100.0 / maxVol) + "%");
            }
            @Override public void onStartTrackingTouch(SeekBar seekBar) {}
            @Override public void onStopTrackingTouch(SeekBar seekBar) {}
        });
        LinearLayout.LayoutParams vblp = new LinearLayout.LayoutParams(-1, -2);
        vblp.topMargin = dp(6);
        box.addView(vBar, vblp);

        LinearLayout actions = makeBtnBar();
        actions.addView(makeHwBtn("恢复系统自动亮度", false, false, () -> {
            api.setPreferredBrightnessPct(-1);
            applyPreferredBrightness();
            bLabel.setText("屏幕亮度：跟随系统");
        }), btnLp(true));
        actions.addView(makeHwBtn("完成", true, false, this::onBackPressed), btnLp(false));
        box.addView(actions);
    }

    private void enterNightMode(boolean manual) {
        stopVoicePage();
        dismissVoiceOverlay(); cancelVoiceInteraction();
        if (nightOverlay == null) return;
        if (celebrationOverlay != null) celebrationOverlay.dismiss();
        if (petOverlayActive) exitPetStandby();
        nightModeActive = true;
        activeStudySeconds = 0;
        if (wakeEngine != null) wakeEngine.setPausedByLifecycle(true);
        audio.stopPlayback();
        updateClockText();
        root.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        nightOverlay.setVisibility(View.VISIBLE);
        nightOverlay.bringToFront();
        WindowManager.LayoutParams lp = getWindow().getAttributes();
        lp.screenBrightness = 0.03f;
        getWindow().setAttributes(lp);
    }

    private void exitNightMode() {
        if (nightOverlay == null) return;
        nightModeActive = false;
        nightWakeSuppressedUntilMs = System.currentTimeMillis() + 2 * 60 * 1000L;
        nightOverlay.setVisibility(View.GONE);
        root.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);
        applyPreferredBrightness();
        if (wakeEngine != null) wakeEngine.setPausedByLifecycle(false);
    }

    private void checkNightSchedule() {
        if (!nightModeEnabled) return;
        boolean inNight = isWithinNightWindow(nightModeStart, nightModeEnd);
        if (inNight && !nightModeActive && System.currentTimeMillis() >= nightWakeSuppressedUntilMs) {
            enterNightMode(false);
        } else if (!inNight && nightModeActive && System.currentTimeMillis() >= nightWakeSuppressedUntilMs) {
            // Auto-wake in the morning
            exitNightMode();
        }
    }

    private static boolean isWithinNightWindow(String startHm, String endHm) {
        try {
            int startM = parseHmMinutes(startHm, 21 * 60 + 30);
            int endM = parseHmMinutes(endHm, 6 * 60 + 30);
            java.util.Calendar cal = java.util.Calendar.getInstance();
            int nowM = cal.get(java.util.Calendar.HOUR_OF_DAY) * 60 + cal.get(java.util.Calendar.MINUTE);
            if (startM <= endM) {
                return nowM >= startM && nowM < endM;
            }
            return nowM >= startM || nowM < endM;
        } catch (Exception e) {
            return false;
        }
    }

    private static int parseHmMinutes(String hm, int fallback) {
        if (hm == null || !hm.contains(":")) return fallback;
        String[] p = hm.trim().split(":");
        return Integer.parseInt(p[0]) * 60 + Integer.parseInt(p[1]);
    }

    private void showEyeCareDialog() {
        stopVoicePage();
        cancelVoiceInteraction();
        String spoken = "已经认真学习 " + eyeCareMinutes + " 分钟啦，站起来看看窗外远方 20 秒，保护明亮的小眼睛哦！";
        audio.playChime();
        audio.playUrl(api.ttsUrl(spoken, "zh"), null);
        new AlertDialog.Builder(this)
                .setTitle("护眼小休息")
                .setMessage("已经连续学习 " + eyeCareMinutes + " 分钟啦！\n请抬头看看窗外远处 20 秒，眨眨眼睛放松一下吧。")
                .setPositiveButton("眼睛休息好啦", null)
                .show();
    }

    // ==================== OTA & PARENT SETTINGS ====================

    private int getLocalVersionCode() {
        return SettingsAndOtaController.getLocalVersionCode(this);
    }

    private void openParentGate() {
        stopVoicePage();
        SettingsAndOtaController.openParentGate(this);
    }

    // ==================== SYNC ====================

    private PetSelectionStore petChoice() {
        String scope = connectionScope();
        if (petSelection == null || !scope.equals(petSelectionScope)) {
            petSelectionScope = scope; petSelection = new PetSelectionStore(this, scope);
        }
        return petSelection;
    }
    String currentPetKind() { return petKind; }

    private void choosePet(String kind) {
        if (!petChoice().choose(kind)) { if (deskPetView != null) deskPetView.setPetKind(petKind); toast("伙伴暂未保存，请再试一次"); return; }
        petMutationVersion++; petAcknowledgedVersion = -1;
        petKind = petChoice().kind(kind);
        if (deskPetView != null) deskPetView.setPetKind(petKind);
        bindHome(); updateClockText(); syncPetChoice();
    }
    private void syncPetChoice() {
        final PetSelectionStore choice = petChoice();
        if (destroyed || petSyncInFlight || !choice.pending()) return;
        final String scope = connectionScope(), desired = choice.kind(petKind);
        final long mutation = petMutationVersion; final ApiClient connection = api.snapshot(); petSyncInFlight = true;
        bg.execute(new Runnable() { @Override public void run() {
            boolean accepted = false;
            try { accepted = desired.equals(connection.setDevicePet(desired).optString("pet_kind")); } catch (Exception ignored) { }
            final boolean success = accepted;
            ui.post(new Runnable() { @Override public void run() {
                petSyncInFlight = false;
                if (destroyed || !scope.equals(connectionScope())) return;
                if (success && mutation == petMutationVersion && desired.equals(choice.kind(petKind))) {
                    petAcknowledgedVersion = mutation; petAckScope = scope; syncBootstrap(false);
                } else if (success && mutation != petMutationVersion) syncPetChoice();
            } });
        } });
    }
    private void reconcilePetBootstrap(JSONObject b, long requestedMutation, boolean acknowledgedAtRequest) {
        if (requestedMutation != petMutationVersion) return;
        PetSelectionStore choice = petChoice();
        if (!choice.pending() || acknowledgedAtRequest) {
            petKind = choice.reconcile(b.optString("pet_kind", ""));
            if (deskPetView != null) deskPetView.setPetKind(petKind);
            bindHome(); updateClockText();
        }
        if (choice.pending()) syncPetChoice();
    }

    private boolean hasPendingTodoUpdate(String profile) {
        for (String key : pendingTodoUpdates) if (key.startsWith(profile + ":")) return true;
        return false;
    }

    private void applyBootstrapSettings(JSONObject b) {
        if (b.has("profile_id") || b.has("profile_name")) {
            long pid = b.optLong("profile_id", api.getChildProfileId());
            String pname = b.optString("profile_name", api.getChildProfileName()).trim();
            childProfileName = pname;
            api.setChildProfile(pid, pname);
        }
        int nextGrade = b.has("school_grade") ? b.optInt("school_grade", schoolGrade)
                : GradeProfile.fromLegacy(b.optString("grade_level", gradeLevel), b.optString("grade_label", gradeLabel));
        schoolGrade = GradeProfile.normalizeGrade(nextGrade);
        semester = GradeProfile.normalizeSemester(b.optString("semester", semester));
        gradeLevel = GradeProfile.legacyLevel(schoolGrade); gradeLabel = GradeProfile.label(schoolGrade, semester);
        api.setLearningProfile(schoolGrade, semester);
        String newWord = b.optString("wake_word", wakeWord), newPinyin = b.optString("wake_word_pinyin", wakeWordPinyin);
        boolean enabled = b.optBoolean("wake_word_enabled", wakeWordEnabled);
        boolean wakeChanged = !newWord.equals(wakeWord) || !newPinyin.equals(wakeWordPinyin) || enabled != wakeWordEnabled;
        wakeWord = newWord; wakeWordPinyin = newPinyin; wakeWordEnabled = enabled;
        musicRequireTodos = b.optBoolean("music_require_todos", musicRequireTodos);
        musicPlaylistCount = b.optInt("music_playlists", musicPlaylistCount);
        unreviewedMistakes = b.optInt("unreviewed_mistakes", unreviewedMistakes);
        remoteOtaCode = b.optInt("ota_version_code", remoteOtaCode); remoteOtaName = b.optString("ota_version_name", remoteOtaName);
        nightModeEnabled = b.optBoolean("night_mode_enabled", nightModeEnabled);
        String start = b.optString("night_mode_start", ""), end = b.optString("night_mode_end", "");
        if (!start.isEmpty()) nightModeStart = start; if (!end.isEmpty()) nightModeEnd = end;
        try { eyeCareMinutes = Integer.parseInt(b.optString("eye_care_minutes", String.valueOf(eyeCareMinutes))); } catch (Exception ignored) { }
        try { petIdleSeconds = Integer.parseInt(b.optString("pet_idle_seconds", String.valueOf(petIdleSeconds))); } catch (Exception ignored) { }
        petKind = petChoice().kind(b.optString("pet_kind", petKind));
        if (deskPetView != null) deskPetView.setPetKind(petKind);
        if (wakeChanged && wakeEngine != null) wakeEngine.configureAndStart(wakeWord, wakeWordPinyin, wakeWordEnabled);
    }

    private void restoreOfflineState(boolean settings) {
        try {
            OfflineTodoStore local = offline(); long at = local.now();
            JSONObject b = local.bootstrap(at);
            if (settings) applyBootstrapSettings(b);
            todos = local.todos(at);
            starsTotal = b.optInt("stars_total", starsTotal); streakDays = b.optInt("streak_days", streakDays);
            displayedTodoDate = OfflineTodoStore.day(at);
        } catch (Exception e) { displayedTodoDate = OfflineTodoStore.day(System.currentTimeMillis()); }
    }

    private int queuedCompletionCount() {
        try { return offline().entries().size(); } catch (Exception e) { return 0; }
    }

    private boolean hasTodayCache() {
        try {
            OfflineTodoStore local = offline(); JSONObject b = local.bootstrap(local.now());
            return OfflineTodoStore.day(local.now()).equals(b.optString("date")) && b.optJSONArray("todos") != null;
        } catch (Exception e) { return false; }
    }

    private String syncSummary() {
        try {
            ArrayList<OfflineTodoStore.Entry> entries = offline().entries(); int blocked = 0;
            for (OfflineTodoStore.Entry entry : entries) if (entry.blocked) blocked++;
            if (blocked > 0) return entries.size() + " 项未同步 · " + blocked + " 项需处理";
            if (!entries.isEmpty()) return entries.size() + " 项待同步";
            return serverOnline ? "已同步 · 向下滑查看更多" : "离线 · 使用本机清单";
        } catch (Exception e) { return "本机同步记录需检查"; }
    }

    private void showTodoSyncStatus() {
        currentPage = "sync";
        LinearLayout page = makeSubPage("打卡同步", "");
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        LinearLayout summary = new LinearLayout(this);
        summary.setGravity(Gravity.CENTER_VERTICAL);
        TextView info = makeText("", 17, Theme.ok(), true);
        summary.addView(info, new LinearLayout.LayoutParams(0, -2, 1));
        summary.addView(makeHwBtn("立即同步", true, false, () -> {
            syncBootstrap(true);
            flushPendingCompletions(true);
        }), new LinearLayout.LayoutParams(dp(106), dp(32)));
        body.addView(summary, new LinearLayout.LayoutParams(-1, dp(36)));
        ScrollView scroll = new ScrollView(this);
        LinearLayout rows = new LinearLayout(this);
        rows.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(rows);
        body.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1));
        body.addView(makeHwBtn("家长设置", false, false, this::openParentGate),
                new LinearLayout.LayoutParams(dp(106), dp(32)));
        activeSyncStatus = () -> {
            info.setText(syncSummary());
            rows.removeAllViews();
            try {
                ArrayList<OfflineTodoStore.Entry> entries = offline().entries();
                if (entries.isEmpty()) {
                    TextView empty = makeText(serverOnline ? "打卡已同步至家长后台。" : "恢复网络后会自动补传在音箱上记录的打卡。", 15, Theme.ink2(), false);
                    empty.setPadding(dp(11), dp(11), dp(11), dp(11));
                    rows.addView(empty);
                }
                for (OfflineTodoStore.Entry entry : entries) {
                    TextView row = makeHwBtn(entry.title + "  ·  " + entry.date + (entry.blocked ? "  ·  需处理" : "  ·  待同步"),
                            false, false, () -> showTodoSyncEntry(entry));
                    row.setGravity(Gravity.CENTER_VERTICAL);
                    row.setPadding(dp(12), 0, dp(12), 0);
                    LinearLayout.LayoutParams slot = new LinearLayout.LayoutParams(-1, dp(45));
                    slot.topMargin = dp(6);
                    rows.addView(row, slot);
                }
            } catch (Exception e) {
                rows.addView(makeText("本机同步记录无法读取，请检查存储空间。", 15, Theme.ink2(), false));
            }
        };
        activeSyncStatus.run();
    }

    private void showTodoSyncEntry(final OfflineTodoStore.Entry entry) {
        AlertDialog.Builder dialog = new AlertDialog.Builder(this).setTitle(entry.title)
                .setMessage("作业日期：" + entry.date + "\n完成时间：" + entry.completedAt.replace('T', ' ')
                        + "\n" + (entry.error.isEmpty() ? "正在等待连接家长后台。" : entry.error))
                .setPositiveButton("重试同步", new DialogInterface.OnClickListener() {
                    @Override public void onClick(DialogInterface d, int which) { syncBootstrap(true); flushPendingCompletions(true); }
                }).setNegativeButton("关闭", null);
        if (entry.blocked) dialog.setNeutralButton("移除本机记录", new DialogInterface.OnClickListener() {
            @Override public void onClick(DialogInterface d, int which) {
                new AlertDialog.Builder(MainActivity.this).setTitle("移除这条待同步记录？")
                        .setMessage("请先核对家长后台。移除后，这条本机打卡将不再自动上传。")
                        .setNegativeButton("保留", null).setPositiveButton("确认移除", new DialogInterface.OnClickListener() {
                            @Override public void onClick(DialogInterface d, int which) {
                                final OfflineTodoStore local = offline(); final String scope = connectionScope();
                                completionWorker.execute(new Runnable() { @Override public void run() {
                                    try {
                                        local.discard(entry);
                                        ui.post(new Runnable() { @Override public void run() {
                                            if (destroyed || !scope.equals(connectionScope())) return;
                                            restoreOfflineState(false); refreshHomeIndicators(); syncBootstrap(false);
                                        } });
                                    } catch (Exception e) { ui.post(new Runnable() { @Override public void run() { if (!destroyed) toast("本机记录未移除，请重试"); } }); }
                                } });
                            }
                        }).show();
            }
        });
        dialog.show();
    }

    private void watchNetwork() {
        try {
            connectivity = (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
            networkCallback = new ConnectivityManager.NetworkCallback() {
                @Override public void onAvailable(Network network) {
                    ui.post(new Runnable() { @Override public void run() {
                        if (!destroyed) { syncBootstrap(false); flushPendingCompletions(true); }
                    } });
                }
            };
            if (connectivity != null) connectivity.registerDefaultNetworkCallback(networkCallback);
        } catch (Exception ignored) { }
    }

    private int currentVolumePct() {
        try {
            android.media.AudioManager am = (android.media.AudioManager) getSystemService(AUDIO_SERVICE);
            if (am == null) return -1;
            int max = am.getStreamMaxVolume(android.media.AudioManager.STREAM_MUSIC);
            int cur = am.getStreamVolume(android.media.AudioManager.STREAM_MUSIC);
            if (max <= 0) return -1;
            return Math.max(0, Math.min(100, (int) Math.round(cur * 100.0 / max)));
        } catch (Exception ignored) {
            return -1;
        }
    }

    private void applyRemoteControl(JSONObject data, String ttsUrl) {
        String action = data.optString("action", "");
        DeviceDiagnostics.log("CTRL", "remote action=" + action);
        if ("volume".equals(action)) {
            int pct = Math.max(0, Math.min(100, data.optInt("volume", 60)));
            try {
                android.media.AudioManager am = (android.media.AudioManager) getSystemService(AUDIO_SERVICE);
                if (am != null) {
                    int max = am.getStreamMaxVolume(android.media.AudioManager.STREAM_MUSIC);
                    int target = (int) Math.round(max * pct / 100.0);
                    am.setStreamVolume(android.media.AudioManager.STREAM_MUSIC, target, 0);
                }
            } catch (Exception ignored) { }
            toast("家长已将音量调整为 " + pct + "%");
            syncBootstrap(false);
        } else if ("brightness".equals(action)) {
            int pct = data.optInt("brightness", -1);
            api.setPreferredBrightnessPct(pct);
            if (!nightModeActive) applyPreferredBrightness();
            toast(pct < 0 ? "家长已将屏幕亮度恢复为系统自动" : ("家长已将屏幕亮度调整为 " + Math.max(5, Math.min(100, pct)) + "%"));
        } else if ("night_mode".equals(action)) {
            boolean en = data.optBoolean("enabled", true);
            if (en) {
                if (petOverlayActive) exitPetStandby();
                enterNightMode(true);
            } else {
                exitNightMode();
            }
            syncBootstrap(false);
        } else if ("stop_audio".equals(action)) {
            stopVoicePage();
            audio.stopPlayback();
            if (musicPlayBtn != null) musicPlayBtn.setText("播放");
            toast("家长已停止当前播放");
        } else if ("navigate".equals(action)) {
            String p = data.optString("page", "home");
            if (nightModeActive && !"night".equals(p)) exitNightMode();
            if (petOverlayActive && !"pet_standby".equals(p)) exitPetStandby();
            if ("home".equals(p)) showHome();
            else if ("todo".equals(p)) showTodoPage();
            else if ("pet_standby".equals(p)) enterPetStandby();
            else if ("night".equals(p)) enterNightMode(true);
            else if ("mistakes".equals(p)) showMistakesPage();
            else if ("story".equals(p)) showStoryPage("", "", null);
            else if ("music".equals(p)) showMusicPage();
            else if ("stars".equals(p)) showStarsPage();
        } else if ("speak".equals(action) && !ttsUrl.isEmpty()) {
            stopVoicePage();
            audio.playUrl(api.buildFullUrl(ttsUrl), data.optString("text", ""), null);
        }
    }

    private void checkStudySchedules() {
        if (studySchedules == null || studySchedules.length() == 0) return;
        java.util.Calendar cal = java.util.Calendar.getInstance();
        String today = new java.text.SimpleDateFormat("yyyy-MM-dd", java.util.Locale.US).format(cal.getTime());
        String hhmm = String.format(java.util.Locale.US, "%02d:%02d", cal.get(java.util.Calendar.HOUR_OF_DAY), cal.get(java.util.Calendar.MINUTE));
        if (hhmm.equals(lastScheduleCheckMinute)) return;
        lastScheduleCheckMinute = hhmm;
        int dow = cal.get(java.util.Calendar.DAY_OF_WEEK) - 1; // 0=Sun..6=Sat
        String dowStr = String.valueOf(dow);
        for (int i = 0; i < studySchedules.length(); i++) {
            JSONObject sc = studySchedules.optJSONObject(i);
            if (sc == null || !sc.optBoolean("enabled", true)) continue;
            if (!hhmm.equals(sc.optString("time_of_day", ""))) continue;
            String days = sc.optString("weekdays", "1,2,3,4,5,6,0");
            if (!days.isEmpty() && !days.contains(dowStr)) continue;
            String key = today + ":" + sc.optLong("id") + ":" + hhmm;
            if (!firedSchedulesToday.add(key)) continue;
            final String title = sc.optString("title", "作息提醒");
            final String msg = sc.optString("message", "时间到啦，该" + title + "咯！");
            DeviceDiagnostics.log("ALARM", "triggered " + title + " @ " + hhmm);
            if (nightModeActive) exitNightMode();
            audio.playChime();
            audio.playUrl(api.ttsUrl(msg, "zh"), msg, null);
            new AlertDialog.Builder(this)
                    .setTitle("⏰ " + title)
                    .setMessage(msg)
                    .setPositiveButton("我知道啦", null)
                    .show();
            break;
        }
    }

    void syncBootstrap(final boolean notifyOnError) {
        if (destroyed) return;
        api.setRuntimeStatus(nightModeActive ? "night" : (petOverlayActive ? "pet_standby" : currentPage), petKind, currentVolumePct(), nightModeActive);
        final String scope = connectionScope();
        if (!pendingBootstraps.add(scope)) return;
        final ApiClient connection = api.snapshot(); final OfflineTodoStore local = offline();
        final long petVersion = petMutationVersion;
        final boolean petConfirmed = petAcknowledgedVersion == petVersion && scope.equals(petAckScope);
        bg.execute(new Runnable() { @Override public void run() {
            try {
                long version = local.version();
                JSONObject b = connection.getBootstrap();
                long remotePid = b.optLong("profile_id", connection.getChildProfileId());
                if (remotePid == connection.getChildProfileId()) {
                    local.cacheBootstrap(b, version, System.currentTimeMillis());
                }
                ui.post(new Runnable() { @Override public void run() {
                    pendingBootstraps.remove(scope);
                    if (destroyed || !scope.equals(connectionScope())) return;
                    serverOnline = true; String oldGrade = gradeLevel; String oldLearningProfile = profileKey();
                    long prevProfileId = api.getChildProfileId();
                    if (b.has("profile_id") || b.has("profile_name")) {
                        long nextPid = b.optLong("profile_id", prevProfileId);
                        String nextPname = b.optString("profile_name", childProfileName).trim();
                        childProfileName = nextPname;
                        api.setChildProfile(nextPid, nextPname);
                        if (nextPid != prevProfileId) {
                            try {
                                OfflineTodoStore newLocal = offline();
                                newLocal.cacheBootstrap(b, newLocal.version(), System.currentTimeMillis());
                            } catch (Exception ignored) { }
                        }
                    }
                    JSONArray scArr = b.optJSONArray("schedules");
                    if (scArr != null) studySchedules = scArr;
                    restoreOfflineState(true); reconcilePetBootstrap(b, petVersion, petConfirmed);
                    if (!hasPendingTodoUpdate(profileKey())) {
                        Set<Long> pending = new HashSet<>();
                        for (int i = 0; i < todos.length(); i++) {
                            JSONObject item = todos.optJSONObject(i);
                            if (item != null && !"done".equals(item.optString("status"))) pending.add(item.optLong("id"));
                        }
                        progress().retainPendingTasks(pending);
                    }
                    if (!oldLearningProfile.equals(profileKey())) {
                        activeTodoId = focusTodoId = -1; focusRunning = false; focusRemainSec = 0; homeScrollY = 0; homeSection = 0;
                        if (petOverlayActive) exitPetStandby();
                        buildShell(); showHome();
                        if (nightModeActive) enterNightMode(false);
                    } else refreshHomeIndicators();
                    flushPendingCompletions(false);
                } });
            } catch (final Exception e) {
                ui.post(new Runnable() { @Override public void run() {
                    pendingBootstraps.remove(scope);
                    if (destroyed || !scope.equals(connectionScope())) return;
                    serverOnline = false; restoreOfflineState(false); refreshHomeIndicators();
                    if (notifyOnError) toast(e instanceof ApiClient.HttpError ? e.getMessage() : "暂未连上家长后台，本机清单和待同步打卡会保留。");
                } });
            }
        } });
    }

    // ==================== UI BUILDERS ====================

    LinearLayout makeSubPage(String title, String meta) {
        Runnable goBack = this::showHome;
        if (currentPage.equals(renderedPage) && pageBack != null) goBack = pageBack;
        else if ("todo".equals(renderedPage) && !"finish".equals(currentPage)) goBack = this::showTodoPage;
        return makeSubPage(title, meta, goBack);
    }

    void setPageBack(Runnable goBack) {
        pageBack = goBack;
    }

    Runnable pageBack() { return pageBack; }

    LinearLayout makeSubPage(String title, String meta, Runnable goBack) {
        beginPage();
        setPageBack(goBack);
        stage.removeAllViews();
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);

        page.setPadding(dp(16), dp(10), dp(16), dp(8));
        page.setBackgroundColor(Theme.paper());

        LinearLayout head = new LinearLayout(this);
        head.setGravity(Gravity.CENTER_VERTICAL);
        TextView back = makeHwBtn("‹ 返回", false, false, this::onBackPressed);
        head.addView(back, new LinearLayout.LayoutParams(dp(68), dp(32)));

        TextView t = makeText(title, 23f, Theme.ink(), true);
        t.setSingleLine(true);
        t.setEllipsize(TextUtils.TruncateAt.END);
        LinearLayout.LayoutParams titleLp = new LinearLayout.LayoutParams(0, -2, 1f);
        titleLp.leftMargin = dp(12);
        head.addView(t, titleLp);

        TextView m = makeText(meta, 12f, Theme.ink2(), false);
        m.setSingleLine(true);
        m.setEllipsize(TextUtils.TruncateAt.END);
        m.setMaxWidth(dp(130));
        head.addView(m);
        page.addView(head, new LinearLayout.LayoutParams(-1, dp(34)));
        page.addView(new View(this), new LinearLayout.LayoutParams(-1, dp(8)));

        LinearLayout body = new LinearLayout(this);
        body.setOrientation(LinearLayout.VERTICAL);
        page.addView(body, new LinearLayout.LayoutParams(-1, 0, 1f));

        stage.addView(page, new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        return page;
    }

    LinearLayout makeBtnBar() {
        LinearLayout bar = new LinearLayout(this);
        bar.setOrientation(LinearLayout.HORIZONTAL);
        bar.setPadding(0, dp(6), 0, 0);
        return bar;
    }

    TextView makeHwBtn(String text, boolean primary, boolean dark, final Runnable onClick) {
        int bgCol = primary ? Theme.accent() : (dark ? Theme.ink() : Theme.paperCard());
        int fgCol = (primary || dark) ? 0xFFFCF9F2 : Theme.ink();
        int border = primary ? Theme.accent() : (dark ? Theme.ink() : Theme.rule());
        TextView btn = makeText(text, 15.5f, fgCol, true);
        btn.setGravity(Gravity.CENTER);
        btn.setBackground(new RippleDrawable(ColorStateList.valueOf(Theme.ripple()),
                Theme.box(this, bgCol, border, .75f, 8), Theme.box(this, -1, 0, 0, 8)));
        if (onClick != null) {
            btn.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) { onClick.run(); }
            });
        }
        return btn;
    }

    LinearLayout.LayoutParams btnLp(boolean first) {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, dp(44), 1f);
        if (!first) lp.leftMargin = dp(8);
        return lp;
    }

    TextView makeText(String s, float sp, int color, boolean bold) {
        TextView tv = new TextView(this);
        tv.setText(s);
        tv.setTextSize(sp);
        tv.setTextColor(color);
        if (bold) tv.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
        return tv;
    }

    View hairlineH() {
        View v = new View(this);
        v.setBackgroundColor(Theme.rule());
        v.setLayoutParams(new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, Math.max(1, dp(0.75f))));
        return v;
    }

    View hairlineV() {
        View v = new View(this);
        v.setBackgroundColor(Theme.rule());
        v.setLayoutParams(new LinearLayout.LayoutParams(Math.max(1, dp(0.75f)), ViewGroup.LayoutParams.MATCH_PARENT));
        return v;
    }

    int dp(float v) {
        return Theme.dp(this, v);
    }

    void toast(String msg) {
        Toast.makeText(this, msg, Toast.LENGTH_SHORT).show();
    }

    private static JSONObject parseJsonQuiet(String s) {
        try {
            return new JSONObject(s);
        } catch (Exception e) {
            return new JSONObject();
        }
    }

    // ==================== PACKAGE BRIDGES FOR EXTRACTED SCREENS ====================
    // Keeps test-extracted private methods intact on MainActivity while sharing them with screens.

    boolean isPageCurrent(long generation, String profile) { return isCurrent(generation, profile); }
    String currentProfileKey() { return profileKey(); }
    StudyProgressStore currentProgress() { return progress(); }
    void saveLessonCheckpoint(int index, int score) { saveCheckpoint(index, score); }
    void loadWordLessonAsync(String kind, long sourceId, long taskId, long generation, String profile, WordLessonReady ready) {
        loadWordLesson(kind, sourceId, taskId, generation, profile, ready);
    }
    StudyProgressStore getTextbookProgress(ApiClient connection) { return textbookProgress(connection); }
    void selectStoryItem(JSONObject story) { selectStory(story); }
    void saveStoryProgress() { saveStoryCheckpoint(); }
    void clearStoryProgress() { clearStoryCheckpoint(); }
    void restoreOfflineCache(boolean settings) { restoreOfflineState(settings); }
    void flushCompletions(boolean force) { flushPendingCompletions(force); }
}
