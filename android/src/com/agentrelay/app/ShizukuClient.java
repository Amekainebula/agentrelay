package com.agentrelay.app;

import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.os.Binder;
import android.os.Bundle;
import android.os.IBinder;
import android.os.Parcel;
import android.os.ParcelFileDescriptor;
import android.os.RemoteException;
import android.util.Log;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;

/**
 * Zero-dependency Binder client for RikkaApps Shizuku (API v11-v13+).
 * Implements exact AIDL transaction codes from RikkaApps/Shizuku-API so the
 * project stays Gradle-free and lightweight.
 */
public final class ShizukuClient {
    private static final String TAG = "AgentRelayShizuku";
    public static final String MANAGER_PACKAGE = "moe.shizuku.privileged.api";

    private static final String SERVICE_DESCRIPTOR = "moe.shizuku.server.IShizukuService";
    private static final String APP_DESCRIPTOR = "moe.shizuku.server.IShizukuApplication";
    private static final String REMOTE_PROCESS_DESCRIPTOR = "moe.shizuku.server.IRemoteProcess";

    // AIDL `method() = N` compiles to IBinder.FIRST_CALL_TRANSACTION + N (1 + N).
    private static final int TX_GET_VERSION = IBinder.FIRST_CALL_TRANSACTION + 2;              // 3
    private static final int TX_GET_UID = IBinder.FIRST_CALL_TRANSACTION + 3;                  // 4
    private static final int TX_NEW_PROCESS = IBinder.FIRST_CALL_TRANSACTION + 7;              // 8
    private static final int TX_ATTACH_APPLICATION_V11 = 14;                                   // legacy v11-v12
    private static final int TX_REQUEST_PERMISSION = IBinder.FIRST_CALL_TRANSACTION + 14;      // 15
    private static final int TX_CHECK_SELF_PERMISSION = IBinder.FIRST_CALL_TRANSACTION + 15;   // 16
    private static final int TX_ATTACH_APPLICATION_V13 = IBinder.FIRST_CALL_TRANSACTION + 17;  // 18

    // IShizukuApplication callback transaction codes.
    private static final int APP_TX_BIND_APPLICATION = IBinder.FIRST_CALL_TRANSACTION + 1;              // 2
    private static final int APP_TX_DISPATCH_PERMISSION_RESULT = IBinder.FIRST_CALL_TRANSACTION + 2;    // 3

    // IRemoteProcess sequential transaction codes (no explicit offsets in AIDL).
    private static final int PROC_TX_GET_OUTPUT_STREAM = IBinder.FIRST_CALL_TRANSACTION;       // 1
    private static final int PROC_TX_GET_INPUT_STREAM = IBinder.FIRST_CALL_TRANSACTION + 1;    // 2
    private static final int PROC_TX_GET_ERROR_STREAM = IBinder.FIRST_CALL_TRANSACTION + 2;    // 3
    private static final int PROC_TX_WAIT_FOR = IBinder.FIRST_CALL_TRANSACTION + 3;            // 4
    private static final int PROC_TX_EXIT_VALUE = IBinder.FIRST_CALL_TRANSACTION + 4;          // 5
    private static final int PROC_TX_DESTROY = IBinder.FIRST_CALL_TRANSACTION + 5;             // 6

    private static final int CLIENT_API_VERSION = 13;
    private static final String ATTACH_API_VERSION = "shizuku:attach-api-version";
    private static final String ATTACH_PACKAGE_NAME = "shizuku:attach-package-name";
    private static final String REPLY_SERVER_VERSION = "shizuku:attach-reply-version";
    private static final String REPLY_SERVER_UID = "shizuku:attach-reply-uid";
    private static final String REPLY_PERMISSION_GRANTED = "shizuku:attach-reply-permission-granted";
    private static final String REPLY_REQUEST_ALLOWED = "shizuku:request-permission-reply-allowed";

    private static final Object LOCK = new Object();
    private static volatile IBinder sBinder = null;
    private static volatile IBinder.DeathRecipient sDeathRecipient = null;
    private static volatile int sServerUid = -1;
    private static volatile int sServerVersion = -1;
    private static volatile boolean sPermissionGranted = false;

    private static final List<Runnable> LISTENERS = new CopyOnWriteArrayList<>();

