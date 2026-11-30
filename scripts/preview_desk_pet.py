#!/usr/bin/env python3
"""Render the real DeskPetView on desktop Java2D without an Android emulator.

The generated Android API shims are preview-only, under android/build. They run
the production Canvas code, with deterministic time, for artwork/layout checks.
This is not a device screenshot or a substitute for Android hardware testing.
"""
import argparse
import shutil
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / "android/build/pet-preview"
SOURCES = BUILD / "src"
OUT = ROOT / "docs/pet-preview"
SHIMS = {
    "android/animation/ValueAnimator.java": "package android.animation; public class ValueAnimator { public static boolean areAnimatorsEnabled() { return true; } }",
"android/util/DisplayMetrics.java": r"""
package android.util;
public class DisplayMetrics { public float density=1.5f, scaledDensity=1.5f; }
""",
"android/content/res/Resources.java": r"""
package android.content.res;
public class Resources {
 public final android.util.DisplayMetrics metrics=new android.util.DisplayMetrics();
 public android.util.DisplayMetrics getDisplayMetrics(){return metrics;}
}
""",
"android/content/Context.java": r"""
package android.content;
public class Context {
 public final android.content.res.Resources resources=new android.content.res.Resources();
 public android.content.res.Resources getResources(){return resources;}
}
""",
"android/os/SystemClock.java": r"""
package android.os;
public class SystemClock {
 public static long now=100000L;
 public static long uptimeMillis(){return now;}
}
""",
"android/graphics/Typeface.java": r"""
package android.graphics;
public class Typeface {
 public static final String SANS_SERIF="PingFang SC";
 public static final int BOLD=1;
 public static Typeface create(String family,int weight){return new Typeface();}
}
""",
"android/graphics/Paint.java": r"""
package android.graphics;
import java.awt.Font;
import java.awt.font.FontRenderContext;
public class Paint {
 public static final int ANTI_ALIAS_FLAG=1;
 public enum Style {FILL, STROKE}
 public enum Cap {ROUND}
 public enum Join {ROUND}
 public enum Align {CENTER}
 public int color=0xff000000;
 public float size=14f, width=1f;
 public Style style=Style.FILL;
 public Paint(int flags){}
 public void setStyle(Style value){style=value;}
 public void setStrokeCap(Cap value){}
 public void setStrokeJoin(Join value){}
 public void setStrokeWidth(float value){width=value;}
 public void setTextAlign(Align value){}
 public void setTypeface(Typeface value){}
 public void setColor(int value){color=value;}
 public void setAlpha(int value){color=(color&0x00ffffff)|(value<<24);}
 public void setTextSize(float value){size=value;}
 public Font font(){return new Font("PingFang SC",Font.BOLD,14).deriveFont(size);}
 public float measureText(String value){
  return (float)font().getStringBounds(value,new FontRenderContext(null,true,true)).getWidth();
 }
 public int breakText(String value,boolean forward,float max,float[] measured){
  return breakText(value,0,value.length(),forward,max,measured);
 }
 public int breakText(String value,int start,int end,boolean forward,float max,float[] measured){
  int count=0;
  while(start+count<end && measureText(value.substring(start,start+count+1))<=max)count++;
  return count;
 }
}
""",
"android/graphics/RectF.java": r"""
package android.graphics;
public class RectF {
 public float l,t,r,b;
 public void set(float left,float top,float right,float bottom){l=left;t=top;r=right;b=bottom;}
}
""",
"android/graphics/Path.java": r"""
package android.graphics;
public class Path {
 public final java.awt.geom.Path2D.Float shape=new java.awt.geom.Path2D.Float();
 public void reset(){shape.reset();}
 public void moveTo(float x,float y){shape.moveTo(x,y);}
 public void lineTo(float x,float y){shape.lineTo(x,y);}
 public void quadTo(float a,float b,float c,float d){shape.quadTo(a,b,c,d);}
 public void cubicTo(float a,float b,float c,float d,float e,float f){shape.curveTo(a,b,c,d,e,f);}
 public void close(){shape.closePath();}
}
""",
"android/graphics/Canvas.java": r"""
package android.graphics;
import java.awt.*;
import java.awt.geom.*;
import java.awt.image.BufferedImage;
import java.util.ArrayDeque;
public class Canvas {
 public final BufferedImage image;
 private Graphics2D g;
 private final ArrayDeque<Graphics2D> stack=new ArrayDeque<>();
 public int clippedText;
 public boolean captureGeometry;
 public Rectangle2D geometryBounds;
 public Canvas(int width,int height){
  image=new BufferedImage(width,height,BufferedImage.TYPE_INT_ARGB);
  g=image.createGraphics();
  g.setColor(new Color(0xfffff7eb,true));g.fillRect(0,0,width,height);
  g.setRenderingHint(RenderingHints.KEY_ANTIALIASING,RenderingHints.VALUE_ANTIALIAS_ON);
  g.setRenderingHint(RenderingHints.KEY_TEXT_ANTIALIASING,RenderingHints.VALUE_TEXT_ANTIALIAS_ON);
  g.setRenderingHint(RenderingHints.KEY_FRACTIONALMETRICS,RenderingHints.VALUE_FRACTIONALMETRICS_ON);
 }
 public void save(){stack.push(g);g=(Graphics2D)g.create();}
 public void restore(){g.dispose();g=stack.pop();}
 public void translate(float x,float y){g.translate(x,y);}
 public void scale(float x,float y){g.scale(x,y);}
 public void scale(float x,float y,float px,float py){g.translate(px,py);g.scale(x,y);g.translate(-px,-py);}
 public void clipRect(float l,float t,float r,float b){g.clip(new Rectangle2D.Float(l,t,r-l,b-t));}
 public void rotate(float degrees){g.rotate(Math.toRadians(degrees));}
 public void rotate(float degrees,float x,float y){g.rotate(Math.toRadians(degrees),x,y);}
 private void draw(Shape shape,Paint p){
  if(captureGeometry){
   Shape ink=p.style==Paint.Style.STROKE
    ?new BasicStroke(p.width,BasicStroke.CAP_ROUND,BasicStroke.JOIN_ROUND).createStrokedShape(shape):shape;
   Rectangle2D bounds=g.getTransform().createTransformedShape(ink).getBounds2D();
   if(geometryBounds==null)geometryBounds=bounds;else geometryBounds.add(bounds);
  }
  g.setColor(new Color(p.color,true));
  if(p.style==Paint.Style.STROKE){
   g.setStroke(new BasicStroke(p.width,BasicStroke.CAP_ROUND,BasicStroke.JOIN_ROUND));
   g.draw(shape);
  }else g.fill(shape);
 }
 public void drawPath(Path path,Paint p){draw(path.shape,p);}
 public void drawOval(RectF r,Paint p){draw(new Ellipse2D.Float(r.l,r.t,r.r-r.l,r.b-r.t),p);}
 public void drawRoundRect(RectF r,float rx,float ry,Paint p){
  draw(new RoundRectangle2D.Float(r.l,r.t,r.r-r.l,r.b-r.t,rx*2,ry*2),p);
 }
 public void drawLine(float x1,float y1,float x2,float y2,Paint p){draw(new Line2D.Float(x1,y1,x2,y2),p);}
 public void drawText(String value,float x,float y,Paint p){
  g.setColor(new Color(p.color,true));g.setFont(p.font());
  float width=p.measureText(value);
  Rectangle2D bounds=p.font().getStringBounds(value,g.getFontRenderContext());
  Shape actual=g.getTransform().createTransformedShape(
    new Rectangle2D.Double(x-width/2,y+bounds.getY(),width,bounds.getHeight()));
  Rectangle2D box=actual.getBounds2D();
  if(box.getMinX()<-1||box.getMaxX()>image.getWidth()+1||box.getMinY()<-1||box.getMaxY()>image.getHeight()+1)clippedText++;
  g.drawString(value,x-width/2,y);
 }
 public void finish(){if(!stack.isEmpty())throw new AssertionError("Unbalanced Canvas save/restore");g.dispose();}
}
""",
"android/view/MotionEvent.java": r"""
package android.view;
public class MotionEvent {
 public static final int ACTION_DOWN=0,ACTION_UP=1,ACTION_MOVE=2,ACTION_CANCEL=3;
 private final int action;
 private final float x,y;
 public MotionEvent(int a,float px,float py){action=a;x=px;y=py;}
 public int getActionMasked(){return action;}
 public float getX(){return x;}
 public float getY(){return y;}
}
""",
"android/view/View.java": r"""
package android.view;
import android.content.Context;
import android.content.res.Resources;
import android.graphics.Canvas;
import java.util.HashSet;
public class View {
 public static final int VISIBLE=0,GONE=8;
 public int width=800,height=303,window=VISIBLE;
 public boolean shown=true;
 public CharSequence description;
 private final Context context;
 public final HashSet<Runnable> callbacks=new HashSet<>();
 public View(Context c){context=c;}
 public Resources getResources(){return context.getResources();}
 public int getWidth(){return width;}
 public int getHeight(){return height;}
 public void setFocusable(boolean value){}
 public void setClickable(boolean value){}
 public void setContentDescription(CharSequence value){description=value;}
 public void invalidate(){}
 public boolean isShown(){return shown;}
 public int getWindowVisibility(){return window;}
 public boolean postDelayed(Runnable task,long delay){callbacks.add(task);return true;}
 public boolean removeCallbacks(Runnable task){return callbacks.remove(task);}
 public boolean performClick(){return true;}
 public boolean onTouchEvent(MotionEvent e){return false;}
 protected void onDraw(Canvas c){}
 public void draw(Canvas c){onDraw(c);}
 protected void onAttachedToWindow(){}
 protected void onDetachedFromWindow(){}
 protected void onWindowVisibilityChanged(int value){}
 protected void onVisibilityChanged(View view,int value){}
 public void visibility(boolean value){shown=value;onVisibilityChanged(this,value?VISIBLE:GONE);}
 public void detach(){onDetachedFromWindow();}
}
""",
"PetPreview.java": r"""
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.os.SystemClock;
import android.view.MotionEvent;
import com.lx04.study.views.DeskPetView;
import java.io.File;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.Random;
import javax.imageio.ImageIO;

public class PetPreview {
 static Object get(DeskPetView view,String name)throws Exception{
  Field f=DeskPetView.class.getDeclaredField(name);f.setAccessible(true);return f.get(view);
 }
 static void check(boolean value,String message){if(!value)throw new AssertionError(message);}
 static DeskPetView create(String kind,float font)throws Exception{
  SystemClock.now=100000L;
  Context context=new Context();context.resources.metrics.scaledDensity=1.5f*font;
  DeskPetView v=new DeskPetView(context);
  ((Random)get(v,"rng")).setSeed(42);
  v.setPetKind(kind);v.startAnim(2,3,12);
  return v;
 }
 static Canvas draw(DeskPetView v)throws Exception{
  Canvas c=new Canvas(v.width,v.height);v.draw(c);
  check(c.clippedText==0,"Text outside the scene");c.finish();return c;
 }
 static void verify()throws Exception{
  DeskPetView v=create("cat",1);
  draw(v);check(v.callbacks.size()==1,"One scheduled frame");
  v.stopAnim();check(v.callbacks.isEmpty(),"Stopped callbacks");
  draw(v);check(v.callbacks.isEmpty(),"No hidden animation");
  v.resumeAnim();draw(v);check(v.callbacks.size()==1,"Resume animation");
  v.visibility(false);check(v.callbacks.isEmpty(),"Ancestor visibility stops callbacks");
  v.visibility(true);draw(v);check(v.callbacks.size()==1,"Visible animation resumes");
  v.detach();check(v.callbacks.isEmpty(),"Detached callbacks");
  final int[] speech={0};
  v.setInteractionListener((line,aloud)->{if(aloud)speech[0]++;});
  float s=Math.min(v.width/720f,v.height/350f);
  float x=v.width/2f,y=(v.height-350*s)/2+160*s;
  check(!v.onTouchEvent(new MotionEvent(MotionEvent.ACTION_DOWN,0,0)),"Outside touch ignored");
  v.onTouchEvent(new MotionEvent(MotionEvent.ACTION_DOWN,x,y));
  check(speech[0]==0,"Touch down does not speak");
  v.onTouchEvent(new MotionEvent(MotionEvent.ACTION_CANCEL,x,y));
  v.onTouchEvent(new MotionEvent(MotionEvent.ACTION_UP,x,y));
  check(speech[0]==0,"Cancelled touch does not speak");
  v.onTouchEvent(new MotionEvent(MotionEvent.ACTION_DOWN,x,y));
  v.onTouchEvent(new MotionEvent(MotionEvent.ACTION_UP,x,y));
  check(speech[0]==1&&(Integer)get(v,"mood")==1,"Pet on release");
  v.triggerFeed();v.setPetKind("bunny");
  check((Integer)get(v,"mood")==0&&(Float)get(v,"snackProgress")==1f,"Switch clears previous action");
  v.triggerPlay();int afterPlay=speech[0];v.returnToIdle();
  check((Integer)get(v,"mood")==0&&(Long)get(v,"moodUntilMs")==0L&&speech[0]==afterPlay,
        "Standby cancels play and its deadline without speaking");
  SystemClock.now+=80000;v.returnToIdle();
  SystemClock.now+=10001;draw(v);check((Integer)get(v,"mood")==0,"Tapping standby again restarts its idle timer");
  SystemClock.now+=90001;draw(v);check((Integer)get(v,"mood")==4,"Idle nap");
  v.returnToIdle();check((Integer)get(v,"mood")==0,"Standby wakes a sleeping pet");
  SystemClock.now+=90001;draw(v);
  v.performClick();check((Integer)get(v,"mood")==1,"Touch wakes sleeping pet");
  v.setCrownUnlocked(true);check((Boolean)get(v,"crownUnlocked"),"Homework crown");
  for(float font:new float[]{1,1.3f}){
   DeskPetView big=create("bunny",font);
   Method say=DeskPetView.class.getDeclaredMethod("say",String.class,boolean.class);say.setAccessible(true);
   say.invoke(big,"我是棉棉，今天已经积攒了很多很多颗星星，我们一起努力把所有的学习任务都认真完成吧！再长的鼓励也要清楚显示。",false);
   check((Integer)get(big,"bubbleLineCount")==2,"Long speech wraps to two lines");
   Paint p=new Paint(1);p.setTextSize(22*font);
   for(String line:(String[])get(big,"bubbleLines"))check(p.measureText(line)<=591,"Bubble width");
   big.width=800;big.height=303;draw(big);
   big.width=533;big.height=202;draw(big);
  }
  verifyArtworkBounds();
  System.out.println("Verified: touch/cancel/wake, partner reset, crown, hidden/paused callbacks, speech wrapping, 2 sizes and font scales; all pet/action silhouettes stay above speech and inside the card.");
 }
 static void verifyArtworkBounds()throws Exception{
  Method say=DeskPetView.class.getDeclaredMethod("say",String.class,boolean.class);say.setAccessible(true);
  Method height=DeskPetView.class.getDeclaredMethod("bubbleHeight");height.setAccessible(true);
  Method pet=DeskPetView.class.getDeclaredMethod("drawPet",Canvas.class,float.class,float.class);pet.setAccessible(true);
  for(float font:new float[]{1,1.3f})for(String kind:new String[]{"cat","dog","bunny"})for(int mood=0;mood<5;mood++){
   DeskPetView view=create(kind,font);view.setCrownUnlocked(true);
   Field mf=DeskPetView.class.getDeclaredField("mood");mf.setAccessible(true);mf.set(view,mood);
   say.invoke(view,"认真完成今天的学习任务，再一起玩耍吧！这是一句需要换行、也不能遮住小伙伴的长长鼓励。",false);
   float bubbleHeight=(Float)height.invoke(view),ground=Math.min(280f,330f-bubbleHeight);
   for(int frame=0;frame<50;frame++){
    float age=frame*0.068f,t=age+0.1f;
    float hop=0,sway=0,squash=(float)Math.sin(t*2.5f)*0.012f;
    if(mood==1){hop=-Math.abs((float)Math.sin(age*6.5f))*13;squash+=(float)Math.sin(age*13)*0.035f;}
    if(mood==3){hop=-Math.abs((float)Math.sin(age*6.3f))*22;sway=(float)Math.sin(age*3.1f)*34;}
    if(mood==2)squash+=(float)Math.sin(age*12)*0.018f;
    if(mood==4)squash=-0.1f+(float)Math.sin(t*1.8f)*0.014f;
    float scale=Math.min(1f,(ground-48f)/232f);
    Canvas c=new Canvas(720,350);c.captureGeometry=true;c.save();
    c.translate(360+sway,ground+hop);c.scale(scale*(1-squash*0.5f),scale*(1+squash));
    pet.invoke(view,c,t,age);c.restore();c.finish();
    check(c.geometryBounds.getMinY()>=2,"Clipped ears/crown: "+kind+" mood "+mood);
    check(c.geometryBounds.getMaxY()<342-bubbleHeight,"Speech overlaps pet: "+kind+" mood "+mood);
    check(c.geometryBounds.getMinX()>20&&c.geometryBounds.getMaxX()<700,"Pet outside card");
   }
  }
 }
 public static void main(String[] args)throws Exception{
  File out=new File(args[0]);out.mkdirs();verify();
  boolean frames=args.length>1&&args[1].equals("frames");
  File frameRoot=new File(args[2]);
  String[] kinds={"cat","dog","bunny"},moods={"idle","pet","feed","play","sleep"};
  int rendered=0;
  for(String kind:kinds)for(String mood:moods){
   DeskPetView v=create(kind,1);v.width=720;v.height=350;
   if(mood.equals("pet"))v.triggerPetting();
   if(mood.equals("feed"))v.triggerFeed();
   if(mood.equals("play"))v.triggerPlay();
   if(mood.equals("sleep"))SystemClock.now+=90001;
   int count=frames?32:1;
   File directory=new File(frameRoot,kind+"-"+mood);directory.mkdirs();
   for(int i=0;i<count;i++){
    SystemClock.now+=50;
    Canvas c=draw(v);
    if(frames)ImageIO.write(c.image,"png",new File(directory,String.format("%03d.png",i)));
    if(i==(frames?8:0))ImageIO.write(c.image,"png",new File(out,kind+"-"+mood+".png"));
    rendered++;
   }
   v.stopAnim();
  }
  DeskPetView crown=create("cat",1);crown.setCrownUnlocked(true);
  crown.width=800;crown.height=303;
  ImageIO.write(draw(crown).image,"png",new File(out,"cat-crown-lx04.png"));
  DeskPetView large=create("bunny",1.3f);large.width=800;large.height=303;
  ImageIO.write(draw(large).image,"png",new File(out,"bunny-large-text-lx04.png"));
  System.out.println("Rendered "+rendered+" frames directly from DeskPetView.java");
 }
}
""",
}

