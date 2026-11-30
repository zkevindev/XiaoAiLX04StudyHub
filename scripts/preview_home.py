#!/usr/bin/env python3
"""Desktop layout/artwork preview of production HomeScreenView, not a device screenshot.

Uses a small Android layout adapter and the existing Java2D Canvas adapter.
"""
from pathlib import Path
import subprocess
from preview_desk_pet import SHIMS

ROOT=Path(__file__).resolve().parent.parent
BUILD=ROOT/'android/build/home-preview'
SOURCES=BUILD/'src'
SHIMS=dict(SHIMS)
SHIMS.pop('PetPreview.java',None)
SHIMS['android/graphics/Typeface.java']=SHIMS['android/graphics/Typeface.java'].replace(' public static final int BOLD=1;',' public static final int BOLD=1;\n public static final Typeface MONOSPACE=new Typeface();\n public static Typeface create(Typeface family,int weight){return new Typeface();}')
SHIMS['android/graphics/Paint.java']=SHIMS['android/graphics/Paint.java'].replace(' public Paint(int flags){}',' public Paint(int flags){}\n public Paint(Paint p){color=p.color;size=p.size;width=p.width;style=p.style;}\n public void setPathEffect(Object e){}')
SHIMS['android/graphics/RectF.java']=SHIMS['android/graphics/RectF.java'].replace(' public float l,t,r,b;',' public float l,t,right,b; public RectF(){} public RectF(float l,float t,float r,float b){set(l,t,r,b);}').replace('r=right;', 'this.right=right;')
SHIMS['android/graphics/Canvas.java']=SHIMS['android/graphics/Canvas.java'].replace('r.r-', 'r.right-').replace(' public void finish()',r'''
 public void drawRect(float l,float t,float r,float b,Paint p){draw(new Rectangle2D.Float(l,t,r-l,b-t),p);}
 public void drawCircle(float x,float y,float r,Paint p){draw(new Ellipse2D.Float(x-r,y-r,r*2,r*2),p);}
 public void drawArc(RectF r,float start,float sweep,boolean center,Paint p){draw(new Arc2D.Float(r.l,r.t,r.right-r.l,r.b-r.t,-start,-sweep,Arc2D.OPEN),p);}
 public void finish()''')
