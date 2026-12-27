package app.mapdrop;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.Intent;
import android.graphics.Typeface;
import android.graphics.drawable.ClipDrawable;
import android.graphics.drawable.ColorDrawable;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.text.TextUtils;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowInsets;
import android.webkit.CookieManager;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;
import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLDecoder;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * A plain browser for map sites. It has none of the app's own page or bridge in it. When a site starts a download, it
 * fetches the file itself, checks that it's a map, and hands it back to MapDrop. Nothing else is ever saved.
 */
public class BrowseActivity extends Activity {
    private static final int DEEP = 0xff14262c, LIFT = 0xff28474f, MIST = 0xffe6f0ee, REED = 0xffa3bbbc, HAY = 0xfff4c553, INK = 0xff1d2410;
    private static final long MOST = 2L << 30;

    private WebView web;
    private TextView host, note, act;
    private LinearLayout tray;
    private ProgressBar bar, got;
    private volatile Thread job;
    private volatile boolean stop;

    /** Only ordinary web pages, and never this phone itself, where the engine listens. */
    static boolean safe(Uri u) {
        String h = u == null ? null : u.getHost();
        if (h == null || !"https".equalsIgnoreCase(u.getScheme())) return false;
        h = h.toLowerCase(Locale.ROOT);
        return h.contains(".") && !h.endsWith(".localhost") && !h.endsWith(".local") && !h.matches("[0-9.]+") && !h.contains(":");
    }

