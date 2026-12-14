import {initializeApp} from 'https://www.gstatic.com/firebasejs/11.10.0/firebase-app.js';
import {getAuth,onAuthStateChanged,signInAnonymously} from 'https://www.gstatic.com/firebasejs/11.10.0/firebase-auth.js';
import {getDatabase,ref,get,set,update,onValue,onDisconnect,runTransaction,serverTimestamp} from 'https://www.gstatic.com/firebasejs/11.10.0/firebase-database.js';
import {firebaseConfig} from './firebase-config.js';
import {NAMES,EFFECT,arr,uid,lobby,normalize,act,views,timeout} from './engine.js?v=2.20';
import {newMemory,observe,decideWeak,model} from './cpu.js?v=2.17';
import {standardRequest,standardAction,trivialAction,debugHostReady,debugCardRank,debugSnapshotRequest,debugHostPlayer,debugHostRanks} from './cpu-standard.js?v=2.10';
import {CPU_LIMIT_MS,THINKING_MS,newTurnBudget,budgetFor,charge,debugAttempt,reservedRoom} from './cpu-runtime.js?v=2.18';
const cpuLabel=level=>level==='new1'?'NEW1':level==='strong'?'OLD3':'弱';
let new1Ready=false;
function cpuWorkerFor(level,current){const variant=level==='new1'?'new1':'old3';if(current?.xenoVariant===variant)return current;current?.terminate();const w=new Worker(new URL(variant==='new1'?'./cpu-worker-new1.js?v=2.20':'./cpu-worker.js?v=2.19',import.meta.url));w.xenoVariant=variant;return w;}
let cpuWorker=null,warmWorker=null,cpuSerial=0,cpuThinking=false,cpuTimers=[],cpuBudget=newTurnBudget(),cpuChargeStart=null;
let cpuDebug={enabled:localStorage.getItem('xenoDebugCPU')==='1',failures:0},cpuDebugLatest=null,cpuDebugLines=[],cpuDebugRound='',debugWorker=null,debugRequestKey='',debugSnapshot=null,debugSeq=0,debugUpdatedAt='';
function clearDebugSnapshot(){debugWorker?.terminate();debugWorker=null;debugRequestKey='';debugSnapshot=null;debugUpdatedAt='';debugSeq++;}
function clearCPUDisplay(){for(const t of cpuTimers)clearTimeout(t);cpuTimers=[];cpuThinking=false;}
function cancelCPUWorker(){cpuSerial++;clearCPUDisplay();if(cpuChargeStart!==null){charge(cpuBudget,performance.now()-cpuChargeStart);cpuChargeStart=null;}if(cpuWorker){cpuWorker.terminate();if(warmWorker===cpuWorker)warmWorker=null;cpuWorker=null;}}
function resetCPUBridge(){clearDebugSnapshot();cancelCPUWorker();warmWorker?.terminate();warmWorker=null;cpuBudget=newTurnBudget();cpuDebugLatest=null;cpuDebugLines=[];cpuDebugRound='';}
function debugActive(){return !!(cpuDebug.enabled&&host&&pub&&arr(pub.order).length===2&&pub.players[me]&&!pub.players[me].cpuLevel&&arr(pub.order).some(u=>u!==me&&pub.players[u].cpuLevel));}
function debugReady(){return debugHostReady(cpuDebug.enabled,host,pub,state,me);}
function debugRecord(u,result,action,elapsed,stage){if(!debugActive())return;const k=code+':'+pub.round;if(cpuDebugRound!==k){cpuDebugRound=k;cpuDebugLatest=null;cpuDebugLines=[];}const label={proven_win:'確定勝利を優先',avoid_proven_loss:'確定敗北を回避'};const why=label[result?.reason]||result?.reason||'従来の軽量判断';const chosen=action.type==='play'?state.players[u].hand.find(c=>c.id===action.id)?.n:action.type==='sage'?result?.rank??state.choices?.[action.index]:action.type==='guess'?action.n:action.type==='pick'?result?.rank:null;let line=`${chosen?chosen+'：':''}${why}（${(elapsed/1000).toFixed(2)}秒${stage?'・'+stage:''}）`;if(result?.scores?.length===2)line+=` / ${result.pair[0]}:${(result.scores[0]*100).toFixed(1)}% ${result.pair[1]}:${(result.scores[1]*100).toFixed(1)}%`;if(result?.belief)cpuDebugLatest={belief:result.belief,reserve:result.reserveBelief,phase:pub.phase,turn:pub.turnSerial};cpuDebugLines.push(line);cpuDebugLines=cpuDebugLines.slice(-40);scheduleRender();}
function cpuDecision(v,u,session,token,done){
 const finish=a=>{if(code===session&&state?.token===token&&cpuCanAct(u))done(a)};
 const inputs=[structuredClone(v.public),structuredClone(v.private[u]),u,structuredClone(cpuMems[u])];const [p,own]=inputs;
 const weak=()=>{if(p.phase==='pick'&&p.effect===5)return trivialAction(p,own,u);const a=decideWeak(...inputs);if(a)return a;const token=p.token;if(p.phase==='play'){const c=own.hand.find(c=>c.n!==10);if(c)return {type:'play',id:c.id,token};}if(p.phase==='guess')return {type:'guess',n:1,token};if(p.phase==='sage')return {type:'sage',index:0,token};if(p.phase==='pick'){const c=arr(p.players[p.target].hand)[0];if(c)return {type:'pick',id:c.id,token};}return null};const trivial=p.order.length===2?trivialAction(p,own,u):null;
 if(p.order.length!==2||state.players[u].cpuLevel==='weak'){const a=weak();if(a&&debugActive()){const other=p.order.find(x=>x!==u),d=Array(11).fill(0);for(const x of model(p,own,u,inputs[3]).of(p.players[other].hand[0]||{}))d[x.n]=x.p;debugRecord(u,{belief:d,reason:'従来の軽量判断'},a,0,'弱');}return finish(a)}
 if(trivial&&p.phase!=='play'){debugRecord(u,null,trivial,0,p.effect===5?'裏向きから無作為':'効果処理');return finish(trivial)}
 cancelCPUWorker();const id=cpuSerial;const key=[session,p.round,p.turnSerial,u].join(':');const remaining=budgetFor(cpuBudget,key),started=performance.now();
 const request=standardRequest(p,own,u,state.cpuTrace?.[u],p.phase==='play'?cpuBudget.plan:0,cpuBudget.deepLimit);
 // Preserve the Sage plan even if the shared deadline has been consumed.
 const planned=p.phase==='play'&&cpuBudget.plan?standardAction({rank:cpuBudget.plan},p,own,u):null;
 let base=null,baseAction=null,worker=null;
 function complete(result,action,stage,terminate=false){if(cpuSerial!==id)return;const elapsed=performance.now()-started;charge(cpuBudget,elapsed);cpuChargeStart=null;clearCPUDisplay();cpuSerial++;cpuWorker=null;if(worker){worker.onmessage=null;worker.onerror=null;if(terminate){worker.terminate();if(warmWorker===worker)warmWorker=null;}}if(p.phase==='sage')cpuBudget.plan=result?.plan||0;if(['play','sage'].includes(p.phase)&&Number.isInteger(result?.deepLimit))cpuBudget.deepLimit=result.deepLimit;const a=action||baseAction||planned||trivial||weak();if(a){debugRecord(u,result,a,elapsed,stage);finish(a)}}
 if(remaining<=0){complete(null,planned||trivial||weak(),'時間上限');return;}
 if(!request.trace.length){complete(null,trivial||weak(),'旧ルーム：軽量判断');return;}
 try{
  worker=warmWorker=cpuWorkerFor(p.players[u].cpuLevel,warmWorker);cpuWorker=worker;cpuChargeStart=started;
  worker.onmessage=({data})=>{if(data.id!==id||cpuSerial!==id)return;if(data.error){console.warn('標準CPU:',data.error);if(!baseAction)toast('標準CPUの読み込み／判断に失敗。軽量判断で続行します。');complete(base,baseAction,'軽量判断',true);return;}const a=standardAction(data.result,p,own,u);if(data.stage==='fallback'){if(a){base=data.result;baseAction=a;}return;}if(data.result?.warning)console.warn('標準CPU:',data.result.warning);complete(a?data.result:base,a||baseAction,data.result?.timedOut?'時間上限':data.result?.warning?'基本評価':'標準');};
  worker.onerror=e=>{console.warn('標準CPU worker:',e.message);if(!baseAction)toast('標準CPUを起動できません。軽量判断で続行します。');complete(base,baseAction,'軽量判断',true)};
  const cap=Math.max(1,remaining-(p.phase==='sage'||p.phase==='play'?200:0));
  cpuTimers.push(setTimeout(()=>{if(cpuSerial===id){cpuThinking=true;updateStatus()}},Math.max(0,THINKING_MS-cpuBudget.used)));
  cpuTimers.push(setTimeout(()=>complete(base,baseAction,'時間上限',true),cap));worker.postMessage({id,request,budget:cap});
 }catch(e){console.warn(e);complete(base,baseAction,'軽量判断',true)}
}
// The numerical hand display is independent of rendering / inference. Only the
// local host may read it, and the ranks are sorted (not the selectable positions).
function renderDebugHand(){
 const strip=$('cpuDebugHand'),ranks=debugHostRanks(cpuDebug.enabled,host,pub,state,me);
 strip.hidden=!debugActive()||pub?.phase==='lobby';
 $('cpuDebugRanks').textContent=strip.hidden?'':ranks===null?'同期中':ranks.length?ranks.join(' / '):'なし';
 $('cpuDebugRefresh').disabled=strip.hidden;
 $('cpuDebugRefreshStatus').textContent=strip.hidden?'':debugUpdatedAt?'更新 '+debugUpdatedAt:debugRequestKey&&!debugSnapshot?'更新中…':'';
}
function debugStateKey(){return [code,state?.round,state?.revision,state?.token].join(':');}
function requestDebugRefresh(){
 if(!debugActive())return;
 refreshDebugSnapshot(true);renderDebugHand();scheduleRender();
}
// A separate, read-only worker keeps the debug display up to date even on human turns.
// It never returns a game action and never receives the human's private hand.
function refreshDebugSnapshot(force=false){
 const u=debugHostPlayer(cpuDebug.enabled,host,pub,state,me);
 if(u===null){if(force)debugSnapshot={message:'対戦状態の同期を待っています。もう一度更新してください。'};return;}
 const key=debugStateKey();
 if(!force&&key===debugRequestKey)return;
 // Manual refresh bypasses the revision cache. If an earlier request is stuck,
 // replace only the debug worker, never the decision worker.
 if(force&&debugRequestKey&&!debugSnapshot&&debugWorker){debugWorker.terminate();debugWorker=null;}
 debugRequestKey=key;debugSnapshot=null;debugUpdatedAt='';const id=++debugSeq;
 const finish=result=>{debugSnapshot=result;debugUpdatedAt=new Date().toLocaleTimeString('ja-JP',{hour12:false});};
 const v=views(state),p=v.public,own=v.private[u];
 if(p.phase==='end'||p.phase==='aftermath'||!p.players[u].alive||!p.players[me].alive){finish({message:'決着・効果結果の処理中は推測を停止しています。'});return;}
 if(p.players[u].cpuLevel==='weak'){
  const d=Array(11).fill(0);for(const x of model(p,own,u,cpuMems[u]||newMemory()).of(p.players[me].hand[0]||{}))d[x.n]=x.p;
  finish({belief:d,weak:true});return;
 }
 const request=debugSnapshotRequest(p,own,u,state.cpuTrace?.[u]);
 if(!request.trace.length){finish({message:'観測履歴がありません。新しい対戦を開始してください。'});return;}
 try{
  const worker=debugWorker=cpuWorkerFor(p.players[u].cpuLevel,debugWorker);
  const valid=()=>id===debugSeq&&debugHostPlayer(cpuDebug.enabled,host,pub,state,me)===u&&debugRequestKey===key&&debugStateKey()===key;
  worker.onmessage=({data})=>{if(data.id!==id||!valid())return;finish(data.error||data.result?.error?{message:'推測の取得に失敗：'+(data.error||data.result.error)}:data.result);renderDebugHand();scheduleRender()};
  worker.onerror=()=>{if(valid()){finish({message:'推測表示の読み込みに失敗しました。更新ボタンで再試行できます。'});renderDebugHand();scheduleRender()}worker.terminate();if(debugWorker===worker)debugWorker=null;};
  worker.postMessage({id,request,budget:100});
 }catch(e){finish({message:'推測表示の起動に失敗しました。更新ボタンで再試行できます。'});}
}
function debugDistribution(panel,title,d,note){
 panel.append(el('h4','cpu-belief-title',title));
 if(note)panel.append(el('p','detail cpu-belief-note',note));
 if(!d?.some(x=>x>0)){panel.append(el('p','detail','推測情報なし'));return;}
 const grid=el('div','cpu-belief');for(let n=1;n<=10;n++){
  const prob=d[n]||0,item=el('div','cpu-belief-item');item.append(el('span','',`${n} ${NAMES[n]}`),el('b','',`${(prob*100).toFixed(1)}%`));grid.append(item);
 }panel.append(grid);
}
function renderCPUDebug(){
 const active=debugActive(),panel=$('cpuDebugPanel'),chat=$('cpuDebugChat');document.body.classList.toggle('debug-cpu',active);panel.hidden=!active;chat.hidden=!active;
 if(!active){if(debugWorker||debugRequestKey)clearDebugSnapshot();panel.replaceChildren();chat.replaceChildren();return;}
 const key=code+':'+pub.round;if(cpuDebugRound!==key){cpuDebugRound=key;cpuDebugLatest=null;cpuDebugLines=[];}
 const u=arr(pub.order).find(x=>x!==me),snapshot=debugHostPlayer(cpuDebug.enabled,host,pub,state,me)!==null?views(state).public:pub,humanHand=arr(snapshot.players[me].hand),cpuHand=arr(snapshot.players[u].hand);
 refreshDebugSnapshot();
 renderDebugHand();
 panel.replaceChildren(el('h3','','CPUデバッグ情報'));
 const actual=debugHostRanks(cpuDebug.enabled,host,pub,state,me);
 panel.append(el('p','cpu-debug-actual','CPUの実際の手札：'+(actual===null?'同期中':actual.length?actual.map(n=>`${n} ${NAMES[n]}`).join(' / '):'なし')));
 panel.append(btn('手札推測を更新',requestDebugRefresh,'cpu-debug-refresh'));
 if(debugUpdatedAt)panel.append(el('p','detail','最終更新：'+debugUpdatedAt));
 if(debugHostPlayer(cpuDebug.enabled,host,pub,state,me)===null)panel.append(el('p','detail','対戦状態の同期を待っています。'));
 else if(!debugSnapshot)panel.append(el('p','detail','現在の推測を更新中…'));
 else if(debugSnapshot.message)panel.append(el('p','detail',debugSnapshot.message));
 else{
  const visible=humanHand.length===2&&humanHand.every(c=>c.n);
  if(visible){panel.append(el('h4','cpu-belief-title','CPU → あなたの手札推測'),el('p','detail','公開済みの2枚：'+humanHand.map(c=>`${c.n} ${NAMES[c.n]}`).join(' / ')));}
  else debugDistribution(panel,'CPU → あなたの手札推測',debugSnapshot.belief,humanHand.length===2?'ドロー前の保持札1枚の推測（2枚の内訳ではありません）':'CPUが観測情報から推測する、あなたの手札');
  if(debugSnapshot.weak)panel.append(el('p','detail','弱CPUは逆視点の確率モデルを持たないため表示対象外です。'));
  else debugDistribution(panel,'CPUが推測する、あなた → CPUの手札',debugSnapshot.ownPublic,cpuHand.length===2?'CPUのドロー前の保持札1枚に対する公開情報ベースの推測':'CPUが考える「相手に自分の手札がどう読まれているか」。あなたの実際の推測ではありません。');
  const rb=debugSnapshot.reserveBelief;if(rb?.some(x=>x>0))panel.append(el('p','detail','転生札候補：'+rb.map((x,n)=>x>0?`${n} ${(x*100).toFixed(1)}%`:null).filter(Boolean).join(' / ')));
 }
 chat.replaceChildren(el('h3','','CPU判断チャット（デバッグ）'),...cpuDebugLines.slice(-8).map(t=>el('p','cpu-debug-line',t)));
}
const CPU='cpu-opponent',LOCAL='local-player';let solo=false,soloLevel='strong',onlineMe='',onlineConnected=false,cpuMems={},cpuJob=null;
function observeCPUs(v){for(const u of Object.keys(cpuMems))if(!state.players[u]?.cpuLevel)delete cpuMems[u];for(const [u,p] of Object.entries(state.players))if(p.cpuLevel){const m=cpuMems[u]??=newMemory();observe(m,v.public,v.private[u],u,p.cpuLevel!=='weak')}state.cpuMemory=JSON.stringify(cpuMems)}
function restoreCPU(){try{cpuMems=JSON.parse(state?.cpuMemory||'{}')}catch{cpuMems={}}if(state)observeCPUs(views(state))}
const app=initializeApp(firebaseConfig),auth=getAuth(app),db=getDatabase(app);const $=id=>document.getElementById(id), el=(tag,cls,txt)=>{let e=document.createElement(tag);if(cls)e.className=cls;if(txt!==undefined)e.textContent=txt;return e}, btn=(txt,fn,cls='')=>{let b=el('button',cls,txt);b.type='button';b.onclick=fn;return b};
let disconnectedAt=0;const pendingDraws=new Set();const localDrawPositions=new Map();const forcedDraws=new Map();const forcedBusy=()=>forcedDraws.size>0;const pendingUses=new Map();let boardReview=false;const useBusy=()=>pendingUses.size>0;let me='',code='',pub=null,priv=null,state=null,host=false,unsubs=[],queue=Promise.resolve(),offset=0,connected=false,motions={},cursors={},presence={},pending='',pendingReply=null,selected='',guess=1,target='',drag=null,lastEvent='',lastToken='',animationQueue=Promise.resolve(),chatUnsub=null,chatChannel='',seenChat={},chatData={},renderQueued=false,lastCursor=0,lastMotion=0,joining=false;
const prefs={details:true,confirm:true,short:false,bgm:30,se:60,history:true,chatSound:true,...JSON.parse(localStorage.getItem('xenoPrefs')||'{}')};
const path=p=>ref(db,`rooms/${code}/${p}`),now=()=>Date.now()+(solo?0:offset);const src=n=>n?`assets/cards/${String(n).padStart(2,'0')}.webp`:'assets/cards/back.svg';const img=(n,cls='cardimg')=>{let e=el('img',cls);e.src=src(n);e.alt=n?`${n} ${NAMES[n]}`:'裏向きカード';e.draggable=false;return e};
function toast(t){$('toast').textContent=t;$('toast').style.display='block';clearTimeout(toast.timer);toast.timer=setTimeout(()=>$('toast').style.display='none',3500)}
function error(e){console.error(e);toast(e.message||String(e))}
function listen(p,fn,err=error){const off=onValue(path(p),s=>fn(s.val()),err);unsubs.push(off);return off}
// v1.4: light-dismiss only for the card catalog; keep other dialogs unchanged.
const gameDialog=$('dialog');let catalogBackdropPress=false;
function showDialog(content,kind='other'){catalogBackdropPress=false;gameDialog.dataset.kind=kind;$('dialogBody').replaceChildren(content);if(!gameDialog.open)gameDialog.showModal()}
function isCatalogBackdrop(e){if(!gameDialog.open||gameDialog.dataset.kind!=='catalog'||e.target!==gameDialog)return false;const r=gameDialog.getBoundingClientRect();return e.clientX<r.left||e.clientX>=r.right||e.clientY<r.top||e.clientY>=r.bottom}
gameDialog.addEventListener('pointerdown',e=>{catalogBackdropPress=e.isPrimary&&e.button===0&&isCatalogBackdrop(e)});
gameDialog.addEventListener('pointercancel',()=>{catalogBackdropPress=false});
gameDialog.addEventListener('click',e=>{const dismiss=catalogBackdropPress&&isCatalogBackdrop(e);catalogBackdropPress=false;if(dismiss){e.preventDefault();e.stopPropagation();gameDialog.close()}});
$('closeDialog').onclick=()=>gameDialog.close();
function detail(n){let text=EFFECT[n];if(n===1&&pub?.options.revolution)text+=' 皇帝を捨てさせると対象者は転生できず脱落（追加ルール）。';if(n===6&&pub?.options.noble)text='1枚目は対面：互いに手札を見るのみ。2枚目は対決。';return text}
function cardInfo(n){let d=el('div','peekrow');d.append(img(n),el('div','detail',`${n} ${NAMES[n]}：${detail(n)}`));showDialog(d)}
function opts(){return {noble:$('noble').value==='1',revolution:$('revolution').value==='1',seconds:Number($('seconds').value)}}
function username(){return $('name').value.trim().slice(0,20)}
$('name').value=localStorage.getItem('xenoName')||'';$('code').value=localStorage.getItem('xenoRoom')||'';
onValue(ref(db,'.info/serverTimeOffset'),s=>offset=s.val()||0);onValue(ref(db,'.info/connected'),s=>{onlineConnected=!!s.val();if(solo)return;let was=connected;connected=onlineConnected;if(was&&!connected){disconnectedAt=now();broadcastCursor.key=null;}if(!was&&connected&&disconnectedAt&&host&&state?.deadline){let duration=now()-disconnectedAt;enqueue(async()=>{if(state?.deadline){state.deadline+=Math.max(0,duration);await publish()}})}if(connected){disconnectedAt=0;if(host&&!was)planCPU()}else if(host){cancelCPUWorker();clearTimeout(cpuJob);cpuJob=null;}$('connection').textContent=connected?(me?'接続済み':'認証中…'):'通信切断';if(connected&&code&&pub?.players?.[me])markPresence()});
let readyResolve;const ready=new Promise(r=>readyResolve=r);onAuthStateChanged(auth,async u=>{if(u){onlineMe=u.uid;if(solo){readyResolve();return}me=u.uid;$('connection').textContent=connected?'接続済み':'接続待ち';readyResolve()}else try{await signInAnonymously(auth)}catch(e){if(!solo){$('homeStatus').textContent='匿名認証に失敗：'+e.message;error(e)}}});
async function markPresence(){try{await onDisconnect(path(`presence/${me}`)).set(false);await set(path(`presence/${me}`),true)}catch(e){console.warn(e)}}
function detach(){cpuMems={};resetCPUBridge();$('cpuDebugHand').hidden=true;$('cpuDebugRanks').textContent='';$('cpuDebugRefreshStatus').textContent='';$('cpuDebugPanel').replaceChildren();$('cpuDebugChat').replaceChildren();const wasSolo=solo;clearTimeout(cpuJob);cpuJob=null;clearAftermath();closeChoicePopup();resetPickInput();broadcastCursor.key=null;for(let f of unsubs)f();unsubs=[];if(chatUnsub)chatUnsub();chatUnsub=null;chatChannel='';pub=priv=state=null;host=false;motions={};cursors={};presence={};pending='';pendingReply=null;selected='';lastEvent=lastToken='';animationQueue=Promise.resolve();pendingDraws.clear();localDrawPositions.clear();forcedDraws.clear();pendingUses.clear();boardReview=false;document.body.classList.remove('board-review');for(const f of $('effectLayer').querySelectorAll('.draw-flight,.use-flight'))f.remove();clearDragPreview(drag);$('effectLayer').querySelector('.guess-result')?.remove();$('effectLayer').querySelector('.private-reveal')?.remove();$('effectLayer').querySelector('.public-reveal')?.remove();drag=null;seenChat={};chatData={};resetChatUI();code='';$('room').hidden=true;$('home').hidden=false;stopMusic();if(wasSolo){solo=false;me=onlineMe;connected=onlineConnected;document.body.classList.remove('solo-mode');$('connection').textContent=connected?'接続済み':'通信切断';$('copy').hidden=false;cpuMems={};$('seats').replaceChildren();}}
let latestPublishedUse='',seenPublishedUse='';
async function publish(requestUser=null,nonce=null,message='',removedCPU=null){if(state.event?.type==='draw'&&state.layoutEvent!==state.event.id){state.layoutEvent=state.event.id;const h=state.players[state.event.to]?.hand||[],c=h.find(c=>c.id===state.event.card),old=h.find(c=>c.id!==state.event.card);if(c&&old){let x=motions[state.event.to]?.[old.id]?.x??localDrawPositions.get(old.id)?.x??old.slot??.16;c.slot=oppositeDrawX(x)}}const use=arr(state.events).filter(e=>e.type==='use').at(-1)?.id||'';latestPublishedUse=use!==seenPublishedUse?use:'';seenPublishedUse=use;state.revision=(Number(state.revision)||0)+1;const v=views(state);observeCPUs(v);if(solo){const copy=structuredClone(v);pub=copy.public;priv=copy.private[me];for(const [u,p] of Object.entries(copy.private))for(const id of Object.keys(motions[u]||{}))if(!p.hand.some(c=>c.id===id))delete motions[u][id];if(lastToken!==pub.token){selected='';target='';guess=1;lastToken=pub.token}pending='';pendingReply=null;scheduleRender();planCPU();return}const patch={state,public:v.public};if(removedCPU)for(const k of ['private','motion','presence','cursor','response','requests'])patch[`${k}/${removedCPU}`]=null;for(let [u,p] of Object.entries(v.private)){patch[`private/${u}`]=p;for(let id of Object.keys(motions[u]||{}))if(!p.hand.some(c=>c.id===id))patch[`motion/${u}/${id}`]=null;}if(requestUser){patch[`requests/${requestUser}`]=null;patch[`response/${requestUser}`]={nonce,message,revision:state.revision}}await update(path(''),patch);planCPU()}
function enqueue(fn){queue=queue.then(fn).catch(error);return queue}
async function hostRequest(u,a){if(!state||!a)return;let before=structuredClone(state);try{act(state,u,a,now());if(!state.players[u]&&before.players[u]){await update(path(''),{[`private/${u}`]:null,[`motion/${u}`]:null,[`presence/${u}`]:null});}if(a.type==='kick'&&before.players[a.target]&&!state.players[a.target])await update(path(''),{[`private/${a.target}`]:null,[`motion/${a.target}`]:null,[`presence/${a.target}`]:null});await publish(u,a.nonce,'')}catch(e){state=before;restoreCPU();await update(path(''),{[`requests/${u}`]:null,[`response/${u}`]:{nonce:a.nonce,message:e.message||'操作できません'}})}}
async function attach(c,h,initial=null){code=c;host=h;localStorage.setItem('xenoRoom',c);localStorage.setItem('xenoName',username());$('roomCode').textContent=c;$('home').hidden=true;$('room').hidden=false;state=initial;if(host&&!state){let s=(await get(path('state'))).val();if(!s)throw Error('ルーム初期化に失敗');state=normalize(s);restoreCPU();if(['guessResult','effectResult','aftermath'].includes(state.phase)&&state.deadline){if(now()>=state.deadline)timeout(state,now());await publish()}else if(state.deadline&&state.options.seconds){state.deadline=now()+state.options.seconds*1000;await publish()}}if(host){listen('requests',v=>{for(let [u,a] of Object.entries(v||{})){enqueue(async()=>{if(!code||!host)return;let current=(await get(path(`requests/${u}`))).val();if(current?.nonce===a.nonce)await hostRequest(u,current)})}})}listen(`response/${me}`,v=>{if(!v)return;if(v.nonce===pending){if(v.message){pending='';pendingReply=null;toast(v.message);if(joining){joining=false;detach();$('homeStatus').textContent=v.message}}else{pendingReply=v;settlePending()}scheduleRender()}});listen(`private/${me}`,v=>{priv=v;settlePending();scheduleRender()});listen('public',v=>{if(!v){return}let was=!!pub?.players?.[me];pub=v;settlePending();if(!pub.players?.[me]){if(was){detach();toast('ルームから退出しました')}return}if(joining){joining=false;markPresence()}if(!was)markPresence();if(lastToken!==pub.token){selected='';target='';guess=1;lastToken=pub.token}subscribeChat();scheduleRender()},e=>{if(!joining){error(e);if(!host)detach()}});if(!h&&!initial){/* public read becomes allowed after host accepts; listener retried after response below */}listen('motion',v=>{motions=v||{};positionAll()},()=>{});listen('cursor',v=>{cursors=v||{};positionAll();scheduleRender()},()=>{});listen('presence',v=>{presence=v||{};scheduleRender();if(host&&!cpuJob&&!cpuWorker)planCPU()},()=>{});if(host)planCPU();}
async function create(){if(!username())return toast('名前を入力してください');try{await Promise.race([ready,new Promise((_,reject)=>setTimeout(()=>reject(Error('Firebase認証を確認してください')),12000))]);}catch(e){return error(e)}try{$('create').disabled=true;let c;for(let i=0;i<40;i++){let n=new Uint16Array(1);crypto.getRandomValues(n);c=String(n[0]%10000).padStart(4,'0');if(reservedRoom(c)){c=null;continue;}let result=await runTransaction(ref(db,`rooms/${c}/meta`),old=>old?undefined:{host:me,created:Date.now()},{applyLocally:false});if(result.committed)break;c=null}if(!c)throw Error('空きルームが見つかりません');code=c;state=lobby(me,username(),opts());cpuMems={};await publish();await attach(c,true,state)}catch(e){error(e);$('homeStatus').textContent=e.message}finally{$('create').disabled=false}}
async function join(){let c=$('code').value.trim();if(reservedRoom(c)){const toggled=debugAttempt(cpuDebug,c);if(toggled){localStorage.setItem('xenoDebugCPU',cpuDebug.enabled?'1':'0');$('homeStatus').textContent='デバッグモード '+(cpuDebug.enabled?'ON':'OFF');toast($('homeStatus').textContent)}else{$('homeStatus').textContent='ルームが存在しません';toast('ルームが存在しません')}return;}debugAttempt(cpuDebug,c);if(!username())return toast('名前を入力してください');if(!/^\d{4}$/.test(c))return toast('4桁の数字を入力してください');try{await Promise.race([ready,new Promise((_,reject)=>setTimeout(()=>reject(Error('Firebase認証を確認してください')),12000))]);}catch(e){return error(e)}try{$('join').disabled=true;let meta=(await get(ref(db,`rooms/${c}/meta`))).val();if(!meta)throw Error('ルームが存在しません');if(meta.host===me){await attach(c,true);return}let existing=await get(ref(db,`rooms/${c}/private/${me}`));if(existing.exists()){await attach(c,false);return}code=c;joining=true;let existingRequest=(await get(path(`requests/${me}`))).val();let nonce=existingRequest?.nonce||uid();if(!existingRequest)await set(path(`requests/${me}`),{type:'join',name:username(),nonce});$('homeStatus').textContent='ホストの応答を待っています…';let accepted=false;for(let i=0;i<60;i++){let v=(await get(path(`response/${me}`))).val();if(v?.nonce===nonce){if(v.message)throw Error(v.message);accepted=true;break}await new Promise(r=>setTimeout(r,500))}if(!accepted)throw Error('ホストから応答がありません。ホストの接続を確認してください。');joining=false;await attach(c,false)}catch(e){joining=false;code='';$('homeStatus').textContent=e.message;error(e)}finally{$('join').disabled=false}}
$('create').onclick=create;$('join').onclick=join;
function syncedHand(){return !!pub&&!!priv&&priv.token===pub.token&&(priv.revision||0)===(pub.revision||0)&&arr(players()[me]?.hand).length===myHand().length&&myHand().every(c=>arr(players()[me]?.hand).some(x=>x.id===c.id))}
function settlePending(){if(!pendingReply||pendingReply.nonce!==pending)return;if(pendingReply.revision!==undefined&&((pub?.revision??-1)<pendingReply.revision||(priv?.revision??-1)<pendingReply.revision))return;pending='';pendingReply=null}
async function send(type,fields={}){if(!code||!pub||pending||!connected||lobbyBusy)return;if((useBusy()||forcedBusy()||boardReview)&&['play','shuffle','target','guess','shuffleAnswer','pick','sage','ack'].includes(type))return;if(['play','shuffle','target','guess','shuffleAnswer','pick','sage','ack'].includes(type)&&!syncedHand()){toast('手札とゲーム状況を同期中です。');return}if((type==='play'||type==='shuffle')&&myDrawPending())return;if(type==='play'){if(pub.phase!=='play'||!actor()||!alive()){toast('現在はカードを使用できる手番ではありません。');return}const c=myHand().find(c=>c.id===fields.id);if(!c){toast('手札が更新されました。カードを選び直してください。');return}if(c.n===10){toast('英雄（10）は自分から使用できません。');return}}let a={type,...fields,token:pub.token,nonce:uid()};pending=a.nonce;pendingReply=null;scheduleRender();try{if(solo){await localAction(me,a);return}await set(path(`requests/${me}`),a)}catch(e){pending='';pendingReply=null;error(e);scheduleRender()}}
$('copy').onclick=()=>navigator.clipboard.writeText(code).then(()=>toast('コピーしました')).catch(()=>toast(code));$('exit').onclick=async()=>{if(!confirm('退出しますか？ ホストは対戦を終了させる場合があります。'))return;if(solo){detach();return}try{if(host&&['lobby','end'].includes(pub?.phase)){await set(path(''),null)}else if(pub?.phase==='lobby'&&!host){await send('leave');await new Promise(r=>setTimeout(r,500))}else await set(path(`presence/${me}`),false)}catch(e){console.warn(e)}detach()};
let ticking=false;setInterval(()=>{if(solo){if(state?.deadline&&now()>=state.deadline&&!ticking){ticking=true;try{if(timeout(state,now()))publish()}catch(e){error(e)}finally{ticking=false}}updateStatus();return}if(host&&connected&&state&&(state.options.seconds||['guessResult','effectResult','aftermath'].includes(state.phase))&&!ticking){ticking=true;enqueue(async()=>{if(!state||!host)return;let relevant=[state.actor,...(['pick','duel','shuffleAsk'].includes(state.phase)?[state.target,state.turn]:[])].filter(Boolean),offline=relevant.some(u=>!state.players[u]?.cpuLevel&&presence[u]===false);if(offline&&state.deadline){state.pausedMs=Math.max(1000,state.deadline-now());state.deadline=0;await publish()}else if(!offline&&state.pausedMs!==undefined){state.deadline=now()+state.pausedMs;delete state.pausedMs;await publish()}else if(!offline&&state.deadline&&now()>=state.deadline&&timeout(state,now()))await publish()}).finally(()=>ticking=false)}updateStatus()},300);
function scheduleRender(){if(renderQueued)return;renderQueued=true;requestAnimationFrame(()=>{renderQueued=false;render()})}
const players=()=>pub?.players||{};const order=()=>arr(pub?.order);const myHand=()=>arr(priv?.hand);const actor=()=>pub?.actor===me;const alive=()=>!!players()[me]?.alive;const isPick=()=>pub?.phase==='pick'&&actor();const phases={play:'使用するカードを選択',target:'対象を選択',guess:'数字を予想',guessResult:'兵士：結果発表',shuffleAsk:'シャッフル確認',pick:'捨てるカードを選択',sage:'賢者：カード選択',reveal:'占師：確認',duel:'貴族：確認',end:'対戦終了'};
function updateStatus(){if(!pub||pub.phase==='lobby')return;if(useBusy()||forcedBusy()){$('status').textContent=useBusy()?'カード使用演出中…':'ドロー演出中…';return}let t=pub.phase==='end'?(pub.winner?`${players()[pub.winner]?.name} の${pub.reason==='革命'?'革命勝利':'勝利'}`:pub.reason):pub.phase==='guessResult'?'兵士：結果発表':pub.phase==='effectResult'?'効果結果発表':pub.phase==='aftermath'?(pub.event?.special==='rebirth'?'英雄：転生':'効果処理中…'):`${players()[pub.actor]?.name||''}：${phases[pub.phase]||''}`;if(pub.deadline&&!['guessResult','effectResult','aftermath'].includes(pub.phase))t+=` ｜残り ${Math.max(0,Math.ceil((pub.deadline-now())/1000))} 秒`;if(pub.paused)t+=' ｜接続待ち・時間停止';if(presence[pub.host]===false)t+=' ｜ホスト切断中';if(cpuThinking)t+=' ｜考慮中';$('status').textContent=t}
function positions(){let a=order(),i=a.indexOf(me),r=[...a.slice(i),...a.slice(0,i)],p=['bottom',...(r.length===2?['top']:r.length===3?['left','right']:['left','top','right'])];return Object.fromEntries(r.map((u,i)=>[u,p[i]]))}
function render(){if(!pub||!players()[me])return;$('rulesText').textContent=`${solo?'CPU '+cpuLabel(soloLevel)+' ｜':''}貴族 ${pub.options.noble?'対面→対決':'対決'} ｜少年 ${pub.options.revolution?'革命':'原作'} ｜${pub.options.seconds?pub.options.seconds+'秒':'無制限'}`;let inLobby=pub.phase==='lobby';$('lobby').hidden=!inLobby;$('game').hidden=inLobby;renderDebugHand();renderCardCounts();if(inLobby){renderTargetPrompt();clearAftermath();closeChoicePopup();$('effectLayer').querySelector('.public-reveal')?.remove();$('effectLayer').querySelector('.private-reveal')?.remove();renderLobby();return}try{renderCPUDebug()}catch(e){console.warn('CPU debug display:',e)}updateStatus();const deckDisplay=pub.displayRemaining??pub.remaining;$('remaining').textContent=`残り${deckDisplay}枚`;$('deck').classList.toggle('empty',!deckDisplay);$('reserve').style.opacity=pub.reserve?1:.25;if(pub.event?.id!==lastEvent){let ev=arr(pub.events),ix=ev.findIndex(e=>e.id===lastEvent),b=lastEvent?(ix>=0?ev.slice(ix+1):ev):[pub.event];for(let e of b.filter(Boolean)){if(e.type==='draw'){pendingDraws.add(e.card);if(e.forcedBy){const h=document.getElementById('seat-'+e.to)?.querySelector('.hand');const old=h?.querySelector('img:not(.draw-pending)');const card=old&&arr(players()[e.to]?.hand).find(c=>c.id===old.dataset.id);const oldMotion=old&&(motions[e.to]?.[old.dataset.id]||localDrawPositions.get(old.dataset.id));const oldX=oldMotion?.x??(old&&h.clientWidth>old.offsetWidth?(old.getBoundingClientRect().left-h.getBoundingClientRect().left)/(h.clientWidth-old.offsetWidth):.16);const snap=old?{src:old.getAttribute('src'),transform:old.style.transform,x:Math.max(0,Math.min(1,oldX))}:null;forcedDraws.set(e.id,{to:e.to,card:e.card,snap,stage:'waiting'});}}if(e.type==='use'&&e.card&&lastEvent){const d=document.getElementById('seat-'+e.from)?.querySelector('.hand [data-id="'+e.card+'"]');pendingUses.set(e.id,{event:e,rect:d?.getBoundingClientRect()});}}}updateStatus();renderSeats();renderCardCounts();renderTargetPrompt();renderControls();renderChoicePopup();renderChat();if(useBusy()||forcedBusy()){for(const f of $('effectLayer').querySelectorAll('.guess-result'))f.remove();clearAftermath();}else{renderGuessResult();renderPrivateReveal();renderPublicReveal();renderAftermath();}if(!useBusy())$('log').replaceChildren(...arr(pub.log).map(t=>el('li','',t)));$('history').hidden=!prefs.history;if(pub.event?.id!==lastEvent){let events=arr(pub.events),idx=events.findIndex(e=>e.id===lastEvent),batch=lastEvent?(idx>=0?events.slice(idx+1):events):[pub.event];lastEvent=pub.event?.id||'';let activeCode=code,activeRound=pub.round;for(let e of batch.filter(Boolean))animationQueue=animationQueue.then(async()=>{if(code!==activeCode||pub?.round!==activeRound){pendingUses.delete(e.id);pendingDraws.delete(e.card);forcedDraws.delete(e.id);return;}if(e.type==='draw'){if(e.forcedBy&&forcedDraws.has(e.id)){await animateForcedDraw(e);return;}await animateDraw(e);return;}if(e.type==='shuffle'&&e.forcedBy&&e.automatic){return;}if(e.type==='use'&&pendingUses.has(e.id)){try{await animateUse(e);if(code!==activeCode||pub?.round!==activeRound)return;animate(e);await new Promise(r=>setTimeout(r,prefs.short?450:1200));}finally{pendingUses.delete(e.id);if(code===activeCode)scheduleRender();}return;}animate(e);await new Promise(r=>setTimeout(r,prefs.short?260:850))});}music();}
let lobbyBusy=false;
async function manageCPU(type,fields={}){if(!host||!state||state.phase!=='lobby'||!connected||lobbyBusy||pending)return;lobbyBusy=true;scheduleRender();const room=code;try{await enqueue(async()=>{if(code!==room||!host||state?.phase!=='lobby')return;const before=structuredClone(state);try{act(state,me,{type,...fields},now());await publish(null,null,'',type==='kick'?fields.target:null)}catch(e){state=before;restoreCPU();error(e)}})}finally{lobbyBusy=false;scheduleRender()}}
function renderLobby(){let m=$('members');m.replaceChildren();for(let u of order()){let p=players()[u],d=el('div');d.append(el('span','',`${p.name}${u===pub.host?'（ホスト）':''}${!p.cpuLevel&&presence[u]===false?'・切断':''}`));if(host&&u!==me){const b=btn(p.cpuLevel?'CPUを削除':'退出させる',()=>p.cpuLevel?manageCPU('kick',{target:u}):send('kick',{target:u}));b.disabled=lobbyBusy||!!pending;d.append(b)}m.append(d)}let h=$('hostLobby');h.replaceChildren();if(host){let start=btn('ゲーム開始',()=>send('start'),'primary');start.disabled=order().length<2||!!pending||lobbyBusy;const cpu=el('div','cpu-lobby');cpu.append(el('p','detail',`参加者 ${order().length}/4 人　CPUは空き席に追加できます（3～4人戦は弱）`));for(const level of ['weak','strong','new1']){const b=btn('CPU（'+cpuLabel(level)+'）を追加',()=>manageCPU('addCPU',{level}));b.disabled=order().length>=4||lobbyBusy||!!pending||(level!=='weak'&&order().length!==1)||(level==='new1'&&!new1Ready);cpu.append(b)}h.append(cpu,btn(pub.locked?'ロック解除':'参加をロック',()=>send('lock')),btn('ルール変更',ruleDialog),start)}else h.append(el('p','','ホストの開始を待っています'));music();}
function renderSeats(){let seats=$('seats'),pos=positions();for(let u of order()){let p=players()[u],s=document.getElementById('seat-'+u);if(!s){s=el('div','seat');s.id='seat-'+u;s.dataset.uid=u;let title=el('button','player-name');title.type='button';title.onclick=()=>{if(canChooseTarget(u))send('target',{target:u})};title.onpointerenter=e=>{if(e.pointerType==='mouse'&&canChooseTarget(u))broadcastCursor('target',u)};s.append(title,el('div','hand'),el('div','discards'));seats.append(s)}s.className=`seat ${pos[u]} ${p.alive?'':'dead'} ${p.guard?'guard':''} ${u===pub.turn?'active':''}`;let title=s.querySelector('.player-name');title.textContent=`${p.name}${u===me?'（自分）':''} ${p.wins}勝${p.guard?' ◈':''}${!p.cpuLevel&&presence[u]===false?' ⚠':''}`;const choosing=pub.phase==='target'&&actor()&&alive();const candidate=choosing&&validTarget(u);title.classList.toggle('target-candidate',candidate);title.classList.toggle('target-unavailable',choosing&&!candidate);title.disabled=choosing&&!canChooseTarget(u);title.title=candidate?(p.guard?'守護中：効果は無効になります':'このプレイヤーを対象にする'):'';title.setAttribute('aria-label',candidate?`${p.name}を対象にする${p.guard?'（守護中・効果無効）':''}`:title.textContent);if(pub.phase==='target'&&cursors[pub.actor]?.token===pub.token&&cursors[pub.actor]?.kind==='target'&&cursors[pub.actor]?.value===u&&validTargetForActor(u))title.style.outline='2px solid #ffe1a0';else title.style.outline='';let h=s.querySelector('.hand'),list=arr(p.hand);for(let c of list){let d=h.querySelector(`[data-id="${c.id}"]`);let n=u===me?myHand().find(x=>x.id===c.id)?.n:debugCardRank(debugReady(),state,u,c);if(!d){d=img(n);d.dataset.id=c.id;h.append(d);bindCard(d,u,c.id)}if(d.getAttribute('src')!==src(n))d.src=src(n);d.alt=n?`${n} ${NAMES[n]}`:'裏向きカード';d.classList.toggle('draw-pending',pendingDraws.has(c.id));d.style.visibility=pendingDraws.has(c.id)||[...forcedDraws.values()].some(j=>j.to===u)?'hidden':'';d.classList.toggle('selected',u===me&&selected===c.id);d.classList.toggle('hovered',isHovered(u,c.id));}for(let d of [...h.children])if(!list.some(c=>c.id===d.dataset.id)&&!d.classList.contains('forced-hand-ghost')){localDrawPositions.delete(d.dataset.id);d.remove();}renderForcedGhosts(u,h);let disc=s.querySelector('.discards'),ds=arr(p.discard),key=ds.join(',');if(disc.dataset.key!==key){disc.dataset.key=key;disc.replaceChildren(...ds.map(n=>{let b=btn('',()=>cardInfo(n),'discard');b.append(img(n,''),el('b','',n));return b}));}for(let i=0;i<disc.children.length;i++){disc.children[i].style.visibility=[...pendingUses.values()].some(j=>j.event.from===u&&j.event.discardIndex===i&&!j.revealed)?'hidden':'';}let bubble=s.querySelector('.bubble'),chat=chatData[u];if(chat&&now()-chat.at<6000){if(!bubble){bubble=el('div','bubble');s.append(bubble)}bubble.textContent=chat.text;bubble.dataset.expires=String(chat.at+6000)}else bubble?.remove();}for(let s of [...seats.children])if(!players()[s.dataset.uid])s.remove();positionAll()}
function isHovered(u,id){if(pub?.phase!=='pick'||pub.target!==u||isForcedObserver())return false;if(actor()&&pickInput.key===pickKey())return pickInput.id===id;return cursors[pub.actor]?.token===pub.token&&cursors[pub.actor]?.kind==='card'&&cursors[pub.actor]?.value===id}
function oppositeDrawX(x){return Number(x)>.5?0:1;}
function drawPosition(u,c,list){const old=list.find(k=>k.id!==c.id);if(!old)return basePos(list.indexOf(c),list.length,c);const p=motions[u]?.[old.id]||localDrawPositions.get(old.id)||basePos(list.indexOf(old),list.length,old);return {x:oppositeDrawX(p.x),y:.5,r:0};}
function basePos(i,len,c){return {x:c?.slot??(i===0?.16:.88),y:.5,r:0}}
function place(d,h,p){let w=d.offsetWidth||70,ht=d.offsetHeight||100;let x=p.x*Math.max(0,h.clientWidth-w),y=p.y*Math.max(0,h.clientHeight-ht);d.style.transform=`translate(${x}px,${y}px) rotate(${p.r||0}deg)`;}
function positionAll(){if(!pub)return;for(let u of order()){let h=document.querySelector(`#seat-${u} .hand`);if(!h)continue;let list=arr(players()[u]?.hand);list.forEach((c,i)=>{let d=h.querySelector(`[data-id="${c.id}"]`);if(!d)return;d.classList.toggle('hovered',isHovered(u,c.id));if(drag?.id===c.id)return;let p=isForcedObserver()&&u===pub.target?basePos(i,list.length,c):motions[u]?.[c.id]||basePos(i,list.length,c);if(pendingDraws.has(c.id)&&list.length===2&&!forcedBusy()){p=drawPosition(u,c,list);localDrawPositions.set(c.id,p);}else if(!motions[u]?.[c.id]&&localDrawPositions.has(c.id)){p=localDrawPositions.get(c.id);}place(d,h,p);})}positionPopupCards()}
function broadcastCursor(kind,value){if(!actor()||!connected)return;let key=JSON.stringify([code,me,pub.token,kind,String(value)]);if(broadcastCursor.key===key)return;broadcastCursor.key=key;if(solo){cursors[me]={token:pub.token,kind,value:String(value)};positionAll();return}set(path(`cursor/${me}`),{token:pub.token,kind,value:String(value)}).catch(e=>{if(broadcastCursor.key===key)broadcastCursor.key=null;console.warn(e)})}
let lastTap=null;
function myDrawPending(){return arr(players()[me]?.hand).some(c=>pendingDraws.has(c.id));}
function canQuickPlay(id){return !useBusy()&&!boardReview&&pub?.phase==='play'&&actor()&&alive()&&!pending&&connected&&syncedHand()&&!myDrawPending()&&myHand().some(c=>c.id===id&&c.n!==10)}
function quickPlay(id){if(!canQuickPlay(id))return false;lastTap=null;send('play',{id});return true}
function dropZone(x,y){const r=$('table').getBoundingClientRect();const center=$('center').getBoundingClientRect();const cx=center.left+center.width/2,cy=center.top+center.height/2;return Math.abs(x-cx)<Math.max(60,r.width*.17)&&Math.abs(y-cy)<Math.max(55,r.height*.15)}
function clearDragPreview(t){t?.ghost?.remove();$('table').classList.remove('drop-ready')}
function bindCard(d,u,id){d.onpointerdown=e=>{if(u!==me||useBusy()||boardReview)return;if(!alive()||['end','guessResult','effectResult','aftermath'].includes(pub.phase)||pendingDraws.has(id))return;e.preventDefault();let h=d.parentNode,p=motions[me]?.[id]||localDrawPositions.get(id)||basePos(arr(players()[me].hand).findIndex(c=>c.id===id),arr(players()[me].hand).length,arr(players()[me].hand).find(c=>c.id===id));drag={id,u,pointer:e.pointerId,x:e.clientX,y:e.clientY,p:{...p},start:{...p},moved:false,token:pub.token};d.setPointerCapture(e.pointerId);d.classList.add('dragging')};d.onpointermove=e=>{if(!drag||drag.pointer!==e.pointerId)return;if(['aftermath','effectResult'].includes(pub?.phase)){clearDragPreview(drag);drag=null;return}if(drag.id!==id)return;let h=d.parentNode,dx=e.clientX-drag.x,dy=e.clientY-drag.y;if(Math.hypot(dx,dy)>5)drag.moved=true;if(!drag.moved)return;lastTap=null;let zone=canQuickPlay(id)&&drag.token===pub.token&&dropZone(e.clientX,e.clientY);$('table').classList.toggle('drop-ready',zone);if(zone){if(!drag.ghost){drag.ghost=img(myHand().find(c=>c.id===id)?.n,'drag-preview');$('table').append(drag.ghost)}let r=$('table').getBoundingClientRect();drag.ghost.style.left=(e.clientX-r.left)+'px';drag.ghost.style.top=(e.clientY-r.top)+'px';}else if(drag.ghost){drag.ghost.remove();drag.ghost=null}let clamp=(v)=>Math.max(0,Math.min(1,v));let p={x:clamp(drag.start.x+dx/Math.max(1,h.clientWidth-d.offsetWidth)),y:clamp(drag.start.y+dy/Math.max(1,h.clientHeight-d.offsetHeight)),r:Math.max(-15,Math.min(15,dx*.08))};let other=arr(players()[me].hand).find(c=>c.id!==id);if(other){let op=motions[me]?.[other.id]||localDrawPositions.get(other.id)||basePos(arr(players()[me].hand).findIndex(c=>c.id===other.id),2,other);let gap=22/Math.max(1,h.clientWidth-d.offsetWidth);if(Math.abs(p.x-op.x)<gap&&Math.abs(p.y-op.y)<.75)p.x=clamp(op.x+(p.x>=op.x?gap:-gap));if(Math.abs(p.x-op.x)<gap&&Math.abs(p.y-op.y)<.75)p.x=clamp(op.x+(op.x<.5?gap:-gap))}drag.p=p;motions[me]??={};motions[me][id]=p;place(d,h,p);if(now()-lastMotion>65){lastMotion=now();if(!solo)set(path(`motion/${me}/${id}`),p).catch(console.warn)}};d.onpointerup=e=>{if(!drag||drag.pointer!==e.pointerId)return;let t=drag;drag=null;clearDragPreview(t);d.classList.remove('dragging');if(t.moved){if(t.token===pub.token&&dropZone(e.clientX,e.clientY)&&quickPlay(id))return;if(!solo)set(path(`motion/${me}/${id}`),t.p).catch(console.warn)}else{selected=id;let time=performance.now();if(lastTap?.id===id&&lastTap.token===pub.token&&time-lastTap.time<=350&&quickPlay(id))return;lastTap={id,token:pub.token,time};scheduleRender()}};d.onpointercancel=()=>{clearDragPreview(drag);drag=null;d.classList.remove('dragging');positionAll()};d.onkeydown=e=>{if(e.key==='Enter'&&!useBusy()&&!boardReview){if(u===me){selected=id;scheduleRender()}}};d.tabIndex=0;}