SHIMS.update({
'com/lx04/study/views/PetArtwork.java':r'''
package com.lx04.study.views;
import android.content.res.Resources;
import android.graphics.Canvas;
final class PetArtwork implements DeskPetView.PoseRenderer {
 PetArtwork(Resources resources) {}
 // The Java2D layout adapter exercises the fallback without the Android WebP decoder.
 public boolean draw(Canvas canvas,String kind,int pose,float width,float height){return false;}
 public boolean drawStage(Canvas canvas,String kind,int pose,float width,float height,float age,float elapsed,float touchX,float touchY,boolean touching,boolean moving){return false;}
}
''',
'android/graphics/DashPathEffect.java':'package android.graphics; public class DashPathEffect {public DashPathEffect(float[]a,float b){}}',
'android/content/res/ColorStateList.java':'package android.content.res; public class ColorStateList {public static ColorStateList valueOf(int v){return new ColorStateList();}}',
'android/graphics/drawable/GradientDrawable.java':r'''
package android.graphics.drawable;
import android.graphics.*;
public class GradientDrawable {
 int color,stroke;float radius,weight;
 public void setColor(int c){color=c;}public void setStroke(int w,int c){weight=w;stroke=c;}public void setCornerRadius(float r){radius=r;}
 public void draw(Canvas c,int w,int h){Paint p=new Paint(1);p.setColor(color);RectF r=new RectF(weight/2,weight/2,w-weight/2,h-weight/2);c.drawRoundRect(r,radius,radius,p);if(weight>0){p.setStyle(Paint.Style.STROKE);p.setStrokeWidth(weight);p.setColor(stroke);c.drawRoundRect(r,radius,radius,p);}}
}
''',
'android/graphics/drawable/RippleDrawable.java':r'''
package android.graphics.drawable;
import android.content.res.ColorStateList;
import android.graphics.Canvas;
public class RippleDrawable extends GradientDrawable {
 final GradientDrawable content;public RippleDrawable(ColorStateList c,GradientDrawable d,GradientDrawable mask){content=d;}
 public void draw(Canvas c,int w,int h){content.draw(c,w,h);}
}
''',
'android/text/TextUtils.java':r'''
package android.text;
public class TextUtils {public enum TruncateAt {END}public static boolean equals(CharSequence a,CharSequence b){return java.util.Objects.equals(a,b);}}
''',
'android/view/Gravity.java':'package android.view; public class Gravity {public static final int CENTER=17,CENTER_VERTICAL=16,TOP=48,LEFT=3,RIGHT=5,BOTTOM=80;}',
'android/view/View.java':r'''
package android.view;
import android.content.*;import android.content.res.*;import android.graphics.*;import android.graphics.drawable.*;
public class View {
 public static final int VISIBLE=0,GONE=8;public int width,height,left,top,visibility,minHeight;public int padL,padT,padR,padB;
 public android.view.ViewGroup.LayoutParams params;public boolean shown=true;private final Context context;private GradientDrawable background;
 public OnClickListener click;public OnScrollChangeListener scrollListener;
 public interface OnClickListener {void onClick(View v);}public interface OnScrollChangeListener {void onScrollChange(View v,int x,int y,int ox,int oy);}
 public View(Context c){context=c;}public Context getContext(){return context;}public Resources getResources(){return context.getResources();}
 public int getWidth(){return width;}public int getHeight(){return height;}public void setFocusable(boolean v){}public void setClickable(boolean v){}
 public void setContentDescription(CharSequence v){}public void invalidate(){}public boolean isShown(){return shown;}public int getWindowVisibility(){return visibility;}
 public boolean postDelayed(Runnable r,long d){return true;}public boolean post(Runnable r){r.run();return true;}public boolean removeCallbacks(Runnable r){return true;}
 public boolean performClick(){if(click!=null)click.onClick(this);return true;}public boolean onTouchEvent(MotionEvent e){return false;}
 protected void onDraw(Canvas c){}protected void onAttachedToWindow(){}protected void onDetachedFromWindow(){}protected void onWindowVisibilityChanged(int v){}protected void onVisibilityChanged(View v,int n){}
 public void setOnClickListener(OnClickListener l){click=l;}public void setOnScrollChangeListener(OnScrollChangeListener l){scrollListener=l;}
 public void setPadding(int l,int t,int r,int b){padL=l;padT=t;padR=r;padB=b;}public void setVisibility(int v){visibility=v;}public int getVisibility(){return visibility;}
 public void setMinimumHeight(int h){minHeight=h;}public void setElevation(float v){}public void setClipToPadding(boolean v){}
 public void setClipToOutline(boolean v){}public void setSelected(boolean v){}
 public void setBackground(GradientDrawable d){background=d;}public void setBackgroundColor(int c){background=new GradientDrawable();background.setColor(c);}
 public int naturalWidth(int avail){return avail;}public int naturalHeight(int w){return minHeight;}
 public void place(int x,int y,int w,int h){left=x;top=y;width=w;height=Math.max(h,minHeight);}
 public void draw(Canvas c){if(visibility==GONE)return;c.save();c.translate(left,top);c.clipRect(0,0,width,height);if(background!=null)background.draw(c,width,height);onDraw(c);if(this instanceof ViewGroup)((ViewGroup)this).drawChildren(c);c.restore();}
}
''',
'android/view/ViewGroup.java':r'''
package android.view;
import android.content.Context;import android.graphics.Canvas;import java.util.*;
public class ViewGroup extends View {
 public static class LayoutParams {public static final int MATCH_PARENT=-1,WRAP_CONTENT=-2;public int width,height;public LayoutParams(int w,int h){width=w;height=h;}}
 public static class MarginLayoutParams extends LayoutParams {public int leftMargin,rightMargin,topMargin,bottomMargin;public MarginLayoutParams(int w,int h){super(w,h);}public void setMargins(int l,int t,int r,int b){leftMargin=l;topMargin=t;rightMargin=r;bottomMargin=b;}}
 public final ArrayList<View>children=new ArrayList<>();public ViewGroup(Context c){super(c);}
 public void addView(View v){addView(v,new LayoutParams(-1,-2));}public void addView(View v,LayoutParams lp){v.params=lp;children.add(v);}
 public void removeAllViews(){children.clear();}public int getChildCount(){return children.size();}public View getChildAt(int i){return children.get(i);}
 public static MarginLayoutParams margin(View v){if(v.params instanceof MarginLayoutParams)return(MarginLayoutParams)v.params;return new MarginLayoutParams(v.params.width,v.params.height);}
 public void drawChildren(Canvas c){for(View v:children)v.draw(c);}
}
''',
'android/widget/LinearLayout.java':r'''
package android.widget;
import android.view.*;import android.content.Context;
public class LinearLayout extends ViewGroup {
 public static final int HORIZONTAL=0,VERTICAL=1;int orientation,gravity;
 public static class LayoutParams extends ViewGroup.MarginLayoutParams {public float weight;public LayoutParams(int w,int h){super(w,h);}public LayoutParams(int w,int h,float f){super(w,h);weight=f;}}
 public LinearLayout(Context c){super(c);}public void setOrientation(int v){orientation=v;}public void setGravity(int g){gravity=g;}
 @Override public void addView(View v){addView(v,new LayoutParams(orientation==VERTICAL?-1:-2,-2));}
 private int childWidth(View v,int avail){if(v.params.width>=0)return v.params.width;if(v.params.width==-1)return avail;return Math.min(avail,v.naturalWidth(avail));}
 private int childHeight(View v,int w){return v.params.height>=0?v.params.height:v.naturalHeight(w);}
 @Override public int naturalHeight(int w){return arrange(w,0,false);}
 private int arrange(int w,int fixedHeight,boolean place){
  int avail=Math.max(1,w-padL-padR),position=orientation==VERTICAL?padT:padL,max=0;
  float weights=0;int fixed=0;
  if(orientation==HORIZONTAL)for(View v:children){if(v.visibility==GONE)continue;MarginLayoutParams m=margin(v);float f=v.params instanceof LayoutParams?((LayoutParams)v.params).weight:0;weights+=f;fixed+=m.leftMargin+m.rightMargin;if(f==0)fixed+=childWidth(v,avail);}
  if(orientation==VERTICAL&&fixedHeight>0)for(View v:children){
   if(v.visibility==GONE)continue;
   MarginLayoutParams m=margin(v);float f=v.params instanceof LayoutParams?((LayoutParams)v.params).weight:0;
   weights+=f;
   fixed+=m.topMargin+m.bottomMargin;
   if(f==0)fixed+=childHeight(v,childWidth(v,avail-m.leftMargin-m.rightMargin));
  }
  for(View v:children){if(v.visibility==GONE)continue;MarginLayoutParams m=margin(v);
   float weight=v.params instanceof LayoutParams?((LayoutParams)v.params).weight:0;
   int cw=orientation==HORIZONTAL&&weight>0?Math.max(0,Math.round((avail-fixed)*weight/Math.max(1,weights))):childWidth(v,Math.max(1,avail-m.leftMargin-m.rightMargin));
   int ch=childHeight(v,cw);if(v.params.height==-1&&fixedHeight>0)ch=fixedHeight-padT-padB-m.topMargin-m.bottomMargin;
   if(orientation==VERTICAL&&fixedHeight>0&&weight>0)ch=Math.max(0,Math.round((fixedHeight-padT-padB-fixed)*weight/weights));
   ch=Math.max(ch,v.minHeight);
   if(orientation==VERTICAL){if(place)v.place(padL+m.leftMargin,position+m.topMargin,cw,ch);position+=ch+m.topMargin+m.bottomMargin;max=Math.max(max,cw+m.leftMargin+m.rightMargin);}
   else {int y=padT+m.topMargin;if((gravity&Gravity.CENTER_VERTICAL)!=0&&fixedHeight>0)y=Math.max(y,(fixedHeight-ch)/2);if(place)v.place(position+m.leftMargin,y,cw,ch);position+=cw+m.leftMargin+m.rightMargin;max=Math.max(max,ch+m.topMargin+m.bottomMargin);}
  }
  return Math.max(minHeight,orientation==VERTICAL?position+padB:max+padT+padB);
 }
 @Override public int naturalWidth(int avail){if(orientation==VERTICAL)return avail;int total=padL+padR;for(View v:children){if(v.visibility==GONE)continue;MarginLayoutParams m=margin(v);total+=childWidth(v,avail)+m.leftMargin+m.rightMargin;}return Math.min(avail,total);}
 @Override public void place(int x,int y,int w,int h){super.place(x,y,w,h);arrange(w,h,true);}
}
''',
'android/widget/FrameLayout.java':r'''
package android.widget;
import android.content.Context;import android.view.*;
public class FrameLayout extends ViewGroup {
 public static class LayoutParams extends ViewGroup.MarginLayoutParams {public int gravity;public LayoutParams(int w,int h){super(w,h);}public LayoutParams(int w,int h,int g){super(w,h);gravity=g;}}
 public FrameLayout(Context c){super(c);}
 @Override public void place(int x,int y,int w,int h){super.place(x,y,w,h);for(View v:children){if(v.visibility==GONE)continue;MarginLayoutParams m=margin(v);int cw=v.params.width>=0?v.params.width:w-padL-padR-m.leftMargin-m.rightMargin;int ch=v.params.height>=0?v.params.height:v.params.height==-1?h-padT-padB-m.topMargin-m.bottomMargin:v.naturalHeight(cw);int left=padL+m.leftMargin,top=padT+m.topMargin;int g=v.params instanceof LayoutParams?((LayoutParams)v.params).gravity:0;if((g&7)==Gravity.RIGHT)left=w-padR-m.rightMargin-cw;if((g&112)==Gravity.BOTTOM)top=h-padB-m.bottomMargin-ch;v.place(left,top,cw,ch);}}
}
''',
'android/widget/ScrollView.java':r'''
package android.widget;
import android.content.Context;import android.graphics.Canvas;import android.view.View;
public class ScrollView extends FrameLayout {
 public int offset,contentHeight;public ScrollView(Context c){super(c);}public void setFillViewport(boolean v){}public void setVerticalScrollBarEnabled(boolean v){}
 @Override public void place(int x,int y,int w,int h){super.place(x,y,w,h);if(!children.isEmpty()){View v=children.get(0);contentHeight=v.naturalHeight(w);v.place(0,0,w,contentHeight);}}
 public void scrollTo(int x,int y){int old=offset;offset=Math.max(0,Math.min(y,Math.max(0,contentHeight-height)));if(scrollListener!=null)scrollListener.onScrollChange(this,0,offset,0,old);}
 public void smoothScrollBy(int x,int y){scrollTo(0,offset+y);}
 @Override public void drawChildren(Canvas c){c.save();c.translate(0,-offset);super.drawChildren(c);c.restore();}
}
''',
'android/widget/TextView.java':r'''
package android.widget;
import android.content.Context;import android.graphics.*;import android.text.TextUtils;import android.view.*;import java.util.*;
public class TextView extends View {
 String value="";float size=14;int color;boolean single;int maxLines=1000,gravity;
 public TextView(Context c){super(c);}public void setText(CharSequence v){value=v.toString();}public CharSequence getText(){return value;}public void setTextSize(float s){size=s;}public void setTextColor(int c){color=c;}
 public void setTypeface(Typeface t){}public void setGravity(int g){gravity=g;}public void setSingleLine(boolean v){single=v;}public void setMaxLines(int n){maxLines=n;}public void setEllipsize(TextUtils.TruncateAt e){}
 public Paint getPaint(){return paint();}
 Paint paint(){Paint p=new Paint(1);p.setTextSize(size*getResources().getDisplayMetrics().scaledDensity);p.setColor(color);return p;}
 ArrayList<String> lines(int w){ArrayList<String>out=new ArrayList<>();Paint p=paint();int avail=Math.max(1,w-padL-padR);if(single){String text=value;if(p.measureText(text)>avail){int n=p.breakText(text,true,Math.max(0,avail-p.measureText("…")),null);text=text.substring(0,n)+"…";}out.add(text);return out;}int from=0;while(from<value.length()&&out.size()<maxLines){int n=Math.max(1,p.breakText(value,from,value.length(),true,avail,null));out.add(value.substring(from,Math.min(value.length(),from+n)));from+=n;}if(out.isEmpty())out.add("");return out;}
 @Override public int naturalWidth(int avail){return Math.min(avail,(int)Math.ceil(paint().measureText(value))+padL+padR);}
 @Override public int naturalHeight(int w){return Math.max(minHeight,Math.round(lines(w).size()*size*getResources().getDisplayMetrics().scaledDensity*1.25f)+padT+padB);}
 @Override protected void onDraw(Canvas c){Paint p=paint();ArrayList<String>lines=lines(width);float lineHeight=p.size*1.25f;float y=padT+p.size;if(gravity==Gravity.CENTER)y=(height-lines.size()*lineHeight)/2+p.size;for(String line:lines){float x=gravity==Gravity.CENTER?width/2f:padL+p.measureText(line)/2f;c.drawText(line,x,y,p);y+=lineHeight;}}
}
''',
'HomePreview.java':r'''
import android.content.Context;import android.graphics.Canvas;import android.view.*;import android.widget.*;
import com.lx04.study.views.HomeScreenView;import java.io.File;import javax.imageio.ImageIO;
public class HomePreview {
 public static void main(String[]args)throws Exception{
  File out=new File(args[0]);out.mkdirs();
  for(String state:new String[]{"home","resume","done","empty","large","offline","sync-error"}){
   Context c=new Context();if(state.equals("large")||state.equals("offline")||state.equals("sync-error"))c.resources.metrics.scaledDensity=1.95f;
   final int[]calls={0};HomeScreenView v=new HomeScreenView(c,true,new HomeScreenView.Listener(){public void onAction(String a){calls[0]++;}public void onScroll(int y){}});
   HomeScreenView.Model m=new HomeScreenView.Model();m.date="2026年12月31日";m.total=4;m.done=1;m.stars=12;m.streak=3;m.mistakes=2;m.playlists=3;m.taskTitle="语文听写第 3 课";m.taskDetail="上次到第 3 / 8 个词，接着来。";m.taskButton="继续任务";
   if(state.equals("resume")){m.resumeTitle="接着上次：月亮上的小兔子";m.resumeDetail="第 3 / 5 段";}
   if(state.equals("done")){m.done=4;m.allDone=true;m.taskTitle="今天全部完成啦";m.taskDetail="收好小皇冠，休息一会儿吧。";m.taskButton="去陪小伙伴";}
   if(state.equals("empty")){m.done=m.total=0;m.taskTitle="选一个小练习";m.taskDetail="今天还没有任务，可以先练一组口算。";m.taskButton="练一组口算";}
   if(state.equals("offline")){m.offline=true;m.syncHint="2 项待同步";m.done=4;m.allDone=true;m.taskTitle="今天全部完成啦";m.taskDetail="打卡已存在音箱，星星同步后到账。";m.taskButton="查看同步";}
   if(state.equals("sync-error")){m.syncHint="12 项未同步 · 2 项需处理";}
   v.bind(m);v.setClock("23:59:59","2026年12月31日","周四");v.place(0,0,800,480);render(v,out,state);
   LinearLayout header=(LinearLayout)((LinearLayout)v.getChildAt(0)).getChildAt(0);
   LinearLayout clockGroup=(LinearLayout)header.getChildAt(1);
   LinearLayout details=(LinearLayout)clockGroup.getChildAt(1);
   TextView clock=(TextView)clockGroup.getChildAt(0), date=(TextView)details.getChildAt(0), weekday=(TextView)details.getChildAt(1);
   checkTextFits(clock);checkTextFits(date);checkTextFits(weekday);checkTextFits((TextView)header.getChildAt(0));
   if(date.getHeight()+weekday.getHeight()>details.getHeight())throw new AssertionError("Clock date and weekday are clipped vertically");
   int clockWidth=clock.getWidth();
   v.setClock("00:00:00","2027年1月1日","周五");v.place(0,0,800,480);
   if(clock.getWidth()!=clockWidth||!"00:00:00".contentEquals(clock.getText()))throw new AssertionError("Clock seconds or width changed incorrectly");
   if(!"2027年1月1日".contentEquals(date.getText()))throw new AssertionError("Clock date did not roll over");
   if(!(m.offline?"离线 · 周五":"周五").contentEquals(weekday.getText()))throw new AssertionError("Clock weekday or offline state is missing");
   checkTextFits(clock);
   checkWidths(v);
   if(state.equals("home"))for(int tab=1;tab<4;tab++){v.selectSection(tab);v.place(0,0,800,480);render(v,out,new String[]{"home","learn","rest","more"}[tab]);checkWidths(v);}
  }
  checkManualVoiceEntry();
  System.out.println("Rendered LX04 desk and tabs at 800x480; verified the manual voice entry without a wake model.");
 }
 static void checkManualVoiceEntry(){
  final String[] action={""};
  HomeScreenView desk=new HomeScreenView(new Context(),false,new HomeScreenView.Listener(){
   public void onAction(String name){action[0]=name;}
   public void onScroll(int y){}
  });
  desk.selectSection(3);
  desk.setWakeStatus("聆听中");
  if(findTile(desk,"语音唤醒")!=null)throw new AssertionError("A model-free home still offers wake diagnostics");
  View manual=findTile(desk,"语音提问");
  if(manual==null)throw new AssertionError("Manual voice entry is missing");
  manual.performClick();
  if(!"ai".equals(action[0]))throw new AssertionError("Manual voice entry did not open the AI teacher");
 }
 static View findTile(View view,String heading){
  if(!(view instanceof ViewGroup))return null;
  ViewGroup group=(ViewGroup)view;
  for(View child:group.children){
   if(child instanceof TextView && heading.contentEquals(((TextView)child).getText()))return group;
   View found=findTile(child,heading);
   if(found!=null)return found;
  }
  return null;
 }
 static void render(HomeScreenView v,File out,String name)throws Exception{
  Canvas canvas=new Canvas(800,480);v.draw(canvas);canvas.finish();ImageIO.write(canvas.image,"png",new File(out,name+".png"));
 }
 static void checkWidths(View v){if(v instanceof ViewGroup)for(View child:((ViewGroup)v).children){if(child.getVisibility()==View.GONE)continue;if(child.left<0||child.left+child.width>v.width+2)throw new AssertionError("Child outside parent: "+child.getClass()+" "+child.left+"+"+child.width+">"+v.width);checkWidths(child);}}
 static void checkTextFits(TextView view){if(view.getPaint().measureText(view.getText().toString())>view.getWidth())throw new AssertionError("Clock text clipped: "+view.getText());}
}
'''
})
for name,code in SHIMS.items():
 path=SOURCES/name;path.parent.mkdir(parents=True,exist_ok=True);path.write_text(code.strip()+'\n')
classes=BUILD/'classes';classes.mkdir(parents=True,exist_ok=True)
real=ROOT/'android/app/src/main/java/com/lx04/study'
subprocess.run(['javac','-encoding','UTF-8','-d',str(classes),*map(str,SOURCES.rglob('*.java')),
 str(real/'Theme.java'),str(real/'views/IconView.java'),str(real/'views/DeskPetView.java'),str(real/'views/HomeScreenView.java')],check=True)
subprocess.run(['java','-Djava.awt.headless=true','-cp',str(classes),'HomePreview',str(BUILD/'renders')],check=True)
