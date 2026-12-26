package com.agentrelay.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.os.Build;

public final class BootReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        if (Intent.ACTION_BOOT_COMPLETED.equals(intent.getAction())) {
            startIfEnabled(context, "start_on_boot");
        }
    }

    static void startIfEnabled(Context context, String option) {
        SharedPreferences prefs = context.getSharedPreferences(AgentRelayService.PREFS, Context.MODE_PRIVATE);
        if (!prefs.getBoolean(option, false) || prefs.getString("server", "").trim().isEmpty()) return;
        Intent service = new Intent(context, AgentRelayService.class).setAction(AgentRelayService.ACTION_START);
        try {
            if (Build.VERSION.SDK_INT >= 26) context.startForegroundService(service);
            else context.startService(service);
            prefs.edit().remove("launch_error").apply();
        } catch (RuntimeException blocked) {
            prefs.edit().putString("launch_error", "系统阻止自动启动，请允许应用自启动和后台运行。").apply();
        }
    }
}