/* v2.13: public-discard + own-hand remaining-card counter, local UI only. */
let cardCountOpen=false,cardCountRoom='';
function remainingCardCounts(discard,own){
 const counts=[0,2,2,2,2,2,2,2,2,1,1];
 for(const n of [...discard,...own])if(Number.isInteger(n)&&n>=1&&n<=10)counts[n]=Math.max(0,counts[n]-1);
 return counts;
}
function renderCardCounts(){
 const panel=$('cardCountPanel'),wrap=$('tableLayout');
 if(cardCountRoom!==code){cardCountRoom=code;cardCountOpen=false;}
 const show=cardCountOpen&&!!pub&&pub.phase!=='lobby'&&pub.phase!=='end';
 panel.hidden=!show;wrap.classList.toggle('with-card-counts',show);
 if(!show)return;
 const list=$('cardCountList');
 if(!list.children.length){
  for(let n=1;n<=10;n++){const row=el('div','card-count-row');row.append(img(n,'card-count-image'),el('b','card-count-value','—'));list.append(row);}
 }
 if(!syncedHand()||useBusy()||forcedBusy()){
  for(const row of list.children){row.lastElementChild.textContent='—';row.classList.remove('zero');}
  return;
 }
 const counts=remainingCardCounts(order().flatMap(u=>arr(players()[u]?.discard)),myHand().map(c=>c.n));
 for(let n=1;n<=10;n++){const row=list.children[n-1];row.lastElementChild.textContent='×'+counts[n];row.classList.toggle('zero',counts[n]===0);}
}
function toggleCardCounts(){
 cardCountOpen=!cardCountOpen;renderCardCounts();positionAll();scheduleRender();
}
$('cardCountClose').onclick=toggleCardCounts;

