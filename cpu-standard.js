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
