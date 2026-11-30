#!/usr/bin/env python3
"""Run production checkpoint and task-completion code with deterministic host fakes.

No device, backend writes, or microphone access. Actual method bodies are extracted
from MainActivity so the retry, profile and delayed-navigation checks exercise the
shipping logic rather than a separate implementation.
"""
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / 'android/build/learning-checks'
SRC = BUILD / 'src'
JAR = ROOT / 'android/build/test-lib/json-20240303.jar'

SOURCES = {
'android/content/SharedPreferences.java': r'''
package android.content;
import java.util.*;
public interface SharedPreferences {
 String getString(String k,String d);int getInt(String k,int d);long getLong(String k,long d);
 boolean getBoolean(String k,boolean d);Set<String> getStringSet(String k,Set<String>d);Editor edit();
 interface Editor {
  Editor putString(String k,String v);Editor putInt(String k,int v);Editor putLong(String k,long v);
  Editor putBoolean(String k,boolean v);Editor putStringSet(String k,Set<String>v);Editor remove(String k);void apply();boolean commit();
 }
}
''',
'android/content/Context.java': r'''
package android.content;
import java.util.*;
public class Context {
 public static final int MODE_PRIVATE=0;
 private static final Map<String,SharedPreferences> stores=new HashMap<>();
 public synchronized SharedPreferences getSharedPreferences(String name,int mode){return stores.computeIfAbsent(name,k->new Memory());}
 public static class Memory implements SharedPreferences {
  final Map<String,Object> data=new HashMap<>(); public boolean failNextCommit;
  public synchronized String getString(String k,String d){return (String)data.getOrDefault(k,d);}
  public synchronized int getInt(String k,int d){return (Integer)data.getOrDefault(k,d);}
  public synchronized long getLong(String k,long d){return (Long)data.getOrDefault(k,d);}
  public synchronized boolean getBoolean(String k,boolean d){return (Boolean)data.getOrDefault(k,d);}
  @SuppressWarnings("unchecked") public synchronized Set<String>getStringSet(String k,Set<String>d){return new HashSet<>((Set<String>)data.getOrDefault(k,d));}
  public Editor edit(){return new Editor(){
   final Map<String,Object> put=new HashMap<>();final Set<String>remove=new HashSet<>();
   public Editor putString(String k,String v){put.put(k,v);return this;}
   public Editor putInt(String k,int v){put.put(k,v);return this;}
   public Editor putLong(String k,long v){put.put(k,v);return this;}
   public Editor putBoolean(String k,boolean v){put.put(k,v);return this;}
   public Editor putStringSet(String k,Set<String>v){put.put(k,new HashSet<>(v));return this;}
   public Editor remove(String k){remove.add(k);return this;}
   public void apply(){commit();}
   public boolean commit(){synchronized(Memory.this){if(failNextCommit){failNextCommit=false;return false;}for(String k:remove)data.remove(k);data.putAll(put);return true;}}
  };}
 }
}
''',
'com/lx04/study/MistakesScreen.java': r'''
package com.lx04.study;
public class MistakesScreen {static long todoId;static void showOverview(FlowChecks a){show(a, -1);}
 static void show(FlowChecks a,long id){todoId=id;}}
''',
'com/lx04/study/FlowChecks.java': r'''
package com.lx04.study;
import android.content.*;
import org.json.*;
import java.util.*;
import java.util.concurrent.Executor;

public class FlowChecks extends Context {
 static int assertions,instances;
 static void check(boolean value,String message){assertions++;if(!value)throw new AssertionError(message);}
 static class View {static final int GONE=8,VISIBLE=0;void setVisibility(int value){}}
 static class TextView {String value="";int visibility;void setText(String t){value=t;}void setVisibility(int v){visibility=v;}}
 static class Audio {int stops,completionSounds;void stopPlayback(){stops++;}void stopSpeechPlayback(){stops++;}void playTaskComplete(){completionSounds++;}}
 static class Overlay {
  String title="",detail="";boolean visible,resolved;int shows,earned;
  void celebrateTask(String a,String b){title=a;detail=b;visible=true;resolved=false;earned=0;shows++;}
  void settleTask(boolean done,int stars){if(visible&&!resolved){resolved=true;earned=done?Math.max(0,stars):0;}}
  void dismiss(){visible=false;}
 }
 static class Queue implements Executor {final ArrayDeque<Runnable>work=new ArrayDeque<>();public void execute(Runnable r){work.add(r);}void runAll(){while(!work.isEmpty())work.remove().run();}}
 static class UI {
  long now;final ArrayDeque<Runnable>ready=new ArrayDeque<>();final Map<Runnable,Long>later=new LinkedHashMap<>();
  void post(Runnable r){ready.add(r);}void postDelayed(Runnable r,long ms){later.put(r,now+ms);}void removeCallbacks(Runnable r){later.remove(r);}
  void drain(){while(!ready.isEmpty())ready.remove().run();}
  void advance(long ms){now+=ms;boolean again;do{again=false;for(Map.Entry<Runnable,Long>e:new ArrayList<>(later.entrySet()))if(e.getValue()<=now){later.remove(e.getKey());e.getKey().run();again=true;}drain();}while(again);}
 }
 static class Backend {
  boolean failNext,commitThenFail,wordsFail;int calls,awards,wordsCalls,wordsStatus,reviewCalls,notebookCalls;boolean done;ArrayList<String>requests=new ArrayList<>();
  JSONArray words=new JSONArray().put(new JSONObject().put("word","cat")).put(new JSONObject().put("word","dog"));
 }
 static class FakeApi extends ApiClient {
  Backend backend;String base,token;
  FakeApi(Context c,Backend b,String base,String token){super(c);this.backend=b;this.base=base;this.token=token;}
  @Override public String getBaseUrl(){return base;}@Override public String getDeviceToken(){return token;}
  @Override public ApiClient snapshot(){return new FakeApi(new Context(),backend,base,token);}
  @Override public JSONObject completeTodo(OfflineTodoStore.Entry entry)throws Exception{
   backend.calls++;backend.requests.add(entry.requestId);
   if(backend.failNext){backend.failNext=false;throw new java.io.IOException("offline");}
   int earned=backend.done?0:1;backend.done=true;backend.awards+=earned;
   if(backend.commitThenFail){backend.commitThenFail=false;throw new java.io.IOException("reply lost");}
   JSONObject todo=new JSONObject().put("id",entry.todoId).put("status","done").put("title",entry.title).put("task_date",entry.date).put("completed_at","20:30");
   return new JSONObject().put("status","done").put("todo",todo).put("stars_earned",earned).put("stars_total",12+backend.awards);
  }
  @Override public JSONObject getEnglishWords(long id,String grade)throws Exception{
   backend.wordsCalls++;if(backend.wordsStatus>0)throw new ApiClient.HttpError(backend.wordsStatus,"词表不可用");
   if(backend.wordsFail)throw new Exception("offline");
   return new JSONObject().put("title","词卡").put("items",backend.words);
  }
  @Override public JSONObject getChineseDictation(long id,String grade)throws Exception{return getEnglishWords(id,grade);}
  @Override public JSONArray getReviewTaskMistakes(long id)throws Exception{backend.reviewCalls=(int)id;return new JSONArray().put("review");}
  @Override public JSONArray getUnreviewedMistakes()throws Exception{backend.notebookCalls++;return new JSONArray().put("notebook");}
 }
 final UI ui=new UI();final Queue bg=new Queue();final Queue completionWorker=new Queue();final Queue outboxWorker=new Queue();final Audio audio=new Audio();final Overlay celebrationOverlay=new Overlay();
 final Set<String>pendingTodoUpdates=new HashSet<>();final Set<String>syncingOutboxes=new HashSet<>();
 static class VoiceScreen {void dispose(){}}
 VoiceScreen voiceScreen;
 static class TextbookScreens {boolean insideBook; boolean back(){boolean handled=insideBook;insideBook=false;return handled;}}
 ApiClient activeScopedConnection;StudyProgressStore activeScopedProgress,finishingScopedProgress;TextbookScreens activeTextbooks;Runnable textbookExit,pageBack,activeSyncStatus;TextView activeTodoProgress;FakeApi api;int schoolGrade=1;String semester="first";String gradeLevel="primary_low",progressProfile="",currentPage="finish",renderedPage="en",finishingProfile="";
 StudyProgressStore progressStore;StudyProgressStore.Session activeSession;OfflineTodoStore offlineStore;String offlineScope="",displayedTodoDate="";
 long pageGeneration=1,taskMutationVersion,storyPlaybackGeneration,finishingTaskId=42,focusTodoId=-1,activeTodoId=-1;
 int starsTotal=12,homeScrollY=70,homeCalls,refreshes;boolean activityResumed=true,destroyed,finishSucceeded,storyAutoReading,serverOnline,nightModeActive,petOverlayActive;int streakDays;
 TextView finishStatus=new TextView(),finishRetry=new TextView(),tbStars=new TextView();
 Object activeDialView,homeScreen,activeTodoList,activeStoryPlayButton;Runnable pendingHomeReturn;long finishReturnDelayMs=1500L;String finishResultSummary="";JSONArray todos=new JSONArray();JSONObject activeStory;int storyParaIdx;
 FlowChecks(){api=new FakeApi(this,new Backend(),"https://test/"+(++instances),"secret");finishingProfile=profileKey();todos.put(new JSONObject().put("id",42).put("title","听写").put("status","pending").put("task_date",OfflineTodoStore.day(System.currentTimeMillis())));try{offline().cacheBootstrap(new JSONObject().put("date",OfflineTodoStore.day(System.currentTimeMillis())).put("todos",todos).put("stars_total",12),offline().version(),System.currentTimeMillis());}catch(Exception e){throw new RuntimeException(e);}}
 void dismissVoiceOverlay(){}void cancelVoiceInteraction(){}
 void showHome(){currentPage="home";homeCalls++;beginPage();}void showTodoPage(){currentPage="todo";beginPage();}
 void refreshHomeIndicators(){refreshes++;}void toast(String message){}void syncBootstrap(boolean notify){}void applyBootstrapSettings(JSONObject b){}
 String findTodoTitle(long id){return "听写";}
 private interface WordLessonReady {void loaded(JSONArray items,String title,int index);}
 // PRODUCTION_METHODS
 static void storeChecks()throws Exception{
  Context context=new Context();String scope=StudyProgressStore.profileKey("base","grade","token");
  check(scope.length()==64&&!scope.contains("token"),"Hashed profile");
  StudyProgressStore store=new StudyProgressStore(context,scope);
  String quiz="[{\"expression\":\"2+3\",\"answer\":\"5\"}]";
  store.save("math",10,42,"口算",1,10,quiz,3);
  check(new StudyProgressStore(context,scope).load("math",10,42).data.equals(quiz),"Quiz survives process-store recreation");
  check(store.load("math",10,-1)==null&&store.load("math",20,42)==null,"Task/count isolation");
  store.save("cn",7,42,"听写",8,8,"[]",1);
  check(store.latest().atEnd(),"Terminal checkpoint preserved for retry");
  check(store.latest("math").index==1,"Kind-specific bookmark");
  store.save("story",3,-1,"故事",2,5,"{}",0);
  store.retainPendingTasks(Collections.<Long>emptySet());
  check(store.load("math",10,42)==null&&store.latest().kind.equals("story"),"Completed/removed tasks purged, free reading retained");
  check(new StudyProgressStore(context,StudyProgressStore.profileKey("base","other-grade","token")).latest()==null,"Grade isolation");
  check(new StudyProgressStore(context,StudyProgressStore.profileKey("other","grade","token")).latest()==null,"Backend isolation");
  check(new StudyProgressStore(context,StudyProgressStore.profileKey("base","grade","other-token")).latest()==null,"Account isolation");
  boolean invalid=false;try{store.save("cn",1,1,"bad",9,8,"[]",0);}catch(IllegalArgumentException e){invalid=true;}
  check(invalid,"Reject impossible index");
  for(int i=0;i<30;i++)store.save("story",100+i,-1,"book",0,1,"{}",0);
  check(store.load("story",100,-1)==null&&store.load("story",129,-1)!=null,"Bounded retained history");
  ApiClient live=new ApiClient(context);live.setBaseUrl("https://old.example/");live.setDeviceToken("old");ApiClient frozen=live.snapshot();live.setBaseUrl("https://new.example");live.setDeviceToken("new");
  check(frozen.getBaseUrl().equals("https://old.example")&&frozen.getDeviceToken().equals("old"),"In-flight API snapshot keeps original credentials");
  live.setLearningProfile(1,"first");ApiClient firstGrade=live.snapshot();live.setLearningProfile(2,"second");
  check(firstGrade.getLocalSchoolGrade()==1&&firstGrade.getLocalSemester().equals("first")&&firstGrade.getLocalGrade().equals("primary_low"),"In-flight snapshot keeps the exact year and semester even within the same legacy band");
  check(live.getLocalSchoolGrade()==2&&live.getLocalSemester().equals("second"),"Live API follows changed exact learning profile");
  Backend reviewBackend=new Backend();FakeApi reviewApi=new FakeApi(context,reviewBackend,"https://review","secret");
  check(loadMistakes(reviewApi,73).getString(0).equals("review")&&reviewBackend.reviewCalls==73,"Scheduled review loads only its assigned task items");
  check(loadMistakes(reviewApi,-1).getString(0).equals("notebook")&&reviewBackend.notebookCalls==1,"Notebook loads the general unreviewed list");
  FlowChecks reviewFlow=new FlowChecks();reviewFlow.showMistakeReviewTask(73);
  check(reviewFlow.activeTodoId==73&&MistakesScreen.todoId==73,"Review task keeps its todo identity");
  reviewFlow.showMistakesPage();check(reviewFlow.activeTodoId==-1&&MistakesScreen.todoId==-1,"Notebook cannot complete a previous learning task");
  FlowChecks exact=new FlowChecks();String firstScope=exact.profileKey();StudyProgressStore firstStore=exact.progress();firstStore.save("cn_pinyin",1,-1,"拼音",1,2,"[]",0);
  exact.schoolGrade=2;check(!exact.profileKey().equals(firstScope)&&exact.progress().latest()==null,"Adjacent years in one legacy band cannot share checkpoints");
  exact.schoolGrade=1;exact.semester="second";check(!exact.profileKey().equals(firstScope)&&exact.progress().latest()==null,"Semester switch cannot resume a previous term checkpoint");
  exact.semester="first";check(exact.progress().load("cn_pinyin",1,-1).index==1,"Switching back restores the original exact-year checkpoint");
  for(String kind:new String[]{"cn_pinyin","cn_characters","cn_words","cn_reading"}){firstStore.save(kind,1,-1,"基础",1,2,"[]",0);check(firstStore.load(kind,1,-1).index==1,"Chinese module checkpoint survives storage: "+kind);}

 }
 void terminal(){activeSession=progress().save("cn",7,42,"听写",8,8,"[]",0);}
 void finishRequest(){completeTodoAsync(42);completionWorker.runAll();ui.drain();outboxWorker.runAll();ui.drain();}
 static void completionChecks()throws Exception{
  FlowChecks mathResult=new FlowChecks();mathResult.finishResultSummary="正确率 80% · 首次答对 8 / 10 题";mathResult.finishReturnDelayMs=3000;mathResult.finishRequest();
  check(mathResult.celebrationOverlay.title.equals("正确率 80%")&&mathResult.celebrationOverlay.detail.equals("首次答对 8 / 10 题"),"Celebration retains math accuracy instead of covering it");
  mathResult.ui.advance(2999);check(mathResult.homeCalls==0,"Math result remains visible for three seconds");mathResult.ui.advance(1);check(mathResult.homeCalls==1,"Math result still returns home automatically");
  FlowChecks v=new FlowChecks();v.terminal();v.completeTodoAsync(42);v.completeTodoAsync(42);v.completionWorker.runAll();v.ui.drain();
  check(v.offline().entries().size()==1&&v.api.backend.calls==0&&v.starsTotal==12,"Local completion is durable before network/rewards");
  check(v.celebrationOverlay.shows==1&&v.audio.completionSounds==1&&v.celebrationOverlay.earned==0&&!v.celebrationOverlay.resolved,"Local save celebrates once without claiming stars");
  v.outboxWorker.runAll();v.ui.drain();
  check(v.api.backend.calls==1&&v.api.backend.awards==1,"Double finish does not duplicate commit/reward");
  check(v.celebrationOverlay.earned==1&&v.celebrationOverlay.resolved&&v.celebrationOverlay.shows==1&&v.audio.completionSounds==1,"Confirmed reward updates the same completion without replaying");
  check(v.todos.getJSONObject(0).getString("status").equals("done")&&v.starsTotal==13,"Task and absolute star count update on confirmation");
  check(v.progress().latest()==null&&v.offline().entries().isEmpty(),"Confirmed task clears checkpoint/outbox");v.ui.advance(1499);check(v.homeCalls==0,"Feedback remains briefly");v.ui.advance(1);check(v.homeCalls==1&&v.homeScrollY==0,"Automatic return to home top after feedback");
  FlowChecks retry=new FlowChecks();retry.terminal();retry.api.backend.failNext=true;retry.finishRequest();
  check(retry.finishSucceeded&&retry.finishRetry.visibility==View.GONE,"Network failure keeps local success, without requiring manual replay");
  check(retry.todos.getJSONObject(0).getString("_sync_state").equals("pending")&&retry.starsTotal==12,"Offline completion is marked pending; no invented stars");
  check(retry.celebrationOverlay.visible&&!retry.celebrationOverlay.resolved&&retry.audio.completionSounds==1,"Offline success still celebrates visibly without claiming a reward");
  OfflineTodoStore.Entry entry=retry.offline().entries().get(0);
  check(new OfflineTodoStore(retry,retry.connectionScope()).entries().get(0).requestId.equals(entry.requestId),"Queue survives store/process recreation");
  retry.ui.advance(1500);check(retry.homeCalls==1,"Offline completion also returns home");
  retry.flushPendingCompletions(true);retry.outboxWorker.runAll();retry.ui.drain();
  check(retry.api.backend.awards==1&&retry.offline().entries().isEmpty()&&retry.starsTotal==13,"Reconnect drains queue and reconciles stars");
  check(!retry.celebrationOverlay.visible&&retry.celebrationOverlay.shows==1&&retry.audio.completionSounds==1,"Later offline sync does not reopen or replay celebration");
  check(retry.api.backend.requests.get(0).equals(retry.api.backend.requests.get(1)),"Retries preserve the event identity");
  FlowChecks timer=new FlowChecks();timer.api.backend.failNext=true;timer.finishRequest();
  check(new OfflineTodoStore(timer,timer.connectionScope()).entries().size()==1,"Timer/manual completion persists independently of a lesson session");
  FlowChecks lost=new FlowChecks();lost.terminal();lost.api.backend.commitThenFail=true;lost.finishRequest();lost.flushPendingCompletions(true);lost.outboxWorker.runAll();lost.ui.drain();
  check(lost.api.backend.awards==1&&lost.starsTotal==13&&lost.offline().entries().isEmpty(),"Lost response retry reconciles absolute stars without duplicate rewards");
  FlowChecks full=new FlowChecks();((Context.Memory)full.getSharedPreferences("lx04_offline_todos_v1",0)).failNextCommit=true;full.finishRequest();full.ui.advance(5000);
  check(!full.finishSucceeded&&full.finishRetry.visibility==View.VISIBLE&&full.homeCalls==0&&full.api.backend.calls==0,"A failed durable write cannot pretend completion");
  check(full.celebrationOverlay.shows==0&&full.audio.completionSounds==0,"A local save failure has no success feedback");
  FlowChecks navigated=new FlowChecks();navigated.terminal();navigated.completeTodoAsync(42);navigated.currentPage="ai";navigated.beginPage();navigated.completionWorker.runAll();navigated.ui.drain();navigated.outboxWorker.runAll();navigated.ui.drain();navigated.ui.advance(10000);check(navigated.homeCalls==0&&navigated.currentPage.equals("ai"),"Late commit does not hijack another page");
  FlowChecks late=new FlowChecks();late.terminal();late.finishRequest();late.currentPage="story";late.beginPage();late.ui.advance(10000);check(late.homeCalls==0&&!late.celebrationOverlay.visible,"Navigation dismisses celebration and cancels pending home return");
  FlowChecks paused=new FlowChecks();paused.terminal();paused.activityResumed=false;paused.finishRequest();paused.ui.advance(10000);check(paused.homeCalls==0&&paused.celebrationOverlay.shows==0&&paused.audio.completionSounds==0,"Paused activity saves completion without navigating or showing feedback");paused.activityResumed=true;paused.scheduleHomeReturn();paused.ui.advance(1500);check(paused.homeCalls==1,"Resume can finish the return");
  FlowChecks switched=new FlowChecks();switched.terminal();StudyProgressStore old=switched.progress();OfflineTodoStore oldQueue=switched.offline();Backend oldServer=switched.api.backend;switched.completeTodoAsync(42);switched.api.base="https://another";switched.api.backend=new Backend();switched.progress().save("cn",7,42,"new-profile",1,2,"[]",0);switched.completionWorker.runAll();switched.ui.drain();switched.ui.advance(5000);
  check(oldServer.calls==0&&switched.api.backend.calls==0&&oldQueue.entries().size()==1,"Switching backend retains the old queue without sending it to the new account");check(old.latest()==null&&switched.progress().latest()!=null,"Old local completion cannot clear a new profile checkpoint");check(switched.homeCalls==0&&switched.starsTotal==12,"Old profile response ignored by UI");
  FlowChecks grade=new FlowChecks();OfflineTodoStore same=grade.offline();grade.gradeLevel="junior";check(grade.offline()==same,"Changing grade does not strand an account's queued tasks");
 }
 static void offlineChecks()throws Exception{
  Context c=new Context();String scope="offline-store-checks";OfflineTodoStore s=new OfflineTodoStore(c,scope);
  java.text.SimpleDateFormat f=new java.text.SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX");long at=f.parse("2026-11-25T20:30:00+08:00").getTime();
  JSONObject todo=new JSONObject().put("id",11).put("task_date","2026-11-25").put("title","纸质作业").put("status","pending");
  JSONObject b=new JSONObject().put("date","2026-11-25").put("todos",new JSONArray().put(todo)).put("stars_total",8);
  check(s.cacheBootstrap(b,s.version(),at),"Initial daily snapshot cached");long before=s.version();
  OfflineTodoStore.Entry one=s.enqueue(todo,at),two=s.enqueue(todo,at+60000);
  check(one.requestId.equals(two.requestId)&&one.completedAt.equals(two.completedAt)&&s.entries().size()==1,"Local repeated tap keeps first time and identity");
  check(s.todos(at).getJSONObject(0).getString("_sync_state").equals("pending"),"Overlay survives stale server pending state");
  check(!s.cacheBootstrap(b,before,at)&&s.todos(at).getJSONObject(0).getString("status").equals("done"),"An older bootstrap cannot roll back local completion");
  check(s.todos(at+86400000L).length()==0&&s.entries().size()==1,"Midnight hides yesterday's checklist but retains its unsynced completion");
  check(new OfflineTodoStore(c,"other-account").entries().isEmpty(),"Accounts cannot see or transmit each other's outbox");
  s.failed(one,"家长已删除任务",true,at);check(new OfflineTodoStore(c,scope).entries().get(0).blocked,"Permanent rejection remains visible after recreation");
  boolean invalid=false;try{s.acknowledge(one,new JSONObject().put("todo",new JSONObject().put("id",99).put("status","done")));}catch(Exception e){invalid=true;}
  check(invalid&&s.entries().size()==1,"Malformed acknowledgement cannot drop a record");
  JSONObject done=new JSONObject(todo.toString()).put("status","done");
  s.acknowledge(one,new JSONObject().put("todo",done).put("stars_total",9));
  check(s.entries().isEmpty()&&s.bootstrap(at).getInt("stars_total")==9&&s.todos(at).getJSONObject(0).getString("status").equals("done"),"Acknowledgement atomically saves server state and removes outbox item");
  long stale=s.version();s.enqueue(todo,at+120000);check(!s.cacheBootstrap(b,stale,at),"A newer local event invalidates a fetched snapshot");
  OfflineTodoStore.Entry pending=s.entries().get(0);s.discard(pending);check(s.entries().isEmpty(),"Explicit resolution removes only the selected pending event");
 }
 static void httpChecks()throws Exception{
  com.sun.net.httpserver.HttpServer server=com.sun.net.httpserver.HttpServer.create(new java.net.InetSocketAddress("127.0.0.1",0),0);
  java.util.concurrent.atomic.AtomicInteger code=new java.util.concurrent.atomic.AtomicInteger(200);
  java.util.concurrent.atomic.AtomicReference<String>body=new java.util.concurrent.atomic.AtomicReference<>(),token=new java.util.concurrent.atomic.AtomicReference<>();
  server.createContext("/api/v1/todos/77/complete",exchange->{
   java.io.ByteArrayOutputStream bytes=new java.io.ByteArrayOutputStream();byte[] buffer=new byte[1024];int n;while((n=exchange.getRequestBody().read(buffer))!=-1)bytes.write(buffer,0,n);
   body.set(new String(bytes.toByteArray(),java.nio.charset.StandardCharsets.UTF_8));token.set(exchange.getRequestHeaders().getFirst("X-Device-Token"));
   String reply=code.get()==200?"{\"status\":\"done\",\"todo\":{\"id\":77,\"status\":\"done\"}}":"{\"error\":\"家长已移除任务\"}";
   byte[] payload=reply.getBytes(java.nio.charset.StandardCharsets.UTF_8);exchange.sendResponseHeaders(code.get(),payload.length);exchange.getResponseBody().write(payload);exchange.close();
  });
  server.start();
  try{
   ApiClient live=new ApiClient(new Context());live.setBaseUrl("http://127.0.0.1:"+server.getAddress().getPort());live.setDeviceToken("original-device");ApiClient captured=live.snapshot();live.setDeviceToken("changed-device");
   OfflineTodoStore.Entry event=new OfflineTodoStore.Entry(new JSONObject().put("todo_id",77).put("request_id","wire-event-identity").put("completed_at","2026-11-25T20:30:00+08:00"));
   check(captured.completeTodo(event).getString("status").equals("done"),"Real HTTP client accepts the completion response");
   JSONObject sent=new JSONObject(body.get());check(sent.getString("request_id").equals(event.requestId)&&sent.getString("completed_at").equals(event.completedAt)&&token.get().equals("original-device"),"Wire request preserves original event time/id and captured credentials");
   code.set(404);boolean rejected=false;try{captured.completeTodo(event);}catch(ApiClient.HttpError e){rejected=e.status==404&&e.getMessage().contains("家长已移除任务");}
   check(rejected,"HTTP status and rejection reason survive the actual network client");
  }finally{server.stop(0);}
 }
 static void readingChecks(){
  FlowChecks v=new FlowChecks();v.currentPage="en";String profile=v.profileKey();
  v.progress().save("en",7,-1,"words",1,2,v.api.backend.words.toString(),0);
  final int[] index={-1};v.loadWordLesson("en",7,-1,v.pageGeneration,profile,(items,title,n)->index[0]=n);v.bg.runAll();v.ui.drain();check(index[0]==1,"Word position restored");
  v.api.backend.words=new JSONArray().put(new JSONObject().put("word","new"));v.loadWordLesson("en",7,-1,v.pageGeneration,profile,(items,title,n)->index[0]=n);v.bg.runAll();v.ui.drain();check(index[0]==0&&v.activeSession.total==1,"Changed word content resets incompatible index");
  v.api.backend.wordsFail=true;v.loadWordLesson("en",7,-1,v.pageGeneration,profile,(items,title,n)->index[0]=items.length());v.bg.runAll();v.ui.drain();check(index[0]==1,"Saved current lesson survives a fetch failure");
  index[0]=-1;v.loadWordLesson("en",7,-1,v.pageGeneration,profile,(items,title,n)->index[0]=n);v.pageGeneration++;v.bg.runAll();v.ui.drain();check(index[0]==-1,"Old page load cannot mutate new lesson");
  v.currentPage="story";JSONObject story=new JSONObject().put("id",5).put("title","故事").put("paragraphs",new JSONArray().put("一").put("二").put("三"));v.selectStory(story);v.storyParaIdx=2;v.saveStoryCheckpoint();v.selectStory(new JSONObject(story.toString()));check(v.storyParaIdx==2,"Story paragraph restored");JSONObject changed=new JSONObject(story.toString()).put("paragraphs",new JSONArray().put("新篇"));v.selectStory(changed);check(v.storyParaIdx==0,"Changed story restarts safely");v.clearStoryCheckpoint();check(v.progress().latest("story")==null,"Finished story removed from Continue");
 }

 static void wordRejectionChecks(){
  for(String kind:new String[]{"en","cn"})for(int status:new int[]{400,404,409})for(int position:new int[]{1,2}){
   FlowChecks v=new FlowChecks();v.currentPage=kind;v.api.backend.wordsStatus=status;
   v.progress().save(kind,7,-1,"显式词表",position,2,v.api.backend.words.toString(),0);
   final int[] length={-1};v.loadWordLesson(kind,7,-1,v.pageGeneration,v.profileKey(),(items,title,index)->length[0]=items.length());v.bg.runAll();v.ui.drain();
   check(v.api.backend.wordsCalls==1,"Explicit word-list ID is validated even at the end: "+kind+"/"+status+"/"+position);
   check(length[0]==0&&v.progress().load(kind,7,-1)==null,"A rejected/deleted/wrong-profile word list cannot revive cached content: "+kind+"/"+status+"/"+position);
  }
  for(String kind:new String[]{"en","cn"})for(int status:new int[]{500,503}){
   FlowChecks v=new FlowChecks();v.currentPage=kind;v.api.backend.wordsStatus=status;
   v.progress().save(kind,7,-1,"暂时离线",1,2,v.api.backend.words.toString(),0);
   final int[] result={-1,-1};v.loadWordLesson(kind,7,-1,v.pageGeneration,v.profileKey(),(items,title,index)->{result[0]=items.length();result[1]=index;});v.bg.runAll();v.ui.drain();
   check(result[0]==2&&result[1]==1&&v.progress().load(kind,7,-1)!=null,"Temporary server failure preserves the valid saved lesson and index: "+kind+"/"+status);
  }
  for(String kind:new String[]{"en","cn"}){
   FlowChecks v=new FlowChecks();v.currentPage=kind;v.api.backend.wordsStatus=409;
   v.progress().save(kind,0,-1,"内建词表完成",2,2,v.api.backend.words.toString(),0);
   final int[] result={-1,-1};v.loadWordLesson(kind,0,-1,v.pageGeneration,v.profileKey(),(items,title,index)->{result[0]=items.length();result[1]=index;});v.bg.runAll();v.ui.drain();
   check(v.api.backend.wordsCalls==0&&result[0]==2&&result[1]==2,"Only implicit default-list terminal checkpoints can finish without revalidating an explicit ID: "+kind);
  }
 }

 static void textbookScopeChecks(){
  FlowChecks v=new FlowChecks();v.currentPage="cn";v.activeScopedConnection=v.api.snapshot();
  StudyProgressStore scoped=new StudyProgressStore(v,StudyProgressStore.profileKey(v.api.getBaseUrl(),"textbook:"+GradeProfile.key(1,"second"),v.api.getDeviceToken()));v.activeScopedProgress=scoped;
  final int[] count={-1};v.loadWordLesson("cn",202,-1,v.pageGeneration,v.profileKey(),(items,title,index)->count[0]=items.length());v.bg.runAll();v.ui.drain();
  check(count[0]==2&&scoped.load("cn",202,-1)!=null&&v.progress().load("cn",202,-1)==null,"Textbook dictation uses its explicit term/ListID store rather than the global semester store");
  v.saveCheckpoint(1,0);check(scoped.load("cn",202,-1).index==1&&v.progress().load("cn",202,-1)==null,"Advancing textbook dictation preserves the scoped store");
  StudyProgressStore first=new StudyProgressStore(v,StudyProgressStore.profileKey(v.api.getBaseUrl(),"textbook:"+GradeProfile.key(1,"first"),v.api.getDeviceToken()));
  check(first.load("cn",202,-1)==null,"Identical ListID cannot carry a textbook checkpoint across semesters");
  scoped.save("cn",202,42,"教材听写",2,2,v.api.backend.words.toString(),0);v.finishingScopedProgress=scoped;v.currentPage="finish";v.renderedPage="finish";v.finishRequest();
  check(scoped.load("cn",202,42)==null,"Durable task completion clears the textbook-specific task checkpoint");

  ApiClient explicit=v.api.forLearningProfile(1,"second");StudyProgressStore repeated=v.textbookProgress(explicit);StudyProgressStore.Session ended=repeated.save("cn",202,-1,"下册听写",2,2,v.api.backend.words.toString(),1);repeated.clear("cn",202,-1);
  check(v.seedTextbookRepeat(ended,explicit)&&repeated.load("cn",202,-1).index==0&&repeated.load("cn",202,-1).data.equals(ended.data),"Explicit textbook repeat reseeds completed content at index zero for offline replay");
  v.activeScopedProgress=repeated;v.activeScopedConnection=v.api.snapshot();v.api.backend.wordsFail=true;final int[] replay={-1};v.loadWordLesson("cn",202,-1,v.pageGeneration,v.profileKey(),(items,title,index)->replay[0]=items.length());v.bg.runAll();v.ui.drain();check(replay[0]==2,"Freshly completed textbook content remains usable when the explicit repeat is offline");
  v.api.backend.wordsFail=false;v.api.backend.wordsStatus=409;v.loadWordLesson("cn",202,-1,v.pageGeneration,v.profileKey(),(items,title,index)->replay[0]=items.length());v.bg.runAll();v.ui.drain();check(replay[0]==0&&repeated.load("cn",202,-1)==null,"Repeat cache is still discarded when server rejects the original word list");
  v.api.token="changed-account";check(!v.seedTextbookRepeat(ended,explicit),"A captured completed list is never seeded into a changed account");
  v.beginPage();check(v.activeScopedConnection==null&&v.activeScopedProgress==null&&v.finishingScopedProgress==null,"Leaving a lesson clears its scoped in-memory connections and stores");
 }
 static void mathChecks(){
  for(String grade:new String[]{"preschool","primary_low","primary_high","junior"}){
   for(String diff:new String[]{MathPractice.EASY,MathPractice.STANDARD,MathPractice.HARD}){
    JSONArray qs=LocalMath.generate(grade,10,diff);
    check(qs.length()==10&&MathPractice.isUsableQuiz(qs),"LocalMath produces usable 10-question quiz for "+grade+"/"+diff);
    if(!"junior".equals(grade)){
     for(int i=0;i<qs.length();i++){
      JSONArray opts=qs.getJSONObject(i).getJSONArray("options");
      for(int j=0;j<opts.length();j++) check(Integer.parseInt(opts.getString(j))>=0,"No negative distractors for "+grade);
     }
    }
   }
  }
  for(String diff:new String[]{MathPractice.EASY,MathPractice.STANDARD,MathPractice.HARD}) {
   int limit=MathPractice.EASY.equals(diff)?5:MathPractice.HARD.equals(diff)?20:10;
   for(int run=0;run<10;run++) {
    JSONArray quiz=LocalMath.generate("preschool",30,diff);Set<String> seen=new HashSet<>();
    for(int i=0;i<quiz.length();i++){JSONObject q=quiz.getJSONObject(i);int n=Integer.parseInt(q.getString("answer"));check(n>=0&&n<=limit,"Preschool difficulty result stays in range");check(seen.add(q.getString("expression")),"Thirty-question set is unique even at the easiest level");}
   }
  }
  long sid=MathPractice.sourceId(15,MathPractice.HARD,true);
  check(MathPractice.countFromSourceId(sid)==15&&MathPractice.HARD.equals(MathPractice.difficultyFromSourceId(sid))&&MathPractice.isAiSource(sid),"Math sourceId round-trip");
  JSONObject sess=MathPractice.newSession(LocalMath.generate("primary_low",4,MathPractice.EASY),MathPractice.EASY,true);
  MathPractice.recordAttempt(sess,0,true);MathPractice.recordAttempt(sess,0,false);MathPractice.recordAttempt(sess,1,false);MathPractice.recordAttempt(sess,1,true);
  check(MathPractice.firstTryCorrect(sess)==1&&MathPractice.accuracyPercent(sess)==25,"First-try accuracy only counts initial attempt");
  JSONObject reloaded=MathPractice.readSession(sess.toString(),MathPractice.EASY,true);
  check(reloaded!=null&&MathPractice.firstTryCorrect(reloaded)==1,"Math session JSON round-trip");
  check(MathPractice.resultSummary(reloaded).contains("25%")&&MathPractice.hasAttempted(reloaded),"Result retains first-try accuracy after resume");
  JSONObject empty=MathPractice.newSession(LocalMath.generate("primary_low",3,MathPractice.STANDARD),MathPractice.STANDARD,false);
  check(MathPractice.accuracyPercent(empty)==0,"Skipped/unanswered questions count in total");
  for(int i=0;i<3;i++)MathPractice.recordAttempt(empty,i,true);
  check(MathPractice.accuracyPercent(empty)==100,"All first attempts correct gives 100 percent");
  JSONObject legacy=MathPractice.readSession(LocalMath.generate("primary_low",3).toString(),MathPractice.STANDARD,false);
  check(!legacy.optBoolean("accuracy_known",true)&&!MathPractice.resultSummary(legacy).contains("0%"),"Legacy sessions never fabricate prior accuracy");
  StudyProgressStore progress=new StudyProgressStore(new Context(),"math-resume-checks");
  progress.save("math",2010,42,"任务挑战",4,10,sess.toString(),0);
  progress.save("math",10,-1,"自由练习",1,10,sess.toString(),0);
  check(progress.latest("math",42).sourceId==2010,"A more recent free quiz cannot hide a task's difficulty checkpoint");
  FlowChecks score=new FlowChecks();score.finishReturnDelayMs=3000L;score.finishRequest();score.ui.advance(2999);check(score.homeCalls==0,"Task result remains visible long enough to read accuracy");score.ui.advance(1);check(score.homeCalls==1,"Math tasks still return home automatically after results");

 }
 static void textbookBackChecks(){
  FlowChecks flow=new FlowChecks();flow.currentPage="textbooks";flow.activeTextbooks=new TextbookScreens();flow.activeTextbooks.insideBook=true;
  flow.textbookExit=flow::showHome;
  flow.backFromTextbooks();check(flow.homeCalls==0,"Back from inside a textbook returns to the shelf");
  flow.backFromTextbooks();check(flow.homeCalls==1&&flow.textbookExit==null,"Shelf returns to its direct desktop entry and clears the callback");
  flow.currentPage="textbooks";flow.textbookExit=()->flow.currentPage="cn_hub";
  flow.backFromTextbooks();check("cn_hub".equals(flow.currentPage),"Shelf returns to Chinese when launched from the Chinese hub");
 }
 public static void main(String[]args)throws Exception{storeChecks();offlineChecks();completionChecks();readingChecks();wordRejectionChecks();textbookScopeChecks();textbookBackChecks();mathChecks();httpChecks();System.out.println("PASS "+assertions+" learning-flow assertions (real checkpoint and Activity method bodies)");}
}
'''
}