function renderControls(){let c=$('controls');c.replaceChildren();let row=el('div','actionrow');c.append(row);if(useBusy()||forcedBusy()){c.append(el('p','',useBusy()?'カード使用演出中…':'ドロー演出中…'));return}if(boardReview){c.append(el('p','','盤面確認中 — 選択に戻るボタンで再開'));return}let add=(t,f,primary=false)=>{let b=btn(t,f,primary?'primary':'');b.disabled=!!pending;row.append(b);return b};if(pub.phase==='end'){c.prepend(el('h2','',pub.reason==='革命'?'革命 — REVOLUTION':pub.reason==='中断'?'中断':pub.winner?'勝利：'+players()[pub.winner]?.name:'引き分け'));if(pub.reason!=='中断'){let d=el('div','choices');for(let n of arr(pub.finalDeck))d.append(img(n));c.append(el('p','','残り山札'),d);let r=el('div','choices');if(pub.finalReserve)r.append(img(pub.finalReserve));c.append(el('p','','転生札'+(pub.finalReserve?'':'：使用済み')),r)}if(host){add('再戦',()=>send('start'),true);add('ルール変更',ruleDialog)}return}if(host)add('中断',()=>{if(confirm('対戦を中断しますか？'))send('abort')});add('カード一覧',catalog);const countButton=add(cardCountOpen?'カード残数を隠す':'カード残数を表示',toggleCardCounts);countButton.disabled=false;countButton.setAttribute('aria-pressed',String(cardCountOpen));let s=myHand().find(x=>x.id===selected);if(s&&prefs.details)c.append(el('div','detail',`${s.n} ${NAMES[s.n]}：${detail(s.n)}`));if(s)add('詳細',()=>cardInfo(s.n));if(['duel','reveal'].includes(pub.phase)){c.append(el('p','',pub.phase==='reveal'?'占師：手札を確認中…':'貴族：手札を確認中…'));return}if(['aftermath','effectResult'].includes(pub.phase)){c.append(el('p','','効果処理中…'));return}if(pub.phase==='guessResult'){c.append(el('p','','兵士の結果発表中…'));return}if(!actor()){c.append(el('p','',isPick()?'カードを選んでください':`${players()[pub.actor]?.name||''} の操作を待っています`));return}switch(pub.phase){case 'play':c.append(el('p','quick-hint','2回タップ、または中央にドラッグして使用できます。'));add('シャッフル',()=>send('shuffle')).disabled=!!pending||!syncedHand()||myDrawPending();{let b=add(s?`${s.n} ${NAMES[s.n]} を使用`:'カードを選択',()=>{if(s&&s.n!==10&&(!prefs.confirm||confirm(`${NAMES[s.n]}を使用しますか？`)))send('play',{id:s.id})},true);b.disabled=!s||!canQuickPlay(s.id);}break;case 'target':c.append(el('p','', 'フィールド上のプレイヤー名をタップしてください。'));break;case 'guess':c.append(el('p','','中央の画面で数字を選択してください。'));break;case 'shuffleAsk':c.append(el('p','','中央の画面でシャッフルするか選択してください。'));break;case 'pick':c.append(el('p','','中央の拡大画面でカードを選択してください。'));break;case 'sage':c.append(el('p','','中央の画面で手札に加えるカードを選択してください。'));break}}
// v1.6: stable, live choice panels; no private values are copied to public data.
let sageIndex=-1,sageReturn=null;
// v1.7: pick state belongs to a specific room / effect token, not a screen position.
let pickInput={key:'',id:'',mode:''},pickMouse=null,pickFrame=0;
function pickKey(){return `${code}:${pub?.token||''}:pick`}
function resetPickInput(){pickInput={key:'',id:'',mode:''};if(pickFrame){cancelAnimationFrame(pickFrame);pickFrame=0}}
function setPickCursor(id,mode){const key=pickKey();if(pickInput.key!==key)pickInput={key,id:'',mode:''};const changed=pickInput.id!==id||pickInput.mode!==mode;pickInput.id=id;pickInput.mode=mode;broadcastCursor('card',id);if(changed){positionAll();updatePickHint()}}
function pickHint(){return pickInput.mode==='touch'||(!pickInput.mode&&isMobile())?(pickInput.id?'同じカードをもう一度タップして確定。別のカードで選択変更。':'カードをタップして選択してください。'):'カーソルを合わせて検討、クリックで確定。'}
function updatePickHint(){const p=$('choicePopup');const hint=p.querySelector('[data-pick-hint]');if(hint&&hint.textContent!==pickHint())hint.textContent=pickHint();for(const b of p.querySelectorAll('.popup-pick-card'))b.setAttribute('aria-pressed',String(isHovered(pub?.target,b.dataset.id)))}
function pickHit(h,x,y){const b=document.elementFromPoint(x,y)?.closest('.popup-pick-card');return b&&h.contains(b)&&!b.disabled?b:null}
function pickActive(p){return !boardReview&&!useBusy()&&!p.hidden&&p.dataset.phase==='pick'&&pub?.token===p.dataset.token&&pub.phase==='pick'&&actor()&&alive()}
function trackPickMouse(){pickFrame=0;const p=$('choicePopup'),h=p.querySelector('.popup-hand');if(!h||!pickActive(p))return;if(pickMouse&&pickInput.mode!=='touch'&&!pending){const b=pickHit(h,pickMouse.x,pickMouse.y);setPickCursor(b?.dataset.id||'','mouse')}if(pickMouse&&pickInput.mode!=='touch')pickFrame=requestAnimationFrame(trackPickMouse)}
function startPickTracking(){if(!pickFrame&&pickMouse&&pickInput.mode!=='touch')pickFrame=requestAnimationFrame(trackPickMouse)}
function recordPickMouse(e){if(e.pointerType!=='mouse')return;pickMouse={x:e.clientX,y:e.clientY};const p=$('choicePopup');if(pickActive(p)&&pickInput.mode==='touch')setPickCursor('','mouse');startPickTracking()}
function clearPickMouse(){pickMouse=null;const p=$('choicePopup');if(pickActive(p)&&pickInput.mode==='mouse'&&!pending)setPickCursor('','mouse')}
document.addEventListener('pointermove',recordPickMouse,{capture:true});document.addEventListener('pointerover',recordPickMouse,{capture:true});document.addEventListener('pointerout',e=>{if(e.pointerType==='mouse'&&!e.relatedTarget)clearPickMouse()});window.addEventListener('blur',clearPickMouse);document.addEventListener('visibilitychange',()=>{if(document.hidden)clearPickMouse()});
function choosePick(p,id,mode){if(!choiceCurrent(p,'pick')||!arr(players()[pub.target]?.hand).some(c=>c.id===id))return;const confirm=mode!=='touch'||(pickInput.key===pickKey()&&pickInput.mode==='touch'&&pickInput.id===id);setPickCursor(id,mode);if(confirm)send('pick',{id})}

