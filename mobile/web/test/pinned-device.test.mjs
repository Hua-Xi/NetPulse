import assert from "node:assert/strict";
import {test} from "node:test";
import {pinContext,activePin} from "../src/pinnedDevice.ts";

test("同 CIDR 换 USB 网卡、Android 链路或现场后禁止自动带入固定设备",()=>{
 const wifi={ip:"192.0.2.32",prefix:24,name:"wlan0",gateway:"192.0.2.1",networkId:"11",transport:"wifi"};
 const context=pinContext("station",wifi);
 const pin={context,adapter:wifi.name,device:{ip:"192.0.2.64",mac:"02:00:00:00:00:01",ipConflict:true},stale:false};
 assert.equal(activePin(pin,context),pin.device);
 for(const changed of [pinContext("other",wifi),pinContext("station",{...wifi,name:"eth0",transport:"ethernet"}),pinContext("station",{...wifi,networkId:"12"}),pinContext("station",undefined)]) assert.equal(activePin(pin,changed),undefined);
 assert.equal(activePin({...pin,stale:true},context),undefined);
});
