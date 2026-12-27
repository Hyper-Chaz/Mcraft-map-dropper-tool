package app.mapdrop;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.wifi.WifiManager;
import android.os.Binder;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import java.io.BufferedReader;
import java.io.File;
import java.io.InputStreamReader;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;

/** Runs the engine, and keeps the phone awake while a build is going on. */
public class EngineService extends Service {
    private static final String CHANNEL = "build";
    private final Handler main = new Handler(Looper.getMainLooper());
    private Process process;
    private String url;
    private String failure;
    private Consumer<String> ready;
    private Consumer<String> failed;
    private PowerManager.WakeLock wake;
    private WifiManager.WifiLock wifi;
    private WifiManager.MulticastLock multicast;
    private boolean building;

    class Link extends Binder {
        void connect(Consumer<String> onReady, Consumer<String> onFailed) {
            ready = onReady;
            failed = onFailed;
            if (url != null) onReady.accept(url);
            else if (failure != null) onFailed.accept(failure);
        }

        void building(boolean on, int percent) {
            setBuilding(on, percent);
        }
    }

    @Override
    public void onCreate() {
        super.onCreate();
        WifiManager w = (WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE);
        multicast = w.createMulticastLock("mapdrop");
        multicast.acquire();
        wifi = w.createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "mapdrop");
        wake = ((PowerManager) getSystemService(POWER_SERVICE)).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "mapdrop:build");
        getSystemService(NotificationManager.class).createNotificationChannel(new NotificationChannel(CHANNEL, "Build progress", NotificationManager.IMPORTANCE_LOW));
        new Thread(this::runEngine, "engine").start();
    }

    private void runEngine() {
        String last = "";
        try {
            File data = new File(getFilesDir(), "engine");
            data.mkdirs();
            List<String> cmd = new ArrayList<>();
            cmd.add(getApplicationInfo().nativeLibraryDir + "/libengine.so");
            cmd.add("-dir");
            cmd.add(data.getAbsolutePath());
            cmd.add("-dns");
            cmd.add(dns());
            cmd.add("-api");
            cmd.add(String.valueOf(Build.VERSION.SDK_INT));
            ProcessBuilder b = new ProcessBuilder(cmd).redirectErrorStream(true);
            b.environment().put("TMPDIR", getCacheDir().getAbsolutePath());
            process = b.start();
            BufferedReader r = new BufferedReader(new InputStreamReader(process.getInputStream()));
            for (String s; (s = r.readLine()) != null; ) {
                last = s;
                if (s.startsWith("READY ")) {
                    String u = s.substring(6);
                    main.post(() -> {
                        url = u;
                        if (ready != null) ready.accept(u);
                    });
                }
            }
        } catch (Exception e) {
            last = e.toString();
        }
        String why = last;
        main.post(() -> {
            url = null;
            failure = "MapDrop stopped working: " + why;
            setBuilding(false, 0);
            if (failed != null) failed.accept(failure);
        });
    }

    private String dns() {
        ConnectivityManager c = getSystemService(ConnectivityManager.class);
        LinkProperties p = c.getLinkProperties(c.getActiveNetwork());
        if (p != null) for (InetAddress a : p.getDnsServers()) if (a instanceof Inet4Address) return a.getHostAddress();
        return "1.1.1.1";
    }

    private void setBuilding(boolean on, int percent) {
        NotificationManager nm = getSystemService(NotificationManager.class);
        if (on) {
            Notification n = new Notification.Builder(this, CHANNEL)
                    .setSmallIcon(android.R.drawable.stat_sys_upload)
                    .setContentTitle("Brickie is building in your world")
                    .setContentText(percent + "% placed")
                    .setProgress(100, percent, false)
                    .setOngoing(true)
                    .setOnlyAlertOnce(true)
                    .setContentIntent(PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), PendingIntent.FLAG_IMMUTABLE))
                    .build();
            if (!building) {
                try {
                    startForegroundService(new Intent(this, EngineService.class));
                    if (Build.VERSION.SDK_INT >= 29) startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE);
                    else startForeground(1, n);
                } catch (RuntimeException e) {
                    return; // not allowed from the background; try again on the next update
                }
                wake.acquire(12 * 60 * 60 * 1000L);
                wifi.acquire();
                building = true;
            } else {
                nm.notify(1, n);
            }
        } else if (building) {
            building = false;
            if (wake.isHeld()) wake.release();
            if (wifi.isHeld()) wifi.release();
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf(); // stays alive while the screen is open
        }
    }

    @Override
    public int onStartCommand(Intent i, int flags, int id) {
        return START_NOT_STICKY;
    }

    @Override
    public IBinder onBind(Intent i) {
        return new Link();
    }

    @Override
    public void onDestroy() {
        ready = null;
        failed = null;
        if (process != null) {
            try {
                process.getOutputStream().close(); // tells the engine to finish tidily
            } catch (Exception ignored) {
            }
        }
        if (multicast.isHeld()) multicast.release();
        if (wake.isHeld()) wake.release();
        if (wifi.isHeld()) wifi.release();
        super.onDestroy();
    }
}
