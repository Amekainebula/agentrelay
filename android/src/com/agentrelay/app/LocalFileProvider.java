package com.agentrelay.app;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import android.webkit.MimeTypeMap;

import java.io.File;
import java.io.FileNotFoundException;
import java.security.SecureRandom;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/**
 * Lightweight zero-dependency ContentProvider that exposes only explicitly registered
 * local downloaded/received files as read-only content:// URIs for ACTION_VIEW.
 */
public class LocalFileProvider extends ContentProvider {
    public static final String AUTHORITY = "com.agentrelay.app.fileprovider";
    private static final int MAX_ENTRIES = 128;
    private static final SecureRandom RNG = new SecureRandom();
    private static final LinkedHashMap<String, File> FILES = new LinkedHashMap<String, File>(32, 0.75f, true) {
        @Override
        protected boolean removeEldestEntry(Map.Entry<String, File> eldest) {
            return size() > MAX_ENTRIES;
        }
    };

    public static Uri registerFile(File file) {
        byte[] raw = new byte[16];
        RNG.nextBytes(raw);
        StringBuilder sb = new StringBuilder(32);
        for (byte b : raw) {
            sb.append(String.format(Locale.US, "%02x", b & 0xff));
        }
        String token = sb.toString();
        synchronized (FILES) {
            FILES.put(token, file);
        }
        return new Uri.Builder()
                .scheme("content")
                .authority(AUTHORITY)
                .appendPath("f")
                .appendPath(token)
                .appendPath(file.getName())
                .build();
    }

    private static File resolve(Uri uri) {
        if (uri == null) return null;
        List<String> segs = uri.getPathSegments();
        if (segs == null || segs.size() < 2 || !"f".equals(segs.get(0))) return null;
        String token = segs.get(1);
        synchronized (FILES) {
            return FILES.get(token);
        }
    }

    public static String guessMimeType(String filename) {
        if (filename == null) return "*/*";
        int dot = filename.lastIndexOf('.');
        if (dot < 0 || dot == filename.length() - 1) return "*/*";
        String ext = filename.substring(dot + 1).toLowerCase(Locale.US);
        switch (ext) {
            case "txt":
            case "md":
            case "log":
            case "csv":
            case "ini":
            case "cfg":
            case "yaml":
            case "yml":
            case "go":
            case "java":
            case "js":
            case "ts":
            case "py":
            case "c":
            case "cpp":
            case "h":
            case "sh":
                return "text/plain";
            case "json":
                return "application/json";
            case "pdf":
                return "application/pdf";
            case "apk":
                return "application/vnd.android.package-archive";
            case "jpg":
            case "jpeg":
                return "image/jpeg";
            case "png":
                return "image/png";
            case "webp":
                return "image/webp";
            case "gif":
                return "image/gif";
            case "mp4":
                return "video/mp4";
            case "mkv":
                return "video/x-matroska";
            case "webm":
                return "video/webm";
            case "mp3":
                return "audio/mpeg";
            case "wav":
                return "audio/wav";
            case "flac":
                return "audio/flac";
            case "m4a":
                return "audio/mp4";
            case "zip":
                return "application/zip";
            case "doc":
                return "application/msword";
            case "docx":
                return "application/vnd.openxmlformats-officedocument.wordprocessingml.document";
            case "xls":
                return "application/vnd.ms-excel";
            case "xlsx":
                return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet";
            case "ppt":
                return "application/vnd.ms-powerpoint";
            case "pptx":
                return "application/vnd.openxmlformats-officedocument.presentationml.presentation";
            default:
                String mime = MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext);
                return (mime != null && !mime.isEmpty()) ? mime : "*/*";
        }
    }

    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public Cursor query(Uri uri, String[] projection, String selection, String[] selectionArgs, String sortOrder) {
        File f = resolve(uri);
        if (f == null || !f.exists() || !f.isFile()) return null;
        String[] cols = (projection != null && projection.length > 0)
                ? projection
                : new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE};
        MatrixCursor cursor = new MatrixCursor(cols, 1);
        Object[] row = new Object[cols.length];
        for (int i = 0; i < cols.length; i++) {
            if (OpenableColumns.DISPLAY_NAME.equals(cols[i])) {
                row[i] = f.getName();
            } else if (OpenableColumns.SIZE.equals(cols[i])) {
                row[i] = f.length();
            } else {
                row[i] = null;
            }
        }
        cursor.addRow(row);
        return cursor;
    }

    @Override
    public String getType(Uri uri) {
        File f = resolve(uri);
        return f != null ? guessMimeType(f.getName()) : "*/*";
    }

    @Override
    public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        if (mode != null && !"r".equals(mode)) {
            throw new SecurityException("Read-only file provider");
        }
        File f = resolve(uri);
        if (f == null || !f.exists() || !f.isFile()) {
            throw new FileNotFoundException("File not found");
        }
        return ParcelFileDescriptor.open(f, ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override
    public Uri insert(Uri uri, ContentValues values) {
        throw new UnsupportedOperationException("Read-only");
    }

    @Override
    public int delete(Uri uri, String selection, String[] selectionArgs) {
        throw new UnsupportedOperationException("Read-only");
    }

    @Override
    public int update(Uri uri, ContentValues values, String selection, String[] selectionArgs) {
        throw new UnsupportedOperationException("Read-only");
    }
}
