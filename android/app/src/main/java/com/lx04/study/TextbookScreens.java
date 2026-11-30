package com.lx04.study;

import android.app.AlertDialog;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.pdf.PdfRenderer;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelFileDescriptor;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.EditText;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import com.lx04.study.views.EnglishLineView;
import com.lx04.study.views.PageTileView;
import com.lx04.study.views.TianzigeView;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.File;
import java.io.IOException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;

/** One small native textbook surface. PDFs stay private and only one page is held. */
public final class TextbookScreens extends LinearLayout {
    public interface Host {
        boolean active();
        boolean sameConnection();
        void stopSpeech();
        void speak(String text, String lang);
        void dictation(long listId, int schoolGrade, String semester);
        void englishPractice(long listId, int schoolGrade, String semester);
        void message(String message);
    }
    private final Host host;
    private final ApiClient api;
    private final TextbookCache cache;
    private final int schoolGrade;
    private final Handler ui = new Handler(Looper.getMainLooper());
    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private final ExecutorService syncWorker = Executors.newSingleThreadExecutor();
    private volatile boolean disposed;
    private volatile long version;
    private final Object rendererLock = new Object();
    private PdfRenderer renderer;
    private Bitmap bitmap;
    private ImageView image;
    private JSONObject selectedBook, selectedLesson, readerBook;
    private Runnable readerExit;
    private int readerPage = 1;
    private String shelfTerm;
    private String shelfSubject = "chinese";
    private TextView syncLabel;
    private AlertDialog jumpDialog;
    private boolean suspended;
    private Runnable pendingSync;

    public TextbookScreens(Context context, ApiClient api, String connectionScope, int schoolGrade, String initialTerm, Host host) {
        super(context); this.api=api; this.host=host;
        this.schoolGrade = Math.max(1, Math.min(9, GradeProfile.normalizeGrade(schoolGrade)));
        cache=new TextbookCache(new File(context.getCacheDir(),"textbooks"),context.getSharedPreferences("lx04_textbooks_v1",Context.MODE_PRIVATE),connectionScope);
        shelfTerm="second".equals(initialTerm)?"second":"first";
        setOrientation(VERTICAL); showShelf();
    }
    private int dp(float value){return Theme.dp(getContext(),value);}
    private boolean live(long token){return !disposed&&token==version&&host.active();}
    private TextView text(String value,float size,boolean bold){TextView v=new TextView(getContext());v.setText(value);v.setTextSize(size);v.setTextColor(Theme.ink());if(bold)v.setTypeface(Typeface.DEFAULT,Typeface.BOLD);return v;}
    private TextView button(String label,boolean primary,final Runnable action){TextView v=text(label,14,true);v.setGravity(Gravity.CENTER);v.setMinHeight(dp(44));v.setPadding(dp(7),dp(4),dp(7),dp(4));v.setTextColor(primary?Color.WHITE:Theme.ink());v.setBackground(Theme.box(getContext(),primary?Theme.accent():Theme.paperCard(),Theme.rule(),1,8));v.setOnClickListener(w->{if(!disposed&&host.active())action.run();});return v;}
    private void addButton(LinearLayout row,TextView button){LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(0,dp(44),1);if(row.getChildCount()>0)lp.leftMargin=dp(6);row.addView(button,lp);}
    private LinearLayout row(){LinearLayout row=new LinearLayout(getContext());row.setGravity(Gravity.CENTER_VERTICAL);return row;}
    private LinearLayout scrolling(){ScrollView scroll=new ScrollView(getContext());LinearLayout content=new LinearLayout(getContext());content.setOrientation(VERTICAL);scroll.setFillViewport(false);scroll.addView(content,new ScrollView.LayoutParams(-1,-2));addView(scroll,new LayoutParams(-1,0,1));return content;}
    private TextView note(String value){TextView v=text(value,12,false);v.setTextColor(Theme.ink2());v.setPadding(0,dp(5),0,dp(5));return v;}
    private long prepare(){
        if(readerBook!=null)syncNow(readerBook);
        selectedLesson = null;
        readerExit = null;
        host.stopSpeech();if(pendingSync!=null){ui.removeCallbacks(pendingSync);pendingSync=null;}suspended=false;if(jumpDialog!=null){jumpDialog.dismiss();jumpDialog=null;}version++;closeRenderer();readerBook=null;syncLabel=null;removeAllViews();return version;
    }
    private boolean offlineAllowed(Exception error){return !(error instanceof ApiClient.HttpError)||((ApiClient.HttpError)error).status>=500;}
    private String errorText(Exception error){return error.getMessage()==null?"暂时无法加载，请稍后重试":error.getMessage();}
    private boolean validBook(JSONObject b){return b!=null&&b.optLong("id")>0&&b.optBoolean("confirmed",false)&&b.optInt("school_grade")>=1&&b.optInt("school_grade")<=9&&("chinese".equals(b.optString("subject"))||"english".equals(b.optString("subject")))&&("first".equals(b.optString("semester"))||"second".equals(b.optString("semester")))&&b.optString("sha256").matches("[a-fA-F0-9]{64}");}