    @SuppressLint("SetJavaScriptEnabled")
    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        LinearLayout all = new LinearLayout(this);
        all.setOrientation(LinearLayout.VERTICAL);
        all.setBackgroundColor(DEEP);
        all.setOnApplyWindowInsetsListener((v, in) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets i = in.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(i.left, i.top, i.right, i.bottom);
                return WindowInsets.CONSUMED;
            }
            return in;
        });
        LinearLayout top = new LinearLayout(this);
        top.setGravity(Gravity.CENTER_VERTICAL);
        top.addView(button("\u2715", "Back to MapDrop", v -> finish()));
        host = text(16, MIST);
        host.setTypeface(Typeface.create("sans-serif-condensed", Typeface.BOLD));
        host.setSingleLine(true);
        host.setEllipsize(TextUtils.TruncateAt.START);
        top.addView(host, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        top.addView(button("\u2039", "Previous page", v -> { if (web.canGoBack()) web.goBack(); }));
        top.addView(button("\u21bb", "Reload", v -> web.reload()));
        TextView out = button("Use my browser", "Open this page in my own browser", v -> outside());
        out.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        top.addView(out);
        all.addView(top, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(54)));
        bar = progress();
        all.addView(bar, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(3)));

        web = new WebView(this);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setUseWideViewPort(true);
        s.setLoadWithOverviewMode(true);
        s.setBuiltInZoomControls(true);
        s.setDisplayZoomControls(false);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setGeolocationEnabled(false);
        s.setJavaScriptCanOpenWindowsAutomatically(false);
        s.setSupportMultipleWindows(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                Uri u = r.getUrl();
                if (safe(u)) return false;
                if (r.isForMainFrame() && "http".equalsIgnoreCase(u.getScheme())) { // try the secure address instead
                    Uri t = u.buildUpon().scheme("https").build();
                    if (safe(t)) v.loadUrl(t.toString());
                }
                return true; // anything else would open another app
            }

            @Override
            public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) {
                String h = r.getUrl().getHost();
                if (h != null && (h.equals("localhost") || h.endsWith(".localhost") || h.startsWith("127.") || h.equals("0.0.0.0") || h.contains(":") || h.startsWith("["))) {
                    return new WebResourceResponse("text/plain", "utf-8", new ByteArrayInputStream(new byte[0]));
                }
                return null;
            }

            @Override
            public void doUpdateVisitedHistory(WebView v, String url, boolean again) {
                name(url);
            }

            @Override
            public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
                finish();
                return true;
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            @Override
            public void onProgressChanged(WebView v, int p) {
                bar.setProgress(p);
                bar.setVisibility(p < 100 ? View.VISIBLE : View.INVISIBLE);
            }
        });
        web.setDownloadListener((url, agent, disposition, type, size) -> fetch(url, agent, disposition, web.getUrl()));
        all.addView(web, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));

        tray = new LinearLayout(this);
        tray.setGravity(Gravity.CENTER_VERTICAL);
        tray.setPadding(dp(16), dp(10), dp(12), dp(10));
        LinearLayout words = new LinearLayout(this);
        words.setOrientation(LinearLayout.VERTICAL);
        note = text(15, MIST);
        words.addView(note);
        got = progress();
        LinearLayout.LayoutParams g = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(6));
        g.topMargin = dp(8);
        words.addView(got, g);
        tray.addView(words, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        act = button("Stop", "Stop the download", v -> { if (job != null) stop = true; else tray.setVisibility(View.GONE); });
        act.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        tray.addView(act);
        say("Tap a map's download button. MapDrop catches the file.", -1, "OK");
        all.addView(tray);
        setContentView(all);
        if (state == null || web.restoreState(state) == null) web.loadUrl(getIntent().getDataString());
    }

    private int dp(float n) { return Math.round(n * getResources().getDisplayMetrics().density); }

    private TextView text(int size, int color) {
        TextView t = new TextView(this);
        t.setTextSize(TypedValue.COMPLEX_UNIT_SP, size);
        t.setTextColor(color);
        return t;
    }

    private TextView button(String label, String about, View.OnClickListener f) {
        TextView t = text(21, MIST);
        t.setText(label);
        t.setContentDescription(about);
        t.setGravity(Gravity.CENTER);
        t.setMinWidth(dp(48));
        t.setMinHeight(dp(48));
        t.setPadding(dp(12), 0, dp(12), 0);
        TypedValue v = new TypedValue();
        getTheme().resolveAttribute(android.R.attr.selectableItemBackgroundBorderless, v, true);
        t.setBackgroundResource(v.resourceId);
        t.setFocusable(true);
        t.setOnClickListener(f);
        return t;
    }

    private ProgressBar progress() {
        ProgressBar p = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
        p.setMax(100);
        p.setProgressDrawable(new ClipDrawable(new ColorDrawable(HAY), Gravity.START, ClipDrawable.HORIZONTAL));
        p.setBackgroundColor(LIFT);
        return p;
    }

    private void name(String url) {
        String h = url == null ? null : Uri.parse(url).getHost();
        host.setText(h == null ? "" : h.startsWith("www.") ? h.substring(4) : h);
    }

    /** Shows a message at the bottom. percent is -1 when there's nothing to measure. */
    private void say(String m, int percent, String button) {
        tray.setVisibility(View.VISIBLE);
        note.setText(m);
        got.setVisibility(percent < 0 ? View.GONE : View.VISIBLE);
        got.setProgress(Math.max(0, percent));
        act.setText(button);
    }

    private void outside() {
        Uri u = web.getUrl() == null ? null : Uri.parse(web.getUrl());
        if (!safe(u)) return;
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, u));
            say("After downloading there, open the file and pick MapDrop, or use Open a file.", -1, "OK");
        } catch (android.content.ActivityNotFoundException e) {
            say("There's no other browser on this phone.", -1, "OK");
        }
    }

    private void fetch(String url, String agent, String disposition, String from) {
        if (job != null) {
            say("One download at a time. Wait for this one, or stop it.", got.getProgress(), "Stop");
            return;
        }
        if (!safe(Uri.parse(url))) {
            say("This site hands out files in a way MapDrop can't catch. Tap Use my browser and download it there.", -1, "OK");
            return;
        }
        String cookie = CookieManager.getInstance().getCookie(url);
        stop = false;
        say("Starting the download", 0, "Stop");
        job = new Thread(() -> {
            String name = null, wrong = null;
            File dir = new File(getFilesDir(), "engine"), part = new File(dir, "download.part");
            try {
                dir.mkdirs();
                name = get(url, agent, cookie, disposition, from, part);
                if (!part.renameTo(new File(dir, "incoming.bin"))) throw new IOException("the phone couldn't save it");
            } catch (Refused e) {
                wrong = e.getMessage();
            } catch (Exception e) {
                wrong = stop ? null : "The download didn't finish. Check your connection and try again.";
            }
            part.delete();
            String n = name, w = wrong;
            runOnUiThread(() -> {
                job = null;
                if (isFinishing() || isDestroyed()) return;
                if (n != null && w == null) {
                    setResult(RESULT_OK, new Intent().putExtra("name", n));
                    finish();
                } else if (w != null) say(w, -1, "OK");
                else tray.setVisibility(View.GONE);
            });
        });
        job.start();
    }

    private static class Refused extends IOException {
        Refused(String m) { super(m); }
    }

    private String get(String url, String agent, String cookie, String disposition, String from, File part) throws IOException {
        String first = Uri.parse(url).getHost();
        for (int hop = 0; hop < 8; hop++) {
            if (!safe(Uri.parse(url))) throw new Refused("That link leads somewhere MapDrop won't open.");
            HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
            try {
                c.setInstanceFollowRedirects(false);
                c.setConnectTimeout(20000);
                c.setReadTimeout(30000);
                c.setRequestProperty("User-Agent", agent);
                if (from != null && from.startsWith("https:")) c.setRequestProperty("Referer", from);
                // Cookies only ever go back to the site they came from.
                String mine = Uri.parse(url).getHost().equals(first) ? cookie : CookieManager.getInstance().getCookie(url);
                if (mine != null) c.setRequestProperty("Cookie", mine);
                int code = c.getResponseCode();
                if (code >= 300 && code < 400 && c.getHeaderField("Location") != null) {
                    url = new URL(new URL(url), c.getHeaderField("Location")).toString();
                    continue;
                }
                if (code != 200) throw new Refused("The site wouldn't give MapDrop the file (" + code + "). Tap Use my browser and download it there.");
                String d = c.getHeaderField("Content-Disposition");
                String name = fileName(d != null ? d : disposition, url);
                long size = c.getContentLengthLong(), n = 0;
                if (size > MOST) throw new Refused("That file is over 2 GB, which is more than MapDrop can open.");
                try (InputStream in = c.getInputStream(); OutputStream out = new FileOutputStream(part)) {
                    byte[] b = new byte[1 << 16];
                    long shown = 0;
                    for (int k; (k = in.read(b)) > 0; ) {
                        if (stop) throw new IOException("stopped");
                        if (n == 0 && !map(b, k)) throw new Refused("\u201c" + name + "\u201d isn't a map file. Look for a .mcworld, .zip, .mcstructure or .schem download.");
                        out.write(b, 0, k);
                        n += k;
                        if (n > MOST) throw new Refused("That file is over 2 GB, which is more than MapDrop can open.");
                        if (System.currentTimeMillis() - shown > 200) {
                            shown = System.currentTimeMillis();
                            int p = size > 0 ? (int) (100 * n / size) : 50;
                            String m = name + ", " + String.format(Locale.UK, "%.1f MB", n / 1e6);
                            runOnUiThread(() -> { if (job != null) say(m, p, "Stop"); });
                        }
                    }
                }
                if (n == 0 || size > 0 && n < size) throw new IOException("cut off");
                return name;
            } finally {
                c.disconnect();
            }
        }
        throw new Refused("That download kept sending MapDrop somewhere else.");
    }

    /** Maps are zip files, gzipped schematics, or structure files. The .rar and .7z kinds pass too, as MapDrop explains what to do with them. */
    private static boolean map(byte[] b, int n) {
        if (n < 4) return false;
        int x = b[0] & 255, y = b[1] & 255;
        return x == 'P' && y == 'K' || x == 0x1f && y == 0x8b || x == 10 && y == 0 && b[2] == 0 || x == 'R' && y == 'a' && b[2] == 'r' || x == '7' && y == 'z';
    }

    private static final Pattern STAR = Pattern.compile("filename\\*\\s*=\\s*(?:UTF-8|utf-8)''([^;]+)"), PLAIN = Pattern.compile("filename\\s*=\\s*\"?([^\";]+)");

    private static String fileName(String d, String url) {
        String n = null;
        try {
            Matcher m = STAR.matcher(d == null ? "" : d);
            if (m.find()) n = URLDecoder.decode(m.group(1).trim().replace("+", "%2B"), "UTF-8");
            else if ((m = PLAIN.matcher(d == null ? "" : d)).find()) n = m.group(1).trim();
        } catch (Exception e) {
            // fall back on the address
        }
        if (n == null || n.isEmpty()) n = Uri.parse(url).getLastPathSegment();
        if (n == null || n.isEmpty()) n = "map.zip";
        n = n.replaceAll("[\\\\/\\p{Cntrl}]", " ").trim();
        return n.length() > 120 ? n.substring(n.length() - 120) : n;
    }

    @Override
    protected void onSaveInstanceState(Bundle b) {
        super.onSaveInstanceState(b);
        web.saveState(b);
    }

    @SuppressWarnings("deprecation")
    @Override
    public void onBackPressed() {
        if (web.canGoBack()) web.goBack();
        else super.onBackPressed();
    }

    @Override
    protected void onPause() {
        super.onPause();
        web.onPause();
    }

    @Override
    protected void onResume() {
        super.onResume();
        web.onResume();
    }

    @Override
    protected void onDestroy() {
        stop = true;
        web.destroy();
        super.onDestroy();
    }
}