ARTWORK_SHIMS = {
"com/lx04/study/R.java": r"""
package com.lx04.study;
public class R {
 public static class drawable {
  public static final int pet_cutout_cat=1, pet_cutout_dog=2, pet_cutout_bunny=3;
 }
}
""",
"android/graphics/Bitmap.java": r"""
package android.graphics;
import java.awt.image.BufferedImage;
import java.util.Arrays;
public class Bitmap {
 public enum Config {ARGB_8888}
 final BufferedImage image;
 Bitmap(BufferedImage image){this.image=image;}
 public static Bitmap createBitmap(int w,int h,Config config){return new Bitmap(new BufferedImage(w,h,BufferedImage.TYPE_INT_ARGB));}
 public int getWidth(){return image.getWidth();}
 public int getHeight(){return image.getHeight();}
 public int getAllocationByteCount(){return getWidth()*getHeight()*4;}
 public int getPixel(int x,int y){return image.getRGB(x,y);}
 public void setPixel(int x,int y,int color){image.setRGB(x,y,color);}
 public void getPixels(int[] dst,int offset,int stride,int x,int y,int w,int h){image.getRGB(x,y,w,h,dst,offset,stride);}
 public void setPixels(int[] src,int offset,int stride,int x,int y,int w,int h){image.setRGB(x,y,w,h,src,offset,stride);}
 public void eraseColor(int value){
  int[] row=new int[getWidth()];Arrays.fill(row,value);
  for(int y=0;y<getHeight();y++)setPixels(row,0,row.length,0,y,row.length,1);
 }
}
""",
"android/graphics/BitmapFactory.java": r"""
package android.graphics;
import android.content.res.Resources;
import java.io.*;
import javax.imageio.ImageIO;
public class BitmapFactory {
 public static Bitmap decodeResource(Resources resources,int id){
  String[] names={"","cat","dog","bunny"};
  try{return new Bitmap(ImageIO.read(new File(System.getProperty("pet.atlases"),names[id]+".png")));}
  catch(IOException error){throw new AssertionError("Cannot load atlas",error);}
 }
}
""",
"android/graphics/Color.java": "package android.graphics; public class Color {public static final int TRANSPARENT=0;}",
"android/graphics/Rect.java": r"""
package android.graphics;
public class Rect {
 public int left,top,right,bottom;
 public void set(int left,int top,int right,int bottom){this.left=left;this.top=top;this.right=right;this.bottom=bottom;}
 public int width(){return right-left;}
 public int height(){return bottom-top;}
}
""",
"android/graphics/Shader.java": "package android.graphics; public class Shader {public enum TileMode {CLAMP}}",
"android/graphics/RadialGradient.java": r"""
package android.graphics;
public class RadialGradient extends Shader {
 final java.awt.RadialGradientPaint paint;
 public RadialGradient(float x,float y,float radius,int[] colors,float[] stops,TileMode mode){
  java.awt.Color[] palette=new java.awt.Color[colors.length];
  for(int i=0;i<colors.length;i++)palette[i]=new java.awt.Color(colors[i],true);
  paint=new java.awt.RadialGradientPaint(x,y,radius,stops,palette);
 }
}
""",
"android/util/LruCache.java": r"""
package android.util;
import java.util.LinkedHashMap;
public class LruCache<K,V> {
 private final int capacity;
 private int size;
 private final LinkedHashMap<K,V> entries=new LinkedHashMap<>(4,.75f,true);
 public LruCache(int capacity){this.capacity=capacity;}
 protected int sizeOf(K key,V value){return 1;}
 public V get(K key){return entries.get(key);}
 public V put(K key,V value){
  V previous=entries.put(key,value);
  if(previous!=null)size-=sizeOf(key,previous);
  size+=sizeOf(key,value);
  while(size>capacity){
   K eldest=entries.keySet().iterator().next();
   size-=sizeOf(eldest,entries.remove(eldest));
  }
  return previous;
 }
}
""",
}

