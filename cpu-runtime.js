export const CPU_LIMIT_MS=15000, THINKING_MS=3000;
export function newTurnBudget(){return {key:'',used:0,plan:0,deepLimit:-1};}
export function budgetFor(b,key){if(b.key!==key){b.key=key;b.used=0;b.plan=0;b.deepLimit=-1;}return Math.max(0,CPU_LIMIT_MS-b.used);}
export function charge(b,ms){b.used+=Math.max(0,ms);}
export function debugAttempt(state,code){if(code!=='0806'){state.failures=0;return false;}if(++state.failures>=3){state.failures=0;state.enabled=!state.enabled;return true;}return false;}
export const reservedRoom=c=>c==='0806';
