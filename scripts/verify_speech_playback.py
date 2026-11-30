#!/usr/bin/env python3
"""Exercise shipping playback and text-response cancellation without audio/network."""
from pathlib import Path
import os
import shutil, subprocess, sys
ROOT=Path(__file__).resolve().parent.parent
sys.path.insert(0,str(ROOT/'scripts'))
from verify_learning_flow import method
from verify_voice_capture import SOURCES as CAPTURE
from verify_voice_overlay import SOURCES as OVERLAY, JAR
BUILD=ROOT/'android/build/speech-playback-checks'
sdk = os.environ.get("ANDROID_HOME") or os.environ.get("ANDROID_SDK_ROOT")
if not sdk:
    raise SystemExit("Set ANDROID_HOME to the Android SDK directory.")
ANDROID = Path(sdk) / "platforms/android-27/android.jar"

MEDIA={
'com/lx04/study/LocalSpeechPcmPlayer.java':r'''
package com.lx04.study;
import java.io.File;
import java.util.concurrent.CopyOnWriteArrayList;
final class LocalSpeechPcmPlayer {
 interface Listener {void onStarted();void onFinished(boolean started,String error);}
 static final CopyOnWriteArrayList<LocalSpeechPcmPlayer> created=new CopyOnWriteArrayList<>();
 final File source;
 final Listener listener;
 boolean stopped,paused,started;
 LocalSpeechPcmPlayer(File source,Listener listener){this.source=source;this.listener=listener;}
 void start(){created.add(this);}
 void stop(){stopped=true;}
 void setPaused(boolean paused){this.paused=paused;}
 void ready(){started=true;listener.onStarted();}
 void finish(String error){listener.onFinished(started,error);}
}
''',
'android/content/Context.java':r'''
package android.content;import java.io.*;public class Context {final File dir;public Context(File d){dir=d;d.mkdirs();}public Context getApplicationContext(){return this;}public File getCacheDir(){return dir;}public android.content.res.AssetManager getAssets(){return new android.content.res.AssetManager();}}
''',
'android/content/res/AssetManager.java':r'''
package android.content.res;public class AssetManager {public java.io.InputStream open(String name)throws java.io.IOException{return new java.io.FileInputStream(new java.io.File(System.getProperty("checks.assets"),name));}}
''',
'android/os/Handler.java':r'''
package android.os;import java.util.*;public class Handler {public static boolean queued;static final Queue<Runnable> pending=new ArrayDeque<>();public Handler(Looper l){}public boolean post(Runnable r){if(queued)pending.add(r);else r.run();return true;}public boolean postDelayed(Runnable r,long t){return true;}public static void drain(){while(!pending.isEmpty())pending.remove().run();}}
''',

'android/media/AudioAttributes.java':'package android.media;public class AudioAttributes {public static final int USAGE_MEDIA=1,USAGE_VOICE_COMMUNICATION=2,CONTENT_TYPE_SPEECH=1;public int usage;public static class Builder {private final AudioAttributes attrs=new AudioAttributes();public Builder setUsage(int n){attrs.usage=n;return this;}public Builder setContentType(int n){return this;}public AudioAttributes build(){return attrs;}}}',
'android/net/Uri.java':'package android.net;public class Uri {private final String value;private Uri(String value){this.value=value;}public static Uri parse(String value){return new Uri(value);}public String toString(){return value;}}',
'android/media/AudioManager.java':'package android.media;public class AudioManager {public static final int STREAM_MUSIC=3;}',
'android/media/ToneGenerator.java':'package android.media;public class ToneGenerator {public static final int TONE_PROP_ACK=1;public ToneGenerator(int a,int b){}public void startTone(int a,int b){}public void release(){}}',
'android/media/MediaPlayer.java':r'''
package android.media;import java.util.*;
public class MediaPlayer {
 public interface OnPreparedListener {void onPrepared(MediaPlayer p);}public interface OnCompletionListener{void onCompletion(MediaPlayer p);}public interface OnErrorListener{boolean onError(MediaPlayer p,int w,int x);}
 public static final List<MediaPlayer> created=Collections.synchronizedList(new ArrayList<MediaPlayer>());
 public boolean playing,released;public volatile boolean prepareRequested;public int starts;public String source="";public int usage;public Map<String,String> headers;OnPreparedListener prepare;OnCompletionListener complete;OnErrorListener error;
 public MediaPlayer(){created.add(this);}public void setAudioAttributes(AudioAttributes a){usage=a.usage;}public void setDataSource(android.content.Context c,android.net.Uri u,Map<String,String> h)throws Exception{headers=h;setDataSource(u.toString());}public void setDataSource(String u)throws Exception{source=u;if(u.contains("broken"))throw new Exception("synthetic source failure");}
 public void setOnPreparedListener(OnPreparedListener l){prepare=l;}public void setOnCompletionListener(OnCompletionListener l){complete=l;}public void setOnErrorListener(OnErrorListener l){error=l;}
 public void prepareAsync(){prepareRequested=true;}public void start(){if(released)throw new IllegalStateException();playing=true;starts++;}public void pause(){playing=false;}public boolean isPlaying(){return playing;}public void stop(){playing=false;}public void release(){released=true;playing=false;}
 public void ready(){if(prepare!=null)prepare.onPrepared(this);}public void done(){playing=false;if(complete!=null)complete.onCompletion(this);}public void fail(){if(error!=null)error.onError(this,1,2);}
}
''',
'com/lx04/study/PlaybackChecks.java':r'''
package com.lx04.study;
import android.content.Context;import android.media.MediaPlayer;import java.io.*;import java.net.*;import java.util.*;import java.util.concurrent.*;import java.util.concurrent.atomic.*;
public class PlaybackChecks {
 static int checks;static void check(boolean p,String m){checks++;if(!p)throw new AssertionError(m);}static MediaPlayer last(){return MediaPlayer.created.get(MediaPlayer.created.size()-1);}
 static void await(CountDownLatch latch,String message){try{check(latch.await(2,TimeUnit.SECONDS),message);}catch(InterruptedException e){throw new AssertionError(e);}}
 static void awaitPlayer(int count,String message){
  long end=System.nanoTime()+TimeUnit.SECONDS.toNanos(2);
  while((MediaPlayer.created.size()<count||!last().prepareRequested)&&System.nanoTime()<end){try{Thread.sleep(5);}catch(InterruptedException e){throw new AssertionError(e);}}
  check(MediaPlayer.created.size()==count&&last().prepareRequested,message);
 }
 static LocalSpeechPcmPlayer awaitPcm(int count){
  long end=System.nanoTime()+TimeUnit.SECONDS.toNanos(2);
  while(LocalSpeechPcmPlayer.created.size()<count&&System.nanoTime()<end){
   try{Thread.sleep(5);}catch(InterruptedException e){throw new AssertionError(e);}
  }
  check(LocalSpeechPcmPlayer.created.size()==count,"Completed local WAV opens exactly one PCM player");
  return LocalSpeechPcmPlayer.created.get(count-1);
 }
 static void teacherSpeech(AudioHelper audio){
  CountDownLatch requested=new CountDownLatch(1),finishClip=new CountDownLatch(1),startedOld=new CountDownLatch(1),cancelledOld=new CountDownLatch(1);
  AtomicInteger requests=new AtomicInteger(),staleCallbacks=new AtomicInteger();
  List<String> ttsRequests=Collections.synchronizedList(new ArrayList<>());
  URL.setURLStreamHandlerFactory(proto->!"http".equals(proto)?null:new URLStreamHandler(){
   @Override protected URLConnection openConnection(URL url){return new HttpURLConnection(url){
    final String path=url.getPath();
    final String query=url.getQuery();
    final boolean tts=path.equals("/api/v1/tts");
    final boolean wav=tts&&query.contains("format=wav")&&!query.contains("legacy");
    final boolean truncated=tts&&query.contains("truncated");
    public void connect(){}public boolean usingProxy(){return false;}
    public void disconnect(){if(path.endsWith("/cancelled"))cancelledOld.countDown();}
    public int getResponseCode(){requests.incrementAndGet();if(tts)ttsRequests.add(query);return 200;}
    public String getContentType(){return wav?"audio/wav":"audio/mpeg";}
    public int getContentLength(){return wav?46:(path.endsWith("/short")||truncated?12:8);}
    public InputStream getInputStream(){
     if(path.endsWith("/whole")){requested.countDown();await(finishClip,"first reply can complete");}
     if(path.endsWith("/cancelled")){
      startedOld.countDown();
      while(cancelledOld.getCount()!=0){try{cancelledOld.await();}catch(InterruptedException ignored){}}
     }
     if(wav){
      byte[] sample=new byte[46];
      byte[] header={'R','I','F','F',(byte)(truncated?40:38),0,0,0,'W','A','V','E'};
      System.arraycopy(header,0,sample,0,header.length);
      return new ByteArrayInputStream(sample);
     }
     return new ByteArrayInputStream(new byte[8]);
    }
   };}
  });
  String base="http://fixture.invalid";
  int before=MediaPlayer.created.size();
  audio.playTeacherReply(base+"/whole","试读",null);
  await(requested,"reply starts downloading off the calling thread");
  audio.playTeacherReply(base+"/whole","试读",null);
  check(audio.isPlaybackPending()&&MediaPlayer.created.size()==before,"No MediaPlayer is opened until the whole reply is available");
  finishClip.countDown();
  awaitPlayer(before+1,"The completed clip opens one player");
  MediaPlayer reply=last();
  check(new File(reply.source).isFile()&&requests.get()==1,"A second pending replay does not re-request the reply");
  reply.ready();reply.done();
  audio.playTeacherReply(base+"/whole","试读",null);
  check(last()!=reply&&last().source.equals(reply.source)&&requests.get()==1,"Replay reuses the complete local file");
  audio.stopPlayback();

  CountDownLatch failed=new CountDownLatch(1);
  int beforeShort=MediaPlayer.created.size();
  audio.playTeacherReply(base+"/short","截断",(play,error)->{if(!play&&error!=null)failed.countDown();});
  await(failed,"Truncated download reports failure");
  check(beforeShort==MediaPlayer.created.size()&&!audio.isPlaybackPending(),"A truncated reply never falls back to network streaming");

  audio.playTeacherReply(base+"/cancelled","上一条",(p,e)->staleCallbacks.incrementAndGet());
  await(startedOld,"Obsolete clip is already blocked in its HTTP request");
  audio.playTeacherReply(base+"/latest","最新一条",null);
  await(cancelledOld,"Superseding a teacher reply explicitly disconnects its HTTP transfer");
  awaitPlayer(beforeShort+1,"New reply can immediately download while old one is canceled");
  check(staleCallbacks.get()==0&&audio.getPlaybackText().equals("最新一条"),"Only latest ordinary teacher reply can speak");
  audio.stopPlayback();

  ordinaryTts(audio,base+"/api/v1/tts",ttsRequests);
 }
 static void ordinaryTts(AudioHelper audio,String endpoint,List<String> requests){
  int before=MediaPlayer.created.size();
  int beforePcm=LocalSpeechPcmPlayer.created.size();
  List<String> events=new ArrayList<>();
  List<Boolean> activity=new CopyOnWriteArrayList<>();
  audio.setPlaybackLifecycleListener(activity::add);
  String url=endpoint+"?text=hello%26world&token=encoded%2Btoken";
  audio.playUrl(url,(playing,error)->events.add(playing+":"+error));
  LocalSpeechPcmPlayer wav=awaitPcm(beforePcm+1);
  check(wav.source.getName().endsWith(".wav")&&wav.source.length()==46&&MediaPlayer.created.size()==before,
      "Negotiated speech uses the complete local WAV as PCM");
  check(audio.isPlaybackPending()&&!audio.isPlaying()&&!audio.togglePause(),
      "Waiting for the PCM player keeps the pending state");
  check(requests.equals(Arrays.asList("text=hello%26world&token=encoded%2Btoken&format=wav")),
      "Opting into WAV preserves the encoded speech and device token");

  wav.ready();
  check(audio.isPlaying()&&!audio.isPlaybackPending()&&events.equals(Arrays.asList("true:null")),
      "PCM start changes the playing state and invokes the existing callback");
  check(!audio.togglePause()&&wav.paused&&!audio.isPlaying(),"PCM pauses in place");
  check(audio.togglePause()&&!wav.paused&&audio.isPlaying(),"PCM resumes in place");
  wav.finish(null);
  check(!audio.isPlaying()&&!audio.isPlaybackPending()&&events.equals(Arrays.asList("true:null","false:null")),
      "A completed PCM clip reports idle and finishes exactly once");
  check(activity.equals(Arrays.asList(true,false,true,false)),
      "The wake lifecycle follows PCM playback, pause, resume and completion");

  audio.playUrl(url,(playing,error)->events.add("stale"));
  LocalSpeechPcmPlayer stale=awaitPcm(beforePcm+2);
  check(stale.source.equals(wav.source)&&requests.size()==1,"Repeat TTS playback is cached under the WAV representation");
  audio.playUrl(url,null);
  LocalSpeechPcmPlayer replacement=awaitPcm(beforePcm+3);
  stale.ready();stale.finish("obsolete");
  check(stale.stopped&&audio.isPlaybackPending()&&!events.contains("stale"),
      "A replaced PCM clip cannot start, play or finish the current clip");
  replacement.finish("startup failed");
  awaitPlayer(before+1,"A PCM setup failure falls back before playback");
  check(last().source.equals(wav.source.getAbsolutePath()),"Fallback uses the same complete local WAV");
  audio.stopPlayback();

  audio.playUrl(url,(playing,error)->events.add(playing+":"+error));
  LocalSpeechPcmPlayer interrupted=awaitPcm(beforePcm+4);
  interrupted.ready();interrupted.finish("write failed");
  check(MediaPlayer.created.size()==before+1&&!audio.isPlaying()&&events.get(events.size()-1).equals("false:write failed"),
      "A PCM failure after speech begins reports the error and avoids replaying words");

  int beforeLegacy=MediaPlayer.created.size();
  audio.playTeacherReply(endpoint+"?text=legacy","legacy",null);
  awaitPlayer(beforeLegacy+1,"A server that ignores WAV requests can still speak");
  MediaPlayer legacy=last();
  check(legacy.source.endsWith(".mp3")&&new File(legacy.source).length()==8&&requests.size()==2
      &&LocalSpeechPcmPlayer.created.size()==beforePcm+4,
      "A complete legacy MP3 is kept apart from the WAV cache without a redundant download");
  audio.stopPlayback();

  int beforeTruncated=MediaPlayer.created.size();
  CountDownLatch failed=new CountDownLatch(1);
  audio.playUrl(endpoint+"?text=truncated",(playing,error)->{
   if(!playing&&error!=null)failed.countDown();
  });
  await(failed,"Malformed WAV and truncated MP3 fallback are rejected");
  check(MediaPlayer.created.size()==beforeTruncated&&!audio.isPlaybackPending(),
      "A truncated WAV fallback never opens a network MediaPlayer");
  check(requests.subList(2,4).equals(Arrays.asList("text=truncated&format=wav","text=truncated")),
      "Fallback uses the original TTS URL and requires a complete MP3 download");
 }
 static void taskCompletionSound(AudioHelper audio) {
  audio.playChime();
  MediaPlayer notification = last();
  check(notification.source.endsWith("sfx_chime_v2.wav"), "Generic notifications retain their existing sound");
  notification.ready();
  notification.done();

  audio.playTaskComplete();
  MediaPlayer taskSound = last();
  File taskWav = new File(taskSound.source);
  check(taskWav.getName().equals("sfx_task_complete_v1.wav") && taskWav.isFile()
      && taskSound.usage == android.media.AudioAttributes.USAGE_MEDIA,
      "Task completion uses a distinct local sound at the user's media volume");
  check(taskWav.length() > 22050 && taskWav.length() < 33075,
      "Task completion sound lasts between half and three-quarter of a second");
  taskSound.ready();
  taskSound.done();
  check(taskSound.starts == 1 && taskSound.released, "Task completion sound plays once and releases its player");
 }
 public static void main(String[]args){
  AudioHelper h=new AudioHelper(new Context(new File(System.getProperty("checks.dir"))));List<String>events=new ArrayList<>();
  h.playUrl("first",(p,e)->events.add("first:"+p));MediaPlayer first=last();
  h.stopPlayback();first.ready();first.done();first.fail();check(first.released&&first.starts==0&&events.isEmpty(),"Stopped preparing audio cannot start or deliver stale callbacks");
  h.playUrl("old",(p,e)->events.add("old:"+p));MediaPlayer old=last();h.playUrl("current",(p,e)->events.add("current:"+p));MediaPlayer current=last();
  old.ready();old.done();old.fail();check(old.released&&old.starts==0&&events.isEmpty(),"Replacing player ignores every old callback");current.ready();check(current.starts==1&&h.isPlaying()&&events.equals(Arrays.asList("current:true")),"Only current player starts");
  check(!h.togglePause()&&!h.isPlaying(),"Toggle pauses current player");check(h.togglePause()&&h.isPlaying(),"Toggle resumes current player");h.stopPlayback();check(current.released&&!h.isPlaying(),"Explicit interrupt releases current player immediately");
  h.playUrl("okay",null);MediaPlayer okay=last();okay.ready();h.playUrl("",null);check(okay.released&&!h.isPlaying(),"Empty replacement cannot leave previous audio speaking");
  h.playUrl("https://fake.invalid/tts?text=%E4%BD%A0%E5%A5%BD%20%E5%90%8C%E5%AD%A6&lang=zh",null);check(h.getPlaybackText().equals("你好 同学"),"Legacy TTS URL exposes decoded spoken text for self-wake protection");
  h.playUrl("https://fake.invalid/reply.mp3","明确的回答内容",null);check(h.getPlaybackText().equals("明确的回答内容"),"Explicit response text stays paired with its player");h.stopPlayback();check(h.getPlaybackText().isEmpty(),"Stop clears previous response text");
  List<Boolean>life=new ArrayList<>();h.setPlaybackLifecycleListener(life::add);android.os.Handler.queued=true;
  h.playUrl("older","旧内容",null);h.stopPlayback();h.playUrl("newer","新内容",null);android.os.Handler.drain();check(life.equals(Arrays.asList(true)),"Queued lifecycle changes cannot pause/resume KWS for an obsolete player");
  life.clear();h.stopPlayback();android.os.Handler.drain();check(life.equals(Arrays.asList(false)),"Latest stop publishes the final idle state");android.os.Handler.queued=false;
  h.playMusicUrl("https://fake.invalid/song.mp3",null);MediaPlayer music=last();music.ready();h.stopSpeechPlayback();check(h.isPlaying()&&!music.released,"Page-level speech stop preserves background music");h.stopPlayback();check(music.released,"Explicit interruption still stops music");
  h.playAsset("pinyin/initials/b.mp3","声母 b 呼读",null);MediaPlayer local=last();check(local.source.endsWith("asset_audio/b.mp3")&&h.getPlaybackText().equals("声母 b 呼读"),"Initial call-reading plays the copied local recording rather than example TTS");local.ready();h.stopPlayback();
  h.playVoiceUrl("https://fake.invalid/api/v1/tts?text=reply","回答","device-key",null);MediaPlayer voice=last();
  check(voice.usage==android.media.AudioAttributes.USAGE_VOICE_COMMUNICATION,"Voice playback uses the communication route");
  check("device-key".equals(voice.headers.get("X-Device-Token"))&&!voice.source.contains("device-key"),"Voice reply uses a device header and a clean URL");h.stopPlayback();
  taskCompletionSound(h);
  h.playUrl("broken","失败内容",null);MediaPlayer broken=last();check(broken.released&&!h.isPlaying(),"A data-source failure releases the failed native player");
  teacherSpeech(h);h.close();
  System.out.println("PASS "+checks+" media-player playback checks (real AudioHelper, fake player)");
 }
}
'''
}

