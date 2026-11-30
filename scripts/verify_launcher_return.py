#!/usr/bin/env python3
"""Exercise production wake receiver/service with deterministic Android host adapters."""
from pathlib import Path
import subprocess
from verify_learning_flow import SOURCES as FLOW_SOURCES

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / 'android/build/launcher-return-checks'
SRC = BUILD / 'src'
SHIMS = {
    'android/content/SharedPreferences.java': FLOW_SOURCES['android/content/SharedPreferences.java'],
    'android/content/Context.java': FLOW_SOURCES['android/content/Context.java'].replace('public static final int MODE_PRIVATE=0;', r'''
 public static final int MODE_PRIVATE=0;
 public static final String WINDOW_SERVICE="window",POWER_SERVICE="power",KEYGUARD_SERVICE="keyguard",NOTIFICATION_SERVICE="notification";
 public final java.util.Map<String,Object> systems=new java.util.HashMap<>();
 public final java.util.List<Intent> started=new java.util.ArrayList<>();
 public boolean overlayAllowed=true,failActivityStart,registered;public int foregroundStarts,serviceStarts;
 public BroadcastReceiver receiver;public IntentFilter filter;
 public Context(){systems.put(WINDOW_SERVICE,new android.view.WindowManager());systems.put(POWER_SERVICE,new android.os.PowerManager());systems.put(KEYGUARD_SERVICE,new android.app.KeyguardManager());systems.put(NOTIFICATION_SERVICE,new android.app.NotificationManager());}
 public Object getSystemService(String name){return systems.get(name);}
 public void startActivity(Intent intent){started.add(intent);if(failActivityStart)throw new IllegalStateException("test launch failure");}
 public void startService(Intent intent){serviceStarts++;}public void startForegroundService(Intent intent){foregroundStarts++;}
 public Intent registerReceiver(BroadcastReceiver r,IntentFilter f){receiver=r;filter=f;registered=true;return null;}
 public void unregisterReceiver(BroadcastReceiver r){if(receiver!=r)throw new IllegalArgumentException();registered=false;receiver=null;}
 public void send(String action){if(receiver!=null&&filter.actions.contains(action))receiver.onReceive(this,new Intent(action));}
'''),
    'android/content/Intent.java': r'''
package android.content;
public class Intent {
 public static final String ACTION_SCREEN_OFF="off",ACTION_SCREEN_ON="on",ACTION_USER_PRESENT="present";
 public static final int FLAG_ACTIVITY_NEW_TASK=1,FLAG_ACTIVITY_REORDER_TO_FRONT=2,FLAG_ACTIVITY_SINGLE_TOP=4;
 public String action;public Class<?>target;public int flags;
 public Intent(String action){this.action=action;}public Intent(Context c,Class<?>t){target=t;}
 public Intent setAction(String action){this.action=action;return this;}public String getAction(){return action;}
 public Intent addFlags(int f){flags|=f;return this;}
}
''',
    'android/content/IntentFilter.java': 'package android.content;public class IntentFilter {public java.util.Set<String>actions=new java.util.HashSet<>();public void addAction(String s){actions.add(s);}}',
    'android/content/BroadcastReceiver.java': 'package android.content;public abstract class BroadcastReceiver {public abstract void onReceive(Context c,Intent i);}',
    'android/app/Service.java': r'''
package android.app;
import android.content.*;import android.os.IBinder;
public class Service extends Context {
 public static final int START_STICKY=1;public boolean foreground,destroyed;public Notification note;
 public void onCreate(){}public IBinder onBind(Intent intent){return null;}public int onStartCommand(Intent i,int f,int id){return 0;}
 public void startForeground(int id,Notification note){foreground=true;this.note=note;}public void stopForeground(boolean remove){foreground=false;}
 public void onDestroy(){destroyed=true;}
}
''',
    'android/app/KeyguardManager.java': 'package android.app;public class KeyguardManager {public boolean locked;public boolean isKeyguardLocked(){return locked;}}',
    'android/app/PendingIntent.java': r'''
package android.app;import android.content.*;
public class PendingIntent {public static final int FLAG_UPDATE_CURRENT=1,FLAG_IMMUTABLE=2;public Intent intent;public static PendingIntent getActivity(Context c,int code,Intent intent,int flags){PendingIntent p=new PendingIntent();p.intent=intent;return p;}}
''',
    'android/app/Notification.java': r'''
package android.app;import android.content.Context;
public class Notification {public static final int PRIORITY_LOW=-1;public PendingIntent content;public boolean ongoing;
 public static class Builder {final Notification note=new Notification();public Builder(Context c){}public Builder(Context c,String channel){}
 public Builder setSmallIcon(int i){return this;}public Builder setContentTitle(String s){return this;}public Builder setContentText(String s){return this;}
 public Builder setContentIntent(PendingIntent p){note.content=p;return this;}public Builder setOngoing(boolean b){note.ongoing=b;return this;}
 public Builder setShowWhen(boolean b){return this;}public Builder setPriority(int i){return this;}public Notification build(){return note;}}
}
''',
    'android/app/NotificationChannel.java': 'package android.app;public class NotificationChannel {public NotificationChannel(String a,String b,int c){}public void setSound(Object a,Object b){}public void enableVibration(boolean b){}}',
    'android/app/NotificationManager.java': 'package android.app;public class NotificationManager {public static final int IMPORTANCE_LOW=2;public void createNotificationChannel(NotificationChannel c){}}',
    'android/os/IBinder.java': 'package android.os;public interface IBinder {}',
    'android/os/Build.java': 'package android.os;public class Build {public static class VERSION {public static int SDK_INT=27;}}',
    'android/os/Looper.java': 'package android.os;public class Looper {public static Looper getMainLooper(){return new Looper();}}',
    'android/os/PowerManager.java': 'package android.os;public class PowerManager {public boolean interactive=true;public boolean isInteractive(){return interactive;}}',
    'android/os/Handler.java': r'''
package android.os;import java.util.*;
public class Handler {
 static class Job {Handler owner;Runnable run;long due;Job(Handler o,Runnable r,long d){owner=o;run=r;due=d;}}
 static long now;static final ArrayList<Job>jobs=new ArrayList<>();public Handler(Looper l){}
 public boolean postDelayed(Runnable r,long ms){jobs.add(new Job(this,r,now+ms));return true;}
 public void removeCallbacksAndMessages(Object token){jobs.removeIf(j->j.owner==this);}
 public static void advance(long ms){long end=now+ms;for(;;){Job next=null;for(Job j:jobs)if(j.due<=end&&(next==null||j.due<next.due))next=j;if(next==null)break;jobs.remove(next);now=next.due;next.run.run();}now=end;}
 public static void reset(){jobs.clear();now=0;}
}
''',
    'android/provider/Settings.java': 'package android.provider;import android.content.Context;public class Settings {public static boolean canDrawOverlays(Context c){return c.overlayAllowed;}}',
    'android/util/Log.java': 'package android.util;public class Log {public static int w(String a,String b,Throwable e){return 0;}}',
    'android/util/DisplayMetrics.java': 'package android.util;public class DisplayMetrics {public int widthPixels=800,heightPixels=480;}',
    'android/graphics/PixelFormat.java': 'package android.graphics;public class PixelFormat {public static final int TRANSLUCENT=-3;}',
    'android/graphics/Typeface.java': 'package android.graphics;public class Typeface {public static final String SANS_SERIF="sans";public static final int BOLD=1;public static Typeface create(String s,int b){return new Typeface();}}',
    'android/view/Gravity.java': 'package android.view;public class Gravity {public static final int CENTER_VERTICAL=16,TOP=48,END=8388613;}',
    'android/view/Display.java': 'package android.view;import android.util.DisplayMetrics;public class Display {public void getMetrics(DisplayMetrics m){m.widthPixels=800;m.heightPixels=480;}}',
    'android/view/WindowManager.java': r'''
package android.view;
public class WindowManager {
 public View attached;public LayoutParams params;public boolean reject;
 public static class LayoutParams {public static final int WRAP_CONTENT=-2,TYPE_APPLICATION_OVERLAY=2038,TYPE_PHONE=2002,FLAG_NOT_FOCUSABLE=8;public int gravity,x,y;public LayoutParams(int w,int h,int t,int f,int p){}}
 public void addView(View v,LayoutParams p){if(reject)throw new IllegalStateException("test overlay unavailable");if(attached!=null)throw new IllegalStateException("duplicate overlay");attached=v;params=p;}
 public void removeView(View v){if(v!=attached)throw new IllegalStateException("not attached");attached=null;}
 public void updateViewLayout(View v,LayoutParams p){if(v!=attached)throw new IllegalStateException();params=p;}
 public Display getDefaultDisplay(){return new Display();}
}
''',
    'android/view/MotionEvent.java': r'''
package android.view;public class MotionEvent {public static final int ACTION_DOWN=0,ACTION_UP=1,ACTION_MOVE=2,ACTION_CANCEL=3;final int action;final float x,y;public MotionEvent(int a,float x,float y){action=a;this.x=x;this.y=y;}public int getAction(){return action;}public float getRawX(){return x;}public float getRawY(){return y;}}
''',
    'android/view/View.java': r'''
package android.view;import android.content.Context;
public class View {public interface OnTouchListener{boolean onTouch(View v,MotionEvent e);}public interface OnClickListener{void onClick(View v);}
 public OnTouchListener touch;public OnClickListener click;public int width=160,height=48;public CharSequence description;
 public View(Context c){}public int getWidth(){return width;}public int getHeight(){return height;}
 public void setOnTouchListener(OnTouchListener l){touch=l;}public void setOnClickListener(OnClickListener l){click=l;}
 public boolean performClick(){if(click!=null)click.onClick(this);return true;}public void setBackground(Object o){}
 public void setPadding(int l,int t,int r,int b){}public void setContentDescription(CharSequence s){description=s;}public void setMinimumHeight(int h){height=Math.max(height,h);}
}
''',
    'android/widget/LinearLayout.java': 'package android.widget;import android.content.Context;import android.view.View;public class LinearLayout extends View {public static final int HORIZONTAL=0;public static class LayoutParams{public int rightMargin;public LayoutParams(int w,int h){}}public LinearLayout(Context c){super(c);}public void setOrientation(int i){}public void setGravity(int i){}public void addView(View v){}public void addView(View v,LayoutParams p){}}',
    'android/widget/TextView.java': 'package android.widget;import android.content.Context;import android.view.View;import android.graphics.Typeface;public class TextView extends View {public TextView(Context c){super(c);}public void setText(String s){}public void setTextSize(float s){}public void setTextColor(int c){}public void setTypeface(Typeface t){}}',
    'android/R.java': 'package android;public class R {public static class drawable {public static final int ic_menu_view=1;}}',
    'com/lx04/study/Theme.java': 'package com.lx04.study;import android.content.Context;public class Theme {public static int dp(Context c,float v){return Math.round(v*1.5f);}public static int ink(){return 1;}public static int accent(){return 2;}public static Object box(Context c,int a,int b,float d,float e){return new Object();}}',
    'com/lx04/study/MainActivity.java': 'package com.lx04.study;public class MainActivity extends android.content.Context {}',
    'com/lx04/study/LauncherReturnChecks.java': r'''
package com.lx04.study;
import android.content.*;import android.os.*;import android.app.*;import android.view.*;
public class LauncherReturnChecks {
 static int checks;static void check(boolean b,String why){checks++;if(!b)throw new AssertionError(why);}
 static class Fixture {
  final SwitchOverlayService service=new SwitchOverlayService();final LauncherReturnState state=new LauncherReturnState(service);
  final PowerManager power=(PowerManager)service.getSystemService(Context.POWER_SERVICE);
  final KeyguardManager keyguard=(KeyguardManager)service.getSystemService(Context.KEYGUARD_SERVICE);
  final WindowManager window=(WindowManager)service.getSystemService(Context.WINDOW_SERVICE);
  Fixture(){Handler.reset();state.studyResumed();service.onCreate();update();}
  void update(){check(service.onStartCommand(null,0,1)==Service.START_STICKY,"Return service must survive background/process recreation");}
  void pause(){state.studyPaused();update();}void resume(){state.studyResumed();update();}
  void off(){power.interactive=false;service.send(Intent.ACTION_SCREEN_OFF);}void on(){power.interactive=true;service.send(Intent.ACTION_SCREEN_ON);}
  long studyLaunches(){return service.started.stream().filter(i->i.target==MainActivity.class).count();}
  void close(){service.onDestroy();}
 }
 static void wake(){
  Fixture f=new Fixture();check(f.service.foreground&&f.service.registered&&f.window.attached==null,"Visible study keeps foreground guard, hides return pill");
  f.pause();check(f.window.attached!=null,"Unexpected switch to stock desktop must leave a visible return route");
  f.off();check(f.window.attached==null,"Screen-off hides overlay without stopping guard");f.on();Handler.advance(400);
  check(f.studyLaunches()==1,"Wake brings the last study task to foreground");f.resume();check(f.window.attached==null&&f.service.foreground,"Confirmed return hides pill and keeps future wake handling");
  Handler.advance(500);f.pause();Handler.advance(900);check(f.studyLaunches()==2,"Late stock launcher takeover gets a bounded second restore");f.resume();Handler.advance(20000);check(f.studyLaunches()==2,"No endless foreground-stealing retry loop");
  Intent launch=f.service.started.get(0);check(launch.target==MainActivity.class&&(launch.flags&Intent.FLAG_ACTIVITY_REORDER_TO_FRONT)!=0,"Return reuses learning activity instead of resetting progress");f.close();
 }
 static void stock(){
  Fixture f=new Fixture();f.state.chooseStock();f.pause();check(f.window.attached!=null,"Explicit stock switch has return pill");f.off();f.on();Handler.advance(5000);
  check(f.studyLaunches()==0&&f.window.attached!=null,"Wake respects explicit XiaoAi desktop selection");f.window.attached.performClick();check(f.studyLaunches()==1&&f.window.attached!=null,"Pill stays until return is confirmed");f.resume();
  check(f.window.attached==null,"Confirmed manual return removes pill");f.pause();f.off();f.on();Handler.advance(400);check(f.studyLaunches()==2,"Returning manually opts back into study wake restore");f.close();
 }
 static void lockedAndCancelled(){
  Fixture f=new Fixture();f.pause();f.off();f.on();f.off();Handler.advance(5000);check(f.studyLaunches()==0,"A second screen-off cancels pending foreground requests");
  f.keyguard.locked=true;f.on();Handler.advance(5000);check(f.studyLaunches()==0,"Do not bypass keyguard");f.keyguard.locked=false;f.service.send(Intent.ACTION_USER_PRESENT);Handler.advance(400);check(f.studyLaunches()==1,"Unlock retries the study return");f.close();
 }
 static void missingOverlayAndLaunchFailure(){
  Fixture f=new Fixture();f.service.overlayAllowed=false;f.pause();check(f.window.attached==null&&f.service.foreground&&f.service.note.ongoing,"Missing overlay permission cannot stop the return guard");
  check(f.service.note.content.intent.target==MainActivity.class,"Foreground notification is an independent return entry");f.off();f.on();Handler.advance(400);check(f.studyLaunches()==1,"Wake restore also works without overlay permission");
  f.service.overlayAllowed=true;f.window.reject=true;f.update();check(f.window.attached==null&&f.service.foreground,"Window rejection cannot kill the return service");
  f.window.reject=false;f.update();check(f.window.attached!=null,"Granting overlay permission restores the pill without restarting the service");
  f.service.failActivityStart=true;View pill=f.window.attached;pill.performClick();check(f.window.attached==pill&&f.service.foreground,"Failed return never removes the only clickable entry");
  f.service.failActivityStart=false;pill.performClick();f.resume();check(f.window.attached==null,"Retry of failed return succeeds");f.close();
 }
 static void externalUi(){
  Fixture f=new Fixture();SwitchOverlayService.startExternalActivity(f.service,new Intent("installer"));f.pause();
  check(f.window.attached==null,"System installer/settings must not be obscured by return overlay");f.off();f.on();Handler.advance(5000);check(f.studyLaunches()==0,"Wake must not interrupt an intentional system flow");
  f.resume();f.pause();check(f.window.attached!=null,"Returning from system flow restores normal return protection");f.resume();f.service.failActivityStart=true;
  boolean failed=false;try{SwitchOverlayService.startExternalActivity(f.service,new Intent("missing-settings"));}catch(RuntimeException e){failed=true;}
  f.service.failActivityStart=false;f.pause();check(failed&&f.window.attached!=null,"Failed system launch must not leave return guard suspended");f.close();
 }
 static void restartAndCleanup(){
  Fixture f=new Fixture();f.state.chooseStock();f.pause();f.close();
  SwitchOverlayService restarted=new SwitchOverlayService();restarted.onCreate();restarted.onStartCommand(null,0,1);
  WindowManager wm=(WindowManager)restarted.getSystemService(Context.WINDOW_SERVICE);check(restarted.foreground&&wm.attached!=null,"Sticky restart restores entry from persisted user intent");
  restarted.send(Intent.ACTION_SCREEN_ON);Handler.advance(5000);check(restarted.started.isEmpty(),"Persisted stock choice survives service recreation");
  new LauncherReturnState(restarted).chooseStudy();restarted.send(Intent.ACTION_SCREEN_ON);restarted.onDestroy();Handler.advance(5000);
  check(!restarted.registered&&!restarted.foreground&&wm.attached==null&&restarted.started.isEmpty(),"Destroy unregisters broadcasts, removes windows and cancels delayed launches");
 }
 static void drag(){
  Fixture f=new Fixture();f.pause();View pill=f.window.attached;check(pill.getHeight()>=72&&pill.description!=null,"Return entry has a 48dp touch target and description");
  pill.touch.onTouch(pill,new MotionEvent(MotionEvent.ACTION_DOWN,10,10));pill.touch.onTouch(pill,new MotionEvent(MotionEvent.ACTION_MOVE,-100000,100000));pill.touch.onTouch(pill,new MotionEvent(MotionEvent.ACTION_UP,-100000,100000));
  check(f.window.params.x>=0&&f.window.params.x<=800-pill.getWidth()&&f.window.params.y>=0&&f.window.params.y<=480-pill.getHeight(),"Dragging cannot lose return entry outside the display");
  check(f.studyLaunches()==0,"Dragging does not trigger a desktop switch");
  pill.touch.onTouch(pill,new MotionEvent(MotionEvent.ACTION_DOWN,10,10));pill.touch.onTouch(pill,new MotionEvent(MotionEvent.ACTION_UP,10,10));check(f.studyLaunches()==1,"Tap still returns after dragging");f.close();
 }
 public static void main(String[] args){wake();stock();lockedAndCancelled();missingOverlayAndLaunchFailure();externalUi();restartAndCleanup();drag();System.out.println("PASS "+checks+" launcher-return assertions (production service, wake receiver and persisted intent)");}
}
''',
}
for name, code in SHIMS.items():
    target = SRC / name
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(code.strip()+'\n')
classes=BUILD/'classes'
classes.mkdir(parents=True,exist_ok=True)
real=ROOT/'android/app/src/main/java/com/lx04/study'
subprocess.run(['javac','-encoding','UTF-8','-d',str(classes),*map(str,SRC.rglob('*.java')),str(real/'LauncherReturnState.java'),str(real/'SwitchOverlayService.java')],check=True)
subprocess.run(['java','-cp',str(classes),'com.lx04.study.LauncherReturnChecks'],check=True)
