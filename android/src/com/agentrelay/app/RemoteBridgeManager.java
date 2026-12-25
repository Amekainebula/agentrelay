package com.agentrelay.app;

import android.content.Context;
import android.content.SharedPreferences;

import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.File;
import java.io.InputStreamReader;
import java.io.OutputStreamWriter;
import java.nio.charset.StandardCharsets;

/**
 * Manages the on-demand local loopback Go controller bridge (libagentrelay.so -ctrl-bridge)
 * for Android WebView remote desktop viewing and remote file transfers.
 */
final class RemoteBridgeManager {
    private Process proc;
    private int port;
    private String token = "";
    private String configSig = "";

    synchronized JSONObject ensureStarted(Context ctx) {
        JSONObject out = new JSONObject();
        try {
            SharedPreferences prefs = ctx.getSharedPreferences(AgentRelayService.PREFS, Context.MODE_PRIVATE);
            String server = prefs.getString("server", "").trim();
            String serverKey = Secrets.get(prefs, "server_key");
            String tlsPin = prefs.getString("tls_pin", "").trim();
            String defaultDir = prefs.getString("default_dir", "/sdcard/Download").trim();
            if (defaultDir.isEmpty()) defaultDir = "/sdcard/Download";

            String sig = server + "\n" + tlsPin + "\n" + defaultDir + "\n" + (serverKey == null ? 0 : serverKey.hashCode());
            if (proc != null && isAlive(proc) && port > 0 && !token.isEmpty() && sig.equals(configSig)) {
                out.put("ok", true);
                out.put("http_url", "http://127.0.0.1:" + port);
                out.put("ws_url", "ws://127.0.0.1:" + port);
                out.put("token", token);
                out.put("server", server);
                out.put("default_dir", defaultDir);
                return out;
            }

            stopLocked();

            String bin = new File(ctx.getApplicationInfo().nativeLibraryDir, "libagentrelay.so").getAbsolutePath();
            ProcessBuilder pb = new ProcessBuilder(bin, "-no-config", "-ctrl-bridge", "-credentials-stdin");
            pb.directory(ctx.getCacheDir());
            pb.redirectErrorStream(false);
            Process p = pb.start();

            JSONObject initCfg = new JSONObject();
            initCfg.put("server", server);
            initCfg.put("server_key", serverKey != null ? serverKey : "");
            initCfg.put("tls_pin", tlsPin);
            initCfg.put("default_dir", defaultDir);
            try (OutputStreamWriter w = new OutputStreamWriter(p.getOutputStream(), StandardCharsets.UTF_8)) {
                w.write(initCfg.toString());
                w.write("\n");
                w.flush();
            }

            BufferedReader stdout = new BufferedReader(new InputStreamReader(p.getInputStream(), StandardCharsets.UTF_8));
            String line = stdout.readLine();
            if (line == null || line.trim().isEmpty()) {
                p.destroy();
                out.put("ok", false);
                out.put("error", "本地远控服务启动失败");
                return out;
            }
            JSONObject ready = new JSONObject(line);
            int pPort = ready.optInt("port", 0);
            String pToken = ready.optString("token", "");
            if (pPort <= 0 || pToken.isEmpty()) {
                p.destroy();
                out.put("ok", false);
                out.put("error", "本地远控服务返回无效端口");
                return out;
            }

            // Drain stdout & stderr in background threads so child process never blocks on full pipe buffers.
            drainAsync(stdout);
            drainAsync(new BufferedReader(new InputStreamReader(p.getErrorStream(), StandardCharsets.UTF_8)));

            proc = p;
            port = pPort;
            token = pToken;
            configSig = sig;

            out.put("ok", true);
            out.put("http_url", "http://127.0.0.1:" + port);
            out.put("ws_url", "ws://127.0.0.1:" + port);
            out.put("token", token);
            out.put("server", server);
            out.put("default_dir", defaultDir);
            return out;
        } catch (Exception e) {
            stopLocked();
            try {
                out.put("ok", false);
                out.put("error", e.getMessage() != null ? e.getMessage() : e.getClass().getSimpleName());
            } catch (Exception ignored) {}
            return out;
        }
    }

    synchronized void stop() {
        stopLocked();
    }

    private void stopLocked() {
        if (proc != null) {
            try { proc.destroy(); } catch (Exception ignored) {}
            proc = null;
        }
        port = 0;
        token = "";
        configSig = "";
    }

    private static boolean isAlive(Process p) {
        try {
            p.exitValue();
            return false;
        } catch (IllegalThreadStateException running) {
            return true;
        }
    }

    private static void drainAsync(final BufferedReader r) {
        Thread t = new Thread(() -> {
            try {
                while (r.readLine() != null) {
                    // discard
                }
            } catch (Exception ignored) {
            } finally {
                try { r.close(); } catch (Exception ignored) {}
            }
        }, "AgentRelay-CtrlBridge-Drain");
        t.setDaemon(true);
        t.start();
    }
}
