package ch.collarpet.familiar;

import android.app.Activity;
import android.content.Intent;
import android.content.ClipData;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.content.pm.Signature;
import android.net.Uri;
import android.provider.Settings;
import android.widget.Toast;
import java.util.Arrays;
import java.util.HashSet;
import java.io.File;
import android.os.*;
import android.webkit.*;
import android.widget.TextView;
import org.json.JSONObject;
import java.util.concurrent.*;

public final class MainActivity extends Activity {
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final ExecutorService probe = Executors.newSingleThreadExecutor();
    private WebView web;
    private TextView status;
    private int tries;
    private boolean closed;

    @Override public void onCreate(Bundle saved) {
        super.onCreate(saved);
        status = new TextView(this);
        status.setPadding(32, 48, 32, 32);
        status.setText("Starting your familiar host…");
        setContentView(status);
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS") != android.content.pm.PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 1);
        connect();
    }
    @Override public void onStart() {
        super.onStart();
        // A restored task can reuse an Activity instance while its service was stopped.
        startForegroundService(new Intent(this, HostService.class));
    }
    private void connect() {
        if (closed) return;
        probe.execute(() -> {
            try {
                JSONObject ep = HostService.endpoint(this);
                HostService.request(ep, "status", "");
                // Only the build named in the durable checkpoint can release it.
                try { HostService.request(ep,"update-finish","verified"); } catch(Exception expected) {}
                handler.post(() -> open(ep));
            } catch (Exception e) { handler.post(this::retry); }
        });
    }
    private void open(JSONObject ep) {
        if (closed || web != null) return;
        String origin = ep.optString("URL");
        web = new WebView(this);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.getSettings().setAllowFileAccess(false);
        web.getSettings().setAllowContentAccess(false);
        web.setWebChromeClient(new WebChromeClient());
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if (!request.isForMainFrame()) return true;
                String address=request.getUrl().toString();
                if (address.equals(origin+"/local-install")) { install(ep); return true; }
                if (address.equals("https://github.com/DakotaWolfi/Digital-Familiar") ||
                    address.equals("https://github.com/DakotaWolfi/Digital-Familiar/releases") ||
                    address.equals("https://github.com/DakotaWolfi/Digital-Familiar/issues")) {
                    try { startActivity(new Intent(Intent.ACTION_VIEW,request.getUrl())); }
                    catch (android.content.ActivityNotFoundException e) { notice("No browser can open the project page."); }
                    return true;
                }
                return !address.startsWith(origin + "/");
            }
            @Override public void onReceivedError(WebView view, WebResourceRequest r, WebResourceError e) {
                if (!closed && r.isForMainFrame() && view == web) {
                    setContentView(status); web=null; view.destroy(); retry();
                }
            }
        });
        setContentView(web);
        web.loadUrl(origin + "/#key=" + ep.optString("Token"));
    }
    private void notice(String message) { Toast.makeText(this,message,Toast.LENGTH_LONG).show(); }
    @SuppressWarnings("deprecation")
    private Signature[] signers(PackageInfo info) {
        return Build.VERSION.SDK_INT>=28 ? info.signingInfo.getApkContentsSigners() : info.signatures;
    }
    @SuppressWarnings("deprecation")
    private void install(JSONObject endpoint) {
        if (!getPackageManager().canRequestPackageInstalls()) {
            notice("Allow installs from Digital Familiar, then choose Install again.");
            try { startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,Uri.parse("package:"+getPackageName()))); }
            catch (android.content.ActivityNotFoundException e) { notice("Installation from this app is restricted."); }
            return;
        }
        probe.execute(() -> {
            try {
                File apk=UpdateFiles.file(this);
                int flags=Build.VERSION.SDK_INT>=28 ? PackageManager.GET_SIGNING_CERTIFICATES : PackageManager.GET_SIGNATURES;
                PackageManager pm=getPackageManager();
                PackageInfo incoming=pm.getPackageArchiveInfo(apk.getAbsolutePath(),flags);
                PackageInfo current=pm.getPackageInfo(getPackageName(),flags);
                if (incoming==null || !getPackageName().equals(incoming.packageName) ||
                    !new HashSet<>(Arrays.asList(signers(current))).equals(new HashSet<>(Arrays.asList(signers(incoming))))) {
                    handler.post(() -> notice("Android certificate differs. Leave this app installed and follow the release migration instructions."));
                    return;
                }
                HostService.request(endpoint,"update-android-prepare","install");
                handler.post(() -> {
                    Uri uri=Uri.parse("content://ch.collarpet.familiar.living.updates/verified.apk");
                    Intent i=new Intent(Intent.ACTION_INSTALL_PACKAGE).setData(uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                    i.setClipData(ClipData.newRawUri("Verified package",uri));
                    i.putExtra(Intent.EXTRA_RETURN_RESULT,true);
                    try { startActivityForResult(i,41); }
                    catch (RuntimeException e) { cancelInstall(); notice("Android could not open the package installer."); }
                });
            } catch (Exception e) { handler.post(() -> notice("Install blocked. Check About and settle any pending handovers first.")); }
        });
    }
    private void cancelInstall() {
        if (!closed) probe.execute(() -> {
            try { HostService.request(HostService.endpoint(this),"update-android-cancel",""); }
            catch (Exception ignored) {}
        });
    }
    @Override protected void onActivityResult(int code,int result,Intent data) {
        super.onActivityResult(code,result,data);
        if(code==41 && result!=RESULT_OK) cancelInstall();
    }
    private void retry() {
        if (closed) return;
        if (++tries > 32) {
            status.setText("Host unavailable. Tap to restart the foreground host and reconnect.");
            status.setOnClickListener(v -> {
                tries=0; status.setOnClickListener(null);
                startForegroundService(new Intent(this, HostService.class)); connect();
            });
        } else handler.postDelayed(this::connect, 600);
    }
    @Override public void onDestroy() {
        closed=true; handler.removeCallbacksAndMessages(null); probe.shutdownNow();
        if (web!=null) { setContentView(status); web.destroy(); }
        super.onDestroy();
    }
}
