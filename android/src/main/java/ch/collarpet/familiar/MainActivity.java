package ch.collarpet.familiar;

import android.app.Activity;
import android.content.Intent;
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
                return !request.getUrl().toString().startsWith(origin + "/");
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