ARTWORK_CANVAS = r"""
 public Canvas(){}
 public void setBitmap(Bitmap bitmap){
  if(!stack.isEmpty())throw new AssertionError("Canvas target changed while saved");
  if(g!=null)g.dispose();image=bitmap.image;g=image.createGraphics();
  g.setRenderingHint(RenderingHints.KEY_INTERPOLATION,RenderingHints.VALUE_INTERPOLATION_BILINEAR);
 }
 public void drawCircle(float x,float y,float radius,Paint p){
  draw(new Ellipse2D.Float(x-radius,y-radius,2*radius,2*radius),p);
 }
 public void drawBitmap(Bitmap bitmap,Rect src,RectF dst,Paint p){
  int x=src==null?0:src.left,y=src==null?0:src.top;
  int w=src==null?bitmap.getWidth():src.width(),h=src==null?bitmap.getHeight():src.height();
  BufferedImage section=bitmap.image.getSubimage(x,y,w,h);
  AffineTransform placement=new AffineTransform();
  placement.translate(dst.left,dst.top);placement.scale(dst.width()/w,dst.height()/h);
  Composite original=g.getComposite();g.setComposite(AlphaComposite.SrcOver.derive(p.getAlpha()/255f));
  g.drawImage(section,placement,null);g.setComposite(original);
 }
 public void drawBitmap(Bitmap bitmap,float x,float y,Paint p){
  RectF dst=new RectF();dst.set(x,y,x+bitmap.getWidth(),y+bitmap.getHeight());drawBitmap(bitmap,null,dst,p);
 }
 public void drawBitmapMesh(Bitmap bitmap,int columns,int rows,float[] points,int offset,int[] colors,int colorOffset,Paint p){
  if(p.getAlpha()==0)return;
  AffineTransform current=g.getTransform();
  float[] transformed=new float[(columns+1)*(rows+1)*2];
  current.transform(points,offset,transformed,0,transformed.length/2);
  float minX=transformed[0],maxX=minX,minY=transformed[1],maxY=minY;
  for(int i=0;i<transformed.length;i+=2){
   minX=Math.min(minX,transformed[i]);maxX=Math.max(maxX,transformed[i]);
   minY=Math.min(minY,transformed[i+1]);maxY=Math.max(maxY,transformed[i+1]);
  }
  int left=Math.max(0,(int)Math.floor(minX)),top=Math.max(0,(int)Math.floor(minY));
  int right=Math.min(image.getWidth(),(int)Math.ceil(maxX)),bottom=Math.min(image.getHeight(),(int)Math.ceil(maxY));
  if(right<=left||bottom<=top)return;
  int[] source=bitmap.image.getRGB(0,0,bitmap.getWidth(),bitmap.getHeight(),null,0,bitmap.getWidth());
  BufferedImage layer=new BufferedImage(right-left,bottom-top,BufferedImage.TYPE_INT_ARGB);
  int[] pixels=((DataBufferInt)layer.getRaster().getDataBuffer()).getData();
  boolean mirrored=current.getDeterminant()<0;
  for(int y=0;y<rows;y++)for(int x=0;x<columns;x++){
   int a=(y*(columns+1)+x)*2,b=a+2,d=a+2*(columns+1),c=d+2;
   renderTriangle(source,bitmap.getWidth(),bitmap.getHeight(),columns,rows,transformed,pixels,left,top,right,bottom,mirrored,a,b,c);
   renderTriangle(source,bitmap.getWidth(),bitmap.getHeight(),columns,rows,transformed,pixels,left,top,right,bottom,mirrored,a,c,d);
  }
  Composite original=g.getComposite();g.setComposite(AlphaComposite.SrcOver.derive(p.getAlpha()/255f));
  try{
   AffineTransform placement=current.createInverse();placement.translate(left,top);
   g.drawImage(layer,placement,null);
  }catch(NoninvertibleTransformException error){throw new AssertionError(error);}
  g.setComposite(original);
 }
 private static void renderTriangle(int[] source,int sw,int sh,int columns,int rows,float[] v,int[] output,
  int left,int top,int right,int bottom,boolean mirrored,int a,int b,int c){
  float ax=v[a],ay=v[a+1],bx=v[b],by=v[b+1],cx=v[c],cy=v[c+1];
  float dx1=bx-ax,dy1=by-ay,dx2=cx-ax,dy2=cy-ay,area=dx1*dy2-dy1*dx2;
  if(!(mirrored?area<0:area>0))throw new AssertionError("Folded pose mesh at vertex "+a/2+" area="+area);
  int xmax=Math.min(right,(int)Math.ceil(Math.max(ax,Math.max(bx,cx))));
  int ymax=Math.min(bottom,(int)Math.ceil(Math.max(ay,Math.max(by,cy))));
  int xmin=Math.max(left,(int)Math.floor(Math.min(ax,Math.min(bx,cx))));
  int ymin=Math.max(top,(int)Math.floor(Math.min(ay,Math.min(by,cy))));
  int stride=columns+1;
  float su=sw/(float)columns,sv=sh/(float)rows;
  float ua=(a/2%stride)*su,va=(a/2/stride)*sv,ub=(b/2%stride)*su,vb=(b/2/stride)*sv;
  float uc=(c/2%stride)*su,vc=(c/2/stride)*sv;
  for(int y=ymin;y<ymax;y++)for(int x=xmin;x<xmax;x++){
   float dx=x+.5f-ax,dy=y+.5f-ay;
   float wb=(dx*dy2-dy*dx2)/area,wc=(dx1*dy-dy1*dx)/area;
   if(wb<-.0001f||wc<-.0001f||wb+wc>1.0001f)continue;
   float u=ua+wb*(ub-ua)+wc*(uc-ua)-.5f,vv=va+wb*(vb-va)+wc*(vc-va)-.5f;
   output[(y-top)*(right-left)+x-left]=bilinear(source,sw,sh,u,vv);
  }
 }
 private static int bilinear(int[] pixels,int width,int height,float u,float v){
  u=Math.max(0,Math.min(width-1,u));v=Math.max(0,Math.min(height-1,v));
  int x=(int)u,y=(int)v,x1=Math.min(x+1,width-1),y1=Math.min(y+1,height-1);
  float fx=u-x,fy=v-y;
  int a=pixels[y*width+x],b=pixels[y*width+x1],c=pixels[y1*width+x],d=pixels[y1*width+x1];
  float wa=(a>>>24)*(1-fx)*(1-fy),wb=(b>>>24)*fx*(1-fy),wc=(c>>>24)*(1-fx)*fy,wd=(d>>>24)*fx*fy;
  float alpha=wa+wb+wc+wd;if(alpha<.5f)return 0;
  int value=Math.round(alpha)<<24;
  for(int shift=0;shift<24;shift+=8){
   int channel=Math.round((((a>>>shift)&255)*wa+((b>>>shift)&255)*wb+((c>>>shift)&255)*wc+((d>>>shift)&255)*wd)/alpha);
   value|=channel<<shift;
  }
  return value;
 }
"""

