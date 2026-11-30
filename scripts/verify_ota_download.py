#!/usr/bin/env python3
"""Exercise production OTA resume/retry/checksum methods against real HTTP responses."""
from pathlib import Path
import shutil
import subprocess
from verify_learning_flow import SOURCES as FLOW, JAR, method

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / 'android/build/ota-download-checks'

CHECKS = r'''
package com.lx04.study;
import android.content.Context;
import com.sun.net.httpserver.*;
import org.json.*;
import java.io.*;
import java.net.*;
import java.nio.file.*;
import java.security.MessageDigest;
import java.util.*;
import java.util.concurrent.atomic.*;

public class OtaChecks {
 static final int MAX_ATTEMPTS=3;
 static int checks;
 static void check(boolean value,String message){checks++;if(!value)throw new AssertionError(message);}
 static class Handler {void post(Runnable r){r.run();}}
 interface Listener {void onProgress(int p,String s);void onError(String m);void onReadyToInstall();}
 static class Progress implements Listener {int max=-1;String last="";public void onProgress(int p,String s){max=Math.max(max,p);last=s;}public void onError(String m){}public void onReadyToInstall(){}}
 static final class HttpStatusException extends Exception {final int status;HttpStatusException(int status){super("下载失败 HTTP "+status);this.status=status;}}
 static final byte[] DATA=new byte[16000];
 static {for(int i=0;i<DATA.length;i++)DATA[i]=(byte)(i*31+7);}
 static String hash(byte[] data)throws Exception{MessageDigest d=MessageDigest.getInstance("SHA-256");byte[] out=d.digest(data);StringBuilder s=new StringBuilder();for(byte b:out)s.append(String.format(Locale.US,"%02x",b&255));return s.toString();}
 static JSONObject meta()throws Exception{return new JSONObject().put("version_code",99).put("download_url","/api/v1/ota/download").put("size_bytes",DATA.length).put("sha256",hash(DATA));}
 static ApiClient client(HttpServer server){ApiClient api=new ApiClient(new Context());api.setBaseUrl("http://127.0.0.1:"+server.getAddress().getPort());api.setDeviceToken("secret");return api;}
 static void json(HttpExchange exchange)throws IOException{byte[] body="{}".getBytes("UTF-8");exchange.sendResponseHeaders(200,body.length);exchange.getResponseBody().write(body);exchange.close();}
 static HttpServer start(HttpHandler downloads)throws IOException{
  HttpServer server=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0);
  server.createContext("/",exchange->{if(exchange.getRequestURI().getPath().equals("/api/v1/ota/status"))json(exchange);else downloads.handle(exchange);});server.start();return server;
 }
 static void respond(HttpExchange exchange,int status,byte[] body,int offset)throws IOException{
  exchange.getResponseHeaders().set("Content-Range","bytes "+offset+"-"+(DATA.length-1)+"/"+DATA.length);
  exchange.sendResponseHeaders(status,body.length);if(body.length>0)exchange.getResponseBody().write(body);exchange.close();
 }
 static File dir(String name)throws IOException{File d=new File(System.getProperty("checks.work"),name);d.mkdirs();return d;}
 static File part(File d)throws IOException{File f=new File(d,"ota_update.apk.part");Files.write(f.toPath(),Arrays.copyOf(DATA,5000));return f;}
 static void resume()throws Exception{
  AtomicInteger calls=new AtomicInteger();AtomicReference<String>range=new AtomicReference<>("");
  HttpServer server=start(exchange->{calls.incrementAndGet();range.set(exchange.getRequestHeaders().getFirst("Range"));respond(exchange,206,Arrays.copyOfRange(DATA,5000,DATA.length),5000);});
  try{File d=dir("resume");File p=part(d),out=new File(d,"ota_update.apk");Progress progress=new Progress();downloadWithResume(client(server),meta(),p,out,DATA.length,hash(DATA),new Handler(),progress);check(Arrays.equals(DATA,Files.readAllBytes(out.toPath())),"Range resume produces exact complete APK");check(calls.get()==1&&range.get().equals("bytes=5000-"),"Existing partial file is resumed at its exact byte offset");check(progress.max==100,"Completed resume reports full progress");}finally{server.stop(0);}
 }
 static void ignoresRange()throws Exception{
  AtomicInteger calls=new AtomicInteger();HttpServer server=start(exchange->{calls.incrementAndGet();respond(exchange,200,DATA,0);});
  try{File d=dir("ignore");File p=part(d),out=new File(d,"ota_update.apk");downloadWithResume(client(server),meta(),p,out,DATA.length,hash(DATA),new Handler(),new Progress());check(Arrays.equals(DATA,Files.readAllBytes(out.toPath())),"HTTP 200 replaces rather than appends to a stale partial file");check(calls.get()==1,"Range fallback needs no extra attempt");}finally{server.stop(0);}
 }
 static void retriesInterrupted()throws Exception{
  AtomicInteger calls=new AtomicInteger();AtomicReference<String>range=new AtomicReference<>("");
  HttpServer server=start(exchange->{
   if(exchange.getRequestURI().getPath().equals("/api/v1/ota/download")&&calls.incrementAndGet()==1){exchange.sendResponseHeaders(200,0);exchange.getResponseBody().write(DATA,0,2048);exchange.getResponseBody().flush();exchange.close();}
   else{String value=exchange.getRequestHeaders().getFirst("Range");range.set(value);int offset=Integer.parseInt(value.substring(6,value.length()-1));respond(exchange,206,Arrays.copyOfRange(DATA,offset,DATA.length),offset);}
  });
  try{File d=dir("retry");File p=new File(d,"ota_update.apk.part"),out=new File(d,"ota_update.apk");Progress progress=new Progress();downloadWithResume(client(server),meta(),p,out,DATA.length,hash(DATA),new Handler(),progress);check(calls.get()==2,"Interrupted download retries exactly once before success");check(range.get().startsWith("bytes=2048-"),"Retry resumes bytes written before the interrupted connection");check(Arrays.equals(DATA,Files.readAllBytes(out.toPath())),"Interrupted then resumed APK is byte-identical");}finally{server.stop(0);}
 }
 static void rejectsWithoutRetry()throws Exception{
  AtomicInteger calls=new AtomicInteger();HttpServer server=start(exchange->{calls.incrementAndGet();respond(exchange,404,new byte[0],0);});
  try{File d=dir("404");boolean rejected=false;try{downloadWithResume(client(server),meta(),new File(d,"ota_update.apk.part"),new File(d,"ota_update.apk"),DATA.length,hash(DATA),new Handler(),new Progress());}catch(HttpStatusException e){rejected=e.status==404;}check(rejected&&calls.get()==1,"Permanent HTTP 404 is not retried");}finally{server.stop(0);}
 }
 static void badChecksum()throws Exception{
  AtomicInteger calls=new AtomicInteger();HttpServer server=start(exchange->{calls.incrementAndGet();respond(exchange,200,DATA,0);});
  try{File d=dir("checksum");File p=new File(d,"ota_update.apk.part");JSONObject bad=meta().put("sha256",new String(new char[64]).replace('\0','0'));boolean rejected=false;try{downloadWithResume(client(server),bad,p,new File(d,"ota_update.apk"),DATA.length,bad.getString("sha256"),new Handler(),new Progress());}catch(Exception e){rejected=e.getMessage().contains("SHA-256");}check(rejected&&!p.exists()&&calls.get()==1,"Checksum mismatch deletes corrupt data without blind retries");}finally{server.stop(0);}
 }
 public static void main(String[]args)throws Exception{
  check(contentRangeMatches("bytes 5000-15999/16000",5000),"Valid Content-Range accepted");check(!contentRangeMatches("bytes 4999-15999/16000",5000)&&!contentRangeMatches(null,5000),"Wrong or missing Content-Range rejected");File d=dir("hash");File f=new File(d,"abc");Files.write(f.toPath(),"abc".getBytes("UTF-8"));check(sha256(f).equals("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"),"Production SHA-256 implementation matches known digest");
  resume();ignoresRange();retriesInterrupted();rejectsWithoutRetry();badChecksum();System.out.println("PASS "+checks+" OTA download checks (production methods, real HTTP Range/interruption/retry/checksum)");
 }
 // PRODUCTION_METHODS
}
'''


