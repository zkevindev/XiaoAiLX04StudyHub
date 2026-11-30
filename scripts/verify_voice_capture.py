#!/usr/bin/env python3
"""Run the actual AudioHelper with deterministic stereo PCM, VAD and clock fakes.

Only synthetic samples are used. No microphone access, network, or user recordings.
"""
from pathlib import Path
import os
import shutil,subprocess
ROOT=Path(__file__).resolve().parent.parent
BUILD=ROOT/'android/build/voice-capture-checks'
SRC=BUILD/'src'
sdk = os.environ.get("ANDROID_HOME") or os.environ.get("ANDROID_SDK_ROOT")
if not sdk:
    raise SystemExit("Set ANDROID_HOME to the Android SDK directory.")
ANDROID = Path(sdk) / "platforms/android-27/android.jar"
SOURCES={
'com/lx04/study/LocalSpeechPcmPlayer.java':r'''
package com.lx04.study;import java.io.File;final class LocalSpeechPcmPlayer {
 interface Listener {void onStarted();void onFinished(boolean started,String error);}
 LocalSpeechPcmPlayer(File source,Listener listener){}
 void start(){throw new AssertionError("Capture tests should not start playback");}
 void stop(){}void setPaused(boolean paused){}
}
''',
'android/content/Context.java':r'''
package android.content;import java.io.*;public class Context {final File dir;public Context(File d){dir=d;d.mkdirs();}public Context getApplicationContext(){return this;}public File getCacheDir(){return dir;}public android.content.res.AssetManager getAssets(){return null;}}
''',
'android/os/Looper.java':'package android.os;public class Looper {public static Looper getMainLooper(){return new Looper();}}',
'android/os/Handler.java':'package android.os;public class Handler {public Handler(Looper l){}public boolean post(Runnable r){r.run();return true;}public boolean postDelayed(Runnable r,long t){return true;}}',
'android/os/SystemClock.java':'package android.os;public class SystemClock {public static volatile long nanos;public static long elapsedRealtime(){return nanos/1000000L;}}',
'android/media/AudioFormat.java':'package android.media;public class AudioFormat {public static final int CHANNEL_IN_MONO=16,CHANNEL_IN_STEREO=12,ENCODING_PCM_16BIT=2;}',
'android/media/MediaRecorder.java':'package android.media;public class MediaRecorder {public static class AudioSource {public static final int MIC=1,VOICE_RECOGNITION=6;}}',
'android/media/AudioRecord.java':r'''
package android.media;
import java.util.*;import java.util.concurrent.atomic.*;import android.os.SystemClock;
public class AudioRecord {
 public static final int STATE_INITIALIZED=1,RECORDSTATE_RECORDING=3,READ_NON_BLOCKING=1;
 public static volatile String scenario="silence";public static volatile int ambient=10,voice=60,maxSamples=Integer.MAX_VALUE;
 public static final AtomicInteger active=new AtomicInteger(),maximum=new AtomicInteger(),pcmSamples=new AtomicInteger(),failedOpens=new AtomicInteger(),failedStarts=new AtomicInteger(),rightOnlyReads=new AtomicInteger();
 public static final List<String> modes=new java.util.concurrent.CopyOnWriteArrayList<>();
 int channels,position,reads;boolean initialized,recording;
 public AudioRecord(int source,int rate,int mask,int format,int buffer){
  if(rate!=16000||format!=2||(mask!=12&&mask!=16))throw new AssertionError("Unexpected PCM configuration");
  channels=mask==12?2:1;modes.add(source+":"+channels);initialized=failedOpens.getAndUpdate(v->Math.max(0,v-1))==0;
 }
 public static void reset(String test,int noise,int speech,int limit){
  if(active.get()!=0)throw new AssertionError("Previous microphone not closed");scenario=test;ambient=noise;voice=speech;maxSamples=limit;pcmSamples.set(0);rightOnlyReads.set(0);modes.clear();failedOpens.set(0);failedStarts.set(0);SystemClock.nanos=0;
 }
 public static int getMinBufferSize(int a,int b,int c){return 4096;}
 public int getState(){return initialized?1:0;}
 public void startRecording(){if(!initialized||failedStarts.getAndUpdate(v->Math.max(0,v-1))>0)throw new IllegalStateException();recording=true;maximum.accumulateAndGet(active.incrementAndGet(),Math::max);}
 public int getRecordingState(){return recording?3:0;}
 public int read(short[] out,int offset,int count,int mode){
  if(mode!=READ_NON_BLOCKING)throw new AssertionError("Recording read must remain bounded");
  if(!recording)return -3;
  if(scenario.equals("no-data")||pcmSamples.get()>=maxSamples){SystemClock.nanos+=20000000L;return 0;}
  int n=Math.min(Math.min(count,new int[]{1,1,3199,3199}[reads++%4]),maxSamples-pcmSamples.get());
  if(channels==2&&n==1&&position%2==1)rightOnlyReads.incrementAndGet();
  for(int i=0;i<n;i++){
   int frame=position/channels;double time=frame/16000.0;
   boolean spoken=scenario.equals("speech-immediate")?time<1.4:scenario.equals("sustained")?time>=.4:scenario.equals("impulse")?time>=.4&&time<.5:scenario.equals("speech")&&time>=.4&&time<1.4;
   short left=(short)(scenario.equals("manual")?1+frame%23:spoken?voice:ambient);
   out[offset+i]=(short)(position++%channels==0?left:20000);
  }
  pcmSamples.addAndGet(n);SystemClock.nanos+=n*1000000000L/(16000*channels);return n;
 }
 public void stop(){if(recording){recording=false;active.decrementAndGet();}}
 public void release(){stop();}
}
''',
'com/lx04/study/VoiceChecks.java':r'''
package com.lx04.study;
import android.content.Context;import android.media.AudioRecord;import android.os.SystemClock;
import java.io.*;import java.nio.*;import java.nio.file.*;import java.util.*;import java.util.concurrent.*;
public class VoiceChecks {
 static int checks,cases;
 static void check(boolean value,String message){checks++;if(!value)throw new AssertionError(message);}
 static class Result implements AudioHelper.VadCallback {
  final CountDownLatch done=new CountDownLatch(1);int starts;boolean heard;File file;
  public void onSpeechStart(){starts++;}public void onLevel(double rms){}
  public void onFinished(File out,boolean speech){check(AudioRecord.active.get()==0,"Callback follows microphone release");file=out;heard=speech;done.countDown();}
 }
 static AudioHelper helper(){return new AudioHelper(new Context(new File(System.getProperty("check.dir"),"case-"+(++cases))));}
 static byte[] wav(File file)throws Exception{
  check(file!=null&&file.exists(),"Voiced recording produces a WAV file");byte[] data=Files.readAllBytes(file.toPath());ByteBuffer b=ByteBuffer.wrap(data).order(ByteOrder.LITTLE_ENDIAN);
  check(new String(data,0,4,"US-ASCII").equals("RIFF")&&new String(data,8,4,"US-ASCII").equals("WAVE"),"WAV RIFF header");
  check(b.getShort(22)==1&&b.getInt(24)==16000&&b.getInt(28)==32000&&b.getShort(34)==16,"WAV has the actual mono 16kHz PCM clock");
  check(b.getInt(40)==data.length-44,"WAV data length matches saved bytes");return data;
 }
 static Result auto(String mode,int noise,int speech)throws Exception{
  AudioRecord.reset(mode,noise,speech,Integer.MAX_VALUE);AudioHelper h=helper();Result r=new Result();check(h.startAutoVadRecording(r),"Automatic recording starts");
  check(r.done.await(3,TimeUnit.SECONDS),"Automatic recording finishes within a bounded interval");h.stopRecording();check(!h.isRecording()&&AudioRecord.active.get()==0,"VAD completion releases all recording resources");
  check(AudioRecord.modes.get(0).equals("6:2"),"Prefer voice recognition stereo");return r;
 }
 static void vad()throws Exception{
  for(int noise:new int[]{10,20,35}){
   Result r=auto("silence",noise,noise);check(!r.heard&&r.file==null&&r.starts==0,"Long quiet input is not mislabeled speech and cannot be sent to ASR");
  }
  for(int[] levels:new int[][]{{10,50},{20,60},{35,100}}){
   Result r=auto("speech",levels[0],levels[1]);check(r.heard&&r.starts==1,"Low-amplitude speech triggers VAD once");
   byte[] data=wav(r.file);long duration=(data.length-44)*1000L/32000;
   check(Math.abs(duration-SystemClock.elapsedRealtime())<=1,"Saved duration equals the real recording duration");
   check(duration>=2500&&duration<=2900,"Stop after voice followed by 1.3 seconds of silence");
   ByteBuffer b=ByteBuffer.wrap(data).order(ByteOrder.LITTLE_ENDIAN);for(int i=44;i<data.length;i+=2){int value=b.getShort(i);check(value==levels[0]||value==levels[1],"Reference channel never enters a VAD WAV");}
  }
  for(int level:new int[]{50,80,100}){Result r=auto("speech-immediate",10,level);check(r.heard&&r.starts==1,"Speech starting with the first frame remains detectable");wav(r.file);}
  Result impulse=auto("impulse",10,600);check(!impulse.heard&&impulse.file==null,"One short loud impulse is not treated as sustained speech");
  Result noData=auto("no-data",10,60);check(!noData.heard&&noData.file==null,"An unavailable PCM stream ends without a spurious upload");
  Result sustained=auto("sustained",10,60);check(sustained.heard&&SystemClock.elapsedRealtime()>=8500&&SystemClock.elapsedRealtime()<=8700,"Sustained speech respects the maximum recording duration");
  AudioRecord.reset("silence",10,10,16000);AudioHelper h=helper();Result shortQuiet=new Result();h.startAutoVadRecording(shortQuiet);
  long deadline=System.nanoTime()+2000000000L;while(AudioRecord.pcmSamples.get()<16000&&System.nanoTime()<deadline)Thread.yield();h.stopRecording();
  check(shortQuiet.done.await(1,TimeUnit.SECONDS)&&!shortQuiet.heard&&shortQuiet.file==null,"Stopping a short quiet listening window does not send ASR audio");
 }
 static void manual()throws Exception{
  for(int failed=0;failed<4;failed++){
   final int limit=failed<2?32000:16000;AudioRecord.reset("manual",10,60,limit);AudioRecord.failedOpens.set(failed);AudioHelper h=helper();check(h.startRecording(),"Manual recording opens an available input");
   long deadline=System.nanoTime()+2000000000L;while(AudioRecord.pcmSamples.get()<limit&&System.nanoTime()<deadline)Thread.yield();
   File out=h.stopRecording();check(AudioRecord.active.get()==0&&!h.isRecording(),"Manual stop releases the microphone before returning");
   byte[] data=wav(out);check(data.length==32044,"One second of stereo capture writes one second of mono WAV");
   ByteBuffer b=ByteBuffer.wrap(data).order(ByteOrder.LITTLE_ENDIAN);for(int i=0;i<16000;i++)check(b.getShort(44+i*2)==1+i%23,"Manual PCM preserves left-channel sample order across odd chunks");
   String[] order={"6:2","1:2","6:1","1:1"};check(AudioRecord.modes.equals(Arrays.asList(order).subList(0,failed+1)),"Recording input fallback follows the established order");
   if(failed<2)check(AudioRecord.rightOnlyReads.get()>0,"Odd chunks include a right-only partial read");
   AudioRecord.failedOpens.set(4);check(!h.startRecording()&&h.stopRecording()==null,"An open failure cannot return a previous recording");
  }
  AudioRecord.reset("manual",10,60,32000);AudioRecord.failedStarts.set(1);AudioHelper h=helper();check(h.startRecording(),"A failed recording start uses the next input");h.stopRecording();check(AudioRecord.active.get()==0,"Start failure fallback does not leak a microphone");
 }
 public static void main(String[] args)throws Exception{vad();manual();check(AudioRecord.maximum.get()==1,"At most one recording microphone is open");System.out.println("PASS "+checks+" voice capture assertions (actual AudioHelper; synthetic PCM and clock)");}
}
'''
}
def main():
 if BUILD.exists():shutil.rmtree(BUILD)
 for name,content in SOURCES.items():
  path=SRC/name;path.parent.mkdir(parents=True,exist_ok=True);path.write_text(content)
 shutil.copy2(ROOT/'android/app/src/main/java/com/lx04/study/AudioHelper.java',SRC/'com/lx04/study/AudioHelper.java')
 classes=BUILD/'classes';classes.mkdir()
 subprocess.run(['javac','--release','8','-cp',str(ANDROID),'-d',str(classes),*map(str,SRC.rglob('*.java'))],check=True)
 subprocess.run(['java',f'-Dcheck.dir={BUILD/"files"}','-cp',str(classes)+':'+str(ANDROID),'com.lx04.study.VoiceChecks'],check=True,timeout=30)
if __name__=='__main__':main()
