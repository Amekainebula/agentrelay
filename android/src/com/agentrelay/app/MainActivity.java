package com.agentrelay.app;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.os.Build;
import android.os.Bundle;
import android.webkit.JavascriptInterface;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.widget.Toast;

import org.json.JSONObject;

public class MainActivity extends Activity {
    private WebView webView;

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
            AgentRelayService.sendCommand(allow ? "y" : "n");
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
    }
}