def method(source, name):
    """Extract a complete method, ignoring braces in Java strings/comments."""
    import re
    match = re.search(r'^    (?:(?:private|public|protected)\s+)?(?:static )?[\w.<>\[\]]+\s+' + re.escape(name) + r'\(', source, re.M)
    if not match:
        raise ValueError(name)
    start = match.start()
    brace = source.index('{', match.end())
    depth, state, escaped, i = 1, 'code', False, brace + 1
    while depth:
        ch, nxt = source[i], source[i:i+2]
        if state in ('string', 'char'):
            if escaped: escaped = False
            elif ch == '\\': escaped = True
            elif (state == 'string' and ch == '"') or (state == 'char' and ch == "'"): state = 'code'
        elif state == 'line':
            if ch == '\n': state = 'code'
        elif state == 'block':
            if nxt == '*/': state = 'code'; i += 1
        elif nxt == '//': state = 'line'; i += 1
        elif nxt == '/*': state = 'block'; i += 1
        elif ch == '"': state = 'string'
        elif ch == "'": state = 'char'
        elif ch == '{': depth += 1
        elif ch == '}': depth -= 1
        i += 1
    return source[start:i]


def main():
    if not JAR.exists():
        JAR.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(['curl', '--fail', '--location', '--silent', '--show-error',
            'https://repo.maven.apache.org/maven2/org/json/json/20240303/json-20240303.jar', '--output', str(JAR)], check=True)
    activity = (ROOT/'android/app/src/main/java/com/lx04/study/MainActivity.java').read_text()
    names = ['progress','profileKey','isCurrent','cancelHomeReturn','beginPage','saveCheckpoint',
             'offline','connectionScope','restoreOfflineState','findTodo','completeTodoAsync','flushPendingCompletions','scheduleHomeReturn','loadWordLesson',
             'selectStory','saveStoryCheckpoint','clearStoryCheckpoint','textbookProgress','seedTextbookRepeat','backFromTextbooks',
             'showMistakesPage','showMistakeReviewTask']
    mistakes = (ROOT/'android/app/src/main/java/com/lx04/study/MistakesScreen.java').read_text()
    production_methods = '\n'.join(method(activity, n) for n in names) + '\n' + method(mistakes, 'loadMistakes')
    SOURCES['com/lx04/study/FlowChecks.java'] = SOURCES['com/lx04/study/FlowChecks.java'].replace(
        '// PRODUCTION_METHODS', production_methods)
    for name, value in SOURCES.items():
        target=SRC/name; target.parent.mkdir(parents=True,exist_ok=True);target.write_text(value.strip()+'\n')
    classes=BUILD/'classes';classes.mkdir(parents=True,exist_ok=True)
    real=ROOT/'android/app/src/main/java/com/lx04/study'
    subprocess.run(['javac','-encoding','UTF-8','-cp',str(JAR),'-d',str(classes),
       *map(str,SRC.rglob('*.java')),str(real/'StudyProgressStore.java'),str(real/'OfflineTodoStore.java'),str(real/'ApiClient.java'),str(real/'MathPractice.java'),str(real/'LocalMath.java'),str(real/'GradeProfile.java'),str(real/'TextbookCache.java')],check=True)
    subprocess.run(['java','-cp',str(classes)+':'+str(JAR),'com.lx04.study.FlowChecks'],check=True)

if __name__=='__main__':main()
