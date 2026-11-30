#!/usr/bin/env python3
"""Host regressions for native textbook cache, authenticated PDF and progress.

Uses synthetic bytes and a loopback server only. No real textbook download,
production backend writes, credentials, microphone or device interaction.
"""
from pathlib import Path
import shutil
import subprocess
from verify_learning_flow import SOURCES as FLOW, JAR, method

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / 'android/build/textbooks-android-checks'

CHECKS = r'''
package com.lx04.study;
import android.content.*;
import org.json.*;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.*;
import java.util.concurrent.atomic.*;

public class TextbookChecks {
 static int assertions;
 static void check(boolean value,String message){assertions++;if(!value)throw new AssertionError(message);}
 static byte[] pdf="%PDF-1.4\nsynthetic host fixture\n%%EOF\n".getBytes(StandardCharsets.UTF_8);
 static String sha=TextbookCache.digest(pdf);
 static File root=new File(System.getProperty("checks.dir"));
 static Context context=new Context();
 static TextbookCache cache(String connection){return new TextbookCache(new File(root,"cache"),context.getSharedPreferences("textbook-tests",0),connection);}
 static JSONObject progress(int page,long time)throws Exception{return new JSONObject().put("textbook_id",1).put("page",page).put("lesson_id",0).put("updated_at_ms",time);}
 static void expectBad(byte[] bytes,String hash,long size,String name)throws Exception{
  File target=new File(root,"invalid/"+name+".pdf");boolean failed=false;
  try{TextbookCache.copyPdf(new ByteArrayInputStream(bytes),target,hash,size);}catch(Exception expected){failed=true;}
  check(failed&&!target.exists(),"Invalid PDF never becomes a cached book: "+name);
  File[] parts=target.getParentFile().listFiles((d,n)->n.endsWith(".part"));check(parts==null||parts.length==0,"Failed download cleans temporary files: "+name);
 }
 static void cacheChecks()throws Exception{
  TextbookCache a=cache("base\nprivate-device-token");TextbookCache other=cache("another-backend\nprivate-device-token");
  check(!a.pdf(sha).getPath().contains("private-device-token")&&!a.pdf(sha).equals(other.pdf(sha)),"Private PDF path hashes the connection and never exposes token text");
  boolean traversal=false;try{a.pdf("../outside");}catch(IllegalArgumentException expected){traversal=true;}check(traversal,"Only a 64-hex SHA may form a cache filename");
  File good=a.pdf(sha);InputStream chunks=new FilterInputStream(new ByteArrayInputStream(pdf)){public int read(byte[]b,int o,int n)throws IOException{return super.read(b,o,Math.min(1,n));}};
  TextbookCache.copyPdf(chunks,good,sha,pdf.length);check(a.validPdf(good,sha),"SHA and PDF header validate even with single-byte network chunks");
  check(!a.validPdf(good,String.join("",Collections.nCopies(64,"0"))),"Cached bytes are rehashed before opening");
  expectBad("not-a-pdf".getBytes(StandardCharsets.UTF_8),TextbookCache.digest("not-a-pdf".getBytes(StandardCharsets.UTF_8)),9,"bad-header");
  expectBad(pdf,String.join("",Collections.nCopies(64,"0")),pdf.length,"wrong-hash");
  expectBad(pdf,sha,pdf.length-1,"larger-than-record");expectBad(pdf,sha,pdf.length+1,"truncated");expectBad(pdf,sha,TextbookCache.MAX_BYTES+1,"over-50MiB");
  a.record(sha,1,3,11,1000);a.record(sha,2,1,22,1100);
  check(a.progress(sha,1).page==3&&a.progress(sha,2).page==1,"Same PDF imported as two books has independent reading positions");
  check(other.progress(sha,1).updatedAtMs==0,"Another backend/account cannot see reading position");
  a.details(sha,1,new JSONObject().put("book",new JSONObject().put("id",1)).put("lessons",new JSONArray().put("first term")));
  a.details(sha,2,new JSONObject().put("book",new JSONObject().put("id",2)).put("lessons",new JSONArray().put("second term")));
  check(a.details(sha,1).getJSONObject("book").getLong("id")==1&&a.details(sha,2).getJSONArray("lessons").getString(0).equals("second term"),"Offline details and lessons use both book ID and SHA");
  a.books(new JSONArray().put(new JSONObject().put("id",1)).put(new JSONObject().put("id",2)));a.removeBook(1,sha);
  check(a.details(sha,1)==null&&a.details(sha,2)!=null&&a.books().length()==1,"Archiving one identical-PDF book does not remove the other book's details");
  a.characterIndex(sha,11,1,3);check(a.characterIndex(sha,11,1)==3&&a.characterIndex(sha,11,2)==0&&a.characterIndex(sha,22,1)==0,"Character bookmark separates lesson identity and published revision");
  a.record(sha,1,4,0,2000);TextbookCache.Progress remote=a.reconcile(sha,1,progress(8,3000));
  check(remote.page==8&&!remote.pending,"Newer server reading position replaces older offline position");
  check(a.record(sha,1,2,0,2500).page==8,"A late older local event cannot overwrite a newer known position");
  check(a.reconcile(sha,1,progress(2,2000)).page==8,"A stale server response cannot roll back local knowledge");
  a.record(sha,1,9,0,4000);check(a.reconcile(sha,1,progress(8,3000)).pending&&a.progress(sha,1).page==9,"Late acknowledgement does not erase a page turned while request was in flight");
  check(!a.reconcile(sha,1,progress(9,4000)).pending,"Equal server acknowledgement clears only the matching pending event");
  String anotherSha=TextbookCache.digest("%PDF-1.4 different edition".getBytes(StandardCharsets.UTF_8));check(a.progress(anotherSha,1).page==1&&a.progress(anotherSha,1).updatedAtMs==0,"Changed PDF content starts a distinct progress scope");
  ((Context.Memory)context.getSharedPreferences("textbook-tests",0)).failNextCommit=true;boolean durable=false;try{a.record(sha,1,10,0,5000);}catch(IllegalStateException expected){durable=true;}check(durable&&a.progress(sha,1).page==9,"Failed durable write cannot pretend to save a new reading position");
 }

 static class GatePrefs implements SharedPreferences {
  final Context.Memory inner=new Context.Memory();final java.util.concurrent.CountDownLatch read=new java.util.concurrent.CountDownLatch(1),release=new java.util.concurrent.CountDownLatch(1);final AtomicBoolean once=new AtomicBoolean();
  public String getString(String key,String fallback){String value=inner.getString(key,fallback);if(Thread.currentThread().getName().equals("older-textbook-ack")&&key.endsWith(":progress")&&once.compareAndSet(false,true)){read.countDown();try{if(!release.await(3,java.util.concurrent.TimeUnit.SECONDS))throw new IllegalStateException("gate timeout");}catch(InterruptedException e){throw new IllegalStateException(e);}}return value;}
  public int getInt(String k,int d){return inner.getInt(k,d);}public long getLong(String k,long d){return inner.getLong(k,d);}public boolean getBoolean(String k,boolean d){return inner.getBoolean(k,d);}public Set<String>getStringSet(String k,Set<String>d){return inner.getStringSet(k,d);}public Editor edit(){return inner.edit();}
 }
 static void crossScreenRace()throws Exception{
  GatePrefs prefs=new GatePrefs();TextbookCache oldScreen=new TextbookCache(new File(root,"race"),prefs,"same connection"),newScreen=new TextbookCache(new File(root,"race"),prefs,"same connection");oldScreen.record(sha,1,1,0,100);
  java.util.concurrent.CountDownLatch started=new java.util.concurrent.CountDownLatch(1),finished=new java.util.concurrent.CountDownLatch(1);AtomicReference<Throwable>failure=new AtomicReference<>();
  Thread old=new Thread(()->{try{oldScreen.reconcile(sha,1,new JSONObject().put("page",2).put("updated_at_ms",200));}catch(Throwable e){failure.set(e);}},"older-textbook-ack");old.start();
  check(prefs.read.await(2,java.util.concurrent.TimeUnit.SECONDS),"Old screen acknowledgement reached the gated read");
  Thread current=new Thread(()->{started.countDown();try{newScreen.record(sha,1,3,0,300);}catch(Throwable e){failure.set(e);}finally{finished.countDown();}},"new-textbook-page");current.start();started.await();Thread.sleep(50);boolean held=finished.getCount()==1;prefs.release.countDown();old.join(2000);current.join(2000);
  check(held&&!old.isAlive()&&!current.isAlive()&&failure.get()==null,"Cache instances share one lock across the complete progress read-modify-write");
  TextbookCache.Progress finalProgress=newScreen.progress(sha,1);check(finalProgress.page==3&&finalProgress.updatedAtMs==300&&finalProgress.pending,"An old detached screen cannot erase the new screen's later pending page");
 }
 static void wireChecks()throws Exception{
  com.sun.net.httpserver.HttpServer server=com.sun.net.httpserver.HttpServer.create(new java.net.InetSocketAddress("127.0.0.1",0),0);
  List<String>uris=new ArrayList<>(),tokens=new ArrayList<>(),bodies=new ArrayList<>();AtomicBoolean redirect=new AtomicBoolean();AtomicInteger unwanted=new AtomicInteger();AtomicLong serverTime=new AtomicLong(6000);AtomicInteger serverPage=new AtomicInteger(12);
  server.createContext("/",exchange->{
   String path=exchange.getRequestURI().getPath();uris.add(exchange.getRequestURI().toString());tokens.add(exchange.getRequestHeaders().getFirst("X-Device-Token"));
   ByteArrayOutputStream out=new ByteArrayOutputStream();byte[]buffer=new byte[1024];int n;while((n=exchange.getRequestBody().read(buffer))!=-1)out.write(buffer,0,n);String body=new String(out.toByteArray(),StandardCharsets.UTF_8);bodies.add(body);
   if(path.equals("/external")){unwanted.incrementAndGet();exchange.sendResponseHeaders(200,pdf.length);exchange.getResponseBody().write(pdf);exchange.close();return;}
   if(path.endsWith("/pdf")){
    if(redirect.get()){exchange.getResponseHeaders().set("Location","http://127.0.0.1:"+server.getAddress().getPort()+"/external");exchange.sendResponseHeaders(302,-1);}else{exchange.getResponseHeaders().set("Content-Type","application/pdf");exchange.sendResponseHeaders(200,pdf.length);exchange.getResponseBody().write(pdf);}exchange.close();return;
   }
   JSONObject reply=new JSONObject().put("items",new JSONArray());
   if(path.endsWith("/progress")){
    boolean applied=false;if(exchange.getRequestMethod().equals("PUT")){JSONObject incoming=new JSONObject(body);long at=incoming.getLong("updated_at_ms");if(at>serverTime.get()){serverTime.set(at);serverPage.set(incoming.getInt("page"));applied=true;}}
    JSONObject current=new JSONObject().put("textbook_id",1).put("page",serverPage.get()).put("lesson_id",0).put("updated_at_ms",serverTime.get());reply=exchange.getRequestMethod().equals("PUT")?new JSONObject().put("applied",applied).put("progress",current):current;
   }
   byte[]bytes=reply.toString().getBytes(StandardCharsets.UTF_8);exchange.sendResponseHeaders(200,bytes.length);exchange.getResponseBody().write(bytes);exchange.close();
  });server.start();
  try{
   ApiClient live=new ApiClient(context);live.setBaseUrl("http://127.0.0.1:"+server.getAddress().getPort());live.setDeviceToken("captured-token");live.setLearningProfile(1,"first");ApiClient second=live.forLearningProfile(1,"second");live.setDeviceToken("changed-token");
   check(second.getLocalSchoolGrade()==1&&second.getLocalSemester().equals("second")&&second.getLocalGrade().equals("primary_low")&&live.getLocalSemester().equals("first"),"Textbook term override freezes exact profile without changing the global semester");
   second.getChineseDictation(202,"primary_low");check(uris.get(uris.size()-1).contains("semester=second")&&uris.get(uris.size()-1).contains("school_grade=1"),"Lower-volume dictation carries its explicit book semester");
   second.getTextbooks();check(uris.get(uris.size()-1).contains("semester=all"),"Shelf can select upper and lower volumes without changing the learning profile");
   File downloaded=new File(root,"wire/book.pdf");second.downloadTextbookPdf(1,"/api/v1/textbooks/1/pdf",downloaded,sha,pdf.length);
   check(Arrays.equals(Files.readAllBytes(downloaded.toPath()),pdf)&&tokens.get(tokens.size()-1).equals("captured-token"),"PDF uses captured device auth and exact checked bytes");
   check(!uris.get(uris.size()-1).contains("token="),"PDF token is sent in its header, not its URL");
   boolean external=false;try{second.downloadTextbookPdf(1,"https://third-party.invalid/pdf",downloaded,sha,pdf.length);}catch(IllegalArgumentException expected){external=true;}check(external,"Third-party PDF URLs cannot receive device credentials");
   redirect.set(true);boolean redir=false;try{second.downloadTextbookPdf(1,"/api/v1/textbooks/1/pdf",new File(root,"wire/redirect.pdf"),sha,pdf.length);}catch(ApiClient.HttpError expected){redir=expected.status==302;}check(redir&&unwanted.get()==0,"Authenticated PDF request never follows a redirect");
   JSONObject old=second.putTextbookProgress(1,3,0,1000);check(!old.getBoolean("applied")&&old.getJSONObject("progress").getInt("page")==12,"Old offline progress is rejected and receives the newer server position");
   JSONObject sent=new JSONObject(bodies.get(bodies.size()-1));check(sent.getLong("updated_at_ms")==1000,"Retry sends original reading time rather than current wall-clock time");
   check(second.getTextbookProgress(1).getInt("page")==12,"GET progress consumes the flat Progress contract");
   JSONObject latest=second.putTextbookProgress(1,15,0,7000);check(latest.getBoolean("applied")&&latest.getJSONObject("progress").getInt("page")==15,"A genuinely newer reading event syncs successfully");
   for(String token:tokens)check("captured-token".equals(token),"All in-flight textbook requests retain captured account credentials");
  }finally{server.stop(0);}
 }
 public static void main(String[]args)throws Exception{root.mkdirs();cacheChecks();crossScreenRace();wireChecks();System.out.println("PASS "+assertions+" native textbook cache/wire checks");}
}
'''


