const {chromium}=require('playwright-core'),assert=require('node:assert/strict');
(async()=>{
 const b=await chromium.launch({executablePath:process.env.CHROME})
 try{
 const errors=[];
 const url=require('node:url').pathToFileURL(require('node:path').join(__dirname,'pokerbay.html')).href
 async function start(mobile){
  const page=await b.newPage({viewport:{width:1280,height:800},hasTouch:mobile,isMobile:mobile})
  page.setDefaultTimeout(1800)
  page.on('pageerror',e=>errors.push(e.stack))
  page.on('request',r=>{if(r.url()!==url)errors.push(r.url())})
  await page.goto(url);return page
 }
 const p=await start(false)
 let total=0
 for(const touch of [false,true]){
  const a=touch?await start(true):p
  for(const [width,height] of (touch?[[390,844],[844,390],[320,568],[768,1024],[568,320]]:[[1280,800],[1440,900],[1024,768],[900,620]])){
   await a.setViewportSize({width,height})
   const overlap=await a.evaluate(()=>{
    let bad=[]
    for(let count=2;count<=10;count++){size=count;
     fresh();layout()
     const items=$$('.seat,#pot,#board,#stake,.pair')
     const intersects=(a,b)=>Math.min(a.bottom,b.bottom)-Math.max(a.top,b.top)>2&&Math.min(a.right,b.right)-Math.max(a.left,b.left)>2
     for(const [i,one] of items.entries())for(const two of items.slice(i+1)){
      if(one.id.replace('seat','pair')===two.id)continue
      if(intersects(one.getBoundingClientRect(),two.getBoundingClientRect()))bad.push([size,one.id,two.id])
     }
     if(document.documentElement.scrollWidth>innerWidth||document.documentElement.scrollHeight>innerHeight)bad.push([size,'overflow'])
     for(const node of $$('.stack'))if(node.scrollWidth>node.clientWidth+1)bad.push([size,'chips'])
    }
    return bad
   });total+=9
   if(overlap.length)errors.push([width,overlap.length,overlap.slice(0,10)])
   await a.evaluate(()=>{round=0;size=6;fresh()})
   await a.waitForTimeout(300)
   const shot={1280:'desktop',390:'phone',844:'landscape'}[width]
   if(shot&&process.env.PREVIEW_SHOTS)await a.screenshot({path:require('node:path').join(process.env.PREVIEW_SHOTS,'table-'+shot+'.png')})
  }
 }
 console.log(total+' seat layouts')
 await p.setViewportSize({width:1280,height:800})
 const data=await p.evaluate(()=>{
  const tests=['A♠ 2♥ 3♦ 4♣ 5♣','A♠ A♥ A♦ 4♣ 4♠','T♠ J♠ Q♠ K♠ A♠','9♥ 9♦ 8♠ 8♥ 7♥','4♦ 4♠ 4♣ 4♥ A♦']
  return tests.map(t=>Math.floor(rank5(t.split(' '))/15**5))
 })
 assert.deepEqual(data,[4,6,8,2,7])
 await p.click('#call');await p.waitForTimeout(320)
 assert.equal(await p.locator('#board .slot').count(),1)
 await p.click('#call');await p.waitForTimeout(320);await p.click('#call');await p.waitForTimeout(320)
 assert.equal(await p.evaluate(()=>players.reduce((sum,x)=>sum+x.stack,0)),6000)
 await p.click('#next');await p.fill('#amount','10');assert(await p.locator('#raise').isDisabled())
 await p.fill('#amount','200');await p.setViewportSize({width:390,height:844});await p.waitForTimeout(120);assert.equal(await p.inputValue('#amount'),'200')
 await p.click('#raise');await p.waitForTimeout(310);await p.click('.choices button:last-child');await p.click('#raise');await p.waitForTimeout(310)
 assert.equal(await p.evaluate(()=>players.reduce((sum,x)=>sum+x.stack,0)),6000)
 await p.click('#next');await p.click('#fold');await p.waitForTimeout(320)
 assert.equal(await p.evaluate(()=>players[0].stack),970)
 await p.click('#next');await p.setViewportSize({width:1280,height:800})
 const menu=async(t,id)=>{await p.getByRole('menuitem',{name:t,exact:true}).click();await p.click('[data-command='+id+']')}
 await menu('牌桌','profile');await p.fill('#window-profile input','海风');await p.click('#faces button:nth-child(7)');await p.getByText('保存',{exact:true}).click()
 assert((await p.textContent('#seat0')).includes('海风'))
 await menu('查看','chat');await p.fill('#window-chat input','你好');await p.keyboard.press('Enter')
 assert.equal(await p.textContent('#bubble'),'你好')
 await p.click('.minimize');await p.click('#task-chat');await p.click('.close')
 await menu('查看','screen');assert(await p.isHidden('#raise'))
 assert.equal(await p.locator('#pair0 [aria-label="背面"]').count(),2)
 await menu('查看','screen');assert(await p.isVisible('#raise'))
 await menu('牌桌','seats');await p.getByText('10 人',{exact:true}).click();await p.getByText('重新发牌',{exact:true}).click()
 assert.equal(await p.locator('.seat').count(),10)
 await p.emulateMedia({forcedColors:'active'})
 await p.locator('#call').focus();await p.keyboard.down('Enter');await p.keyboard.down('Enter');await p.keyboard.up('Enter')
 assert.equal(await p.evaluate(()=>street),1)
 const count=await p.evaluate(()=>{
  let samples=0
  for(let n=2;n<=10;n++)for(let scenario=0;scenario<5;scenario++){
   size=n;fresh()
   const steps=[[40,0,0],[970],[-1],[80,100,790],[40,20,-1]][scenario]
   for(const step of steps){
    lock=false
    action(step)
    if(players.reduce((s,p)=>s+p.stack,pot)!==1000*n||players.some(p=>p.stack<0))throw Error('筹码不守恒')
   }
   if(!ended||pot!==0)throw Error('结算未完成')
   samples++
  }
  return samples
 })
 assert.equal(count,45)
 console.log(count+' practice hands')
 assert.deepEqual(errors,[])
 console.log('Interaction tests passed. No external requests.')
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
