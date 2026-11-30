#!/usr/bin/env python3
"""Execute shipping voice overlay methods with deterministic JVM UI/audio/API fakes.

No device, microphone, network request or personal audio. Methods are extracted from
MainActivity at run time, including cancellation and async response guards.
"""
from pathlib import Path
import shutil
import subprocess
import sys

ROOT=Path(__file__).resolve().parent.parent
sys.path.insert(0,str(ROOT/'scripts'))
from verify_learning_flow import method
BUILD=ROOT/'android/build/voice-overlay-checks'
SRC=BUILD/'src'
JAR=ROOT/'android/build/test-lib/json-20240303.jar'
SOURCES={
'android/graphics/drawable/ColorDrawable.java':'package android.graphics.drawable; public class ColorDrawable {public ColorDrawable(int c){}}',
'com/lx04/study/VoiceOverlayChecks.java':r'''
package com.lx04.study;
import java.io.*;
import java.util.*;
import java.util.concurrent.Executor;
import org.json.*;

class Base {protected void onPause(){}}
public class VoiceOverlayChecks extends Base {
 static int checks;
 static void check(boolean pass,String note){checks++;if(!pass)throw new AssertionError(note);}
 static class View {static final int VISIBLE=0,GONE=8;interface OnClickListener{void onClick(View v);}OnClickListener click;void setOnClickListener(OnClickListener c){click=c;}void click(){if(click!=null)click.onClick(this);}}
 static class TextView extends View {String text;boolean enabled=true;TextView(String t){text=t;}void setText(String t){text=t;}void setVisibility(int v){}void setEnabled(boolean b){enabled=b;}void setGravity(int v){}void setMaxLines(int n){}void setEllipsize(Object o){}void setPadding(int a,int b,int c,int d){}}
 static class ViewGroup {static class LayoutParams {static final int WRAP_CONTENT=-2;}}
 static class LinearLayout extends View {static final int VERTICAL=1;final List<View>children=new ArrayList<>();LinearLayout(Object c){}void setOrientation(int n){}void setPadding(int a,int b,int c,int d){}void setBackground(Object o){}void setGravity(int v){}void addView(View v){children.add(v);}void addView(View v,LayoutParams p){children.add(v);}static class LayoutParams {int leftMargin;LayoutParams(int a,int b){}LayoutParams(int a,int b,int weight){}}}
 static class Gravity {static final int CENTER_VERTICAL=16,BOTTOM=80;}
 static class Color {static final int TRANSPARENT=0;}
 static class TextUtils {static class TruncateAt {static final Object END=new Object();}}
 static class Theme {static int ink(){return 1;}static int ink2(){return 2;}static int paperCard(){return 3;}static int rule(){return 4;}static Object box(Object...o){return new Object();}}
 static class WindowManager {static class LayoutParams {float dimAmount;int y;}}
 static class Window {WindowManager.LayoutParams attributes=new WindowManager.LayoutParams();void setBackgroundDrawable(Object o){}void setGravity(int n){}void setLayout(int a,int b){}WindowManager.LayoutParams getAttributes(){return attributes;}void setAttributes(WindowManager.LayoutParams a){attributes=a;}}
 interface DialogInterface {interface OnDismissListener {void onDismiss(DialogInterface d);}}
 static class AlertDialog implements DialogInterface {
  boolean showing,asyncDismiss;DialogInterface.OnDismissListener listener;LinearLayout card;final Window window=new Window();Runnable queuedDismiss;
  static class Builder {LinearLayout card;Builder(Object c){}Builder setView(LinearLayout v){card=v;return this;}AlertDialog create(){AlertDialog d=new AlertDialog();d.card=card;return d;}}
  boolean isShowing(){return showing;}void setOnDismissListener(DialogInterface.OnDismissListener l){listener=l;}void setCanceledOnTouchOutside(boolean b){}void show(){showing=true;}Window getWindow(){return window;}
  void dismiss(){showing=false;if(listener!=null){if(asyncDismiss)queuedDismiss=()->listener.onDismiss(this);else listener.onDismiss(this);}}
  void deliverOldDismiss(){if(queuedDismiss!=null){queuedDismiss.run();queuedDismiss=null;}}
 }
 static class Resources {static class Metrics {int widthPixels=800;}Metrics getDisplayMetrics(){return new Metrics();}}
 static class UI {
  long now;ArrayDeque<Runnable>ready=new ArrayDeque<>();LinkedHashMap<Runnable,Long>delayed=new LinkedHashMap<>();
  void post(Runnable r){ready.add(r);}void postDelayed(Runnable r,long ms){delayed.put(r,now+ms);}void removeCallbacks(Runnable r){delayed.remove(r);}
  void drain(){while(!ready.isEmpty())ready.remove().run();}
  void advance(long ms){now+=ms;boolean more;do{more=false;for(Map.Entry<Runnable,Long>e:new ArrayList<>(delayed.entrySet()))if(e.getValue()<=now){delayed.remove(e.getKey());e.getKey().run();more=true;}drain();}while(more);}
 }
 static class Queue implements Executor {ArrayDeque<Runnable>work=new ArrayDeque<>();public void execute(Runnable r){work.add(r);}void runAll(){while(!work.isEmpty())work.remove().run();}}
 static class AudioHelper {
  interface VadCallback {void onSpeechStart();void onLevel(double rms);void onFinished(File f,boolean speech);}
  interface PlayCallback {void onState(boolean playing,String error);}
  boolean recording,playing,failStart;int starts,stops,plays,chimes,playbackStops;VadCallback vad;PlayCallback playback;
  boolean isRecording(){return recording;}boolean isPlaying(){return playing;}
  boolean startAutoVadRecording(VadCallback v){starts++;vad=v;if(failStart){failStart=false;return false;}recording=true;return true;}
  File stopRecording(){stops++;recording=false;return null;}
  void stopSpeechPlayback(){stopPlayback();}
  void stopPlayback(){playbackStops++;playing=false;if(playback!=null){PlayCallback old=playback;playback=null;old.onState(false,null);}}
  void playChime(){chimes++;}void playUrl(String url,String spokenText,PlayCallback cb){playUrl(url,cb);}
  void playTeacherReply(String url,String spokenText,PlayCallback cb){playUrl(url,spokenText,cb);}
  void playUrl(String url,PlayCallback cb){plays++;playing=true;playback=cb;}
  void finish(File f,boolean speech){recording=false;vad.onFinished(f,speech);}
  void finishPlayback(){playing=false;if(playback!=null){PlayCallback cb=playback;playback=null;cb.onState(false,null);}}
 }
 static class WakeWordEngine {boolean recordingPause,pending=true,lifecyclePause;int cancels,pauses;void cancelPendingWake(){pending=false;cancels++;}void pauseForRecordingSync(){recordingPause=true;pending=false;pauses++;}void setPausedByRecording(boolean b){recordingPause=b;}void setPausedByLifecycle(boolean b){lifecyclePause=b;}}
 static class Backend {JSONObject response=new JSONObject().put("transcript","问题").put("answer_text","回答").put("audio_url","/answer.mp3");int calls;Runnable duringAsk;boolean fail;}
 static class StudyProgressStore {}
 static class ApiClient {Backend backend;ApiClient(Backend b){backend=b;}ApiClient snapshot(){return new ApiClient(backend);}JSONObject voiceAsk(File f,String subject,String grade)throws Exception{backend.calls++;if(backend.duringAsk!=null)backend.duringAsk.run();if(backend.fail)throw new IOException("offline");return backend.response;}String buildFullUrl(String u){return "https://fake.invalid"+u;}}
 static class LauncherReturnState {LauncherReturnState(Object c){}void studyPaused(){}}
 static class SwitchOverlayService {static void refresh(Object c){}}
 static class PetView {void stopAnim(){}}
 static class CelebrationOverlay {void dismiss(){}}
 static class VoiceScreen {boolean stopped,disposed;void stop(){stopped=true;}void dispose(){stop();disposed=true;}}
 VoiceScreen voiceScreen,voiceMicOwner;
 final UI ui=new UI();final Queue bg=new Queue();final AudioHelper audio=new AudioHelper();final WakeWordEngine wakeEngine=new WakeWordEngine();final Backend backend=new Backend();final CelebrationOverlay celebrationOverlay=new CelebrationOverlay();ApiClient api=new ApiClient(backend);
 Runnable textbookExit,pageBack,activeSyncStatus;TextView activeTodoProgress;Object activeTextbooks;ApiClient activeScopedConnection;StudyProgressStore activeScopedProgress,finishingScopedProgress;
 AlertDialog voiceDialog;TextView voiceOverlayQ,activeStoryPlayButton,activeAiQTv=new TextView("full page"),tbStars;String currentPage="math",renderedPage="math",gradeLevel="primary_low",profile="profile-a",wakeWord="小屁同学";
 boolean activityResumed=true,nightModeActive,destroyed,vadRecordingActive,petOverlayActive,storyAutoReading,finishSucceeded;
 long voiceSessionVersion,pageGeneration=7,storyPlaybackGeneration,finishingTaskId;Object activeSession=new Object(),activeDialView=new Object(),homeScreen,activeTodoList;Runnable pendingHomeReturn;TextView finishStatus,finishRetry;PetView deskPetView;
 String lastAiQ="old question",lastAiA="old answer",lastAiAudioUrl="";int refreshed,toasts,aiPages,commands,petExits,mathIndex=4,storyParaIdx=3;boolean commandOverlayClosed;
 Resources getResources(){return new Resources();}int dp(float n){return Math.round(n);}String profileKey(){return profile;}void refreshWakeIndicator(){refreshed++;}void toast(String s){toasts++;}
 TextView makeText(String s,float size,int color,boolean bold){return new TextView(s);}TextView makeHwBtn(String s,boolean p,boolean f,Runnable action){TextView v=new TextView(s);if(action!=null)v.setOnClickListener(w->action.run());return v;}
 void showAiPage(){aiPages++;currentPage="ai";beginPage();activeAiQTv=new TextView("new full page");}
 void executeVoiceCommand(JSONObject c){commands++;commandOverlayClosed=voiceDialog==null;currentPage="todo";beginPage();}
 void exitPetStandby(){petOverlayActive=false;petExits++;}
 // PRODUCTION_METHODS
 static File fixture()throws Exception{File f=new File(System.getProperty("checks.dir"),"synthetic.wav");f.getParentFile().mkdirs();try(FileOutputStream out=new FileOutputStream(f)){out.write(new byte[5000]);}return f;}
 void wake(){handleWakeWordTriggered("小屁同学");}
 TextView answer(){return (TextView)voiceDialog.card.children.get(2);}
 TextView talk(){return (TextView)((LinearLayout)voiceDialog.card.children.get(3)).children.get(0);}
 TextView open(){return (TextView)((LinearLayout)voiceDialog.card.children.get(3)).children.get(1);}
 TextView close(){return (TextView)((LinearLayout)voiceDialog.card.children.get(0)).children.get(1);}
 static void retentionAndClose()throws Exception{
  for(String page:new String[]{"home","math","cn","en","story","focus","music","ai"}){
   VoiceOverlayChecks c=new VoiceOverlayChecks();c.currentPage=c.renderedPage=page;Object session=c.activeSession,dial=c.activeDialView;long generation=c.pageGeneration;
   c.wake();check(c.currentPage.equals(page)&&c.renderedPage.equals(page)&&c.pageGeneration==generation,"Wake retains underlying page "+page);check(c.activeSession==session&&c.activeDialView==dial&&c.mathIndex==4&&c.storyParaIdx==3,"Wake retains session/index/timer "+page);check(c.aiPages==0&&c.voiceDialog.isShowing(),"Wake displays overlay instead of AI page");
   c.ui.advance(260);check(c.vadRecordingActive&&c.audio.recording&&c.audio.starts==1&&c.wakeEngine.recordingPause,"Overlay starts recording with microphone ownership");
   long attempt=c.voiceSessionVersion;AudioHelper.VadCallback old=c.audio.vad;c.close().click();
   check(c.voiceDialog==null&&!c.audio.recording&&!c.vadRecordingActive&&!c.wakeEngine.recordingPause,"Close releases recording and restores KWS");check(c.voiceSessionVersion>attempt,"Close invalidates pending attempt");
   old.onFinished(fixture(),true);c.bg.runAll();c.ui.drain();check(c.backend.calls==0,"Late recorder callback after close cannot call ASR");
  }
  VoiceOverlayChecks before=new VoiceOverlayChecks();before.wake();before.dismissVoiceOverlay();before.ui.advance(260);check(before.audio.starts==0&&!before.wakeEngine.pending,"Close before delayed start cannot reopen microphone");
 }
 static void dismissalIdentity(){
  VoiceOverlayChecks c=new VoiceOverlayChecks();c.wake();AlertDialog old=c.voiceDialog;old.asyncDismiss=true;c.dismissVoiceOverlay();c.wake();AlertDialog fresh=c.voiceDialog;TextView q=c.voiceOverlayQ;long version=c.voiceSessionVersion;int stops=c.audio.playbackStops;
  old.deliverOldDismiss();check(c.voiceDialog==fresh&&c.voiceOverlayQ==q&&c.voiceSessionVersion==version,"Delayed old onDismiss cannot clear a new overlay");check(c.audio.playbackStops==stops,"Delayed old dismissal cannot stop new reply playback");
 }
 static void targetsAndGates(){
  VoiceOverlayChecks c=new VoiceOverlayChecks();TextView full=c.activeAiQTv;c.currentPage="ai";check(c.isVoiceTarget(full)&&!c.isVoiceOverlay(full),"AI full-page target remains valid");c.wake();TextView overlay=c.voiceOverlayQ;check(c.isVoiceOverlay(overlay)&&c.isVoiceTarget(overlay)&&!c.isVoiceTarget(full),"Visible overlay takes precedence over full AI page");c.dismissVoiceOverlay();check(c.isVoiceTarget(full)&&!c.isVoiceTarget(overlay),"Dismiss restores underlying AI target");c.currentPage="math";check(!c.isVoiceTarget(full),"Stale AI text target is invalid on another page");
  for(int mode=0;mode<5;mode++){VoiceOverlayChecks blocked=new VoiceOverlayChecks();if(mode==0)blocked.activityResumed=false;if(mode==1)blocked.nightModeActive=true;if(mode==2)blocked.vadRecordingActive=true;if(mode==3)blocked.audio.recording=true;if(mode==4)blocked.voiceMicOwner=new VoiceScreen();blocked.wake();check(blocked.voiceDialog==null&&blocked.wakeEngine.cancels==1,"Blocked wake clears pending handoff without opening overlay");}
  VoiceOverlayChecks fullPage=new VoiceOverlayChecks();fullPage.currentPage="ai";fullPage.startHandsFreeVoiceAsk(fullPage.activeAiQTv,new TextView("a"),new TextView("hold"),false);check(fullPage.audio.starts==1,"Full AI page can still record");
 }
 static void pendingResponses()throws Exception{
  for(int timing=0;timing<3;timing++){
   VoiceOverlayChecks c=new VoiceOverlayChecks();c.backend.response.put("command",new JSONObject().put("action","open_todo"));c.wake();TextView q=c.voiceOverlayQ,a=c.answer(),hold=c.talk();c.submitVoiceQuestion(fixture(),q,a,hold);
   if(timing==0)c.dismissVoiceOverlay();
   if(timing==1)c.backend.duringAsk=()->c.dismissVoiceOverlay();
   c.bg.runAll();if(timing==2)c.dismissVoiceOverlay();c.ui.drain();
   check(c.commands==0&&c.audio.plays==0&&c.currentPage.equals("math"),"Close at async boundary "+timing+" prevents command/playback/navigation");check(c.lastAiQ.equals("old question"),"Cancelled reply cannot update stored conversation");if(timing==0)check(c.backend.calls==0,"Cancelled queued request is never sent");
  }
  VoiceOverlayChecks changed=new VoiceOverlayChecks();changed.wake();TextView old=changed.voiceOverlayQ;changed.submitVoiceQuestion(fixture(),old,changed.answer(),changed.talk());changed.bg.runAll();changed.wake();TextView fresh=changed.voiceOverlayQ;changed.ui.drain();check(fresh==changed.voiceOverlayQ&&fresh!=old&&changed.audio.plays==0,"Old response cannot mutate replacement overlay");
  VoiceOverlayChecks profile=new VoiceOverlayChecks();profile.wake();profile.submitVoiceQuestion(fixture(),profile.voiceOverlayQ,profile.answer(),profile.talk());profile.bg.runAll();profile.profile="profile-b";profile.ui.drain();check(profile.audio.plays==0&&profile.lastAiQ.equals("old question"),"Account/profile switch rejects pending reply");
 }
 static void normalAndCommand()throws Exception{
  VoiceOverlayChecks normal=new VoiceOverlayChecks();normal.wake();TextView q=normal.voiceOverlayQ,a=normal.answer(),hold=normal.talk();Object session=normal.activeSession;normal.submitVoiceQuestion(fixture(),q,a,hold);normal.bg.runAll();normal.ui.drain();
  check(normal.currentPage.equals("math")&&normal.activeSession==session&&normal.voiceDialog!=null,"Ordinary answer remains over current lesson");check(q.text.equals("问：问题")&&a.text.equals("回答")&&normal.audio.plays==1&&hold.enabled,"Ordinary answer updates overlay and plays once");
  VoiceOverlayChecks command=new VoiceOverlayChecks();command.backend.response.put("command",new JSONObject().put("action","open_todo"));command.wake();command.submitVoiceQuestion(fixture(),command.voiceOverlayQ,command.answer(),command.talk());command.bg.runAll();command.ui.drain();check(command.commands==1&&command.commandOverlayClosed&&command.currentPage.equals("todo"),"Explicit command closes overlay before changing page");check(command.audio.plays==1,"Command reply audio plays once");
  VoiceOverlayChecks music=new VoiceOverlayChecks();music.backend.response.put("command",new JSONObject().put("action","play_music"));music.wake();music.submitVoiceQuestion(fixture(),music.voiceOverlayQ,music.answer(),music.talk());music.bg.runAll();music.ui.drain();check(music.commands==1&&music.audio.plays==0,"Music command avoids overlapping spoken reply");
  VoiceOverlayChecks open=new VoiceOverlayChecks();open.wake();open.ui.advance(260);open.open().click();check(open.aiPages==1&&open.currentPage.equals("ai")&&open.voiceDialog==null&&!open.audio.recording,"AI page opens only from explicit overlay button");
 }
 static void followUpsAndSilence()throws Exception{
  VoiceOverlayChecks c=new VoiceOverlayChecks();c.backend.response.put("follow_up",true);c.wake();c.ui.advance(260);c.audio.finish(fixture(),true);c.bg.runAll();c.ui.drain();c.audio.finishPlayback();c.dismissVoiceOverlay();c.ui.advance(1000);check(c.audio.starts==1,"Closing after answer prevents delayed automatic follow-up");
  VoiceOverlayChecks valid=new VoiceOverlayChecks();valid.backend.response.put("follow_up",true);valid.wake();valid.ui.advance(260);valid.audio.finish(fixture(),true);valid.bg.runAll();valid.ui.drain();valid.audio.finishPlayback();valid.ui.advance(350);check(valid.audio.starts==2&&valid.vadRecordingActive,"Active answer can start a valid follow-up");
  VoiceOverlayChecks silent=new VoiceOverlayChecks();silent.wake();silent.ui.advance(260);silent.audio.finish(null,false);silent.bg.runAll();check(silent.backend.calls==0&&!silent.wakeEngine.recordingPause,"Silence never invokes ASR and restores listening");silent.ui.advance(1200);check(silent.voiceDialog==null,"Silent overlay dismisses after brief feedback");
  VoiceOverlayChecks fail=new VoiceOverlayChecks();fail.audio.failStart=true;fail.wake();fail.ui.advance(260);check(!fail.vadRecordingActive&&!fail.wakeEngine.recordingPause&&fail.toasts==1,"Mic startup failure releases wake pause");
 }
 static void storyAndOldCallbacks()throws Exception{
  VoiceOverlayChecks story=new VoiceOverlayChecks();story.currentPage=story.renderedPage="story";story.storyAutoReading=true;story.storyPlaybackGeneration=12;story.activeStoryPlayButton=new TextView("暂停朗读");Object session=story.activeSession;
  story.wake();check(!story.storyAutoReading&&story.storyPlaybackGeneration==13,"Wake invalidates queued story playback callbacks");check(story.storyParaIdx==3&&story.activeSession==session&&story.currentPage.equals("story"),"Pausing narration retains story paragraph and checkpoint");check(story.activeStoryPlayButton.text.equals("继续朗读"),"Story control shows paused state under overlay");
  VoiceOverlayChecks newer=new VoiceOverlayChecks();newer.wake();newer.ui.advance(260);AudioHelper.VadCallback stale=newer.audio.vad;newer.dismissVoiceOverlay();newer.wake();newer.ui.advance(260);long version=newer.voiceSessionVersion;stale.onFinished(fixture(),true);check(newer.vadRecordingActive&&newer.audio.recording&&newer.voiceSessionVersion==version&&newer.backend.calls==0,"Late old recording callback cannot clear newer active recording");
  VoiceOverlayChecks retry=new VoiceOverlayChecks();retry.wake();retry.ui.advance(260);retry.audio.finish(null,false);AlertDialog dialog=retry.voiceDialog;retry.ui.advance(400);retry.talk().click();retry.ui.advance(1200);check(retry.voiceDialog==dialog&&retry.vadRecordingActive,"Previous silence timeout cannot dismiss a retry recording");
 }
 static void pageAndPause()throws Exception{
  VoiceOverlayChecks page=new VoiceOverlayChecks();page.wake();page.ui.advance(260);AudioHelper.VadCallback old=page.audio.vad;page.currentPage="todo";page.beginPage();old.onFinished(fixture(),true);page.bg.runAll();page.ui.drain();check(page.voiceDialog==null&&!page.audio.recording&&!page.vadRecordingActive&&page.backend.calls==0,"Page change closes overlay and invalidates recording callback");
  VoiceOverlayChecks voice=new VoiceOverlayChecks();VoiceScreen live=new VoiceScreen();voice.voiceScreen=live;
  voice.onPause();check(live.stopped,"Pausing releases the realtime session");
  voice.beginPage();check(live.disposed&&voice.voiceScreen==null,"Navigation disposes the old realtime screen");
  VoiceOverlayChecks paused=new VoiceOverlayChecks();paused.wake();paused.ui.advance(260);paused.submitVoiceQuestion(fixture(),paused.voiceOverlayQ,paused.answer(),paused.talk());paused.bg.runAll();paused.onPause();paused.ui.drain();check(!paused.activityResumed&&paused.voiceDialog==null&&!paused.audio.recording&&paused.audio.plays==0&&paused.wakeEngine.lifecyclePause,"Activity pause cancels overlay and pending response");
 }
 public static void main(String[]args)throws Exception{retentionAndClose();dismissalIdentity();targetsAndGates();pendingResponses();normalAndCommand();followUpsAndSilence();storyAndOldCallbacks();pageAndPause();System.out.println("PASS "+checks+" voice-overlay checks (shipping Activity methods, fake UI/audio/API)");}
}
'''
}