function rememberSageReturn(p){sageReturn={token:pub.token,code,rects:[...p.querySelectorAll('.sage-grid button')].filter(b=>Number(b.dataset.index)!==sageIndex).map(b=>b.getBoundingClientRect())}}
function animateSageReturn(){const job=sageReturn;sageReturn=null;if(!job||job.code!==code||pub?.phase!=='play'||pub.actor!==me||pub.token===job.token)return;const dest=$('deck').querySelector('img').getBoundingClientRect();for(const r of job.rects){if(!r.width||!r.height)continue;const f=img(0,'sage-return-card');Object.assign(f.style,{position:'fixed',pointerEvents:'none',zIndex:80,left:r.left+'px',top:r.top+'px',width:r.width+'px',height:r.height+'px',borderRadius:'6px'});document.body.append(f);const a=f.animate([{transform:'translate(0,0) scale(1)'},{transform:`translate(${dest.left-r.left+(dest.width-r.width)/2}px,${dest.top-r.top+(dest.height-r.height)/2}px) scale(${dest.width/r.width})`,opacity:.1}],{duration:prefs.short?180:550,easing:'ease-in-out',fill:'forwards'});a.finished.finally(()=>f.remove()).catch(()=>{})}}
function closeChoicePopup(){const p=$('choicePopup');boardReview=false;document.body.classList.remove('board-review');p.classList.remove('reviewing');if(p.hidden)return;if(p.dataset.phase==='pick'){if(pickActive(p)&&!pending)setPickCursor('',pickInput.mode);resetPickInput()}if(p.dataset.phase==='sage')animateSageReturn();if(p.contains(document.activeElement))document.activeElement.blur();p.hidden=true;p.replaceChildren();delete p.dataset.key;delete p.dataset.phase;refreshViewport()}
function choiceCurrent(p,phase){return !boardReview&&!useBusy()&&pub?.token===p.dataset.token&&pub.phase===phase&&actor()&&alive()&&!pending&&connected&&syncedHand()}
function makePopupChat(p){const chat=el('div','popup-chat');chat.append(el('div','popup-phrases'));const form=el('form','popup-chat-form'),input=el('input');input.maxLength=100;input.placeholder='自由に発言…';input.setAttribute('aria-label','自由に発言');const submit=el('button','','送信');submit.type='submit';submit.onpointerdown=e=>{if(isMobile()&&document.activeElement===input)e.preventDefault()};form.append(input,submit);form.onsubmit=e=>{e.preventDefault();submitChat(input)};chat.append(form);p.append(chat)}
function makeLiveChat(cls=''){const d=el('div','live-chat '+cls),top=el('div','live-chat-head');top.append(el('span','','最新の発言'),btn('チャット履歴',openChatHistory,'chat-history-button'));const lines=el('div','live-chat-lines');lines.setAttribute('aria-live','polite');top.lastChild.setAttribute('aria-label','チャット履歴');d.append(top,lines);return d}
function positionPopupCards(){const p=$('choicePopup'),h=p?.querySelector('.popup-hand');if(!h||p.hidden||pub?.phase!=='pick'||!actor()||p.dataset.token!==pub.token)return;const u=pub.target,list=arr(players()[u]?.hand);for(let i=0;i<list.length;i++){const c=list[i],d=h.querySelector(`[data-id="${c.id}"]`);if(!d)continue;place(d,h,motions[u]?.[c.id]||basePos(i,list.length,c));d.classList.toggle('hovered',isHovered(u,c.id));}}
function syncPopupCards(p){const h=p.querySelector('.popup-hand'),u=pub.target,list=arr(players()[u]?.hand);for(const c of list){let d=h.querySelector(`[data-id="${c.id}"]`);const n=pub.effect===5?0:c.n;if(!d){d=btn('',()=>{},'popup-pick-card');d.onkeydown=e=>{if((e.key==='Enter'||e.key===' ')&&!e.repeat){e.preventDefault();choosePick(p,c.id,isMobile()?'touch':'keyboard')}};d.dataset.id=c.id;d.append(img(n,''));h.append(d)}if(d.firstChild.getAttribute('src')!==src(n))d.firstChild.src=src(n);d.firstChild.alt=n?`${n} ${NAMES[n]}`:'裏向きカード';d.setAttribute('aria-label',n?`${n} ${NAMES[n]}`:'裏向きカードを選ぶ');d.disabled=!choiceCurrent(p,'pick');}
 for(const d of [...h.children])if(!list.some(c=>c.id===d.dataset.id))d.remove();if(pickInput.id&&!list.some(c=>c.id===pickInput.id))setPickCursor('',pickInput.mode);positionPopupCards();updatePickHint();if(pickInput.mode==='touch'&&connected&&!pending)broadcastCursor('card',pickInput.id);startPickTracking()}