    private static final Binder APP_STUB = new Binder() {
        @Override
        protected boolean onTransact(int code, Parcel data, Parcel reply, int flags) throws RemoteException {
            if (code == INTERFACE_TRANSACTION) {
                reply.writeString(APP_DESCRIPTOR);
                return true;
            }
            if (code == APP_TX_BIND_APPLICATION) {
                data.enforceInterface(APP_DESCRIPTOR);
                Bundle b = data.readInt() != 0 ? Bundle.CREATOR.createFromParcel(data) : null;
                if (b != null) {
                    synchronized (LOCK) {
                        sServerUid = b.getInt(REPLY_SERVER_UID, -1);
                        sServerVersion = b.getInt(REPLY_SERVER_VERSION, -1);
                        sPermissionGranted = b.getBoolean(REPLY_PERMISSION_GRANTED, false);
                    }
                    Log.i(TAG, "bindApplication uid=" + sServerUid + " ver=" + sServerVersion + " granted=" + sPermissionGranted);
                    notifyListeners();
                }
                return true;
            }
            if (code == APP_TX_DISPATCH_PERMISSION_RESULT) {
                data.enforceInterface(APP_DESCRIPTOR);
                int requestCode = data.readInt();
                Bundle b = data.readInt() != 0 ? Bundle.CREATOR.createFromParcel(data) : null;
                boolean allowed = b != null && b.getBoolean(REPLY_REQUEST_ALLOWED, false);
                synchronized (LOCK) {
                    sPermissionGranted = allowed;
                }
                Log.i(TAG, "dispatchRequestPermissionResult code=" + requestCode + " allowed=" + allowed);
                notifyListeners();
                return true;
            }
            return super.onTransact(code, data, reply, flags);
        }
    };

    private ShizukuClient() {}

    public static void addStateListener(Runnable listener) {
        if (listener != null) LISTENERS.add(listener);
    }

    public static void removeStateListener(Runnable listener) {
        if (listener != null) LISTENERS.remove(listener);
    }

    private static void notifyListeners() {
        for (Runnable r : LISTENERS) {
            try { r.run(); } catch (Throwable ignored) {}
        }
    }

    public static IBinder getBinder() {
        return sBinder;
    }

    public static boolean isInstalled(Context ctx) {
        try {
            ctx.getPackageManager().getPackageInfo(MANAGER_PACKAGE, 0);
            return true;
        } catch (PackageManager.NameNotFoundException e) {
            return false;
        } catch (Throwable t) {
            return false;
        }
    }

    public static boolean isBinderAlive() {
        IBinder b = sBinder;
        return b != null && b.pingBinder();
    }

    public static int getUid() {
        if (sServerUid >= 0) return sServerUid;
        IBinder b = sBinder;
        if (b == null || !b.pingBinder()) return -1;
        Parcel data = Parcel.obtain();
        Parcel reply = Parcel.obtain();
        try {
            data.writeInterfaceToken(SERVICE_DESCRIPTOR);
            b.transact(TX_GET_UID, data, reply, 0);
            reply.readException();
            int uid = reply.readInt();
            sServerUid = uid;
            return uid;
        } catch (Throwable ignored) {
            return -1;
        } finally {
            reply.recycle();
            data.recycle();
        }
    }

    public static int getServerVersion() {
        if (sServerVersion >= 0) return sServerVersion;
        IBinder b = sBinder;
        if (b == null || !b.pingBinder()) return -1;
        Parcel data = Parcel.obtain();
        Parcel reply = Parcel.obtain();
        try {
            data.writeInterfaceToken(SERVICE_DESCRIPTOR);
            b.transact(TX_GET_VERSION, data, reply, 0);
            reply.readException();
            int ver = reply.readInt();
            sServerVersion = ver;
            return ver;
        } catch (Throwable ignored) {
            return -1;
        } finally {
            reply.recycle();
            data.recycle();
        }
    }

    public static void onBinderReceived(final IBinder newBinder, String packageName) {
        if (newBinder == null) return;
        final IBinder.DeathRecipient recipient = () -> {
            boolean cleared = false;
            synchronized (LOCK) {
                if (sBinder == newBinder) {
                    sBinder = null;
                    sDeathRecipient = null;
                    sServerUid = -1;
                    sServerVersion = -1;
                    sPermissionGranted = false;
                    cleared = true;
                }
            }
            if (cleared) {
                Log.w(TAG, "Shizuku binder died");
                notifyListeners();
            }
        };
        synchronized (LOCK) {
            if (sBinder == newBinder) return;
            if (sBinder != null && sDeathRecipient != null) {
                try { sBinder.unlinkToDeath(sDeathRecipient, 0); } catch (Throwable ignored) {}
            }
            sBinder = newBinder;
            sDeathRecipient = recipient;
            sServerUid = -1;
            sServerVersion = -1;
            sPermissionGranted = false;
        }
        try {
            newBinder.linkToDeath(recipient, 0);
        } catch (Throwable e) {
            Log.w(TAG, "linkToDeath failed", e);
        }
        boolean attached = false;
        try {
            attached = attachV13(newBinder, packageName);
        } catch (Throwable e) {
            Log.w(TAG, "attachV13 failed: " + e.getMessage());
        }
        if (!attached) {
            try {
                attachV11(newBinder, packageName);
            } catch (Throwable e) {
                Log.w(TAG, "attachV11 failed: " + e.getMessage());
            }
        }
        notifyListeners();
    }