SCREEN_CHECKS = r'''
package com.lx04.study;
import android.content.Context;
import org.json.*;
import java.io.*;
import java.util.*;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.atomic.AtomicInteger;

public class TextbookScreenChecks {
 static int checks;
 static void check(boolean value,String message){checks++;if(!value)throw new AssertionError(message);}
 static class Host {boolean current=true,connected=true;int notices;boolean active(){return current;}boolean sameConnection(){return connected;}void message(String text){notices++;}}
 static class Queue {ArrayDeque<Runnable>work=new ArrayDeque<>();void execute(Runnable action){work.add(action);}void post(Runnable action){work.add(action);}void drain(){while(!work.isEmpty())work.remove().run();}}
 static class Closer {int closes;void close(){closes++;}}
 static class Pixels {int recycles;boolean isRecycled(){return recycles>0;}void recycle(){recycles++;}}
 static class Picture {int clears;void setImageDrawable(Object value){clears++;}}
 static class Label {String value="";void setText(String text){value=text;}}
 static class Surface {
  final Host host=new Host();final Queue ui=new Queue(),syncWorker=new Queue();final Object rendererLock=new Object();final TextbookCache cache;final ApiClient api;
  boolean disposed;long version=1,renderVersion;JSONObject selectedBook,readerBook;int readerPage=1,shelfCalls;Label syncLabel=new Label();Closer renderer;Pixels bitmap;Picture image;
  Surface(Context context,ApiClient api,String scope){this.api=api;cache=new TextbookCache(new File(System.getProperty("checks.dir"),"screen-cache"),context.getSharedPreferences("screen-cache",0),scope);}
  void showShelf(){shelfCalls++;selectedBook=null;readerBook=null;}
  // SCREEN_METHODS
 }
 static String sha=TextbookCache.digest("%PDF-synthetic".getBytes(java.nio.charset.StandardCharsets.UTF_8));
 static JSONObject book()throws Exception{return new JSONObject().put("id",1).put("confirmed",true).put("school_grade",1).put("subject","chinese").put("semester","first").put("sha256",sha);}
 static void seed(Surface s)throws Exception{JSONObject b=book();s.selectedBook=b;s.readerBook=b;s.cache.books(new JSONArray().put(b));s.cache.details(sha,1,new JSONObject().put("book",b).put("lessons",new JSONArray().put("published lesson")));s.cache.record(sha,1,2,0,System.currentTimeMillis());}
 static void guardsAndResources()throws Exception{
  Context context=new Context();Surface s=new Surface(context,new ApiClient(context),"resource-check");check(s.live(1),"Current textbook page accepts callbacks");s.host.current=false;check(!s.live(1),"Changed Main profile/page rejects late textbook callback");s.host.current=true;s.version=2;check(!s.live(1),"Replacing the textbook subview rejects older responses");s.disposed=true;check(!s.live(2),"Detached textbook surface rejects pending callbacks");
  Closer fd=new Closer();Pixels pixels=new Pixels();Picture picture=new Picture();s.renderer=fd;s.bitmap=pixels;s.image=picture;long before=s.renderVersion;s.closeRenderer();s.closeRenderer();
  check(fd.closes==1&&pixels.recycles==1&&picture.clears==1&&s.renderer==null&&s.bitmap==null&&s.image==null,"Shipping resource cleanup closes renderer and clears/recycles the bitmap exactly once");
  check(s.renderVersion==before+2,"Closing a renderer invalidates queued old-page renders");
 }
 static void invalidationAndFences()throws Exception{
  Context context=new Context();int id=0;
  for(int code:new int[]{401,403,404,410}){
   Surface s=new Surface(context,new ApiClient(context),"invalid-"+(++id));seed(s);long oldShelf=s.cache.metadataVersion(),oldDetail=s.cache.bookMetadataVersion(1);JSONArray previous=s.cache.books();JSONObject detail=s.cache.details(sha,1);
   s.invalidateBook(book(),new ApiClient.HttpError(code,"hidden"));s.ui.drain();
   check(s.cache.books().length()==0&&s.cache.details(sha,1)==null&&s.shelfCalls==1&&s.host.notices==1,"Authoritative book rejection removes offline shelf/details and exits reader: "+code);
   check(!s.cache.acceptBooks(previous,oldShelf)&&!s.cache.acceptDetails(sha,1,detail,oldDetail),"Pre-rejection metadata GET cannot resurrect a hidden textbook: "+code);
   check(s.cache.books().length()==0&&s.cache.details(sha,1)==null,"Rejected late GET leaves the offline book hidden: "+code);
   check(s.cache.acceptBooks(previous,s.cache.metadataVersion())&&s.cache.acceptDetails(sha,1,detail,s.cache.bookMetadataVersion(1)),"A newly started successful lookup can reintroduce a re-confirmed book: "+code);
  }
  for(Exception error:new Exception[]{new IOException("offline"),new ApiClient.HttpError(500,"temporary"),new ApiClient.HttpError(400,"bad page")}){
   Surface s=new Surface(context,new ApiClient(context),"keep-"+(++id));seed(s);s.invalidateBook(book(),error);s.ui.drain();check(s.cache.books().length()==1&&s.cache.details(sha,1)!=null&&s.shelfCalls==0,"Network/temporary/input errors do not discard the cached textbook");
  }
  Surface stale=new Surface(context,new ApiClient(context),"stale-invalidation");seed(stale);stale.host.current=false;stale.invalidateBook(book(),new ApiClient.HttpError(404,"hidden"));stale.ui.drain();check(stale.cache.books().length()==0&&stale.shelfCalls==0&&stale.host.notices==0,"Late rejection updates only its private cache and cannot hijack a changed Main page");
 }
 static void actualSyncRejections()throws Exception{
  Context context=new Context();AtomicInteger status=new AtomicInteger(404);AtomicInteger requests=new AtomicInteger();
  com.sun.net.httpserver.HttpServer server=com.sun.net.httpserver.HttpServer.create(new java.net.InetSocketAddress("127.0.0.1",0),0);
  server.createContext("/",exchange->{requests.incrementAndGet();while(exchange.getRequestBody().read()!=-1){}byte[]reply="{\"error\":\"hidden\"}".getBytes(java.nio.charset.StandardCharsets.UTF_8);exchange.sendResponseHeaders(status.get(),reply.length);exchange.getResponseBody().write(reply);exchange.close();});server.start();
  try{
   ApiClient api=new ApiClient(context);api.setBaseUrl("http://127.0.0.1:"+server.getAddress().getPort());
   Surface hidden=new Surface(context,api.snapshot(),"wire-hidden");seed(hidden);hidden.syncNow(book());hidden.syncWorker.drain();hidden.ui.drain();check(requests.get()==1&&hidden.cache.books().length()==0&&hidden.cache.details(sha,1)==null&&hidden.shelfCalls==1,"Shipping syncNow handles a real 404 response and prevents later offline resurrection");
   status.set(503);Surface offline=new Surface(context,api.snapshot(),"wire-offline");seed(offline);long original=offline.cache.progress(sha,1).updatedAtMs;offline.syncNow(book());offline.syncWorker.drain();offline.ui.drain();check(offline.cache.books().length()==1&&offline.cache.progress(sha,1).pending&&offline.cache.progress(sha,1).updatedAtMs==original,"Real temporary sync failure preserves original timestamp and offline availability");
   int before=requests.get();offline.host.connected=false;offline.syncNow(book());offline.syncWorker.drain();check(requests.get()==before,"Changed connection cannot transmit an old screen's queued reading event");
  }finally{server.stop(0);}
 }
 public static void main(String[]args)throws Exception{guardsAndResources();invalidationAndFences();actualSyncRejections();System.out.println("PASS "+checks+" textbook screen lifecycle/invalidation checks (shipping method bodies)");}
}
'''

