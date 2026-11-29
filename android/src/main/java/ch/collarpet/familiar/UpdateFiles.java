package ch.collarpet.familiar;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import java.io.File;
import java.io.FileNotFoundException;

public final class UpdateFiles extends ContentProvider {
    static File file(android.content.Context context) {
        return new File(HostService.state(context), "update-staging/ready.apk");
    }
    @Override public boolean onCreate() { return true; }
    @Override public String getType(Uri uri) { return "application/vnd.android.package-archive"; }
    @Override public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        if (!"/verified.apk".equals(uri.getPath()) || !"r".equals(mode)) throw new FileNotFoundException();
        return ParcelFileDescriptor.open(file(getContext()), ParcelFileDescriptor.MODE_READ_ONLY);
    }
    @Override public Cursor query(Uri uri,String[] projection,String selection,String[] args,String sort) {
        if (!"/verified.apk".equals(uri.getPath())) return null;
        MatrixCursor c=new MatrixCursor(new String[]{OpenableColumns.DISPLAY_NAME,OpenableColumns.SIZE});
        c.addRow(new Object[]{"Digital-Familiar.apk",file(getContext()).length()});
        return c;
    }
    @Override public Uri insert(Uri u,ContentValues values) { throw new UnsupportedOperationException(); }
    @Override public int delete(Uri u,String selection,String[] args) { throw new UnsupportedOperationException(); }
    @Override public int update(Uri u,ContentValues values,String selection,String[] args) { throw new UnsupportedOperationException(); }
}
