package ch.collarpet.familiar;

import android.app.AppOpsManager;
import android.app.KeyguardManager;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.res.Configuration;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Insets;
import android.graphics.Paint;
import android.graphics.PixelFormat;
import android.graphics.Point;
import android.graphics.Rect;
import android.hardware.display.DisplayManager;
import android.view.Display;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.os.SystemClock;
import android.provider.Settings;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewConfiguration;
import android.view.WindowInsets;
import android.view.WindowManager;
import org.json.JSONArray;
import org.json.JSONObject;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class RoamingService extends Service {
    static final String START="ch.collarpet.familiar.roaming.START";
    static final String STOP="ch.collarpet.familiar.roaming.STOP";
    static final String TOGGLE="ch.collarpet.familiar.roaming.TOGGLE";
    static final String REFRESH="ch.collarpet.familiar.roaming.REFRESH";
    private static final String CHANNEL="pocket-companions";
    private static final int NOTICE=32;
    static volatile boolean running, hidden;
    // Both the service lifecycle and the resumed dashboard run on the main thread.
    static Runnable stateObserver;
    private static RoamingService instance;

    static final class SampleGeometry {
        final int x, y;
        final Rect area;
        final List<Rect> exclusions;
        SampleGeometry(int x, int y, Rect area, List<Rect> exclusions) {
            this.x=x;this.y=y;this.area=area;this.exclusions=exclusions;
        }
    }

    static SampleGeometry sampleGeometry(String id) {
        RoamingService service=instance;
        if (service==null || !running || service.suspended || hidden || MainActivity.dashboardVisible ||
            !service.power.isInteractive() || service.keyguard.isKeyguardLocked() || service.keyguard.isDeviceLocked()) return null;
        Sprite resident=service.sprites.get(id);
        if (resident==null || !resident.isAttachedToWindow() || resident.appearance==null || resident.appearance.guest) return null;
        List<Rect> exclusions=new ArrayList<>();
        for (Sprite sprite:service.sprites.values()) {
            if (!sprite.isAttachedToWindow()) continue;
            Rect rect=new Rect(sprite.layout.x,sprite.layout.y,sprite.layout.x+sprite.layout.width,sprite.layout.y+sprite.layout.height);
            rect.inset(-service.dp(20),-service.dp(20));
            exclusions.add(rect);
        }
        return new SampleGeometry(resident.layout.x+resident.layout.width/2,resident.layout.y+resident.layout.height/2,
            new Rect(service.bounds),exclusions);
    }
    private final Handler ui=new Handler(Looper.getMainLooper());
    private final ExecutorService worker=Executors.newSingleThreadExecutor();
    private final RoamingArt art=new RoamingArt();
    private final Map<String,Sprite> sprites=new LinkedHashMap<>();
    private WindowManager windows;
    private Context overlayContext;
    private PowerManager power;
    private KeyguardManager keyguard;
    private AppOpsManager appOps;
    private boolean registered;
    private boolean suspended=true;
    private boolean fetching;
    private boolean saver;
    private boolean steady;
    private String mode="eco";
    private String language="";
    private int generation;
    private long nextFetch;
    private long nextPolicyCheck;
    private Rect bounds=new Rect();

    private final AppOpsManager.OnOpChangedListener permissionChanged=(op,pkg)->ui.post(this::reconcile);
    private final BroadcastReceiver deviceState=new BroadcastReceiver() {
        @Override public void onReceive(Context context, Intent intent) { reconcile(); }
    };

    @Override public int onStartCommand(Intent intent, int flags, int id) {
        String action=intent==null?"":intent.getAction();
        if (STOP.equals(action) || !running && !START.equals(action)) {
            stopRoaming();
            return START_NOT_STICKY;
        }
        if (!running) {
            if (!Settings.canDrawOverlays(this)) { stopSelf(); return START_NOT_STICKY; }
            startSession();
        } else if (TOGGLE.equals(action)) {
            hidden=!hidden;
        }
        reconcile();
        notifyDashboard();
        return START_NOT_STICKY;
    }

    private static void notifyDashboard() {
        if (stateObserver!=null) stateObserver.run();
    }

    private void startSession() {
        Display display=getSystemService(DisplayManager.class).getDisplay(Display.DEFAULT_DISPLAY);
        Context onDisplay=createDisplayContext(display);
        overlayContext=Build.VERSION.SDK_INT>=30?onDisplay.createWindowContext(WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,null):onDisplay;
        windows=overlayContext.getSystemService(WindowManager.class);
        power=getSystemService(PowerManager.class);
        keyguard=getSystemService(KeyguardManager.class);
        appOps=getSystemService(AppOpsManager.class);
        running=true;
        instance=this;
        hidden=false;
        getSystemService(NotificationManager.class).createNotificationChannel(
            new NotificationChannel(CHANNEL,words("Pocket companions","Begleiter unterwegs"),NotificationManager.IMPORTANCE_LOW));
        startForeground(NOTICE,notification());
        IntentFilter states=new IntentFilter(Intent.ACTION_SCREEN_OFF);
        states.addAction(Intent.ACTION_SCREEN_ON);
        states.addAction(Intent.ACTION_USER_PRESENT);
        states.addAction(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED);
        if (Build.VERSION.SDK_INT>=33) registerReceiver(deviceState,states,Context.RECEIVER_NOT_EXPORTED);
        else registerReceiver(deviceState,states);
        registered=true;
        appOps.startWatchingMode(AppOpsManager.OPSTR_SYSTEM_ALERT_WINDOW,getPackageName(),permissionChanged);
    }

    private String words(String en,String de) {
        return language.isEmpty()?Language.text(en,de):Language.german(language)?de:en;
    }

    private Notification notification() {
        int f=PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT;
        PendingIntent open=PendingIntent.getActivity(this,32,
            new Intent(this,MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP|Intent.FLAG_ACTIVITY_SINGLE_TOP),f);
        PendingIntent toggle=PendingIntent.getService(this,33,new Intent(this,RoamingService.class).setAction(TOGGLE),f);
        PendingIntent stop=PendingIntent.getService(this,34,new Intent(this,RoamingService.class).setAction(STOP),f);
        return new Notification.Builder(this,CHANNEL).setSmallIcon(android.R.drawable.ic_menu_myplaces)
            .setContentTitle(words("Pocket companions","Begleiter unterwegs"))
            .setContentText(hidden?words("Companions hidden","Gefährten ausgeblendet"):words("Companion roaming is on","Freilauf ist aktiv"))
            .setContentIntent(open).setOngoing(true).setOnlyAlertOnce(true)
            .addAction(android.R.drawable.ic_menu_view,hidden?words("Show","Einblenden"):words("Hide","Ausblenden"),toggle)
            .addAction(android.R.drawable.ic_menu_close_clear_cancel,words("Stop roaming","Freilauf beenden"),stop).build();
    }

    private void reconcile() {
        if (!running) return;
        if (!Settings.canDrawOverlays(this)) { stopRoaming(); return; }
        boolean locked=keyguard.isKeyguardLocked() || keyguard.isDeviceLocked();
        boolean visible=RoamingPolicy.visible(true,power.isInteractive(),locked,hidden);
        saver=power.isPowerSaveMode();
        ui.removeCallbacks(frame);
        if (!visible) {
            suspended=true;
            generation++;
            clearSprites();
        } else {
            if (suspended) nextFetch=0;
            nextPolicyCheck=0;
            suspended=false;
            updateBounds();
            ui.post(frame);
        }
        getSystemService(NotificationManager.class).notify(NOTICE,notification());
    }

    @SuppressWarnings("deprecation")
    private void updateBounds() {
        if (Build.VERSION.SDK_INT>=30) {
            android.view.WindowMetrics metrics=windows.getMaximumWindowMetrics();
            Rect screen=metrics.getBounds();
            Insets inset=metrics.getWindowInsets().getInsetsIgnoringVisibility(
                WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout()|WindowInsets.Type.mandatorySystemGestures());
            bounds.set(inset.left,inset.top,screen.width()-inset.right,screen.height()-inset.bottom);
        } else {
            Point size=new Point();
            windows.getDefaultDisplay().getSize(size);
            int resource=getResources().getIdentifier("status_bar_height","dimen","android");
            bounds.set(0,resource==0?dp(24):getResources().getDimensionPixelSize(resource),size.x,size.y);
        }
    }

    private int dp(int value) { return Math.round(value*getResources().getDisplayMetrics().density); }
    private int spriteSize() {
        int preferred=getSharedPreferences("roaming",MODE_PRIVATE).getBoolean("large",false)?112:82;
        return Math.min(dp(preferred),Math.min(bounds.width(),bounds.height()));
    }

    @Override public void onConfigurationChanged(Configuration config) {
        super.onConfigurationChanged(config);
        if (!running) return;
        generation++;
        clearSprites();
        nextFetch=0;
        reconcile();
    }

    private final Runnable frame=new Runnable() {
        @Override public void run() {
            if (!running || suspended) return;
            long now=SystemClock.elapsedRealtime();
            if (now>=nextPolicyCheck) {
                nextPolicyCheck=now+500;
                if (!Settings.canDrawOverlays(RoamingService.this) || !power.isInteractive() ||
                        keyguard.isKeyguardLocked() || keyguard.isDeviceLocked()) { reconcile(); return; }
            }
            if (!fetching && now>=nextFetch) refresh();
            boolean moving=false;
            for (Sprite sprite:sprites.values()) moving |= sprite.tick(now);
            ui.postDelayed(this,RoamingPolicy.frameDelay(mode,saver,steady,moving));
        }
    };

    private static final class Appearance {
        final JSONObject identity;
        final String activity;
        final boolean guest;
        final RoamingArt.FrameSet normal, held, happy;
        Appearance(JSONObject identity, String activity, boolean guest, RoamingArt.FrameSet normal,
                   RoamingArt.FrameSet held, RoamingArt.FrameSet happy) {
            this.identity=identity;this.activity=activity;this.guest=guest;
            this.normal=normal;this.held=held;this.happy=happy;
        }
    }

    private void refresh() {
        fetching=true;
        nextFetch=SystemClock.elapsedRealtime()+(saver?3200:1250);
        int requestGeneration=generation;
        boolean lowPower=saver;
        worker.execute(()->{
            try {
                JSONObject ep=HostService.endpoint(this);
                JSONObject state=HostService.request(ep,"status","");
                String quality=state.optString("Graphics","eco");
                boolean reduced=state.optBoolean("ReducedMotion");
                boolean still=lowPower||reduced||state.optBoolean("WorldPaused");
                String sceneMode=lowPower && "full".equals(quality)?"eco":quality;
                List<JSONObject> eligible=new ArrayList<>();
                appendOutdoor(eligible,state.optJSONArray("Residents"));
                int localCount=eligible.size();
                appendOutdoor(eligible,state.optJSONArray("Guests"));
                if (localCount>=RoamingPolicy.MAX_COMPANIONS && eligible.size()>localCount) {
                    eligible.add(RoamingPolicy.MAX_COMPANIONS-1,eligible.remove(localCount));
                }
                List<Appearance> result=new ArrayList<>();
                String origin=ep.getString("URL");
                for (int i=0;i<Math.min(RoamingPolicy.MAX_COMPANIONS,eligible.size());i++) {
                    JSONObject friend=eligible.get(i);
                    boolean guest=friend.optJSONObject("Guest")!=null;
                    String activity=friend.optString("Activity","standing");
                    RoamingArt.FrameSet normal=art.frames(origin,friend,activity,sceneMode,still);
                    RoamingArt.FrameSet held=guest?normal:art.frames(origin,friend,"carried",sceneMode,still);
                    RoamingArt.FrameSet happy=art.frames(origin,friend,"being petted",sceneMode,still);
                    result.add(new Appearance(friend,activity,guest,normal,held,happy));
                }
                ui.post(()->accept(requestGeneration,result,state,sceneMode,still));
            } catch (Exception offline) {
                ui.post(()->{if (requestGeneration==generation) clearSprites();});
            } finally { ui.post(()->fetching=false); }
        });
    }

    private static void appendOutdoor(List<JSONObject> eligible,JSONArray entries) {
        if (entries==null) return;
        for (int i=0;i<entries.length();i++) {
            JSONObject friend=entries.optJSONObject(i);
            if (friend==null || friend.optString("ID").isEmpty()) continue;
            JSONObject scene=friend.optJSONObject("Scene");
            if (scene==null || scene.optString("Inside").isEmpty()) eligible.add(friend);
        }
    }

    private void accept(int requestGeneration, List<Appearance> residents, JSONObject summary, String quality, boolean still) {
        if (requestGeneration!=generation || !running || suspended || !Settings.canDrawOverlays(this)) return;
        mode=quality;
        steady=still;
        String locale=summary.optString("Language");
        if (!language.equals(locale)) {
            language=locale;
            getSystemService(NotificationManager.class).notify(NOTICE,notification());
        }
        int size=spriteSize();
        if (size<dp(44)) {clearSprites();return;}
        List<String> visible=new ArrayList<>();
        for (Appearance appearance:residents) {
            String id=appearance.identity.optString("ID");
            visible.add(id);
            Sprite sprite=sprites.get(id);
            if (sprite==null) {
                sprite=new Sprite(id,size);
                sprite.accept(appearance);
                try {windows.addView(sprite,sprite.layout);}
                catch (WindowManager.BadTokenException|SecurityException denied) {stopRoaming();return;}
                sprites.put(id,sprite);
            } else {
                if (sprite.layout.width!=size) {sprite.layout.width=size;sprite.layout.height=size;}
                sprite.accept(appearance);
            }
        }
        for (String id:new ArrayList<>(sprites.keySet())) if (!visible.contains(id)) removeSprite(sprites.remove(id));
    }

    private void command(String id,String action,String value,int x,int y) {
        if (worker.isShutdown()) return;
        worker.execute(()->{
            try {
                JSONObject request=new JSONObject().put("Action",action).put("ID",id).put("Value",value);
                if ("desktop-place".equals(value)) request.put("X",x).put("Y",y);
                HostService.request(HostService.endpoint(this),request);
            } catch (Exception unavailable) {
                if ("desktop-place".equals(value)) {
                    try {
                        HostService.request(HostService.endpoint(this),new JSONObject()
                            .put("Action","world").put("ID",id).put("Value","desktop-cancel"));
                    } catch (Exception ignored) { /* the runtime hold expires */ }
                }
            }
        });
    }

    private final class Sprite extends View {
        final String id;
        final WindowManager.LayoutParams layout;
        final Paint paint=new Paint();
        final Rect source=new Rect(), target=new Rect();
        Appearance appearance;
        float x,y, toX,toY, touchX,touchY, startX,startY;
        boolean right=true, dragging, down;
        long happyUntil, localUntil, lastRenewal;
        int frameNumber=-1;
        Bitmap carriedArt;
        String carriedRGB="";
        RoamingArt.FrameSet drawn;
        Sprite(String id,int size) {
            super(overlayContext);
            this.id=id;
            layout=new WindowManager.LayoutParams(size,size,WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,
                WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE|WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL|
                    WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,PixelFormat.TRANSLUCENT);
            layout.gravity=Gravity.TOP|Gravity.LEFT;
            if (Build.VERSION.SDK_INT>=30) layout.setFitInsetsTypes(0);
            layout.setTitle("Pocket companion");
            setClickable(true);
            setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_YES);
        }
        void accept(Appearance value) {
            JSONObject person=value.identity;
            setContentDescription(person.optString("Name")+" · "+words("Pet companion","Gefährten streicheln"));
            JSONObject scene=person.optJSONObject("Scene");
            JSONArray at=person.optJSONArray("Position");
            JSONObject carry=scene==null?null:scene.optJSONObject("Carry");
            updateCarriedArt(carry);
            int px=at==null?180+Math.floorMod(id.hashCode(),600):at.optInt(0,500);
            int py=at==null?700+Math.floorMod(id.hashCode(),160):at.optInt(1,740);
            if (scene!=null && scene.optBoolean("HasTarget")) {px=scene.optInt("X",px);py=scene.optInt("Y",py);}
            if (!down && SystemClock.elapsedRealtime()>=localUntil) {
                toX=bounds.left+RoamingPolicy.limit(px,1000)*Math.max(0,bounds.width()-layout.width)/1000f;
                toY=bounds.top+RoamingPolicy.limit(py,1000)*Math.max(0,bounds.height()-layout.height)/1000f;
            }
            if (appearance==null) {x=toX;y=toY;layout.x=Math.round(x);layout.y=Math.round(y);}
            appearance=value;
        }
        boolean tick(long now) {
            if (appearance==null) return false;
            boolean moving=Math.abs(x-toX)>1 || Math.abs(y-toY)>1;
            if (!down && moving) {
                if (Math.abs(toX-x)>2) right=toX>x;
                float ease=steady||saver?1:.24f;
                x+= (toX-x)*ease;
                y+= (toY-y)*ease;
                locate();
            } else if (layout.width!=getWidth()) {
                locate();
            }
            RoamingArt.FrameSet set=dragging?appearance.held:now<happyUntil?appearance.happy:appearance.normal;
            int index=steady||saver?0:(int)((now/Math.max(1,set.duration))%set.count);
            if (drawn!=set||frameNumber!=index) {drawn=set;frameNumber=index;invalidate();}
            return dragging||moving||RoamingArt.moving(appearance.activity);
        }
        void locate() {
            layout.x=bounds.left+RoamingPolicy.limit(Math.round(x)-bounds.left,bounds.width()-layout.width);
            layout.y=bounds.top+RoamingPolicy.limit(Math.round(y)-bounds.top,bounds.height()-layout.height);
            if (isAttachedToWindow()) {
                try {windows.updateViewLayout(this,layout);}
                catch (IllegalArgumentException|SecurityException lost) {ui.post(RoamingService.this::reconcile);}
            }
        }
        private void updateCarriedArt(JSONObject carry) {
            String pixels=carry==null?"":carry.optString("Pixels");
            String png=carry==null?"":carry.optString("PaintPNG");
            if (!png.isEmpty()) {
                if (png.equals(carriedRGB)) return;
                carriedRGB=png;
                carriedArt=null;
                if (png.length()<=175000) {
                    try {
                        byte[] packed=android.util.Base64.decode(png,android.util.Base64.DEFAULT);
                        android.graphics.BitmapFactory.Options options=new android.graphics.BitmapFactory.Options();
                        options.inJustDecodeBounds=true;
                        android.graphics.BitmapFactory.decodeByteArray(packed,0,packed.length,options);
                        if (options.outWidth==carry.optInt("PixelSize") && options.outHeight==carry.optInt("PixelHeight") &&
                            options.outWidth>0 && options.outHeight>0 && options.outWidth<=1024 && options.outHeight<=1024) {
                            carriedArt=android.graphics.BitmapFactory.decodeByteArray(packed,0,packed.length);
                        }
                    } catch (IllegalArgumentException invalid) {carriedArt=null;}
                }
                invalidate();
                return;
            }
            if (pixels.equals(carriedRGB)) return;
            carriedRGB=pixels;
            carriedArt=null;
            if (pixels.isEmpty() || carry==null) {invalidate();return;}
            int width=carry.optInt("PixelSize"),height=carry.optInt("PixelHeight",width);
            if (width<4 || width>64 || height<4 || height>64 || pixels.length()!=width*height*6) return;
            int[] rgb=new int[width*height];
            try {
                for (int i=0;i<rgb.length;i++) rgb[i]=0xff000000|Integer.parseInt(pixels.substring(i*6,i*6+6),16);
                carriedArt=Bitmap.createBitmap(rgb,width,height,Bitmap.Config.ARGB_8888);
            } catch (IllegalArgumentException invalid) {carriedArt=null;}
            invalidate();
        }
        @Override protected void onDraw(Canvas canvas) {
            if (drawn==null) return;
            int left=frameNumber*drawn.cell, top=drawn.row*drawn.cell;
            source.set(left,top,left+drawn.cell,top+drawn.cell);
            target.set(0,0,getWidth(),getHeight());
            paint.setFilterBitmap(!drawn.classic);
            canvas.save();
            if (!right) {canvas.translate(getWidth(),0);canvas.scale(-1,1);}
            canvas.drawBitmap(drawn.sheet,source,target,paint);
            canvas.restore();
            if (carriedArt!=null) {
                int scale=Math.max(1,Math.min(getWidth()/carriedArt.getWidth(),getHeight()/carriedArt.getHeight())/3);
                int limit=Math.max(1,Math.min(getWidth(),getHeight())/3);
                int w=carriedArt.getWidth()*scale,h=carriedArt.getHeight()*scale;
                if (Math.max(w,h)>limit) {
                    int longest=Math.max(w,h);
                    w=Math.max(1,w*limit/longest);h=Math.max(1,h*limit/longest);
                }
                int x=right?Math.max(0,getWidth()-w):0,y=Math.max(0,getHeight()-h);
                target.set(x,y,x+w,y+h);
                paint.setFilterBitmap(false);
                canvas.drawBitmap(carriedArt,null,target,paint);
            }
        }
        @Override public boolean performClick() {
            super.performClick();
            happyUntil=SystemClock.elapsedRealtime()+1300;
            command(id,"engage","pet",0,0);
            return true;
        }
        @Override public boolean onTouchEvent(MotionEvent event) {
            if (appearance==null) return false;
            switch (event.getActionMasked()) {
                case MotionEvent.ACTION_DOWN:
                    down=true;dragging=false;touchX=event.getRawX();touchY=event.getRawY();
                    startX=x;startY=y;
                    return true;
                case MotionEvent.ACTION_MOVE:
                    if (!down||appearance.guest) return true;
                    float dx=event.getRawX()-touchX, dy=event.getRawY()-touchY;
                    if (!dragging&&Math.hypot(dx,dy)<ViewConfiguration.get(getContext()).getScaledTouchSlop()) return true;
                    long now=SystemClock.elapsedRealtime();
                    if (!dragging||now-lastRenewal>4000) {
                        command(id,"world","desktop-hold",0,0);
                        lastRenewal=now;
                    }
                    dragging=true;
                    x=startX+dx;y=startY+dy;locate();tick(now);
                    return true;
                case MotionEvent.ACTION_UP:
                    if (dragging) {
                        toX=x=layout.x;toY=y=layout.y;
                        localUntil=SystemClock.elapsedRealtime()+1800;
                        command(id,"world","desktop-place",
                            RoamingPolicy.normalized(layout.x-bounds.left,bounds.width()-layout.width),
                            RoamingPolicy.normalized(layout.y-bounds.top,bounds.height()-layout.height));
                    } else if (down && Math.hypot(event.getRawX()-touchX,event.getRawY()-touchY)<
                            ViewConfiguration.get(getContext()).getScaledTouchSlop()) performClick();
                    dragging=false;down=false;
                    return true;
                case MotionEvent.ACTION_CANCEL:
                    cancelGesture();
                    return true;
                default: return true;
            }
        }
        void cancelGesture() {
            if (dragging) command(id,"world","desktop-cancel",0,0);
            dragging=false;down=false;
        }
    }

    private void removeSprite(Sprite sprite) {
        sprite.cancelGesture();
        try {windows.removeViewImmediate(sprite);} catch (IllegalArgumentException ignored) {}
    }
    private void clearSprites() {
        for (Sprite sprite:sprites.values()) removeSprite(sprite);
        sprites.clear();
    }
    private void stopRoaming() {
        running=false;
        hidden=false;
        notifyDashboard();
        suspended=true;
        generation++;
        ui.removeCallbacks(frame);
        clearSprites();
        stopForeground(STOP_FOREGROUND_REMOVE);
        stopSelf();
    }
    @Override public void onTaskRemoved(Intent rootIntent) { stopRoaming(); }
    @Override public IBinder onBind(Intent intent) {return null;}
    @Override public void onDestroy() {
        if (instance==this) instance=null;
        running=false;
        hidden=false;
        notifyDashboard();
        generation++;
        ui.removeCallbacksAndMessages(null);
        clearSprites();
        if (registered) unregisterReceiver(deviceState);
        if (appOps!=null) appOps.stopWatchingMode(permissionChanged);
        worker.shutdown(); // allow queued desktop-cancel requests to release resident holds
        super.onDestroy();
    }
}
