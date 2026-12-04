package ch.collarpet.familiar;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.content.ClipData;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.content.pm.Signature;
import android.content.res.Configuration;
import android.net.Uri;
import android.provider.Settings;
import android.widget.Toast;
import java.util.Arrays;
import java.util.HashSet;
import java.io.File;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import android.os.*;
import android.view.WindowInsets;
import android.webkit.*;
import android.widget.FrameLayout;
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
    private String interfaceLanguage="";
    private String dashboardOrigin;
    private final Runnable roamingObserver=this::refreshRoamingStatus;
    private ValueCallback<Uri[]> selectedImage;
    private static final int CHOOSE_DOCUMENT=42, SAVE_PRIVATE_DOCUMENT=43, CHOOSE_SCREEN_CAPTURE=44;
    static boolean dashboardVisible;
    private byte[] pendingExport;

    private final class PrivateDocuments {
        @JavascriptInterface public void save(String kind,String json) {
            if (json == null || json.length() > 3 * 1024 * 1024) return;
            final String filename;
            try {
                JSONObject object=new JSONObject(json);
                if ("identity".equals(kind) && "digital-familiar:identity-backup:1".equals(object.optString("Format")) &&
                    object.has("Salt") && object.has("Nonce") && object.has("Data")) filename="familiar-identity.encrypted.json";
                else if ("retirement".equals(kind) && object.optString("ID").matches("[a-f0-9]{64}") &&
                    object.optString("Proof").matches("[a-f0-9]{128}")) filename="familiar-host-retirement.json";
                else return;
            } catch(Exception invalid) { return; }
            byte[] data=json.getBytes(StandardCharsets.UTF_8);
            if (data.length > 3 * 1024 * 1024) return;
            handler.post(() -> {
                if (closed || pendingExport!=null) return;
                pendingExport=data;
                Intent i=new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("application/json");
                i.putExtra(Intent.EXTRA_TITLE,filename);
                try { startActivityForResult(i,SAVE_PRIVATE_DOCUMENT); }
                catch(RuntimeException unavailable) {
                    pendingExport=null;
                    notice(Language.text("Android could not open the file picker.","Android konnte die Dateiauswahl nicht öffnen."));
                }
            });
        }
    }

    @Override public void onCreate(Bundle saved) {
        super.onCreate(saved);
        status = new TextView(this);
        status.setPadding(32, 48, 32, 32);
        status.setText(Language.text("Starting your familiar host…","Der Gefährten-Host wird gestartet …"));
        setContentView(status);
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS") != android.content.pm.PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 1);
        connect();
    }
    @Override public void onStart() {
        super.onStart();
        dashboardVisible=true;
        // A restored task can reuse an Activity instance while its service was stopped.
        startForegroundService(new Intent(this, HostService.class));
    }
    @Override public void onStop() {
        dashboardVisible=false;
        super.onStop();
    }
    @Override public void onResume() {
        super.onResume();
        RoamingService.stateObserver=roamingObserver;
        refreshRoamingStatus();
    }
    @Override public void onPause() {
        if (RoamingService.stateObserver==roamingObserver) RoamingService.stateObserver=null;
        super.onPause();
    }
    @Override public void onConfigurationChanged(Configuration configuration) {
        super.onConfigurationChanged(configuration);
        // Let the existing dashboard resize with its scroll, focus and accessibility state.
        getWindow().getDecorView().requestApplyInsets();
        if (web!=null) web.invalidate();
    }

    private void connect() {
        if (closed) return;
        probe.execute(() -> {
            try {
                JSONObject ep = HostService.endpoint(this);
                JSONObject live=HostService.request(ep, "status", "");
                // Only the build named in the durable checkpoint can release it.
                try { HostService.request(ep,"update-finish","verified"); } catch(Exception expected) {}
                handler.post(() -> {interfaceLanguage=live.optString("Language");open(ep);});
            } catch (Exception e) { handler.post(this::retry); }
        });
    }
    private void open(JSONObject ep) {
        if (closed || web != null) return;
        String origin = ep.optString("URL");
        dashboardOrigin=origin;
        web = new WebView(this);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.getSettings().setAllowFileAccess(false);
        web.getSettings().setAllowContentAccess(false);
        web.addJavascriptInterface(new PrivateDocuments(),"FamiliarPrivateDocuments");
        web.setWebChromeClient(new WebChromeClient(){
            @Override public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> cb, FileChooserParams parameters) {
                if (selectedImage!=null) selectedImage.onReceiveValue(null);
                selectedImage=cb;
                String[] types=parameters.getAcceptTypes();
                boolean json=Arrays.stream(types).anyMatch(t -> t.contains("json"));
                Intent document=new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType(json ? "*/*" : "image/*");
                try { startActivityForResult(document,CHOOSE_DOCUMENT); return true; }
                catch(RuntimeException failure) { selectedImage=null;cb.onReceiveValue(null);return true; }
            }
        });
        web.getSettings().setAllowContentAccess(true);
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if (!request.isForMainFrame()) return true;
                String address=request.getUrl().toString();
                if (address.equals(origin+"/local-roaming?lang=en") || address.equals(origin+"/local-roaming?lang=de")) {
                    // This route only opens the native, consent-gated menu. It is never loaded by the WebView.
                    if (view==web && dashboardPage(view) && request.hasGesture() && "GET".equals(request.getMethod())) {
                        interfaceLanguage=request.getUrl().getQueryParameter("lang");
                        roamingOptions();
                    }
                    return true;
                }
                if (address.equals(origin+"/local-screen-permission")) {
                    if (view==web && dashboardPage(view) && request.hasGesture() && "GET".equals(request.getMethod())) {
                        android.media.projection.MediaProjectionManager manager=getSystemService(android.media.projection.MediaProjectionManager.class);
                        if (manager!=null) {
                            try {
                                Intent capture=Build.VERSION.SDK_INT>=34
                                    ? manager.createScreenCaptureIntent(android.media.projection.MediaProjectionConfig.createConfigForDefaultDisplay())
                                    : manager.createScreenCaptureIntent();
                                startActivityForResult(capture,CHOOSE_SCREEN_CAPTURE);
                            } catch (RuntimeException unavailable) {
                                notice(Language.text("Android screen sampling is unavailable.","Android-Bildschirmaufnahme ist nicht verfügbar."));
                            }
                        }
                    }
                    return true;
                }
                if (address.equals(origin+"/local-install")) { install(ep); return true; }
                if (address.equals("https://github.com/DakotaWolfi/Digital-Familiar") ||
                    address.equals("https://github.com/DakotaWolfi/Digital-Familiar/releases") ||
                    address.equals("https://github.com/DakotaWolfi/Digital-Familiar/issues")) {
                    try { startActivity(new Intent(Intent.ACTION_VIEW,request.getUrl())); }
                    catch (android.content.ActivityNotFoundException e) { notice(Language.text("No browser can open the project page.","Kein Browser kann die Projektseite öffnen.")); }
                    return true;
                }
                return !address.startsWith(origin + "/");
            }
            @Override public void onPageFinished(WebView view, String url) {
                if (view==web) refreshRoamingStatus();
            }
            @Override public void onReceivedError(WebView view, WebResourceRequest r, WebResourceError e) {
                if (!closed && r.isForMainFrame() && view == web) {
                    setContentView(status); web=null; view.destroy(); retry();
                }
            }
        });
        web.addOnLayoutChangeListener((view,left,top,right,bottom,oldLeft,oldTop,oldRight,oldBottom)->{
            if (view==web && (right-left!=oldRight-oldLeft || bottom-top!=oldBottom-oldTop)) {
                refreshRoamingStatus();
            }
        });
        FrameLayout dashboard=new FrameLayout(this);
        dashboard.addView(web);
        if (Build.VERSION.SDK_INT>=35) dashboard.setOnApplyWindowInsetsListener((view,insets)->{
            android.graphics.Insets bars=insets.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout());
            view.setPadding(bars.left,bars.top,bars.right,bars.bottom);
            return insets;
        });
        setContentView(dashboard);
        web.loadUrl(origin + "/#key=" + ep.optString("Token"));
    }
    private boolean dashboardPage(WebView view) {
        String url=view.getUrl();
        return dashboardOrigin!=null && url!=null && url.startsWith(dashboardOrigin+"/") && "/".equals(Uri.parse(url).getEncodedPath());
    }
    private void refreshRoamingStatus() {
        if (closed || web==null || !dashboardPage(web)) return;
        String state=RoamingService.running && Settings.canDrawOverlays(this)
            ? (RoamingService.hidden ? "hidden" : "active") : "stopped";
        web.evaluateJavascript("document.documentElement.dataset.roaming="+JSONObject.quote(state)
            +";window.dispatchEvent(new Event('familiar-roaming'));",null);
    }
    private String roamText(String en,String de) {
        return interfaceLanguage.isEmpty()?Language.text(en,de):Language.german(interfaceLanguage)?de:en;
    }
    private void roamingOptions() {
        String title=roamText("Pocket companions","Begleiter unterwegs");
        if (RoamingService.running && Settings.canDrawOverlays(this)) {
            String[] options={
                RoamingService.hidden?roamText("Show companions","Gefährten einblenden"):roamText("Hide companions","Gefährten ausblenden"),
                roamText("Companion size","Grösse der Gefährten"),
                roamText("Stop roaming","Freilauf beenden")};
            new AlertDialog.Builder(this).setTitle(title).setItems(options,(dialog,which)->{
                if (which==0) startService(new Intent(this,RoamingService.class).setAction(RoamingService.TOGGLE));
                else if (which==1) companionSize();
                else stopService(new Intent(this,RoamingService.class));
            }).setNegativeButton(android.R.string.cancel,null).show();
            return;
        }
        boolean allowed=Settings.canDrawOverlays(this);
        new AlertDialog.Builder(this).setTitle(title)
            .setMessage(roamText("Let your companions roam in small windows above other apps. Start only when you want them there. You can hide them or stop roaming here or from the notification.",
                    "Lass deine Gefährten in kleinen Fenstern über anderen Apps umherlaufen. Starte den Freilauf nur bei Bedarf. Hier und in der Benachrichtigung kannst du sie ausblenden oder den Freilauf beenden."))
            .setNegativeButton(android.R.string.cancel,null)
            .setNeutralButton(roamText("Companion size","Grösse der Gefährten"),(d,w)->companionSize())
            .setPositiveButton(allowed?roamText("Start roaming","Freilauf starten"):roamText("Open overlay settings","Einblendungseinstellungen öffnen"),(dialog,which)->{
                if (!Settings.canDrawOverlays(this)) {
                    try {
                        // Keep the system permission screens out of the app's launcher task.
                        startActivity(new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION,Uri.parse("package:"+getPackageName()))
                            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));
                        notice(roamText("Allow display over other apps, then return and choose Start roaming.",
                            "Erlaube die Anzeige über anderen Apps. Komm dann zurück und wähle Freilauf starten."));
                    } catch (RuntimeException unavailable) {
                        notice(roamText("Overlay settings are unavailable on this device.","Einblendungseinstellungen sind auf diesem Gerät nicht verfügbar."));
                    }
                } else {
                    try {startForegroundService(new Intent(this,RoamingService.class).setAction(RoamingService.START));}
                    catch (RuntimeException unavailable) {
                        notice(roamText("Android could not start roaming. The habitat is still available.","Android konnte den Freilauf nicht starten. Das Habitat ist weiterhin verfügbar."));
                    }
                }
            }).show();
    }
    private void companionSize() {
        android.content.SharedPreferences prefs=getSharedPreferences("roaming",MODE_PRIVATE);
        String[] sizes={roamText("Standard","Standard"),roamText("Large","Gross")};
        new AlertDialog.Builder(this).setTitle(roamText("Companion size","Grösse der Gefährten"))
            .setSingleChoiceItems(sizes,prefs.getBoolean("large",false)?1:0,(dialog,chosen)->{
                prefs.edit().putBoolean("large",chosen==1).apply();
                if (RoamingService.running) startService(new Intent(this,RoamingService.class).setAction(RoamingService.REFRESH));
                dialog.dismiss();
            }).setNegativeButton(android.R.string.cancel,null).show();
    }
    private void notice(String message) { Toast.makeText(this,message,Toast.LENGTH_LONG).show(); }
    @SuppressWarnings("deprecation")
    private Signature[] signers(PackageInfo info) {
        return Build.VERSION.SDK_INT>=28 ? info.signingInfo.getApkContentsSigners() : info.signatures;
    }
    @SuppressWarnings("deprecation")
    private void install(JSONObject endpoint) {
        if (!getPackageManager().canRequestPackageInstalls()) {
            notice(Language.text("Allow installs from Digital Familiar, then choose Install again.","Erlaube die Installation aus Digital Familiar und wähle erneut Installieren."));
            try { startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,Uri.parse("package:"+getPackageName()))); }
            catch (android.content.ActivityNotFoundException e) { notice(Language.text("Installation from this app is restricted.","Die Installation aus dieser App ist eingeschränkt.")); }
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
                    handler.post(() -> notice(Language.text("Android certificate differs. Leave this app installed and follow the release migration instructions.","Das Android-Zertifikat ist anders. Lass diese App installiert und folge der Migrationsanleitung.")));
                    return;
                }
                HostService.request(endpoint,"update-android-prepare","install");
                handler.post(() -> {
                    stopService(new Intent(this,RoamingService.class));
                    Uri uri=Uri.parse("content://"+getPackageName()+".updates/verified.apk");
                    Intent i=new Intent(Intent.ACTION_INSTALL_PACKAGE).setData(uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                    i.setClipData(ClipData.newRawUri("Verified package",uri));
                    i.putExtra(Intent.EXTRA_RETURN_RESULT,true);
                    try { startActivityForResult(i,41); }
                    catch (RuntimeException e) { cancelInstall(); notice(Language.text("Android could not open the package installer.","Android konnte das Installationsprogramm nicht öffnen.")); }
                });
            } catch (Exception e) { handler.post(() -> notice(Language.text("Install blocked. Check About and settle any pending handovers first.","Installation blockiert. Prüfe die App-Informationen und schliesse laufende Übertragungen ab."))); }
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
        if(code==CHOOSE_SCREEN_CAPTURE && result==RESULT_OK && data!=null) {
            try {
                startForegroundService(new Intent(this,ScreenCaptureService.class).putExtra("consent",data));
                notice(Language.text("Open another app with your roaming familiar to collect colours.","Öffne mit deinem frei laufenden Gefährten eine andere App, um Farben zu sammeln."));
            } catch (RuntimeException unavailable) {
                notice(Language.text("Android could not start screen sampling.","Android konnte die Bildschirmaufnahme nicht starten."));
            }
        }
        if(code==41 && result!=RESULT_OK) cancelInstall();
        if(code==SAVE_PRIVATE_DOCUMENT) {
            byte[] dataToSave=pendingExport;
            pendingExport=null;
            if(result==RESULT_OK && dataToSave!=null && data!=null && data.getData()!=null && "content".equals(data.getData().getScheme())) {
                Uri document=data.getData();
                probe.execute(() -> {
                    try(OutputStream out=getContentResolver().openOutputStream(document,"wt")) {
                        if(out==null) throw new java.io.IOException("provider rejected output");
                        out.write(dataToSave);
                        handler.post(() -> notice(Language.text("Private document saved.","Privates Dokument gespeichert.")));
                    } catch(Exception e) {
                        handler.post(() -> notice(Language.text("Could not save the document.","Das Dokument konnte nicht gespeichert werden.")));
                    }
                });
            }
        }
        if(code==CHOOSE_DOCUMENT && selectedImage!=null) {
            selectedImage.onReceiveValue(result==RESULT_OK && data!=null && data.getData()!=null && "content".equals(data.getData().getScheme()) ?
                new Uri[]{data.getData()} : null);
            selectedImage=null;
        }
    }
    private void retry() {
        if (closed) return;
        if (++tries > 32) {
            status.setText(Language.text("Host unavailable. Tap to restart the foreground host and reconnect.","Host nicht erreichbar. Tippe hier, um ihn neu zu starten und dich zu verbinden."));
            status.setOnClickListener(v -> {
                tries=0; status.setOnClickListener(null);
                startForegroundService(new Intent(this, HostService.class)); connect();
            });
        } else handler.postDelayed(this::connect, 600);
    }
    @Override public void onDestroy() {
        closed=true; handler.removeCallbacksAndMessages(null); probe.shutdownNow();
        if (selectedImage!=null) {selectedImage.onReceiveValue(null);selectedImage=null;}
        pendingExport=null;
        if (web!=null) { setContentView(status); web.removeJavascriptInterface("FamiliarPrivateDocuments"); web.destroy(); }
        super.onDestroy();
    }
}
