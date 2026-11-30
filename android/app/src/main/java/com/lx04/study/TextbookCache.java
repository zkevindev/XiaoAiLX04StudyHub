package com.lx04.study;

import android.content.SharedPreferences;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.security.MessageDigest;
import java.util.Locale;

/** Private connection+PDF-content scoped cache; retries retain the reading time. */
public final class TextbookCache {
    public static final long MAX_BYTES = 50L << 20;
    private static final Object LOCK = new Object();
    private final File root;
    private final SharedPreferences prefs;
    private final String scope;
    public TextbookCache(File root, SharedPreferences prefs, String connectionScope) {
        this.root = new File(root, digest(connectionScope.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
        this.prefs = prefs; this.scope = "textbooks:" + this.root.getName() + ":";
    }
    public static String digest(byte[] bytes) {
        try { return hex(MessageDigest.getInstance("SHA-256").digest(bytes)); } catch (Exception e) { throw new IllegalStateException(e); }
    }
    private static String hex(byte[] bytes) { StringBuilder b=new StringBuilder(); for(byte x:bytes)b.append(String.format(Locale.US,"%02x",x&255)); return b.toString(); }
    public static String checkedSha(String sha) {
        if (sha==null || !sha.matches("[a-fA-F0-9]{64}")) throw new IllegalArgumentException("教材文件校验信息不完整");
        return sha.toLowerCase(Locale.US);
    }
    public File pdf(String sha) { return new File(root, checkedSha(sha)+".pdf"); }
    public JSONArray books() { synchronized (LOCK) { try { return new JSONArray(prefs.getString(scope+"books","[]")); } catch(Exception e){return new JSONArray();} } }
    public void books(JSONArray books) { synchronized (LOCK) { prefs.edit().putString(scope+"books",books.toString()).commit(); } }
    public void details(String sha, long id, JSONObject details) { synchronized (LOCK) { prefs.edit().putString(scope+checkedSha(sha)+":book:"+id+":detail",details.toString()).commit(); } }
    public JSONObject details(String sha, long id) { synchronized (LOCK) { try{return new JSONObject(prefs.getString(scope+checkedSha(sha)+":book:"+id+":detail",""));}catch(Exception e){return null;} } }
    public void removeBook(long id,String sha) { synchronized (LOCK) {
        JSONArray next=new JSONArray(), old=books();
        for(int i=0;i<old.length();i++){JSONObject b=old.optJSONObject(i);if(b!=null&&b.optLong("id")!=id)next.put(b);}
        SharedPreferences.Editor edit=prefs.edit().putString(scope+"books",next.toString()).putLong(scope+"metadata_version",metadataVersion()+1).putLong(scope+"book:"+id+":metadata_version",bookMetadataVersion(id)+1);
        if(sha!=null&&sha.matches("[a-fA-F0-9]{64}"))edit.remove(scope+checkedSha(sha)+":book:"+id+":detail");edit.commit();
    } }
    public long metadataVersion(){synchronized(LOCK){return prefs.getLong(scope+"metadata_version",0);}}
    public long bookMetadataVersion(long id){synchronized(LOCK){return prefs.getLong(scope+"book:"+id+":metadata_version",0);}}
    public boolean acceptBooks(JSONArray books,long expectedVersion){synchronized(LOCK){if(metadataVersion()!=expectedVersion)return false;books(books);return true;}}
    public boolean acceptDetails(String sha,long id,JSONObject details,long expectedVersion){synchronized(LOCK){if(bookMetadataVersion(id)!=expectedVersion)return false;details(sha,id,details);return true;}}
    public static final class Progress {
        public final long textbookId, lessonId, updatedAtMs;
        public final int page;
        public final boolean pending;
        public Progress(long book,int page,long lesson,long time,boolean pending){this.textbookId=book;this.page=Math.max(1,page);this.lessonId=Math.max(0,lesson);this.updatedAtMs=Math.max(0,time);this.pending=pending;}
        public JSONObject json(){JSONObject j=new JSONObject();try{j.put("textbook_id",textbookId).put("page",page).put("lesson_id",lessonId).put("updated_at_ms",updatedAtMs).put("pending",pending);}catch(Exception ignored){}return j;}
        public static Progress from(JSONObject j,long id){return j==null?new Progress(id,1,0,0,false):new Progress(id,j.optInt("page",1),j.optLong("lesson_id",0),j.optLong("updated_at_ms",0),j.optBoolean("pending",false));}
    }
    private String progressKey(String sha,long id){return scope+checkedSha(sha)+":book:"+id+":progress";}
    public Progress progress(String sha,long id){ synchronized (LOCK) {try{return Progress.from(new JSONObject(prefs.getString(progressKey(sha,id),"")),id);}catch(Exception ignored){return new Progress(id,1,0,0,false);}} }
    private Progress putProgress(String sha,Progress progress){if(!prefs.edit().putString(progressKey(sha,progress.textbookId),progress.json().toString()).commit())throw new IllegalStateException("阅读位置暂未保存，请重试");return progress;}
    public Progress record(String sha,long id,int page,long lessonId,long actualReadingTime){ synchronized (LOCK) {Progress current=progress(sha,id);if(actualReadingTime<=current.updatedAtMs)return current;return putProgress(sha,new Progress(id,page,lessonId,actualReadingTime,true));} }
    /** Server timestamps are authoritative. A late acknowledgement cannot erase a newer local turn. */
    public Progress reconcile(String sha,long id,JSONObject server){ synchronized (LOCK) {
        Progress local=progress(sha,id), remote=Progress.from(server,id);
        if(remote.updatedAtMs>=local.updatedAtMs)return putProgress(sha,new Progress(id,remote.page,remote.lessonId,remote.updatedAtMs,false));
        return local;
    } }
    public int characterIndex(String sha,long lesson,int revision){ synchronized (LOCK) {return Math.max(0,prefs.getInt(scope+checkedSha(sha)+":lesson:"+lesson+":"+revision,0));} }
    public void characterIndex(String sha,long lesson,int revision,int index){ synchronized (LOCK) {prefs.edit().putInt(scope+checkedSha(sha)+":lesson:"+lesson+":"+revision,Math.max(0,index)).commit();} }
    public boolean validPdf(File file,String sha) {
        if(!file.isFile()||file.length()<5||file.length()>MAX_BYTES)return false;
        try(InputStream in=new FileInputStream(file)){MessageDigest hash=MessageDigest.getInstance("SHA-256");byte[] bytes=new byte[8192];int n;boolean first=true;while((n=in.read(bytes))!=-1){if(first){if(n<5||bytes[0]!='%'||bytes[1]!='P'||bytes[2]!='D'||bytes[3]!='F'||bytes[4]!='-')return false;first=false;}hash.update(bytes,0,n);}return checkedSha(sha).equals(hex(hash.digest()));}catch(Exception e){return false;}
    }
    /** Called only on a worker; destination becomes visible only after full validation. */
    public static File copyPdf(InputStream input,File destination,String sha,long expectedBytes) throws Exception {
        checkedSha(sha);if(expectedBytes<5||expectedBytes>MAX_BYTES)throw new IOException("教材大小超出50MB限制");
        File parent=destination.getParentFile();if(!parent.isDirectory()&&!parent.mkdirs())throw new IOException("无法创建教材缓存");
        File part=File.createTempFile("download-",".part",parent);boolean success=false;
        try {
            MessageDigest hash=MessageDigest.getInstance("SHA-256");long total=0;byte[] buffer=new byte[8192],header=new byte[5];int head=0,n;
            try(OutputStream out=new FileOutputStream(part)){
                while((n=input.read(buffer))!=-1){if(Thread.currentThread().isInterrupted())throw new InterruptedIOException("已离开教材阅读");total+=n;if(total>MAX_BYTES||total>expectedBytes)throw new IOException("教材大小与记录不一致");for(int i=0;i<n&&head<5;i++)header[head++]=buffer[i];hash.update(buffer,0,n);out.write(buffer,0,n);}
            }
            if(total!=expectedBytes||head!=5||header[0]!='%'||header[1]!='P'||header[2]!='D'||header[3]!='F'||header[4]!='-')throw new IOException("教材PDF不完整");
            if(!checkedSha(sha).equals(hex(hash.digest())))throw new IOException("教材文件校验失败，请重新下载");
            if(destination.exists()&&!destination.delete())throw new IOException("无法更新教材缓存");
            if(!part.renameTo(destination))throw new IOException("无法保存教材缓存");success=true;return destination;
        } finally {if(!success)part.delete();}
    }
}
