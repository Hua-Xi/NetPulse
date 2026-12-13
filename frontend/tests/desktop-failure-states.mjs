import assert from "node:assert/strict";

export async function checkDesktopFailureStates(page, jump) {
  await page.evaluate(() => {
    const original = window.go.main.App;
    window.desktopFaults = { tree: true, firstReport: true, createCount: 0, importAttempts: 0 };
    window.go.main.App = new Proxy(original, {
      get(target, key) {
        const faults = window.desktopFaults;
        if (key === "SwitchDisconnect" && faults.disconnect) return async () => { throw Error("桥接中断"); };
        if (key === "LocalHosts") return async () => { throw Error("无法读取 Hosts 文件"); };
        if (key === "SaveIPAM") return async () => {
          if (!faults.allowSave) throw Error("写入中断");
          faults.writes = (faults.writes || 0) + 1;
        };
        if (key === "ReadIPAM" && faults.writes) return async () => { throw Error("保存后读取中断"); };
        if (key === faults.calculator) return async () => new Promise(resolve => {
          faults.resolve = () => {
            faults.resolve = undefined;
            resolve(faults.result);
          };
        });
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
    const action = name => page.getByRole("button", { name, exact: true });
    await jump("Hosts 速查");
    await page.getByText("无法读取 Hosts 文件", {exact:true}).waitFor();
    assert.equal(await page.getByText("0 条生效映射", {exact:true}).count(), 0);
    for (const [name, submit, method, before, after, output, result] of [
      ["CIDR 计算", "计算与拆分", "CalculateSubnet", "192.0.2.55/24", "", "256 个地址",
        {prefix:"192.0.2.0/24", last:"192.0.2.255", addresses:256, parts:["192.0.2.0/24"]}],
      ["MAC 互转", "转换格式", "FormatMAC", "02-00-00-00-00-01", "02-00", "0200-0000-0001",
        {standard:"02:00:00:00:00:01", huawei:"0200-0000-0001", cisco:"0200.0000.0001", plain:"020000000001"}],
      ["光纤与线缆体检", "计算光衰", "FiberCalculate", "-12", "-80", "本轮收光正常",
        {grade:"healthy",conclusion:"本轮收光正常",marginDB:8}]
    ]) {
      await page.evaluate(([calculator,result]) => { Object.assign(window.desktopFaults, {calculator,result}); },[method,result]);
      await jump(name);
      const input = page.locator("input:visible:not([type=checkbox])").first();
      const calculate = action(submit);
      const complete = () => page.evaluate(() => window.desktopFaults.resolve());
      const pending = () => page.waitForFunction(() => typeof window.desktopFaults.resolve === "function");
      await input.fill(before);
      await calculate.click();
      await pending();
      await complete();
      const old = page.getByText(output, {exact:false}).first();
      await old.waitFor();
      await calculate.click();
      await pending();
      await input.fill(after);
      await complete();
      await page.waitForFunction(label => [...document.querySelectorAll("button")].some(b => b.innerText === label && !b.disabled),submit);
      assert.equal(await old.count(),0,name + " 修改后不能显示旧结果");
    }
    await page.evaluate(() => { window.desktopFaults.calculator = ""; });
    await jump("IPAM 地址矩阵");
    const cells=page.locator(".ipam-grid button");
    await cells.first().waitFor();
    const scope=page.getByLabel("IPv4 /24 网段");
    await scope.fill("１９２。１６８。０。０／２４");
    assert.equal(await scope.inputValue(),"192.168.0.0/24");
    assert.equal(await cells.count(),0);
    await action("查看地址矩阵").click();
    await cells.last().click();
    await page.getByLabel("备注",{exact:true}).fill("会议室");
    await action("保存").click();
    await page.getByText(/地址记录未保存.*写入中断/).waitFor();
    assert.equal(await page.getByLabel("备注",{exact:true}).inputValue(),"会议室");
    await page.evaluate(() => { window.desktopFaults.allowSave=true; });
    await action("保存").click();
    await page.getByText(/地址记录已保存.*刷新失败/).waitFor();
    assert.equal(await cells.count(),0);
    assert.equal(await page.evaluate(()=>window.desktopFaults.writes),1);
    await jump("交换机终端");
    await page.evaluate(() => { window.desktopFaults.disconnect=true; });
    await jump("分支排障树");
    await page.getByText(/未能确认交换机会话已断开/).waitFor();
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

export async function checkHistoryFailures(page, jump) {
  await page.evaluate(() => {
    const row = {id:"history-1", kind:"ping", target:"192.0.2.71", state:"completed", startedAt:"2026-12-01T10:10:00Z"};
    window.historyFixture = {reads:0, row, rows:[row]};
  });
  const panel = page.locator(".history-panel");
  const refresh = () => page.getByRole("button",{name:"刷新",exact:true}).click();
  const flush = () => page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))));
  try {
    await jump("探测历史");
    await panel.getByText("192.0.2.71").waitFor();
    await page.evaluate(() => { window.historyFixture.failure = true; });
    await refresh();
    await panel.getByRole("alert").filter({hasText:/读取探测历史失败.*本地历史数据库不可用/}).waitFor();
    assert.doesNotMatch(await panel.innerText(), /暂无探测历史|192\.0\.2\.71|自动保存在本机/);
    assert.equal(await panel.locator(".count-chip").innerText(), "—");
    await page.evaluate(() => Object.assign(window.historyFixture, {failure:false,rows:[]}));
    await refresh();
    await panel.getByText("暂无探测历史").waitFor();
    assert.equal(await panel.locator(".count-chip").innerText(), "0");

    await page.evaluate(() => { window.historyFixture.block = true; });
    await refresh();
    await page.waitForFunction(() => typeof window.historyFixture.finish === "function");
    await panel.getByText("正在读取历史…").waitFor();
    await jump("CIDR 计算");
    await page.evaluate(() => { window.historyFixture.block = false; });
    await jump("探测历史");
    await panel.getByText("暂无探测历史").waitFor();
    await page.evaluate(() => window.historyFixture.finish());
    await flush();
    assert.equal(await panel.getByText("192.0.2.71").count(),0, "旧列表不能覆盖新读取的空列表");

    await page.evaluate(() => { window.historyFixture.rows = [window.historyFixture.row]; });
    await refresh();
    await panel.getByRole("button", {name:"查看 →",exact:true}).click();
    await page.waitForFunction(() => typeof window.historyFixture.finishDetails === "function");
    await jump("CIDR 计算");
    await page.evaluate(() => window.historyFixture.finishDetails());
    await flush();
    assert.ok(await page.getByRole("heading",{name:"CIDR 计算",exact:true}).first().isVisible(), "迟到的详情不能改变当前工具");
  } finally {
    await page.evaluate(() => { delete window.historyFixture; });
  }
}

export async function checkInventoryFailures(page, jump) {
  await page.evaluate(() => {
    const seen = "2026-12-01T10:10:00Z";
    const row = {key:"gate", name:"测试入口", area:"南门", tags:"", trusted:false, seen, last:{address:"192.0.2.31", mac:"", vendor:"",name:"", kind:""}};
    window.inventoryFixture = {row, logFailure:true, writes:0, scans:[{id:"b", source:"首次核对", time:seen, hosts:1}]};
  });
  const action = name => page.getByRole("button",{name,exact:true});
  try {
    await jump("资产台账");
    await page.getByText(/巡检日志未能读取.*本次巡检日志读取中断/).waitFor();
    assert.equal(await page.getByText("尚无巡检记录。").count(),0);
    await page.getByText("测试入口 南门").waitFor();
    await page.getByText("早前的差异").first().waitFor();
    await page.getByPlaceholder("地址、备注、分组或标签").fill("其他地点");
    await page.getByText(/未找到符合筛选条件/).waitFor();
    await page.getByPlaceholder("地址、备注、分组或标签").fill("");
    await page.evaluate(() => {
      window.inventoryFixture.logFailure = false;
      window.inventoryFixture.diffFailure = true;
      window.inventoryFixture.scans[0].source = "第二轮核对";
    });
    await action("刷新台账与日志").click();
    await page.getByText(/扫描差异暂时无法读取.*对照记录读取中断/).waitFor();
    await page.getByText("尚无巡检记录。").waitFor();
    assert.equal(await page.getByText("早前的差异").count(),0);
    assert.ok(await page.locator("option",{hasText:"第二轮核对"}).count()>0);
    await page.getByRole("row").filter({hasText:"测试入口"}).getByRole("button",{name:"编辑",exact:true}).click();
    await page.getByLabel("备注名",{exact:true}).fill("入口重命名");
    await action("保存资产").click();
    await page.getByText(/更改已保存，但部分记录未能重新读取/).waitFor();
    await page.getByText(/资产台账未能读取.*本机数据库暂时不可用/).waitFor();
    assert.equal(await page.getByText(/从扫描结果或工程宝发现结果归档后/).count(),0);
    assert.equal(await page.getByText("测试入口 南门").count(),0);
    await page.evaluate(() => { window.inventoryFixture.assetFailure = false; window.inventoryFixture.diffFailure = false; });
    await action("刷新台账与日志").click();
    await page.getByText("入口重命名 南门").waitFor();
    assert.equal(await page.evaluate(() => window.inventoryFixture.writes), 1);
  } finally {
    await page.evaluate(() => { delete window.inventoryFixture; });
  }
}
