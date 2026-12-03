let pending="";
export function setDropCode(code:string){pending=code}
export function consumeDropCode(){const result=pending;pending="";return result}