function bindPopupHand(h,p){let press=null;h.addEventListener('pointerdown',e=>{if(!e.isPrimary||e.button!==0||!choiceCurrent(p,'pick'))return;const b=pickHit(h,e.clientX,e.clientY);if(!b)return;e.preventDefault();const mode=e.pointerType==='mouse'?'mouse':'touch';if(mode==='touch'){pickMouse=null;if(pickInput.mode!=='touch')setPickCursor('','touch')}else{pickMouse={x:e.clientX,y:e.clientY};setPickCursor(b.dataset.id,'mouse')};press={pointer:e.pointerId,id:b.dataset.id,x:e.clientX,y:e.clientY,moved:false,mode};h.setPointerCapture(e.pointerId)});h.addEventListener('pointermove',e=>{if(press?.pointer!==e.pointerId)return;if(Math.hypot(e.clientX-press.x,e.clientY-press.y)>10)press.moved=true});h.addEventListener('pointerup',e=>{if(press?.pointer!==e.pointerId)return;const t=press;press=null;e.preventDefault();const b=pickHit(h,e.clientX,e.clientY);if(!t.moved&&Math.hypot(e.clientX-t.x,e.clientY-t.y)<=10&&b?.dataset.id===t.id)choosePick(p,t.id,t.mode)});h.addEventListener('pointercancel',()=>{press=null});h.addEventListener('lostpointercapture',()=>{press=null})}
function validTargetForActor(u){return !!u&&u!==pub?.actor&&!!players()[u]?.alive&&order().includes(u)}
function validTarget(u){return u!==me&&validTargetForActor(u)}
function canChooseTarget(u){return !useBusy()&&!boardReview&&pub?.phase==='target'&&actor()&&alive()&&validTarget(u)&&!pending&&connected&&syncedHand()}
function renderTargetPrompt(){const p=$('targetPrompt'),show=!useBusy()&&pub?.phase==='target'&&actor()&&alive();p.hidden=!show;$('table').classList.toggle('choosing-target',show);if(show){const note=p.querySelector('small');note.textContent=pending?'（指名を確定中…）':!connected?'（接続待ち）':!syncedHand()?'（同期中…）':'（名前をタップ）'}}
function renderChoicePopup(){
 const p=$('choicePopup'),phase=pub?.phase;
 if(useBusy()||forcedBusy()||!actor()||!alive()||!['guess','shuffleAsk','sage','pick'].includes(phase)){closeChoicePopup();return}
 const drawOwner=phase==='pick'?pub.target:me;
 if(['shuffleAsk','pick'].includes(phase)&&arr(players()[drawOwner]?.hand).some(c=>pendingDraws.has(c.id))){closeChoicePopup();return}
 const key=code+':'+pub.token+':'+phase;
 if(p.dataset.key!==key){
  boardReview=false;document.body.classList.remove('board-review');p.classList.remove('reviewing');p.replaceChildren();p.dataset.key=key;p.dataset.phase=phase;sageIndex=-1;resetPickInput();if(phase==='pick')pickInput.key=pickKey();
  const titles={guess:'兵士 — 捜査',shuffleAsk:'死神 — シャッフル確認',sage:'賢者 — 選択',pick:pub.effect===5?'死神 — 疫病':pub.effect===1?'少年 — 公開処刑':'皇帝 — 公開処刑'};
  const subtitles={guess:`${players()[pub.target]?.name||'相手'} の手札を予想してください。`,shuffleAsk:'手札をシャッフルしますか？',sage:'手札に加えるカードを選んでください。',pick:`${players()[pub.target]?.name||'相手'} の捨てるカードを選んでください。`};
  p.append(makeLiveChat('popup-live-chat'));const title=el('h2','',titles[phase]);title.id='choiceTitle';p.append(title,el('p','choice-subtitle',subtitles[phase]));
  if(phase==='guess'){
   const grid=el('div','popup-card-grid');grid.setAttribute('role','group');grid.setAttribute('aria-label','予想するカード');
   for(let n=1;n<=10;n++){const b=btn('',()=>{if(!choiceCurrent(p,'guess'))return;guess=n;broadcastCursor('guess',n);scheduleRender()});b.dataset.number=n;b.setAttribute('aria-label',`${n} ${NAMES[n]}`);b.append(img(n,''));b.onpointerenter=()=>{if(choiceCurrent(p,'guess'))broadcastCursor('guess',n)};grid.append(b)}
   p.append(grid);const confirm=btn('',()=>{if(choiceCurrent(p,'guess'))send('guess',{n:guess})},'primary choice-confirm');confirm.dataset.confirm='';p.append(confirm);
  }else if(phase==='shuffleAsk'){
   p.append(el('p','choice-note','この後は再シャッフルできません。'));
   const actions=el('div','popup-actions');for(const [yes,text] of [[true,'シャッフルする'],[false,'しない']]){const b=btn(text,()=>{if(choiceCurrent(p,'shuffleAsk'))send('shuffleAnswer',{yes})},yes?'primary':'');b.dataset.answer=String(yes);actions.append(b)}p.append(actions);
  }else if(phase==='sage'){
   const grid=el('div','popup-card-grid sage-grid');grid.setAttribute('aria-label','賢者の候補カード');p.append(grid);const b=btn('カードを選択',()=>{if(choiceCurrent(p,'sage')&&sageIndex>=0&&sageIndex<arr(priv?.choices).length){rememberSageReturn(p);send('sage',{index:sageIndex})}},'primary choice-confirm');b.dataset.confirm='';p.append(b);
  }else{
   const h=el('div','popup-hand');h.setAttribute('role','group');h.setAttribute('aria-label','相手の手札');bindPopupHand(h,p);const hint=el('p','choice-note',pickHint());hint.dataset.pickHint='';hint.setAttribute('aria-live','polite');p.append(h,hint);
  }
  makePopupChat(p);const toggle=btn('盤面を見る',()=>toggleBoardReview(p),'board-toggle');toggle.type='button';p.prepend(toggle);
 }
 p.dataset.token=pub.token;p.hidden=false;
 const disabled=!choiceCurrent(p,phase);p.querySelector('.board-toggle').disabled=!!pending;
 if(phase==='guess'){
  for(const b of p.querySelectorAll('[data-number]')){const chosen=Number(b.dataset.number)===guess;b.classList.toggle('chosen',chosen);b.setAttribute('aria-pressed',String(chosen));b.disabled=disabled}
  const b=p.querySelector('[data-confirm]');b.textContent=`${guess} ${NAMES[guess]} で確定`;b.disabled=disabled;
 }else if(phase==='shuffleAsk'){for(const b of p.querySelectorAll('[data-answer]'))b.disabled=disabled;}
 else if(phase==='sage'){
  const grid=p.querySelector('.sage-grid'),choices=syncedHand()?arr(priv?.choices):[],k=choices.join(',');if(grid.dataset.cards!==k){grid.dataset.cards=k;sageIndex=-1;grid.replaceChildren(...choices.map((n,i)=>{const b=btn('',()=>{if(choiceCurrent(p,'sage')){sageIndex=i;scheduleRender()}});b.dataset.index=i;b.setAttribute('aria-label',`${n} ${NAMES[n]}`);b.append(img(n,''));return b}))}for(const b of grid.children){const chosen=Number(b.dataset.index)===sageIndex;b.classList.toggle('chosen',chosen);b.setAttribute('aria-pressed',String(chosen));b.disabled=disabled}const b=p.querySelector('[data-confirm]');b.disabled=disabled||sageIndex<0||sageIndex>=choices.length;b.textContent=sageIndex>=0&&choices[sageIndex]?`${choices[sageIndex]} ${NAMES[choices[sageIndex]]} を手札に加える`:'カードを選択';
 }else{if(!boardReview){if(!pickInput.mode&&!pending&&connected)broadcastCursor('card','');syncPopupCards(p);}}
 refreshViewport();
}
function toggleBoardReview(p){
 if(p.hidden||p.dataset.token!==pub?.token||pending||useBusy())return;
 boardReview=!boardReview;p.classList.toggle('reviewing',boardReview);document.body.classList.toggle('board-review',boardReview);
 if(boardReview){if(p.contains(document.activeElement))document.activeElement.blur();if(pickFrame){cancelAnimationFrame(pickFrame);pickFrame=0;}pickMouse=null;}
 for(const child of p.children)if(!child.classList.contains('board-toggle'))child.inert=boardReview;
 const b=p.querySelector('.board-toggle');b.textContent=boardReview?'選択に戻る':'盤面を見る';b.setAttribute('aria-expanded',String(!boardReview));refreshViewport();scheduleRender();
}
function catalog(){let d=el('div');for(let n=1;n<=10;n++){let r=el('div','peekrow');r.append(img(n),el('p','',`${n} ${NAMES[n]}：${detail(n)}`));d.append(r)}showDialog(d,'catalog')}
function ruleDialog(){let d=el('div');let a=el('select'),b=el('select'),t=el('select');for(let [s,vals] of [[a,['原作：対決','新：対面→対決']],[b,['原作','革命：皇帝処刑で脱落']],[t,['無制限','30','60','120']]])vals.forEach((v,i)=>{let o=el('option','',v);o.value=i;s.append(o)});a.selectedIndex=+pub.options.noble;b.selectedIndex=+pub.options.revolution;t.selectedIndex=[0,30,60,120].indexOf(pub.options.seconds);d.append(el('p','','貴族'),a,el('p','','少年'),b,el('p','','秒数'),t,btn('保存',()=>{send('options',{noble:a.value==='1',revolution:b.value==='1',seconds:[0,30,60,120][t.selectedIndex]});$('dialog').close()}));showDialog(d)}
// Keep a bounded shared log under each sender's existing, channel-protected chat node.
let chatLog=[],chatInitialized=false,unread=0,chatLast=0,chatSending=false,chatGeneration=0;
function resetChatUI(){chatGeneration++;chatLog=[];chatInitialized=false;unread=0;seenChat={};chatLast=0;chatSending=false;if(gameDialog.open&&gameDialog.dataset.kind==='chatHistory')gameDialog.close();renderLiveChat()}
function readChat(v){const messages=[];for(const [u,x] of Object.entries(v||{})){if(!x||typeof x!=='object')continue;const add=(id,m)=>{if(typeof m?.text==='string'&&Number.isFinite(m.at))messages.push({id:u+':'+id,u,text:m.text.slice(0,100),at:m.at})};for(const [id,m] of Object.entries(x.history||{}))add(id,m);if(!Object.values(x.history||{}).some(m=>m?.at===x.at&&m?.text===x.text))add('latest:'+x.at,x)}return messages.sort((a,b)=>a.at-b.at||a.id.localeCompare(b.id))}
function subscribeChat(){if(solo)return;let channel=alive()?'alive':'dead';if(channel===chatChannel)return;if(chatUnsub)chatUnsub();chatChannel=channel;chatData={};resetChatUI();const gen=chatGeneration;chatUnsub=onValue(path(`chat/${channel}`),s=>{if(gen!==chatGeneration)return;chatData=s.val()||{};const messages=readChat(chatData),incoming=messages.filter(m=>!seenChat[m.id]&&m.u!==me&&now()-m.at<15000);if(chatInitialized&&incoming.length){if(!(gameDialog.open&&gameDialog.dataset.kind==='chatHistory'))unread+=incoming.length;if(prefs.chatSound)tone('chat')}seenChat=Object.fromEntries(messages.map(m=>[m.id,true]));chatLog=messages.slice(-120);chatInitialized=true;scheduleRender();renderLiveChat()},()=>{if(gen===chatGeneration){chatData={};resetChatUI();scheduleRender()}})}
async function speak(text){if(solo)return false;text=String(text||'').trim().slice(0,100);if(!text||now()-chatLast<700||!pub||!connected||chatSending)return false;chatLast=now();chatSending=true;const gen=chatGeneration,u=me,channel=alive()?'alive':'dead',id=uid();try{const r=path(`chat/${channel}/${u}`),old=(await get(r)).val()||{};if(gen!==chatGeneration)return false;const entries=Object.entries(old.history||{}).filter(([,m])=>typeof m?.text==='string'&&Number.isFinite(m.at)).sort((a,b)=>b[1].at-a[1].at).slice(0,29);const history=Object.fromEntries(entries);if(old.text&&Number.isFinite(old.at)&&!entries.some(([,m])=>m.at===old.at&&m.text===old.text)){history['legacy-'+old.at]={text:old.text,at:old.at};if(Object.keys(history).length>29)delete history[entries.at(-1)[0]]}history[id]={text,at:serverTimestamp()};await set(r,{text,at:serverTimestamp(),history});return gen===chatGeneration}catch(e){error(e);return false}finally{if(gen===chatGeneration)chatSending=false}}
function submitChat(input){const text=input.value;if(!text.trim()||chatSending||now()-chatLast<700||!connected)return;const mobile=isMobile();if(mobile)input.blur();speak(text).then(ok=>{if(ok&&input.value===text)input.value='';refreshViewport()})}
$('chatForm').querySelector('button').onpointerdown=e=>{if(isMobile()&&document.activeElement===$('chatText'))e.preventDefault()};$('chatForm').onsubmit=e=>{e.preventDefault();submitChat($('chatText'))};
setInterval(()=>{if(pub){const t=now();for(const bubble of $('seats').querySelectorAll('.bubble'))if(Number(bubble.dataset.expires)<=t)bubble.remove();renderLiveChat()}},1000);
function chatLine(m){const d=el('div','live-chat-line');d.append(el('strong','',players()[m.u]?.name||'プレイヤー'),el('span','',m.text));return d}
function renderLiveChat(){const live=chatLog.filter(m=>m.u!==me&&now()-m.at<6000).slice(-2);for(const d of document.querySelectorAll('.live-chat')){const lines=d.querySelector('.live-chat-lines'),key=live.map(m=>m.id).join('|');if(lines.dataset.key!==key){lines.dataset.key=key;lines.replaceChildren(...(live.length?live.map(chatLine):[el('div','chat-empty','新しい発言はありません')]))}d.querySelector('.chat-history-button').textContent='履歴'+(unread?`（${unread}件）`:'')}
 if(gameDialog.open&&gameDialog.dataset.kind==='chatHistory'){const list=$('dialogBody').querySelector('.chat-log');if(list){const k=chatLog.map(m=>m.id).join('|');if(list.dataset.key!==k){const bottom=list.scrollHeight-list.scrollTop-list.clientHeight<35;list.dataset.key=k;list.replaceChildren(...(chatLog.length?chatLog.map(m=>{const d=chatLine(m);d.prepend(el('time','',new Date(m.at).toLocaleTimeString('ja-JP',{hour:'2-digit',minute:'2-digit',second:'2-digit'})));return d}):[el('p','','発言はまだありません')]));if(bottom)list.scrollTop=list.scrollHeight}}}}