def main():
    if not JAR.exists():
        raise RuntimeError('Run verify_learning_flow.py once to provide the fixed JVM JSON test library')
    if BUILD.exists():
        shutil.rmtree(BUILD)
    activity=(ROOT/'android/app/src/main/java/com/lx04/study/MainActivity.java').read_text()
    names=['handleWakeWordTriggered','isVoiceOverlay','isVoiceTarget','cancelVoiceInteraction','dismissVoiceOverlay','clearVoiceOverlay','showVoiceOverlay','startHandsFreeVoiceAsk','submitVoiceQuestion','isCurrent','cancelHomeReturn','beginPage','stopVoicePage']
    methods='\n'.join(method(activity,n) for n in names)
    pause_source=activity.replace('    protected void onPause(', '    private void onPause(')
    methods+='\n'+method(pause_source,'onPause').replace('private void onPause(', 'protected void onPause(',1)
    SOURCES['com/lx04/study/VoiceOverlayChecks.java']=SOURCES['com/lx04/study/VoiceOverlayChecks.java'].replace('// PRODUCTION_METHODS',methods)
    for name,source in SOURCES.items():
        file=SRC/name;file.parent.mkdir(parents=True,exist_ok=True);file.write_text(source)
    classes=BUILD/'classes';classes.mkdir()
    subprocess.run(['javac','--release','8','-Xlint:-options','-encoding','UTF-8','-cp',str(JAR),'-d',str(classes),*map(str,SRC.rglob('*.java'))],check=True)
    subprocess.run(['java','-Dchecks.dir='+str(BUILD/'fixtures'),'-cp',str(classes)+':'+str(JAR),'com.lx04.study.VoiceOverlayChecks'],check=True)

if __name__=='__main__':
    main()
