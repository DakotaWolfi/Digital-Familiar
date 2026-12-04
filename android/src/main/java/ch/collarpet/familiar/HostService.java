package ch.collarpet.familiar;

import android.app.*;
import android.content.*;
import android.net.wifi.WifiManager;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import org.json.JSONArray;
import android.os.*;
import android.util.AtomicFile;
import org.json.JSONObject;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.security.KeyStore;
import java.security.cert.X509Certificate;
import java.util.Base64;
import java.util.Enumeration;
import java.util.concurrent.*;

public final class HostService extends Service {
    private final ScheduledExecutorService worker = Executors.newSingleThreadScheduledExecutor();
    private java.lang.Process child;
    private WifiManager.MulticastLock discovery;
    private ConnectivityManager connectivity;
    private ConnectivityManager.NetworkCallback callback;
    private String availableUpdate="";
    private long checkedUpdates;

    private void sampleNetwork() {
        try {
            Network active = connectivity.getActiveNetwork();
            // A Wi-Fi LAN can remain useful while cellular supplies the default internet route.
            for (Network net : connectivity.getAllNetworks()) {
                NetworkCapabilities c = connectivity.getNetworkCapabilities(net);
                if (c != null && c.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) { active = net; break; }
            }
            LinkProperties links = active == null ? null : connectivity.getLinkProperties(active);
            JSONObject sample = new JSONObject();
            JSONArray addresses = new JSONArray();
            if (links != null) {
                sample.put("Interface", links.getInterfaceName());
                for (LinkAddress address : links.getLinkAddresses()) addresses.put(address.getAddress().getHostAddress());
            }
            sample.put("At", System.currentTimeMillis()/1000);
            sample.put("Addresses", addresses);
            sample.put("Multicast", discovery != null && discovery.isHeld());
            writeSample("network.json", sample);
        } catch (Exception e) { android.util.Log.w("DigitalFamiliar", "LAN address update unavailable"); }
    }
    private void networkChanged() { if (!worker.isShutdown()) worker.execute(this::sampleNetwork); }
    private int wirePort() {
        if (getPackageName().equals("ch.collarpet.familiar.living.hotfix")) return 47444;
        if (!getPackageName().equals("ch.collarpet.familiar")) {
            try { getPackageManager().getApplicationInfo("ch.collarpet.familiar", 0); return 47442; }
            catch (android.content.pm.PackageManager.NameNotFoundException ignored) {}
        }
        return 47440;
    }
    private void configureSystemTrust(ProcessBuilder process) {
        try {
            // AndroidCAStore tracks Conscrypt's active system trust, including
            // the updatable store used on current Android versions.
            KeyStore store = KeyStore.getInstance("AndroidCAStore");
            store.load(null);
            File directory = new File(state(this), "system-trust");
            Files.createDirectories(directory.toPath());
            AtomicFile bundle = new AtomicFile(new File(directory, "roots.pem"));
            FileOutputStream out = bundle.startWrite();
            try {
                int count = 0;
                Base64.Encoder pem = Base64.getMimeEncoder(64, new byte[]{'\n'});
                for (Enumeration<String> names = store.aliases(); names.hasMoreElements();) {
                    String alias = names.nextElement();
                    if (!alias.startsWith("system:")) continue;
                    java.security.cert.Certificate cert = store.getCertificate(alias);
                    if (!(cert instanceof X509Certificate)) continue;
                    out.write("-----BEGIN CERTIFICATE-----\n".getBytes(StandardCharsets.US_ASCII));
                    out.write(pem.encode(cert.getEncoded()));
                    out.write("\n-----END CERTIFICATE-----\n".getBytes(StandardCharsets.US_ASCII));
                    count++;
                }
                if (count == 0) throw new IOException("Android system trust store is empty");
                bundle.finishWrite(out);
            } catch (Exception failure) {
                bundle.failWrite(out);
                throw failure;
            }
            process.environment().put("SSL_CERT_FILE", bundle.getBaseFile().getAbsolutePath());
            process.environment().put("SSL_CERT_DIR", directory.getAbsolutePath());
        } catch (Exception unavailable) {
            // Still start local hosting. Go can try its built-in system paths.
            android.util.Log.w("DigitalFamiliar", "Could not load Android system trust anchors");
        }
    }