ARTWORK_PREVIEW = r"""
package com.lx04.study.views;

import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Canvas;
import android.os.SystemClock;
import java.awt.Color;
import java.awt.Font;
import java.awt.FontMetrics;
import java.awt.Graphics2D;
import java.awt.RenderingHints;
import java.awt.image.BufferedImage;
import java.awt.image.DataBufferByte;
import java.io.BufferedOutputStream;
import java.lang.reflect.Field;
import java.util.Arrays;
import java.util.Random;

public class IllustratedPetPreview {
 static final int WIDTH=816,HEIGHT=382,SIDE=240,FPS=20;
 static final int PAPER=0xfffff7eb;
 static final String[] KINDS={"cat","dog","bunny"};
 static final String[] ACTIONS={"待机","摸头","喂食","玩球","睡觉"};

 static DeskPetView create(String kind,Context context)throws Exception{
  DeskPetView pet=new DeskPetView(context);
  pet.width=pet.height=SIDE;
  Field rng=DeskPetView.class.getDeclaredField("rng");rng.setAccessible(true);
  ((Random)rng.get(pet)).setSeed(42+kind.hashCode());
  pet.setPoseRenderer(new PetArtwork(context.getResources()));
  pet.setPetKind(kind);pet.startAnim(0,0,0);
  return pet;
 }
 static BufferedImage draw(DeskPetView pet){
  Canvas frame=new Canvas(pet.width,pet.height);
  try{pet.draw(frame);frame.finish();return frame.image;}
  catch(AssertionError error){throw new AssertionError(pet.getPetKind()+" "+pet.getPoseLabel()+" at "+SystemClock.now,error);}
 }
 static void check(boolean value,String message){if(!value)throw new AssertionError(message);}
 static void action(DeskPetView pet,int pose){
  switch(pose){
   case 1:pet.triggerPetting();break;
   case 2:pet.triggerFeed();break;
   case 3:pet.triggerPlay();break;
   case 4:pet.toggleSleep();break;
   default:pet.returnToIdle();
  }
 }
 static int[] pixels(BufferedImage image){return image.getRGB(0,0,image.getWidth(),image.getHeight(),null,0,image.getWidth());}
 static void verify()throws Exception{
  Context context=new Context();
  for(String kind:KINDS){
   for(int pose=0;pose<ACTIONS.length;pose++){
    SystemClock.now=100000L;DeskPetView pet=create(kind,context);
    draw(pet);action(pet,pose);draw(pet);
    SystemClock.now+=350;int[] still=pixels(draw(pet));
    check(still[0]==PAPER && still[SIDE-1]==PAPER,"Transparent corner coverage: "+kind);
    boolean animated=false;
    for(int next=0;next<12;next++){
     SystemClock.now+=95;
     animated|=!Arrays.equals(still,pixels(draw(pet)));
    }
    check(animated,"No animated frames for "+kind+" action "+pose);
    check(pet.callbacks.size()==1,"Expected one active frame callback");
    pet.visibility(false);check(pet.callbacks.isEmpty(),"Hidden animation retained callbacks");
    pet.visibility(true);draw(pet);check(pet.callbacks.size()==1,"Animation did not resume");
    pet.stopAnim();draw(pet);check(pet.callbacks.isEmpty(),"Stopped animation retained callbacks");
   }
   SystemClock.now=100000L;DeskPetView pet=create(kind,context);action(pet,0);
   ValueAnimator.enabled=false;
   int[] still=pixels(draw(pet));
   SystemClock.now+=1150;
   check(Arrays.equals(still,pixels(draw(pet))),"Reduced motion should retain a static pose");
   ValueAnimator.enabled=true;
  }
  System.err.println("Verified illustrated renderer in all 15 pet/action combinations, visibility and reduced motion.");
 }

 static Font font(int style,int size){
  for(String family:new String[]{"PingFang SC","Hiragino Sans GB","Arial Unicode MS",Font.DIALOG}){
   Font font=new Font(family,style,size);
   if(font.canDisplayUpTo("小橘豆包棉棉动作预览")<0)return font;
  }
  return new Font(Font.DIALOG,style,size);
 }
 static void label(Graphics2D g,String words,int x,int y,Font font,int color,boolean center){
  g.setFont(font);g.setColor(new Color(color));
  FontMetrics metrics=g.getFontMetrics();
  g.drawString(words,center?x-metrics.stringWidth(words)/2:x,y);
 }

 public static void main(String[] args)throws Exception{
  verify();SystemClock.now=100000L;
  Context context=new Context();DeskPetView[] pets=new DeskPetView[KINDS.length];
  for(int i=0;i<pets.length;i++)pets[i]=create(KINDS[i],context);
  BufferedImage result=new BufferedImage(WIDTH,HEIGHT,BufferedImage.TYPE_3BYTE_BGR);
  byte[] bytes=((DataBufferByte)result.getRaster().getDataBuffer()).getData();
  Font title=font(Font.BOLD,26), tag=font(Font.PLAIN,15), name=font(Font.BOLD,18), caption=font(Font.PLAIN,15);
  try(BufferedOutputStream output=new BufferedOutputStream(System.out,1<<20)){
   for(int pose=0;pose<ACTIONS.length;pose++){
    for(DeskPetView pet:pets)action(pet,pose);
    boolean responds=pose>0&&pose<4;
    int idleFrames=0,limit=pose==0?168:pose==4?118:180;
    for(int frame=0;frame<limit;frame++){
     Graphics2D g=result.createGraphics();
     g.setRenderingHint(RenderingHints.KEY_ANTIALIASING,RenderingHints.VALUE_ANTIALIAS_ON);
     g.setRenderingHint(RenderingHints.KEY_TEXT_ANTIALIASING,RenderingHints.VALUE_TEXT_ANTIALIAS_ON);
     g.setColor(new Color(PAPER,true));g.fillRect(0,0,WIDTH,HEIGHT);
     label(g,ACTIONS[pose],33,48,title,0x3f2d24,false);
     for(int i=0;i<ACTIONS.length;i++){
      int x=WIDTH-308+i*56;
      if(i==pose){g.setColor(new Color(0xeadace));g.fillRoundRect(x-23,27,46,30,18,18);}
      label(g,ACTIONS[i],x,47,tag,i==pose?0x3f2d24:0x87756a,true);
     }
     for(int i=0;i<pets.length;i++){
      int x=30+i*258;
      g.drawImage(draw(pets[i]),x,65,null);
      label(g,pets[i].getPetName(),x+SIDE/2,321,name,0x49362b,true);
      label(g,pets[i].getCaption(),x+SIDE/2,347,caption,0x735e51,true);
     }
     g.dispose();output.write(bytes);SystemClock.now+=1000/FPS;
     if(responds && "待机".equals(pets[0].getPoseLabel()) && ++idleFrames>=10)break;
    }
    check(!responds||idleFrames>=10,"Action did not return to standby: "+ACTIONS[pose]);
   }
  }
 }
}
"""

