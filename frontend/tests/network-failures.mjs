import assert from "node:assert/strict";

export async function checkNetworkFailures(page, jump) {
  const fail = (method = "") => page.evaluate(key => { window.networkReadFailure = key; }, method);
  const button = name => page.getByRole("button", { name, exact: true });
  try {
    await jump("网络与业务分锅诊断");
    const target = page.getByLabel(/目标 IP、域名/);
    await target.fill("127.0.0.1");
    await button("开始分层诊断").click();
    await page.getByText("已收到服务端 503", { exact: true }).waitFor();
    await target.fill("192.0.2.22");
    assert.equal(await button("复制微信群聊简报").count(), 0);
    await fail("RunBlame");
    await button("开始分层诊断").click();
    await page.getByRole("alert").filter({ hasText: "测试读取失败 RunBlame" }).waitFor();

    await fail();
    await jump("Wi-Fi 信道雷达");
    assert.equal(await page.getByText("测试读取失败 RunBlame", { exact: true }).count(), 0);
    await button("扫描附近 Wi-Fi").click();
    await page.getByText("测试热点", { exact: true }).waitFor();
    await fail("WirelessScan");
    await button("扫描附近 Wi-Fi").click();
    await page.getByText("测试读取失败 WirelessScan", { exact: true }).waitFor();
    assert.equal(await page.getByText("测试热点", { exact: true }).count(), 0);
    assert.equal(await page.getByText("建议先试信道 6", { exact: true }).count(), 0);

    await fail();
    await jump("监听端口查进程");
    const port = page.getByLabel("本地监听端口");
    await button("检查入站规则").click();
    await page.getByText("规则对程序有限制", { exact: true }).waitFor();
    await port.fill("3456");
    assert.equal(await page.getByText("规则对程序有限制", { exact: true }).count(), 0);
    await button("检查入站规则").click();
    await page.getByText(/TCP \/ 3456/).waitFor();
    await fail("FirewallStatus");
    await button("检查入站规则").click();
    await page.getByText("测试读取失败 FirewallStatus", { exact: true }).waitFor();
    assert.equal(await page.getByText(/匹配的候选规则/).count(), 0);

    await fail();
    await jump("工程宝网卡管家");
    await page.getByText("管理员权限 · 可修改", { exact: true }).waitFor();
    await fail("NetcardInventory");
    await button("刷新网卡和路由").click();
    await page.getByRole("alert").filter({ hasText: "读取网卡失败" }).waitFor();
    assert.equal(await button("一键恢复办公网").count(), 0);
    await fail();
    await button("刷新网卡和路由").click();
    await page.getByText("管理员权限 · 可修改", { exact: true }).waitFor();

    await fail("LiveScanStatus");
    await jump("设备与端口扫描");
    const progressError = page.getByRole("alert").filter({ hasText: "暂时无法读取扫描进度" });
    await progressError.waitFor();
    await fail();
    await progressError.waitFor({ state: "hidden" });

    await page.evaluate(() => { window.networkHealthRunning = true; });
    await jump("首页总览");
    await button("停止体检").waitFor();
    await fail("QuickHealthProgress");
    await page.getByText("暂时无法读取体检进度", { exact: true }).waitFor();
    await page.evaluate(() => { window.networkHealthRunning = false; });
    await fail();
    await page.getByText("当前可以正常上网", { exact: true }).first().waitFor();
    assert.equal(await page.getByText("测试读取失败 QuickHealthProgress", { exact: true }).count(), 0);
  } finally {
    await page.evaluate(() => { window.networkHealthRunning = false; });
    await fail();
  }
}