    private void writeSample(String name, JSONObject data) throws Exception {
        AtomicFile file = new AtomicFile(new File(state(this), name));
        FileOutputStream out = file.startWrite();
        try { out.write(data.toString().getBytes(StandardCharsets.UTF_8)); file.finishWrite(out); }
        catch (IOException e) {file.failWrite(out);throw e;}
    }

    static File state(Context context) { return new File(context.getFilesDir(), "host"); }

    static JSONObject endpoint(Context context) throws Exception {
        JSONObject ep = new JSONObject(new String(Files.readAllBytes(new File(state(context), "control.json").toPath()), StandardCharsets.UTF_8));
        URL url = new URL(ep.getString("URL"));
        if (!url.getProtocol().equals("http") || !url.getHost().equals("127.0.0.1")) throw new IOException("Invalid local endpoint");
        return ep;
    }

    static JSONObject request(JSONObject ep, String action, String value) throws Exception {
        return request(ep,new JSONObject().put("Action",action).put("Value",value));
    }

    static JSONObject request(JSONObject ep, JSONObject command) throws Exception {
        HttpURLConnection c = (HttpURLConnection)new URL(ep.getString("URL") + "/local").openConnection();
        try {
            c.setRequestMethod("POST"); c.setInstanceFollowRedirects(false); c.setDoOutput(true);
            c.setConnectTimeout(1000); c.setReadTimeout(2500);
            c.setRequestProperty("Authorization", "Bearer " + ep.getString("Token"));
            c.setRequestProperty("Content-Type", "application/json");
            try (OutputStream o=c.getOutputStream()) { o.write(command.toString().getBytes(StandardCharsets.UTF_8)); }
            if(c.getResponseCode()!=200) throw new IOException("Local host request failed");
            try (BufferedReader in=new BufferedReader(new InputStreamReader(c.getInputStream(),StandardCharsets.UTF_8))) {
                StringBuilder body = new StringBuilder();
                String line;
                while((line=in.readLine())!=null) body.append(line);
                JSONObject envelope=new JSONObject(body.toString());
                if (!envelope.optString("Error").isEmpty()) throw new IOException("Local host rejected the action");
                JSONObject data=envelope.optJSONObject("Data");
                return data==null ? new JSONObject() : data;
            }
        } finally { c.disconnect(); }
    }
    private Notification notification(JSONObject status) {
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), PendingIntent.FLAG_IMMUTABLE);
        Notification.Builder n = new Notification.Builder(this, "residence").setSmallIcon(android.R.drawable.ic_menu_myplaces)
            .setContentTitle(getApplicationInfo().loadLabel(getPackageManager())).setContentIntent(open).setOngoing(true).setOnlyAlertOnce(true);
        if (status == null) return n.setContentText(Language.text("Starting the local residence…","Der lokale Aufenthaltsort wird gestartet …")).build();
        boolean paused = status.optBoolean("Draining");
        String action = paused ? "resume" : "pause";
        PendingIntent change = PendingIntent.getService(this, paused ? 2 : 1, new Intent(this,HostService.class).setAction(action), PendingIntent.FLAG_IMMUTABLE);
        n.addAction(android.R.drawable.ic_menu_manage, paused ? "Resume arrivals" : "Pause arrivals", change);
        if (!availableUpdate.isEmpty()) n.setSubText("Update "+availableUpdate+" available");
        if(Language.german(status.optString("Language"))) return n.setContentText(status.optInt("Current")+" Gefährten · "+(paused ? "Aufnahme pausiert" : status.optInt("Available")+" freie Plätze")).build();
        return n.setContentText(status.optInt("Current")+" resident(s) · "+(paused ? "arrivals paused" : status.optInt("Available")+" available slot(s)")).build();
    }
    private void samplePower() throws Exception {
        Intent b = registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
        if (b == null) return;
        int scale = b.getIntExtra(BatteryManager.EXTRA_SCALE, -1), level = b.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
        JSONObject p = new JSONObject();
        p.put("Percent", scale > 0 && level >= 0 ? 100 * level / scale : -1);
        p.put("Charging", b.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) != 0);
        p.put("At", System.currentTimeMillis() / 1000);
        ActivityManager.MemoryInfo m = new ActivityManager.MemoryInfo();
        ((ActivityManager)getSystemService(ACTIVITY_SERVICE)).getMemoryInfo(m);
        p.put("AvailableMiB", m.availMem / 1048576L); p.put("TotalMiB", m.totalMem / 1048576L);
        p.put("CPU", Build.HARDWARE);
        writeSample("power.json", p);
    }

    @Override public void onCreate() {
        super.onCreate();
        NotificationManager n = getSystemService(NotificationManager.class);
        n.createNotificationChannel(new NotificationChannel("residence", Language.text("Familiar residence","Aufenthaltsort der Gefährten"), NotificationManager.IMPORTANCE_LOW));
        startForeground(31, notification(null));
        WifiManager wifi = (WifiManager)getApplicationContext().getSystemService(WIFI_SERVICE);
        try {
            if (wifi != null) { discovery = wifi.createMulticastLock("familiar-discovery"); discovery.setReferenceCounted(false); discovery.acquire(); }
        } catch (SecurityException e) { android.util.Log.w("DigitalFamiliar","Multicast lock unavailable; direct pairing available"); }
        state(this).mkdirs();
        connectivity = (ConnectivityManager)getSystemService(CONNECTIVITY_SERVICE);
        callback = new ConnectivityManager.NetworkCallback() {
            @Override public void onAvailable(Network n) { networkChanged(); }
            @Override public void onLinkPropertiesChanged(Network n, LinkProperties l) { networkChanged(); }
            @Override public void onLost(Network n) { networkChanged(); }
        };
        connectivity.registerDefaultNetworkCallback(callback);
        worker.scheduleWithFixedDelay(() -> {
            try {
                try { samplePower(); } catch (Exception ignored) { android.util.Log.w("DigitalFamiliar","Power sample unavailable"); }
                sampleNetwork();
                JSONObject live = null;
                try { live=request(endpoint(this),"status",""); } catch (Exception unavailable) { /* supervisor retries */ }
                if (live != null) {
                    if (SystemClock.elapsedRealtime()-checkedUpdates>30000) {
                        checkedUpdates=SystemClock.elapsedRealtime();
                        try {
                            JSONObject updates=request(endpoint(this),"update-status","");
                            JSONObject latest=updates.optJSONObject("Latest"), preferences=updates.optJSONObject("Preferences");
                            availableUpdate=latest!=null && preferences!=null && preferences.optBoolean("Notify") ? latest.optString("Version") : "";
                        } catch (Exception ignored) {}
                    }
                    getSystemService(NotificationManager.class).notify(31, notification(live));
                } else if (child == null || !child.isAlive()) {
                    File exe = new File(getApplicationInfo().nativeLibraryDir, "libfamiliar.so");
                    ProcessBuilder builder = new ProcessBuilder(exe.getAbsolutePath(), "--dir", state(this).getAbsolutePath(), "serve", "--listen", ":" + wirePort());
                    builder.environment().put("HOME", getFilesDir().getAbsolutePath());
                    if (getSystemService(android.media.projection.MediaProjectionManager.class)!=null)
                        builder.environment().put("FAMILIAR_ANDROID_SCREEN_CAPTURE", "1");
                    configureSystemTrust(builder);
                    builder.redirectErrorStream(true);
                    builder.redirectOutput(new File(state(this), "startup.log"));
                    child = builder.start();
                }
            } catch (Exception e) { android.util.Log.e("DigitalFamiliar", "Host service", e); }
        }, 0, 4, TimeUnit.SECONDS);
    }
    @Override public int onStartCommand(Intent intent, int flags, int id) {
        String action=intent==null ? null : intent.getAction();
        if ("pause".equals(action) || "resume".equals(action)) worker.execute(() -> {
            try {
                JSONObject ep=endpoint(this);
                request(ep, "pause".equals(action) ? "evacuate" : "resume","pause".equals(action) ? "persist" : "");
                getSystemService(NotificationManager.class).notify(31,notification(request(ep,"status","")));
            } catch(Exception e) { android.util.Log.w("DigitalFamiliar","Hosting control unavailable"); }
        });
        return START_STICKY;
    }
    @Override public IBinder onBind(Intent intent) { return null; }
    @Override public void onDestroy() {
        if (connectivity!=null && callback!=null) connectivity.unregisterNetworkCallback(callback);
        worker.shutdownNow();
        if (discovery != null && discovery.isHeld()) discovery.release();
        if (child != null) child.destroy();
        super.onDestroy();
    }
}