def artwork_shims():
    shims = {name: content for name, content in SHIMS.items() if name != "PetPreview.java"}
    shims.update(ARTWORK_SHIMS)
    shims["com/lx04/study/views/IllustratedPetPreview.java"] = ARTWORK_PREVIEW
    shims["android/animation/ValueAnimator.java"] = """package android.animation;
public class ValueAnimator {public static boolean enabled=true;public static boolean areAnimatorsEnabled(){return enabled;}}"""
    resources = shims["android/content/res/Resources.java"]
    shims["android/content/res/Resources.java"] = resources.replace("public class Resources {", "public class Resources {public static class NotFoundException extends RuntimeException {}")
    paint = shims["android/graphics/Paint.java"]
    shims["android/graphics/Paint.java"] = paint.replace("public static final int ANTI_ALIAS_FLAG=1;", """public static final int ANTI_ALIAS_FLAG=1, FILTER_BITMAP_FLAG=2;
 public Shader shader;
 public void setShader(Shader shader){this.shader=shader;}
 public int getAlpha(){return color>>>24;}""")
    shims["android/graphics/RectF.java"] = r"""
package android.graphics;
public class RectF {
 public float left,top,right,bottom;
 public RectF(){}
 public RectF(float l,float t,float r,float b){set(l,t,r,b);}
 public void set(float l,float t,float r,float b){left=l;top=t;right=r;bottom=b;}
 public void set(RectF r){set(r.left,r.top,r.right,r.bottom);}
 public float width(){return right-left;}
 public float height(){return bottom-top;}
 public float centerX(){return (left+right)*.5f;}
 public float centerY(){return (top+bottom)*.5f;}
 public void offset(float dx,float dy){set(left+dx,top+dy,right+dx,bottom+dy);}
}
"""
    canvas = shims["android/graphics/Canvas.java"].replace("import java.awt.image.BufferedImage;", "import java.awt.image.*;")
    canvas = canvas.replace("public final BufferedImage image;", "public BufferedImage image;")
    canvas = canvas.replace("r.r-r.l", "r.right-r.left").replace("r.b-r.t", "r.bottom-r.top").replace("r.l,r.t,", "r.left,r.top,")
    canvas = canvas.replace("g.setColor(new Color(p.color,true));\n  if(p.style", """Composite original=g.getComposite();
  if(p.shader instanceof RadialGradient){
   g.setPaint(((RadialGradient)p.shader).paint);
   g.setComposite(AlphaComposite.SrcOver.derive(p.getAlpha()/255f));
  }else g.setColor(new java.awt.Color(p.color,true));
  if(p.style""").replace("}else g.fill(shape);", "}else g.fill(shape);\n  g.setComposite(original);")
    canvas = canvas.replace("new Color(", "new java.awt.Color(")
    shims["android/graphics/Canvas.java"] = canvas.replace(" public void finish()", ARTWORK_CANVAS + " public void finish()")
    return shims

