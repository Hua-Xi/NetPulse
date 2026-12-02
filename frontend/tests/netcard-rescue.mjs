import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

export async function checkRescueInputs(load) {
  const { APIPANotice } = await load("APIPANotice.tsx");
  const render169 = classification => renderToStaticMarkup(createElement(APIPANotice, {
    api: {}, admin:true, openTree:()=>{}, refresh:()=>{}, adapter:{name:"现场网卡",id:"selected",index:7,dhcp:true,ipv4:true,
      ipv4Evidence:[{ip:"169.254.250.250",prefix:16,classification}]}
  }));
  for (const manual of ["engineering", "manual"]) assert.equal(render169(manual),"");
  assert.match(render169("automatic"), /未收到路由器 DHCP 分配/);
  assert.match(render169("unknown"), /地址来源未获取/);
  assert.doesNotMatch(render169("unknown"), /系统自动生成/);
  const { rescueAddresses, rescueRoute } = await load("netcardRescue.ts");
  assert.deepEqual(rescueAddresses("192.168.1.250/24\n192.168.0.250/24"), [
    { ip: "192.168.1.250", prefix: 24 },
    { ip: "192.168.0.250", prefix: 24 },
  ]);
  for (const bad of [
    "1.2.3.4",
    "1.2.3.4/0",
    "1.2.3.300/24",
    "1.2.3.4/24 1.2.3.4/22",
  ])
    assert.throws(() => rescueAddresses(bad));
  assert.deepEqual(rescueRoute("10.1.2.0", "255.255.255.0", "10.1.0.1"), {
    destination: "10.1.2.0/24",
    nextHop: "10.1.0.1",
  });
  assert.equal(
    rescueRoute("10.1.2.3", "/32", "10.1.0.1").destination,
    "10.1.2.3/32",
  );
  for (const [net, mask] of [
    ["0.0.0.0", "0"],
    ["0.0.0.0", "0.0.0.0"],
    ["10.1.2.0", "255.0.255.0"],
    ["10.1.2.1", "24"],
  ])
    assert.throws(() => rescueRoute(net, mask, "10.1.0.1"));
}

export async function checkRescueControls(page, jump) {
  await jump("工程宝网卡管家");
  const panel = page.getByRole("region", { name: "本机网络急救台" });
  const button = (name) => panel.getByRole("button", { name, exact: true });
  const dialog = page.getByRole("dialog");
  const execute = dialog.getByRole("button", { name: "确认执行" });
  const calls = () => page.evaluate(() => window.rescueCalls || []);

  const profiles = page.getByRole("region", { name: "工程网卡档案" });
  await profiles.getByRole("button", { name: "169.254 应急直连" }).click();
  await dialog.getByText(/169.254.250.250\/16/).waitFor();
  await dialog.getByRole("button", { name: "取消" }).click();
  assert.equal(await page.evaluate(() => window.engineeringRequest), undefined);
  await profiles.getByRole("button", { name: "169.254 应急直连" }).click();
  await dialog.getByRole("button", { name: "确认切换" }).click();
  await profiles.getByText("已回读 169.254.250.250/16").waitFor();
  const request = await page.evaluate(() => window.engineeringRequest);
  assert.deepEqual([request[0], request[1], request[2].key, request[3]], [7, "test-adapter", "direct", true]);
  await profiles.getByText("编辑自定义客户档案", {exact:true}).click();
  await profiles.getByLabel("档案位", {exact:true}).selectOption("site-3");
  await profiles.getByLabel("档案名称").fill("现场三");
  await profiles.getByLabel(/主 IPv4 和辅助 IP/).fill("192.168.1.250/24\n192.168.0.250/24");
  await profiles.getByRole("button", { name: "保存到此档案位" }).click();
  await dialog.getByRole("button", { name: "确认保存" }).click();
  await profiles.getByRole("button", { name: "现场三" }).waitFor();

  await button("禁用网卡").click();
  await dialog.getByText(/远程桌面/).waitFor();
  assert.equal(await execute.isDisabled(), true);
  await dialog.getByRole("checkbox").check();
  assert.equal(await execute.isEnabled(), true);
  await dialog.getByRole("button", { name: "取消" }).click();
  assert.deepEqual(await calls(), []);

  await button("临时辅助 IP").click();
  await panel
    .getByLabel("辅助 IPv4 地址")
    .fill("192.168.2.250/24 192.168.3.250/24");
  await button("添加临时辅助 IP").click();
  assert.deepEqual(await calls(), []);
  await execute.click();
  await panel.getByText("已添加临时辅助 IPv4。").waitFor();
  assert.deepEqual(await calls(), [
    [
      {
        action: "aliasAdd",
        index: 7,
        id: "test-adapter",
        addresses: [
          { ip: "192.168.2.250", prefix: 24 },
          { ip: "192.168.3.250", prefix: 24 },
        ],
      },
      true,
    ],
  ]);

  await button("静态路由").click();
  await panel.getByLabel("目标网段").fill("0.0.0.0");
  await panel.getByLabel("掩码或前缀长度").fill("0.0.0.0");
  await panel.getByLabel("下一跳").fill("192.168.1.1");
  await button("添加静态路由").click();
  await panel.getByRole("alert").filter({ hasText: "默认路由" }).waitFor();
  assert.equal(await dialog.count(), 0);
  assert.equal(
    await panel.getByRole("button", { name: "删除路由" }).count(),
    1,
  );

  await button("Hosts 文件").click();
  await panel.getByRole("checkbox", { name: "启用映射 test.example" }).click();
  await execute.click();
  await panel.getByText("已注释 Hosts 条目。").waitFor();
  assert.deepEqual((await calls()).at(-1), [
    {
      action: "hostsToggle",
      index: 7,
      id: "test-adapter",
      revision: "before",
      line: 0,
      enabled: false,
    },
    true,
  ]);

  await button("网络与防火墙").click();
  assert.equal(await button("切为公用网络").isDisabled(), true);
  await button("放行 SNMP · UDP 161").click();
  await dialog.getByText(/本地子网/).waitFor();
  await execute.click();
  await panel.getByText("已放行 SNMP · UDP 161。").waitFor();
  assert.deepEqual((await calls()).at(-1), [
    {
      action: "firewallAdd",
      index: 7,
      id: "test-adapter",
      preset: "snmp",
    },
    true,
  ]);
}
