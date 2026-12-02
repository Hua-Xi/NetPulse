import test from "node:test";
import assert from "node:assert/strict";
import {ambiguousIdentity, deviceKey, hasIPConflict, normalizedMAC} from "../src/deviceIdentity.ts";

test("同 IP 的设备以规范化 MAC 区分，冲突标记可传到下页", () => {
  const a = {ip:"192.168.0.8", mac:"02-AA-AB-00-00-01", serial:"Full A"};
  const copy = {...a, mac:"02aa.ab00.0001", serial:""};
  const b = {...a, mac:"00:00:11:22:33:44", serial:"Full B"};
  assert.equal(normalizedMAC(a.mac), "02:aa:ab:00:00:01");
  assert.equal(deviceKey(a), deviceKey(copy));
  assert.notEqual(deviceKey(a), deviceKey(b));
  assert.equal(hasIPConflict(a, [copy]), false);
  assert.equal(hasIPConflict(a, [a, b]), true);
  assert.equal(hasIPConflict({...b, ipConflict:true}, [b]), true);
  assert.equal(ambiguousIdentity(b, [a, b]), false);
  assert.equal(ambiguousIdentity(a, [{...a, serial:"wrong"}]), true);
  assert.equal(ambiguousIdentity({...a, identityAmbiguous:true}, []), true);
  assert.equal(ambiguousIdentity(a, [{...a, ip:"192.168.0.12", serial:""}]), true);
  assert.equal(ambiguousIdentity(a, [{...a, ip:"192.168.0.12"}]), false);
});

test("MAC 缺失或不可用时保留全序列号，避免误选", () => {
  const a = {ip:"192.168.0.8", mac:"", serial:"Full A-123456789"};
  const b = {...a, serial:"Full B-123456789"};
  assert.notEqual(deviceKey(a), deviceKey(b));
  assert.equal(ambiguousIdentity(a, [a]), true);
  assert.equal(hasIPConflict(a, [a, b]), true);
  for (const bad of ["00:00:00:00:00:00", "ff:ff:ff:ff:ff:ff", "01-02-03-04-05-06", "02x0011223344"])
    assert.equal(normalizedMAC(bad), "");
});