EXTRA=r'''
 static SpeechChecks textPage(){SpeechChecks c=new SpeechChecks();c.currentPage=c.renderedPage="ai";c.activeAiQTv=new TextView("question");return c;}
 static void textCancellation(){
  SpeechChecks newQuestion=textPage();newQuestion.audio.playUrl("old spoken answer",null);newQuestion.askDeepSeekText("new question","general",newQuestion.activeAiQTv,new TextView("answer"));check(!newQuestion.audio.playing,"A new text question interrupts the currently speaking answer immediately");
  SpeechChecks music=textPage();music.audio.playMusicUrl("background music",null);music.currentPage="home";music.beginPage();check(music.audio.playing,"Leaving a page does not stop explicitly tagged background music");
  SpeechChecks playing=textPage();playing.audio.playUrl("already speaking",null);playing.currentPage="home";playing.beginPage();check(!playing.audio.playing,"Leaving AI page stops an already speaking answer immediately");
  for(int timing=0;timing<3;timing++){
   SpeechChecks c=textPage();TextView q=c.activeAiQTv,a=new TextView("answer");c.askDeepSeekText("synthetic question","general",q,a);
   if(timing>0)c.bg.runAll();if(timing==2)c.ui.drain();c.currentPage="home";c.beginPage();c.bg.runAll();c.ui.drain();
   check(!c.audio.playing,"Late text reply cannot speak after leaving at async boundary "+timing);
  }
  SpeechChecks profile=textPage();profile.askDeepSeekText("synthetic","general",profile.activeAiQTv,new TextView("answer"));profile.bg.runAll();profile.profile="different";profile.ui.drain();check(profile.audio.plays==0,"Old-account reply cannot speak in new profile");
  SpeechChecks interrupt=textPage();interrupt.askDeepSeekText("synthetic","general",interrupt.activeAiQTv,new TextView("answer"));interrupt.bg.runAll();interrupt.cancelVoiceInteraction();interrupt.ui.drain();check(interrupt.audio.plays==0,"Interrupted pending text answer cannot resume playback on same page");
  for(String overlay:new String[]{"pet","night"}){
   SpeechChecks hidden=textPage();TextView answer=new TextView("answer");hidden.askDeepSeekText("pending question","general",hidden.activeAiQTv,answer);hidden.bg.runAll();
   if(overlay.equals("pet"))hidden.petOverlayActive=true;else hidden.nightModeActive=true;
   check(!hidden.isVoiceTarget(hidden.activeAiQTv),"Full AI page is not a voice target under "+overlay+" overlay");
   hidden.cancelVoiceInteraction();hidden.ui.drain();
   check(hidden.audio.plays==0&&!hidden.audio.playing,"Late AI answer cannot speak under "+overlay+" overlay");
   check(hidden.lastAiA.equals("old answer")&&hidden.lastAiAudioUrl.isEmpty(),"Late AI answer cannot rewrite history under "+overlay+" overlay");
  }
  SpeechChecks c=textPage();TextView a=new TextView("answer");c.backend.response.put("answer_text","first");c.askDeepSeekText("first","general",c.activeAiQTv,a);c.bg.runAll();c.backend.response.put("answer_text","newest");c.askDeepSeekText("second","general",c.activeAiQTv,a);c.bg.runAll();c.ui.drain();check(c.audio.plays==1&&a.text.equals("newest"),"Only latest same-page text request can speak");
  SpeechChecks duplicate=textPage();TextView answer=new TextView("answer");duplicate.askDeepSeekText("same","general",duplicate.activeAiQTv,answer);duplicate.bg.runAll();duplicate.askDeepSeekText("same","general",duplicate.activeAiQTv,answer);duplicate.bg.runAll();duplicate.ui.drain();
  check(duplicate.backend.calls==1&&duplicate.audio.plays==1,"Repeated question taps while its reply is pending are coalesced");
  duplicate.askDeepSeekText("same","general",duplicate.activeAiQTv,answer);duplicate.bg.runAll();duplicate.ui.drain();check(duplicate.backend.calls==2,"Completed question can still be asked again");
 }
 public static void main(String[]args)throws Exception{textCancellation();System.out.println("PASS "+checks+" text/page playback checks (shipping Activity methods, fake API/UI)");}
'''

