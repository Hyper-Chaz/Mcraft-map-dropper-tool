package app.mapdrop;

import android.Manifest;
import android.app.Activity;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.ServiceConnection;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.IBinder;
import android.provider.OpenableColumns;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import org.json.JSONObject;

public class MainActivity extends Activity {
    private WebView web;
    private EngineService.Link link;
    private FrameLayout frame;
    private String page;
    private int reopened;
    private boolean loaded;
    private String waiting; // script to run once the page is up

    private final ServiceConnection connection = new ServiceConnection() {
        @Override
        public void onServiceConnected(ComponentName n, IBinder b) {
            link = (EngineService.Link) b;
            link.connect(url -> {
                page = url;
                web.loadUrl(url);
            }, why -> web.loadDataWithBaseURL(null,
                    "<body style='background:#14262c;color:#e6f0ee;font:17px sans-serif;padding:32px'><p id=p></p><script>p.textContent=" + JSONObject.quote(why) + "</script>", "text/html", "utf-8", null));
        }

        @Override
        public void onServiceDisconnected(ComponentName n) {
            link = null;
        }
    };

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        frame = new FrameLayout(this);
        frame.setBackgroundColor(0xff14262c);
        frame.setOnApplyWindowInsetsListener((v, in) -> {
            // Keep clear of the status bar, gesture bar and keyboard on phones that draw edge to edge.
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets i = in.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(i.left, i.top, i.right, i.bottom);
                return WindowInsets.CONSUMED;
            }
            return in;
        });
        setContentView(frame);
        openPage();
        bindService(new Intent(this, EngineService.class), connection, Context.BIND_AUTO_CREATE);
        if (state == null) receive(getIntent());
    }

    private void openPage() {
        web = new WebView(this);
        web.setBackgroundColor(0xff14262c);
        web.getSettings().setJavaScriptEnabled(true);
        web.addJavascriptInterface(new Bridge(), "Android");
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                return true; // the app's own page never navigates away
            }

            @Override
            public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
                // Android may stop the page to free memory. The engine and any build carry on, so just open it again.
                loaded = false;
                frame.removeView(v);
                v.destroy();
                if (++reopened <= 5) openPage();
                return true;
            }

            @Override
            public void onPageFinished(WebView v, String url) {
                loaded = url.startsWith("http://127.0.0.1");
                if (loaded && waiting != null) {
                    v.evaluateJavascript(waiting, null);
                    waiting = null;
                }
            }
        });
        frame.addView(web);
        if (page != null) web.loadUrl(page);
    }

    @Override
    protected void onNewIntent(Intent i) {
        super.onNewIntent(i);
        receive(i);
    }

    @SuppressWarnings("deprecation")
    private void receive(Intent i) {
        Uri u = null;
        if (Intent.ACTION_SEND.equals(i.getAction())) u = i.getParcelableExtra(Intent.EXTRA_STREAM);
        else if (Intent.ACTION_VIEW.equals(i.getAction())) u = i.getData();
        if (u != null && "content".equals(u.getScheme())) take(u);
    }

    @Override
    protected void onActivityResult(int code, int result, Intent data) {
        super.onActivityResult(code, result, data);
        if (code == 1 && result == RESULT_OK && data != null && data.getData() != null) take(data.getData());
        if (code == 4 && result == RESULT_OK && data != null) { // a map caught by the download browser, already in our folder
            String js = "downloaded(" + JSONObject.quote(data.getStringExtra("name")) + ",'incoming.bin')";
            if (loaded) web.evaluateJavascript(js, null);
            else waiting = js;
        }
        if (code == 3 && result == RESULT_OK && data != null && data.getData() != null && saving != null) keep(data.getData(), saving);
    }

    /** Copies the chosen file into our own folder, where the engine can read it. */
    private void take(Uri u) {
        new Thread(() -> {
            String js;
            try {
                String name = "map.zip";
                try (Cursor c = getContentResolver().query(u, new String[] {OpenableColumns.DISPLAY_NAME}, null, null, null)) {
                    if (c != null && c.moveToFirst() && c.getString(0) != null) name = c.getString(0);
                }
                File dir = new File(getFilesDir(), "engine");
                dir.mkdirs();
                File part = new File(dir, "incoming.part");
                try (InputStream in = getContentResolver().openInputStream(u); OutputStream out = new FileOutputStream(part)) {
                    byte[] b = new byte[1 << 16];
                    for (int n; (n = in.read(b)) > 0; ) out.write(b, 0, n);
                }
                File to = new File(dir, "incoming.bin"); // the page decides which screen it's for
                if (!part.renameTo(to)) throw new java.io.IOException("couldn't save the file");
                js = "opened(" + JSONObject.quote(name) + ",'incoming.bin')";
            } catch (Exception e) {
                js = "problem(" + JSONObject.quote("Couldn't open that file: " + e.getMessage()) + ")";
            }
            String run = js;
            runOnUiThread(() -> {
                if (loaded) web.evaluateJavascript(run, null);
                else waiting = run;
            });
        }).start();
    }

    private String saving; // the finished file waiting for a place to go
    private String savingName = "";

    /** Copies a finished file to wherever the player chose. */
    private void keep(Uri u, String from) {
        new Thread(() -> {
            String js = "saved(" + JSONObject.quote(savingName) + ")";
            try (InputStream in = new java.io.FileInputStream(new File(new File(getFilesDir(), "engine"), from)); OutputStream out = getContentResolver().openOutputStream(u, "wt")) {
                byte[] b = new byte[1 << 16];
                for (int n; (n = in.read(b)) > 0; ) out.write(b, 0, n);
            } catch (Exception e) {
                js = "problem(" + JSONObject.quote("Couldn't save the file: " + e.getMessage()) + ")";
            }
            String run = js;
            runOnUiThread(() -> { if (loaded) web.evaluateJavascript(run, null); });
        }).start();
    }

    @SuppressWarnings("deprecation")
    @Override
    public void onBackPressed() {
        if (!loaded) {
            super.onBackPressed();
            return;
        }
        // Back closes whatever is open in the page first, and only then leaves the app.
        web.evaluateJavascript("!!(window.goBack&&goBack())", done -> {
            if (!"true".equals(done)) moveTaskToBack(true);
        });
    }

    private class Bridge {
        @JavascriptInterface
        public void save(String name, String file) {
            if (!file.startsWith("export-") || file.contains("/")) return;
            runOnUiThread(() -> {
                saving = file;
                savingName = name;
                try {
                    startActivityForResult(new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("application/octet-stream").putExtra(Intent.EXTRA_TITLE, name), 3);
                } catch (android.content.ActivityNotFoundException e) {
                    web.evaluateJavascript("problem('This phone has no file picker to save with.')", null);
                }
            });
        }

        @JavascriptInterface
        public String paste() {
            java.util.concurrent.FutureTask<String> t = new java.util.concurrent.FutureTask<>(() -> {
                android.content.ClipData c = ((android.content.ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).getPrimaryClip();
                CharSequence s = c == null || c.getItemCount() == 0 ? null : c.getItemAt(0).coerceToText(MainActivity.this);
                return s == null ? "" : s.toString();
            });
            runOnUiThread(t);
            try {
                return t.get(3, java.util.concurrent.TimeUnit.SECONDS);
            } catch (Exception e) {
                return "";
            }
        }

        @JavascriptInterface
        public void pick() {
            runOnUiThread(() -> startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*"), 1));
        }

        /** Opens a map site in a separate window that has no access to this bridge or to the engine. */
        @JavascriptInterface
        public void browse(String url) {
            Uri u = Uri.parse(url);
            if (!BrowseActivity.safe(u)) return;
            runOnUiThread(() -> startActivityForResult(new Intent(MainActivity.this, BrowseActivity.class).setData(u), 4));
        }

        @JavascriptInterface
        public void open(String url) {
            Uri u = Uri.parse(url);
            String h = u.getHost();
            // Only ever used for Microsoft's sign-in page, the pages where AI services hand out keys, and MapDrop's own page.
            if (!"https".equals(u.getScheme()) || h == null || !(h.equals("microsoft.com") || h.endsWith(".microsoft.com") || h.endsWith(".live.com") || h.equals("platform.claude.com") || h.equals("platform.openai.com") || h.equals("aistudio.google.com") || h.equals("github.com") && String.valueOf(u.getPath()).startsWith("/Hyper-Chaz/"))) return;
            runOnUiThread(() -> startActivity(new Intent(Intent.ACTION_VIEW, u)));
        }

        @JavascriptInterface
        public void copy(String text) {
            runOnUiThread(() -> ((android.content.ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(android.content.ClipData.newPlainText("MapDrop", text)));
        }

        /**
         * Hands a downloaded update to the phone's installer, which asks the player and checks it's signed with our key.
         * Gives "" if it's on its way, "ask" if the phone has to let MapDrop install updates first, or "bad" if it isn't one.
         */
        @JavascriptInterface
        public String install(String name) {
            File f = UpdateProvider.file(MainActivity.this, name);
            android.content.pm.PackageInfo p = f == null ? null : getPackageManager().getPackageArchiveInfo(f.getPath(), 0);
            try {
                if (p == null || !getPackageName().equals(p.packageName) || code(p) <= code(getPackageManager().getPackageInfo(getPackageName(), 0))) return "bad";
            } catch (PackageManager.NameNotFoundException e) {
                return "bad";
            }
            if (!getPackageManager().canRequestPackageInstalls()) return "ask";
            runOnUiThread(() -> hand(name));
            return "";
        }

        /** Opens the phone's setting for letting MapDrop install updates. Coming back from it carries on with the one that's waiting. */
        @JavascriptInterface
        public void allowUpdates(String name) {
            if (UpdateProvider.file(MainActivity.this, name) == null) return;
            // Android closes an app as soon as this is switched on, so what's waiting is written down.
            notes().edit().putString("update", name).putLong("since", System.currentTimeMillis()).commit();
            runOnUiThread(() -> {
                try {
                    startActivity(new Intent(android.provider.Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + getPackageName())));
                } catch (android.content.ActivityNotFoundException e) {
                    startActivity(new Intent(android.provider.Settings.ACTION_SECURITY_SETTINGS));
                }
            });
        }

        private boolean asked;

        @JavascriptInterface
        public void running(boolean on, int percent) {
            runOnUiThread(() -> {
                if (on && !asked && Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                    asked = true;
                    requestPermissions(new String[] {Manifest.permission.POST_NOTIFICATIONS}, 2);
                }
                if (link != null) link.building(on, percent);
            });
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (loaded) web.evaluateJavascript("window.seen&&seen()", null); // looks for a newer version, however long the app was away
        String name = notes().getString("update", null);
        if (name == null) return;
        boolean late = System.currentTimeMillis() - notes().getLong("since", 0) > 15 * 60_000, may = getPackageManager().canRequestPackageInstalls();
        if (!late && !may) return;
        notes().edit().clear().apply();
        File f = UpdateProvider.file(this, name);
        if (!late && f != null && f.exists()) hand(name);
    }

    private android.content.SharedPreferences notes() {
        return getSharedPreferences("update", MODE_PRIVATE);
    }

    @SuppressWarnings("deprecation")
    private static long code(android.content.pm.PackageInfo p) {
        return Build.VERSION.SDK_INT >= 28 ? p.getLongVersionCode() : p.versionCode;
    }

    @SuppressWarnings("deprecation")
    private void hand(String name) {
        Intent i = new Intent(Intent.ACTION_INSTALL_PACKAGE).setDataAndType(UpdateProvider.address(name), UpdateProvider.TYPE).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
        try {
            startActivity(i);
        } catch (RuntimeException e) { // not there, or this phone keeps it to itself
            try {
                startActivity(i.setAction(Intent.ACTION_VIEW));
            } catch (RuntimeException x) {
                if (loaded) web.evaluateJavascript("window.noInstall&&noInstall()", null);
            }
        }
    }

    @Override
    protected void onDestroy() {
        unbindService(connection);
        web.destroy();
        super.onDestroy();
    }
}
