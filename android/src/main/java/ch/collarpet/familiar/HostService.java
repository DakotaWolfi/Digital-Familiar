package ch.collarpet.familiar;

import android.app.*;
import android.content.*;
import android.net.wifi.WifiManager;
import android.os.*;
import android.util.AtomicFile;
import org.json.JSONObject;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.concurrent.*;

public final class HostService extends Service {
    private final ScheduledExecutorService worker = Executors.newSingleThreadScheduledExecutor();
    private java.lang.Process child;
    private WifiManager.MulticastLock discovery;

    static File state(Context context) { return new File(context.getFilesDir(), "host"); }

    static JSONObject endpoint(Context context) throws Exception {
        JSONObject ep = new JSONObject(new String(Files.readAllBytes(new File(state(context), "control.json").toPath()), StandardCharsets.UTF_8));
        URL url = new URL(ep.getString("URL"));
        if (!url.getProtocol().equals("http") || !url.getHost().equals("127.0.0.1")) throw new IOException("Invalid local endpoint");
        return ep;
    }

    private boolean responding() {
        HttpURLConnection c = null;
        try {
            JSONObject ep = endpoint(this);
            c = (HttpURLConnection)new URL(ep.getString("URL") + "/local").openConnection();
            c.setRequestMethod("POST"); c.setInstanceFollowRedirects(false); c.setDoOutput(true);
            c.setConnectTimeout(700); c.setReadTimeout(1000);
            c.setRequestProperty("Authorization", "Bearer " + ep.getString("Token"));
            try (OutputStream o = c.getOutputStream()) { o.write("{\"Action\":\"status\"}".getBytes(StandardCharsets.UTF_8)); }
            return c.getResponseCode() == 200;
        } catch (Exception e) { return false; }
        finally { if (c != null) c.disconnect(); }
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
        AtomicFile file = new AtomicFile(new File(state(this), "power.json"));
        FileOutputStream out = file.startWrite();
        try { out.write(p.toString().getBytes(StandardCharsets.UTF_8)); file.finishWrite(out); }
        catch (IOException e) { file.failWrite(out); throw e; }
    }

    @Override public void onCreate() {
        super.onCreate();
        NotificationManager n = getSystemService(NotificationManager.class);
        n.createNotificationChannel(new NotificationChannel("residence", "Familiar residence", NotificationManager.IMPORTANCE_LOW));
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), PendingIntent.FLAG_IMMUTABLE);
        startForeground(31, new Notification.Builder(this, "residence").setSmallIcon(android.R.drawable.ic_menu_myplaces)
            .setContentTitle("Digital Familiar is running").setContentText("Open residents and Return Home").setContentIntent(open).setOngoing(true).build());
        WifiManager wifi = (WifiManager)getApplicationContext().getSystemService(WIFI_SERVICE);
        if (wifi != null) { discovery = wifi.createMulticastLock("familiar-discovery"); discovery.setReferenceCounted(false); discovery.acquire(); }
        state(this).mkdirs();
        worker.scheduleWithFixedDelay(() -> {
            try {
                samplePower();
                if ((child == null || !child.isAlive()) && !responding()) {
                    File exe = new File(getApplicationInfo().nativeLibraryDir, "libfamiliar.so");
                    ProcessBuilder builder = new ProcessBuilder(exe.getAbsolutePath(), "--dir", state(this).getAbsolutePath(), "serve", "--role", "portable");
                    builder.environment().put("HOME", getFilesDir().getAbsolutePath());
                    builder.redirectErrorStream(true);
                    builder.redirectOutput(new File(state(this), "startup.log"));
                    child = builder.start();
                }
            } catch (Exception e) { android.util.Log.e("DigitalFamiliar", "Host service", e); }
        }, 0, 10, TimeUnit.SECONDS);
    }
    @Override public int onStartCommand(Intent intent, int flags, int id) { return START_STICKY; }
    @Override public IBinder onBind(Intent intent) { return null; }
    @Override public void onDestroy() {
        worker.shutdownNow();
        if (discovery != null && discovery.isHeld()) discovery.release();
        if (child != null) child.destroy();
        super.onDestroy();
    }
}
