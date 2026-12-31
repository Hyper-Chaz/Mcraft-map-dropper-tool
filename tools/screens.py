#!/usr/bin/env python3
"""Walks through the app's screens in a phone-sized browser and takes pictures.

  python3 tools/screens.py WIDTH HEIGHT TAG STEPS.py      pictures go to $OUT, /tmp/screens by default
  python3 tools/screens.py sheet TAG [SCALE] [COLUMNS]    puts them side by side in sheet.jpg

Build the engine first:   cd engine && go build -o /tmp/screens/engine .
For a console to join, run the pretend one. It writes its address to /tmp/host.addr:
  cd engine && go test -c -o /tmp/serve.test . && SERVE=1 LAND=1 /tmp/serve.test -test.run 'TestServe$' -test.timeout 60m
(HILLS=1 gives it hilly land, WALK=1 a player who walks about.)

STEPS.py runs with: g (the Playwright page), shot(name), post(path, body), get(path), tab(name), join(), shutit(),
tap(dx, dy) and drag(points) measured from the middle of the map, and go(text) for a button under it.
Needs Playwright and Chromium."""
import glob, json, math, os, re, shutil, subprocess, sys, time, urllib.request
OUT = os.environ.get('OUT', '/tmp/screens'); os.makedirs(OUT, exist_ok=True)

if sys.argv[1] == 'sheet':
    from PIL import Image
    f = sorted(glob.glob(f'{OUT}/{sys.argv[2]}-*.png')); k = float(sys.argv[3]) if len(sys.argv) > 3 else .5
    ims = [Image.open(x).convert('RGB') for x in f]; ims = [m.resize((int(m.width*k), int(m.height*k))) for m in ims]
    w, h = ims[0].size; c = min(len(ims), int(sys.argv[4]) if len(sys.argv) > 4 else 6)
    s = Image.new('RGB', ((w+8)*c, (h+8)*-(-len(ims)//c)), 'white')
    for i, m in enumerate(ims): s.paste(m, (i % c*(w+8), i//c*(h+8)))
    s.save(f'{OUT}/sheet.jpg', quality=88); print(len(f), 'pictures'); sys.exit()

from playwright.sync_api import sync_playwright
W, H, TAG = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3]
shutil.rmtree(f'{OUT}/data', ignore_errors=True); os.makedirs(f'{OUT}/data')
host = open('/tmp/host.addr').read().strip() if os.path.exists('/tmp/host.addr') else '127.0.0.1:1'
engine = subprocess.Popen([f'{OUT}/engine', '-dir', f'{OUT}/data', '-addr', '127.0.0.1:0', '-target', host], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
url = engine.stdout.readline().split()[1]; tok = url.split('t=')[1]; base = url.split('/?')[0]; errs = []; count = [0]
def post(p, b): return json.loads(urllib.request.urlopen(urllib.request.Request(base+p, data=json.dumps(b).encode(), headers={'X-Token': tok}, method='POST')).read() or b'{}')
def get(p): return json.loads(urllib.request.urlopen(urllib.request.Request(base+p, headers={'X-Token': tok})).read())
try:
    with sync_playwright() as p:
        bro = p.chromium.launch(args=['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'])
        g = bro.new_page(viewport={'width': W, 'height': H}, device_scale_factor=2, has_touch=True, is_mobile=True)
        g.on('pageerror', lambda x: errs.append(str(x))); g.on('console', lambda m: errs.append(m.text) if m.type == 'error' else None)
        def shot(s): count[0] += 1; g.screenshot(path=f'{OUT}/{TAG}-{count[0]:02d}-{s}.png')
        def tab(t): g.locator('#tabs button', has_text=t).click(); g.wait_for_timeout(700)
        def shutit():
            if g.locator('#sheet .shut').count(): g.locator('#sheet .shut').first.click(); g.wait_for_timeout(300)
        def middle(): b = g.locator('#mapc').bounding_box(); return b['x']+b['width']/2, b['y']+b['height']/2
        def tap(dx, dy): x, y = middle(); g.touchscreen.tap(x+dx, y+dy); g.wait_for_timeout(900)
        def drag(pts, wobble=0):
            x, y = middle(); g.mouse.move(x+pts[0][0], y+pts[0][1]); g.mouse.down()
            for a, c in zip(pts, pts[1:]):
                for i in range(1, 31): w = wobble*math.sin(i*.45); g.mouse.move(x+a[0]+(c[0]-a[0])*i/30+w, y+a[1]+(c[1]-a[1])*i/30+w)
            g.mouse.up(); g.wait_for_timeout(600)
        def go(t): g.locator('#tilebar button:visible', has_text=t).last.click(); g.wait_for_timeout(1500)
        def join():
            g.locator('.cons').first.click(); g.wait_for_timeout(600); g.get_by_text('Xbox', exact=True).first.click()
            for _ in range(40):
                if g.locator('#sheet .host', has_text='Join').count(): break
                g.wait_for_timeout(300)
            g.locator('#sheet .host', has_text='Join').first.click(); g.wait_for_timeout(5000); shutit(); g.wait_for_timeout(5000)
        g.goto(url); g.wait_for_timeout(700)
        sk = g.get_by_text(re.compile('^Skip'))
        if sk.count(): sk.first.click(); g.wait_for_timeout(500)
        try: exec(open(sys.argv[4]).read())
        except Exception as x: print('STOPPED', str(x)[:300]); shot('stopped')
        print('page errors', errs); bro.close()
finally: engine.kill()
