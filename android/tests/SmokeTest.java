package life.atour.kthelper.test;

import android.app.Activity;
import android.app.Instrumentation;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.os.Bundle;
import android.webkit.WebView;
import org.json.JSONObject;
import org.json.JSONTokener;
import java.lang.reflect.Field;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/** Runs only from the separately signed test APK; never included in the application. */
public final class SmokeTest extends Instrumentation {
    private WebView web;
    private static final String PASSWORD="Waydroid-smoke-backup-2026";
    @Override public void onCreate(Bundle args) { super.onCreate(args); start(); }
    private String js(String script) throws Exception {
        CountDownLatch done=new CountDownLatch(1);String[] result={null};
        runOnMainSync(() -> web.evaluateJavascript(script,value->{result[0]=value;done.countDown();}));
        if (!done.await(15,TimeUnit.SECONDS)) throw new Exception("WebView JavaScript timeout");
        Object value=new JSONTokener(result[0]).nextValue();
        return value==JSONObject.NULL?null:String.valueOf(value);
    }
    private String async(String expression) throws Exception {
        js("window.__keytopSmoke=null;(async()=>{try{window.__keytopSmoke={ok:true,value:await("+expression+")}}catch(e){window.__keytopSmoke={ok:false,error:String(e)}}})();true");
        for(int i=0;i<150;i++){
            String text=js("window.__keytopSmoke?JSON.stringify(window.__keytopSmoke):null");
            if(text!=null){JSONObject result=new JSONObject(text);if(!result.getBoolean("ok"))throw new Exception(result.optString("error"));return result.optString("value");}
            Thread.sleep(100);
        }
        throw new Exception("API timeout");
    }
    private void expect(String expression,String message) throws Exception {if(!"true".equals(js(expression)))throw new Exception(message);}
    private void waitFor(String expression) throws Exception {for(int i=0;i<150;i++){if("true".equals(js(expression)))return;Thread.sleep(100);}throw new Exception("Page did not become ready");}
    private String post(String path,String input){return "fetch('"+path+"',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify("+input+")}).then(r=>r.json())";}
    private void clip(String text){runOnMainSync(()->((ClipboardManager)getTargetContext().getSystemService(Context.CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("test",text)));}
    @Override public void onStart() {
        Bundle output=new Bundle();String backup=null;
        try{
            Intent launch=getTargetContext().getPackageManager().getLaunchIntentForPackage(getTargetContext().getPackageName());
            launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK|Intent.FLAG_ACTIVITY_CLEAR_TASK);
            Activity activity=startActivitySync(launch);
            Field field=activity.getClass().getDeclaredField("web");field.setAccessible(true);
            for(int i=0;i<150;i++){runOnMainSync(()->{try{web=(WebView)field.get(activity);}catch(Exception failure){throw new RuntimeException(failure);}});if(web!=null)break;Thread.sleep(100);}
            if(web==null)throw new Exception("Local Go server did not start");
            waitFor("!!window.KeytopAndroid && !!document.querySelector('.pbox') && document.body.innerText.includes('请先完成首次配置')");
            expect("document.querySelector('main').hasAttribute('inert')","Unconfigured form must remain locked");
            expect("innerWidth<1000","Expected mobile viewport");
            backup=async("fetch('/api/settings/backup',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({password:'"+PASSWORD+"'})}).then(r=>{if(!r.ok)throw Error('backup failed');return r.blob()}).then(b=>new Promise((resolve,reject)=>{let r=new FileReader;r.onload=()=>resolve(r.result.split(',')[1]);r.onerror=reject;r.readAsDataURL(b)}))");
            expect("!document.querySelector('.pbox').value","Fresh app should not contain a plate");
            String saved=async(post("/api/settings","{staff:['WaydroidSmoke'],username:'waydroid-smoke',password:'test-only-not-a-real-account',keytop:{baseUrl:'https://example.invalid',couponId:1,stcLotId:'smoke-test',timeoutSec:1},feishu:{enabled:false}}")+".then(r=>r.ok)");
            if(!"true".equals(saved))throw new Exception("Could not save temporary test settings");
            js("location.reload();true");
            waitFor("!!document.querySelector('main')&&!document.querySelector('main').hasAttribute('inert')");
            clip("帮我输一下车牌号码苏U906jz。");
            js("[...document.querySelectorAll('button')].find(b=>b.textContent==='粘贴识别').click();true");
            waitFor("[...document.querySelectorAll('main .pbox')].map(x=>x.value).join('')==='苏U906JZ'");
            clip("ABC123");
            js("[...document.querySelectorAll('button')].find(b=>b.textContent==='粘贴识别').click();true");
            expect("[...document.querySelectorAll('main .pbox')].map(x=>x.value).join('')==='苏U906JZ'","Invalid paste changed existing plate");
            clip("浙·A1 23  4Z");
            js("[...document.querySelectorAll('button')].find(b=>b.textContent==='粘贴识别').click();true");
            waitFor("[...document.querySelectorAll('main .pbox')].map(x=>x.value).join('')==='浙A1234Z'");
            js("document.querySelector('main .pbox').click();true");
            waitFor("!!document.querySelector('.keypad')");
            expect("document.querySelector('main .pbox').readOnly&&document.querySelector('main .pbox').inputMode==='none'","Plate keyboard could trigger system IME");
            waitFor("document.querySelector('.keypad').getBoundingClientRect().height>100");
            Thread.sleep(4000); // Let Android clipboard preview expire before capturing the keyboard.
            try (android.os.ParcelFileDescriptor shot=getUiAutomation().executeShellCommand("screencap -p /sdcard/Download/keytop-smoke-keyboard.png")) {
                try(java.io.InputStream in=new android.os.ParcelFileDescriptor.AutoCloseInputStream(shot)){while(in.read()!=-1){}}
            }
            String restored=async(post("/api/settings/restore","{password:'"+PASSWORD+"',backup:"+JSONObject.quote(backup)+"}")+".then(r=>r.ok)");
            if(!"true".equals(restored))throw new Exception("Failed to restore original empty configuration");
            backup=null;
            js("location.reload();true");
            waitFor("document.body.innerText.includes('请先完成首次配置')");
            output.putString("stream","KEYTOP_SMOKE_OK: local backend, SQLite, session, setup lock, encrypted backup/restore, mobile layout, native clipboard, sentence/separator paste, invalid-paste rejection and virtual keyboard\n");
            finish(Activity.RESULT_OK,output);
        }catch(Exception failure){
            if(backup!=null&&web!=null){try{async(post("/api/settings/restore","{password:'"+PASSWORD+"',backup:"+JSONObject.quote(backup)+"}"));js("location.reload();true");}catch(Exception ignored){}}
            output.putString("stream","KEYTOP_SMOKE_FAILED: "+failure.getMessage()+"\n");finish(Activity.RESULT_CANCELED,output);
        }
    }
}
