#!/usr/bin/env python3
"""Exercise the shipping KWS supervisor with deterministic audio/JNI host fakes.

Checks recovery, playback interruption, echo-effect fallback, frame delivery and microphone ownership.
This does not measure acoustic keyword recognition on the LX04 hardware.
"""
from pathlib import Path
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / 'android/build/wake-checks'
SRC = BUILD / 'src'
SOURCES = {
'android/content/Context.java': r'''
package android.content;
import java.io.*;
import android.content.res.AssetManager;
public class Context {
 private final File dir;
 public Context(File d){dir=d;dir.mkdirs();}
 public Context getApplicationContext(){return this;}
 public File getFilesDir(){return dir;}
 public AssetManager getAssets(){return new AssetManager();}
}
''',
'android/content/res/AssetManager.java': r'''
package android.content.res;
import java.io.*;
public class AssetManager {
 public InputStream open(String path)throws IOException {
  if(path.endsWith("tokens.txt"))return new FileInputStream(System.getProperty("kws.tokens"));
  return new ByteArrayInputStream(new byte[]{1,2,3});
 }
}
''',
'android/os/Looper.java': 'package android.os;public class Looper {public static Looper getMainLooper(){return new Looper();}}',
'android/os/Handler.java': r'''
package android.os;
import java.util.concurrent.*;
public class Handler {
 static final ConcurrentLinkedQueue<Runnable> work=new ConcurrentLinkedQueue<>();
 public Handler(Looper l){}
 public boolean post(Runnable r){work.add(r);return true;}
 public static void drain(){Runnable r;while((r=work.poll())!=null)r.run();}
}
''',
'android/os/Process.java': 'package android.os;public class Process {public static final int THREAD_PRIORITY_BACKGROUND=10;public static void setThreadPriority(int n){}}',
'android/os/SystemClock.java': 'package android.os;public class SystemClock {public static long elapsedRealtime(){return System.nanoTime()/1000000L;}}',
'android/util/Log.java': 'package android.util;public class Log {public static int i(String a,String b){return 0;}public static int e(String a,String b,Throwable t){return 0;}public static int w(String a,String b,Throwable t){return 0;}}',
'android/media/AudioFormat.java': 'package android.media;public class AudioFormat {public static final int CHANNEL_IN_MONO=16,CHANNEL_IN_STEREO=12,ENCODING_PCM_16BIT=2;}',
'android/media/MediaRecorder.java': 'package android.media;public class MediaRecorder {public static class AudioSource {public static final int MIC=1,VOICE_RECOGNITION=6;}}',
'android/media/AudioRecord.java': r'''
package android.media;
import java.util.concurrent.atomic.*;
import java.util.concurrent.CopyOnWriteArrayList;
public class AudioRecord {
 public static final int STATE_INITIALIZED=1,RECORDSTATE_RECORDING=3,READ_NON_BLOCKING=1;
 public static final AtomicInteger opened=new AtomicInteger(),active=new AtomicInteger(),maximum=new AtomicInteger(),failedOpens=new AtomicInteger(),failedStarts=new AtomicInteger(),pcmSamples=new AtomicInteger(),rightOnlyReads=new AtomicInteger();
 public static final AtomicBoolean failRead=new AtomicBoolean();
 public static final CopyOnWriteArrayList<String> openedModes=new CopyOnWriteArrayList<>();
 public static volatile boolean oddReads;public static volatile int lastSource,lastChannels;
 public static final CopyOnWriteArrayList<Integer> sessions=new CopyOnWriteArrayList<>();
 private final int sessionId;
 private boolean initialized,recording,released;private long next;private int position,reads,channels;
 public AudioRecord(int source,int rate,int channel,int format,int buffer){
  if(rate!=16000||format!=2||(source!=1&&source!=6)||(channel!=12&&channel!=16))throw new AssertionError("Unexpected audio format");
  channels=channel==12?2:1;
  sessionId=100+opened.incrementAndGet();sessions.add(sessionId);lastSource=source;lastChannels=channels;openedModes.add(source+":"+channels);
  initialized=failedOpens.getAndUpdate(v->Math.max(0,v-1))==0;
 }
 public static int getMinBufferSize(int a,int b,int c){return 4096;}
 public int getState(){return initialized?1:0;}
 public void startRecording(){
  if(!initialized||failedStarts.getAndUpdate(v->Math.max(0,v-1))>0)throw new IllegalStateException();
  recording=true;int n=active.incrementAndGet();maximum.accumulateAndGet(n,Math::max);
 }
 public int getRecordingState(){return recording?3:0;}
 public int getAudioSessionId(){return sessionId;}
 public int read(short[] out,int start,int count,int mode){
  if(mode!=READ_NON_BLOCKING)throw new AssertionError("Microphone handoff requires a bounded read");
  if(!recording||released)return -3;
  if(failRead.getAndSet(false))return -6;
  long now=System.nanoTime();if(now<next)return 0;next=now+10000000;
  int n=oddReads?Math.min(count,new int[]{1,1,3199,3199}[reads++%4]):count;
  if(channels==2&&n==1&&position%2==1)rightOnlyReads.incrementAndGet();
  for(int i=0;i<n;i++)out[start+i]=(short)(channels==1||position++%channels==0?8:20000);
  pcmSamples.addAndGet(n);return n;
 }
 public void stop(){if(recording){recording=false;active.decrementAndGet();}}
 public void release(){stop();released=true;sessions.remove(Integer.valueOf(sessionId));}
}
''',
'android/media/audiofx/AudioEffect.java': 'package android.media.audiofx;public class AudioEffect {public static final int SUCCESS=0,ERROR=-1;}',
'android/media/audiofx/AcousticEchoCanceler.java': r'''
package android.media.audiofx;
import android.media.AudioRecord;
import java.util.concurrent.atomic.*;
public class AcousticEchoCanceler extends AudioEffect {
 public static volatile boolean available,createNull,createThrows,enableThrows,queryThrows,releaseThrows,availabilityThrows;
 public static volatile int enableStatus;
 public static final AtomicInteger calls=new AtomicInteger(),created=new AtomicInteger(),released=new AtomicInteger(),active=new AtomicInteger(),maximum=new AtomicInteger(),violations=new AtomicInteger();
 private final Thread owner=Thread.currentThread();private boolean enabled,closed;
 public static void reset(){
  if(active.get()!=0)throw new AssertionError("Leaked echo effect before next case");
  available=createNull=createThrows=enableThrows=queryThrows=releaseThrows=availabilityThrows=false;enableStatus=0;
  calls.set(0);created.set(0);released.set(0);maximum.set(0);violations.set(0);
 }
 public static boolean isAvailable(){if(availabilityThrows)throw new IllegalStateException("AEC availability failed");return available;}
 public static AcousticEchoCanceler create(int session){
  calls.incrementAndGet();if(!AudioRecord.sessions.contains(session))throw new AssertionError("AEC uses a foreign or released microphone session");
  if(createThrows)throw new IllegalStateException("AEC create failed");if(createNull)return null;
  AcousticEchoCanceler effect=new AcousticEchoCanceler();created.incrementAndGet();maximum.accumulateAndGet(active.incrementAndGet(),Math::max);return effect;
 }
 private void owned(){if(owner!=Thread.currentThread()||closed)violations.incrementAndGet();}
 public int setEnabled(boolean value){owned();if(enableThrows)throw new IllegalStateException("AEC enable failed");enabled=enableStatus==SUCCESS&&value;return enableStatus;}
 public boolean getEnabled(){owned();if(queryThrows)throw new IllegalStateException("AEC enabled query failed");return enabled;}
 public void release(){
  owned();if(closed)return;closed=true;active.decrementAndGet();released.incrementAndGet();if(releaseThrows)throw new IllegalStateException("AEC release failed");
 }
}
''',
'com/k2fsa/sherpa/onnx/KeywordSpotter.java': r'''
package com.k2fsa.sherpa.onnx;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;
public class KeywordSpotter {
 public static final AtomicInteger attempts=new AtomicInteger(),failures=new AtomicInteger(),models=new AtomicInteger(),maximum=new AtomicInteger(),violations=new AtomicInteger();
 public static final AtomicBoolean decoding=new AtomicBoolean();
 public static final AtomicReference<String> nextKeyword=new AtomicReference<>("");
 public static volatile CountDownLatch decodeEntered,allowDecode;
 final Thread owner=Thread.currentThread();boolean released;
 public KeywordSpotter(Object assets,KeywordSpotterConfig config){
  attempts.incrementAndGet();if(failures.getAndUpdate(v->Math.max(0,v-1))>0)throw new IllegalStateException("simulated model failure");
  maximum.accumulateAndGet(models.incrementAndGet(),Math::max);
 }
 void owned(){if(Thread.currentThread()!=owner||released)violations.incrementAndGet();}
 public OnlineStream createStream(String s){owned();return new OnlineStream(owner);}
 public void reset(OnlineStream s){owned();s.pendingDecodes=0;s.keyword="";}
 public boolean isReady(OnlineStream s){owned();return s.pendingDecodes>0;}
 public void decode(OnlineStream s){
  owned();decoding.set(true);
  try{
   CountDownLatch entered=decodeEntered,allow=allowDecode;
   if(entered!=null){entered.countDown();if(allow!=null&&!allow.await(3,TimeUnit.SECONDS))throw new AssertionError("Decode test stalled");}
   s.pendingDecodes--;s.keyword=nextKeyword.getAndSet("");
  }catch(InterruptedException e){throw new RuntimeException(e);}finally{decoding.set(false);}
 }
 public KeywordSpotterResult getResult(OnlineStream s){owned();return new KeywordSpotterResult(s.keyword);}
 public void release(){owned();if(decoding.get())violations.incrementAndGet();released=true;models.decrementAndGet();}
}
''',
'com/k2fsa/sherpa/onnx/OnlineStream.java': r'''
package com.k2fsa.sherpa.onnx;
import java.util.concurrent.atomic.*;
public class OnlineStream {
 public static final AtomicInteger frames=new AtomicInteger(),samples=new AtomicInteger(),badSamples=new AtomicInteger();
 public static final AtomicBoolean burstOnce=new AtomicBoolean();
 final Thread owner;int pendingDecodes;String keyword="";
 OnlineStream(Thread t){owner=t;}
 public void acceptWaveform(float[] data,int rate){
  if(Thread.currentThread()!=owner)KeywordSpotter.violations.incrementAndGet();
  if(rate!=16000||data.length==0)throw new AssertionError("PCM format");
  for(float value:data)if(Math.abs(value-8f/32768)>0.00001)badSamples.incrementAndGet();
  samples.addAndGet(data.length);frames.incrementAndGet();pendingDecodes=burstOnce.getAndSet(false)?2:1;
 }
 public void release(){if(Thread.currentThread()!=owner||KeywordSpotter.decoding.get())KeywordSpotter.violations.incrementAndGet();}
}
''',
'com/k2fsa/sherpa/onnx/KeywordSpotterResult.java': 'package com.k2fsa.sherpa.onnx;public class KeywordSpotterResult {final String word;KeywordSpotterResult(String w){word=w;}public String getKeyword(){return word;}}',
'com/lx04/study/WakeChecks.java': r'''
package com.lx04.study;
import android.content.Context;
import android.media.AudioRecord;
import android.media.audiofx.AcousticEchoCanceler;
import android.os.Handler;
import com.k2fsa.sherpa.onnx.*;
import java.io.*;
import java.nio.file.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;
import java.util.function.BooleanSupplier;

public class WakeChecks {
 static int checks,number;
 static void check(boolean yes,String message){checks++;if(!yes)throw new AssertionError(message);}
 static void await(BooleanSupplier condition,long ms,String message)throws Exception{
  long until=System.nanoTime()+ms*1000000L;
  while(System.nanoTime()<until){Handler.drain();if(condition.getAsBoolean()){check(true,message);return;}Thread.sleep(10);}
  Handler.drain();check(condition.getAsBoolean(),message);
 }
 static class Events implements WakeWordEngine.Callback {
  final AtomicInteger hits=new AtomicInteger();final List<String>states=new CopyOnWriteArrayList<>();
  WakeWordEngine engine;
  public void onWakeDetected(String word){check(AudioRecord.active.get()==0,"Wake callback occurs only after microphone release");check(word.equals("小屁同学"),"Keyword preserved");hits.incrementAndGet();engine.pauseForRecordingSync();}
  public void onStateChanged(boolean listening,String note){states.add(note);}
 }
 static WakeWordEngine create(Events e){
  WakeWordEngine w=new SherpaWakeWordEngine(new Context(new File(System.getProperty("check.dir"),"case-"+(++number))),e);e.engine=w;return w;
 }
 static void close(WakeWordEngine w)throws Exception{
  w.release();java.lang.reflect.Field f=SherpaWakeWordEngine.class.getDeclaredField("workerThread");f.setAccessible(true);Thread worker=(Thread)f.get(w);if(worker!=null)worker.join(3000);Handler.drain();
  check(worker==null||!worker.isAlive(),"Worker terminates on release");
  check(AudioRecord.active.get()==0&&KeywordSpotter.models.get()==0,"Release frees microphone, stream and model");
  check(AudioRecord.sessions.isEmpty()&&AcousticEchoCanceler.active.get()==0,"No microphone session or echo effect remains after release");
 }
 static void lifecycle()throws Exception{
  Events e=new Events();WakeWordEngine w=create(e);
  try{
   w.configureAndStart("小屁同学","xiao pi tong xue",true);
   await(()->OnlineStream.frames.get()>2,3000,"Quiet PCM reaches the keyword model without an RMS gate");
   check(w.diagnosticText().contains("很安静"),"Diagnostics distinguish quiet captured audio");
   check(AudioRecord.lastSource==6&&AudioRecord.lastChannels==2,"Prefer voice-recognition stereo capture");
   w.pauseForRecordingSync();check(AudioRecord.active.get()==0,"Manual recording receives exclusive microphone ownership");
   int opened=AudioRecord.opened.get();Thread.sleep(80);check(AudioRecord.opened.get()==opened,"Recording pause cannot reopen microphone");
   w.setPausedByRecording(false);await(()->AudioRecord.active.get()==1,2000,"Resume after manual recording");
   int beforePlayback=OnlineStream.frames.get(),openBeforePlayback=AudioRecord.opened.get();
   w.setPlaybackSpeech("先把十位和个位分别相加");w.setPausedByPlayback(true);
   await(()->OnlineStream.frames.get()>beforePlayback+2&&AudioRecord.active.get()==1,1800,"Ordinary speech keeps feeding the keyword model while playing");
   check(AudioRecord.opened.get()==openBeforePlayback,"Ordinary playback does not churn the microphone");
   w.setPlaybackSpeech("你可以叫我小屁同学");await(()->AudioRecord.active.get()==0,2000,"A spoken wake word pauses capture to avoid self-waking");
   await(()->e.states.contains("正在播报唤醒词，防止误唤醒"),1000,"The self-wake guard is visible in listener state");
   w.setPlaybackSpeech("接下来一起练习数学");await(()->AudioRecord.active.get()==1,2000,"A safe next speech segment resumes capture during playback");
   w.setPlaybackSpeech("我叫小，屁！同 学。");await(()->AudioRecord.active.get()==0,2000,"Punctuation and spacing cannot bypass spoken-wake-word suppression");
   w.setPausedByPlayback(false);await(()->AudioRecord.active.get()==1,2000,"Playback completion resumes even if its text contained the wake word");
   w.setPausedByLifecycle(true);await(()->AudioRecord.active.get()==0,2000,"Screen/background pause releases microphone");
   w.setPausedByLifecycle(false);await(()->AudioRecord.active.get()==1,2000,"Screen/foreground resume restarts capture");
   int attempts=KeywordSpotter.attempts.get();
   w.configureAndStart("小智老师","xiao zhi lao shi",true);
   await(()->KeywordSpotter.attempts.get()>attempts&&AudioRecord.active.get()==1,2000,"Changing wake word replaces model on its owning thread");
   w.configureAndStart("小屁同学","xiao pi tong xue",false);await(()->AudioRecord.active.get()==0,2000,"Disabled setting stops capture");
   w.configureAndStart("小屁同学","xiao pi tong xue",true);await(()->AudioRecord.active.get()==1,2000,"Re-enabling restarts capture");
   KeywordSpotter.nextKeyword.set("小屁同学");await(()->e.hits.get()==1,2000,"Detected keyword reaches UI callback");
   check(AudioRecord.active.get()==0,"Wake waits for the question recorder");
   w.setPausedByRecording(false);await(()->AudioRecord.active.get()==1,2000,"Question completion restores wake capture");
   int hits=e.hits.get();KeywordSpotter.nextKeyword.set("小屁同学");Thread.sleep(80);Handler.drain();check(e.hits.get()==hits,"Cooldown suppresses an immediate duplicate trigger");
   int before=AudioRecord.opened.get();AudioRecord.failRead.set(true);
   await(()->AudioRecord.opened.get()>before&&AudioRecord.active.get()==1,3000,"Audio read failure automatically recovers");
  }finally{close(w);}
 }
 static void playbackInterruption()throws Exception{
  Events e=new Events();WakeWordEngine w=create(e);
  try{
   w.setPlaybackSpeech("认真听完这一步，再试着算一算");w.setPausedByPlayback(true);
   w.configureAndStart("小屁同学","",true);
   await(()->AudioRecord.active.get()==1,2000,"Listening starts while an ordinary answer is playing");
   KeywordSpotter.nextKeyword.set("小屁同学");
   await(()->e.hits.get()==1,1800,"A user wake word interrupts ordinary answer playback");
   check(AudioRecord.active.get()==0,"Interruption hands microphone to question recording before callback");
   w.setPausedByRecording(false);await(()->AudioRecord.active.get()==1,2000,"Wake listening returns after the interrupting question");
  }finally{KeywordSpotter.nextKeyword.set("");close(w);}
  w=create(new Events());
  try{
   w.setPlaybackSpeech("小屁同学");w.setPausedByPlayback(true);int before=AudioRecord.opened.get();
   w.configureAndStart("小屁同学","",true);Thread.sleep(100);Handler.drain();
   check(AudioRecord.opened.get()==before,"A wake-word announcement cannot start the microphone");
   w.setPlaybackSpeech(null);await(()->AudioRecord.active.get()==1,2000,"An unknown/cleared speech segment can be interrupted");
   w.setPlaybackSpeech("小屁同学");await(()->AudioRecord.active.get()==0,2000,"Returning to an announcement containing the wake word pauses again");
   w.setPausedByPlayback(false);await(()->AudioRecord.active.get()==1,2000,"Finishing the announcement restores listening");
  }finally{close(w);}
 }
 static void echoFallbacks()throws Exception{
  for(String mode:new String[]{"unavailable","available","null","create","enable","enableStatus","query","release","availability"}){
   AcousticEchoCanceler.reset();AcousticEchoCanceler.available=!mode.equals("unavailable");
   AcousticEchoCanceler.createNull=mode.equals("null");AcousticEchoCanceler.createThrows=mode.equals("create");
   AcousticEchoCanceler.enableThrows=mode.equals("enable");AcousticEchoCanceler.enableStatus=mode.equals("enableStatus")?-1:0;
   AcousticEchoCanceler.queryThrows=mode.equals("query");AcousticEchoCanceler.releaseThrows=mode.equals("release");AcousticEchoCanceler.availabilityThrows=mode.equals("availability");
   WakeWordEngine w=create(new Events());int before=OnlineStream.frames.get();
   try{
    w.configureAndStart("小屁同学","",true);
    await(()->OnlineStream.frames.get()>before+2&&AudioRecord.active.get()==1,2500,"AEC "+mode+" permits ordinary PCM capture");
    boolean enabled=mode.equals("available")||mode.equals("release");
    check(w.diagnosticText().contains(enabled?"回声消除：已启用":"回声消除：设备未启用"),"AEC "+mode+" diagnostics reflect its actual enabled state");
    w.setPlaybackSpeech("答案可以分两步来计算");w.setPausedByPlayback(true);int playingFrames=OnlineStream.frames.get();
    await(()->OnlineStream.frames.get()>playingFrames+2,1200,"AEC "+mode+" does not disable playback interruption");
    w.pauseForRecordingSync();check(AcousticEchoCanceler.active.get()==0,"AEC "+mode+" is released with microphone handoff");
    if(mode.equals("unavailable")||mode.equals("availability"))check(AcousticEchoCanceler.calls.get()==0,"Unavailable AEC is not constructed");
    check(AcousticEchoCanceler.created.get()==AcousticEchoCanceler.released.get(),"AEC "+mode+" frees each created effect exactly once");
   }finally{close(w);}
   check(AcousticEchoCanceler.maximum.get()<=1&&AcousticEchoCanceler.violations.get()==0,"AEC "+mode+" has one owner and no double release");
  }
  AcousticEchoCanceler.reset();
 }
 static void initializationRecovery()throws Exception{
  Events e=new Events();WakeWordEngine w=create(e);final int before=KeywordSpotter.attempts.get();KeywordSpotter.failures.set(1);
  try{w.configureAndStart("小屁同学","",true);await(()->KeywordSpotter.attempts.get()>=before+2&&AudioRecord.active.get()==1,4500,"Model initialization failure retries without a settings change");check(e.states.contains("唤醒准备失败，正在重试"),"Model failure is visible to the user");}finally{close(w);}
  w=create(new Events());AudioRecord.failedOpens.set(4);final int opened=AudioRecord.opened.get();
  try{w.configureAndStart("小屁同学","",true);await(()->AudioRecord.opened.get()>=opened+5&&AudioRecord.active.get()==1,3500,"A full unavailable input round is retried automatically");}finally{close(w);}
  String[] expectedModes={"1:2","6:1","1:1"};
  for(int failures=1;failures<=3;failures++){
   final int failed=failures;AudioRecord.openedModes.clear();AudioRecord.failedOpens.set(failed);w=create(new Events());
   try{
    w.configureAndStart("小屁同学","",true);await(()->AudioRecord.active.get()==1,2500,"Next input mode opens after initialization failure");
    check(AudioRecord.openedModes.get(failed).equals(expectedModes[failed-1]),"Fallback respects voice stereo, MIC stereo, voice mono, MIC mono order");
    check(AudioRecord.openedModes.subList(0,failed+1).equals(Arrays.asList("6:2","1:2","6:1","1:1").subList(0,failed+1)),"Only try fallback modes in the established order");
   }finally{close(w);}
  }
  w=create(new Events());AudioRecord.failedStarts.set(1);AudioRecord.openedModes.clear();
  try{
   w.configureAndStart("小屁同学","",true);await(()->AudioRecord.active.get()==1,2500,"Start-recording failure tries the next input mode");
   check(AudioRecord.lastSource==1&&AudioRecord.lastChannels==2,"Start failure falls back to MIC stereo");
  }finally{close(w);}

 }
 static void stereoBoundaries()throws Exception{
  AudioRecord.pcmSamples.set(0);AudioRecord.rightOnlyReads.set(0);OnlineStream.samples.set(0);OnlineStream.badSamples.set(0);AudioRecord.oddReads=true;
  Events e=new Events();WakeWordEngine w=create(e);
  try{
   w.configureAndStart("小屁同学","",true);
   await(()->OnlineStream.frames.get()>0&&AudioRecord.pcmSamples.get()>12000,2500,"Odd-length interleaved stereo input is read across frame boundaries");
   w.pauseForRecordingSync();
   check(AudioRecord.rightOnlyReads.get()>0,"A right-only partial read exercises the channel cursor");
   check(OnlineStream.samples.get()==(AudioRecord.pcmSamples.get()+1)/2,"Feed exactly the left-channel sample count at the true frame rate");
   check(OnlineStream.badSamples.get()==0,"No right/reference-channel sample reaches the keyword model");
  }finally{AudioRecord.oddReads=false;close(w);}
 }
 static void decodeOwnership()throws Exception{
  Events e=new Events();WakeWordEngine w=create(e);
  CountDownLatch entered=new CountDownLatch(1),allow=new CountDownLatch(1);KeywordSpotter.decodeEntered=entered;KeywordSpotter.allowDecode=allow;
  try{
   w.configureAndStart("小屁同学","",true);check(entered.await(2,TimeUnit.SECONDS),"A decode is active");
   w.configureAndStart("小智老师","",true);w.restart();check(KeywordSpotter.models.get()==1,"Reconfiguration keeps decoding model alive");
   allow.countDown();KeywordSpotter.decodeEntered=null;KeywordSpotter.allowDecode=null;
   await(()->AudioRecord.active.get()==1&&w.diagnosticText().contains("小智老师"),2000,"Reconfiguration resumes after decode");
  }finally{allow.countDown();KeywordSpotter.decodeEntered=null;KeywordSpotter.allowDecode=null;close(w);}
 }
 static void burstDetection()throws Exception{
  Events e=new Events();WakeWordEngine w=create(e);
  OnlineStream.burstOnce.set(true);KeywordSpotter.nextKeyword.set("小屁同学");
  try{
   w.configureAndStart("小屁同学","xiao pi tong xue",true);
   // First decode detects the word; the next decode overwrites native result with blank.
   // Production must read and handle the result immediately after each decode.
   await(()->e.hits.get()==1,1800,"Keyword survives multiple decode steps in a single microphone read");
  }finally{OnlineStream.burstOnce.set(false);KeywordSpotter.nextKeyword.set("");close(w);}
 }
 static void tokens()throws Exception{
  Set<String> valid=new HashSet<>();for(String line:Files.readAllLines(Paths.get(System.getProperty("kws.tokens")))){String[] parts=line.split(" ");if(parts.length>1)valid.add(parts[0]);}
  for(String word:new String[]{"小屁同学","小智老师","小智同学","你好小智","小爱同学"}){
   String line=SherpaWakeWordEngine.buildKwsLine(word,"",valid);check(line.endsWith("@"+word),"Preset preserves display word");
   for(String token:line.substring(0,line.indexOf('@')).trim().split(" +"))check(valid.contains(token),"Preset token belongs to the bundled model: "+token);
  }
  check(SherpaWakeWordEngine.buildKwsLine("数学老师","shu4 xue2 lao3 shi1",valid).equals("sh ù x ué l ǎo sh ī @数学老师"),"Numbered-tone custom pinyin uses model tokens");
 }
 public static void main(String[] args)throws Exception{
  tokens();burstDetection();lifecycle();playbackInterruption();initializationRecovery();stereoBoundaries();decodeOwnership();echoFallbacks();
  check(AudioRecord.maximum.get()==1,"Never more than one keyword microphone");
  check(OnlineStream.badSamples.get()==0,"All keyword samples come from the physical left channel");
  check(KeywordSpotter.maximum.get()==1&&KeywordSpotter.violations.get()==0,"JNI creation, decode and release stay on one worker");
  System.out.println("PASS "+checks+" wake lifecycle/resource checks (fake audio and JNI; hardware recognition untested)");
 }
}
'''
}
# Configuration value classes are passive in the real library; preserve their API.
CONFIG = {
 'OnlineTransducerModelConfig': {'Encoder':'String','Decoder':'String','Joiner':'String'},
 'OnlineModelConfig': {'Transducer':'OnlineTransducerModelConfig','Tokens':'String','NumThreads':'int','Debug':'boolean','Provider':'String'},
 'FeatureConfig': {'SampleRate':'int','FeatureDim':'int'},
 'KeywordSpotterConfig': {'FeatConfig':'FeatureConfig','ModelConfig':'OnlineModelConfig','MaxActivePaths':'int','KeywordsFile':'String','KeywordsScore':'float','KeywordsThreshold':'float','NumTrailingBlanks':'int'},
}
for name, setters in CONFIG.items():
    methods = ''.join(f'public void set{key}({kind} value){{}}' for key, kind in setters.items())
    SOURCES[f'com/k2fsa/sherpa/onnx/{name}.java'] = f'package com.k2fsa.sherpa.onnx;public class {name} {{{methods}}}'


def main():
    if BUILD.exists():
        shutil.rmtree(BUILD)
    for name, content in SOURCES.items():
        file = SRC / name
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(content)
    for source_set, filename in (
        ('main', 'WakeWordEngine.java'),
        ('wakeModel', 'SherpaWakeWordEngine.java'),
    ):
        production = ROOT / 'android/app/src' / source_set / 'java/com/lx04/study' / filename
        shutil.copy2(production, SRC / 'com/lx04/study' / filename)
    prepared = BUILD.parent / 'wake-dependencies'
    subprocess.run([sys.executable, str(ROOT / 'android/prepare_dependencies.py'), str(prepared)], check=True)
    classes = BUILD / 'classes'
    classes.mkdir()
    subprocess.run(['javac', '--release', '8', '-encoding', 'UTF-8', '-d', str(classes), *map(str, SRC.rglob('*.java'))], check=True)
    subprocess.run(['java', f'-Dkws.tokens={prepared / "assets/kws/tokens.txt"}', f'-Dcheck.dir={BUILD / "files"}', '-cp', str(classes), 'com.lx04.study.WakeChecks'], check=True, timeout=30)


if __name__ == '__main__':
    main()