    private static boolean attachV13(IBinder b, String packageName) throws RemoteException {
        Bundle args = new Bundle();
        args.putInt(ATTACH_API_VERSION, CLIENT_API_VERSION);
        args.putString(ATTACH_PACKAGE_NAME, packageName);
        Parcel data = Parcel.obtain();
        Parcel reply = Parcel.obtain();
        try {
            data.writeInterfaceToken(SERVICE_DESCRIPTOR);
            data.writeStrongBinder(APP_STUB);
            data.writeInt(1);
            args.writeToParcel(data, 0);
            boolean ok = b.transact(TX_ATTACH_APPLICATION_V13, data, reply, 0);
            reply.readException();
            return ok;
        } finally {
            reply.recycle();
            data.recycle();
        }
    }

    private static boolean attachV11(IBinder b, String packageName) throws RemoteException {
        Parcel data = Parcel.obtain();
        Parcel reply = Parcel.obtain();
        try {
            data.writeInterfaceToken(SERVICE_DESCRIPTOR);
            data.writeStrongBinder(APP_STUB);
            data.writeString(packageName);
            boolean ok = b.transact(TX_ATTACH_APPLICATION_V11, data, reply, 0);
            reply.readException();
            return ok;
        } finally {
            reply.recycle();
            data.recycle();
        }
    }

    public static boolean checkPermission() {
        IBinder b = sBinder;
        if (b == null || !b.pingBinder()) {
            sPermissionGranted = false;
            return false;
        }
        Parcel data = Parcel.obtain();
        Parcel reply = Parcel.obtain();
        try {
            data.writeInterfaceToken(SERVICE_DESCRIPTOR);
            b.transact(TX_CHECK_SELF_PERMISSION, data, reply, 0);
            reply.readException();
            boolean granted = reply.readInt() != 0;
            sPermissionGranted = granted;
            return granted;
        } catch (Throwable e) {
            Log.w(TAG, "checkSelfPermission error: " + e.getMessage());
            return sPermissionGranted;
        } finally {
            reply.recycle();
            data.recycle();
        }
    }

    public static boolean requestPermission(int requestCode) {
        IBinder b = sBinder;
        if (b == null || !b.pingBinder()) return false;
        Parcel data = Parcel.obtain();
        Parcel reply = Parcel.obtain();
        try {
            data.writeInterfaceToken(SERVICE_DESCRIPTOR);
            data.writeInt(requestCode);
            b.transact(TX_REQUEST_PERMISSION, data, reply, 0);
            reply.readException();
            return true;
        } catch (Throwable e) {
            Log.w(TAG, "requestPermission error: " + e.getMessage());
            return false;
        } finally {
            reply.recycle();
            data.recycle();
        }
    }

    /**
     * Returns one of: "not_installed", "not_running", "unauthorized", "ready".
     */
    public static String getStatus(Context ctx) {
        if (!isBinderAlive()) {
            return isInstalled(ctx) ? "not_running" : "not_installed";
        }
        return checkPermission() ? "ready" : "unauthorized";
    }

    public static boolean openManager(Context ctx) {
        try {
            Intent intent = ctx.getPackageManager().getLaunchIntentForPackage(MANAGER_PACKAGE);
            if (intent == null) return false;
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            ctx.startActivity(intent);
            return true;
        } catch (Throwable e) {
            return false;
        }
    }

