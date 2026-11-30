#!/usr/bin/env python3
"""Exercise shipping Chinese cards, offline assets, ruby and exact profile requests.

Uses real ChineseLearning/GradeProfile/ApiClient/StudyProgressStore classes with
host memory preferences and an AssetManager that reads the canonical JSON copy.
No device access, production backend writes, speech requests or microphone use.
"""
from pathlib import Path
import json
import shutil
import subprocess
from verify_learning_flow import SOURCES as FLOW, JAR

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / 'android/build/chinese-learning-checks'

CHECKS = r'''
package com.lx04.study;
import android.content.Context;
import org.json.*;
import java.nio.charset.StandardCharsets;
import java.util.*;

public class ChineseChecks {
 static int checks;
 static void check(boolean value,String message){checks++;if(!value)throw new AssertionError(message);}
 static String scope(int grade,String semester){return StudyProgressStore.profileKey("host",GradeProfile.legacyLevel(grade)+":"+GradeProfile.key(grade,semester),"device");}
 static void profiles(){
  check(GradeProfile.fromLegacy("primary_low","一年级")==1&&GradeProfile.fromLegacy("primary_low","二年级")==2,"Legacy labels retain adjacent exact school years");
  check(GradeProfile.fromLegacy("junior","初三")==9&&GradeProfile.fromLegacy("primary_high","六年级")==6,"Legacy upper school labels migrate exactly");
  check(GradeProfile.label(1,"first").contains("一年级")&&GradeProfile.label(1,"first").contains("上学期"),"Year and semester visible in profile label");
  check(!scope(1,"first").equals(scope(2,"first"))&&!scope(1,"first").equals(scope(1,"second")),"Exact school years and semesters use different checkpoint scopes");
  Context context=new Context();StudyProgressStore first=new StudyProgressStore(context,scope(1,"first"));
  for(String module:new String[]{"pinyin","characters","words","reading"}){
   String kind=ChineseLearning.kind(module);long source=ChineseLearning.sourceId(module);
   first.save(kind,source,-1,"基础",1,2,"[]",0);
   check(new StudyProgressStore(context,scope(1,"first")).load(kind,source,-1).index==1,"Chinese checkpoint survives store recreation: "+module);
   check(new StudyProgressStore(context,scope(2,"first")).load(kind,source,-1)==null,"Adjacent year cannot resume Chinese checkpoint: "+module);
   check(new StudyProgressStore(context,scope(1,"second")).load(kind,source,-1)==null,"Other semester cannot resume Chinese checkpoint: "+module);
  }
  check(!ChineseLearning.validModule("unknown"),"Unknown module is rejected");
  boolean invalid=false;try{ChineseLearning.sourceId("unknown");}catch(IllegalArgumentException expected){invalid=true;}check(invalid,"Unknown module cannot collide with a known checkpoint source");
 }
 static void offline(JSONObject bank)throws Exception{
  Context context=new Context();Set<String>ids=new HashSet<>();
  for(int grade=0;grade<=9;grade++)for(String semester:new String[]{"first","second","all"}){
   int total=0;
   for(String module:new String[]{"pinyin","characters","words","reading"}){
    JSONArray selected=ChineseLearning.select(bank,grade,semester,module);
    JSONArray local=ChineseLearning.local(context,grade,semester,module);
    check(local.toString().equals(selected.toString()),"Offline canonical content matches profile selection: "+grade+"/"+semester+"/"+module);
    total+=selected.length();
    for(int i=0;i<selected.length();i++){
     JSONObject item=selected.getJSONObject(i);String term=item.getString("semester");
     check(item.getInt("school_grade")==grade,"No cross-year fallback: "+item.getString("id"));
     check(semester.equals("all")||term.equals("all")||semester.equals(term),"No cross-semester fallback: "+item.getString("id"));
    }
   }
   check(total>0,"Every advertised year/semester has some actual foundation content: "+grade+"/"+semester);
  }
  JSONArray all=bank.getJSONArray("items");
  for(int i=0;i<all.length();i++)check(ids.add(all.getJSONObject(i).getString("id")),"Stable content IDs are unique");
  Map<String,Integer>types=new HashMap<>();JSONArray pinyin=ChineseLearning.select(bank,1,"first","pinyin");
  for(int i=0;i<pinyin.length();i++){String type=pinyin.getJSONObject(i).getString("type");types.put(type,types.getOrDefault(type,0)+1);}
  check(types.getOrDefault("initial",0)==23&&types.getOrDefault("final",0)==24&&types.getOrDefault("whole",0)==16&&types.getOrDefault("tone",0)==4,"Complete beginner pinyin tables remain available offline");
  check(ChineseLearning.select(bank,1,"all","characters").length()>=30&&ChineseLearning.select(bank,1,"all","words").length()>=20,"First-grade assets contain actual characters and life words");
  check(ChineseLearning.select(bank,1,"second","pinyin").length()==0,"First-semester pinyin is not relabelled as second-semester default content");
  for(int grade=2;grade<=9;grade++)check(ChineseLearning.select(bank,grade,"all","pinyin").length()==0,"Higher grades do not borrow first-grade pinyin: "+grade);
  check(ChineseLearning.select(bank,10,"all","words").length()==0&&ChineseLearning.select(bank,1,"first","unknown").length()==0,"Missing year/module remains honestly empty");
  check(ChineseLearning.select(null,1,"first","words").length()==0,"Missing JSON has no invented content");
  String previous=System.getProperty("checks.assets");System.setProperty("checks.assets",previous+"-missing");
  check(ChineseLearning.local(context,1,"first","words").length()==0,"Missing offline asset is reported as empty without borrowing another year");
  System.setProperty("checks.assets",previous);
 }
 static void ruby(JSONObject bank)throws Exception{
  JSONArray basic=ChineseLearning.ruby("春风","chūn fēng");
  check(basic!=null&&basic.getJSONObject(0).getString("p").equals("chūn")&&basic.getJSONObject(1).getString("p").equals("fēng"),"Ruby aligns each syllable with its own character");
  check(ChineseLearning.ruby("春风","chūn")==null,"Missing pinyin never shifts onto another character");
  JSONArray punctuation=ChineseLearning.ruby("红花开了。","hóng huā kāi le。");
  check(punctuation!=null&&punctuation.getJSONObject(3).getString("p").equals("le")&&punctuation.getJSONObject(4).getString("p").isEmpty(),"Sentence punctuation stays below the baseline and is absent from ruby syllables");
  JSONArray twoSentences=ChineseLearning.ruby("小鱼游。小鸟飞。","xiǎo yú yóu。xiǎo niǎo fēi。");
  check(twoSentences!=null&&twoSentences.getJSONObject(4).getString("p").equals("xiǎo"),"Adjacent punctuated sentences keep their syllables separate");
  JSONArray all=bank.getJSONArray("items");
  for(int i=0;i<all.length();i++){
   JSONObject item=all.getJSONObject(i);String module=item.getString("module"),py=item.optString("pinyin","");
   if(module.equals("pinyin")||py.isEmpty())continue;
   JSONArray tokens=ChineseLearning.ruby(item.getString("display"),py);
   check(tokens!=null,"Every annotated content card can render ruby: "+item.getString("id"));
   for(int j=0;j<tokens.length();j++){
    JSONObject token=tokens.getJSONObject(j);String character=token.getString("c"),annotation=token.getString("p");
    if(character.matches("[\\u4e00-\\u9fff]"))check(annotation.matches("[a-zāáǎàēéěèīíǐìōóǒòūúǔùǖǘǚǜüêńňǹḿ]+"),"Han character has a clean toned/neutral syllable: "+item.getString("id")+" / "+annotation);
    else check(annotation.isEmpty(),"Punctuation is never assigned a syllable: "+item.getString("id"));
   }
  }
 }
 static void speech(JSONObject bank)throws Exception{
  JSONArray all=bank.getJSONArray("items");int initialCount=0;
  for(int i=0;i<all.length();i++){
   JSONObject item=all.getJSONObject(i);String spoken=ChineseLearning.speech(item);
   check(!spoken.isEmpty()&&spoken.equals(item.getString("tts_text").trim()),"Speech uses the explicit authored text: "+item.getString("id"));
   if(item.getString("module").equals("pinyin"))check(spoken.equals(item.getString("example"))&&spoken.matches(".*[\\u4e00-\\u9fff].*"),"Pinyin example speech keeps its authored Chinese character: "+item.getString("id"));
   String asset=ChineseLearning.initialAudio(item);
   if(item.optString("type").equals("initial")){
    initialCount++;check(asset.equals("pinyin/initials/"+item.getString("display")+".mp3"),"Each initial has its own call-reading asset: "+item.getString("id"));
    java.io.File audio=new java.io.File(System.getProperty("checks.assets"),asset);check(audio.isFile()&&audio.length()>1000,"Bundled initial recording exists and is nonempty: "+asset);
   }else check(asset.isEmpty(),"Non-initial cards never borrow initial call-reading audio: "+item.getString("id"));
  }
  check(initialCount==23,"All 23 initial cards have separate recorded call-reading playback");
  check(ChineseLearning.speech(null).isEmpty()&&ChineseLearning.speech(new JSONObject().put("display","b")).isEmpty(),"Missing TTS text cannot fall back to a bare Latin initial");
 }
 static void wireProfile()throws Exception{
  com.sun.net.httpserver.HttpServer server=com.sun.net.httpserver.HttpServer.create(new java.net.InetSocketAddress("127.0.0.1",0),0);
  List<String>uris=new ArrayList<>(),bodies=new ArrayList<>(),tokens=new ArrayList<>();
  server.createContext("/",exchange->{
   uris.add(exchange.getRequestURI().toString());tokens.add(exchange.getRequestHeaders().getFirst("X-Device-Token"));
   java.io.ByteArrayOutputStream out=new java.io.ByteArrayOutputStream();byte[] buffer=new byte[1024];int n;while((n=exchange.getRequestBody().read(buffer))!=-1)out.write(buffer,0,n);
   bodies.add(new String(out.toByteArray(),StandardCharsets.UTF_8));byte[] reply="{\"items\":[]}".getBytes(StandardCharsets.UTF_8);exchange.sendResponseHeaders(200,reply.length);exchange.getResponseBody().write(reply);exchange.close();
  });server.start();
  try{
   ApiClient live=new ApiClient(new Context());live.setBaseUrl("http://127.0.0.1:"+server.getAddress().getPort());live.setDeviceToken("original");live.setLearningProfile(1,"first");ApiClient frozen=live.snapshot();live.setLearningProfile(2,"second");live.setDeviceToken("new");
   frozen.getChineseCurriculum("pinyin");frozen.getEnglishWords(0,"primary_low");frozen.getChineseDictation(0,"primary_low");frozen.getMathQuiz("primary_low",10);frozen.getPoems("primary_low");frozen.getUnreviewedMistakes();frozen.getStories("");frozen.getStories("science");
   for(int i=0;i<uris.size();i++)check(uris.get(i).contains("school_grade=1")&&uris.get(i).contains("semester=first")&&tokens.get(i).equals("original"),"In-flight content request retains exact captured profile and account: "+uris.get(i));
   check(uris.get(0).startsWith("/api/v1/curriculum/chinese?module=pinyin"),"Chinese profile endpoint and module are sent explicitly");
   frozen.generateMathQuiz("primary_low",10,"standard");frozen.chatAsk("原创测试问题","chinese","primary_low");frozen.generateStoryText("雨后的花园","nature");
   for(int i=bodies.size()-3;i<bodies.size();i++){JSONObject sent=new JSONObject(bodies.get(i));check(sent.getInt("school_grade")==1&&sent.getString("semester").equals("first"),"Generated content body retains exact frozen year and semester");}
   live.getChineseCurriculum("words");String newest=uris.get(uris.size()-1);check(newest.contains("school_grade=2")&&newest.contains("semester=second")&&tokens.get(tokens.size()-1).equals("new"),"New content request follows the changed learning profile");
  }finally{server.stop(0);}
 }
 public static void main(String[]args)throws Exception{
  JSONObject bank=ChineseLearning.readAsset(new Context());profiles();offline(bank);speech(bank);wireProfile();ruby(bank);
  System.out.println("PASS "+checks+" Chinese learning checks (real profile/offline/ruby/TTS/client/checkpoint classes)");
 }
}
'''