def main():
    if not JAR.exists():
        raise RuntimeError('Run verify_learning_flow.py once to provide the fixed JVM JSON test library')
    if BUILD.exists():
        shutil.rmtree(BUILD)
    src = BUILD / 'src'
    sources = {key: FLOW[key] for key in ('android/content/SharedPreferences.java', 'android/content/Context.java')}
    updater = (ROOT / 'android/app/src/main/java/com/lx04/study/OtaUpdater.java').read_text()
    names = ['downloadWithResume', 'contentRangeMatches', 'sha256', 'moveCompleted', 'notifyProgress', 'reportStatus']
    production = '\n'.join(method(updater, name) for name in names)
    sources['com/lx04/study/OtaChecks.java'] = CHECKS.replace('// PRODUCTION_METHODS', production)
    for name, text in sources.items():
        target = src / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text.strip() + '\n')
    classes = BUILD / 'classes'
    classes.mkdir(parents=True)
    (BUILD / 'work').mkdir()
    real = ROOT / 'android/app/src/main/java/com/lx04/study'
    production_files = [real / name for name in ('ApiClient.java', 'GradeProfile.java', 'OfflineTodoStore.java', 'MathPractice.java', 'TextbookCache.java')]
    subprocess.run(['javac', '-encoding', 'UTF-8', '-cp', str(JAR), '-d', str(classes), *map(str, src.rglob('*.java')), *map(str, production_files)], check=True)
    subprocess.run(['java', '-Dchecks.work=' + str(BUILD / 'work'), '-cp', str(classes) + ':' + str(JAR), 'com.lx04.study.OtaChecks'], check=True)


if __name__ == '__main__':
    main()