def main():
    if not JAR.exists():
        raise RuntimeError('Run verify_learning_flow.py once to provide the fixed JVM JSON test library')
    if BUILD.exists():
        shutil.rmtree(BUILD)
    src = BUILD / 'src'
    sources = {key: FLOW[key] for key in ('android/content/SharedPreferences.java', 'android/content/Context.java')}
    sources['com/lx04/study/TextbookChecks.java'] = CHECKS
    screen = (ROOT / 'android/app/src/main/java/com/lx04/study/TextbookScreens.java').read_text()
    methods = '\n'.join(method(screen, name) for name in ('live', 'validBook', 'syncNow', 'invalidateBook', 'closeRenderer'))
    sources['com/lx04/study/TextbookScreenChecks.java'] = SCREEN_CHECKS.replace('// SCREEN_METHODS', methods)
    for name, text in sources.items():
        target = src / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)
    classes = BUILD / 'classes'
    classes.mkdir()
    real = ROOT / 'android/app/src/main/java/com/lx04/study'
    production = [real / name for name in ('TextbookCache.java', 'GradeProfile.java', 'ApiClient.java', 'StudyProgressStore.java', 'OfflineTodoStore.java', 'MathPractice.java')]
    subprocess.run(['javac', '-encoding', 'UTF-8', '-cp', str(JAR), '-d', str(classes), *map(str, src.rglob('*.java')), *map(str, production)], check=True)
    for name in ('TextbookChecks', 'TextbookScreenChecks'):
        subprocess.run(['java', '-Dchecks.dir=' + str(BUILD / 'fixtures'), '-cp', str(classes) + ':' + str(JAR), 'com.lx04.study.' + name], check=True)

if __name__ == '__main__':
    main()
