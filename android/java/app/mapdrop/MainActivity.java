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

        private Film film;

        /** Starts a video. The page then hands over its frames one at a time. */
        @JavascriptInterface
        public synchronized boolean videoStart(int w, int h, int fps) {
            videoStop();
            try {
                File dir = new File(getCacheDir(), "film");
                dir.mkdirs();
                film = new Film(new File(dir, "film.mp4"), w, h, fps);
                return true;
            } catch (Exception e) {
                android.util.Log.w("MapDrop", "video", e);
                return false;
            }
        }

        @JavascriptInterface
        public synchronized boolean videoFrame(String url) {
            if (film == null) return false;
            try {
                byte[] b = android.util.Base64.decode(url.substring(url.indexOf(',') + 1), android.util.Base64.DEFAULT);
                android.graphics.Bitmap m = android.graphics.BitmapFactory.decodeByteArray(b, 0, b.length);
                film.add(m);
                m.recycle();
                return true;
            } catch (Exception | OutOfMemoryError e) {
                android.util.Log.w("MapDrop", "video", e);
                return false;
            }
        }

        @JavascriptInterface
        public synchronized void videoStop() {
            if (film != null) film.drop();
            film = null;
        }

        /** Finishes the video and puts it in the gallery. Gives its address there, or nothing if that didn't work. */
        @JavascriptInterface
        public synchronized String videoEnd(String name) {
            Film f = film;
            film = null;
            if (f == null) return "";
            try {
                f.finish();
            } catch (Exception e) {
                android.util.Log.w("MapDrop", "video", e);
                f.drop();
                return "";
            }
            String title = name.replaceAll("[^\\p{L}\\p{N} ._-]", "").trim();
            if (title.isEmpty()) title = "MapDrop build";
            if (Build.VERSION.SDK_INT < 29) { // older phones need a permission for the gallery, so ask where to put it instead
                File to = new File(new File(getFilesDir(), "engine"), "export-film.mp4");
                if (!f.file.renameTo(to)) return "";
                save(title + ".mp4", to.getName());
                return "asked";
            }
            android.content.ContentValues v = new android.content.ContentValues();
            v.put(android.provider.MediaStore.MediaColumns.DISPLAY_NAME, title + ".mp4");
            v.put(android.provider.MediaStore.MediaColumns.MIME_TYPE, "video/mp4");
            v.put(android.provider.MediaStore.MediaColumns.RELATIVE_PATH, "Movies/MapDrop");
            v.put(android.provider.MediaStore.MediaColumns.IS_PENDING, 1);
            android.content.ContentResolver r = getContentResolver();
            Uri u = null;
            try {
                u = r.insert(android.provider.MediaStore.Video.Media.getContentUri(android.provider.MediaStore.VOLUME_EXTERNAL_PRIMARY), v);
                if (u == null) return "";
                try (InputStream in = new java.io.FileInputStream(f.file); OutputStream out = r.openOutputStream(u)) {
                    byte[] b = new byte[1 << 16];
                    for (int n; (n = in.read(b)) > 0; ) out.write(b, 0, n);
                }
                v.clear();
                v.put(android.provider.MediaStore.MediaColumns.IS_PENDING, 0);
                r.update(u, v, null, null);
                return u.toString();
            } catch (Exception e) {
                android.util.Log.w("MapDrop", "video", e);
                if (u != null) r.delete(u, null, null);
                return "";
            } finally {
                f.file.delete();
            }
        }

        /** Opens the phone's own share sheet for a video this app has just put in the gallery. */
        @JavascriptInterface
        public void share(String uri) {
            Uri u = Uri.parse(uri);
            if (!"content".equals(u.getScheme()) || !android.provider.MediaStore.AUTHORITY.equals(u.getAuthority())) return;
            Intent i = new Intent(Intent.ACTION_SEND).setType("video/mp4").putExtra(Intent.EXTRA_STREAM, u).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            i.setClipData(android.content.ClipData.newRawUri("", u));
            runOnUiThread(() -> startActivity(Intent.createChooser(i, null)));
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
    protected void onDestroy() {
        unbindService(connection);
        web.destroy();
        super.onDestroy();
    }
}
