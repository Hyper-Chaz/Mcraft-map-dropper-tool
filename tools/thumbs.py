# Renders the library's pictures with the app's own viewer.
import subprocess,os,json,threading,http.server,functools,base64
from playwright.sync_api import sync_playwright
E=os.path.dirname(os.path.dirname(os.path.abspath(__file__)))+'/engine';d='/tmp/mapdrop-pictures';os.makedirs(d,exist_ok=True);os.makedirs(E+'/ui/thumbs',exist_ok=True)
import re
src=open(E+'/presets.go').read();ps=re.findall(r'\{ID: "(\w+)", Name: "[^"]+", Group',src);bs=re.findall(r'\{ID: "(\w+)", Name: "[^"]+", top',open(E+'/terrain.go').read())
big={'tree':2,'boulders':2,'pond':1,'market':1,'road':0,'castle_wall':0,'flat':0}
what=[{'kind':'preset','id':p,'size':big.get(p,0),**({'style':'Chequered'} if p=='flat' else {'style':'Cobbled'} if p=='road' else {'style':'Cherry'} if p=='tree' else {})} for p in ps]+[{'kind':'biome','id':b,'w':64,'d':64,'seed':3} for b in bs]
r=subprocess.run(['go','test','-count=1','-run','TestDump','.'],cwd=E,env={**os.environ,'DUMP':d,'WHAT':json.dumps(what)},capture_output=True,text=True);assert r.returncode==0,r.stdout[-800:]
subprocess.run(['cp',E+'/ui/view3d.js',d]);open(d+'/t.html','w').write('<canvas id=c data-keep=1 style="width:288px;height:216px"></canvas><script src=view3d.js></script><script>window.v=Viewer(c);window.shot=async(i,s,g,b)=>{v.load(await(await fetch(i+".bin")).arrayBuffer(),s,0,b?undefined:g);v.zoom(b?.68:.8);v.turn(.62,.5);v.frame();return c.toDataURL("image/webp",.82)}</script>')
class H(http.server.SimpleHTTPRequestHandler):
    def log_message(self,*a):pass
s=http.server.ThreadingHTTPServer(('127.0.0.1',0),functools.partial(H,directory=d));threading.Thread(target=s.serve_forever,daemon=True).start()
t=0
with sync_playwright() as p:
    b=p.chromium.launch(args=['--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader','--ignore-gpu-blocklist']);g=b.new_page(viewport={'width':400,'height':300});g.goto(f'http://127.0.0.1:{s.server_port}/t.html')
    for m,w in zip(json.load(open(d+'/list.json')),what):
        u=g.evaluate('([i,s,g,b])=>shot(i,s,g,b)',[m['i'],m['size'],m['g'],w['kind']=='biome']);x=base64.b64decode(u.split(',')[1]);t+=len(x);open(f"{E}/ui/thumbs/{'b-' if w['kind']=='biome' else ''}{w['id']}.webp",'wb').write(x)
    b.close()
print(len(what),'pictures,',t//1024,'KB')
