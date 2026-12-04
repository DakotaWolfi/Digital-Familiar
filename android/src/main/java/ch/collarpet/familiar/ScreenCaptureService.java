package ch.collarpet.familiar;

import android.app.Activity;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.graphics.PixelFormat;
import android.graphics.Point;
import android.graphics.Rect;
import android.hardware.display.DisplayManager;
import android.hardware.display.VirtualDisplay;
import android.media.Image;
import android.media.ImageReader;
import android.media.projection.MediaProjection;
import android.media.projection.MediaProjectionManager;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.view.Display;
import java.nio.ByteBuffer;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONArray;
import org.json.JSONObject;

public final class ScreenCaptureService extends Service {
    private static final String CHANNEL="screen-colours";
    private static final int NOTIFICATION=33;
    private static final char[] HEX="0123456789abcdef".toCharArray();
    private static final int[][] OFFSETS={{1,0},{-1,0},{0,1},{0,-1},{2,2},{-2,2},{2,-2},{-2,-2}};
    private final Handler main=new Handler(Looper.getMainLooper());
    private final ExecutorService control=Executors.newSingleThreadExecutor();
    private MediaProjection projection;
    private VirtualDisplay display;
    private ImageReader reader;
    private int width,height,contentWidth,contentHeight;
    private boolean closed;

    @SuppressWarnings("deprecation")
    @Override public int onStartCommand(Intent intent,int flags,int startId) {
        if (intent==null || "stop".equals(intent.getAction())) {
            stopSelf();
            return START_NOT_STICKY;
        }
        if (projection!=null) return START_NOT_STICKY;
        Intent consent=Build.VERSION.SDK_INT>=33 ? intent.getParcelableExtra("consent",Intent.class) : intent.getParcelableExtra("consent");
        if (consent==null) {stopSelf();return START_NOT_STICKY;}
        NotificationManager notices=getSystemService(NotificationManager.class);
        notices.createNotificationChannel(new NotificationChannel(CHANNEL,Language.text("Screen colours","Bildschirmfarben"),NotificationManager.IMPORTANCE_LOW));
        PendingIntent stop=PendingIntent.getService(this,NOTIFICATION,new Intent(this,ScreenCaptureService.class).setAction("stop"),PendingIntent.FLAG_IMMUTABLE);
        Notification notification=new Notification.Builder(this,CHANNEL)
            .setSmallIcon(android.R.drawable.ic_menu_gallery).setContentTitle(Language.text("Familiar screen colours","Bildschirmfarben für Gefährten"))
            .setContentText(Language.text("Small screen patches can be collected locally.","Kleine Bildschirmbereiche können lokal gesammelt werden."))
            .setOngoing(true).addAction(android.R.drawable.ic_menu_close_clear_cancel,Language.text("Stop","Beenden"),stop).build();
        try {
            if (Build.VERSION.SDK_INT>=29)
                startForeground(NOTIFICATION,notification,ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION);
            else startForeground(NOTIFICATION,notification);
            projection=getSystemService(MediaProjectionManager.class).getMediaProjection(Activity.RESULT_OK,consent);
            projection.registerCallback(new MediaProjection.Callback() {
                @Override public void onStop() {stopSelf();}
                @Override public void onCapturedContentResize(int w,int h) {contentWidth=w;contentHeight=h;}
            },main);
            Point size=screenSize();
            width=size.x;height=size.y;
            display=projection.createVirtualDisplay("Familiar screen colours",width,height,density(),
                DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR,null,null,main);
            if (display==null) stopSelf();
            else main.post(poll);
        } catch (RuntimeException unavailable) {stopSelf();}
        return START_NOT_STICKY;
    }

    @SuppressWarnings("deprecation")
    private Point screenSize() {
        Point size=new Point();
        getSystemService(DisplayManager.class).getDisplay(Display.DEFAULT_DISPLAY).getRealSize(size);
        return size;
    }
    private int density() {return getResources().getDisplayMetrics().densityDpi;}

    private final Runnable poll=new Runnable() {
        @Override public void run() {
            if (closed) return;
            control.execute(()->{
                try {
                    JSONObject ep=HostService.endpoint(ScreenCaptureService.this);
                    JSONObject request=HostService.request(ep,new JSONObject().put("Action","local-screen-sample")
                        .put("Value","request").put("Reserve",true));
                    main.post(()->{
                        if (closed) return;
                        if (!request.optBoolean("Allowed")) {stopSelf();return;}
                        String token=request.optString("Token"), id=request.optString("Resident");
                        if (token.isEmpty()) main.postDelayed(this,1300);
                        else sample(ep,id,token);
                    });
                } catch (Exception unavailable) {main.postDelayed(this,1500);}
            });
        }
    };