def main():
 if BUILD.exists():shutil.rmtree(BUILD)
 sources=dict(CAPTURE);sources.pop('com/lx04/study/VoiceChecks.java');sources.update(MEDIA)
 for name,value in OVERLAY.items():
  if name.endswith('VoiceOverlayChecks.java'):continue
  sources[name]=value
 raw=OVERLAY['com/lx04/study/VoiceOverlayChecks.java'].replace('VoiceOverlayChecks','SpeechChecks')
 raw=raw.replace('long voiceSessionVersion,','long pendingAiTextAttempt=-1L,voiceSessionVersion,',1)
 # Extend the shared fake only where its current version lacks our playback API.
 raw=raw.replace('boolean recording,playing,failStart;', 'boolean recording,playing,failStart,musicPlayback;')
 if 'void playMusicUrl(' not in raw:
  raw=raw.replace('void stopPlayback(){', 'void playMusicUrl(String url,PlayCallback cb){playUrl(url,cb);musicPlayback=true;}void stopPlayback(){',1)
 if 'void stopSpeechPlayback(' not in raw:
  raw=raw.replace('void stopPlayback(){', 'void stopSpeechPlayback(){if(!musicPlayback)stopPlayback();}void stopPlayback(){',1)
 else:
  raw=raw.replace('void stopSpeechPlayback(){stopPlayback();}', 'void stopSpeechPlayback(){if(!musicPlayback)stopPlayback();}',1)
 if 'void stopPlayback(){musicPlayback=false;' not in raw:
  raw=raw.replace('void stopPlayback(){', 'void stopPlayback(){musicPlayback=false;',1)
 if 'void playUrl(String url,String ' not in raw:
  raw=raw.replace('void playUrl(String url,PlayCallback cb){', 'void playUrl(String url,String text,PlayCallback cb){playUrl(url,cb);}void playUrl(String url,PlayCallback cb){',1)
 if 'void playUrl(String url,PlayCallback cb){musicPlayback=false;' not in raw:
  raw=raw.replace('void playUrl(String url,PlayCallback cb){', 'void playUrl(String url,PlayCallback cb){musicPlayback=false;',1)
 if 'JSONObject chatAsk(' not in raw:
  raw=raw.replace('JSONObject voiceAsk(File f,String subject,String grade)throws Exception{','JSONObject chatAsk(String question,String subject,String grade)throws Exception{backend.calls++;if(backend.duringAsk!=null)backend.duringAsk.run();if(backend.fail)throw new IOException("offline");return backend.response;}JSONObject voiceAsk(File f,String subject,String grade)throws Exception{',1)
 start=raw.index(' public static void main(String[]args)');end=raw.index('\n}',start)
 raw=raw[:start]+EXTRA+raw[end:]
 activity=(ROOT/'android/app/src/main/java/com/lx04/study/MainActivity.java').read_text()
 names=['handleWakeWordTriggered','isVoiceOverlay','isVoiceTarget','cancelVoiceInteraction','dismissVoiceOverlay','clearVoiceOverlay','showVoiceOverlay','startHandsFreeVoiceAsk','submitVoiceQuestion','isCurrent','cancelHomeReturn','beginPage','stopVoicePage','askDeepSeekText']
 methods='\n'.join(method(activity,n) for n in names)
 pause=activity.replace('    protected void onPause(', '    private void onPause(')
 methods+='\n'+method(pause,'onPause').replace('private void onPause(', 'protected void onPause(',1)
 sources['com/lx04/study/SpeechChecks.java']=raw.replace('// PRODUCTION_METHODS',methods)
 src=BUILD/'src'
 for name,content in sources.items():
  target=src/name;target.parent.mkdir(parents=True,exist_ok=True);target.write_text(content)
 shutil.copy2(ROOT/'android/app/src/main/java/com/lx04/study/AudioHelper.java',src/'com/lx04/study/AudioHelper.java')
 fixture=BUILD/'fixtures/assets/pinyin/initials';fixture.mkdir(parents=True)
 shutil.copy2(ROOT/'android/app/src/main/assets/pinyin/initials/b.mp3',fixture/'b.mp3')
 classes=BUILD/'classes';classes.mkdir()
 cp=str(JAR)+':'+str(ANDROID)
 subprocess.run(['javac','--release','8','-Xlint:-options','-encoding','UTF-8','-cp',cp,'-d',str(classes),*map(str,src.rglob('*.java'))],check=True)
 for name in ('PlaybackChecks','SpeechChecks'):
  subprocess.run(['java','-Dchecks.dir='+str(BUILD/'fixtures'),'-Dchecks.assets='+str(BUILD/'fixtures/assets'),'-cp',str(classes)+':'+cp,'com.lx04.study.'+name],check=True)
if __name__=='__main__':main()