def main():
    if not JAR.exists():
        raise RuntimeError('Run verify_learning_flow.py once to provide the fixed JVM JSON test library')
    if BUILD.exists():
        shutil.rmtree(BUILD)
    src = BUILD / 'src'
    assets = BUILD / 'assets/curriculum'
    assets.mkdir(parents=True)
    canonical = ROOT / 'server/internal/curriculum/data/chinese.json'
    data = json.loads(canonical.read_text())
    assert data['version'] == 1 and data['not_textbook_aligned'] is True
    assert '非全册教材' in data['notice']
    shutil.copy2(canonical, assets / 'chinese.json')
    initial_audio = ROOT / 'android/app/src/main/assets/pinyin/initials'
    recordings = list(initial_audio.glob('*.mp3'))
    assert len(recordings) == 23, f'expected 23 initial recordings, got {len(recordings)}'
    target_audio = BUILD / 'assets/pinyin/initials'
    target_audio.mkdir(parents=True)
    for recording in recordings:
        assert recording.stat().st_size > 1000
        shutil.copy2(recording, target_audio / recording.name)
    sources = {key: FLOW[key] for key in ('android/content/SharedPreferences.java', 'android/content/Context.java')}
    sources['android/content/Context.java'] = sources['android/content/Context.java'].replace(' public static final int MODE_PRIVATE=0;', ' public static final int MODE_PRIVATE=0; public android.content.res.AssetManager getAssets(){return new android.content.res.AssetManager();}')
    sources['android/content/res/AssetManager.java'] = r'''
package android.content.res;
public class AssetManager {public java.io.InputStream open(String name)throws java.io.IOException{return new java.io.FileInputStream(new java.io.File(System.getProperty("checks.assets"),name));}}
'''
    sources['com/lx04/study/ChineseChecks.java'] = CHECKS
    for name, text in sources.items():
        target = src / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)
    classes = BUILD / 'classes'
    classes.mkdir()
    real = ROOT / 'android/app/src/main/java/com/lx04/study'
    production = [real / name for name in ('ChineseLearning.java', 'GradeProfile.java', 'ApiClient.java', 'StudyProgressStore.java', 'OfflineTodoStore.java', 'MathPractice.java', 'TextbookCache.java')]
    subprocess.run(['javac', '-encoding', 'UTF-8', '-cp', str(JAR), '-d', str(classes), *map(str, src.rglob('*.java')), *map(str, production)], check=True)
    subprocess.run(['java', '-Dchecks.assets=' + str(BUILD / 'assets'), '-cp', str(classes) + ':' + str(JAR), 'com.lx04.study.ChineseChecks'], check=True)


if __name__ == '__main__':
    main()