    public void showShelf(){
        final long token=prepare();selectedBook=null;
        String gradeTag = GradeProfile.shortLabel(schoolGrade);
        LinearLayout tiles = row();
        PageTileView first = new PageTileView(getContext(), gradeTag + "语文上册", "正在同步",
                () -> openShelfGroup("chinese", "first"));
        PageTileView second = new PageTileView(getContext(), gradeTag + "语文下册", "正在同步",
                () -> openShelfGroup("chinese", "second"));
        PageTileView english = new PageTileView(getContext(), "英语教材", "正在同步",
                () -> openShelfGroup("english", ""));
        tiles.addView(first, PageTileView.slot(getContext(), true));
        tiles.addView(second, PageTileView.slot(getContext(), false));
        tiles.addView(english, PageTileView.slot(getContext(), false));
        addView(tiles);

        final LinearLayout books = scrolling();
        books.setPadding(dp(14), dp(12), dp(14), dp(10));
        books.setBackground(Theme.box(getContext(), Theme.paperCard(), Theme.rule(), .75f, 12));
        ViewGroup scroll = (ViewGroup) books.getParent();
        LayoutParams scrollLp = (LayoutParams) scroll.getLayoutParams();
        scrollLp.topMargin = dp(24);
        Runnable describe = () -> {
            JSONArray data = cache.books();
            first.setDetail(groupDetail(data, "chinese", "first"));
            second.setDetail(groupDetail(data, "chinese", "second"));
            english.setDetail(groupDetail(data, "english", ""));
        };
        describe.run();
        renderBooks(books,cache.books(),token);
        worker.execute(()->{
            try{
                long fence=cache.metadataVersion();JSONObject result=api.getTextbooks();JSONArray fresh=result.optJSONArray("items");if(fresh==null)fresh=new JSONArray();
                if(!live(token))return;final JSONArray ready=cache.acceptBooks(fresh,fence)?fresh:cache.books();
                ui.post(()->{if(live(token)){describe.run();renderBooks(books,ready,token);}});
                syncShelf(ready);
            }catch(final Exception error){
                final boolean offline=offlineAllowed(error);
                if(!offline)cache.books(new JSONArray());
                ui.post(()->{if(live(token)){if(!offline){describe.run();renderBooks(books,new JSONArray(),token);}books.addView(note(offline?"离线书架 · 已缓存教材仍可阅读":"教材暂不可用："+errorText(error)));}});
            }
        });
        syncShelf(cache.books());
    }

    private JSONArray matchingBooks(JSONArray books, String subject, String term) {
        JSONArray matching = new JSONArray();
        for (int i = 0; i < books.length(); i++) {
            JSONObject book = books.optJSONObject(i);
            if (validBook(book) && book.optInt("school_grade") == schoolGrade
                    && subject.equals(book.optString("subject"))
                    && (term.isEmpty() || term.equals(book.optString("semester")))) matching.put(book);
        }
        return matching;
    }

