# Renders the library's pictures with the app's own viewer. Makes the missing ones, or those named, or everything with "all".
import sys,subprocess,os,json,threading,http.server,functools,base64
from playwright.sync_api import sync_playwright
E=os.path.dirname(os.path.dirname(os.path.abspath(__file__)))+'/engine';d='/tmp/mapdrop-pictures';os.makedirs(d,exist_ok=True);os.makedirs(E+'/ui/thumbs',exist_ok=True)
import re
read=lambda f:open(E+'/'+f).read();ps=[p for f in('presets.go','gallery.go')for p in re.findall(r'\{ID: "(\w+)", Name: "[^"]+", Group',read(f))];bs=re.findall(r'\{ID: "(\w+)", Name: "[^"]+", top',read('terrain.go'));ls=re.findall(r'\{ID: "(\w+)", Name: "[^"]+",',read('wilds.go'))
big={'treehouse':1,'tree':2,'boulders':2,'pond':1,'market':1,'road':0,'castle_wall':0,'flat':0}
far={'lamps':.98,'statue':1,'wizard_tower':1.05,'cathedral':.95,'bakery':.9,'deco_tower':.9,'gazebo':.88,'ruins':.9} # tall ones need more room
what=[{'kind':'preset','id':p,'v':1,'size':big.get(p,0),**({'style':'Chequered'} if p=='flat' else {'style':'Cobbled'} if p=='road' else {'style':'Cherry'} if p=='tree' else {})} for p in ps]+[{'kind':'biome','id':b,'w':64,'d':64,'seed':3} for b in bs]+[{'kind':'biome','id':b,'w':224,'d':224,'seed':1} for b in ls]
name=lambda w:('b-' if w['kind']=='biome' else '')+w['id'];only=sys.argv[1:]
if only!=['all']:what=[w for w in what if(name(w) in only if only else not os.path.exists(f'{E}/ui/thumbs/{name(w)}.webp'))]
r=subprocess.run(['go','test','-count=1','-run','TestDump','.'],cwd=E,env={**os.environ,'DUMP':d,'WHAT':json.dumps(what)},capture_output=True,text=True);assert r.returncode==0,r.stdout[-800:]
subprocess.run(['cp',E+'/ui/view3d.js',d]);open(d+'/t.html','w').write('<canvas id=c data-keep=1 style="width:288px;height:216px"></canvas><script src=view3d.js></script><script>window.v=Viewer(c);window.shot=async(i,s,g,b,z)=>{v.load(await(await fetch(i+".bin")).arrayBuffer(),s,0,b?undefined:g);v.zoom(b?.68:z);v.turn(.62,.5);v.frame();return c.toDataURL("image/webp",.82)}</script>')
class H(http.server.SimpleHTTPRequestHandler):
    def log_message(self,*a):pass
s=http.server.ThreadingHTTPServer(('127.0.0.1',0),functools.partial(H,directory=d));threading.Thread(target=s.serve_forever,daemon=True).start()
t=0
with sync_playwright() as p:
    b=p.chromium.launch(args=['--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader','--ignore-gpu-blocklist']);g=b.new_page(viewport={'width':400,'height':300});g.goto(f'http://127.0.0.1:{s.server_port}/t.html')
    for m,w in zip(json.load(open(d+'/list.json')),what):
        u=g.evaluate('([i,s,g,b,z])=>shot(i,s,g,b,z)',[m['i'],m['size'],m['g'],w['kind']=='biome',far.get(w['id'],.8)]);x=base64.b64decode(u.split(',')[1]);t+=len(x);open(f"{E}/ui/thumbs/{name(w)}.webp",'wb').write(x)
    b.close()
print(len(what),'pictures,',t//1024,'KB')
