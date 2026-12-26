package com.agentrelay.app;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.ActivityInfo;
import android.media.MediaScannerConnection;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.provider.Settings;
import android.view.View;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputConnection;
import android.graphics.Rect;
import android.view.WindowManager;
import android.webkit.JavascriptInterface;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.widget.Toast;

import org.json.JSONObject;

public class MainActivity extends Activity {
    private static final int REQ_PICK_DIR = 2001;
    private static final int REQ_PICK_FILES = 2002;
    private static final int REQ_STORAGE_PERM = 2003;
    private WebView webView;
    private String pendingPickTarget = "";
    private ValueCallback<Uri[]> filePathCallback;
    private final RemoteBridgeManager remoteBridge = new RemoteBridgeManager();
    private boolean immersiveFullscreen = false;
    private boolean lastStorageGranted = false;
    private final Runnable shizukuListener = () -> {
        if (webView != null) {
            webView.post(() -> webView.evaluateJavascript("window.poll && window.poll()", null));
        }
    };

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        webView = new WebView(this) {
            @Override
            public InputConnection onCreateInputConnection(EditorInfo info) {
                InputConnection connection = super.onCreateInputConnection(info);
                if (immersiveFullscreen) {
                    info.imeOptions |= EditorInfo.IME_FLAG_NO_EXTRACT_UI | EditorInfo.IME_FLAG_NO_FULLSCREEN;
                }
                return connection;
            }
        };
        // Immersive WebViews may retain their full height when the IME opens.
        webView.getViewTreeObserver().addOnGlobalLayoutListener(new android.view.ViewTreeObserver.OnGlobalLayoutListener() {
            int previous = -1;
            final Rect bounds = new Rect();
            final int[] location = new int[2];
            public void onGlobalLayout() {
                if (!immersiveFullscreen) { previous = -1; return; }
                webView.getWindowVisibleDisplayFrame(bounds);
                webView.getLocationOnScreen(location);
                int height = Math.min(webView.getHeight(), bounds.bottom - location[1]);
                if (height > 0 && height != previous) {
                    previous = height;
                    webView.evaluateJavascript("window.rmNativeViewport && window.rmNativeViewport(" + height + ")", null);
                }
            }
        });
        WebSettings s = webView.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(true);
        webView.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback, FileChooserParams params) {
                if (filePathCallback != null) {
                    filePathCallback.onReceiveValue(null);
                }
                filePathCallback = callback;
                try {
                    Intent intent = new Intent(Intent.ACTION_GET_CONTENT);
                    intent.addCategory(Intent.CATEGORY_OPENABLE);
                    intent.setType("*/*");
                    intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
                    startActivityForResult(Intent.createChooser(intent, "选择要上传的文件"), REQ_PICK_FILES);
                    return true;
                } catch (Exception e) {
                    filePathCallback = null;
                    Toast.makeText(MainActivity.this, "无法打开文件选择器", Toast.LENGTH_SHORT).show();
                    return false;
                }
            }
        });
        applyTheme(getSharedPreferences(AgentRelayService.PREFS, MODE_PRIVATE).getString("theme", "system"));
        lastStorageGranted = AgentRelayService.hasAllFilesPermission(this);
        ShizukuClient.addStateListener(shizukuListener);
        webView.addJavascriptInterface(new Bridge(), "AndroidBridge");
        setContentView(webView);
        webView.loadUrl("file:///android_asset/index.html");
        if (savedInstanceState == null) BootReceiver.startIfEnabled(this, "start_on_open");
    }

    @Override
    protected void onResume() {
        super.onResume();
        checkStorageGrantTransition();
        AgentRelayService.refreshOverlay(this);
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == REQ_STORAGE_PERM) {
            checkStorageGrantTransition();
        }
    }

    private void checkStorageGrantTransition() {
        boolean granted = AgentRelayService.hasAllFilesPermission(this);
        if (granted && !lastStorageGranted) {
            if (AgentRelayService.isRunningNonRoot(this)) {
                Intent i = new Intent(this, AgentRelayService.class);
                i.setAction(AgentRelayService.ACTION_RESTART);
                if (Build.VERSION.SDK_INT >= 26) {
                    startForegroundService(i);
                } else {
                    startService(i);
                }
                Toast.makeText(this, "已授予所有文件访问权限，正在重启被控生效", Toast.LENGTH_SHORT).show();
            } else {
                Toast.makeText(this, "已授予所有文件访问权限", Toast.LENGTH_SHORT).show();
            }
        }
        lastStorageGranted = granted;
        if (webView != null) {
            webView.post(() -> webView.evaluateJavascript("window.poll && window.poll()", null));
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQ_PICK_FILES) {
            if (filePathCallback != null) {
                Uri[] uris = null;
                if (resultCode == RESULT_OK && data != null) {
                    if (data.getClipData() != null) {
                        ClipData clip = data.getClipData();
                        uris = new Uri[clip.getItemCount()];
                        for (int i = 0; i < clip.getItemCount(); i++) {
                            uris[i] = clip.getItemAt(i).getUri();
                        }
                    } else if (data.getData() != null) {
                        uris = new Uri[]{ data.getData() };
                    }
                }
                filePathCallback.onReceiveValue(uris);
                filePathCallback = null;
            }
            return;
        }
        if (requestCode == REQ_PICK_DIR && resultCode == RESULT_OK && data != null) {
            Uri tree = data.getData();
            String resolved = treeUriToPath(tree);
            if (resolved != null && !resolved.isEmpty() && webView != null) {
                final String t = pendingPickTarget.replace("'", "");
                final String p = resolved.replace("\\", "\\\\").replace("'", "\\'");
                webView.post(() -> webView.evaluateJavascript(
                        "window.onFolderPicked && window.onFolderPicked('" + t + "','" + p + "')", null));
            }
        }
    }

    private String treeUriToPath(Uri uri) {
        if (uri == null) return "";
        try {
            String docId = android.provider.DocumentsContract.getTreeDocumentId(uri);
            if (docId == null) return "";
            String[] parts = docId.split(":", 2);
            if (parts.length == 2) {
                String type = parts[0];
                String rel = parts[1];
                if ("primary".equalsIgnoreCase(type)) {
                    String base = Environment.getExternalStorageDirectory().getAbsolutePath();
                    return rel.isEmpty() ? base : base + "/" + rel;
                }
                return "/storage/" + type + (rel.isEmpty() ? "" : "/" + rel);
            }
        } catch (Exception ignored) {}
        return "";
    }

    @Override
    public void onBackPressed() {
        if (immersiveFullscreen && webView != null) {
            webView.post(() -> webView.evaluateJavascript(
                    "(window.handleMobileRemoteBack ? window.handleMobileRemoteBack() : (window.exitMobileRemoteFullscreen && window.exitMobileRemoteFullscreen()))", null));
            return;
        }
        super.onBackPressed();
    }

    @Override
    protected void onDestroy() {
        ShizukuClient.removeStateListener(shizukuListener);
        remoteBridge.stop();
        if (filePathCallback != null) {
            filePathCallback.onReceiveValue(null);
            filePathCallback = null;
        }
        if (webView != null) {
            webView.destroy();
        }
        super.onDestroy();
    }

    private void applyTheme(String theme) {
        boolean night = (getResources().getConfiguration().uiMode &
                android.content.res.Configuration.UI_MODE_NIGHT_MASK) ==
                android.content.res.Configuration.UI_MODE_NIGHT_YES;
        boolean dark = "dark".equals(theme) || ("system".equals(theme) && night);
        int color = dark ? 0xFF1B2029 : 0xFFFFFFFF;
        getWindow().setStatusBarColor(color);
        getWindow().setNavigationBarColor(Build.VERSION.SDK_INT >= 26 ? color : 0xFF11141A);
        int flags = dark ? 0 : android.view.View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
        if (!dark && Build.VERSION.SDK_INT >= 26) flags |= android.view.View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
        getWindow().getDecorView().setSystemUiVisibility(flags);
        webView.setBackgroundColor(dark ? 0xFF11141A : 0xFFF2F6FB);
    }

    private class Bridge {
        @JavascriptInterface
        public void setTheme(String theme) {
            if (!"dark".equals(theme) && !"light".equals(theme) && !"system".equals(theme)) return;
            getSharedPreferences(AgentRelayService.PREFS, MODE_PRIVATE).edit().putString("theme", theme).apply();
            runOnUiThread(() -> applyTheme(theme));
        }

        @JavascriptInterface
        public void pauseTransfer(String id, boolean paused) {
            if (id != null && id.matches("[a-f0-9]{24}"))
                AgentRelayService.sendCommand((paused ? "pause " : "resume ") + id);
        }

        @JavascriptInterface
        public void setConfirmation(boolean required) {
            getSharedPreferences(AgentRelayService.PREFS, MODE_PRIVATE).edit().putBoolean("require_confirm", required).apply();
        }

        @JavascriptInterface
        public String getState() {
            return AgentRelayService.getStateJson(MainActivity.this, true);
        }

        @JavascriptInterface
        public String getStatus() {
            return AgentRelayService.getStateJson(MainActivity.this, false);
        }

        @JavascriptInterface
        public boolean hasStoragePermission() {
            return AgentRelayService.hasAllFilesPermission(MainActivity.this);
        }

        @JavascriptInterface
        public String getShizukuStatus() {
            return ShizukuClient.getStatus(MainActivity.this);
        }

        @JavascriptInterface
        public void requestShizukuPermission() {
            runOnUiThread(() -> {
                String st = ShizukuClient.getStatus(MainActivity.this);
                if ("ready".equals(st)) {
                    Toast.makeText(MainActivity.this, "Shizuku 已授权就绪", Toast.LENGTH_SHORT).show();
                    return;
                }
                if ("unauthorized".equals(st)) {
                    if (!ShizukuClient.requestPermission(1001)) {
                        Toast.makeText(MainActivity.this, "发起 Shizuku 授权失败，请在 Shizuku 应用中手动授权", Toast.LENGTH_LONG).show();
                    }
                    return;
                }
                if ("not_running".equals(st)) {
                    if (!ShizukuClient.openManager(MainActivity.this)) {
                        Toast.makeText(MainActivity.this, "请打开 Shizuku 并通过无线调试启动服务", Toast.LENGTH_LONG).show();
                    } else {
                        Toast.makeText(MainActivity.this, "请在 Shizuku 中启动服务后返回 AgentRelay", Toast.LENGTH_LONG).show();
                    }
                    return;
                }
                Toast.makeText(MainActivity.this, "未检测到 Shizuku，请先安装 Shizuku 应用", Toast.LENGTH_LONG).show();
            });
        }

        @JavascriptInterface
        public void openShizukuManager() {
            runOnUiThread(() -> {
                if (!ShizukuClient.openManager(MainActivity.this)) {
                    Toast.makeText(MainActivity.this, "未安装 Shizuku 应用", Toast.LENGTH_SHORT).show();
                }
            });
        }

        @JavascriptInterface
        public void requestOverlayPermission() {
            runOnUiThread(() -> {
                if (Build.VERSION.SDK_INT >= 23) {
                    try {
                        Intent i = new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
                                Uri.parse("package:" + getPackageName()));
                        startActivity(i);
                        return;
                    } catch (Exception ignored) {}
                }
                openAppDetailsSettings();
            });
        }

        @JavascriptInterface
        public void requestBatteryOptimization() {
            runOnUiThread(() -> {
                if (Build.VERSION.SDK_INT >= 23) {
                    if (!AgentRelayService.isBatteryOptimizationIgnored(MainActivity.this)) {
                        try {
                            Intent i = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                                    Uri.parse("package:" + getPackageName()));
                            startActivity(i);
                            return;
                        } catch (Exception ignored) {}
                        try {
                            startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
                            return;
                        } catch (Exception ignored) {}
                    }
                }
                openBackgroundKeepAliveSettings();
            });
        }

        @JavascriptInterface
        public void openBackgroundKeepAliveSettings() {
            runOnUiThread(() -> {
                // Try OEM autostart / background power settings (Xiaomi HyperOS/MIUI, Huawei, OPPO, vivo), fallback to app details.
                android.content.ComponentName[] targets = new android.content.ComponentName[] {
                    new android.content.ComponentName("com.miui.powerkeeper", "com.miui.powerkeeper.ui.HiddenAppsConfigActivity"),
                    new android.content.ComponentName("com.miui.securitycenter", "com.miui.permcenter.autostart.AutoStartManagementActivity"),
                    new android.content.ComponentName("com.huawei.systemmanager", "com.huawei.systemmanager.startupmgr.ui.StartupNormalAppListActivity"),
                    new android.content.ComponentName("com.coloros.safecenter", "com.coloros.safecenter.permission.startup.StartupAppListActivity"),
                    new android.content.ComponentName("com.iqoo.secure", "com.iqoo.secure.ui.phoneoptimize.AddWhiteListActivity")
                };
                for (android.content.ComponentName cn : targets) {
                    try {
                        Intent i = new Intent();
                        i.setComponent(cn);
                        if ("com.miui.powerkeeper".equals(cn.getPackageName())) {
                            i.putExtra("package_name", getPackageName());
                            i.putExtra("package_label", "AgentRelay");
                        }
                        startActivity(i);
                        return;
                    } catch (Exception ignored) {}
                }
                openAppDetailsSettings();
            });
        }

        private void openAppDetailsSettings() {
            try {
                Intent i = new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                        Uri.parse("package:" + getPackageName()));
                startActivity(i);
            } catch (Exception e) {
                Toast.makeText(MainActivity.this, "请在系统应用设置中手动开启权限与后台无限制", Toast.LENGTH_LONG).show();
            }
        }

        @JavascriptInterface
        public void requestStoragePermission() {
            runOnUiThread(() -> {
                if (Build.VERSION.SDK_INT >= 30) {
                    try {
                        Intent i = new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION);
                        i.setData(Uri.parse("package:" + getPackageName()));
                        startActivity(i);
                    } catch (Exception e) {
                        try {
                            startActivity(new Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION));
                        } catch (Exception e2) {
                            Toast.makeText(MainActivity.this, "请在系统设置 -> 应用权限中开启「所有文件访问权限」", Toast.LENGTH_LONG).show();
                        }
                    }
                } else {
                    requestPermissions(new String[]{
                            Manifest.permission.READ_EXTERNAL_STORAGE,
                            Manifest.permission.WRITE_EXTERNAL_STORAGE
                    }, REQ_STORAGE_PERM);
                }
            });
        }

        @JavascriptInterface
        public boolean saveSettings(String json) {
            try {
                JSONObject o = new JSONObject(json);
                SharedPreferences prefs = getSharedPreferences(AgentRelayService.PREFS, MODE_PRIVATE);
                String server = o.optString("server", "").trim();
                String key = o.optString("server_key", "").trim();
                String pin = o.optString("tls_pin", "").trim();
                String code = o.optString("static_code", "").trim();
                if (server.isEmpty() || (!pin.isEmpty() && !pin.replace(":", "").matches("[a-fA-F0-9]{64}"))) return false;
                String previous = prefs.getString("server", "");
                if (!previous.isEmpty() && !previous.equals(server)
                        && ((!key.isEmpty() && key.equals(Secrets.get(prefs,"server_key")))
                        || (!pin.isEmpty() && pin.equals(prefs.getString("tls_pin", "")))
                        || (!code.isEmpty() && code.equals(Secrets.get(prefs,"static_code"))))) return false;
                SharedPreferences.Editor ed = prefs.edit();
                ed.putString("server", server);
                Secrets.put(ed, server, "server_key", key);
                ed.putString("tls_pin", pin);
                ed.remove("insecure_tls");
                ed.putString("root_dir", o.optString("root_dir", "").trim());
                ed.putString("default_dir", o.optString("default_dir", "/sdcard/Download").trim());
                Secrets.put(ed, server, "static_code", code);
                String runMode = o.optString("run_mode", "").trim().toLowerCase(java.util.Locale.US);
                if (!AgentRelayService.RUN_MODE_SHIZUKU.equals(runMode)
                        && !AgentRelayService.RUN_MODE_ROOT.equals(runMode)
                        && !AgentRelayService.RUN_MODE_NORMAL.equals(runMode)) {
                    runMode = o.optBoolean("root_mode", false) ? AgentRelayService.RUN_MODE_ROOT : AgentRelayService.RUN_MODE_NORMAL;
                }
                boolean rootMode = AgentRelayService.RUN_MODE_ROOT.equals(runMode);
                boolean privileged = rootMode || AgentRelayService.RUN_MODE_SHIZUKU.equals(runMode);
                boolean readOnly = o.optBoolean("read_only", false);
                boolean noRootDir = o.optString("root_dir", "").trim().isEmpty();
                ed.putBoolean("allow_exec", o.optBoolean("allow_exec", false) && !readOnly && noRootDir);
                ed.putBoolean("allow_desktop", o.optBoolean("allow_desktop", false) && privileged && !readOnly && noRootDir);
                ed.putBoolean("read_only", readOnly);
                ed.putBoolean("require_confirm", o.optBoolean("require_confirm", false));
                ed.putBoolean("start_on_boot", o.optBoolean("start_on_boot", false));
                ed.putBoolean("start_on_open", o.optBoolean("start_on_open", false));
                ed.remove("launch_error");
                ed.putString("run_mode", runMode);
                ed.putBoolean("root_mode", rootMode);
                boolean ok = ed.commit();
                if (ok) remoteBridge.stop();
                return ok;
            } catch (Exception ignored) { return false; }
        }

        @JavascriptInterface
        public void startService() {
            Intent i = new Intent(MainActivity.this, AgentRelayService.class);
            i.setAction(AgentRelayService.ACTION_START);
            if (Build.VERSION.SDK_INT >= 26) {
                startForegroundService(i);
            } else {
                MainActivity.this.startService(i);
            }
        }

        @JavascriptInterface
        public void stopService() {
            Intent i = new Intent(MainActivity.this, AgentRelayService.class);
            i.setAction(AgentRelayService.ACTION_STOP);
            MainActivity.this.startService(i);
        }

        @JavascriptInterface
        public void refreshCode() {
            AgentRelayService.sendCommand("r");
        }

        @JavascriptInterface
        public void kickCtrl() {
            AgentRelayService.sendCommand("d");
        }

        @JavascriptInterface
        public void respondConfirm(boolean allow, long expected) {
            AgentRelayService.respondConfirm(allow, expected);
        }

        @JavascriptInterface
        public void respondElevation(boolean allow, long expectedExpires) {
            AgentRelayService.respondElevation(allow, expectedExpires);
        }

        @JavascriptInterface
        public void revokeElevation() {
            AgentRelayService.revokeElevation();
        }

        @JavascriptInterface
        public void trustCurrentPeer(String name) {
            AgentRelayService.trustCurrentPeer(name);
        }

        @JavascriptInterface
        public void createBindOffer(String json) {
            AgentRelayService.createBindOffer(json);
        }

        @JavascriptInterface
        public void clearBindOffers() {
            AgentRelayService.clearBindOffers();
        }

        @JavascriptInterface
        public void updateWhitelistPeer(String json) {
            AgentRelayService.updateWhitelistPeer(MainActivity.this, json);
        }

        @JavascriptInterface
        public void removeWhitelistPeer(String keyId) {
            AgentRelayService.removeWhitelistPeer(MainActivity.this, keyId);
        }

        @JavascriptInterface
        public void pickFolder(String target) {
            pendingPickTarget = target == null ? "" : target;
            runOnUiThread(() -> {
                try {
                    Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE);
                    i.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION);
                    startActivityForResult(i, REQ_PICK_DIR);
                } catch (Exception e) {
                    Toast.makeText(MainActivity.this, "当前系统不支持打开目录选择器", Toast.LENGTH_SHORT).show();
                }
            });
        }

        @JavascriptInterface
        public void saveDefaultDir(String dir) {
            String clean = dir == null ? "" : dir.trim();
            if (clean.isEmpty()) clean = "/sdcard/Download";
            getSharedPreferences(AgentRelayService.PREFS, MODE_PRIVATE).edit()
                    .putString("default_dir", clean).apply();
        }

        @JavascriptInterface
        public void clearTransfers() {
            AgentRelayService.clearTransfers(MainActivity.this);
        }

        @JavascriptInterface
        public void clearLogs() {
            AgentRelayService.clearLogs();
        }

        @JavascriptInterface
        public void openDownloads() {
            runOnUiThread(() -> {
                try {
                    Intent i = new Intent(android.app.DownloadManager.ACTION_VIEW_DOWNLOADS);
                    i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                    startActivity(i);
                } catch (Exception e) {
                    Toast.makeText(MainActivity.this, "文件已保存在 /sdcard/Download/", Toast.LENGTH_LONG).show();
                }
            });
        }

        @JavascriptInterface
        public void copyText(String text, String label) {
            runOnUiThread(() -> {
                ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
                if (cm != null) {
                    cm.setPrimaryClip(ClipData.newPlainText("AgentRelay", text));
                    Toast.makeText(MainActivity.this, label, Toast.LENGTH_SHORT).show();
                }
            });
        }

        @JavascriptInterface
        public String ensureRemoteBridge() {
            return remoteBridge.ensureStarted(MainActivity.this).toString();
        }

        @JavascriptInterface
        public void stopRemoteBridge() {
            remoteBridge.stop();
        }

        @JavascriptInterface
        public void fitKeyboardPortrait() {
            runOnUiThread(() -> {
                if (immersiveFullscreen && getResources().getConfiguration().smallestScreenWidthDp < 600) {
                    setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_PORTRAIT);
                }
            });
        }

        @JavascriptInterface
        public void setImmersiveMode(final boolean enabled, final boolean landscape) {
            immersiveFullscreen = enabled;
            runOnUiThread(() -> {
                boolean isTablet = getResources().getConfiguration().smallestScreenWidthDp >= 600;
                if (enabled) {
                    if (landscape) {
                        setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE);
                    } else if (isTablet) {
                        setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_FULL_SENSOR);
                    } else {
                        setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED);
                    }
                    if (Build.VERSION.SDK_INT >= 28) {
                        WindowManager.LayoutParams lp = getWindow().getAttributes();
                        lp.layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES;
                        getWindow().setAttributes(lp);
                    }
                    getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                    getWindow().getDecorView().setSystemUiVisibility(
                            View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                                    | View.SYSTEM_UI_FLAG_FULLSCREEN
                                    | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                                    | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                                    | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
                                    | View.SYSTEM_UI_FLAG_LAYOUT_STABLE);
                } else {
                    getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                    setRequestedOrientation(ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED);
                    applyTheme(getSharedPreferences(AgentRelayService.PREFS, MODE_PRIVATE).getString("theme", "system"));
                }
            });
        }

        @JavascriptInterface
        public void setLandscapeFullscreen(final boolean enabled) {
            setImmersiveMode(enabled, enabled);
        }

        @JavascriptInterface
        public String readClipboard() {
            final String[] res = {""};
            final Object lock = new Object();
            runOnUiThread(() -> {
                try {
                    ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
                    if (cm != null && cm.hasPrimaryClip() && cm.getPrimaryClip() != null && cm.getPrimaryClip().getItemCount() > 0) {
                        CharSequence txt = cm.getPrimaryClip().getItemAt(0).coerceToText(MainActivity.this);
                        if (txt != null) res[0] = txt.toString();
                    }
                } catch (Exception ignored) {}
                synchronized (lock) { lock.notifyAll(); }
            });
            synchronized (lock) {
                try { lock.wait(800); } catch (InterruptedException ignored) {}
            }
            return res[0];
        }

        @JavascriptInterface
        public void scanMediaFile(String path) {
            if (path == null || path.trim().isEmpty()) return;
            try {
                MediaScannerConnection.scanFile(MainActivity.this, new String[]{ path.trim() }, null, null);
            } catch (Exception ignored) {}
        }

        @JavascriptInterface
        public String openLocalFile(String rawPath) {
            try {
                if (rawPath == null || rawPath.trim().isEmpty()) {
                    return new JSONObject().put("ok", false).put("error", "文件路径为空").toString();
                }
                java.io.File target = new java.io.File(rawPath.trim());
                if (!target.exists() || !target.isFile() || !target.canRead()) {
                    String runMode = AgentRelayService.getRunMode(getSharedPreferences(AgentRelayService.PREFS, MODE_PRIVATE));
                    if (AgentRelayService.RUN_MODE_ROOT.equals(runMode)) {
                        java.io.File staged = stageReadableCopyViaRoot(rawPath.trim());
                        if (staged != null && staged.exists() && staged.isFile() && staged.canRead()) {
                            target = staged;
                        }
                    } else if (AgentRelayService.RUN_MODE_SHIZUKU.equals(runMode)) {
                        java.io.File staged = stageReadableCopyViaShizuku(rawPath.trim());
                        if (staged != null && staged.exists() && staged.isFile() && staged.canRead()) {
                            target = staged;
                        }
                    }
                }
                if (!target.exists() || !target.isFile()) {
                    return new JSONObject().put("ok", false).put("error", "本地文件不存在或已被删除").toString();
                }
                if (!target.canRead()) {
                    return new JSONObject().put("ok", false).put("error", "无权限读取该文件，请在系统文件管理器中打开").toString();
                }
                final java.io.File openFile = target;
                final Uri uri = LocalFileProvider.registerFile(openFile);
                final String mime = LocalFileProvider.guessMimeType(openFile.getName());
                final String[] launchErr = { null };
                final Object lock = new Object();
                runOnUiThread(() -> {
                    try {
                        Intent intent = new Intent(Intent.ACTION_VIEW);
                        intent.setDataAndType(uri, mime);
                        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
                        try {
                            startActivity(intent);
                        } catch (android.content.ActivityNotFoundException e) {
                            Intent fallback = new Intent(Intent.ACTION_VIEW);
                            fallback.setDataAndType(uri, "*/*");
                            fallback.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
                            startActivity(Intent.createChooser(fallback, "选择打开方式"));
                        }
                    } catch (android.content.ActivityNotFoundException e) {
                        launchErr[0] = "手机上没有可打开该类型文件的应用";
                    } catch (Exception e) {
                        launchErr[0] = e.getMessage() != null ? e.getMessage() : "打开文件失败";
                    }
                    synchronized (lock) { lock.notifyAll(); }
                });
                synchronized (lock) {
                    try { lock.wait(1500); } catch (InterruptedException ignored) {}
                }
                if (launchErr[0] != null) {
                    return new JSONObject().put("ok", false).put("error", launchErr[0]).toString();
                }
                return new JSONObject().put("ok", true).toString();
            } catch (Exception e) {
                try {
                    return new JSONObject().put("ok", false).put("error", e.getMessage() != null ? e.getMessage() : "打开文件失败").toString();
                } catch (Exception ignored) {
                    return "{\"ok\":false,\"error\":\"打开文件失败\"}";
                }
            }
        }

        private java.io.File stageReadableCopyViaShizuku(String srcPath) {
            if (!ShizukuClient.isBinderAlive() || !ShizukuClient.checkPermission()) return null;
            final long maxBytes = 209715200L;
            Process p = null;
            java.io.File dst = null;
            try {
                java.io.File dir = new java.io.File(getCacheDir(), "open_preview");
                if (!dir.exists() && !dir.mkdirs()) return null;
                java.io.File[] oldFiles = dir.listFiles();
                if (oldFiles != null && oldFiles.length > 16) {
                    for (java.io.File f : oldFiles) {
                        if (System.currentTimeMillis() - f.lastModified() > 600_000L) f.delete();
                    }
                }
                String base = new java.io.File(srcPath).getName();
                if (base == null || base.isEmpty() || base.equals(".") || base.equals("..")) return null;
                base = base.replaceAll("[/\\\\\\x00]", "_");
                dst = new java.io.File(dir, base);
                String qSrc = "'" + srcPath.replace("'", "'\\''") + "'";
                String cmd = "test -f " + qSrc + " && sz=$(stat -c %s " + qSrc + " 2>/dev/null || wc -c < " + qSrc + ") && [ \"$sz\" -le " + maxBytes + " ] && cat " + qSrc + " 2>/dev/null";
                p = ShizukuClient.newProcess(new String[]{"sh", "-c", cmd}, null, null);
                long copied = 0;
                boolean exceeded = false;
                try (java.io.InputStream in = p.getInputStream();
                     java.io.FileOutputStream out = new java.io.FileOutputStream(dst)) {
                    byte[] buf = new byte[65536];
                    int n;
                    while ((n = in.read(buf)) > 0) {
                        copied += n;
                        if (copied > maxBytes) {
                            exceeded = true;
                            break;
                        }
                        out.write(buf, 0, n);
                    }
                }
                if (!exceeded && p.waitFor() == 0 && dst.exists() && dst.canRead()) {
                    return dst;
                }
                dst.delete();
            } catch (Exception ignored) {
                if (dst != null) dst.delete();
            } finally {
                if (p != null) {
                    try { p.destroy(); } catch (Throwable ignored) {}
                }
            }
            return null;
        }

        private java.io.File stageReadableCopyViaRoot(String srcPath) {
            try {
                java.io.File dir = new java.io.File(getCacheDir(), "open_preview");
                if (!dir.exists() && !dir.mkdirs()) return null;
                java.io.File[] oldFiles = dir.listFiles();
                if (oldFiles != null && oldFiles.length > 16) {
                    for (java.io.File f : oldFiles) {
                        if (System.currentTimeMillis() - f.lastModified() > 600_000L) f.delete();
                    }
                }
                String base = new java.io.File(srcPath).getName();
                if (base == null || base.isEmpty() || base.equals(".") || base.equals("..")) return null;
                base = base.replaceAll("[/\\\\\\x00]", "_");
                java.io.File dst = new java.io.File(dir, base);
                String qSrc = "'" + srcPath.replace("'", "'\\''") + "'";
                String qDst = "'" + dst.getAbsolutePath().replace("'", "'\\''") + "'";
                String cmd = "test -f " + qSrc + " && sz=$(stat -c %s " + qSrc + " 2>/dev/null || wc -c < " + qSrc + ") && [ \"$sz\" -le 209715200 ] && cp -f " + qSrc + " " + qDst + " && chmod 644 " + qDst;
                Process p = new ProcessBuilder("su", "-c", cmd).start();
                if (p.waitFor() == 0 && dst.exists() && dst.canRead()) {
                    return dst;
                }
            } catch (Exception ignored) {}
            return null;
        }

        @JavascriptInterface
        public String pingRelay(String serverRaw, String pin) {
            try {
                // Delegate to the same Go verifier as the long-running agent.
                String bin = new java.io.File(getApplicationInfo().nativeLibraryDir, "libagentrelay.so").getAbsolutePath();
                Process p = new ProcessBuilder(bin, "-no-config", "-ping", "-server", serverRaw.trim(), "-tls-pin", pin.trim())
                        .directory(getCacheDir()).redirectErrorStream(true).start();
                try (java.io.BufferedReader reader = new java.io.BufferedReader(
                        new java.io.InputStreamReader(p.getInputStream(), "UTF-8"))) {
                    return new JSONObject(reader.readLine()).toString();
                } finally {
                    p.destroy();
                }
            } catch (Exception e) {
                try {
                    JSONObject o = new JSONObject();
                    o.put("ok", false);
                    o.put("error", e.getMessage() != null ? e.getMessage() : e.getClass().getSimpleName());
                    return o.toString();
                } catch (Exception ignored) {
                    return "{\"ok\":false,\"error\":\"failed\"}";
                }
            }
        }
    }
}
