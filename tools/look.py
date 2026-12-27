# Works out an average colour and roughness for every block, for the 3D viewer. Only these numbers go in the app, not textures.
import json,re,os,sys,gzip
from PIL import Image
import numpy as np
D,R,OUT=sys.argv[1:4]
strip=lambda t:re.sub(r'^\s*//.*$','',t,flags=re.M)
blocks=json.loads(strip(open(D+'/blocks.json').read())); terr=json.loads(strip(open(D+'/terrain_texture.json').read()))['texture_data']
names=[i['name'][10:] for i in json.load(open(D+'/mojang-blocks.json'))['data_items']]
def path(k,i=0):
    t=terr.get(k,{}).get('textures')
    if isinstance(t,list): t=t[min(i,len(t)-1)]
    if isinstance(t,dict): t=t.get('path') or (t.get('variations') or [{}])[0].get('path')
    return t
cache={}
def avg(p):
    if p in cache: return cache[p]
    r=None
    for e in('.png','.tga'):
        f=f'{R}/{p}{e}'
        if p and os.path.exists(f):
            a=np.asarray(Image.open(f).convert('RGBA')).astype(float)
            a=a[:a.shape[1]] if a.shape[0]>a.shape[1] else a
            m=a[...,3]>40
            if m.any():
                c=a[m][:,:3]; lum=c@[.3,.59,.11]
                r=(c.mean(0),float(lum.std()),float(m.mean()))
            break
    cache[p]=r; return r
alias={'grass_block':'grass','sea_lantern':'seaLantern','brick_block':'brick_block'}
TG,TF,TW=(0xd9,0xff,0x92),(0x86,0xc4,0x40),(0x3f,0x76,0xe4)
def tint(c,t): return c*np.array(t)/255
out=[];miss=[]
for n in names:
    b=blocks.get(n) or blocks.get(alias.get(n,'')) 
    t=b.get('textures') if b else None
    if isinstance(t,str): t={'up':t,'side':t}
    if not t: miss.append(n); continue
    s=t.get('side') or t.get('south') or t.get('north') or t.get('up'); u=t.get('up') or s
    A,B=avg(path(u)),avg(path(s))
    A=A or B; B=B or A
    if not A: miss.append(n); continue
    (ca,va,oa),(cb,vb,ob)=A,B
    ov={'brown_mushroom_block':0x95704f,'red_mushroom_block':0xc8302c,'wheat':0xc9a53f,'carrots':0x5f9c33,'potatoes':0x4f8f3a,'beetroot':0x7c5a35,'reeds':0x8fbf62,'pink_petals':0xf0a8cf,'wildflowers':0xe8cf4a,'leaf_litter':0x8a5f33,'snow_layer':0xf4f9f9}
    if n in ov: ca=cb=np.array([ov[n]>>16,ov[n]>>8&255,ov[n]&255],float)
    elif n=='grass_block': ca=np.array([0x86,0xb0,0x58],float); cb=np.array([0x86,0x6a,0x43.__int__()],float)
    elif n in('short_grass','tall_grass','fern','large_fern','sugar_cane','reeds','vine'): ca=cb=tint(ca if ca.max()-ca.min()<14 else cb,TG) if ca.max()-ca.min()<14 else ca
    elif n.endswith('leaves') and ca.max()-ca.min()<14:
        k={'spruce_leaves':(0x61,0x99,0x61),'birch_leaves':(0x80,0xa7,0x55)}.get(n,TF); ca=cb=tint(ca,k)*1.12
    elif n in('water','flowing_water'): ca=cb=np.array(TW,float)*.92; va=vb=6
    elif n in('waterlily',): ca=cb=np.array((0x20,0x80,0x30),float)
    h=lambda c:'%02x%02x%02x'%tuple(int(min(255,max(0,x))) for x in c)
    out.append(f'{n}\t{h(ca)} {h(cb)} {min(60,int(max(va,vb)))}')
os.makedirs(os.path.dirname(OUT),exist_ok=True)
gzip.open(OUT,'wt').write('\n'.join(out)+'\n')
print(len(out),'blocks with colours,',len(miss),'without:',' '.join(miss[:70]))
