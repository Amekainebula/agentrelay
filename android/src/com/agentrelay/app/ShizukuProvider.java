package com.agentrelay.app;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.Context;
import android.content.pm.ProviderInfo;
import android.database.Cursor;
import android.net.Uri;
import android.os.Bundle;
import android.os.IBinder;
import android.util.Log;

import moe.shizuku.api.BinderContainer;

/**
 * Receives the privileged Shizuku service IBinder pushed by Shizuku server
 * via ContentResolver.call("content://com.agentrelay.app.shizuku", "sendBinder", ...).
 */
public class ShizukuProvider extends ContentProvider {
    private static final String TAG = "AgentRelayShizuku";
    public static final String METHOD_SEND_BINDER = "sendBinder";
    public static final String METHOD_GET_BINDER = "getBinder";
    public static final String EXTRA_BINDER = "moe.shizuku.privileged.api.intent.extra.BINDER";

    @Override
    public void attachInfo(Context context, ProviderInfo info) {
        super.attachInfo(context, info);
        if (info.multiprocess) {
            throw new IllegalStateException("android:multiprocess must be false");
        }
        if (!info.exported) {
            throw new IllegalStateException("android:exported must be true");
        }
    }

    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public Bundle call(String method, String arg, Bundle extras) {
        if (METHOD_GET_BINDER.equals(method)) {
            IBinder binder = ShizukuClient.getBinder();
            if (binder == null || !binder.pingBinder()) {
                return null;
            }
            Bundle reply = new Bundle();
            reply.putParcelable(EXTRA_BINDER, new BinderContainer(binder));
            return reply;
        }
        if (METHOD_SEND_BINDER.equals(method)) {
            if (extras == null) {
                return null;
            }
            extras.setClassLoader(BinderContainer.class.getClassLoader());
            if (!ShizukuClient.isBinderAlive()) {
                BinderContainer container = extras.getParcelable(EXTRA_BINDER);
                if (container != null && container.binder != null) {
                    Context ctx = getContext();
                    String pkg = ctx != null ? ctx.getPackageName() : "com.agentrelay.app";
                    Log.i(TAG, "Received Shizuku binder for " + pkg);
                    ShizukuClient.onBinderReceived(container.binder, pkg);
                }
            }
            return new Bundle();
        }
        return new Bundle();
    }

    @Override
    public Cursor query(Uri uri, String[] projection, String selection, String[] selectionArgs, String sortOrder) {
        return null;
    }

    @Override
    public String getType(Uri uri) {
        return null;
    }

    @Override
    public Uri insert(Uri uri, ContentValues values) {
        return null;
    }

    @Override
    public int delete(Uri uri, String selection, String[] selectionArgs) {
        return 0;
    }

    @Override
    public int update(Uri uri, ContentValues values, String selection, String[] selectionArgs) {
        return 0;
    }
}
