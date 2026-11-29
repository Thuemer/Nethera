#!/usr/bin/env python3
"""Real IPv4/IPv6 packets in disposable Linux namespaces; no home-router access.
Use production fixtures exported by TestDNSGuardExportFixtures. Requires root,
nftables, iproute2, dnsmasq and a disposable privileged container.
"""
import json, pathlib, subprocess as sp, sys, time, uuid

root = pathlib.Path(sys.argv[1])
prefix = 'ndg' + uuid.uuid4().hex[:6]
names = {n: prefix+n for n in ('r','c','u','s')}
children = []
checks = []
def cmd(*args, text=None):
    return sp.run(args, input=text, text=True, capture_output=True, check=True, timeout=12).stdout

def run(ns, *args, **kw):
    return cmd('ip','netns','exec',names[ns],*args,**kw)

def spawn(ns,*args):
    p=sp.Popen(['ip','netns','exec',names[ns],*args],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
    children.append(p)

def link(a, da, b, db):
    x,y=prefix+'x',prefix+'y'
    cmd('ip','link','add',x,'type','veth','peer','name',y)
    for ns,old,new in ((a,x,da),(b,y,db)):
        cmd('ip','link','set',old,'netns',names[ns]);run(ns,'ip','link','set',old,'name',new);run(ns,'ip','link','set',new,'up')

def addr(ns,dev,ip):run(ns,'ip','addr','add',ip,'dev',dev)

# Byte-level query with UDP or TCP framing: NXDOMAIN is RCODE 3, public answer 0.
query_code='''import socket,struct,sys
host,proto=sys.argv[1:3]; domain=sys.argv[3] if len(sys.argv)>3 else 'mask.icloud.com'; typ=1 if ':' not in host else 28
q=struct.pack('!6H',31,0x100,1,0,0,0)+b''.join(bytes([len(x)])+x.encode() for x in domain.split('.'))+b'\\0'+struct.pack('!HH',typ,1)
s=socket.socket(socket.AF_INET6 if ':' in host else socket.AF_INET,socket.SOCK_DGRAM if proto=='udp' else socket.SOCK_STREAM);s.settimeout(2);s.connect((host,53))
s.send(q if proto=='udp' else struct.pack('!H',len(q))+q)
a=s.recv(4096)
if proto=='tcp':a=a[2:]
print(a[3]&15)
'''
connect_code='''import socket,sys
s=socket.socket(socket.AF_INET6 if ':' in sys.argv[1] else socket.AF_INET);s.settimeout(1)
print(s.connect_ex((sys.argv[1],int(sys.argv[2])))==0)
'''
server_code='''import socket,selectors
sel=selectors.DefaultSelector()
for family,host in ((socket.AF_INET,'0.0.0.0'),(socket.AF_INET6,'::')):
 for port in (443,853):
  s=socket.socket(family);s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
  if family==socket.AF_INET6:s.setsockopt(socket.IPPROTO_IPV6,socket.IPV6_V6ONLY,1)
  s.bind((host,port));s.listen();sel.register(s,selectors.EVENT_READ)
while True:
 for key,_ in sel.select():c,_=key.fileobj.accept();c.close()
'''

def expect(label,actual,want):
    assert actual==want, (label,actual,want)
    checks.append(label)

try:
    for ns in names.values():cmd('ip','netns','add',ns);cmd('ip','-n',ns,'link','set','lo','up')
    run('r','ip','link','add','br-lan','type','bridge');run('r','ip','link','set','br-lan','up')
    addr('r','br-lan','192.0.2.1/24');addr('r','br-lan','fd42::1/64')
    for ns,last in (('c',1),('u',2)):
        link('r','lan'+ns,ns,'eth0');run('r','ip','link','set','lan'+ns,'master','br-lan')
        run(ns,'ip','link','set','eth0','address',f'02:00:00:00:00:0{last}')
        addr(ns,'eth0',f'192.0.2.{last+10}/24');addr(ns,'eth0',f'fd42::{last+10}/64')
        run(ns,'ip','route','add','default','via','192.0.2.1');run(ns,'ip','-6','route','add','default','via','fd42::1')
    link('r','wan','s','eth0')
    addr('r','wan','10.55.0.1/24');addr('s','eth0','10.55.0.2/24');addr('r','wan','fd43::1/64');addr('s','eth0','fd43::2/64')
    addr('s','lo','203.0.113.66/32');addr('s','lo','2001:db8::66/128')
    addr('s','lo','203.0.113.55/32');addr('s','lo','2001:db8::55/128')
    addr('s','lo','1.1.1.1/32');addr('s','lo','2606:4700:4700::1111/128')
    run('s','ip','route','add','default','via','10.55.0.1');run('s','ip','-6','route','add','default','via','fd43::1')
    run('r','ip','route','add','203.0.113.66/32','via','10.55.0.2');run('r','ip','-6','route','add','2001:db8::66/128','via','fd43::2')
    run('r','ip','route','add','203.0.113.55/32','via','10.55.0.2');run('r','ip','-6','route','add','2001:db8::55/128','via','fd43::2')
    run('r','ip','route','add','1.1.1.1/32','via','10.55.0.2');run('r','ip','-6','route','add','2606:4700:4700::1111/128','via','fd43::2')
    run('r','sysctl','-qw','net.ipv4.ip_forward=1');run('r','sysctl','-qw','net.ipv6.conf.all.forwarding=1')
    (root/'public.conf').write_text('address=/mask.icloud.com/203.0.113.8\naddress=/mask.icloud.com/2001:db8::8\naddress=/blocked.example/203.0.113.66\naddress=/blocked.example/2001:db8::66\n')
    for ns,config in (('r','dns.conf'),('s','public.conf')):
        spawn(ns,'dnsmasq','--no-daemon','--no-hosts','--no-resolv','--bind-interfaces','--conf-file='+str(root/config),'--pid-file=')
    spawn('s','python3','-c',server_code)
    time.sleep(2)
    for host in ('1.1.1.1','2606:4700:4700::1111'):
        expect('before-filter/external-DNS/'+host,run('c','python3','-c',query_code,host,'udp','blocked.example').strip(),'0')
    for host in ('203.0.113.66','2001:db8::66'):
        expect('before-filter/cached-site/'+host,run('c','python3','-c',connect_code,host,'443').strip(),'True')
    web_sets=json.loads((root/'web-sets.json').read_text())
    for mode in ('device','network'):
        content='table inet fw4 {\n'+(root/(mode+'.nft')).read_text()+'\n}'
        run('r','nft','--check','-f','-',text=content);run('r','nft','-f','-',text=content)
        run('r','nft','-f','-',text='flush set inet fw4 nethera_dns_relay4\nadd element inet fw4 nethera_dns_relay4 { 203.0.113.55 timeout 10m }\nflush set inet fw4 nethera_dns_relay6\nadd element inet fw4 nethera_dns_relay6 { 2001:db8::55 timeout 10m }\n')
        run('r','nft','-f','-',text=f"add element inet fw4 {web_sets[mode]['4']} {{ 203.0.113.66 timeout 600s }}\nadd element inet fw4 {web_sets[mode]['6']} {{ 2001:db8::66 timeout 600s }}\n")
        for ns in ('c','u'):
            protected=mode=='network' or ns=='c'
            for host in ('1.1.1.1','2606:4700:4700::1111'):
                for proto in ('udp','tcp'):
                    expect(f'{mode}/{ns}/{host}/DNS-{proto}',run(ns,'python3','-c',query_code,host,proto).strip(),'3' if protected else '0')
                for port in (443,853):
                    expect(f'{mode}/{ns}/{host}/{port}',run(ns,'python3','-c',connect_code,host,str(port)).strip(),'False' if protected else 'True')
            for host in ('203.0.113.55','2001:db8::55'):
                expect(f'{mode}/{ns}/{host}/cached-relay',run(ns,'python3','-c',connect_code,host,'443').strip(),'False' if protected else 'True')
            for host in ('203.0.113.66','2001:db8::66'):
                expect(f'{mode}/{ns}/{host}/cached-website-IP',run(ns,'python3','-c',connect_code,host,'443').strip(),'False' if protected else 'True')
            for host in ('10.55.0.2','fd43::2'):
                expect(f'{mode}/{ns}/{host}/ordinary-HTTPS',run(ns,'python3','-c',connect_code,host,'443').strip(),'True')
        expect(mode+'/router-originated-DNS',run('r','python3','-c',query_code,'1.1.1.1','udp').strip(),'0')
        run('r','nft','delete','table','inet','fw4')
    for host in ('1.1.1.1','2606:4700:4700::1111'):
        expect('disabled/'+host,run('c','python3','-c',query_code,host,'udp').strip(),'0')
    for host in ('203.0.113.66','2001:db8::66'):
        expect('disabled-website/'+host,run('c','python3','-c',connect_code,host,'443').strip(),'True')
    print(json.dumps({'passed':len(checks),'checks':checks},indent=2))
finally:
    for p in children:p.terminate()
    for p in children:
        try:p.wait(timeout=3)
        except sp.TimeoutExpired:p.kill();p.wait()
    for ns in names.values():sp.run(['ip','netns','delete',ns],capture_output=True)