function openChatHistory(){unread=0;const d=el('div');d.append(el('h2','','チャット履歴'),el('p','choice-note',alive()?'生存者のチャット（直近・各人最大30件）':'観戦者のチャット（直近・各人最大30件）'),el('div','chat-log'));showDialog(d,'chatHistory');renderLiveChat();const list=d.querySelector('.chat-log');list.scrollTop=list.scrollHeight}
$('tableLayout').before(makeLiveChat('mobile-table-chat'));$('chatForm').parentElement.prepend(makeLiveChat('mobile-compose-chat'));
function isMobile(){return matchMedia('(max-width: 700px), (pointer: coarse) and (max-width: 1000px)').matches}
function refreshViewport(){const vv=window.visualViewport,root=document.documentElement;root.style.setProperty('--visible-top',`${vv?.offsetTop||0}px`);root.style.setProperty('--visible-left',`${vv?.offsetLeft||0}px`);root.style.setProperty('--visible-width',`${vv?.width||innerWidth}px`);root.style.setProperty('--visible-height',`${vv?.height||innerHeight}px`);const focus=document.activeElement;const popup=!!focus?.closest('.popup-chat-form'),normal=focus===$('chatText');document.body.classList.toggle('mobile-layout',isMobile());document.body.classList.toggle('mobile-typing',isMobile()&&(popup||normal));document.body.classList.toggle('mobile-popup-typing',isMobile()&&popup);document.body.classList.toggle('mobile-table-typing',isMobile()&&normal);document.body.classList.toggle('choice-open',!$('choicePopup').hidden&&!boardReview);positionPopupCards()}
window.visualViewport?.addEventListener('resize',refreshViewport);window.visualViewport?.addEventListener('scroll',refreshViewport);window.addEventListener('resize',refreshViewport);document.addEventListener('focusin',refreshViewport);document.addEventListener('focusout',()=>requestAnimationFrame(refreshViewport));refreshViewport();
function renderChat(){if(solo){if(pub.phase==='guess'&&pub.target===me&&cursors[CPU]?.token===pub.token){const n=Number(cursors[CPU].value);if(n)$('controls').append(el('p','detail',`CPUの検討中：${n} ${NAMES[n]||''}`))}return}let a=['少し考えます','なるほど','お見事！','しまった！'];if(pub.phase==='target')a=actor()?['誰にしようかな','怪しいな','決めました！']:['自分を選ばない方がいいよ','他の人が怪しいよ','信じてください'];if(pub.phase==='pick'||pub.phase==='shuffleAsk')a=pub.turn===me?['こっちにしようかな','こっちでいいの？','なんで隠すの？','そのカードを見せて','やっぱりこっちにする']:pub.target===me?['こっちがおすすめ','そっちはダメ！','本当にそれでいいの？','信じてください','どっちでもいいよ']:a;if(pub.phase==='guess'){let n=actor()?guess:Number(cursors[pub.actor]?.value)||1;a=actor()?[`${n}を持ってそうだね`,`${n}でいいのかな？`,'反応が怪しいな','やっぱり違う気がする']:pub.target===me?[`${n}は持ってないよ`,`${n}を持ってるよ`,'当てられるかな？','それでいいの？','信じてください']:a;if(pub.target===me)$('controls').append(el('p','detail',`相手の検討中：${n} ${NAMES[n]||''}`))}let box=$('phrases');if(box.dataset.key!==a.join('\n')){box.dataset.key=a.join('\n');box.replaceChildren(...a.map(t=>btn(t,()=>speak(t))))}const pp=$('choicePopup').querySelector('.popup-phrases');if(pp&&pp.dataset.key!==a.join('\n')){pp.dataset.key=a.join('\n');pp.replaceChildren(...a.map(t=>btn(t,()=>speak(t))))}renderLiveChat()}
function renderGuessResult(){let layer=$('effectLayer'),old=layer.querySelector('.guess-result:not(.private-reveal):not(.public-reveal)');if(pub.phase!=='guessResult'||pub.event?.type!=='guessResult'){old?.remove();return}let e=pub.event;if(old?.dataset.event===e.id)return;old?.remove();let f=el('div','guess-result');f.dataset.event=e.id;let v=el('div','guess-result-content');v.append(el('div','guess-intro',`${players()[e.from]?.name||'相手'} が選んだ数字は…`));let c=img(e.n,'guess-reveal-card');v.append(c,el('div',`guess-verdict ${e.hit?'hit':'miss'}`,e.hit?'的中！':'外れ…'));f.append(v);layer.append(f);let elapsed=Math.max(0,now()-e.at);let duration=prefs.short?0.55:1;for(let x of [c,v.lastChild]){let delay=(x===c?900:2050)*duration;x.style.animationDelay=`${delay-elapsed}ms`;}if(elapsed<2050*duration)setTimeout(()=>{if(f.isConnected)tone(e.hit?'end':'draw')},2050*duration-elapsed)}
function renderPrivateReveal(){
 const layer=$('effectLayer'),old=layer.querySelector('.private-reveal');
 const duel=pub.phase==='duel',peek=pub.phase==='reveal',eligible=duel?[pub.turn,pub.target].includes(me):peek&&pub.actor===me;
 if(!eligible||priv?.token!==pub.token||!arr(priv.peek).length){old?.remove();return}
 if(old?.dataset.token===pub.token){const b=old.querySelector('button');if(b){b.disabled=!!pending||!!pub.ack?.[me]||b.dataset.ready!=='yes';b.textContent=pub.ack?.[me]?'相手の確認待ち…':'確認した';}return}
 old?.remove();const p=arr(priv.peek)[0],own=myHand()[0];if(duel&&!own)return;
 const face=duel&&(pub.event?.type==='duelReveal'?pub.event.face:pub.options.noble&&Object.values(players()).flatMap(x=>arr(x.discard)).filter(n=>n===6).length===1);
 const f=el('div','guess-result private-reveal');f.dataset.token=pub.token;const v=el('div','guess-result-content');
 v.append(el('div','private-kicker',peek?'占師 — 透視':'貴族'),el('div','guess-intro',duel?(face?'対面！':'対決！'):`${p.name} の手札は…`));
 const cards=el('div',`private-cards${duel?' duel-cards':''}`);function addCard(n,label,hidden=false){let cell=el('div','private-card-cell');cell.append(el('div','private-label',label));let stack=el('div','duel-card-stack');if(hidden)stack.append(img(0,'guess-reveal-card duel-back'));let front=img(n,'guess-reveal-card'+(hidden?' duel-front':''));stack.append(front);cell.append(stack);cards.append(cell);return front}
 if(duel){addCard(own.n,'あなた');if(!face)cards.append(el('div','duel-vs','VS'))}const opponentCard=addCard(p.n,p.name,duel);v.append(cards);
 const verdict=el('div','guess-verdict '+(duel&&!face?(own.n>p.n?'hit':'miss'):'hit'),peek?'手札を確認':face?'対面：脱落なし':own.n>p.n?'対決に勝利！':own.n<p.n?'対決に敗北…':'相打ち！');v.append(verdict);
 const b=btn('確認した',()=>send('ack'),'primary private-ack');b.disabled=true;v.append(b);f.append(v);layer.append(f);
 const scale=prefs.short?.55:1,elapsed=duel?0:Math.max(0,now()-(pub.event?.at||now()));
 if(duel){const stack=opponentCard.parentElement;stack.style.animationDelay=`${900*scale}ms`;opponentCard.style.animationDelay='0ms';}else{cards.style.animationDelay=`${900*scale-elapsed}ms`;}verdict.style.animationDelay=`${2050*scale-elapsed}ms`;
 const ready=()=>{if(!f.isConnected)return;b.dataset.ready='yes';b.disabled=!!pending||!!pub.ack?.[me];b.textContent=pub.ack?.[me]?'相手の確認待ち…':'確認した';tone(duel&&!face&&own.n>p.n?'end':'draw')};
 setTimeout(ready,Math.max(0,2400*scale-elapsed));
}

