// Local UI fixtures only. No real device is renamed, disconnected or removed.
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
const {chromium}=require('playwright');
const root=process.env.NETHERA_TEST_ROOT||path.resolve(__dirname,'..');
(async()=>{
 const browser=await chromium.launch({channel:process.env.NETHERA_BROWSER||'chrome',headless:true});
 try{
  const context=await browser.newContext(),page=await context.newPage();const errors=[],writes=[];
  page.on('pageerror',e=>errors.push(e.message));page.on('dialog',dialog=>dialog.accept());
  let customName=null,defaultName='Detected-Mac',removed=false,fail=false;
  await context.route('**/*',async route=>{
   const req=route.request(),u=new URL(req.url());if(u.hostname!=='nethera.test')return route.abort();
   if(u.pathname.startsWith('/api/')){
    if(req.method()!=='GET')writes.push({path:u.pathname,method:req.method(),body:req.postData()});
    if(u.pathname==='/api/routers/list')return route.fulfill({json:[{id:1,dataMode:'live',connection:'online',devices:removed?[]:[{id:24,hostname:customName||defaultName,macAddress:'02:00:00:00:00:24',connectionType:'wifi',isOnline:true}]}]});
    if(u.pathname==='/api/device-management/24/name'){
     if(fail&&req.method()!=='GET')return route.fulfill({status:500,json:{}});
     if(req.method()==='PUT')customName=req.postDataJSON().name;
     if(req.method()==='DELETE')customName=null;
     return route.fulfill({json:{displayName:customName||defaultName,defaultName,customName}});
    }
    if(u.pathname==='/api/device-management/24/remove'){removed=true;return route.fulfill({json:{requestId:'remove-request-123'}});}
    if(u.pathname==='/api/router-settings')return route.fulfill({json:{fresh:true,waiting:false,report:{requestId:'remove-request-123',state:'deviceForgotten'}}});
    return route.fulfill({status:404,json:{}});
   }
   if(u.pathname==='/config.js')return route.fulfill({contentType:'text/javascript',body:"window.NETHERA_CONFIG={API_BASE_URL:'http://nethera.test',ROUTERS_PATH:'/api/routers/list'};"});
   const file=path.join(root,decodeURIComponent(u.pathname));if(!fs.existsSync(file)||!fs.statSync(file).isFile())return route.fulfill({status:404,body:''});
   return route.fulfill({body:fs.readFileSync(file),contentType:({'.html':'text/html','.js':'text/javascript','.css':'text/css','.png':'image/png'})[path.extname(file)]||'application/octet-stream'});
  });
  await page.goto('http://nethera.test/devices.html');await page.locator('.client-details-toggle').click();
  const form=page.locator('.device-name-editor');await form.locator('input').fill('Nicos MacBook');await form.locator('button[type="submit"]').click();
  await page.waitForFunction(()=>document.querySelector('.client-name').textContent==='Nicos MacBook');
  assert.equal(await form.locator('[data-reset-name]').isEnabled(),true);
  defaultName='Detected-after-reconnect';await form.locator('[data-reset-name]').click();await page.waitForFunction(()=>document.querySelector('.client-name').textContent==='Detected-after-reconnect');
  assert.equal(await form.locator('[data-reset-name]').isEnabled(),false);
  fail=true;await form.locator('input').fill('Keep this draft');await form.locator('button[type="submit"]').click();
  await page.waitForFunction(()=>document.querySelector('.device-management-status').textContent.includes('nicht gespeichert'));
  assert.equal(await form.locator('input').inputValue(),'Keep this draft');assert.equal(await form.locator('[data-remove-device]').isEnabled(),true);
  fail=false;await form.locator('[data-remove-device]').click();await page.waitForFunction(()=>document.querySelector('#statusMessage').textContent.includes('Gerät entfernt und WLAN-Verbindung getrennt'));
  assert.equal(await page.locator('.client-details-toggle').count(),0);
  assert.equal(writes.filter(w=>w.path.endsWith('/remove')).length,1);assert.deepEqual(errors,[]);
  console.log('Device management browser: rename, latest default, failure draft, router-confirmed removal passed.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
