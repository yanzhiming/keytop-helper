package life.atour.kthelper;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.os.Build;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.CookieManager;
import android.webkit.JavascriptInterface;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceError;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;
import android.widget.Toast;
import org.json.JSONObject;
import java.io.*;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.TimeZone;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;
import life.atour.kthelper.gobind.mobile.Mobile;

/** A system WebView hosting the same embedded Go application. Author: Siem <yan@zhiming.xyz>. */
public final class MainActivity extends Activity {
    private final ExecutorService jobs = Executors.newSingleThreadExecutor();
    private WebView web;
    private LinearLayout root;
    private String base = "", token = "";
    private volatile boolean trustedPage;
    private boolean destroyed;
    private ValueCallback<Uri[]> chooser;
    private byte[] pendingBytes;
    private File pendingFile;
    private static final int OPEN_FILE = 41, SAVE_FILE = 42, SCAN_CONFIG = 43;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(0xffffffff);
        root.setOnApplyWindowInsetsListener((view, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets padding = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.ime() | WindowInsets.Type.displayCutout());
                view.setPadding(padding.left, padding.top, padding.right, padding.bottom);
            } else {
                view.setPadding(insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetTop(), insets.getSystemWindowInsetRight(), insets.getSystemWindowInsetBottom());
            }
            return Build.VERSION.SDK_INT >= 30 ? WindowInsets.CONSUMED : insets.consumeSystemWindowInsets();
        });
        setContentView(root);
        ProgressBar progress = new ProgressBar(this);
        root.addView(progress);
        TextView loading = new TextView(this);
        loading.setText("正在启动停车台账…");
        loading.setPadding(24, 24, 24, 24);
        root.addView(loading);
        jobs.execute(() -> {
            try {
                JSONObject started = new JSONObject(Mobile.start(new File(getFilesDir(), "ParkingLedger").getAbsolutePath(), TimeZone.getDefault().getID()));
                String address = started.getString("url"), secret = started.getString("token");
                runOnUiThread(() -> { if (!destroyed) { base = address; token = secret; showWeb(); } });
            } catch (Exception failure) {
                runOnUiThread(() -> { if (!destroyed) new AlertDialog.Builder(this).setTitle("启动失败").setMessage("无法启动本机服务，请重新打开应用。\n" + failure.getMessage()).setPositiveButton("关闭", (d,w) -> finish()).setCancelable(false).show(); });
            }
        });
    }
    private boolean local(String address) {
        try {
            Uri url = Uri.parse(address), own = Uri.parse(base);
            return "http".equals(url.getScheme()) && "127.0.0.1".equals(url.getHost()) && url.getPort() == own.getPort() && url.getUserInfo() == null;
        } catch (Exception failure) { return false; }
    }
    private void showWeb() {
        root.removeAllViews();
        web = new WebView(this);
        WebView.setWebContentsDebuggingEnabled(false);
        WebSettings settings = web.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(true); // Only user-selected Storage Access Framework documents.
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        settings.setSupportMultipleWindows(false);
        settings.setJavaScriptCanOpenWindowsAutomatically(false);
        CookieManager.getInstance().setAcceptCookie(true);
        CookieManager.getInstance().setAcceptThirdPartyCookies(web, false);
        web.addJavascriptInterface(new Bridge(), "KeytopAndroid");
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if (local(request.getUrl().toString())) return false;
                if (request.isForMainFrame()) openExternal(request.getUrl().toString());
                return true;
            }
            @Override public void onPageStarted(WebView view, String url, android.graphics.Bitmap icon) { trustedPage = local(url); }
            @Override public void onPageFinished(WebView view, String url) { trustedPage = local(url); }
            @Override public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
                if (request.isForMainFrame()) toast("网页加载失败，可从应用菜单重新加载");
            }
            @Override public boolean onRenderProcessGone(WebView view, android.webkit.RenderProcessGoneDetail detail) {
                trustedPage = false;
                root.removeView(view); view.destroy(); web = null;
                if (!destroyed) showWeb();
                return true;
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            @Override public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback, FileChooserParams params) {
                if (chooser != null) chooser.onReceiveValue(null);
                chooser = callback;
                Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*");
                try { startActivityForResult(intent, OPEN_FILE); }
                catch (Exception failure) { chooser.onReceiveValue(null); chooser = null; toast("系统未提供文件选择器"); }
                return true;
            }
        });
        web.setDownloadListener((url, agent, disposition, type, size) -> {
            if (local(url) && "/api/records/export".equals(Uri.parse(url).getPath())) downloadLedger(url);
        });
        root.addView(web, new LinearLayout.LayoutParams(-1, -1));
        web.loadUrl(base, Collections.singletonMap("Authorization", "Bearer " + token));
    }
    private void toast(String text) { runOnUiThread(() -> { if (!destroyed) Toast.makeText(this,text,Toast.LENGTH_LONG).show(); }); }
    private void openExternal(String url) {
        Uri uri = Uri.parse(url);
        if (!"https".equals(uri.getScheme()) || uri.getHost() == null || uri.getUserInfo() != null) { toast("已阻止不安全链接"); return; }
        try { startActivity(new Intent(Intent.ACTION_VIEW, uri)); } catch (Exception failure) { toast("没有可打开链接的浏览器"); }
    }
    private void menu() {
        if (destroyed) return;
        new AlertDialog.Builder(this).setTitle("科拓酒店停车台账助手").setItems(new String[]{"重新加载网页", "手动检查更新", "关于"}, (dialog, which) -> {
            if (which == 0 && web != null) web.loadUrl(base, Collections.singletonMap("Authorization", "Bearer " + token));
            if (which == 1) checkUpdate();
            if (which == 2) about();
        }).show();
    }
    private void about() {
        new AlertDialog.Builder(this).setTitle("关于").setMessage("科拓酒店停车台账助手\n版本：" + BuildInfo.VERSION + "\n作者：Siem <yan@zhiming.xyz>\n包名：life.atour.kthelper\n\nGo 后端、SQLite 和网页均在本机运行。\n安卓在后台时可能被系统暂停，待补写任务会在重新打开后继续。\n\n仓库：" + UpdateClient.REPOSITORY)
            .setPositiveButton("打开仓库", (d,w) -> openExternal(UpdateClient.REPOSITORY)).setNeutralButton("开源许可", (d,w) -> licenses()).setNegativeButton("关闭", null).show();
    }
    private void licenses() {
        try (InputStream in = getAssets().open("THIRD-PARTY-NOTICES.txt")) {
            String text = new String(readLimited(in, 2 << 20), StandardCharsets.UTF_8);
            TextView label = new TextView(this); label.setText(text); label.setTextIsSelectable(true); label.setPadding(24,16,24,16);
            android.widget.ScrollView scroll = new android.widget.ScrollView(this); scroll.addView(label);
            new AlertDialog.Builder(this).setTitle("开源许可").setView(scroll).setPositiveButton("关闭", null).show();
        } catch (Exception failure) { toast("无法读取开源许可"); }
    }
    private boolean checking;
    private void checkUpdate() {
        if (checking) { toast("正在检查更新"); return; }
        checking = true; toast("正在检查更新…");
        jobs.execute(() -> {
            try {
                UpdateClient.Release latest = UpdateClient.check(BuildInfo.VERSION);
                runOnUiThread(() -> {
                    checking = false; if (destroyed) return;
                    if (latest == null) { toast("当前已是最新正式版本"); return; }
                    new AlertDialog.Builder(this).setTitle("发现新版本 " + latest.version).setMessage("下载安装包后，请在系统文件管理器中打开 APK 完成更新。应用数据会保留。")
                        .setPositiveButton("下载 APK", (d,w) -> downloadUpdate(latest)).setNegativeButton("取消",null).show();
                });
            } catch (Exception failure) { runOnUiThread(() -> checking = false); toast("检查更新失败：" + failure.getMessage()); }
        });
    }
    private void downloadUpdate(UpdateClient.Release latest) {
        if (checking) return;
        checking = true; toast("正在下载安装包，请稍候…");
        jobs.execute(() -> {
            try {
                File apk = UpdateClient.download(this, latest);
                runOnUiThread(() -> { checking = false; if (!destroyed) { pendingFile = apk; pendingBytes = null; saveDocument("application/vnd.android.package-archive", "keytop-helper-" + latest.version + ".apk"); } });
            } catch (Exception failure) { runOnUiThread(() -> checking = false); toast("下载更新失败：" + failure.getMessage()); }
        });
    }
    private void downloadLedger(String url) {
        jobs.execute(() -> {
            HttpURLConnection connection = null;
            try {
                connection = (HttpURLConnection)new URL(url).openConnection();
                connection.setInstanceFollowRedirects(false); connection.setConnectTimeout(15000); connection.setReadTimeout(60000);
                connection.setRequestProperty("Authorization", "Bearer " + token);
                if (connection.getResponseCode() != 200) throw new IOException("无法导出台账");
                byte[] csv; try (InputStream in = connection.getInputStream()) { csv = readLimited(in, 32 << 20); }
                runOnUiThread(() -> { if (!destroyed) { pendingBytes = csv; pendingFile = null; saveDocument("text/csv", "停车台账.csv"); } });
            } catch (Exception failure) { toast("导出失败：" + failure.getMessage()); }
            finally { if (connection != null) connection.disconnect(); }
        });
    }
    private void saveDocument(String type, String name) {
        try { startActivityForResult(new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType(type).putExtra(Intent.EXTRA_TITLE,name), SAVE_FILE); }
        catch (Exception failure) { pendingBytes = null; if (pendingFile != null) pendingFile.delete(); pendingFile = null; toast("系统未提供文件保存器"); }
    }
    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == SCAN_CONFIG) {
            scanningConfig = false;
            try {
                JSONObject event = new JSONObject();
                String qr = result == RESULT_OK && data != null ? data.getStringExtra("qr") : null;
                if (qr != null && qr.startsWith("KTHSET1:") && qr.length() <= 1800) event.put("qr", qr);
                else event.put("cancelled", true);
                if (!destroyed && trustedPage && web != null) web.evaluateJavascript("window.dispatchEvent(new CustomEvent('keytop-config-scan',{detail:" + event.toString() + "}))", null);
            } catch (Exception failure) { toast("无法读取扫码结果，请重试"); }
            return;
        }
        Uri uri = result == RESULT_OK && data != null ? data.getData() : null;
        if (uri != null && !"content".equals(uri.getScheme())) uri = null;
        final Uri document = uri;
        if (request == OPEN_FILE && chooser != null) { chooser.onReceiveValue(uri == null ? null : new Uri[]{uri}); chooser = null; }
        if (request == SAVE_FILE) {
            byte[] bytes = pendingBytes; File file = pendingFile; pendingBytes = null; pendingFile = null;
            jobs.execute(() -> {
                try {
                    if (document == null || (bytes == null && file == null)) return;
                    try (OutputStream out = getContentResolver().openOutputStream(document, "wt")) {
                        if (out == null) throw new IOException("无法写入文件");
                        if (file != null) { try (InputStream in = new FileInputStream(file)) { byte[] buffer = new byte[65536]; int count; while ((count = in.read(buffer)) != -1) out.write(buffer,0,count); } }
                        else out.write(bytes);
                    }
                    toast(file == null ? "文件已保存" : "APK 已保存，请从文件管理器打开安装");
                } catch (Exception failure) { toast("保存失败：" + failure.getMessage()); }
                finally { if (file != null) file.delete(); }
            });
        }
    }
    static byte[] readLimited(InputStream in, int max) throws IOException {
        ByteArrayOutputStream result = new ByteArrayOutputStream(); byte[] buffer = new byte[16384]; int count;
        while ((count = in.read(buffer)) != -1) { if (result.size() + count > max) throw new IOException("文件超过大小限制"); result.write(buffer,0,count); }
        return result.toByteArray();
    }
    private boolean scanningConfig;
    private final class Bridge {
        @JavascriptInterface public void scanConfig() {
            if (!trustedPage) return;
            runOnUiThread(() -> {
                if (destroyed || !trustedPage || scanningConfig) return;
                scanningConfig = true;
                try { startActivityForResult(new Intent(MainActivity.this, ConfigScannerActivity.class), SCAN_CONFIG); }
                catch (Exception failure) {
                    scanningConfig = false;
                    if (web != null) web.evaluateJavascript("window.dispatchEvent(new CustomEvent('keytop-config-scan',{detail:{error:'无法打开扫码窗口，请重试'}}))", null);
                }
            });
        }
        @JavascriptInterface public void checkUpdate() { if (trustedPage) runOnUiThread(() -> { if (!destroyed && trustedPage) MainActivity.this.checkUpdate(); }); }
        @JavascriptInterface public void showMenu() { if (trustedPage) runOnUiThread(() -> menu()); }
        @JavascriptInterface public void copyText(String text) {
            if (!trustedPage || text == null || text.length() > 128) return;
            runOnUiThread(() -> ((ClipboardManager)getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("车牌号",text)));
        }
        @JavascriptInterface public String getClipboardText() {
            if (!trustedPage) return "";
            FutureTask<String> task = new FutureTask<>(() -> {
                ClipboardManager clipboard = (ClipboardManager)getSystemService(CLIPBOARD_SERVICE);
                if (!clipboard.hasPrimaryClip() || clipboard.getPrimaryClip().getItemCount() == 0) return "";
                CharSequence text = clipboard.getPrimaryClip().getItemAt(0).coerceToText(MainActivity.this);
                return text == null ? "" : text.toString().substring(0,Math.min(4096,text.length()));
            });
            runOnUiThread(task);
            try { return task.get(2,TimeUnit.SECONDS); } catch (Exception failure) { return ""; }
        }
        @JavascriptInterface public void saveBackup(String encoded, String name) {
            if (!trustedPage || encoded == null || encoded.length() > 720000) return;
            try {
                byte[] bytes = android.util.Base64.decode(encoded,android.util.Base64.DEFAULT);
                if (bytes.length > 512 * 1024) return;
                runOnUiThread(() -> { if (!destroyed) { pendingBytes = bytes; pendingFile = null; saveDocument("application/octet-stream", "keytop-settings.plbackup"); } });
            } catch (Exception failure) { toast("备份文件无效"); }
        }
    }
    @Override public void onBackPressed() {
        if (web != null && web.canGoBack()) web.goBack(); else super.onBackPressed();
    }
    @Override protected void onDestroy() {
        destroyed = true; trustedPage = false;
        if (chooser != null) chooser.onReceiveValue(null);
        if (web != null) { web.removeJavascriptInterface("KeytopAndroid"); root.removeView(web); web.destroy(); }
        jobs.shutdown();
        // The process-owned Go service survives Activity recreation and in-flight
        // requests. Android process termination is recovered from SQLite on start.
        super.onDestroy();
    }
}
