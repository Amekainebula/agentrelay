package com.agentrelay.app;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.webkit.JavascriptInterface;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.widget.Toast;

import org.json.JSONObject;

public class MainActivity extends Activity {
    private static final int REQ_PICK_DIR = 2001;
    private WebView webView;
    private String pendingPickTarget = "";

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        webView = new WebView(this);
        WebSettings s = webView.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(true);
        webView.setBackgroundColor(0xFFF4F7FA);
        webView.addJavascriptInterface(new Bridge(), "AndroidBridge");
        setContentView(webView);
        webView.loadUrl("file:///android_asset/index.html");
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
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
    protected void onDestroy() {
        if (webView != null) {
            webView.destroy();
        }
        super.onDestroy();
    }

    private class Bridge {
        @JavascriptInterface
        public String getState() {
            return AgentRelayService.getStateJson(MainActivity.this);
        }

        @JavascriptInterface
        public void saveSettings(String json) {
            try {
                JSONObject o = new JSONObject(json);
                SharedPreferences.Editor ed = getSharedPreferences(AgentRelayService.PREFS, MODE_PRIVATE).edit();
                ed.putString("server", o.optString("server", "").trim());
                ed.putString("server_key", o.optString("server_key", "").trim());
                ed.putString("root_dir", o.optString("root_dir", "").trim());
                ed.putString("default_dir", o.optString("default_dir", "/sdcard/Download").trim());
                ed.putString("static_code", o.optString("static_code", "").trim());
                ed.putBoolean("insecure_tls", o.optBoolean("insecure_tls", false));
                ed.putBoolean("read_only", o.optBoolean("read_only", false));
                ed.putBoolean("require_confirm", o.optBoolean("require_confirm", false));
                ed.putBoolean("root_mode", o.optBoolean("root_mode", false));
                ed.apply();
            } catch (Exception ignored) {}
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
        public void respondConfirm(boolean allow) {
            AgentRelayService.respondConfirm(allow);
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
        public String pingRelay(String serverRaw, boolean insecure) {
            try {
                String u = serverRaw == null ? "" : serverRaw.trim();
                while (u.endsWith("/")) u = u.substring(0, u.length() - 1);
                if (u.startsWith("wss://")) u = "https://" + u.substring(6);
                else if (u.startsWith("ws://")) u = "http://" + u.substring(5);
                else if (!u.startsWith("http://") && !u.startsWith("https://")) u = "https://" + u;
                if (u.endsWith("/ws/agent")) u = u.substring(0, u.length() - 9);
                if (!u.endsWith("/healthz")) u = u + "/healthz";

                long t0 = System.currentTimeMillis();
                java.net.HttpURLConnection conn = (java.net.HttpURLConnection) new java.net.URL(u).openConnection();
                conn.setConnectTimeout(5000);
                conn.setReadTimeout(5000);
                if (insecure && conn instanceof javax.net.ssl.HttpsURLConnection) {
                    javax.net.ssl.TrustManager[] trustAll = new javax.net.ssl.TrustManager[]{
                        new javax.net.ssl.X509TrustManager() {
                            public java.security.cert.X509Certificate[] getAcceptedIssuers() { return new java.security.cert.X509Certificate[0]; }
                            public void checkClientTrusted(java.security.cert.X509Certificate[] c, String a) {}
                            public void checkServerTrusted(java.security.cert.X509Certificate[] c, String a) {}
                        }
                    };
                    javax.net.ssl.SSLContext sc = javax.net.ssl.SSLContext.getInstance("TLS");
                    sc.init(null, trustAll, new java.security.SecureRandom());
                    javax.net.ssl.HttpsURLConnection hc = (javax.net.ssl.HttpsURLConnection) conn;
                    hc.setSSLSocketFactory(sc.getSocketFactory());
                    hc.setHostnameVerifier((h, s) -> true);
                }
                int code = conn.getResponseCode();
                long ms = System.currentTimeMillis() - t0;
                conn.disconnect();
                JSONObject o = new JSONObject();
                o.put("ok", code == 200);
                o.put("latency_ms", ms);
                if (code != 200) o.put("error", "HTTP " + code);
                return o.toString();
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
