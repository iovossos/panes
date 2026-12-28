import asyncio,json
from playwright.async_api import async_playwright
s=open('ui/index.html').read()
for k,f in(('/*XTERM_CSS*/','xterm.css'),('/*XTERM_JS*/','xterm.js'),('/*FIT_JS*/','addon-fit.js')): s=s.replace(k,open('ui/'+f).read())
mock=r"""<script>
window.L=[];window.ST=window.ST0||'';const F={'C:\\Users\\y\\Desktop\\test':[['backtest',1],['scanner',1],['tool.py',0,1],['notes.txt',0,0]],'C:\\Users\\y\\Desktop\\test\\scanner':[['prices',1],['start_scanner.bat',0,1],['scanner.py',0,1],['scanner.html',0,0]],'C:\\Users\\y\\Desktop\\test\\backtest':[['start_backtest.bat',0,1],['results.txt',0,0]],'':[['C:\\',1]]};
const b64=t=>btoa(String.fromCharCode(...new TextEncoder().encode(t)));
window.apiList=async d=>{if(!(d in F))throw'nope';return F[d].map(([n,dd,r])=>({n,p:d+(d?'\\':'')+n,d:!!dd,r:!!r}))};window.apiFirst=async()=>'C:\\Users\\y\\Desktop\\test';window.apiUp=async d=>'';
window.apiStart=async(id,dir,sc,c,r)=>{L.push(['start',id,dir,sc,c,r]);if(sc.includes('bad'))throw'Cannot run '+sc;setTimeout(()=>output([{id,d:b64(sc?'\x1b[92m'+sc.split('\\').pop()+'\x1b[0m\r\nScanning. Open scanner.html to watch.\r\n14:51 checked 412: Gatekeeper 409, Crowd 2, Momentum 1 | 189.58$\r\n':'PS '+dir+'> ')}]),50)};
window.apiWrite=async(id,d)=>{L.push(['write',id,d]);output([{id,d:b64(d)}])};window.apiResize=async(...a)=>{L.push(['resize',...a])};window.apiStop=async id=>{L.push(['stop',id])};window.apiOpen=async p=>{L.push(['open',p])};window.apiSave=async x=>{ST=x};window.apiLoad=async()=>ST;window.apiGetClip=async()=>'pasted';window.apiSetClip=async x=>{L.push(['clip',x])};window.apiAccess=async(x,c)=>{L.push(['access',x])};window.apiReply=async(i,a)=>{L.push(['reply',i,a])};window.apiLog=async()=>JSON.stringify(window.LOGS||[]);window.apiLogFolder=async()=>{L.push(['folder'])};window.apiDetails=async id=>({pid:4242,started:Date.now()-75*60000,inside:['python.exe']});window.apiConnect=async()=>'Connected.';window.apiInfo=async()=>JSON.stringify({version:'1.2.0',build:22631,resume:window.RES||[]});window.apiUpdate=async x=>{L.push(['update',x])};
</script>"""
open('/tmp/ui.html','w').write(s.replace('</head>',mock+'</head>',1))
async def main():
    async with async_playwright() as p:
        b=await p.chromium.launch(executable_path='/usr/bin/google-chrome',args=['--no-sandbox']); c=await b.new_context(viewport=dict(width=1400,height=820)); g=await c.new_page(); errs=[]; g.on('pageerror',lambda e:errs.append(str(e)))
        await g.goto('file:///tmp/ui.html'); await g.wait_for_timeout(500); ev=g.evaluate; log=lambda:ev('L')
        await g.screenshot(path='/tmp/u0.png')
        await g.click('.row.dir:has-text("scanner")'); await g.wait_for_timeout(150); await g.dblclick('.row.run:has-text("start_scanner")'); await g.wait_for_timeout(400)
        st=[x for x in await log() if x[0]=='start']; assert st[0][2].endswith('test\\scanner') and st[0][3].endswith('start_scanner.bat') and st[0][4]>30,st
        await g.click('.row.dir:has-text("backtest")'); await g.wait_for_timeout(150); await g.dblclick('.row.run:has-text("start_backtest")'); await g.wait_for_timeout(300)
        assert await ev('S.slots.filter(Boolean).length')==2
        await g.dblclick('.row.run:has-text("start_scanner")'); await g.wait_for_timeout(200); assert 'already running' in await g.inner_text('#toast') and len([x for x in await log() if x[0]=='start'])==2
        await g.click('#new'); await g.wait_for_timeout(300); await g.click('#new'); await g.wait_for_timeout(500); assert await ev('S.lay.join()')=='2,2'
        await g.keyboard.type('dir'); await g.keyboard.press('Control+c'); await g.keyboard.press('Control+v'); await g.wait_for_timeout(200); w=''.join(x[2] for x in await log() if x[0]=='write'); assert w=='dir\x03pasted',repr(w)
        r0=len([x for x in await log() if x[0]=='resize']); q=await g.locator('.gx').bounding_box(); await g.mouse.move(q['x']+4,q['y']+200); await g.mouse.down(); await g.mouse.move(q['x']+180,q['y']+200,steps=5); await g.mouse.up(); await g.wait_for_timeout(300); assert await ev('S.cw[0]>S.cw[1]') and len([x for x in await log() if x[0]=='resize'])>r0
        await g.screenshot(path='/tmp/u1.png')
        await g.click('#layb'); await g.wait_for_timeout(300); await g.screenshot(path='/tmp/u3.png'); await g.click('.lay >> nth=4'); await g.wait_for_timeout(300); assert await ev('Object.keys(S.ses).length')==4 and 'in background' in await g.inner_text('#list'); assert not [x for x in await log() if x[0]=='stop']
        a=await ev('[...S.slots]'); await g.locator('.head').nth(0).drag_to(g.locator('.slot').nth(2)); await g.wait_for_timeout(300); z=await ev('[...S.slots]'); assert (a[0],a[2])==(z[2],z[0]),(a,z)
        await g.locator('.head').nth(1).dblclick(); await g.wait_for_timeout(200); assert await g.locator('.slot').count()==1; await g.locator('.head').nth(0).dblclick()
        await g.click('#ai'); await g.wait_for_timeout(150); await g.screenshot(path='/tmp/u2.png'); await g.click('#menu .it >> nth=2'); assert ['access','full'] in await log()
        for i,(t,x) in enumerate([('list_panes',{}),('open_pane',{'script':'C:\\x\\bad.bat'}),('open_pane',{'folder':'C:\\Users\\y\\Desktop\\test'}),('set_layout',{'layout':'six'}),('restart_pane',{'pane':'nope'}),('stop_pane',{'pane':z[1]})]): await ev(f'mcp({i},{json.dumps(t)},{json.dumps(x)})')
        await g.wait_for_timeout(1700); R={x[1]:x[2] for x in await log() if x[0]=='reply'}; assert len(R)==6 and R[1].startswith('error:') and json.loads(R[2])['note']=='Opened' and R[4].startswith('error:') and 'stopped' in R[5] and len(json.loads(R[0])['panes'])==4,R
        x=g.locator('.head button[aria-label=Close]').first; n=await ev('Object.keys(S.ses).length'); await x.click(); assert await ev('Object.keys(S.ses).length')==n; await g.locator('.head button.sure').click(); assert await ev('Object.keys(S.ses).length')==n-1
        i=await ev('S.slots.find(x=>x&&S.ses[x].st==="run")'); await ev(f'output([{{id:"{i}",end:true}}])'); assert await ev(f'S.ses["{i}"].st')=='done'; await g.wait_for_timeout(300); print('END:',repr(await ev(f'text(S.ses["{i}"],4)')), await ev(f'S.ses["{i}"].term.cols'))
        k=await ev('S.slots.find(x=>x&&S.ses[x].st==="run")'); long='START-'+'abcdefghij'*14+'-END'
        await ev(f'output([{{id:"{k}",d:btoa("\\r\\n{long}\\r\\n")}}])'); await g.wait_for_timeout(200); await g.set_viewport_size(dict(width=760,height=690)); await g.wait_for_timeout(500)
        await ev(f'mcp(77,"read_pane",{{pane:"{k}",lines:5}})'); await g.wait_for_timeout(200); assert long in [x for x in await log() if x[0]=='reply'][-1][2],'text lost when narrowed'
        fitok=await ev('[...document.querySelectorAll(".host")].every(h=>{const a=h.querySelector(".xterm-screen").getBoundingClientRect(),b=h.getBoundingClientRect();return a.right<=b.right-8&&a.bottom<=b.bottom+1})'); assert fitok,'text under the scrollbar'
        wrap=await ev('[...document.querySelectorAll("#bar button")].every(b=>b.offsetHeight<=32&&b.getBoundingClientRect().right<=innerWidth)'); assert wrap; await g.screenshot(path='/tmp/u4.png'); await g.set_viewport_size(dict(width=1400,height=820))
        await ev('updateReady("1.3.0")'); await g.click('#upd'); await g.wait_for_timeout(200); await g.screenshot(path='/tmp/u5.png'); await g.click('#menu .it >> nth=0'); await g.wait_for_timeout(200); assert any(x[0]=='update' and k in x[1] for x in await log())
        await g.wait_for_timeout(600); saved=await ev('ST'); g2=await c.new_page(); g2.on('pageerror',lambda e:errs.append('2:'+str(e))); await g2.add_init_script('window.ST0='+json.dumps(saved)); await g2.goto('file:///tmp/ui.html'); await g2.wait_for_timeout(500)
        assert not [x for x in await g2.evaluate('L') if x[0]=='start'] and await g2.locator('text=Nothing starts by itself').count()>0; assert ['access','full'] in await g2.evaluate('L')
        g3=await c.new_page(); g3.on('pageerror',lambda e:errs.append('3:'+str(e))); await g3.add_init_script('window.RES='+json.dumps([k])+';window.ST0='+json.dumps(saved)); await g3.goto('file:///tmp/ui.html'); await g3.wait_for_timeout(700); assert [x[1] for x in await g3.evaluate('L') if x[0]=='start']==[k]
        ag=dict(label='Claude',name='claude-ai',version='0.1.0',app='C:\\Program Files\\Claude\\Claude.exe',pid=5); x2=dict(label='codex',name='codex',version='2',app='C:\\codex.exe',pid=9); T=lambda i:f'2026-12-28T15:{i//60:02}:{i%60:02}.000+02:00'
        rs=[dict(kind='open',access='read')]+[dict(kind='connect',agent=ag)]; n=0
        def call(a,tool,args,res='ok',err='',pane=''):
            i=len(rs)+100; rs.append(dict(kind='call',id=i,agent=a,tool=tool,args=args,pane=pane)); res and rs.append(dict(kind='done',id=i,agent=a,result=res,error=err,ms=5))
        call(ag,'list_panes',{}); call(ag,'read_pane',dict(pane='p2'),pane='start_solscan.bat'); call(ag,'read_pane',dict(pane='p2'),pane='start_solscan.bat'); call(ag,'read_pane',dict(pane='p2'),pane='start_solscan.bat')
        call(ag,'type_in_pane',dict(pane='p3',text='del x'),'refused','In Panes, agents may look but not touch.'); rs.append(dict(kind='access',access='full')); call(ag,'open_pane',dict(folder='C:\\Users\\y\\Desktop\\test')); call(ag,'type_in_pane',dict(pane='p4',text='git tag v1.4.0; git push origin v1.4.0 <img src=x onerror=alert(1)>'),pane='PowerShell in test'); call(ag,'type_in_pane',dict(pane='p4',key='ctrl+c'),pane='PowerShell in test'); rs.append(dict(kind='connect',agent=x2)); call(x2,'open_pane',dict(script='C:\\x\\bad.bat'),'failed','It could not be started. Check the path.'); call(ag,'stop_pane',dict(pane='p4'),None,pane='PowerShell in test')
        for i,r in enumerate(rs): r['time']=T(i*7)
        await ev('window.LOGS='+json.dumps(rs)); await g.set_viewport_size(dict(width=1400,height=820)); await g.click('#logb'); await g.wait_for_timeout(300); await g.screenshot(path='/tmp/u6.png')
        tx=await g.inner_text('#acts'); assert '×3' in tx and 'Refused: ' in tx and 'Failed: ' in tx and 'No result recorded' in tx and '<img src=x' in tx,tx
        await g.click('#logq'); assert 'Read start' not in await g.inner_text('#acts'); await g.select_option('#logwho','codex'); t2=await g.inner_text('#acts'); assert 'codex: ' in t2 and 'Claude' not in t2
        await ev('activity({kind:"call",id:999,agent:{label:"codex",pid:9},tool:"stop_pane",pane:"tool.py",args:{pane:"p1"},time:"2026-12-28T16:00:00.000+02:00"})'); await g.wait_for_timeout(150); assert 'Stop tool.py' in await g.inner_text('#acts')
        await g.set_viewport_size(dict(width=760,height=690)); await g.wait_for_timeout(300); await g.screenshot(path='/tmp/u7.png'); await g.click('#logx'); assert not await g.is_visible('#log')
        await g.bring_to_front()
        # ids are visible, stay the same after a restart, and a right click tells more
        await g.set_viewport_size(dict(width=1400,height=820)); await ev('S.ai="full"'); await g.wait_for_timeout(200)
        ids=await ev('Object.keys(S.ses)'); assert await ev('[...document.querySelectorAll(".job .pid")].map(e=>e.textContent)')==ids; assert await ev('[...document.querySelectorAll(".head .pid")].map(e=>e.textContent).join()')==await ev('S.slots.filter(Boolean).join()')
        k=await ev('S.slots.find(x=>x&&S.ses[x].st==="run")'); await ev(f'mcp(80,"restart_pane",{{pane:"{k}"}},"Claude")'); await g.wait_for_timeout(500); assert await ev('Object.keys(S.ses).join()')==','.join(ids) and await ev(f'S.ses["{k}"].st')=='run'; assert k in await g.inner_text('#toast')
        lg=[dict(kind='call',id=1,agent=ag,tool='read_pane',args=dict(pane=k),pane=k+', PowerShell in test',time='2026-12-28T15:22:00.000+02:00'),dict(kind='call',id=2,agent=ag,tool='stop_pane',args=dict(pane='p99'),time='2026-12-28T15:23:00.000+02:00')]; await ev('window.LOGS='+json.dumps(lg))
        await g.click(f'.job[data-id="{k}"]',button='right'); await g.wait_for_timeout(300); await g.screenshot(path='/tmp/u8.png'); mt=await g.inner_text('#menu'); assert 'python.exe' in mt and '1 h 15 min' in mt and 'Claude' in mt and k+',' in mt,mt
        await g.click('#menu .li:has-text("Rename")'); await g.keyboard.type('Agent work'); await ev('paint()'); await g.keyboard.press('Enter'); await g.wait_for_timeout(200); assert await ev(f'S.ses["{k}"].name')=='Agent work' and 'Agent work' in await g.inner_text('.head:has-text("'+k+'")')
        await ev(f'mcp(81,"list_panes",{{}},"Claude")'); await g.wait_for_timeout(100); assert 'Agent work' in [x for x in await log() if x[0]=='reply'][-1][2]
        await g.click(f'.job[data-id="{k}"]',button='right'); await g.click('#menu .li:has-text("Agent activity")'); await g.click('#logq'); await g.wait_for_timeout(300); tt=await g.inner_text('#log'); assert k+' only' in tt and 'p99' not in tt,tt; await g.screenshot(path='/tmp/u9.png'); await g.click('#logp'); assert 'p99' in await g.inner_text('#acts'); await g.click('#logx')
        await g.click(f'.head:has-text("{k}")',button='right'); await g.click('#menu .li:has-text("Close")'); assert k in await ev('Object.keys(S.ses)'); await g.click('#menu .li.sure'); assert k not in await ev('Object.keys(S.ses)')
        await g.click('#layb'); await g.wait_for_timeout(200); assert (await g.locator('#menu').bounding_box())['y']<60
        print('ui ok',errs); await b.close()
asyncio.run(main())
from PIL import Image
a=[Image.open(f'/tmp/u{i}.png').convert('RGB') for i in(1,3,5,4)]; o=Image.new('RGB',(2160,1640)); o.paste(a[0],(0,0)); o.paste(a[1],(0,820)); o.paste(a[3],(1400,0)); o.paste(a[2].crop((640,0,1400,820)),(1400,820)); o.save('/tmp/u.png')
