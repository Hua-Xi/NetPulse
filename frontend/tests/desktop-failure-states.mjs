import assert from "node:assert/strict";

export async function checkDesktopFailureStates(page, jump) {
  await page.evaluate(() => {
    const original = window.go.main.App;
    window.desktopFaults = { tree: true, firstReport: true, createCount: 0, importAttempts: 0 };
    window.go.main.App = new Proxy(original, {
      get(target, key) {
        const faults = window.desktopFaults;
        if (key === "BranchTrees" && faults.tree) return async () => { throw Error("测试：本机核心未就绪"); };
        if (key === "HandoverView") return async () => {
          if (faults.report) throw Error("测试：读取交付失败");
          const report = await target.HandoverView("");
          if (!faults.firstReport) return { ...report, project: "刷新后的现场" };
          faults.firstReport = false;
          return new Promise(resolve => { faults.finishOld = () => resolve({ ...report, project: "过时的明细" }); });
        };
        if (key === "CreateProject") return async () => { faults.createCount++; };
        if (key === "ImportProject") return async () => {
          if (++faults.importAttempts === 1) throw Error("交接包版本、范围或格式无效");
          return "";
        };
        if (key === "Projects" && faults.createCount) return async () => { throw Error("测试：读取现场列表失败"); };
        return target[key];
      }
    });
    window.restoreDesktopBridge = () => { window.go.main.App = original; };
  });
  try {
    await jump("分支排障树");
    await page.getByText(/无法读取本机排障树.*本机核心未就绪/).waitFor();
    await page.evaluate(() => { window.desktopFaults.tree = false; });
    await page.getByRole("button", { name: "重新读取剧本" }).click();
    await page.getByLabel("选择排障树").getByRole("option", { name: "链路检查" }).waitFor({ state: "attached" });

    await jump("现场交付");
    const zip = page.getByRole("button",{name:"导出甲方交付包 ZIP"});
    const csv = page.getByRole("button",{name:"导出标签机 CSV"});
    await page.waitForFunction(() => typeof window.desktopFaults.finishOld === "function");
    assert.ok(await zip.isDisabled() && await csv.isDisabled(), "pending report may not be exported");
    await page.getByRole("button", { name: "刷新交付明细" }).click();
    await page.getByText("刷新后的现场 · 1 个资产点位", { exact: true }).waitFor();
    await page.evaluate(() => window.desktopFaults.finishOld());
    await page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))));
    assert.equal(await page.getByText("过时的明细", { exact: false }).count(), 0);
    assert.ok(await zip.isEnabled() && await csv.isEnabled());
    await page.getByLabel("IPAM 网段").fill("１９２。０。２。０／２４");
    assert.ok(await zip.isDisabled() && await csv.isDisabled(), "a changed scope requires a refresh");
    await page.evaluate(() => { window.desktopFaults.report = true; });
    await page.getByRole("button", { name: "刷新交付明细" }).click();
    await page.getByText(/读取现场交付明细失败.*读取交付失败/).waitFor();
    assert.equal(await page.getByRole("button", { name: "A4 资产二维码打印单" }).isDisabled(), true);
    assert.ok(await zip.isDisabled() && await csv.isDisabled(), "failed report may not be exported");

    await page.getByRole("button", { name: "现场管理" }).click();
    const siteDialog = page.getByRole("dialog", { name: "现场管理" });
    const currentSite = await page.getByLabel("当前现场", { exact: true }).inputValue();
    await siteDialog.getByRole("button", { name: "导入为新现场" }).click();
    await siteDialog.getByRole("alert").filter({ hasText: /导入现场失败.*交接包版本、范围或格式无效/ }).waitFor();
    await siteDialog.getByRole("button", { name: "导入为新现场" }).click();
    await siteDialog.getByRole("alert").waitFor({ state: "detached" });
    assert.equal(await page.getByLabel("当前现场", { exact: true }).inputValue(), currentSite);
    assert.equal(await page.evaluate(() => window.desktopFaults.importAttempts), 2);
    await page.getByRole("button", { name: "新建", exact: true }).click();
    await page.getByLabel("现场名称").fill("现场重读异常");
    await page.getByRole("button", { name: "保存", exact: true }).click();
    await page.getByText(/新现场已创建，但重新读取现场列表失败/).waitFor();
    assert.equal(await page.getByRole("dialog", { name: "新建现场" }).count(), 0);
    assert.equal(await page.evaluate(() => window.desktopFaults.createCount), 1);

    await jump("跨端直传");
    await page.getByRole("button", { name: "同步现场包与图纸", exact: true }).click();
    const instructions = page.getByText(/在 NetPulse 手机版打开「跨端直传」→「现场包与图纸同步」/);
    await instructions.waitFor();
    assert.match(await instructions.innerText(), /http:\/\/192\.0\.2\.1:1234.*testpin.*连接电脑/);
    await page.getByRole("button", { name: "局域网快传（传文字\/文件）", exact: true }).click();
  } finally {
    await page.evaluate(() => window.restoreDesktopBridge());
  }
}
