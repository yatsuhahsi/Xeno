// Boundary between the host engine and the isolated Go CPU.
// Only public data, CPU's own cards, and rank-only observed history cross it.
const arr=x=>Array.isArray(x)?x:Object.values(x||{});
export function standardRequest(pub,priv,u,trace,plan=0,deepLimit=-1){
 const o=arr(pub.order).find(x=>x!==u),p=pub.players[u],e=pub.players[o];
 const d=Array(11).fill(0);for(const x of Object.values(pub.players))for(const n of arr(x.discard))d[n]++;
 return {trace:structuredClone(arr(trace)),phase:pub.phase,left:pub.remaining,reserve:!!pub.reserve,guard:!!p.guard,enemyGuard:!!e.guard,enemySage:!!e.sage,face:!!pub.options.noble,revolution:!!pub.options.revolution,d,hand:arr(priv.hand).map(c=>c.n),choices:[...arr(priv.choices)],pair:pub.phase==='pick'&&[1,9].includes(pub.effect)?arr(e.hand).map(c=>c.n).sort((a,b)=>a-b):[],effect:pub.effect,plan,deepLimit};
}
export function standardAction(result,pub,priv,u){
 if(!result||result.error)return null;const t=pub.token;
 switch(pub.phase){
 case 'play':{const c=arr(priv.hand).find(c=>c.n===result.rank&&c.n!==10);return c?{type:'play',id:c.id,token:t}:null;}
 case 'sage':return Number.isInteger(result.index)&&result.index>=0&&result.index<arr(priv.choices).length?{type:'sage',index:result.index,token:t}:null;
 case 'guess':return Number.isInteger(result.rank)&&result.rank>=1&&result.rank<=10?{type:'guess',n:result.rank,token:t}:null;
 case 'pick':{const c=arr(pub.players[pub.target].hand).find(c=>c.n===result.rank);return c?{type:'pick',id:c.id,token:t}:null;}
 default:return null;
 }
}
export function trivialAction(pub,priv,u){const token=pub.token;switch(pub.phase){
 case 'target':{const target=arr(pub.order).find(v=>v!==u&&pub.players[v].alive);return target?{type:'target',target,token}:null;}
 case 'duel':case 'reveal':return {type:'ack',token};
 case 'shuffleAsk':return {type:'shuffleAnswer',yes:true,token};
 case 'pick':if(pub.effect===5){const h=arr(pub.players[pub.target].hand);const n=new Uint32Array(1);crypto.getRandomValues(n);return h.length?{type:'pick',id:h[n[0]%h.length].id,token}:null;}break;
 case 'play':if(arr(priv.hand).filter(c=>c.n!==10).length===1)return {type:'play',id:arr(priv.hand).find(c=>c.n!==10).id,token};break;
 }return null;}

// UI only: use the matching host snapshot, never alter the public view.
export function debugHostReady(enabled,host,pub,state,me){
 const order=arr(pub?.order);
 return !!(enabled&&host&&state&&pub&&order.length===2&&pub.players?.[me]&&!pub.players[me].cpuLevel&&order.some(u=>u!==me&&pub.players[u]?.cpuLevel)&&state.round===pub.round&&state.token===pub.token&&Number(state.revision||0)===Number(pub.revision||0));
}
export function debugCardRank(active,state,u,c){
 return active?(arr(state?.players?.[u]?.hand).find(x=>x.id===c.id)?.n??c.n):c.n;
}
export function debugSnapshotRequest(pub,priv,u,trace){
 return {...standardRequest(pub,priv,u,trace),phase:'debug',debugPhase:pub.phase,fast:true,budgetMS:100};
}

// Debug-only host snapshot. Unlike public card rendering, this is not ID- or
// revision-dependent. A stale public round may not reveal a different round.
export function debugHostPlayer(enabled,host,pub,state,me){
 const order=arr(pub?.order),local=arr(state?.order);
 if(!enabled||!host||!pub||!state||pub.phase==='lobby'||state.phase==='lobby'||order.length!==2||local.length!==2||state.round!==pub.round||!order.every(u=>local.includes(u))||!pub.players?.[me]||pub.players[me].cpuLevel||!state.players?.[me]||state.players[me].cpuLevel)return null;
 const u=order.find(x=>x!==me);
 return pub.players?.[u]?.cpuLevel&&state.players?.[u]?.cpuLevel?u:null;
}
export function debugHostRanks(enabled,host,pub,state,me){
 const u=debugHostPlayer(enabled,host,pub,state,me);
 return u===null?null:arr(state.players[u].hand).map(c=>c.n).filter(n=>Number.isInteger(n)&&n>=1&&n<=10).sort((a,b)=>a-b);
}
