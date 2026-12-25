package com.agentrelay.app;

import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

final class Secrets {
    private static final String ALIAS = "agentrelay.settings.v1";

    private static synchronized SecretKey key() throws Exception {
        KeyStore ks = KeyStore.getInstance("AndroidKeyStore");
        ks.load(null);
        if (ks.containsAlias(ALIAS)) return (SecretKey) ks.getKey(ALIAS, null);
        KeyGenerator gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
        gen.init(new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
        return gen.generateKey();
    }

    static void put(SharedPreferences.Editor ed, String server, String field, String value) throws Exception {
        putScoped(ed, server, field, value);
    }

    static void putScoped(SharedPreferences.Editor ed, String scope, String field, String value) throws Exception {
        ed.remove(field);
        if (value == null || value.isEmpty()) { ed.remove(field + "_sealed"); return; }
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.ENCRYPT_MODE, key());
        c.updateAAD((scope + "\n" + field).getBytes(StandardCharsets.UTF_8));
        byte[] iv = c.getIV();
        byte[] body = c.doFinal(value.getBytes(StandardCharsets.UTF_8));
        if (iv.length != 12) throw new IllegalStateException("Unexpected GCM IV");
        byte[] blob = Arrays.copyOf(iv, iv.length + body.length);
        System.arraycopy(body, 0, blob, iv.length, body.length);
        ed.putString(field + "_sealed", Base64.encodeToString(blob, Base64.NO_WRAP));
    }

    static synchronized String get(SharedPreferences prefs, String field) throws Exception {
        return getScoped(prefs, prefs.getString("server", ""), field);
    }

    static synchronized String getScoped(SharedPreferences prefs, String scope, String field) throws Exception {
        String sealed = prefs.getString(field + "_sealed", "");
        if (sealed.isEmpty()) {
            String legacy = prefs.getString(field, "");
            if (!legacy.isEmpty()) {
                SharedPreferences.Editor ed = prefs.edit();
                putScoped(ed, scope, field, legacy);
                if (!ed.commit()) throw new IllegalStateException("Credential migration failed");
            }
            return legacy;
        }
        byte[] blob = Base64.decode(sealed, Base64.NO_WRAP);
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.DECRYPT_MODE, key(), new GCMParameterSpec(128, blob, 0, 12));
        c.updateAAD((scope + "\n" + field).getBytes(StandardCharsets.UTF_8));
        return new String(c.doFinal(blob, 12, blob.length - 12), StandardCharsets.UTF_8);
    }
}