    private void sample(JSONObject ep,String id,String token) {
        RoamingService.SampleGeometry geometry=RoamingService.sampleGeometry(id);
        if (geometry==null) {submit(ep,id,token,new JSONArray());return;}
        Point size=screenSize();
        if (size.x!=width || size.y!=height) {
            width=size.x;height=size.y;
            display.resize(width,height,density());
        }
        // Before API 34, projection targets the default display and Android
        // does not emit the captured-content resize callback.
        if (Build.VERSION.SDK_INT<34) {
            contentWidth=width;
            contentHeight=height;
        }
        try {
            final ImageReader capture=ImageReader.newInstance(width,height,PixelFormat.RGBA_8888,2);
            reader=capture;
            capture.setOnImageAvailableListener(source->{
                if (closed || reader!=source) return;
                JSONArray samples=new JSONArray();
                try (Image frame=source.acquireLatestImage()) {
                    if (frame==null) return;
                    RoamingService.SampleGeometry current=RoamingService.sampleGeometry(id);
                    if (current!=null && frame.getWidth()==contentWidth && frame.getHeight()==contentHeight)
                        samples=extract(frame,current,geometry);
                } catch (RuntimeException unavailable) { /* fallback is procedural */ }
                closeSurface();
                submit(ep,id,token,samples);
            },main);
            display.setSurface(capture.getSurface());
            main.postDelayed(()->{
                if (reader!=capture) return;
                closeSurface();
                submit(ep,id,token,new JSONArray());
            },950);
        } catch (RuntimeException unavailable) {
            closeSurface();
            submit(ep,id,token,new JSONArray());
        }
    }

    private JSONArray extract(Image frame,RoamingService.SampleGeometry geometry,RoamingService.SampleGeometry earlier) {
        JSONArray result=new JSONArray();
        Rect area=new Rect(geometry.area);
        if (!area.intersect(0,0,frame.getWidth(),frame.getHeight()) || area.width()<8 || area.height()<8) return result;
        Image.Plane plane=frame.getPlanes()[0];
        ByteBuffer buffer=plane.getBuffer();
        int stride=plane.getRowStride(), pixel=plane.getPixelStride();
        if (pixel<4) return result;
        int reach=Math.round(82*getResources().getDisplayMetrics().density);
        for (int[] offset:OFFSETS) {
            int x=Math.max(area.left,Math.min(area.right-8,geometry.x+reach*offset[0]-4));
            int y=Math.max(area.top,Math.min(area.bottom-8,geometry.y+reach*offset[1]-4));
            Rect tile=new Rect(x,y,x+8,y+8);
            boolean clear=true;
            for (Rect overlay:geometry.exclusions) if (Rect.intersects(overlay,tile)) {clear=false;break;}
            if (clear) for (Rect overlay:earlier.exclusions) if (Rect.intersects(overlay,tile)) {clear=false;break;}
            if (!clear || (y+7)*stride+(x+7)*pixel+2>=buffer.limit()) continue;
            StringBuilder rgb=new StringBuilder(384);
            boolean nonzero=false;
            for (int row=0;row<8;row++) for (int col=0;col<8;col++) {
                int at=(y+row)*stride+(x+col)*pixel;
                for (int c=0;c<3;c++) {
                    int b=buffer.get(at+c)&255;
                    nonzero|=b!=0;
                    rgb.append(HEX[b>>4]).append(HEX[b&15]);
                }
            }
            if (nonzero) result.put(rgb.toString());
        }
        return result;
    }

    private void submit(JSONObject ep,String id,String token,JSONArray patches) {
        if (closed) return;
        control.execute(()->{
            try {
                HostService.request(ep,new JSONObject().put("Action","local-screen-sample").put("Value","sample")
                    .put("ID",id).put("Other",token).put("Text",patches.toString()));
            } catch (Exception unavailable) { /* the request expires locally */ }
            main.postDelayed(poll,1300);
        });
    }

    private void closeSurface() {
        try {
            if (display!=null) display.setSurface(null);
        } catch (RuntimeException revoked) {
            // Projection can be revoked while an image is arriving.
        } finally {
            if (reader!=null) {reader.close();reader=null;}
        }
    }

    @Override public void onDestroy() {
        closed=true;
        main.removeCallbacksAndMessages(null);
        closeSurface();
        if (display!=null) display.release();
        if (projection!=null) projection.stop();
        control.shutdown();
        stopForeground(STOP_FOREGROUND_REMOVE);
        super.onDestroy();
    }

    @Override public IBinder onBind(Intent intent) {return null;}
}