// Observers see a static summary, never selection cursors or live positions.
function isForcedObserver(p=pub,u=me){return !!(p&&[1,5,9].includes(p.effect)&&['pick','shuffleAsk','effectResult'].includes(p.phase)&&p.turn!==u&&p.target!==u)}
function renderPublicReveal(){
 const layer=$('effectLayer'),old=layer.querySelector('.public-reveal');
 if(pub.phase==='effectResult'){renderEffectResult(layer,old);return}
 const peek=pub.phase==='reveal',duel=pub.phase==='duel',forced=isForcedObserver();
 const e=pub.event,from=pub.turn,to=pub.target;
 if((!peek&&!duel&&!forced)||!from||!to||me===from||(duel&&me===to)){old?.remove();return}
 const n=peek?3:duel?6:pub.effect;
 // 1/9 are public by rule; sort ranks independently of the actual hand layout.
 // 3/6 and 5 must not read the hidden ranks or private data.
 const ranks=forced?(n===5?[0,0]:arr(players()[to]?.hand).map(c=>c.n||0).sort((a,b)=>a-b)):[0];
 const key=JSON.stringify([pub.token,n,ranks]);if(old?.dataset.key===key)return;
 old?.remove();const face=duel&&e?.type==='duelReveal'&&!!e.face;
 const title=peek?'占師 — 透視':duel?(face?'貴族 — 対面':'貴族 — 対決'):n===5?'死神 — 疫病':`${NAMES[n]} — 公開処刑`;
 const f=el('div','guess-result public-reveal'+(forced?' forced-observer':''));f.dataset.key=key;f.dataset.token=pub.token;f.setAttribute('role','status');
 const v=el('div','guess-result-content');v.append(el('div','private-kicker',title));
 const names=el('div','public-reveal-names');names.append(el('span','',players()[from]?.name||'プレイヤー'),el('span','public-reveal-arrow','→'),el('span','',players()[to]?.name||'プレイヤー'));v.append(names);
 const cards=el('div','public-reveal-cards');
 const left=el('div','public-reveal-cell');left.append(img(n,'public-reveal-card'),el('span','',`${n} ${NAMES[n]}`));
 const right=el('div','public-reveal-cell'),pair=el('div','public-reveal-pair');for(const rank of ranks)pair.append(img(rank,'public-reveal-card'));right.append(pair,el('span','',forced?(n===5?'裏向きの手札':'公開された手札'):peek?'対象の手札':'非公開の手札'));
 cards.append(left,el('span','public-reveal-arrow','→'),right);v.append(cards);
 v.append(el('div','public-reveal-note',forced?(pub.phase==='shuffleAsk'?'対象者が準備中…':'捨てるカードを選択中…'):peek?'占師の使用者が手札を確認中…':face?'当事者同士で手札を確認中…':'当事者同士で対決中…'),el('div','public-reveal-wait',forced?'選択中の動きは当事者にのみ表示されます。':peek?'手札の内容は使用者にのみ公開されます。':'手札の内容は当事者にのみ公開されます。'));
 f.append(v);layer.append(f);
}

// A committed choice is displayed to everyone; only the discard / losing ranks are public.
function renderEffectResult(layer,old){
 const e=pub.event;if(!e||!['forcedResult','duelResult'].includes(e.type)){old?.remove();return}
 const privateReady=priv?.token===pub.token&&priv?.revision===pub.revision;
 const participant=[e.from,e.to].includes(me);
 const key=JSON.stringify([pub.token,e.id,privateReady]);if(old?.dataset.key===key)return;old?.remove();
 const f=el('div','guess-result public-reveal effect-result'+(e.type==='forcedResult'?' forced-observer':''));f.dataset.key=key;f.setAttribute('role','status');
 const v=el('div','guess-result-content');f.append(v);
 if(e.type==='forcedResult'){
  v.append(el('div','private-kicker',e.effect===5?'死神 — 疫病':`${NAMES[e.effect]} — 公開処刑`));
  const names=el('div','public-reveal-names');names.append(el('span','',players()[e.from]?.name||'プレイヤー'),el('span','public-reveal-arrow','→'),el('span','',players()[e.to]?.name||'プレイヤー'));v.append(names);
  const cards=el('div','public-reveal-cards'),left=el('div','public-reveal-cell'),right=el('div','public-reveal-cell'),pair=el('div','public-reveal-pair result-pair');left.append(img(e.effect,'public-reveal-card'),el('span','',`${e.effect} ${NAMES[e.effect]}`));
  for(const c of arr(e.cards)){const cell=el('div','result-card-cell '+(c.chosen?'discarded':'retained'));cell.append(img(c.n||0,'public-reveal-card'),el('div','result-card-label',c.chosen?'捨てるカード':'未選択'));pair.append(cell)}
  right.append(pair);cards.append(left,el('span','public-reveal-arrow','→'),right);v.append(cards);const chosen=arr(e.cards).find(c=>c.chosen);v.append(el('div','public-reveal-note',`${chosen.n} ${NAMES[chosen.n]} を捨てる！`));
 }else{
  v.append(el('div','private-kicker','貴族 — 対決結果'));
  const cards=el('div','private-cards duel-cards result-duel');
  for(const [i,r] of arr(e.results).entries()){
   if(i)cards.append(el('div','duel-vs','VS'));
   let n=r.n||0;if(!n&&participant&&privateReady)n=r.u===me?myHand()[0]?.n:arr(priv.peek)[0]?.n;
   const cell=el('div','private-card-cell result-card-cell '+r.result);cell.append(el('div','private-label',players()[r.u]?.name||'プレイヤー'),img(n||0,'guess-reveal-card'),el('div','result-duel-label '+r.result,r.result==='win'?'Win!':'Lose...'));cards.append(cell);
  }
  v.append(cards);v.append(el('div','public-reveal-note',e.tie?'相打ち！':`${players()[arr(e.results).find(r=>r.result==='win')?.u]?.name||'プレイヤー'} の勝利！`));
  if(!participant&&!e.tie)v.append(el('div','public-reveal-wait','勝者の手札は非公開です。'));
 }
 layer.append(f);
}

// v1.8: authoritative, timed resolution; only newly eliminated players receive the personal overlay.
let aftermathLayer=null,aftermathKey='',aftermathStage='',aftermathShort=false;
function clearAftermath(){aftermathLayer?.remove();aftermathLayer=null;aftermathKey='';aftermathStage='';}
function specialSound(stage,special){const v=prefs.se/100*.10;if(stage==='black'){note(55,.38,v,'triangle');note(95,.12,v,'sawtooth')}else if(stage==='strike'){note(190,.16,v,'sawtooth');note(65,.38,v,'triangle',.10)}else if(stage==='fall'){note(72,.5,v,'triangle')}else if(stage==='awaken'){[261.63,392,523.25,659.25].forEach((n,i)=>note(n,.55,v,'sine',i*.12))}else if(stage==='final'){if(special==='revolution'){[196,261.63,329.63,392,523.25].forEach((n,i)=>note(n,.7,v,'triangle',i*.13))}else note(73,.7,v,'sine')}else if(stage==='personal'){note(130,.5,v*.7,'sine');note(65,.6,v*.7,'sine',.16)}}
function renderAftermath(){
 if(pub?.phase!=='aftermath'||pub.event?.type!=='aftermath'){clearAftermath();return}
 const e=pub.event,special=e.special||'',mine=arr(e.eliminated).includes(me);if((!special&&!mine)||(special==='rebirth'&&!mine&&now()-e.at>=e.duration)){clearAftermath();return}
 const key=code+':'+e.id;
 if(aftermathKey!==key){clearAftermath();aftermathKey=key;aftermathShort=!!prefs.short;aftermathLayer=el('div','aftermath-screen '+(special||'ordinary'));aftermathLayer.setAttribute('role','status');aftermathLayer.setAttribute('aria-live','polite');document.body.append(aftermathLayer);if(gameDialog.open)gameDialog.close();stopMusic();}
 const elapsed=Math.max(0,now()-e.at);
 if(special==='rebirth'&&elapsed<e.duration){
  if(aftermathStage==='rebirth')return;
  aftermathStage='rebirth';aftermathLayer.dataset.stage='rebirth';
  if(aftermathShort)aftermathLayer.classList.add('short-rebirth');
  const v=el('div','aftermath-content');const scene=el('div','rebirth-cards');
  scene.append(img(10,'rebirth-card rebirth-hero'),el('span','rebirth-arrow','→'),img(0,'rebirth-card rebirth-reserve'));
  const who=arr(e.reborn).map(u=>players()[u]?.name||'プレイヤー').join('、');
  v.append(scene,el('h2','aftermath-title','転生！'),el('p','aftermath-caption',`${who} が転生した！`));
  aftermathLayer.replaceChildren(v);tone('rebirth');return;
 }
 if(special==='rebirth'&&!mine){clearAftermath();return}
 const scale=aftermathShort?(special==='purge'?1/3:special==='revolution'?1/3:1):1;
 const t=elapsed/scale;let stage='personal';
 if(special){const d=e.duration;if(t<d){if(t<600)stage='black';else if(t<2200)stage='cards';else if(t<3000)stage='strike';else if(t<3800)stage='fall';else if(special==='revolution'&&t<5000)stage='boy';else if(special==='revolution'&&t<6700)stage='awaken';else stage='final';}else stage=mine?'personal':'final';}
 if(aftermathStage===stage)return;aftermathStage=stage;aftermathLayer.dataset.stage=stage;aftermathLayer.replaceChildren();
 const v=el('div','aftermath-content');aftermathLayer.append(v);
 if(stage==='black'){specialSound(stage,special);return}
 if(stage==='personal'){v.append(el('h2','personal-title','脱落…'),el('p','aftermath-caption','ゲーム終了まで観戦できます'));specialSound(stage,special);return}
 const scene=el('div','aftermath-cards');v.append(scene);
 if(['cards','strike','fall'].includes(stage)){
  if(special==='purge'){scene.append(img(9,'aftermath-card attacker'),img(10,'aftermath-card victim'))}else{scene.append(img(9,'aftermath-card victim'))}
  if(stage==='strike')scene.append(el('span','aftermath-slash'));
  if(stage==='fall'||stage==='strike'){const crack=document.createElementNS('http://www.w3.org/2000/svg','svg');crack.setAttribute('viewBox','0 0 100 140');crack.setAttribute('class','aftermath-crack');const line=document.createElementNS('http://www.w3.org/2000/svg','path');line.setAttribute('d','M58 0 L42 32 L57 48 L30 76 L54 91 L41 113 L62 140 M42 32 L12 20 M30 76 L0 93 M54 91 L96 65');line.setAttribute('fill','none');line.setAttribute('stroke','#f5d9a3');line.setAttribute('stroke-width','2');crack.append(line);scene.append(crack)}
 }else if(stage==='boy'){scene.append(img(1,'aftermath-card boy'));v.append(el('p','aftermath-caption','少年は英雄の意志を継ぐ――'))}
 else if(stage==='awaken'){scene.append(img(1,'aftermath-card morph-boy'),img(10,'aftermath-card morph-hero'));scene.append(el('div','awaken-light'));}
 else if(stage==='final'){scene.append(img(special==='purge'?9:10,'aftermath-card final-card'));v.append(el('h2','aftermath-title',special==='purge'?'粛清！':'革命！'));v.append(el('p','aftermath-caption',special==='purge'?'英雄は《王家の剣》で処刑され、\n二度と現れることは無かった…':'悪逆皇帝は少年により討伐され、\nここに新たな英雄が誕生した…'));}
 specialSound(stage,special);
}
setInterval(()=>{if(pub?.phase==='aftermath'||aftermathLayer)renderAftermath()},80);

// One continuous draw: card back travels from the deck, then only the owner
// sees a short flip to the face. Existing cards keep their identity and position.
async function animateUse(e){
 const job=pendingUses.get(e.id),session=code,round=pub?.round;
 const seat=document.getElementById('seat-'+e.from),hand=seat?.querySelector('.hand'),discard=seat?.querySelector('.discards')?.children[e.discardIndex];
 const layer=$('effectLayer'),t=layer.getBoundingClientRect();
 const current=()=>code===session&&pub?.round===round;
 const reveal=()=>{if(job)job.revealed=true;if(current()&&discard)discard.style.visibility='';};
 if(!hand||!discard){reveal();return;}
 const h=hand.getBoundingClientRect(),b=discard.getBoundingClientRect(),sample=hand.querySelector('img')?.getBoundingClientRect();
 const w=sample?.width||b.width*1.6,ht=sample?.height||w*396/280;
 const a=job?.rect?.width?job.rect:{left:h.left+(h.width-w)*(e.slot??.16),top:h.top+(h.height-ht)/2,width:w,height:ht};
 if(!a.width||!b.width){reveal();return;}
 const own=e.from===me,f=img(own?e.n:0,'fly use-flight');
 Object.assign(f.style,{left:`${a.left-t.left}px`,top:`${a.top-t.top}px`,width:`${a.width}px`,height:`${a.height}px`});layer.append(f);
 const dx=b.left+b.width/2-a.left-a.width/2,dy=b.top+b.height/2-a.top-a.height/2;
 const sx=b.width/a.width,sy=b.height/a.height,at=(x)=>`translate(${dx}px,${dy}px) scale(${x},${sy})`;
 const short=prefs.short||globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
 const run=async(frames,duration)=>{const anim=f.animate(frames,{duration,easing:'ease-in-out',fill:'forwards'});try{await anim.finished}catch{}};
 try{await run([{transform:'translate(0,0) scale(1)'},{transform:at(sx)}],short?180:400);if(!current())return;
 if(!own){await run([{transform:at(sx)},{transform:at(sx*.03)}],short?60:150);if(!current())return;f.src=src(e.n);f.alt=`${e.n} ${NAMES[e.n]}`;await run([{transform:at(sx*.03)},{transform:at(sx)}],short?60:150);}else await new Promise(r=>setTimeout(r,short?120:300));
 await new Promise(r=>setTimeout(r,short?100:300));
 }catch(err){console.warn('使用演出:',err)}finally{f.remove();reveal();}
}

