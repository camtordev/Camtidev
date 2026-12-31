# lectura.py [guarda]: reads the 100 projects with inventory with /tmp/bunji-lectura/bbx (bunji-brain); the projects are cloned in /tmp/bunji-lectura/proyectos and compares each measure with the saved ones
import os,json,subprocess,sys,collections,concurrent.futures as F,importlib.util
S='/tmp/bunji-lectura'; H='/home/user/Camtidev/docs/bto2/herramientas/medir.py'
spec=importlib.util.spec_from_file_location('m',H); M=importlib.util.module_from_spec(spec); spec.loader.exec_module(M)
I='/home/user/Camtidev/docs/cerebros/herramientas/'; inv={}
for d in('inventarios','inventarios-ciegos'):
    for x in os.listdir(I+d):
        if x.endswith('.json') and os.path.isdir('/tmp/bunji-lectura/proyectos/'+x[:-5]): inv[x[:-5]]=f'{I}{d}/{x}'
os.makedirs(S+'/tb',exist_ok=True)
def go(n): return n,subprocess.run([S+'/bbx','--code','/tmp/bunji-lectura/proyectos/'+n,'-o',f'{S}/tb/{n}.bto'],capture_output=True).returncode
bad=[n for n,rc in F.ThreadPoolExecutor(4).map(go,sorted(inv)) if rc]
K=['pantallas','pantallas ciertas','campos','campos ciertos','obligatorio','reglas/total','reglas ciertas','permisos']; R={}; tot=collections.defaultdict(lambda:[0,0]); fw=collections.defaultdict(lambda:collections.defaultdict(lambda:[0,0]))
for n in inv:
    if n in bad: continue
    d=json.load(open(inv[n])); m=M.medir(d,f'{S}/tb/{n}.bto'); a=sum(len({M.C.comparable(x) for x in q.get('rules',[]) if M.C.comparable(x)}) for f in d['forms'] for q in f['fields'] if q.get('type') not in('hidden','submit')); m['reglas/total']=(m['reglas'][0],a); R[n]={k:list(m[k]) for k in K}
    g=d.get('framework','?').lower(); g=next((x for x in('laravel','django','flask','express','next','spring','rails','php') if x in g),'otro')
    for k in K:
        for D in(tot,fw[g]): D[k][0]+=m[k][0]; D[k][1]+=m[k][1]
    fw[g]['n'][0]+=1
p=lambda v:f'{100*v[0]/v[1]:.0f}%' if v[1] else '-'
f=S+'/todos.json'
if sys.argv[1:]==['guarda']: json.dump(R,open(f,'w'))
elif os.path.exists(f):
    old=json.load(open(f))
    for n in sorted(R):
        c=[(k,p(old[n][k])+'→'+p(R[n][k]),(R[n][k][0]/max(1,R[n][k][1]))-(old[n][k][0]/max(1,old[n][k][1]))) for k in K if n in old and old[n][k]!=R[n][k]]
        c=[x for x in c if abs(x[2])>.004]
        if c: print(('PEOR ' if any(x[2]<0 for x in c) else 'mejor'),n,*[f'{x[0]} {x[1]}' for x in c],sep=' | ')
print('fallan',bad); print('TOTAL',len(R),*[f'{k} {p(tot[k])}' for k in K],sep=' | ')
for g in sorted(fw): print(g,fw[g]['n'][0],*[f'{k} {p(fw[g][k])}' for k in K],sep=' | ')
