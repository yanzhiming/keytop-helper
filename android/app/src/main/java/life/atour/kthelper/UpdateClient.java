package life.atour.kthelper;

import android.content.Context;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.content.pm.Signature;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;

/** Manual download only: no installer permissions, scheduled updates or background jobs. */
final class UpdateClient {
    static final String REPOSITORY = "https://cnb.cool/yanzhiming/keytop-helper";
    static final String WEBSITE = "https://kthelper.atour.life/";
    private static final String ARCH = android.os.Build.SUPPORTED_ABIS[0].equals("x86_64") ? "amd64" : "arm64";
    private static final String APK_NAME = "keytop-helper-android-" + ARCH + ".apk";
    private static final int MAX_APK = 128 << 20;
    static final class Release {
        final String version, sha256; final long size;
        Release(String version, String sha256, long size) { this.version=version; this.sha256=sha256; this.size=size; }
        String url() { return REPOSITORY + "/-/releases/download/v" + version + "/" + APK_NAME; }
    }
    static Release check(String current) throws Exception {
        HttpURLConnection connection = connect(REPOSITORY + "/-/releases/latest/download/update.json?t=" + System.currentTimeMillis());
        JSONObject manifest;
        try (InputStream in = connection.getInputStream()) { manifest = new JSONObject(new String(MainActivity.readLimited(in,65536),StandardCharsets.UTF_8)); }
        finally { connection.disconnect(); }
        String version = manifest.getString("version");
        if (manifest.getInt("schema") != 1 || !version.matches("(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)")) throw new IOException("更新信息格式无效");
        if (versionCode(version) <= versionCode(current)) return null;
        JSONArray assets = manifest.getJSONArray("files");
        if (assets.length() > 16) throw new IOException("更新信息格式无效");
        for (int i=0; i<assets.length(); i++) {
            JSONObject file = assets.getJSONObject(i);
            if (!"android".equals(file.optString("os")) || !ARCH.equals(file.optString("arch")) || !"apk".equals(file.optString("kind"))) continue;
            String sha = file.getString("sha256"); long size = file.getLong("size");
            if (!APK_NAME.equals(file.getString("name")) || !sha.matches("[0-9a-f]{64}") || size <= 0 || size > MAX_APK) throw new IOException("安卓安装包信息无效");
            return new Release(version,sha,size);
        }
        throw new IOException("最新版本尚未提供安卓安装包");
    }
    static long versionCode(String version) throws IOException {
        String[] parts = version.split("\\.");
        if (parts.length != 3) throw new IOException("版本号格式无效");
        try {
            long major=Long.parseLong(parts[0]), minor=Long.parseLong(parts[1]), patch=Long.parseLong(parts[2]);
            if (major < 0 || major > 2100 || minor < 0 || minor > 999 || patch < 0 || patch > 999) throw new NumberFormatException();
            return major*1000000 + minor*1000 + patch;
        } catch (NumberFormatException failure) { throw new IOException("版本号超出范围"); }
    }
    static File download(Context context, Release release) throws Exception {
        File dir = new File(context.getCacheDir(),"updates");
        if (!dir.isDirectory() && !dir.mkdirs()) throw new IOException("无法创建更新缓存");
        File[] old = dir.listFiles((folder,name) -> name.startsWith("keytop-") && name.endsWith(".apk"));
        if (old != null) for (File file : old) if (System.currentTimeMillis() - file.lastModified() > 7L*24*60*60*1000) file.delete();
        File apk = File.createTempFile("keytop-", ".apk", dir);
        HttpURLConnection connection = null;
        boolean verified = false;
        try {
            connection = connect(release.url());
            MessageDigest digest = MessageDigest.getInstance("SHA-256"); long size=0;
            try (InputStream in = connection.getInputStream(); OutputStream out = new FileOutputStream(apk)) {
                byte[] buffer = new byte[65536]; int count;
                while ((count = in.read(buffer)) != -1) {
                    size += count;
                    if (size > release.size || size > MAX_APK) throw new IOException("安装包大小异常");
                    digest.update(buffer,0,count); out.write(buffer,0,count);
                }
            }
            StringBuilder actual = new StringBuilder(); for (byte b : digest.digest()) actual.append(String.format(java.util.Locale.ROOT,"%02x",b & 255));
            if (size != release.size || !MessageDigest.isEqual(actual.toString().getBytes(StandardCharsets.US_ASCII),release.sha256.getBytes(StandardCharsets.US_ASCII))) throw new IOException("安装包校验失败，请重试");
            PackageManager pm = context.getPackageManager();
            @SuppressWarnings("deprecation") PackageInfo candidate = pm.getPackageArchiveInfo(apk.getAbsolutePath(),PackageManager.GET_SIGNATURES);
            @SuppressWarnings("deprecation") PackageInfo installed = pm.getPackageInfo(context.getPackageName(),PackageManager.GET_SIGNATURES);
            if (candidate == null || !context.getPackageName().equals(candidate.packageName) || !release.version.equals(candidate.versionName) || candidate.versionCode != versionCode(release.version) || !sameSignatures(installed.signatures,candidate.signatures)) throw new IOException("安装包签名或版本不匹配");
            verified = true;
            return apk;
        } finally {
            if (connection != null) connection.disconnect();
            if (!verified) apk.delete();
        }
    }
    private static boolean sameSignatures(Signature[] left, Signature[] right) {
        if (left == null || right == null || left.length == 0 || left.length != right.length) return false;
        for (Signature signature : left) {
            boolean found=false;
            for (Signature candidate : right) if (signature.equals(candidate)) found=true;
            if (!found) return false;
        }
        return true;
    }
    private static HttpURLConnection connect(String address) throws IOException {
        URL url = new URL(address);
        for (int redirects=0; redirects<6; redirects++) {
            if (!"https".equals(url.getProtocol()) || url.getUserInfo() != null) throw new IOException("更新链接必须使用 HTTPS");
            HttpURLConnection connection = (HttpURLConnection)url.openConnection();
            connection.setConnectTimeout(15000); connection.setReadTimeout(60000); connection.setInstanceFollowRedirects(false);
            connection.setRequestProperty("User-Agent","KeytopHelper-Android/" + BuildInfo.VERSION);
            int status=connection.getResponseCode();
            if (status == 200) return connection;
            String location=connection.getHeaderField("Location"); connection.disconnect();
            if (status < 300 || status > 399 || location == null) throw new IOException("服务器返回 " + status);
            url = new URL(url,location);
        }
        throw new IOException("更新链接重定向过多");
    }
}
