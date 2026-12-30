package app.mapdrop;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import java.io.File;
import java.io.FileNotFoundException;

/** Lets the phone's own installer read a downloaded update, and nothing else in the app's folder. */
public class UpdateProvider extends ContentProvider {
    static final String TYPE = "application/vnd.android.package-archive";

    static Uri address(String name) {
        return Uri.parse("content://app.mapdrop.update/" + name);
    }

    /** The file a name stands for, or null if it isn't an update. */
    static File file(android.content.Context c, String name) {
        return name == null || !name.matches("update-[0-9.]{1,20}\\.apk") ? null : new File(new File(c.getFilesDir(), "engine"), name);
    }

    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public ParcelFileDescriptor openFile(Uri u, String mode) throws FileNotFoundException {
        File f = file(getContext(), u.getLastPathSegment());
        if (f == null || !"r".equals(mode)) throw new FileNotFoundException();
        return ParcelFileDescriptor.open(f, ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override
    public Cursor query(Uri u, String[] want, String where, String[] args, String order) {
        File f = file(getContext(), u.getLastPathSegment());
        MatrixCursor c = new MatrixCursor(new String[] {OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE});
        if (f != null) c.addRow(new Object[] {"MapDrop.apk", f.length()});
        return c;
    }

    @Override
    public String getType(Uri u) {
        return TYPE;
    }

    @Override
    public Uri insert(Uri u, ContentValues v) {
        return null;
    }

    @Override
    public int delete(Uri u, String where, String[] args) {
        return 0;
    }

    @Override
    public int update(Uri u, ContentValues v, String where, String[] args) {
        return 0;
    }
}
