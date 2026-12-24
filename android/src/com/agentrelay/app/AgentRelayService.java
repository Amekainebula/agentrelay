package com.agentrelay.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.media.MediaScannerConnection;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.BufferedWriter;
import java.io.File;
import java.io.InputStreamReader;
import java.io.OutputStreamWriter;
import java.util.ArrayList;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public class AgentRelayService extends Service {
    public static final String CHANNEL_ID = "agentrelay_channel";
    public static final int NOTIF_ID = 1001;
    public static final String PREFS = "agentrelay_prefs";

    public static final String ACTION_START = "com.agentrelay.app.START";
    public static final String ACTION_STOP = "com.agentrelay.app.STOP";

    private static final Pattern PAT_UPLOAD_DONE = Pattern.compile("^UPLOAD DONE\\s+(.+?)\\s+\\((\\d+)\\s+bytes\\)$");
    private static final Pattern PAT_WRITE = Pattern.compile("^WRITE\\s+(.+?)\\s+\\((\\d+)\\s+bytes\\)$");
    private static final Pattern PAT_DOWNLOAD = Pattern.compile("^DOWNLOAD DONE\\s+(.+?)\\s+\\((\\d+)\\s+bytes\\)$");
    private static final Pattern PAT_DELETE = Pattern.compile("^DELETE\\s+(?:\\[([^\\]]+)\\]\\s+)?(.+?)(?:\\s+\\(recursive=(true|false)\\))?$");
    private static final String DEFAULT_ANDROID_DIR = "/sdcard/Download";
    private static final String PREF_TRANSFERS = "transfers_json";

    private static final Object LOCK = new Object();
    private static long sRunGen = 0;
    private static volatile boolean sRunning = false;
    private static boolean sReady;
    private static long sRotations;
    private static volatile String sDeviceId = "";
    private static volatile String sAccessCode = "";
    private static volatile String sPaired = "";
    private static volatile String sPendingConfirm = "";
    private static long sDeadline;
    private static boolean sReadOnly, sFilesOnly, sRequireConfirm;
    private static JSONArray sActive;
    private static volatile String sLastError = "";
    private static final List<JSONObject> sLogs = new ArrayList<>();
    private static final List<JSONObject> sTransfers = new ArrayList<>();
    private static volatile boolean sTransfersLoaded = false;
    private static volatile BufferedWriter sStdin = null;
    private static volatile Process sProcess = null;
    private static volatile AgentRelayService sInstance = null;

    private PowerManager.WakeLock wakeLock;
    private Thread workerThread;

    @Override
    public void onCreate() {
        super.onCreate();
        sInstance = this;
        loadTransfers();
        createChannel();
        PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
        if (pm != null) {
            wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "AgentRelay::AgentWakeLock");
        }
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent != null ? intent.getAction() : ACTION_START;
        if (ACTION_STOP.equals(action)) {
            stopAgentProcess();
            boolean stillRunning;
            synchronized (LOCK) { stillRunning = sRunning; }
            if (!stillRunning) {
                stopForeground(true);
                stopSelf(startId);
            }
            return START_NOT_STICKY;
        }
        startForeground(NOTIF_ID, buildNotification("正在启动..."));
        startAgentProcess();
        return START_STICKY;
    }

    @Override
    public void onDestroy() {
        stopAgentProcess();
        if (sInstance == this) {
            sInstance = null;
        }
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    private void startAgentProcess() {
        synchronized (LOCK) {
            if (sRunning && sProcess != null) {
                return;
            }
            SharedPreferences sp = getSharedPreferences(PREFS, MODE_PRIVATE);
            final String server = sp.getString("server", "").trim();
            final String serverKey, staticCode;
            try {
                serverKey = Secrets.get(sp, "server_key").trim();
                staticCode = Secrets.get(sp, "static_code").trim();
            } catch (Exception e) {
                sLastError = "无法解锁凭据，请重新保存设置";
                stopForeground(true);
                stopSelf();
                return;
            }
            final String rootDir = sp.getString("root_dir", "").trim();
            final String defaultDir = sp.getString("default_dir", DEFAULT_ANDROID_DIR).trim();
            final String pin = sp.getString("tls_pin", "").trim();
            final boolean allowExec = sp.getBoolean("allow_exec", false);
            final boolean readOnly = sp.getBoolean("read_only", false);
            final boolean confirm = sp.getBoolean("require_confirm", true);
            final boolean rootMode = sp.getBoolean("root_mode", false);

            if (server.isEmpty()) {
                sLastError = "请先填写中继服务器地址";
                stopForeground(true);
                stopSelf();
                return;
            }

            final String binPath = new File(getApplicationInfo().nativeLibraryDir, "libagentrelay.so").getAbsolutePath();
            final List<String> args = new ArrayList<>();
            args.add(binPath);
            args.add("-no-config");
            args.add("-server");
            args.add(server);
            args.add("-status-json");
            args.add("-credentials-stdin");
            if (!rootDir.isEmpty()) {
                args.add("-root");
                args.add(rootDir);
            }
            if (!pin.isEmpty()) {
                args.add("-tls-pin");
                args.add(pin);
            }
            if (!allowExec) args.add("-files-only");
            if (readOnly) args.add("-readonly");
            if (confirm) args.add("-confirm");

            final long myGen = ++sRunGen;
            final Process prevProc = sProcess;
            final BufferedWriter prevIn = sStdin;
            sProcess = null;
            sStdin = null;

            sRunning = true;
            sReady = false;
            sRotations = 0;
            sDeviceId = "";
            sAccessCode = "";
            sPaired = "";
            sPendingConfirm = "";
            sLastError = "";
            appendLog("INFO", "启动 AgentRelay (" + (rootMode ? "Root" : "普通") + "模式)...");

            if (wakeLock != null && !wakeLock.isHeld()) {
                wakeLock.acquire();
            }

            workerThread = new Thread(() -> {
                // Ensure any previous process (including orphaned root children) is terminated before spawning the new one.
                if (prevIn != null || prevProc != null) {
                    terminatePair(prevIn, prevProc, rootMode);
                } else if (rootMode) {
                    killOrphanRootAgent();
                }
                synchronized (LOCK) {
                    if (sRunGen != myGen) return;
                }
                try {
                    File defaultWorkDir = resolveDefaultDir(defaultDir, rootDir, rootMode);
                    ProcessBuilder pb;
                    if (rootMode) {
                        StringBuilder cmd = new StringBuilder();
                        cmd.append("cd ").append(shellQuote(defaultWorkDir.getAbsolutePath())).append(" && ");
                        for (int i = 0; i < args.size(); i++) {
                            if (i > 0) cmd.append(' ');
                            cmd.append(shellQuote(args.get(i)));
                        }
                        pb = new ProcessBuilder("su", "-c", cmd.toString());
                    } else {
                        pb = new ProcessBuilder(args);
                    }
                    pb.environment().put("HOME", defaultWorkDir.getAbsolutePath());
                    pb.environment().put("TMPDIR", getCacheDir().getAbsolutePath());
                    pb.directory(defaultWorkDir);
                    pb.redirectErrorStream(true);
                    Process p = pb.start();
                    BufferedWriter bw = new BufferedWriter(new OutputStreamWriter(p.getOutputStream(), "UTF-8"));
                    synchronized (LOCK) {
                        if (sRunGen != myGen) {
                            terminatePair(bw, p, rootMode);
                            return;
                        }
                        bw.write(new JSONObject().put("server_key", serverKey).put("static_code", staticCode).toString());
                        bw.newLine();
                        bw.flush();
                        sProcess = p;
                        sStdin = bw;
                    }

                    BufferedReader br = new BufferedReader(new InputStreamReader(p.getInputStream(), "UTF-8"));
                    String line;
                    while ((line = br.readLine()) != null) {
                        synchronized (LOCK) {
                            if (sRunGen != myGen) break;
                            parseLine(line);
                        }
                    }
                    int code = p.waitFor();
                    boolean isCurrent;
                    synchronized (LOCK) { isCurrent = (sRunGen == myGen); }
                    if (isCurrent) {
                        if (rootMode && code == 13) {
                            appendLog("SAFE", "Root 授权被拒绝，请在 Magisk/KernelSU 中授权 AgentRelay");
                        } else {
                            appendLog("INFO", "进程已退出 (code=" + code + ")");
                        }
                    }
                } catch (Exception e) {
                    boolean isCurrent;
                    synchronized (LOCK) { isCurrent = (sRunGen == myGen); }
                    if (isCurrent) {
                        String msg = e.getMessage() != null ? e.getMessage() : e.toString();
                        synchronized (LOCK) { sLastError = msg; }
                        appendLog("SAFE", "启动失败: " + msg);
                    }
                } finally {
                    boolean shouldClear = false;
                    synchronized (LOCK) {
                        if (sRunGen == myGen) {
                            sRunning = false;
                            sReady = false;
                            sDeviceId = sAccessCode = "";
                            sProcess = null;
                            sStdin = null;
                            sPaired = "";
                            sPendingConfirm = "";
                            shouldClear = true;
                        }
                    }
                    if (shouldClear) {
                        if (wakeLock != null && wakeLock.isHeld()) {
                            try { wakeLock.release(); } catch (Exception ignored) {}
                        }
                        updateNotification("已停止");
                    }
                }
            }, "AgentRelayWorker-" + myGen);
            workerThread.start();
        }
    }

    private void parseLine(String raw) {
        try {
            JSONObject state = new JSONObject(raw);
            if (!state.has("ready")) return;
            sReady = state.getBoolean("ready");
            sActive = state.optJSONArray("active_transfers");
            sReadOnly = state.optBoolean("read_only", true);
            sFilesOnly = state.optBoolean("files_only", true);
            sRequireConfirm = state.optBoolean("require_confirm", true);
            sRotations = state.optLong("rotations");
            sDeviceId = sReady ? state.optString("formatted_id") : "";
            sAccessCode = sReady ? state.optString("formatted_code") : "";
            sPaired = state.optString("paired");
            sLastError = state.optString("last_error");
            JSONObject pending = state.optJSONObject("pending_confirm");
            sDeadline = pending == null ? 0 : pending.optLong("expires_at");
            sPendingConfirm = pending == null ? "" : pending.optString("client_name") + " (" + pending.optString("remote_addr") + ")";
            JSONArray logs = state.optJSONArray("logs");
            if (logs != null) for (int i = 0; i < logs.length(); i++) {
                JSONObject entry = logs.getJSONObject(i);
                String msg = entry.optString("message");
                appendLogAt(entry.optString("time"), entry.optString("kind"), msg);
                trackTransfer(msg);
            }
            updateNotification();
        } catch (org.json.JSONException e) {
            sLastError = "被控进程状态异常，请检查设置";
        }
    }

    private static void appendLog(String kind, String msg) {
        String ts = new java.text.SimpleDateFormat("HH:mm:ss", java.util.Locale.US).format(new java.util.Date());
        appendLogAt(ts, kind, msg);
    }

    private static void appendLogAt(String ts, String kind, String msg) {
        synchronized (LOCK) {
            try {
                JSONObject o = new JSONObject();
                o.put("time", ts);
                o.put("kind", kind);
                o.put("message", msg);
                sLogs.add(o);
                if (sLogs.size() > 150) {
                    sLogs.remove(0);
                }
            } catch (Exception ignored) {}
        }
    }

    private void stopAgentProcess() {
        final Process oldProc;
        final BufferedWriter oldIn;
        final boolean wasRoot = getSharedPreferences(PREFS, MODE_PRIVATE).getBoolean("root_mode", false);
        synchronized (LOCK) {
            sRunGen++;
            oldProc = sProcess;
            oldIn = sStdin;
            sRunning = false;
            sReady = false;
            sDeviceId = "";
            sAccessCode = "";
            sProcess = null;
            sStdin = null;
            sPaired = "";
            sPendingConfirm = "";
            sLastError = "";
        }
        if (oldIn != null || oldProc != null) {
            new Thread(() -> terminatePair(oldIn, oldProc, wasRoot), "AgentRelayStopper").start();
        }
        if (wakeLock != null && wakeLock.isHeld()) {
            try { wakeLock.release(); } catch (Exception ignored) {}
        }
    }

    private static void terminatePair(BufferedWriter bw, Process p, boolean rootMode) {
        if (bw != null) {
            try { bw.write("q\n"); bw.flush(); } catch (Exception ignored) {}
            try { bw.close(); } catch (Exception ignored) {}
        }
        if (p != null) {
            try { Thread.sleep(120); } catch (InterruptedException ignored) {}
            try { p.destroy(); } catch (Exception ignored) {}
            try { p.destroyForcibly(); } catch (Exception ignored) {}
        }
        if (rootMode) {
            killOrphanRootAgent();
        }
    }

    private static void killOrphanRootAgent() {
        try {
            Process kp = new ProcessBuilder("su", "-c", "pkill -f libagentrelay.so 2>/dev/null || true").start();
            kp.waitFor();
        } catch (Exception ignored) {}
    }

    public static void respondConfirm(boolean allow, long expected) {
        synchronized (LOCK) {
            if (sPendingConfirm.isEmpty() || expected != sDeadline || System.currentTimeMillis() >= sDeadline) return;
            sPendingConfirm = "";
            sendLineLocked(allow ? "y" : "n");
        }
        appendLog("INFO", allow ? "已允许本次连接请求" : "已拒绝本次连接请求");
    }

    public static void sendCommand(String cmd) {
        synchronized (LOCK) {
            sendLineLocked(cmd);
        }
    }

    private static void sendLineLocked(String line) {
        if (sStdin == null) return;
        final BufferedWriter bw = sStdin;
        new Thread(() -> {
            try {
                bw.write(line + "\n");
                bw.flush();
            } catch (Exception ignored) {}
        }).start();
    }

    public static String getStateJson(Context ctx, boolean includeCredentials) {
        SharedPreferences sp = ctx.getSharedPreferences(PREFS, MODE_PRIVATE);
        JSONObject out = new JSONObject();
        synchronized (LOCK) {
            try {
                out.put("running", sRunning);
                out.put("model", Build.MODEL);
                out.put("theme", sp.getString("theme", "system"));
                out.put("system_dark", (ctx.getResources().getConfiguration().uiMode &
                        android.content.res.Configuration.UI_MODE_NIGHT_MASK) ==
                        android.content.res.Configuration.UI_MODE_NIGHT_YES);
                out.put("confirm_until", sDeadline);
                if (sReady) {
                    out.put("active_transfers", sActive);
                    out.put("read_only", sReadOnly);
                    out.put("files_only", sFilesOnly);
                    out.put("require_confirm", sRequireConfirm);
                }
                out.put("ready", sReady);
                out.put("rotations", sRotations);
                out.put("device_id", sDeviceId);
                out.put("access_code", sAccessCode);
                out.put("paired", sPaired);
                out.put("pending_confirm", sPendingConfirm);
                out.put("last_error", sLastError);

                JSONArray arr = new JSONArray();
                for (JSONObject o : sLogs) arr.put(o);
                out.put("logs", arr);

                JSONArray tarr = new JSONArray();
                for (JSONObject t : sTransfers) {
                    JSONObject copy = new JSONObject(t.toString());
                    if ("recv".equals(copy.optString("dir")) && !copy.optBoolean("deleted", false)) {
                        String p = copy.optString("path", "");
                        if (!p.isEmpty()) {
                            File f = new File(p);
                            File parent = f.getParentFile();
                            if (parent != null && parent.exists() && parent.canRead() && !f.exists()) {
                                copy.put("deleted", true);
                                copy.put("delete_mode", "已删除");
                            }
                        }
                    }
                    tarr.put(copy);
                }
                out.put("transfers", tarr);

                JSONObject st = new JSONObject();
                st.put("server", sp.getString("server", ""));
                st.put("has_static_code", sp.contains("static_code_sealed") || !sp.getString("static_code", "").isEmpty());
                if (includeCredentials) {
                    try {
                        st.put("server_key", Secrets.get(sp, "server_key"));
                        st.put("static_code", Secrets.get(sp, "static_code"));
                    } catch (Exception e) {
                        out.put("last_error", "无法解锁凭据，请重新保存设置");
                    }
                }
                st.put("root_dir", sp.getString("root_dir", ""));
                st.put("default_dir", sp.getString("default_dir", DEFAULT_ANDROID_DIR));
                st.put("tls_pin", sp.getString("tls_pin", ""));
                st.put("allow_exec", sp.getBoolean("allow_exec", false));
                st.put("read_only", sp.getBoolean("read_only", false));
                st.put("require_confirm", sp.getBoolean("require_confirm", true));
                st.put("root_mode", sp.getBoolean("root_mode", false));
                out.put("settings", st);
            } catch (Exception ignored) {}
        }
        return out.toString();
    }

    private void updateNotification() {
        String text = !sReady ? (sLastError.isEmpty() ? "正在连接中继..." : "重连中...")
                : !sPaired.isEmpty() ? "已连接主控" : !sPendingConfirm.isEmpty() ? "等待本机确认" : "已上线，等待配对";
        updateNotification(text);
    }

    private void updateNotification(String text) {
        NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm != null) {
            nm.notify(NOTIF_ID, buildNotification(text));
        }
    }

    private Notification buildNotification(String text) {
        Intent open = new Intent(this, MainActivity.class);
        int piFlags = PendingIntent.FLAG_UPDATE_CURRENT;
        if (Build.VERSION.SDK_INT >= 23) piFlags |= PendingIntent.FLAG_IMMUTABLE;
        PendingIntent pi = PendingIntent.getActivity(this, 0, open, piFlags);

        Notification.Builder b = Build.VERSION.SDK_INT >= 26
                ? new Notification.Builder(this, CHANNEL_ID)
                : new Notification.Builder(this);
        b.setContentTitle("AgentRelay")
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setContentText(text)
                .setSmallIcon(R.mipmap.ic_launcher)
                .setContentIntent(pi)
                .setOngoing(true);
        return b.build();
    }

    private void createChannel() {
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationChannel ch = new NotificationChannel(
                    CHANNEL_ID, "AgentRelay 服务", NotificationManager.IMPORTANCE_LOW);
            NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm != null) nm.createNotificationChannel(ch);
        }
    }

    private File resolveDefaultDir(String defaultDir, String configuredRoot, boolean rootMode) {
        if (configuredRoot != null && !configuredRoot.isEmpty()) {
            File f = new File(configuredRoot);
            if (f.isDirectory()) return f;
        }
        String chosen = (defaultDir != null && !defaultDir.isEmpty()) ? defaultDir : DEFAULT_ANDROID_DIR;
        File dl = new File(chosen);
        if (rootMode) {
            if (!dl.exists()) {
                try {
                    new ProcessBuilder("su", "-c", "mkdir -p " + shellQuote(chosen)).start().waitFor();
                } catch (Exception ignored) {}
            }
            return dl;
        }
        if (dl.isDirectory() && dl.canWrite()) {
            return dl;
        }
        File fallback = new File(DEFAULT_ANDROID_DIR);
        if (fallback.isDirectory() && fallback.canWrite()) {
            return fallback;
        }
        return getFilesDir();
    }

    private void loadTransfers() {
        synchronized (LOCK) {
            if (sTransfersLoaded) return;
            sTransfersLoaded = true;
            try {
                String raw = getSharedPreferences(PREFS, MODE_PRIVATE).getString(PREF_TRANSFERS, "[]");
                JSONArray arr = new JSONArray(raw);
                for (int i = 0; i < arr.length(); i++) {
                    sTransfers.add(arr.getJSONObject(i));
                }
            } catch (Exception ignored) {}
        }
    }

    private void trackTransfer(String msg) {
        Matcher mdel = PAT_DELETE.matcher(msg);
        if (mdel.find()) {
            String tag = mdel.group(1) != null ? mdel.group(1).trim() : "";
            if ("失败".equals(tag)) return;
            String delPath = normalizeAndroidPath(mdel.group(2));
            boolean rec = "true".equals(mdel.group(3));
            String mode = "回收站".equals(tag) ? "回收站" : "已删除";
            JSONArray snapshot = null;
            synchronized (LOCK) {
                boolean changed = false;
                for (JSONObject t : sTransfers) {
                    if (!"recv".equals(t.optString("dir")) || t.optBoolean("deleted", false)) continue;
                    String tp = normalizeAndroidPath(t.optString("path", ""));
                    if (tp.equals(delPath) || (rec && !delPath.isEmpty() && tp.startsWith(delPath + "/"))) {
                        try {
                            t.put("deleted", true);
                            t.put("delete_mode", mode);
                            changed = true;
                        } catch (Exception ignored) {}
                    }
                }
                if (changed) {
                    snapshot = new JSONArray();
                    for (JSONObject t : sTransfers) snapshot.put(t);
                }
            }
            if (snapshot != null) {
                getSharedPreferences(PREFS, MODE_PRIVATE).edit()
                        .putString(PREF_TRANSFERS, snapshot.toString()).apply();
            }
            String rawDel = mdel.group(2).trim();
            if (rawDel.startsWith("/sdcard/") || rawDel.startsWith("/storage/")) {
                try {
                    MediaScannerConnection.scanFile(this, new String[]{rawDel}, null, null);
                } catch (Exception ignored) {}
            }
            return;
        }

        String dir = null;
        String path = null;
        long size = -1;
        Matcher mu = PAT_UPLOAD_DONE.matcher(msg);
        Matcher mw = PAT_WRITE.matcher(msg);
        Matcher md = PAT_DOWNLOAD.matcher(msg);
        if (mu.find()) {
            dir = "recv";
            path = mu.group(1).trim();
            try { size = Long.parseLong(mu.group(2)); } catch (Exception ignored) {}
        } else if (mw.find()) {
            dir = "recv";
            path = mw.group(1).trim();
            try { size = Long.parseLong(mw.group(2)); } catch (Exception ignored) {}
        } else if (md.find()) {
            dir = "send";
            path = md.group(1).trim();
            try { size = Long.parseLong(md.group(2)); } catch (NumberFormatException ignored) {}
        } else {
            return;
        }

        String name = new File(path).getName();
        String ts = new java.text.SimpleDateFormat("HH:mm:ss", java.util.Locale.US).format(new java.util.Date());
        JSONArray snapshot = null;
        synchronized (LOCK) {
            try {
                JSONObject o = new JSONObject();
                o.put("dir", dir);
                o.put("completed", true);
                o.put("verified", "send".equals(dir) || mu.matches());
                o.put("name", name);
                o.put("path", path);
                o.put("size", size);
                o.put("time", ts);
                sTransfers.add(0, o);
                while (sTransfers.size() > 60) {
                    sTransfers.remove(sTransfers.size() - 1);
                }
                snapshot = new JSONArray();
                for (JSONObject t : sTransfers) snapshot.put(t);
            } catch (Exception ignored) {}
        }
        if (snapshot != null) {
            getSharedPreferences(PREFS, MODE_PRIVATE).edit()
                    .putString(PREF_TRANSFERS, snapshot.toString()).apply();
        }
        // Trigger MediaScanner so received files under /sdcard appear immediately in Gallery / File Manager.
        if ("recv".equals(dir) && path.startsWith("/sdcard/")) {
            try {
                MediaScannerConnection.scanFile(this, new String[]{path}, null, null);
            } catch (Exception ignored) {}
        }
    }

    public static void clearTransfers(Context ctx) {
        synchronized (LOCK) {
            sTransfers.clear();
        }
        ctx.getSharedPreferences(PREFS, MODE_PRIVATE).edit().remove(PREF_TRANSFERS).commit();
    }

    public static void clearLogs() {
        synchronized (LOCK) {
            sLogs.clear();
        }
    }

    private static String normalizeAndroidPath(String p) {
        String s = p == null ? "" : p.trim().replace('\\', '/');
        while (s.endsWith("/") && s.length() > 1) {
            s = s.substring(0, s.length() - 1);
        }
        if (s.startsWith("/storage/emulated/0/")) {
            s = "/sdcard/" + s.substring("/storage/emulated/0/".length());
        }
        return s;
    }

    private static String shellQuote(String s) {
        return "'" + s.replace("'", "'\\''") + "'";
    }
}