def render_illustrated(output):
    app = ROOT / "android/app/src/main"
    views = app / "java/com/lx04/study/views"
    sources = [views / name for name in (
        "DeskPetView.java", "PetArtwork.java", "PetMotion.java", "PetChoreography.java", "PetMeal.java", "DogBoneLayer.java"
    )]
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="lx04-pet-preview-") as tmp:
        scratch = Path(tmp)
        video = scratch / "lx04-pets-motion.mp4"
        gif = scratch / "lx04-pets-motion.gif"
        for kind in ("cat", "dog", "bunny"):
            subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i",
                            str(app / f"res/drawable-nodpi/pet_cutout_{kind}.webp"), "-frames:v", "1",
                            "-update", "1", str(scratch / f"{kind}.png")], check=True)
        generated = scratch / "src"
        for name, content in artwork_shims().items():
            target = generated / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(content.strip() + "\n", encoding="utf-8")
        classes = scratch / "classes"
        classes.mkdir()
        subprocess.run(["javac", "-encoding", "UTF-8", "-d", str(classes),
                        *map(str, generated.rglob("*.java")), *map(str, sources)], check=True)
        command = ["java", "-Xmx256m", "-Djava.awt.headless=true", f"-Dpet.atlases={scratch}",
                   "-cp", str(classes), "com.lx04.study.views.IllustratedPetPreview"]
        with subprocess.Popen(command, stdout=subprocess.PIPE) as renderer:
            try:
                subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "rawvideo",
                                "-pixel_format", "bgr24", "-video_size", "816x382", "-framerate", "20", "-i", "-",
                                "-c:v", "libx264", "-crf", "21", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
                                str(video)], stdin=renderer.stdout, check=True)
            finally:
                renderer.stdout.close()
            if renderer.wait() != 0:
                raise RuntimeError("Desktop illustrated pet rendering failed")
        subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", str(video),
                        "-vf", "fps=12,scale=700:-1,split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer",
                        "-loop", "0", str(gif)], check=True)
        for artifact in (video, gif):
            shutil.copyfile(artifact, output / artifact.name)
    print("Illustrated previews:", output / video.name, output / gif.name)

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--animate", action="store_true", help="Also render action GIFs with ffmpeg")
    parser.add_argument("--illustrated", action="store_true", help="Render the Android illustrated renderer to a combined desktop video and GIF")
    parser.add_argument("--output-dir", type=Path, help="Preview output directory")
    args = parser.parse_args()
    if args.illustrated:
        render_illustrated(args.output_dir or ROOT / "dist")
        return
    output = args.output_dir or OUT
    for name, content in SHIMS.items():
        target = SOURCES / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(content.strip()+"\n")
    classes = BUILD / "classes"
    classes.mkdir(parents=True, exist_ok=True)
    source = ROOT / "android/app/src/main/java/com/lx04/study/views/DeskPetView.java"
    subprocess.run(["javac", "-encoding", "UTF-8", "-d", str(classes),
                    *map(str, SOURCES.rglob("*.java")), str(source)], check=True)
    subprocess.run(["java", "-Djava.awt.headless=true", "-cp", str(classes),
                    "PetPreview", str(output), "frames" if args.animate else "stills", str(BUILD/"frames")], check=True)
    if args.animate:
        for kind in ("cat", "dog", "bunny"):
            for mood in ("idle", "pet", "feed", "play", "sleep"):
                subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
                    "-framerate", "20", "-i", str(BUILD/f"frames/{kind}-{mood}/%03d.png"),
                    "-vf", "split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer",
                    "-loop", "0", str(output/f"{kind}-{mood}.gif")], check=True)
    print("Preview artifacts:", output)

if __name__ == "__main__":
    main()