    private String groupDetail(JSONArray books, String subject, String term) {
        JSONArray matching = matchingBooks(books, subject, term);
        if (matching.length() == 0) return "等待家长确认教材";
        if (matching.length() > 1) return matching.length() + " 本可读教材";
        JSONObject book = matching.optJSONObject(0);
        TextbookCache.Progress progress = cache.progress(book.optString("sha256"), book.optLong("id"));
        return progress.updatedAtMs > 0 ? "读到第 " + progress.page + " 页" : "从第 1 页开始";
    }

    private void openShelfGroup(String subject, String term) {
        if (disposed || !host.active()) return;
        shelfSubject = subject;
        shelfTerm = term;
        JSONArray books = matchingBooks(cache.books(), subject, term);
        if (books.length() == 1) openBook(books.optJSONObject(0));
        else showShelf();
    }

    private void renderBooks(LinearLayout target,JSONArray books,long token){
        target.removeAllViews();
        target.addView(text("阅读位置自动保存", 17, true));
        target.addView(note("可以阅读家长发布的教材，也能接着上次的位置读。"));
        books = matchingBooks(books, shelfSubject, shelfTerm);
        for(int i=0;i<books.length();i++){
            final JSONObject book=books.optJSONObject(i);
            TextbookCache.Progress p=cache.progress(book.optString("sha256"),book.optLong("id"));
            boolean isEn="english".equals(book.optString("subject"));
            String tag=isEn?"[英语] ":"[语文] ";
            String subtitle=book.optString("publisher")+" "+book.optString("edition")+" · "+book.optInt("page_count")+"页 · "+book.optInt("lesson_count")+"课已发布";
            if(p.updatedAtMs>0)subtitle+="\n上次读到 PDF 第"+p.page+"页"+(p.pending?" · 待同步":"");
            TextView card=button(tag+book.optString("title",isEn?"英语教材":"语文教材")+"\n"+subtitle,false,()->{if(live(token))openBook(book);});card.setGravity(Gravity.LEFT|Gravity.CENTER_VERTICAL);card.setTextSize(15);card.setPadding(dp(12),dp(8),dp(12),dp(8));
            LayoutParams lp=new LayoutParams(-1,dp(92));lp.topMargin=dp(8);target.addView(card,lp);
        }
        if(books.length()==0)target.addView(note("这个分类还没有已确认教材。家长可在后台上传 PDF 并确认教材版本。"));
    }
    public boolean back() {
        if (readerBook != null && readerExit != null) readerExit.run();
        else if (selectedLesson != null) openBook(selectedBook);
        else if (selectedBook != null) showShelf();
        else return false;
        return true;
    }
    private void openBook(final JSONObject expected){
        final long token=prepare();selectedBook=expected;
        addView(note(expected.optString("title")+" · 正在读取已发布课文"));final LinearLayout content=scrolling();
        worker.execute(()->{
            try{
                long fence=cache.bookMetadataVersion(expected.optLong("id"));JSONObject detail=api.getTextbook(expected.optLong("id"));JSONObject book=detail.optJSONObject("book");
                if(!validBook(book)||!expected.optString("sha256").equalsIgnoreCase(book.optString("sha256")))throw new IOException("教材版本已变化，请返回刷新书架");
                if(!live(token))return;if(!cache.acceptDetails(book.optString("sha256"),book.optLong("id"),detail,fence))throw new IOException("教材状态已更新，请返回刷新书架");cache.reconcile(book.optString("sha256"),book.optLong("id"),detail.optJSONObject("progress"));
                ui.post(()->{if(live(token))renderBook(book,detail,content,false,token);});syncNow(book);
            }catch(final Exception error){
                JSONObject cached=offlineAllowed(error)?cache.details(expected.optString("sha256"),expected.optLong("id")):null;
                if(!offlineAllowed(error))cache.removeBook(expected.optLong("id"),expected.optString("sha256"));
                final JSONObject saved=cached;
                ui.post(()->{if(!live(token))return;if(saved!=null)renderBook(expected,saved,content,true,token);else{content.removeAllViews();content.addView(note("加载失败："+errorText(error)));content.addView(button("返回书架",true,()->showShelf()));}});
            }
        });
    }
    private void renderBook(final JSONObject book,JSONObject detail,LinearLayout content,boolean offline,long token){
        if(!live(token))return;selectedBook=book;content.removeAllViews();
        View heading=getChildAt(0);if(heading instanceof TextView)((TextView)heading).setText(book.optString("title")+(offline?" · 离线课文":" · 已发布课文"));
        TextbookCache.Progress progress=cache.progress(book.optString("sha256"),book.optLong("id"));
        content.addView(note((offline?"离线缓存 · ":"")+book.optString("publisher")+" "+book.optString("edition")+"\nPDF共"+book.optInt("page_count")+"页 · PDF页码与书上页码可能不同"));
        LinearLayout actions=row();addButton(actions,button("继续阅读 · 第"+Math.min(progress.page,book.optInt("page_count",1))+"页",true,()->startReader(book,0)));addButton(actions,button("从第1页读",false,()->startReader(book,1)));content.addView(actions);
        content.addView(note("课文学习 · 仅显示家长已审核发布的内容"));JSONArray lessons=detail.optJSONArray("lessons");int count=0;
        if(lessons!=null)for(int i=0;i<lessons.length();i++){
            final JSONObject lesson=lessons.optJSONObject(i);if(lesson==null||!"published".equals(lesson.optString("status")))continue;count++;
            String title=lesson.optString("unit")+"  "+lesson.optString("title")+"\nPDF第"+lesson.optInt("page_start")+"—"+lesson.optInt("page_end")+"页";
            String printed=lesson.optString("printed_page_label");if(!printed.isEmpty())title+=" · 书上页码 "+printed;
            TextView card=button(title,false,()->showLesson(book,lesson));card.setGravity(Gravity.LEFT|Gravity.CENTER_VERTICAL);card.setPadding(dp(10),dp(6),dp(10),dp(6));LayoutParams lp=new LayoutParams(-1,dp(64));lp.topMargin=dp(7);content.addView(card,lp);
        }
        if(count==0)content.addView(note("这本教材尚无已发布课文。可以先阅读PDF，生字和听写内容待家长审核后出现。"));
    }
    private void showLesson(final JSONObject book,final JSONObject lesson){
        final long token=prepare();selectedBook=book;
        selectedLesson=lesson;
        final boolean isEnglish="english".equals(book.optString("subject"));
        final int bookGrade=Math.max(1,Math.min(9,book.optInt("school_grade",schoolGrade)));
        addView(note(lesson.optString("unit")+" · "+lesson.optString("title")));
        LinearLayout actions=row();addButton(actions,button("阅读本课原页",false,()->startReader(book,lesson.optInt("page_start",1))));
        final long list=lesson.optLong("word_list_id");
        TextView practice=button(isEnglish?"本课词卡":"本课听写",true,()->{
            if(isEnglish)host.englishPractice(list,bookGrade,book.optString("semester"));
            else host.dictation(list,bookGrade,book.optString("semester"));
        });
        practice.setEnabled(list>0);addButton(actions,practice);addView(actions);
        final LinearLayout content=scrolling();final JSONArray characters=lesson.optJSONArray("characters");final JSONArray words=lesson.optJSONArray("words");
        final JSONArray cards=isEnglish
                ?(words!=null&&words.length()>0?words:(characters==null?new JSONArray():characters))
                :(characters!=null&&characters.length()>0?characters:(words==null?new JSONArray():words));
        if(cards.length()==0){content.addView(note(isEnglish?"本课还没有可学习的英语单词，请家长补充后重新发布。":"本课还没有可学习的生字或词语，请家长补充后重新发布。"));return;}
        final String sha=book.optString("sha256");final long lessonId=lesson.optLong("id");final int revision=lesson.optInt("revision");
        final int[] index={Math.min(cache.characterIndex(sha,lessonId,revision),cards.length())};
        final Runnable[] render=new Runnable[1];
        render[0]=()->{
            if(!live(token))return;content.removeAllViews();
            if(index[0]>=cards.length()){
                content.addView(text(isEnglish?"本课单词已浏览完成":"本课识字已浏览完成",23,true));
                content.addView(note(isEnglish?"你可以再听读一遍，或点「本课词卡」进入跟读评测。":"你可以再读一遍，或选择本课听写巩固。浏览生字不计作业打卡和星星。"));
                content.addView(button("再认一遍",true,()->{index[0]=0;cache.characterIndex(sha,lessonId,revision,0);render[0].run();}));return;
            }
            JSONObject item=cards.optJSONObject(index[0]);if(item==null)return;
            content.addView(note("认读进度 "+(index[0]+1)+" / "+cards.length()+" · 家长审核内容"));
            String word=item.optString("word"),pinyin=item.optString("pinyin");
            if(isEnglish){
                EnglishLineView line=new EnglishLineView(getContext());line.setWord(word);content.addView(line,new LayoutParams(-1,dp(96)));
                if(!pinyin.isEmpty()){TextView ph=text(pinyin,15,false);ph.setTextColor(Theme.ink2());ph.setGravity(Gravity.CENTER);content.addView(ph);}
            }else if(word.length()<=6){TianzigeView grid=new TianzigeView(getContext());grid.setContent(word,pinyin,bookGrade<=6);content.addView(grid,new LayoutParams(-1,dp(118)));}
            else content.addView(text(word+"\n"+pinyin,23,true));
            content.addView(note(item.optString("note")));
            LinearLayout bar=row();TextView previous=button("上一个",false,()->{host.stopSpeech();if(index[0]>0){index[0]--;cache.characterIndex(sha,lessonId,revision,index[0]);render[0].run();}});previous.setEnabled(index[0]>0);addButton(bar,previous);
            addButton(bar,button(isEnglish?"听发音":"听示例",true,()->host.speak(word,isEnglish?"en":"zh")));
            addButton(bar,button(index[0]+1==cards.length()?"本课读完":"下一个",false,()->{host.stopSpeech();index[0]++;cache.characterIndex(sha,lessonId,revision,index[0]);render[0].run();}));content.addView(bar);
            String body=lesson.optString("body_text");if(!body.isEmpty())content.addView(note("本课文字\n"+body));
        };render[0].run();
    }
    private void startReader(final JSONObject book,final int requestedPage){
        JSONObject lesson = selectedLesson;
        startReader(book, requestedPage, lesson == null ? () -> openBook(book) : () -> showLesson(book, lesson));
    }
    private void startReader(final JSONObject book,final int requestedPage,Runnable goBack){
        final long token=prepare();selectedBook=book;readerBook=book;
        readerExit=goBack;
        final int total=book.optInt("page_count",1);readerPage=Math.max(1,Math.min(total,requestedPage>0?requestedPage:cache.progress(book.optString("sha256"),book.optLong("id")).page));final TextView status=note("正在准备教材 · 已缓存文件将校验后打开");addView(status);
        final ScrollView scroll=new ScrollView(getContext());image=new ImageView(getContext());image.setAdjustViewBounds(true);image.setScaleType(ImageView.ScaleType.FIT_CENTER);image.setContentDescription("教材PDF当前页面");scroll.addView(image,new ScrollView.LayoutParams(-1,-2));addView(scroll,new LayoutParams(-1,0,1));
        LinearLayout bar=row();final TextView previous=button("上一页",false,()->renderPage(readerPage-1,book,scroll,status,token));final TextView next=button("下一页",false,()->renderPage(readerPage+1,book,scroll,status,token));
        addButton(bar,previous);addButton(bar,button("跳到页码",true,()->jumpDialog(book,scroll,status,token)));addButton(bar,next);addButton(bar,button("课文目录",false,()->openBook(book)));addView(bar);syncLabel=note("阅读位置保存在本机");addView(syncLabel);
        worker.execute(()->{
            try{
                String sha=book.optString("sha256");File pdf=cache.pdf(sha);
                if(!cache.validPdf(pdf,sha)){
                    if(!live(token))return;api.downloadTextbookPdf(book.optLong("id"),book.optString("pdf_url"),pdf,sha,book.optLong("size_bytes"));
                }
                if(!live(token))return;
                ParcelFileDescriptor descriptor=ParcelFileDescriptor.open(pdf,ParcelFileDescriptor.MODE_READ_ONLY);PdfRenderer opened;
                try{opened=new PdfRenderer(descriptor);}catch(Exception error){descriptor.close();throw error;}
                synchronized(rendererLock){if(!live(token)){opened.close();return;}if(opened.getPageCount()!=total||total<1||total>200){opened.close();throw new IOException("教材页数与记录不一致，请家长重新核对");}renderer=opened;}
                TextbookCache.Progress saved=cache.progress(sha,book.optLong("id"));final int start=requestedPage>0?requestedPage:saved.page;
                ui.post(()->{if(live(token))renderPage(Math.max(1,Math.min(total,start)),book,scroll,status,token);});
            }catch(final Exception error){invalidateBook(book,error);ui.post(()->{if(live(token))status.setText("无法打开教材："+errorText(error));});}
        });
    }
    private void jumpDialog(JSONObject book,ScrollView scroll,TextView status,long token){
        final EditText input=new EditText(getContext());input.setInputType(InputType.TYPE_CLASS_NUMBER);input.setHint("PDF页码 1—"+book.optInt("page_count"));input.setText(String.valueOf(readerPage));
        jumpDialog=new AlertDialog.Builder(getContext()).setTitle("跳到PDF页码").setMessage("这里使用PDF页码，与书上印刷页码可能不同。 ").setView(input).setNegativeButton("取消",null).setPositiveButton("前往",(d,w)->{
            if(!live(token))return;int page;try{page=Integer.parseInt(input.getText().toString().trim());}catch(Exception error){host.message("请输入有效页码");return;}
            if(page<1||page>book.optInt("page_count")){host.message("页码超出教材范围");return;}renderPage(page,book,scroll,status,token);
        }).show();
    }
    private void renderPage(final int page,final JSONObject book,final ScrollView scroll,final TextView status,final long token){
        if(!live(token)||page<1||page>book.optInt("page_count"))return;
        host.stopSpeech();status.setText("正在打开 PDF 第"+page+"页");final long turn=++renderVersion;
        worker.execute(()->{
            Bitmap rendered=null;
            try{
                synchronized(rendererLock){
                    if(!live(token)||turn!=renderVersion||renderer==null)return;
                    PdfRenderer.Page source=renderer.openPage(page-1);
                    try{
                        int width=Math.max(320,Math.min(900,getResources().getDisplayMetrics().widthPixels-dp(56)));
                        int height=Math.max(1,Math.round(width*(source.getHeight()/(float)source.getWidth())));
                        if(height>2400){width=Math.max(1,width*2400/height);height=2400;}
                        if((long)width*height>1200000L){double scale=Math.sqrt(1200000.0/(width*(double)height));width=Math.max(1,(int)(width*scale));height=Math.max(1,(int)(height*scale));}
                        rendered=Bitmap.createBitmap(width,height,Bitmap.Config.ARGB_8888);rendered.eraseColor(Color.WHITE);source.render(rendered,null,null,PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY);
                    }finally{source.close();}
                }
                final Bitmap ready=rendered;rendered=null;
                ui.post(()->{
                    if(!live(token)||turn!=renderVersion){ready.recycle();return;}
                    Bitmap old=bitmap;image.setImageBitmap(ready);bitmap=ready;if(old!=null&&!old.isRecycled())old.recycle();readerPage=page;scroll.scrollTo(0,0);status.setText(book.optString("title")+" · PDF "+page+" / "+book.optInt("page_count"));
                    try{cache.record(book.optString("sha256"),book.optLong("id"),page,0,System.currentTimeMillis());if(syncLabel!=null)syncLabel.setText("已保存在本机 · 等待同步");scheduleSync(book);}catch(Exception error){host.message(errorText(error));}
                });
            }catch(final Exception error){if(rendered!=null&&!rendered.isRecycled())rendered.recycle();ui.post(()->{if(live(token)&&turn==renderVersion)status.setText("页面打开失败："+errorText(error));});}
        });
    }
    private volatile long renderVersion;
    private void closeRenderer(){
        renderVersion++;
        synchronized(rendererLock){if(renderer!=null){try{renderer.close();}catch(Exception ignored){}renderer=null;}}
        if(image!=null){image.setImageDrawable(null);image=null;}if(bitmap!=null&&!bitmap.isRecycled()){bitmap.recycle();bitmap=null;}
    }
    private void scheduleSync(JSONObject book){if(pendingSync!=null)ui.removeCallbacks(pendingSync);pendingSync=()->syncNow(book);ui.postDelayed(pendingSync,800);}
    private void syncShelf(JSONArray books){for(int i=0;i<books.length();i++){JSONObject b=books.optJSONObject(i);if(validBook(b))syncNow(b);}}
    private void syncNow(final JSONObject book){
        if(book==null||!validBook(book)||!host.sameConnection())return;
        final String sha=book.optString("sha256");final long id=book.optLong("id");if(!cache.progress(sha,id).pending)return;
        try{syncWorker.execute(()->{
            if(!host.sameConnection())return;TextbookCache.Progress pending=cache.progress(sha,id);if(!pending.pending)return;
            try{
                JSONObject reply=api.putTextbookProgress(id,pending.page,pending.lessonId,pending.updatedAtMs);JSONObject remote=reply.optJSONObject("progress");if(remote==null)return;
                TextbookCache.Progress merged=cache.reconcile(sha,id,remote);
                ui.post(()->{if(!disposed&&host.active()&&readerBook!=null&&sha.equals(readerBook.optString("sha256"))&&syncLabel!=null)syncLabel.setText(merged.pending?"本机有新位置 · 待同步":merged.page!=readerPage?"云端已有较新位置 · 下次从第"+merged.page+"页继续":"阅读位置已同步");});
            }catch(Exception error){invalidateBook(book,error);/* Network/5xx keeps the original timestamp for a later retry. */}
        });}catch(RejectedExecutionException ignored){}
    }
    private void invalidateBook(final JSONObject book,Exception error){
        if(!(error instanceof ApiClient.HttpError))return;int status=((ApiClient.HttpError)error).status;
        if(status!=401&&status!=403&&status!=404&&status!=410)return;
        cache.removeBook(book.optLong("id"),book.optString("sha256"));
        ui.post(()->{if(!disposed&&host.active()&&selectedBook!=null&&selectedBook.optLong("id")==book.optLong("id")){readerBook=null;selectedBook=null;showShelf();host.message("这本教材已不可用，请家长检查确认状态。");}});
    }
    @Override protected void onWindowVisibilityChanged(int visibility){
        super.onWindowVisibilityChanged(visibility);
        if(visibility!=View.VISIBLE&&readerBook!=null&&!disposed){syncNow(readerBook);version++;closeRenderer();suspended=true;}
        else if(visibility==View.VISIBLE&&suspended&&readerBook!=null&&!disposed&&host.active()){JSONObject book=readerBook;int page=readerPage;suspended=false;startReader(book,page,readerExit);}
    }
    @Override protected void onDetachedFromWindow(){
        if(!disposed){if(readerBook!=null)syncNow(readerBook);disposed=true;version++;if(jumpDialog!=null){jumpDialog.dismiss();jumpDialog=null;}if(pendingSync!=null)ui.removeCallbacks(pendingSync);closeRenderer();worker.shutdownNow();syncWorker.shutdown();}
        super.onDetachedFromWindow();
    }
}
