package ch.collarpet.familiar;

import android.app.*;
import android.content.*;
import android.os.*;
import android.webkit.*;
import android.widget.*;
import org.json.JSONObject;
import java.net.URL;

public final class MainActivity extends Activity {
    private final Handler handler = new Handler(Looper.getMainLooper());
    private WebView web;
    private String origin;
    private TextView status;
    private int tries;

    @Override public void onCreate(Bundle saved) {
        super.onCreate(saved);
        status = new TextView(this); status.setPadding(32, 48, 32, 32);
        status.setText("Starting your familiar host…"); setContentView(status);
        startForegroundService(new Intent(this, HostService.class));
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS") != android.content.pm.PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 1);
        connect();
    }
    private void connect() {
        try {
            JSONObject ep = HostService.endpoint(this);
            origin = ep.getString("URL");
            web = new WebView(this);
            web.getSettings().setJavaScriptEnabled(true); web.getSettings().setDomStorageEnabled(true);
            web.getSettings().setAllowFileAccess(false); web.getSettings().setAllowContentAccess(false);
            web.setWebChromeClient(new WebChromeClient());
            web.setWebViewClient(new WebViewClient() {
                @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                    return !request.getUrl().toString().startsWith(origin + "/");
                }
                @Override public void onReceivedError(WebView view, WebResourceRequest r, WebResourceError e) {
                    if(r.isForMainFrame()) { setContentView(status); view.destroy(); web = null; retry(); }
                }
            });
            setContentView(web); web.loadUrl(origin + "/#key=" + ep.getString("Token"));
        } catch (Exception e) { retry(); }
    }
    private void retry() {
        if (++tries > 20) { status.setText("The runtime is unavailable. Tap to retry."); status.setOnClickListener(v -> { tries = 0; connect(); }); }
        else handler.postDelayed(this::connect, 500);
    }
    @Override public void onDestroy() { handler.removeCallbacksAndMessages(null); if(web != null) web.destroy(); super.onDestroy(); }
}
