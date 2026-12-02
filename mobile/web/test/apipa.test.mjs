// SPDX-License-Identifier: GPL-3.0-only
import test from "node:test";
import assert from "node:assert/strict";
import { localAddressStatus, interfaceScope, dhcpObservation } from "../src/apipaModel.ts";

test("169.254 地址的来源与用户核对绑定到当前网络、接口和站点", () => {
  const nic={name:"eth0",index:2,ip:"169.254.250.250",prefix:16,gateway:"",transport:"ethernet",networkId:"14"};
  assert.equal(localAddressStatus(nic,"unknown"),"unknown");
  assert.equal(localAddressStatus(nic,"manual"),"manual");
  assert.equal(localAddressStatus(nic,"automatic"),"automatic");
  assert.equal(localAddressStatus({...nic,dhcpServer:"192.0.2.1"},"automatic"),"unknown");
  assert.equal(localAddressStatus({...nic,dhcpServer:"169.254.1.1",leaseIP:nic.ip},"automatic"),"lease");
  for(const change of [{ip:"169.254.1.3"},{index:3},{networkId:"15"},{name:"wlan0"}]){
    assert.notEqual(interfaceScope(nic,"site"),interfaceScope({...nic,...change},"site"));
  }
  assert.notEqual(interfaceScope(nic,"site"),interfaceScope(nic,"site2"));
  for(const ip of ["169.254.1.999","::169.254.1.1","192.168.1.250"])assert.equal(localAddressStatus({...nic,ip},"automatic"),"other");
});
test("DHCP 未完成不能进入零 Offer 分支，完整观测可复核",()=>{
  assert.match(dhcpObservation({state:"unavailable",offers:[]}).evidence,/未完成/);
  assert.match(dhcpObservation({offers:[]}).evidence,/未完成/);
  assert.match(dhcpObservation({state:"complete",offers:[]}).evidence,/^本次未收到 DHCP Offer/);
  assert.equal(dhcpObservation({state:"complete",offers:[{server:"192.0.2.1"}]}).status,"green");
  assert.equal(dhcpObservation({state:"complete",offers:[{server:"192.0.2.1"},{server:"192.0.2.2"}]}).status,"red");
});
