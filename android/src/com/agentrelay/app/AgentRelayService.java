package com.agentrelay.app;

import android.Manifest;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.media.MediaScannerConnection;
import android.os.Build;
import android.os.Environment;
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
    public static final String CHANNEL_ALERT_ID = "agentrelay_alert_channel";
    public static final int NOTIF_ID = 1001;
    public static final int ALERT_NOTIF_ID = 1002;
    public static final String PREFS = "agentrelay_prefs";
    private static final String TRUSTED_PEERS_FILE = "trusted_peers.json";
    private static final java.util.concurrent.ExecutorService INPUT_WRITER =
            java.util.concurrent.Executors.newSingleThreadExecutor();

    public static final String ACTION_START = "com.agentrelay.app.START";
    public static final String ACTION_STOP = "com.agentrelay.app.STOP";
    public static final String ACTION_RESTART = "com.agentrelay.app.RESTART";
    public static final String RUN_MODE_NORMAL = "normal";
    public static final String RUN_MODE_SHIZUKU = "shizuku";
    public static final String RUN_MODE_ROOT = "root";
    private static final String SHIZUKU_TMP_DIR = "/data/local/tmp/agentrelay-tmp";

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
    private static boolean sReadOnly, sFilesOnly, sRequireConfirm, sAllowDesktop, sDesktopActive;
    private static JSONArray sActive;
    private static JSONArray sTrustedPeers = new JSONArray();
    private static volatile String sPairedKeyId = "";
    private static volatile boolean sPairedTrusted = false;
    private static volatile boolean sPairedCanTrust = false;
    private static volatile JSONObject sSessionPerms;
    private static volatile String sSessionFsError = "";
    private static volatile boolean sSessionElevated = false;
    private static volatile int sActiveBindCount = 0;
    private static JSONObject sPendingElevation = null;
    private static volatile String sLastElevKey = "";
    private static JSONObject sLastBindOffer = null;
    private static volatile String sLastCmdError = "";
    private static volatile long sLastCmdErrorSeq = 0;
    private static volatile String sLastError = "";
    private static volatile boolean sStickyLastError = false;
    private static final List<JSONObject> sLogs = new ArrayList<>();
    private static final List<JSONObject> sTransfers = new ArrayList<>();
    private static volatile boolean sTransfersLoaded = false;
    private static volatile BufferedWriter sStdin = null;
    private static volatile Process sProcess = null;
    private static volatile String sRunningMode = RUN_MODE_NORMAL;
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
        if (ACTION_RESTART.equals(action)) {
            startForeground(NOTIF_ID, buildNotification("正在重启..."));
            startAgentProcess(true);
            return START_STICKY;
        }
        startForeground(NOTIF_ID, buildNotification("正在启动..."));
        startAgentProcess(false);
        return START_STICKY;
    }

    public static boolean hasAllFilesPermission(Context ctx) {
        if (Build.VERSION.SDK_INT >= 30) {
            return Environment.isExternalStorageManager();
        }
        return ctx.checkSelfPermission(Manifest.permission.READ_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED
                && ctx.checkSelfPermission(Manifest.permission.WRITE_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED;
    }

    public static boolean isBatteryOptimizationIgnored(Context ctx) {
        if (Build.VERSION.SDK_INT < 23) return true;
        try {
            PowerManager pm = (PowerManager) ctx.getSystemService(Context.POWER_SERVICE);
            return pm != null && pm.isIgnoringBatteryOptimizations(ctx.getPackageName());
        } catch (Throwable ignored) {
            return false;
        }
    }

    public static void refreshOverlay(Context ctx) {
        boolean show;
        boolean desktopAct;
        synchronized (LOCK) {
            show = sRunning && sReady && !sPaired.isEmpty();
            desktopAct = sDesktopActive;
        }
        ControlOverlay.update(ctx, show, desktopAct, () -> sendCommand("d"));
    }

    public static String getRunMode(SharedPreferences sp) {
        String mode = sp.getString("run_mode", "").trim().toLowerCase(java.util.Locale.US);
        if (RUN_MODE_SHIZUKU.equals(mode) || RUN_MODE_ROOT.equals(mode) || RUN_MODE_NORMAL.equals(mode)) {
            return mode;
        }
        return sp.getBoolean("root_mode", false) ? RUN_MODE_ROOT : RUN_MODE_NORMAL;
    }

    public static boolean isRunningNonRoot(Context ctx) {
        synchronized (LOCK) {
            return sRunning && RUN_MODE_NORMAL.equals(sRunningMode);
        }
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

    private void startAgentProcess(boolean forceRestart) {
        synchronized (LOCK) {
            if (!forceRestart && sRunning && sProcess != null) {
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
            final String runMode = getRunMode(sp);
            final boolean rootMode = RUN_MODE_ROOT.equals(runMode);
            final boolean shizukuMode = RUN_MODE_SHIZUKU.equals(runMode);
            final boolean allowDesktop = sp.getBoolean("allow_desktop", false) && (rootMode || shizukuMode) && !readOnly && rootDir.isEmpty();

            if (server.isEmpty()) {
                sLastError = "请先填写中继服务器地址";
                stopForeground(true);
                stopSelf();
                return;
            }
            if (shizukuMode) {
                String st = ShizukuClient.getStatus(this);
                if ("not_installed".equals(st)) {
                    sLastError = "未安装 Shizuku，请先安装并启动 Shizuku 或切换运行模式";
                    stopForeground(true);
                    stopSelf();
                    return;
                }
                if ("not_running".equals(st)) {
                    sLastError = "Shizuku 服务未运行，请先打开 Shizuku 并通过无线调试启动";
                    stopForeground(true);
                    stopSelf();
                    return;
                }
                if ("unauthorized".equals(st)) {
                    sLastError = "尚未授予 Shizuku 权限，请点击「去授权」后再启动被控";
                    stopForeground(true);
                    stopSelf();
                    return;
                }
            }

            final String binPath = new File(getApplicationInfo().nativeLibraryDir, "libagentrelay.so").getAbsolutePath();
            final String trustedPath = new File(getFilesDir(), TRUSTED_PEERS_FILE).getAbsolutePath();
            final JSONArray initialTrustedPeers;
            try {
                initialTrustedPeers = shizukuMode ? readTrustedPeersDiskStrict(this) : null;
            } catch (Exception e) {
                sLastError = "读取白名单失败，请检查文件或存储空间，未启动被控";
                stopForeground(true);
                stopSelf();
                return;
            }
            final String savedDeviceId = sp.getString("device_id", "").trim();
            final List<String> args = new ArrayList<>();
            args.add(binPath);
            args.add("-no-config");
            String instance = sp.getString("host_instance_id", "");
            if (instance.isEmpty()) {
                instance = java.util.UUID.randomUUID().toString();
                sp.edit().putString("host_instance_id", instance).apply();
            }
            args.add("-host-instance-id");
            args.add(instance);
            args.add("-server");
            args.add(server);
            args.add("-status-json");
            args.add("-credentials-stdin");
            if (shizukuMode) {
                args.add("-trusted-stdio");
            }
            args.add("-trusted-file");
            args.add(trustedPath);
            if (savedDeviceId.matches("\\d{9}")) {
                args.add("-id");
                args.add(savedDeviceId);
            }
            if (!rootDir.isEmpty()) {
                args.add("-root");
                args.add(rootDir);
            }
            if (!pin.isEmpty()) {
                args.add("-tls-pin");
                args.add(pin);
            }
            args.add(allowExec ? "-allow-exec" : "-files-only");
            if (allowDesktop) args.add("-allow-desktop");
            if (readOnly) args.add("-readonly");
            args.add(confirm ? "-confirm" : "-unattended");

            final long myGen = ++sRunGen;
            final Process prevProc = sProcess;
            final BufferedWriter prevIn = sStdin;
            final String prevMode = sRunningMode;
            sProcess = null;
            sStdin = null;
            sRunningMode = runMode;

            sRunning = true;
            sReady = false;
            sRotations = 0;
            sDeviceId = "";
            sAccessCode = "";
            sPaired = "";
            sDesktopActive = false;
            sPendingConfirm = "";
            sPairedKeyId = "";
            sPairedTrusted = false;
            sPairedCanTrust = false;
            sSessionElevated = false;
            sActiveBindCount = 0;
            sSessionPerms = null;
            sSessionFsError = "";
            sPendingElevation = null;
            sLastElevKey = "";
            sLastBindOffer = null;
            sLastError = "";
            sStickyLastError = false;
            String modeLabel = rootMode ? "Root" : (shizukuMode ? "Shizuku" : "普通");
            appendLog("INFO", "启动 AgentRelay (" + modeLabel + "模式)...");
            if (!rootMode && !shizukuMode && !hasAllFilesPermission(this)) {
                appendLog("SAFE", "未授予「所有文件访问权限」，非 Root 模式下外部存储文件列表可能为空，请前往授权后重启被控");
            }

            if (wakeLock != null && !wakeLock.isHeld()) {
                wakeLock.acquire();
            }

            workerThread = new Thread(() -> {
                // Ensure any previous process (including orphaned root/shizuku children) is terminated before spawning the new one.
                if (prevIn != null || prevProc != null) {
                    terminatePair(prevIn, prevProc, prevMode);
                } else if (rootMode || shizukuMode) {
                    killOrphanPrivilegedAgent(runMode);
                }
                synchronized (LOCK) {
                    if (sRunGen != myGen) return;
                }
                try {
                    File defaultWorkDir = resolveDefaultDir(defaultDir, rootDir, rootMode, shizukuMode);
                    final String hostModel = (Build.MODEL != null && !Build.MODEL.trim().isEmpty()) ? Build.MODEL.trim() : "Android";
                    Process p;
                    if (shizukuMode) {
                        StringBuilder cmd = new StringBuilder();
                        cmd.append("mkdir -p ").append(shellQuote(SHIZUKU_TMP_DIR))
                           .append(" && chmod 700 ").append(shellQuote(SHIZUKU_TMP_DIR)).append(" 2>/dev/null || true; ")
                           .append("mkdir -p ").append(shellQuote(defaultWorkDir.getAbsolutePath())).append(" 2>/dev/null || true; ")
                           .append("cd ").append(shellQuote(defaultWorkDir.getAbsolutePath()))
                           .append(" && TMPDIR=").append(shellQuote(SHIZUKU_TMP_DIR))
                           .append(" HOME=").append(shellQuote(defaultWorkDir.getAbsolutePath()))
                           .append(" AGENTRELAY_HOSTNAME=").append(shellQuote(hostModel))
                           .append(" exec ");
                        for (int i = 0; i < args.size(); i++) {
                            if (i > 0) cmd.append(' ');
                            cmd.append(shellQuote(args.get(i)));
                        }
                        cmd.append(" 2>&1");
                        p = ShizukuClient.newProcess(new String[]{"sh", "-c", cmd.toString()}, null, null);
                    } else if (rootMode) {
                        StringBuilder cmd = new StringBuilder();
                        cmd.append("cd ").append(shellQuote(defaultWorkDir.getAbsolutePath()))
                           .append(" && AGENTRELAY_HOSTNAME=").append(shellQuote(hostModel)).append(' ');
                        for (int i = 0; i < args.size(); i++) {
                            if (i > 0) cmd.append(' ');
                            cmd.append(shellQuote(args.get(i)));
                        }
                        ProcessBuilder pb = new ProcessBuilder("su", "-c", cmd.toString());
                        pb.environment().put("HOME", defaultWorkDir.getAbsolutePath());
                        pb.environment().put("TMPDIR", getCacheDir().getAbsolutePath());
                        pb.environment().put("AGENTRELAY_HOSTNAME", hostModel);
                        pb.directory(defaultWorkDir);
                        pb.redirectErrorStream(true);
                        p = pb.start();
                    } else {
                        ProcessBuilder pb = new ProcessBuilder(args);
                        pb.environment().put("HOME", defaultWorkDir.getAbsolutePath());
                        pb.environment().put("TMPDIR", getCacheDir().getAbsolutePath());
                        pb.environment().put("AGENTRELAY_HOSTNAME", hostModel);
                        pb.directory(defaultWorkDir);
                        pb.redirectErrorStream(true);
                        p = pb.start();
                    }
                    BufferedWriter bw = new BufferedWriter(new OutputStreamWriter(p.getOutputStream(), "UTF-8"));
                    synchronized (LOCK) {
                        if (sRunGen != myGen) {
                            terminatePair(bw, p, runMode);
                            return;
                        }
                        JSONObject creds = new JSONObject()
                                .put("server_key", serverKey)
                                .put("static_code", staticCode);
                        if (shizukuMode && initialTrustedPeers != null) {
                            creds.put("trusted_peers", initialTrustedPeers);
                        }
                        bw.write(creds.toString());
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
                            synchronized (LOCK) { sLastError = "Root 授权被拒绝，请在 Magisk/KernelSU 中授权或关闭 Root 模式"; }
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
                        if (rootMode && msg.contains("su")) {
                            msg = "未检测到 Root (su)，请在设置中关闭「Root 模式运行」";
                        }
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
                            sDesktopActive = false;
                            sPendingConfirm = "";
                            sPairedKeyId = "";
                            sPairedTrusted = false;
                            sPairedCanTrust = false;
                            sSessionElevated = false;
                            sActiveBindCount = 0;
                            sSessionPerms = null;
                            sSessionFsError = "";
                            sPendingElevation = null;
                            sLastElevKey = "";
                            sLastBindOffer = null;
                            shouldClear = true;
                        }
                    }
                    if (shouldClear) {
                        if (wakeLock != null && wakeLock.isHeld()) {
                            try { wakeLock.release(); } catch (Exception ignored) {}
                        }
                        ControlOverlay.hide();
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
            String evt = state.optString("event", "");
            if ("bind_offer".equals(evt)) {
                sLastBindOffer = state.optJSONObject("offer");
                return;
            }
            if ("cmd_error".equals(evt)) {
                sLastCmdError = state.optString("error", "");
                sLastCmdErrorSeq++;
                if (!sLastCmdError.isEmpty()) {
                    appendLog("SAFE", sLastCmdError);
                }
                return;
            }
            if ("trusted_peers_sync".equals(evt)) {
                JSONObject reply = TrustedPeerStore.persist(getFilesDir(), TRUSTED_PEERS_FILE, state);
                if (!reply.getBoolean("ok")) {
                    sLastError = "未能保存白名单，请核对原有权限并重试";
                    sStickyLastError = true;
                }
                sendLineLocked(reply.toString());
                return;
            }
            if (!state.has("ready")) return;
            sReady = state.getBoolean("ready");
            sActive = state.optJSONArray("active_transfers");
            sReadOnly = state.optBoolean("read_only", true);
            sFilesOnly = state.optBoolean("files_only", true);
            sRequireConfirm = state.optBoolean("require_confirm", true);
            sAllowDesktop = state.optBoolean("allow_desktop", false);
            sDesktopActive = state.optBoolean("desktop_active", false);
            sRotations = state.optLong("rotations");
            sDeviceId = sReady ? state.optString("formatted_id") : "";
            sAccessCode = sReady ? state.optString("formatted_code") : "";
            if (sReady) {
                String rawId = state.optString("device_id", "").replaceAll("\\D", "");
                if (rawId.length() == 9) {
                    SharedPreferences sp = getSharedPreferences(PREFS, MODE_PRIVATE);
                    if (!rawId.equals(sp.getString("device_id", ""))) {
                        sp.edit().putString("device_id", rawId).apply();
                    }
                }
            }
            sPaired = state.optString("paired");
            String goErr = state.optString("last_error");
            if (!sStickyLastError || !goErr.isEmpty()) {
                sLastError = goErr;
            }
            JSONArray tp = state.optJSONArray("trusted_peers");
            sTrustedPeers = tp != null ? tp : new JSONArray();
            sPairedKeyId = state.optString("paired_key_id", "");
            sPairedTrusted = state.optBoolean("paired_trusted", false);
            sPairedCanTrust = state.optBoolean("paired_can_trust", false);
            sSessionPerms = state.optJSONObject("session_perms");
            sSessionFsError = state.optString("session_fs_error", "");
            sSessionElevated = state.optBoolean("session_elevated", false);
            sActiveBindCount = state.optInt("active_bind_count", 0);
            if (sActiveBindCount == 0 && sLastBindOffer != null && System.currentTimeMillis() > sLastBindOffer.optLong("expires_at", 0)) {
                sLastBindOffer = null;
            }
            JSONObject pending = state.optJSONObject("pending_confirm");
            sDeadline = pending == null ? 0 : pending.optLong("expires_at");
            sPendingConfirm = pending == null ? "" : pending.optString("client_name") + " (" + pending.optString("remote_addr") + ") " + pending.optString("scope", "");

            JSONObject pendElev = state.optJSONObject("pending_elevation");
            sPendingElevation = pendElev;
            if (pendElev != null) {
                String ekey = pendElev.optLong("expires_at") + "|" + pendElev.optString("client_name") + "|" + pendElev.optString("requested_at");
                if (!ekey.equals(sLastElevKey)) {
                    sLastElevKey = ekey;
                    postAlertNotification("收到单次提权申请",
                            pendElev.optString("client_name", "主控端") + " 申请临时提升本次会话权限，请点击处理");
                }
            } else {
                if (!sLastElevKey.isEmpty()) {
                    sLastElevKey = "";
                    cancelAlertNotification();
                }
            }

            JSONArray logs = state.optJSONArray("logs");
            if (logs != null) for (int i = 0; i < logs.length(); i++) {
                JSONObject entry = logs.getJSONObject(i);
                String msg = entry.optString("message");
                appendLogAt(entry.optString("time"), entry.optString("kind"), msg);
                trackTransfer(msg);
            }
            updateNotification();
            ControlOverlay.update(this, sRunning && sReady && !sPaired.isEmpty(), sDesktopActive, () -> sendCommand("d"));
        } catch (org.json.JSONException e) {
            String trimmed = raw == null ? "" : raw.trim();
            if (trimmed.isEmpty()) return;
            android.util.Log.w("AgentRelay", "non-json agent output: " + trimmed);
            appendLog("SAFE", trimmed);
            if (!sReady) {
                sLastError = trimmed.length() > 160 ? trimmed.substring(0, 160) : trimmed;
            }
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
        final String oldMode;
        synchronized (LOCK) {
            sRunGen++;
            oldProc = sProcess;
            oldIn = sStdin;
            oldMode = sRunningMode;
            sRunning = false;
            sReady = false;
            sDeviceId = "";
            sAccessCode = "";
            sProcess = null;
            sStdin = null;
            sPaired = "";
            sDesktopActive = false;
            sPendingConfirm = "";
            sPairedKeyId = "";
            sPairedTrusted = false;
            sPairedCanTrust = false;
            sSessionElevated = false;
            sActiveBindCount = 0;
            sSessionPerms = null;
            sSessionFsError = "";
            sPendingElevation = null;
            sLastElevKey = "";
            sLastBindOffer = null;
            sLastError = "";
            sStickyLastError = false;
        }
        cancelAlertNotification();
        ControlOverlay.hide();
        if (oldIn != null || oldProc != null) {
            new Thread(() -> terminatePair(oldIn, oldProc, oldMode), "AgentRelayStopper").start();
        }
        if (wakeLock != null && wakeLock.isHeld()) {
            try { wakeLock.release(); } catch (Exception ignored) {}
        }
    }

    private static void terminatePair(BufferedWriter bw, Process p, String runMode) {
        if (bw != null) {
            try { bw.write("q\n"); bw.flush(); } catch (Exception ignored) {}
            try { bw.close(); } catch (Exception ignored) {}
        }
        if (p != null) {
            try { Thread.sleep(120); } catch (InterruptedException ignored) {}
            try { p.destroy(); } catch (Exception ignored) {}
            try { p.destroyForcibly(); } catch (Exception ignored) {}
        }
        if (RUN_MODE_ROOT.equals(runMode) || RUN_MODE_SHIZUKU.equals(runMode)) {
            killOrphanPrivilegedAgent(runMode);
        }
    }

    private static void killOrphanPrivilegedAgent(String runMode) {
        final String cmd = "pkill -f 'libagentrelay\\.so.*-status-json' 2>/dev/null || true";
        try {
            // Only terminate host agent instances (-status-json), never the -ctrl-bridge process.
            if (RUN_MODE_SHIZUKU.equals(runMode)) {
                if (ShizukuClient.isBinderAlive() && ShizukuClient.checkPermission()) {
                    Process kp = ShizukuClient.newProcess(new String[]{"sh", "-c", cmd}, null, null);
                    kp.waitFor();
                }
            } else if (RUN_MODE_ROOT.equals(runMode)) {
                Process kp = new ProcessBuilder("su", "-c", cmd).start();
                kp.waitFor();
            }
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

    public static void respondElevation(boolean allow, long expectedExpires) {
        synchronized (LOCK) {
            if (sPendingElevation == null) return;
            long exp = sPendingElevation.optLong("expires_at", 0);
            if (expectedExpires > 0 && exp != expectedExpires) return;
            sPendingElevation = null;
            sLastElevKey = "";
            try {
                sendLineLocked(new JSONObject().put("cmd", "elevation_respond").put("allow", allow).toString());
            } catch (Exception ignored) {}
        }
        AgentRelayService inst = sInstance;
        if (inst != null) inst.cancelAlertNotification();
        appendLog("SAFE", allow ? "已批准本次会话临时提权" : "已拒绝本次会话提权申请");
    }

    public static void revokeElevation() {
        synchronized (LOCK) {
            try {
                sendLineLocked(new JSONObject().put("cmd", "elevation_revoke").toString());
            } catch (Exception ignored) {}
        }
    }

    public static void trustCurrentPeer(String name) {
        synchronized (LOCK) {
            if (sRunning && sStdin == null) {
                reportWhitelistError(new IllegalStateException("服务正在启动，请稍后重试"));
                return;
            }
            try {
                sendLineLocked(new JSONObject()
                        .put("cmd", "trust_current")
                        .put("name", name == null ? "" : name.trim())
                        .put("use_default", true)
                        .toString());
            } catch (Exception error) { reportWhitelistError(error); }
        }
    }

    public static void createBindOffer(String json) {
        synchronized (LOCK) {
            sLastBindOffer = null;
            try {
                JSONObject o = new JSONObject(json == null ? "{}" : json);
                o.put("cmd", "bind_offer");
                sendLineLocked(o.toString());
            } catch (Exception ignored) {}
        }
    }

    public static void clearBindOffers() {
        synchronized (LOCK) {
            sLastBindOffer = null;
            try {
                sendLineLocked(new JSONObject().put("cmd", "bind_clear").toString());
            } catch (Exception ignored) {}
        }
    }

    public static void updateWhitelistPeer(Context ctx, String json) {
        try {
            JSONObject o = new JSONObject(json == null ? "{}" : json);
            synchronized (LOCK) {
                if (sRunning && sStdin == null) {
                    reportWhitelistError(new IllegalStateException("服务正在启动，请稍后重试"));
                    return;
                }
                if (sRunning) {
                    o.put("cmd", "whitelist_update");
                    sendLineLocked(o.toString());
                    return;
                }
                String kid = o.optString("key_id", "").trim().toLowerCase(java.util.Locale.US);
                String name = o.optString("name", "").trim();
                JSONObject perms = o.optJSONObject("permissions");
                JSONArray list = readTrustedPeersDiskStrict(ctx);
                for (int i = 0; i < list.length(); i++) {
                    JSONObject p = list.getJSONObject(i);
                    if (kid.equalsIgnoreCase(p.optString("key_id", ""))) {
                        if (!name.isEmpty()) p.put("name", name);
                        if (perms != null) p.put("permissions", perms);
                        writeTrustedPeersDisk(ctx, list);
                        sTrustedPeers = list;
                        break;
                    }
                }
            }
        } catch (Exception error) { reportWhitelistError(error); }
    }

    public static void removeWhitelistPeer(Context ctx, String keyId) {
        String kid = keyId == null ? "" : keyId.trim().toLowerCase(java.util.Locale.US);
        if (kid.isEmpty()) return;
        synchronized (LOCK) {
            if (sRunning && sStdin == null) {
                reportWhitelistError(new IllegalStateException("服务正在启动，请稍后重试"));
                return;
            }
            if (sRunning) {
                try {
                    sendLineLocked(new JSONObject().put("cmd", "whitelist_remove").put("key_id", kid).toString());
                } catch (Exception error) { reportWhitelistError(error); }
                return;
            }
            try {
                JSONArray list = readTrustedPeersDiskStrict(ctx);
                JSONArray next = new JSONArray();
                for (int i = 0; i < list.length(); i++) {
                    JSONObject p = list.getJSONObject(i);
                    if (!kid.equalsIgnoreCase(p.optString("key_id", ""))) {
                        next.put(p);
                    }
                }
                writeTrustedPeersDisk(ctx, next);
                sTrustedPeers = next;
            } catch (Exception error) { reportWhitelistError(error); }
        }
    }

    private static JSONArray readTrustedPeersDiskStrict(Context ctx) throws Exception {
        File f = new File(ctx.getFilesDir(), TRUSTED_PEERS_FILE);
        if (!f.exists()) return new JSONArray();
        try (java.io.FileInputStream fis = new java.io.FileInputStream(f);
             java.io.ByteArrayOutputStream bos = new java.io.ByteArrayOutputStream()) {
            byte[] buf = new byte[8192];
            int n;
            int total = 0;
            while ((n = fis.read(buf)) > 0) {
                total += n;
                if (total > 1024 * 1024) {
                    throw new java.io.IOException("trusted_peers.json exceeds 1 MiB limit");
                }
                bos.write(buf, 0, n);
            }
            String text = bos.toString("UTF-8").trim();
            if (text.isEmpty()) return new JSONArray();
            return new JSONArray(text);
        }
    }

    private static JSONArray readTrustedPeersDisk(Context ctx) {
        try {
            return readTrustedPeersDiskStrict(ctx);
        } catch (Exception ignored) {
            return new JSONArray();
        }
    }

    private static void reportWhitelistError(Exception error) {
        synchronized (LOCK) {
            sLastCmdError = "白名单保存失败，请检查存储空间和权限: " + error.getMessage();
            sLastCmdErrorSeq++;
        }
    }

    private static void writeTrustedPeersDisk(Context ctx, JSONArray list) throws Exception {
        TrustedPeerStore.write(ctx.getFilesDir(), TRUSTED_PEERS_FILE, list);
    }

    public static void sendCommand(String cmd) {
        synchronized (LOCK) {
            sendLineLocked(cmd);
        }
    }

    private static void sendLineLocked(String line) {
        if (sStdin == null) return;
        final BufferedWriter bw = sStdin;
        INPUT_WRITER.execute(() -> {
            try {
                bw.write(line + "\n");
                bw.flush();
            } catch (Exception error) {
                synchronized (LOCK) {
                    if (bw == sStdin) {
                        sLastCmdError = "发送指令失败，请检查被控状态及白名单";
                        sLastCmdErrorSeq++;
                    }
                }
            }
        });
    }

    public static String getStateJson(Context ctx, boolean includeCredentials) {
        SharedPreferences sp = ctx.getSharedPreferences(PREFS, MODE_PRIVATE);
        final boolean storageGranted = hasAllFilesPermission(ctx);
        final boolean overlayGranted = ControlOverlay.canDraw(ctx);
        final boolean batteryIgnored = isBatteryOptimizationIgnored(ctx);
        final String shizukuStatus = ShizukuClient.getStatus(ctx);
        final int shizukuUid = ShizukuClient.getUid();
        JSONObject out = new JSONObject();
        synchronized (LOCK) {
            try {
                out.put("running", sRunning);
                out.put("storage_granted", storageGranted);
                out.put("overlay_granted", overlayGranted);
                out.put("battery_ignored", batteryIgnored);
                out.put("shizuku_status", shizukuStatus);
                out.put("shizuku_uid", shizukuUid);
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
                    out.put("allow_desktop", sAllowDesktop);
                }
                out.put("ready", sReady);
                out.put("rotations", sRotations);
                out.put("device_id", sDeviceId);
                out.put("access_code", sAccessCode);
                out.put("paired", sPaired);
                out.put("pending_confirm", sPendingConfirm);
                out.put("pending_elevation", sPendingElevation != null ? sPendingElevation : JSONObject.NULL);
                out.put("paired_key_id", sPairedKeyId);
                out.put("paired_trusted", sPairedTrusted);
                out.put("paired_can_trust", sPairedCanTrust);
                if (!sPaired.isEmpty()) {
                    out.put("session_perms", sSessionPerms);
                    out.put("session_fs_error", sSessionFsError);
                }
                out.put("session_elevated", sSessionElevated);
                out.put("active_bind_count", sActiveBindCount);
                out.put("trusted_peers", sRunning ? sTrustedPeers : readTrustedPeersDisk(ctx));
                out.put("last_bind_offer", sLastBindOffer != null ? sLastBindOffer : JSONObject.NULL);
                out.put("last_cmd_error", sLastCmdError);
                out.put("last_cmd_error_seq", sLastCmdErrorSeq);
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
                st.put("start_on_boot", sp.getBoolean("start_on_boot", false));
                st.put("start_on_open", sp.getBoolean("start_on_open", false));
                st.put("launch_error", sp.getString("launch_error", ""));
                st.put("allow_exec", sp.getBoolean("allow_exec", false));
                st.put("allow_desktop", sp.getBoolean("allow_desktop", false));
                st.put("read_only", sp.getBoolean("read_only", false));
                st.put("require_confirm", sp.getBoolean("require_confirm", true));
                String rm = getRunMode(sp);
                st.put("run_mode", rm);
                st.put("root_mode", RUN_MODE_ROOT.equals(rm));
                out.put("settings", st);
            } catch (Exception ignored) {}
        }
        return out.toString();
    }

    private void updateNotification() {
        String text = !sReady ? (sLastError.isEmpty() ? "正在连接中继..." : "重连中...")
                : sPendingElevation != null ? "收到单次提权申请"
                : !sPaired.isEmpty() ? "已连接主控"
                : !sPendingConfirm.isEmpty() ? "等待本机确认" : "已上线，等待配对";
        updateNotification(text);
    }

    private void postAlertNotification(String title, String text) {
        try {
            NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm == null) return;
            Intent open = new Intent(this, MainActivity.class);
            open.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
            int piFlags = PendingIntent.FLAG_UPDATE_CURRENT;
            if (Build.VERSION.SDK_INT >= 23) piFlags |= PendingIntent.FLAG_IMMUTABLE;
            PendingIntent pi = PendingIntent.getActivity(this, 2, open, piFlags);

            Notification.Builder b = Build.VERSION.SDK_INT >= 26
                    ? new Notification.Builder(this, CHANNEL_ALERT_ID)
                    : new Notification.Builder(this);
            b.setContentTitle(title)
                    .setContentText(text)
                    .setSmallIcon(R.mipmap.ic_launcher)
                    .setContentIntent(pi)
                    .setAutoCancel(true);
            if (Build.VERSION.SDK_INT < 26) {
                b.setPriority(Notification.PRIORITY_HIGH);
            }
            nm.notify(ALERT_NOTIF_ID, b.build());
        } catch (Exception ignored) {}
    }

    private void cancelAlertNotification() {
        try {
            NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm != null) nm.cancel(ALERT_NOTIF_ID);
        } catch (Exception ignored) {}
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
            NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm == null) return;
            NotificationChannel ch = new NotificationChannel(
                    CHANNEL_ID, "AgentRelay 服务", NotificationManager.IMPORTANCE_LOW);
            nm.createNotificationChannel(ch);
            NotificationChannel alert = new NotificationChannel(
                    CHANNEL_ALERT_ID, "AgentRelay 安全确认", NotificationManager.IMPORTANCE_HIGH);
            nm.createNotificationChannel(alert);
        }
    }

    private File resolveDefaultDir(String defaultDir, String configuredRoot, boolean rootMode, boolean shizukuMode) {
        if (configuredRoot != null && !configuredRoot.isEmpty()) {
            File f = new File(configuredRoot);
            if (f.isDirectory() || rootMode || shizukuMode) return f;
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
        if (shizukuMode) {
            return dl;
        }
        if (!dl.exists()) {
            dl.mkdirs();
        }
        if (dl.isDirectory() && dl.canWrite()) {
            return dl;
        }
        File fallback = new File(DEFAULT_ANDROID_DIR);
        if (!fallback.exists()) {
            fallback.mkdirs();
        }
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
