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

    private static final Pattern PAT_ID = Pattern.compile("识别码\\s*\\(ID\\)\\s*:\\s*([0-9 ]+)");
    private static final Pattern PAT_CODE = Pattern.compile("验证码\\s*:\\s*([A-Z0-9-]+)");
    private static final Pattern PAT_LOG = Pattern.compile("^\\[(\\d\\d:\\d\\d:\\d\\d)\\]\\s*(.*)$");
    private static final Pattern PAT_CONFIRM = Pattern.compile("\\[确认\\]\\s*主控端\\s*(.+?)\\s*请求连接");
    private static final Pattern PAT_UPLOAD_DONE = Pattern.compile("^UPLOAD DONE\\s+(.+?)\\s+\\((\\d+)\\s+bytes\\)$");
    private static final Pattern PAT_WRITE = Pattern.compile("^WRITE\\s+(.+?)\\s+\\((\\d+)\\s+bytes\\)$");
    private static final Pattern PAT_DOWNLOAD = Pattern.compile("^DOWNLOAD START\\s+(.+)$");
    private static final Pattern PAT_DELETE = Pattern.compile("^DELETE\\s+(?:\\[([^\\]]+)\\]\\s+)?(.+?)(?:\\s+\\(recursive=(true|false)\\))?$");
    private static final String DEFAULT_ANDROID_DIR = "/sdcard/Download";
    private static final String PREF_TRANSFERS = "transfers_json";

    private static final Object LOCK = new Object();
    private static long sRunGen = 0;
    private static volatile boolean sRunning = false;
    private static volatile String sDeviceId = "";
    private static volatile String sAccessCode = "";
    private static volatile String sPaired = "";
    private static volatile String sPendingConfirm = "";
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
            final String serverKey = sp.getString("server_key", "").trim();
            final String rootDir = sp.getString("root_dir", "").trim();
            final String defaultDir = sp.getString("default_dir", DEFAULT_ANDROID_DIR).trim();
            final String staticCode = sp.getString("static_code", "").trim();
            final boolean insecure = sp.getBoolean("insecure_tls", false);
            final boolean readOnly = sp.getBoolean("read_only", false);
            final boolean confirm = sp.getBoolean("require_confirm", false);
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
            args.add("-server");
            args.add(server);
            if (!serverKey.isEmpty()) {
                args.add("-server-key");
                args.add(serverKey);
            }
            if (!rootDir.isEmpty()) {
                args.add("-root");
                args.add(rootDir);
            }
            if (!staticCode.isEmpty()) {
                args.add("-code");
                args.add(staticCode);
            }
            if (insecure) args.add("-insecure");
            if (readOnly) args.add("-readonly");
            if (confirm) args.add("-confirm");

            final long myGen = ++sRunGen;
            final Process prevProc = sProcess;
            final BufferedWriter prevIn = sStdin;
            sProcess = null;
            sStdin = null;

            sRunning = true;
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
                        sProcess = p;
                        sStdin = bw;
                    }

                    BufferedReader br = new BufferedReader(new InputStreamReader(p.getInputStream(), "UTF-8"));
                    String line;
                    while ((line = br.readLine()) != null) {
                        synchronized (LOCK) {
                            if (sRunGen != myGen) break;
                        }
                        parseLine(line);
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
        String line = raw.trim();
        if (line.isEmpty()) return;

        Matcher mid = PAT_ID.matcher(line);
        if (mid.find()) {
            sDeviceId = mid.group(1).trim();
            sLastError = "";
            updateNotification();
            return;
        }
        Matcher mcode = PAT_CODE.matcher(line);
        if (mcode.find()) {
            sAccessCode = mcode.group(1).trim();
            sLastError = "";
            updateNotification();
            return;
        }
        Matcher mconf = PAT_CONFIRM.matcher(line);
        if (mconf.find()) {
            sPendingConfirm = mconf.group(1).trim();
            appendLog("SAFE", line);
            return;
        }
        Matcher mlog = PAT_LOG.matcher(line);
        if (mlog.find()) {
            String ts = mlog.group(1);
            String msg = mlog.group(2);
            if (msg.startsWith("已连接主控端:")) {
                sPaired = msg.replace("已连接主控端:", "").trim();
                sPendingConfirm = "";
                sLastError = "";
                updateNotification();
            } else if (msg.startsWith("确认超时")) {
                sPendingConfirm = "";
            } else if (msg.startsWith("主控端已断开")) {
                sPaired = "";
                updateNotification();
            } else if (msg.startsWith("连接断开:")) {
                sPaired = "";
                sLastError = msg;
                updateNotification("重连中...");
            }
            String kind = classifyLog(msg);
            appendLogAt(ts, kind, msg);
            trackTransfer(msg);
            return;
        }
        // Surface any unexpected stderr/error lines instead of hiding them silently.
        if (!line.startsWith("=") && !line.startsWith("-") && !line.startsWith("操作:")
                && !line.startsWith("AgentRelay") && !line.startsWith("中继服务器")
                && !line.startsWith("权限模式") && !line.startsWith("目录限制")
                && !line.startsWith("默认 Shell")) {
            appendLog("INFO", line);
        }
    }

    private static String classifyLog(String msg) {
        if (msg.startsWith("EXEC ")) return "EXEC";
        if (msg.startsWith("READ ")) return "READ";
        if (msg.startsWith("WRITE ")) return "WRITE";
        if (msg.startsWith("UPLOAD ")) return "UPLOAD";
        if (msg.startsWith("DOWNLOAD ")) return "DOWNLOAD";
        if (msg.startsWith("DELETE ")) return "DELETE";
        if (msg.startsWith("MKDIR ")) return "MKDIR";
        if (msg.startsWith("[安全]")) return "SAFE";
        return "INFO";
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

    public static void respondConfirm(boolean allow) {
        synchronized (LOCK) {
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

    public static String getStateJson(Context ctx) {
        SharedPreferences sp = ctx.getSharedPreferences(PREFS, MODE_PRIVATE);
        JSONObject out = new JSONObject();
        synchronized (LOCK) {
            try {
                out.put("running", sRunning);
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
                st.put("server_key", sp.getString("server_key", ""));
                st.put("root_dir", sp.getString("root_dir", ""));
                st.put("default_dir", sp.getString("default_dir", DEFAULT_ANDROID_DIR));
                st.put("static_code", sp.getString("static_code", ""));
                st.put("insecure_tls", sp.getBoolean("insecure_tls", false));
                st.put("read_only", sp.getBoolean("read_only", false));
                st.put("require_confirm", sp.getBoolean("require_confirm", false));
                st.put("root_mode", sp.getBoolean("root_mode", false));
                out.put("settings", st);
            } catch (Exception ignored) {}
        }
        return out.toString();
    }

    private void updateNotification() {
        String text = sDeviceId.isEmpty()
                ? "正在连接中继..."
                : "识别码: " + sDeviceId + "  |  验证码: " + sAccessCode;
        if (!sPaired.isEmpty()) {
            text = "已连接: " + sPaired;
        }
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
