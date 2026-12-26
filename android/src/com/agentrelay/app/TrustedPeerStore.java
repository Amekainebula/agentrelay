package com.agentrelay.app;

import android.system.Os;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;

// The Java process owns the private file when its child runs as the shell UID.
final class TrustedPeerStore {
    private TrustedPeerStore() {}

    static JSONObject persist(File dir, String name, JSONObject event) throws JSONException {
        long id = event.optLong("id", 0);
        JSONObject result = new JSONObject().put("cmd", "trusted_peers_result").put("id", id);
        try {
            if (id <= 0) throw new IOException("白名单请求缺少序号");
            write(dir, name, event.getJSONArray("peers"));
            result.put("ok", true);
        } catch (Exception failure) {
            result.put("ok", false).put("error", "写入白名单失败，原文件保留：" + failure.getMessage());
        }
        return result;
    }

    static void write(File dir, String name, JSONArray peers) throws Exception {
        byte[] data = peers.toString(2).getBytes(StandardCharsets.UTF_8);
        if (data.length > 1024 * 1024) throw new IOException("白名单超过 1 MiB");
        File target = new File(dir, name);
        File tmp = File.createTempFile(".peers-", ".tmp", dir);
        try {
            try (FileOutputStream out = new FileOutputStream(tmp)) {
                out.write(data);
                out.getFD().sync();
            }
            Os.rename(tmp.getAbsolutePath(), target.getAbsolutePath());
        } finally {
            tmp.delete();
        }
    }
}
