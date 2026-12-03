package ch.collarpet.familiar;

import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.net.Uri;
import android.util.LruCache;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;

/** Decodes the same pose sheets served to the desktop and habitat browsers. */
final class RoamingArt {
    private final LruCache<String,Bitmap> images = new LruCache<String,Bitmap>(16*1024*1024) {
        @Override protected int sizeOf(String key, Bitmap value) { return value.getAllocationByteCount(); }
    };
    private JSONObject classic;

    static final class FrameSet {
        final Bitmap sheet;
        final boolean classic;
        final int cell, row, count, duration;
        FrameSet(Bitmap sheet, boolean classic, int cell, int row, int count, int duration) {
            this.sheet=sheet; this.classic=classic; this.cell=cell; this.row=row; this.count=count; this.duration=duration;
        }
    }

    private byte[] get(String url) throws Exception {
        HttpURLConnection conn=(HttpURLConnection)new URL(url).openConnection();
        conn.setInstanceFollowRedirects(false);
        conn.setConnectTimeout(1000);
        conn.setReadTimeout(1800);
        try {
            if (conn.getResponseCode()!=200) throw new IOException("Roaming artwork unavailable");
            try (InputStream input=conn.getInputStream(); ByteArrayOutputStream out=new ByteArrayOutputStream()) {
                byte[] buffer=new byte[8192];
                for (int n; (n=input.read(buffer))!=-1;) {
                    if (out.size()+n>4*1024*1024) throw new IOException("Artwork exceeds preview size");
                    out.write(buffer,0,n);
                }
                return out.toByteArray();
            }
        } finally { conn.disconnect(); }
    }

    FrameSet frames(String origin, JSONObject friend, String activity, String mode, boolean steady) throws Exception {
        boolean pixel="classic".equals(mode);
        Uri.Builder uri=Uri.parse(origin+(pixel?"/palette.png":"/illustrated.png")).buildUpon()
            .appendQueryParameter("species",friend.optString("Species","wolf"))
            .appendQueryParameter("appearance",friend.optString("Appearance"));
        JSONArray palette=friend.optJSONArray("Palette");
        boolean valid=palette!=null && palette.length()==7;
        if (valid) for (int i=0;i<7;i++) valid &= palette.optString(i).matches("#[a-fA-F0-9]{6}");
        if (valid) for (int i=0;i<7;i++) uri.appendQueryParameter("rgb",palette.optString(i).substring(1));
        JSONObject collar=friend.optJSONObject("Collar");
        if (collar!=null && !collar.optString("Style","none").equals("none")) uri.appendQueryParameter("collar",collar.toString());
        if (!pixel) {
            uri.appendQueryParameter("mode",mode).appendQueryParameter("pose",activity);
            if (steady) uri.appendQueryParameter("portrait","1");
        } else if (classic==null) {
            classic=new JSONObject(new String(get(origin+"/animations.json"),StandardCharsets.UTF_8));
        }
        String key=uri.build().toString();
        Bitmap sheet=images.get(key);
        if (sheet==null) {
            byte[] data=get(key);
            sheet=BitmapFactory.decodeByteArray(data,0,data.length);
            if (sheet==null) throw new IOException("Invalid companion artwork");
            images.put(key,sheet);
        }
        if (!pixel) {
            int cell=sheet.getHeight();
            int count=Math.max(1,sheet.getWidth()/cell);
            int ms="full".equals(mode)?70:135;
            if (!moving(activity)) ms*=3;
            return new FrameSet(sheet,false,cell,0,count,ms);
        }
        JSONObject states=classic.getJSONObject("states"), aliases=classic.optJSONObject("aliases");
        if (aliases!=null) activity=aliases.optString(activity,activity);
        JSONObject pose=states.optJSONObject(activity);
        if (pose==null) pose=states.getJSONObject("standing");
        return new FrameSet(sheet,true,32,pose.getInt("row"),steady?1:pose.getInt("frames"),pose.getInt("ms"));
    }

    static boolean moving(String activity) {
        switch (activity) {
            case "walking": case "running": case "slow walking": case "trotting":
            case "exploring": case "arriving": case "approaching": case "collecting":
            case "carrying": case "carrying object": case "following": case "settling": return true;
            default: return false;
        }
    }
}