    public static Process newProcess(String[] cmd, String[] env, String dir) throws IOException {
        IBinder b = sBinder;
        if (b == null || !b.pingBinder()) {
            throw new IOException("Shizuku 服务未连接，请先启动 Shizuku");
        }
        if (!checkPermission()) {
            throw new IOException("尚未授予 Shizuku 权限，请先在设置中授权");
        }
        Parcel data = Parcel.obtain();
        Parcel reply = Parcel.obtain();
        try {
            data.writeInterfaceToken(SERVICE_DESCRIPTOR);
            data.writeStringArray(cmd);
            data.writeStringArray(env);
            data.writeString(dir);
            boolean ok = b.transact(TX_NEW_PROCESS, data, reply, 0);
            reply.readException();
            if (!ok) {
                throw new IOException("Shizuku newProcess 调用失败");
            }
            IBinder procBinder = reply.readStrongBinder();
            if (procBinder == null) {
                throw new IOException("Shizuku 返回空进程句柄");
            }
            return new ShizukuProcess(procBinder);
        } catch (RemoteException e) {
            throw new IOException("Shizuku 进程创建失败: " + e.getMessage(), e);
        } catch (SecurityException e) {
            sPermissionGranted = false;
            throw new IOException("Shizuku 权限被拒绝，请重新授权: " + e.getMessage(), e);
        } finally {
            reply.recycle();
            data.recycle();
        }
    }

    private static final class ShizukuProcess extends Process {
        private final IBinder remote;
        private OutputStream os;
        private InputStream is;
        private InputStream es;

        ShizukuProcess(IBinder remote) {
            this.remote = remote;
        }

        private ParcelFileDescriptor fetchPfd(int txCode) {
            Parcel data = Parcel.obtain();
            Parcel reply = Parcel.obtain();
            try {
                data.writeInterfaceToken(REMOTE_PROCESS_DESCRIPTOR);
                remote.transact(txCode, data, reply, 0);
                reply.readException();
                if (reply.readInt() != 0) {
                    return ParcelFileDescriptor.CREATOR.createFromParcel(reply);
                }
                return null;
            } catch (RemoteException e) {
                throw new RuntimeException(e);
            } finally {
                reply.recycle();
                data.recycle();
            }
        }

        @Override
        public synchronized OutputStream getOutputStream() {
            if (os == null) {
                ParcelFileDescriptor pfd = fetchPfd(PROC_TX_GET_OUTPUT_STREAM);
                if (pfd != null) os = new ParcelFileDescriptor.AutoCloseOutputStream(pfd);
            }
            return os;
        }

        @Override
        public synchronized InputStream getInputStream() {
            if (is == null) {
                ParcelFileDescriptor pfd = fetchPfd(PROC_TX_GET_INPUT_STREAM);
                if (pfd != null) is = new ParcelFileDescriptor.AutoCloseInputStream(pfd);
            }
            return is;
        }

        @Override
        public synchronized InputStream getErrorStream() {
            if (es == null) {
                ParcelFileDescriptor pfd = fetchPfd(PROC_TX_GET_ERROR_STREAM);
                if (pfd != null) es = new ParcelFileDescriptor.AutoCloseInputStream(pfd);
            }
            return es;
        }

        @Override
        public int waitFor() throws InterruptedException {
            Parcel data = Parcel.obtain();
            Parcel reply = Parcel.obtain();
            try {
                data.writeInterfaceToken(REMOTE_PROCESS_DESCRIPTOR);
                remote.transact(PROC_TX_WAIT_FOR, data, reply, 0);
                reply.readException();
                return reply.readInt();
            } catch (RemoteException e) {
                return -1;
            } finally {
                reply.recycle();
                data.recycle();
            }
        }

        @Override
        public int exitValue() {
            Parcel data = Parcel.obtain();
            Parcel reply = Parcel.obtain();
            try {
                data.writeInterfaceToken(REMOTE_PROCESS_DESCRIPTOR);
                remote.transact(PROC_TX_EXIT_VALUE, data, reply, 0);
                reply.readException();
                return reply.readInt();
            } catch (RemoteException e) {
                throw new IllegalThreadStateException("remote process error: " + e.getMessage());
            } finally {
                reply.recycle();
                data.recycle();
            }
        }

        @Override
        public synchronized void destroy() {
            Parcel data = Parcel.obtain();
            Parcel reply = Parcel.obtain();
            try {
                data.writeInterfaceToken(REMOTE_PROCESS_DESCRIPTOR);
                remote.transact(PROC_TX_DESTROY, data, reply, 0);
                reply.readException();
            } catch (Throwable ignored) {
            } finally {
                reply.recycle();
                data.recycle();
            }
            try { if (os != null) os.close(); } catch (Throwable ignored) {}
            try { if (is != null) is.close(); } catch (Throwable ignored) {}
            try { if (es != null) es.close(); } catch (Throwable ignored) {}
        }
    }
}