/* v2.14: forced draw snapshots never link the incoming card to its shuffled identity. */
function renderForcedGhosts(u,h){
 const job=[...forcedDraws.values()].find(j=>j.to===u);
 if(!job){for(const d of h.querySelectorAll('.forced-hand-ghost'))d.remove();return;}
 const ghost=(kind,transform,srcValue)=>{let d=h.querySelector('.forced-hand-ghost.'+kind);if(!d){d=img(0,'cardimg forced-hand-ghost '+kind);d.alt='演出中のカード';h.append(d);}d.src=srcValue||src(0);d.style.transform=transform;return d;};
 const w=h.querySelector('img:not(.forced-hand-ghost)')?.offsetWidth||45;
 const ht=w*396/280, x=Math.max(0,h.clientWidth-w), y=Math.max(0,h.clientHeight-ht)*.5;
 const oldTransform=job.snap?.transform||`translate(${x*.16}px,${y}px)`;
 const old=ghost('forced-old',oldTransform,job.stage==='shuffle'?src(0):job.snap?.src);
 if(job.stage!=='waiting'){const p=ghost('forced-new',`translate(${x*oppositeDrawX(job.snap?.x??.16)}px,${y}px)`,src(0));p.style.visibility=job.stage==='flight'?'hidden':'';}
}
async function animateForcedDraw(e){
 const job=forcedDraws.get(e.id),session=code,round=pub?.round;
 const current=()=>code===session&&pub?.round===round;
 try{
  const h=document.querySelector(`#seat-${e.to} .hand`),layer=$('effectLayer'),deck=$('deck').querySelector('img');
  if(!job||!h||!current())return;
  job.stage='flight';renderForcedGhosts(e.to,h);
  const dest=h.querySelector('.forced-new'),a=deck.getBoundingClientRect(),b=dest.getBoundingClientRect(),t=layer.getBoundingClientRect();
  const short=prefs.short||globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
  const f=img(0,'fly draw-flight');
  Object.assign(f.style,{left:`${a.left-t.left}px`,top:`${a.top-t.top}px`,width:`${a.width}px`,height:`${a.height}px`});layer.append(f);tone('draw');
  const dx=b.left+b.width/2-a.left-a.width/2,dy=b.top+b.height/2-a.top-a.height/2;
  try{if(a.width&&b.width){await f.animate([{transform:'translate(0,0) scale(1)'},{transform:`translate(${dx}px,${dy}px) scale(${b.width/a.width},${b.height/a.height})`}],{duration:short?170:500,easing:'ease-in-out',fill:'forwards'}).finished;}}finally{f.remove();}
  if(!current())return;
  job.stage='arrived';renderForcedGhosts(e.to,h);
  await new Promise(r=>setTimeout(r,short?70:200));if(!current())return;
  job.stage='shuffle';renderForcedGhosts(e.to,h);
  const ghosts=[...h.querySelectorAll('.forced-hand-ghost')];
  tone('shuffle');await Promise.all(ghosts.map((d,i)=>d.animate([{transform:d.style.transform},{transform:`translate(${Math.max(0,h.clientWidth-d.offsetWidth)/2}px,0px) rotate(${i?10:-10}deg)`},{transform:d.style.transform}],{duration:short?250:650,easing:'ease-in-out'}).finished.catch(()=>{})));
 }catch(err){console.warn('強制ドロー演出:',err)}
 finally{if(current()){forcedDraws.delete(e.id);pendingDraws.delete(e.card);const h=document.querySelector(`#seat-${e.to} .hand`);if(h)renderForcedGhosts(e.to,h);scheduleRender();}}
}

async function animateDraw(e){
 const session=code,round=pub?.round;
 const current=()=>code===session&&pub?.round===round;
 const settle=()=>{if(!current())return;pendingDraws.delete(e.card);const d=document.querySelector(`#seat-${e.to} [data-id="${e.card}"]`);if(d){d.classList.remove('draw-pending');d.style.visibility='';}scheduleRender();};
 if(e.forcedBy&&e.forcedBy!==me&&e.to!==me){settle();return;}
 const table=$('table'),layer=$('effectLayer'),deck=$('deck').querySelector('img');
 const dest=document.querySelector(`#seat-${e.to} [data-id="${e.card}"]`),hand=document.querySelector(`#seat-${e.to} .hand`);
 if(!deck||(!dest&&!hand)||!current()){settle();return;}
 const a=deck.getBoundingClientRect(),b=(dest||hand).getBoundingClientRect(),t=layer.getBoundingClientRect();
 if(!a.width||!b.width||!a.height){settle();return;}
 const f=img(0,'fly draw-flight');
 const w=dest?b.width:Math.min(a.width,b.width*.42),h=dest?b.height:w*a.height/a.width;
 const dx=b.left+b.width/2-a.left-a.width/2,dy=b.top+b.height/2-a.top-a.height/2;
 const sx=w/a.width,sy=h/a.height;
 const reduced=globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
 const short=prefs.short||reduced,flight=short?170:500,flip=short?35:75;
 const at=(x,y,r=0,scaleX=sx,scaleY=sy)=>`translate(${x}px,${y}px) rotate(${r}deg) scale(${scaleX},${scaleY})`;
 const run=async (frames,ms,easing)=>{const anim=f.animate(frames,{duration:ms,easing,fill:'forwards'});try{await anim.finished;}catch{}return anim;};
 Object.assign(f.style,{left:`${a.left-t.left}px`,top:`${a.top-t.top}px`,width:`${a.width}px`,height:`${a.height}px`});
 layer.append(f);if(dest)dest.style.visibility='hidden';tone('draw');
 try{
  const arc=Math.min(24,Math.hypot(dx,dy)*.12)*(e.to===me?1:-1);
  const end=at(dx,dy);
  await run([{transform:'translate(0,0) rotate(0deg) scale(1)'},{offset:.22,transform:at(dx*.15+arc*.5,dy*.12,-7,1.04,1.04)},{offset:.76,transform:at(dx*.82+arc,dy*.79,3,sx*1.04,sy*1.04)},{transform:end}],flight,'cubic-bezier(.25,.7,.25,1)');
  if(!current())return;
  const n=e.to===me?myHand().find(c=>c.id===e.card)?.n:0;
  if(dest&&n){await run([{transform:end},{transform:at(dx,dy,0,sx*.04,sy)}],flip,'ease-in');if(!current())return;f.src=src(n);await run([{transform:at(dx,dy,0,sx*.04,sy)},{transform:end}],flip,'ease-out');}
  else if(!dest)await run([{transform:end,opacity:1},{transform:end,opacity:0}],short?35:100,'ease-out');
 }catch(err){console.warn('ドロー演出:',err);}finally{f.remove();settle();}
}
function animate(e){if(!e||['aftermath','forcedResult','duelResult','rebirth'].includes(e.type))return;if(e.forcedBy&&e.forcedBy!==me&&e.to!==me&&e.type==='shuffle')return;let table=$('table'),layer=$('effectLayer');if(e.type==='shuffle'){let h=document.querySelector(`#seat-${e.to} .hand`);if(h){let cards=[...h.children];cards.forEach((d,i)=>{let transform=d.style.transform;d.animate([{transform},{transform:`translate(${(h.clientWidth-d.offsetWidth)/2}px,0px) rotate(${i?10:-10}deg)`},{transform}],{duration:prefs.short?300:850,easing:'ease-in-out'})})}tone('shuffle')}else{let text=e.type==='revolution'?'革命 — REVOLUTION':e.type==='rebirth'?'英雄 — 転生':e.type==='guard'?'守護':e.type==='exchange'?'精霊 — 交換':e.type==='use'?`${e.n} ${NAMES[e.n]}`:e.type==='end'?'決着':'';if(text){let f=el('div',`flash ${e.type}`);let v=el('div','effect-content');if(e.type==='revolution'){let cards=el('div','revolution-cards');cards.append(img(9,'fallen-emperor'),img(1,'rising-boy'));v.append(cards)}else if(e.type==='use')v.append(img(e.n,'effect-card'));v.append(el('div','',text));f.append(v);if(prefs.short)f.style.animationDuration='.45s';layer.append(f);setTimeout(()=>f.remove(),prefs.short?450:1200)}tone(e.type)}}
let audio=null,bgmTimer=null,step=0,musicMode='';function context(){try{audio??=new (window.AudioContext||window.webkitAudioContext)();if(audio.state==='suspended')audio.resume();return audio}catch{return null}}document.addEventListener('pointerdown',()=>{context();music()},{once:true});function note(freq,dur,vol,type='sine',delay=0){if(!audio||!vol||audio.state!=='running')return;let o=audio.createOscillator(),g=audio.createGain(),t=audio.currentTime+delay;o.type=type;o.frequency.value=freq;g.gain.setValueAtTime(.0001,t);g.gain.exponentialRampToValueAtTime(Math.max(.0002,vol),t+.025);g.gain.exponentialRampToValueAtTime(.0001,t+dur);o.connect(g).connect(audio.destination);o.start(t);o.stop(t+dur+.02)}function tone(type){let v=prefs.se/100*.10;let seq=type==='chat'?[740,990]:type==='revolution'?[130,196,261,392,523]:type==='end'?[196,247,330]:type==='shuffle'?[350,220,350]:type==='draw'?[420,600]:type==='rebirth'?[261,392,523]:[180,260];seq.forEach((f,i)=>note(f,.18,v,'triangle',i*.08))}function music(){if(pub?.phase==='aftermath'||!audio||!prefs.bgm||!pub){stopMusic();return}let mode=pub.phase==='lobby'?'lobby':pub.phase==='end'?(pub.reason==='革命'?'revolution':'end'):'game';if(bgmTimer&&musicMode===mode)return;stopMusic();musicMode=mode;step=0;let melodies={lobby:[196,246.94,293.66,246.94,174.61,220,261.63,220],game:[146.83,220,261.63,220,130.81,196,233.08,196,110,164.81,220,164.81,130.81,196,261.63,196],end:[261.63,329.63,392,523.25,349.23,440,523.25,392],revolution:[130.81,196,261.63,311.13,392,523.25,466.16,392]};let melody=melodies[mode];bgmTimer=setInterval(()=>{let f=melody[step++%melody.length],v=prefs.bgm/100*.045;note(f,.72,v,'sine');if(step%4===1)note(f/2,1.8,v*.7,'triangle')},680)}function stopMusic(){clearInterval(bgmTimer);bgmTimer=null}
$('settings').onclick=()=>{let d=el('div');for(let [k,t] of [['details','カード詳細表示'],['confirm','使用前の確認'],['short','演出短縮'],['history','行動履歴'],['chatSound','チャット受信通知音']]){let l=el('label'),i=el('input');i.type='checkbox';i.checked=prefs[k];i.onchange=()=>{prefs[k]=i.checked;savePrefs()};l.append(el('span','',t),i);d.append(l)}for(let [k,t] of [['bgm','BGM音量'],['se','効果音量']]){let l=el('label'),i=el('input');i.type='range';i.min=0;i.max=100;i.value=prefs[k];i.oninput=()=>{prefs[k]=+i.value;savePrefs()};l.append(el('span','',t),i);d.append(l)}d.append(btn('カード一覧',catalog));showDialog(d)};function savePrefs(){localStorage.setItem('xenoPrefs',JSON.stringify(prefs));if(!prefs.bgm)stopMusic();else music();scheduleRender()}
window.addEventListener('resize',positionAll);

// v1.9: local solo mode; no room/database writes and no Firebase auth dependency for the match.
async function localAction(u,a){if(!solo||!state)return;const before=structuredClone(state);try{act(state,u,a,now());await publish()}catch(e){state=before;pending='';pendingReply=null;scheduleRender();error(e);planCPU()}}
function cpuCanAct(u){return !!(host&&connected&&state?.players?.[u]?.cpuLevel&&state.players[u].alive&&!state.pausedMs&&((state.phase==='duel'&&[state.turn,state.target].includes(u)&&!state.ack?.[u])||(state.actor===u&&state.phase!=='duel'&&['play','target','guess','pick','sage','shuffleAsk','reveal'].includes(state.phase))))}
function planCPU(){
 cancelCPUWorker();clearTimeout(cpuJob);cpuJob=null;const u=state?.order?.find(cpuCanAct);if(!u)return;
 const session=code,token=state.token,phase=state.phase,valid=()=>code===session&&state?.token===token&&cpuCanAct(u);
 const wait=phase==='reveal'||phase==='duel'?2600:phase==='play'?1800:phase==='pick'||phase==='shuffleAsk'?1900:1300;
 const useDelay=arr(state.events).some(e=>e.type==='use'&&e.id===latestPublishedUse)?(prefs.short?850:2200):0;const minWait=useDelay+(prefs.short?(['reveal','duel'].includes(phase)?1350:Math.min(wait,650)):wait);
 const standard=state.order.length===2&&state.players[u].cpuLevel!=='weak'&&['play','sage','guess','pick'].includes(phase);
 const startAt=performance.now();
 const execute=a=>{cpuJob=null;if(!valid())return;enqueue(async()=>{if(!valid())return;const before=structuredClone(state);try{act(state,u,a,now());await publish()}catch(e){state=before;restoreCPU();error(e);if(valid())planCPU()}})};
 const show=a=>{if(!valid())return;if(['pick','guess','target'].includes(a.type)){const c={token,kind:a.type==='pick'?'card':a.type,value:String(a.id??a.n??a.target)};cursors[u]=c;positionAll();scheduleRender();if(!solo)set(path(`cursor/${u}`),c).catch(console.warn);cpuJob=setTimeout(()=>execute(a),900)}else execute(a)};
 // Standard calculation overlaps the minimum animation delay instead of adding to it.
 cpuJob=setTimeout(()=>{cpuJob=null;if(!valid())return;cpuDecision(views(state),u,session,token,a=>{if(!a||!valid())return;cpuJob=setTimeout(()=>{cpuJob=null;show(a)},Math.max(0,minWait-(performance.now()-startAt)))})},standard?0:minWait);
}
async function startSolo(){if(code)return;if($('cpuLevel').value==='new1'&&!new1Ready){toast('NEW1の準備が完了していません。OLD3または弱を選択してください。');return;}const n=username()||'あなた';resetCPUBridge();solo=true;soloLevel=$('cpuLevel').value;me=LOCAL;connected=true;code='solo-'+uid();host=true;cpuMems={};motions={};cursors={};presence={[me]:true,[CPU]:true};$('connection').textContent='CPU対戦（ローカル）';$('roomCode').textContent='1人プレイ';$('copy').hidden=true;$('home').hidden=true;$('room').hidden=false;document.body.classList.add('solo-mode');$('seats').replaceChildren();state=lobby(me,n,opts());act(state,me,{type:'addCPU',level:soloLevel,id:CPU},now());act(state,me,{type:'start'},now());await publish()}
$('soloStart').onclick=startSolo;
// Leave the old CPU available even while the NEW1 binary is being deployed.
fetch(new URL('./cpu-new1.wasm',import.meta.url),{method:'HEAD',cache:'no-store'}).then(r=>{if(!r.ok)return;const type=r.headers.get('content-type')||'';if(type.includes('text/html'))return;new1Ready=true;const option=$('cpuLevel').querySelector('option[value="new1"]');if(option){option.disabled=false;option.textContent='NEW1：行動推測強化';}if(pub)scheduleRender();}).catch(console.warn);
$('cpuDebugRefresh').onclick=requestDebugRefresh;
