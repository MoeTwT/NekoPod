import { readFileSync } from "node:fs";
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
if (!process.env.CHROMIUM)
  throw Error("Set CHROMIUM to the Chromium executable");
const version = readFileSync(new URL("../VERSION", import.meta.url), "utf8")
  .trim()
  .split("-")[0];
const path = "/volume1/Apps/demo",
  yaml =
    'services:\n  demo:\n    image: example/demo\n    container_name: test-player\n    volumes: ["./data:/data"]\n';
const id = "a".repeat(64),
  img = "b".repeat(64),
  m = { Source: path + "/data", Target: "/data", Writable: true };
const Containers = [
  {
    Id: id,
    ImageID: img,
    Names: ["test-player"],
    Image: "docker.io/example/demo:latest",
    State: "running",
    Status: "Up",
    Networks: ["nekopod"],
  },
  {
    Id: "c".repeat(64),
    ImageID: "d".repeat(64),
    Names: ["other"],
    Image: "other",
    State: "exited",
  },
];
const status = {
  Info: {
    Host: { Security: {}, MemTotal: 65536, Arch: "x86_64" },
    Store: {},
    Version: { Version: "5.8.11" },
  },
  Compose: true,
  Rebuild: true,
  TransparentProxy: true,
  RuntimeProxy: true,
  FolderBrowser: true,
  ProjectDirectory: true,
  ShareMounts: true,
  ContainerDetails: true,
  ImagePorts: true,
  RegistrySearch: true,
  ProxyProfiles: true,
  Limits: { CPUs: "0-1" },
  Containers,
  Images: [
    {
      Id: img,
      Names: ["docker.io/example/demo:latest"],
      Containers: 1,
      Size: 65536,
    },
  ],
  Networks: [],
  Volumes: [],
  Pods: [],
};
let searches = 0,
  checks = [],
  errors = [];
const firstTagPage = Promise.withResolvers();
const digest = "sha256:" + "f".repeat(64);
const task = (Stage, ...Logs) => ({
  Stage,
  Logs,
  Started: Math.floor(Date.now() / 1000) - 12,
  Updated: Math.floor(Date.now() / 1000),
});
const mock = {
  status,
  activity: Containers,
  "project-list": { Projects: [], Last: null },
  "share-list": [{ Path: "/volume1/Audio", Writable: false }],
  "folder-choices": [],
  "folder-grant": true,
  "project-import": yaml,
  "project-validate": [
    { Name: "demo", Image: "docker.io/example/demo:latest", Shares: [m] },
  ],
  "proxy-list": { Profiles: [], Rules: [] },
  "container-details": {
    StartedAt: "",
    Restart: "unless-stopped",
    Mounts: [m],
  },
  "registry-search": {
    Repositories: [
      { Name: "example/demo", Stars: 1, Pulls: 2 },
      { Name: "example/demo-web", Stars: 3, Pulls: 4 },
    ],
  },
  "registry-tags": {
    Tags: [{ Name: "v1", Platforms: ["arm64/v8"] }],
    More: true,
  },
  "image-ports": ["80/tcp", "53/udp"],
  "image-pull-status": {},
  "image-transfer-status": {},
  list: [],
};
(async () => {
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM,
    headless: true,
    args: ["--disable-background-networking", "--no-proxy-server"],
  });
  const p = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  p.setDefaultTimeout(8000);
  p.on("pageerror", (e) => errors.push(e.message));
  await p.route("**/*", async (r) => {
    const q = r.request(),
      u = new URL(q.url());
    if (u.hostname !== "nekopod.test") return r.abort();
    if (u.pathname === "/api.cgi") {
      const b = q.postDataJSON(),
        a = b.Action;
      checks.push(b);
      if (a === "folder-list") {
        const paths =
          b.Target === ""
            ? ["/volume1/Apps"]
            : b.Target === "/volume1/Apps"
              ? [path, "/volume1/Apps/other"]
              : [];
        return r.fulfill({
          json: {
            Paths: paths.filter((v) => v.includes(b.Filter)),
            CanGrant: b.Target === path,
            CanWrite: b.Target === path,
          },
        });
      }
      if (a === "folder-grant") {
        assert.equal(u.search, "?view=folders");
        assert.equal(b.Target, path);
        assert.equal(b.Confirm, path);
        assert.equal(b.Writable, true);
        mock["folder-choices"] = [
          {
            Path: path,
            ProjectOnly: true,
            Writable: true,
            ComposeFiles: ["compose.yaml"],
          },
        ];
      }
      if (a === "project-save") {
        mock["project-list"].Projects = [mock[a]];
        mock["project-get"] = { ...mock[a], Draft: b.Files };
      }
      if (a === "project-deploy") mock["project-list"].Last = mock[a];
      if (a === "project-delete")
        mock["project-list"] = {
          Projects: [],
          Last: { ...mock[a], Done: true },
        };
      if (a === "network-connect" || a === "network-disconnect") {
        for (const m of mock["network-members"])
          if (b.Targets.includes(m.Id)) m.Connected = a === "network-connect";
        return r.fulfill({ json: { Changed: b.Targets.length } });
      }
      if (a === "image-pull" || a === "image-pull-retry")
        mock[
          status.RegistryPush ? "image-transfer-status" : "image-pull-status"
        ] = mock[a];
      if (a === "image-transfer-cancel") {
        mock[a] = {
          ...mock["image-transfer-status"],
          Done: true,
          Canceled: true,
        };
        mock["image-transfer-status"] = mock[a];
      }
      if (a === "registry-search" && !searches++)
        return r.fulfill({ status: 502, json: { error: "test unavailable" } });
      if (a === "registry-tags") {
        if (b.Target === "example/demo")
          return r.fulfill({
            status: 502,
            json: { error: "tags unavailable" },
          });
        if (b.Page === 2)
          return r.fulfill({
            json: {
              Tags: [
                {
                  Name: "stable",
                  Platforms: ["amd64", "arm64/v8"],
                  Digest: digest,
                },
              ],
            },
          });
        await firstTagPage.promise;
      }
      if (!(a in mock)) errors.push("Unexpected action: " + a);
      return r.fulfill({ json: mock[a] || {} });
    }
    if (!/^\/(assets\/[\w.-]+|index.html)$/.test(u.pathname)) return r.abort();
    return r.fulfill({
      path: fileURLToPath(new URL("./dist" + u.pathname, import.meta.url)),
    });
  });
  const click = (name) => p.getByRole("button", { name, exact: true }).click(),
    open = () => p.goto("https://nekopod.test/index.html");
  const bar = p.getByRole("progressbar", { name: "任务进度" }),
    transfer = p.locator(".image-table tbody.transfer"),
    transferBar = transfer.getByRole("progressbar", { name: "任务进度" }),
    transferLogs = transfer.getByRole("button", { name: "任务日志" }),
    log = p.locator(".task-log"),
    imageName = p.getByLabel("完整镜像地址"),
    pullDialog = p.getByRole("dialog", { name: "拉取镜像" }),
    startPull = () =>
      pullDialog.getByRole("button", { name: "拉取镜像", exact: true }).click();
  const noOverflow = async (selector) => {
    const overflow = await p
      .locator(selector)
      .evaluateAll((els) =>
        els
          .filter((el) => el.clientWidth && el.scrollWidth > el.clientWidth + 2)
          .map((el) => el.className),
      );
    assert.deepEqual(overflow, [], selector + " " + p.viewportSize().width);
  };
  try {
    for (const [colorScheme, width, height] of [
      ["dark", 1280, 780],
      ["light", 780, 570],
      ["dark", 560, 520],
    ]) {
      await p.emulateMedia({ colorScheme });
      await p.setViewportSize({ width, height });
      await open();
      await p.getByRole("button", { name: "查看容器" }).waitFor();
      assert.equal(await p.locator("main table").count(), 0);
      assert.equal(
        await p.getByRole("button", { name: "创建容器" }).count(),
        0,
      );
      await p.locator(".security-note").waitFor();
      assert.equal(
        await p.getByText("v" + version + " · 预览版", { exact: true }).count(),
        1,
      );
      await click("查看容器");
      await p.getByTitle("容器详情").first().waitFor();
      assert.equal(await p.getByText("已暂停", { exact: true }).count(), 0);
      await click("概览");
      await click("查看本地镜像");
      await p.locator(".image-table").waitFor();
      for (const name of [
        "概览",
        "容器",
        "Pod",
        "网络",
        "存储卷",
        "AI 管理",
        "镜像",
        "镜像仓库",
        "项目",
      ]) {
        await click(name);
        await p.evaluate(
          () =>
            new Promise((resolve) => requestAnimationFrame(() => resolve())),
        );
        await noOverflow("main,body,header,.tools,.shell");
      }
    }
    await p.setViewportSize({ width: 1280, height: 800 });
    console.log("navigation and layout OK");
    status.FolderBrowser = false;
    status.ProjectDirectory = false;
    await open();
    await click("项目");
    await click("新建项目");
    assert.equal(await p.locator("#project-directory").isDisabled(), true);
    await p.locator("#project-name").fill("saved");
    status.FolderBrowser = true;
    status.ProjectDirectory = true;
    await click("重新检测");
    await p
      .getByRole("button", { name: "重新检测" })
      .waitFor({ state: "hidden" });
    assert.equal(await p.locator("#project-name").inputValue(), "saved");
    await p.locator("#project-name").fill("");
    const browse = () => p.locator("#project-directory").click();
    await browse();
    await p.getByTitle("/volume1/Apps", { exact: true }).click();
    await p.getByLabel("搜索当前目录").fill("demo");
    await p.getByTitle(path, { exact: true }).click();
    await p.getByLabel("只读", { exact: true }).waitFor();
    assert.ok(await p.getByLabel("只读", { exact: true }).isChecked());
    await click("取消");
    assert.equal(checks.filter((b) => b.Action === "folder-grant").length, 0);
    await browse();
    await p.getByTitle("/volume1/Apps", { exact: true }).click();
    await p.getByTitle(path, { exact: true }).click();
    await p.getByLabel("读写", { exact: true }).check();
    await click("选择此目录");
    await p.locator(".resolved").waitFor();
    assert.ok(
      (await p.locator(".resolved").innerText()).includes(path + "/data"),
    );
    await click("读取到编辑器");
    await p
      .locator(".cm-content")
      .getByText("test-player", { exact: false })
      .first()
      .waitFor();
    assert.equal(await p.locator("#project-name").inputValue(), "demo");
    await click("读取到编辑器");
    await click("取消");
    assert.equal(checks.filter((b) => b.Action === "project-import").length, 1);
    await p.locator("details.runtime summary").click();
    await click("自定义地址");
    await click("透明代理");
    await p.getByRole("button", { name: "透明代理", pressed: true }).waitFor();
    await p
      .getByPlaceholder("http://192.0.2.1:7890")
      .fill("http://192.0.2.1:7890");
    await click("校验配置");
    await p.getByText("校验通过", { exact: false }).first().waitFor();
    const f = checks.find((b) => b.Action === "project-validate").Files;
    assert.equal(f.Directory, path);
    assert.equal(f.YAML, yaml);
    assert.equal(f.RuntimeProxy.Transparent, true);
    assert.ok(
      (await p.locator(".review").innerText()).includes(path + "/data"),
    );
    console.log("import, confirmation, path and proxy OK");
    mock["project-save"] = {
      Name: "demo",
      Owner: "app",
      Revision: "revision-1",
      Directory: path,
    };
    mock["project-deploy"] = {
      ID: "deploy-1",
      Name: "demo",
      Action: "project-deploy",
      Done: false,
      Progress: {
        ...task("拉取镜像", "准备服务 demo"),
        Current: 1,
        Total: 4,
        Unit: "steps",
      },
    };
    const deploy = p.getByRole("button", { name: "确认部署", exact: true });
    assert.ok(await deploy.isDisabled());
    await p.getByLabel("允许服务修改或删除读写目录中的文件").check();
    await deploy.click();
    await bar.waitFor();
    assert.equal(await bar.evaluate((el) => el.position), 0.25);
    await log.filter({ hasText: "准备服务 demo" }).waitFor();
    assert.equal(
      checks.find((b) => b.Action === "project-deploy").Revision,
      "revision-1",
    );
    mock["project-list"].Last = {
      ...mock["project-deploy"],
      Done: true,
      Error: "示例服务端口冲突",
    };
    await p.getByText("示例服务端口冲突", { exact: false }).first().waitFor();
    await click("检查配置");
    assert.equal(await p.locator("#project-name").inputValue(), "demo");
    assert.equal(checks.filter((b) => b.Action === "project-deploy").length, 1);
    console.log("Compose progress, write confirmation and failure recovery OK");
    status.TaskHistory = true;
    status.ProjectStats = true;
    mock["project-stats"] = [
      { Id: id, CPU: "2.50%", Memory: "38MB", Network: "7MB / 15MB" },
    ];
    Containers[0].Owner = "app";
    mock["project-list"] = {
      Projects: [{ ...mock["project-save"], Deployed: true }],
      Last: null,
    };
    mock.stats = JSON.stringify([{ cpu_percent: "7.25%", mem_percent: "3%" }]);
    mock.logs = "2027-01-01T10:00:00Z demo-ready\ndemo-end";
    const tab = (name) => p.getByRole("tab", { name, exact: true });
    await open();
    await click("项目");
    await p.getByText("demo", { exact: true }).click();
    await tab("YAML 配置").waitFor();
    await p.getByText("2.50%", { exact: true }).waitFor();
    assert.equal(
      checks.findLast((b) => b.Action === "project-stats").Target,
      "app",
    );
    assert.equal(await p.locator("main").getByTitle("日志").count(), 0);
    await click("test-player");
    await tab("常规").waitFor();
    await tab("统计数据").click();
    await p.getByText("7.25%", { exact: true }).waitFor();
    const charts = p.locator('[role="img"] svg');
    await charts.nth(1).waitFor();
    for (const chart of await charts.all()) {
      const box = await chart.boundingBox();
      assert.ok(
        box && box.height >= 150 && box.width >= 250,
        "chart should fill its panel",
      );
    }
    await tab("日志").click();
    await p.getByText("demo-ready").waitFor();
    await p.getByLabel("搜索日志").fill("ready");
    assert.equal(await p.getByText("demo-end").count(), 0);
    for (const a of ["stats", "logs"])
      assert.equal(checks.findLast((b) => b.Action === a).Target, id);
    await p.getByTitle("关闭详情").click();
    await click("操作");
    await click("删除项目");
    mock["project-delete"] = {
      ID: "delete-1",
      Name: "demo",
      Action: "project-delete",
      Done: false,
      Progress: task("清除容器", "清除示例服务"),
    };
    await p.getByLabel(/输入项目名/).fill("demo");
    await click("确认删除项目");
    await p.getByText("暂无 Compose 项目").waitFor();
    assert.equal(await p.locator(".task-progress").count(), 0);
    mock["task-history"] = [
      {
        ...mock["project-delete"],
        Target: "demo",
        State: "success",
        Time: 1800000000,
      },
    ];
    await click("日志");
    await click("删除项目");
    await p.getByText("清除示例服务").waitFor();
    await click("项目");
    await p.getByText("暂无 Compose 项目").waitFor();
    assert.equal(await p.locator(".task-progress").count(), 0);
    delete Containers[0].Owner;
    console.log(
      "project navigation, container stats/logs and deletion history OK",
    );

    status.NetworkManagement = true;
    const bridge = {
      Name: "demo-net",
      Driver: "bridge",
      Id: "e".repeat(64),
      Editable: true,
    };
    const targets = Containers.map((c) => c.Id);
    const blocked = { Id: "f".repeat(64), Names: ["protected"] };
    Containers.push(blocked);
    mock["network-members"] = [
      ...targets.map((Id) => ({ Id, Connected: false })),
      { Id: blocked.Id, Connected: false, Reason: "Pod 共享网络" },
    ];
    mock["network-create"] = true;
    await open();
    await click("网络");
    await click("创建网络");
    const net = p.getByRole("dialog", { name: "创建网络" });
    await net.getByLabel("名称", { exact: true }).fill(bridge.Name);
    await net.getByLabel("启用 IPv6").check();
    await net.getByLabel("IPv6 子网").fill("fd00:1234::/64");
    status.Networks = [bridge];
    await net.getByRole("button", { name: "创建网络" }).click();
    await click("管理容器");
    const request = checks.findLast((b) => b.Action === "network-create");
    assert.equal(request.IPv6, true);
    assert.equal(request.IPv6Subnet, "fd00:1234::/64");
    assert.equal(request.Network, "");
    const members = p.getByRole("dialog", { name: "管理网络容器" });
    assert.ok(await members.getByLabel("protected").isDisabled());
    for (const disconnect of [false, true]) {
      if (disconnect) await click("断开连接");
      for (const name of ["test-player", "other"])
        await members.getByLabel(name, { exact: true }).check();
      await click(disconnect ? "断开网络" : "加入网络");
      await members
        .getByText(disconnect ? "已断开 2 个容器" : "已加入 2 个容器")
        .waitFor();
      const Action = disconnect ? "network-disconnect" : "network-connect";
      assert.deepEqual(
        checks.findLast((b) => b.Action === Action),
        {
          Action,
          Target: bridge.Name,
          Revision: bridge.Id,
          Targets: targets,
        },
      );
    }
    Containers.pop();
    status.Networks = [];
    console.log("dual-stack bridge, protected member and batch networking OK");
    await open();
    await click("镜像");
    await click("1 个容器");
    await p.getByTitle("容器详情").first().waitFor();
    assert.equal(await p.getByTitle("容器详情").count(), 1);
    await p.getByTitle("容器详情").click();
    await p.getByText("unless-stopped").waitFor();
    await p.getByTitle("关闭详情").click();
    assert.equal(await p.getByRole("button", { name: "已暂停" }).count(), 0);
    console.log("image filter, details OK");
    await click("镜像");
    const browseCatalog = async () => {
      await click("镜像仓库");
      await p.getByLabel("搜索镜像仓库").fill("demo");
      await click("搜索");
    };
    const repos = p.locator(".catalog .repo-item"),
      download = p.locator(".catalog .download"),
      tags = p.getByRole("dialog", { name: "选择标签" }),
      tag = tags.getByRole("combobox", { name: "镜像标签" }),
      confirm = tags.getByRole("button", { name: "下载", exact: true }),
      pulls = () => checks.filter((b) => b.Action === "image-pull"),
      tagRequests = () => checks.filter((b) => b.Action === "registry-tags"),
      localRow = (name) =>
        p.locator(".image-table tr").filter({ hasText: name });
    const downloadTag = async (name) => {
      const before = pulls().length;
      mock["image-pull"] = { ID: name, Image: name, Done: true };
      status.Images.push({
        Id: "e".repeat(64),
        Names: [name],
        Size: 1024,
        Containers: 0,
      });
      await confirm.click();
      await tags.waitFor({ state: "hidden" });
      await localRow(name).getByTitle("创建容器").waitFor();
      assert.equal(pulls().length, before + 1);
      assert.equal(pulls().at(-1).Image, name);
      assert.equal(await pullDialog.count(), 0);
      assert.equal(await transfer.count(), 0);
      assert.equal(await p.getByText("拉取完成").count(), 0);
      status.Images.pop();
    };
    await browseCatalog();
    await click("检查代理");
    await p.locator(".catalog .route-settings").waitFor();
    await click("收起");
    await click("重试");
    await repos.nth(1).waitFor();
    assert.equal(
      await p
        .locator(".catalog .query")
        .getByRole("button", { name: /自动匹配|仓库连接/ })
        .count(),
      0,
    );
    assert.equal(await download.count(), 1);
    assert.ok(await download.isDisabled());
    await repos.first().click();
    await repos.nth(1).click();
    assert.equal(await repos.first().getAttribute("aria-pressed"), "false");
    assert.equal(await repos.nth(1).getAttribute("aria-pressed"), "true");
    await download.click();
    assert.equal(await tag.inputValue(), "latest");
    await downloadTag("docker.io/example/demo-web:latest");
    assert.equal(pulls().at(-1).Proxy, "");
    assert.equal(tagRequests().length, 0);

    await browseCatalog();
    await repos.nth(1).dblclick();
    await tag.fill("custom");
    assert.equal(tagRequests().length, 0);
    assert.ok(await confirm.isEnabled());
    await tag.fill("latest");
    await tags.getByRole("button", { name: "展开标签" }).click();
    try {
      await tags.getByRole("status").waitFor();
      assert.ok(await confirm.isDisabled());
    } finally {
      firstTagPage.resolve();
    }
    await tags.getByText("默认值").waitFor();
    assert.equal(
      await tags.getByRole("option").first().getAttribute("aria-label"),
      "latest",
    );
    await tags.getByRole("option", { name: "v1" }).click();
    assert.ok(await confirm.isDisabled());
    assert.match(await tags.innerText(), /不支持|不兼容|amd64|x86_64/);
    await tag.click();
    await tags.getByText("加载更多标签").click();
    await tags.getByRole("option", { name: /stable/ }).click();
    assert.equal(await tag.inputValue(), "stable");
    assert.ok(await confirm.isEnabled());
    assert.doesNotMatch(await tags.innerText(), /amd64|arm64|按摘要/);
    assert.deepEqual(
      tagRequests().map((b) => b.Page),
      [1, 2],
    );
    assert.equal(tagRequests().at(-1).Target, "example/demo-web");
    await tags.getByRole("checkbox", { name: /sha-?256/i }).check();
    await downloadTag("docker.io/example/demo-web@" + digest);
    await p.setViewportSize({ width: 560, height: 520 });
    await browseCatalog();
    await repos.first().dblclick();
    await tag.click();
    await tags.getByText(/无法读取标签/).waitFor();
    await tag.fill("v2:bad");
    assert.ok(await confirm.isDisabled());
    await tag.fill("v2");
    await noOverflow("main,.catalog,dialog");
    await downloadTag("docker.io/example/demo:v2");
    assert.equal(checks.filter((b) => b.Action === "pull").length, 0);
    console.log(
      "registry retry, shared download, tag selection and manual fallback OK",
    );

    status.RegistryAuth = status.PrivateCatalog = true;
    mock["registry-accounts"] = { Hosts: [], Revision: "r0" };
    await open();
    await click("镜像");
    await click("仓库设置");
    const settings = p.getByRole("dialog", { name: "仓库设置" });
    const hub = settings.locator(".site").filter({ hasText: "Docker Hub" });
    const quay = settings.locator(".site").filter({ hasText: "Quay.io" });
    await settings.getByText("匿名").first().waitFor();
    assert.equal(await settings.getByText("匿名").count(), 2);
    await hub.getByRole("button", { name: "登录" }).click();
    assert.equal(await p.getByLabel("仓库地址").inputValue(), "docker.io");
    await click("返回列表");
    await quay.getByRole("button", { name: "选用" }).click();
    await p
      .locator(".sources .trigger")
      .filter({ hasText: "Quay.io" })
      .waitFor();
    assert.ok(!checks.some((b) => b.Action === "registry-catalog"));
    mock["registry-accounts"] = {
      Hosts: ["docker.io", "registry.example"],
      Revision: "r1",
    };
    await click("仓库设置");
    await settings.getByText("私有仓库").waitFor();
    assert.equal(await hub.count(), 1);
    assert.equal(await settings.getByText("已登录").count(), 2);
    await click("关闭仓库设置");
    status.RegistryAuth = status.PrivateCatalog = false;
    console.log("built-in registry selection, login and duplicate handling OK");

    const reference = "docker.io/example/player:latest";
    const pull = async (ID, message) => {
      mock["image-pull"] = {
        ID,
        Image: reference,
        Done: false,
        Progress: task("连接仓库", message),
      };
      if (ID === "pull-1") await startPull();
      else await click("重新拉取");
      await transferLogs.waitFor();
      assert.equal(await transferLogs.getAttribute("aria-expanded"), "false");
      await transferLogs.click();
      await transfer.getByText(message, { exact: false }).first().waitFor();
      const request = checks.findLast((b) => b.Action === "image-pull");
      assert.equal(request.Image, reference);
      assert.equal(request.Proxy, "@direct");
    };
    status.Images = [];
    status.RegistryPush = true;
    await open();
    await click("镜像");
    await p
      .locator("main > header")
      .getByRole("button", { name: "拉取镜像", exact: true })
      .click();
    await imageName.fill("alpine");
    await pullDialog
      .getByText("docker.io/library/alpine:latest", { exact: false })
      .first()
      .waitFor();
    await imageName.fill("example/player:latest");
    await pullDialog.getByText(reference, { exact: false }).first().waitFor();
    await click("拉取方式");
    await p.getByRole("option", { name: "仅本次直连" }).click();
    await pull("pull-1", "已连接仓库");
    assert.equal(await transferBar.getAttribute("value"), null);
    assert.equal(
      await p.getByText("暂无镜像", { exact: true }).isVisible(),
      false,
    );
    await transferLogs.click();
    assert.equal(await transferLogs.getAttribute("aria-expanded"), "false");
    mock["image-transfer-status"].Progress = {
      ...task("下载镜像层", "已连接仓库", "下载镜像层 " + "a".repeat(64)),
      Unit: "bytes",
      Current: 1048576,
      Total: 4194304,
    };
    await transfer
      .getByText(/25\s*%/)
      .first()
      .waitFor();
    assert.equal(await transferBar.evaluate((el) => el.position), 0.25);
    await transfer.getByText(/当前层/).waitFor();
    Object.assign(mock["image-transfer-status"].Progress, {
      MeasuredLayers: 3,
      Layers: [
        { Layer: "a".repeat(12), Current: 1048576, Total: 4194304 },
        { Layer: "b".repeat(12), Current: 1048576, Total: 1048576, Done: true },
        { Layer: "c".repeat(12), Current: 1048576, Total: 1048576, Done: true },
        {
          Layer: "d".repeat(12),
          Current: 0,
          Total: 0,
          Done: true,
          Cached: true,
        },
      ],
      Current: 3145728,
      Total: 6291456,
    });
    await transfer.getByText(/已知 3 层/).waitFor();
    await transfer.getByText("50%", { exact: true }).waitFor();
    assert.equal(await transferBar.evaluate((el) => el.position), 0.5);
    assert.equal(await transferLogs.getAttribute("aria-expanded"), "false");
    await transferLogs.click();
    await transfer.getByText(/下载镜像层 a+/).waitFor();
    const layerBar = transfer.getByRole("progressbar", {
      name: "镜像层 aaaaaaaaaaaa",
    });
    assert.equal(await layerBar.evaluate((el) => el.position), 0.25);
    assert.equal(await transfer.locator(".layers li").count(), 4);
    await transfer.getByText("已复用").waitFor();
    assert.equal(
      await transfer
        .locator(".task-log")
        .evaluate((el) => getComputedStyle(el).textAlign),
      "left",
    );
    await noOverflow("main,.image-table,.transfer,.task-log");
    await click("取消拉取");
    await transfer.getByText("已取消拉取", { exact: false }).first().waitFor();
    assert.equal(
      checks.find((b) => b.Action === "image-transfer-cancel").Job,
      "pull-1",
    );
    assert.equal(await layerBar.evaluate((el) => el.position), 0.25);
    assert.equal(pulls().filter((b) => b.Image === reference).length, 1);
    await pull("pull-2", "重新连接");
    assert.equal(await pullDialog.count(), 0);
    assert.equal(pulls().filter((b) => b.Image === reference).length, 2);
    // A refreshed page uses the helper's original task, never a fresh default route.
    status.ImageRetry = true;
    mock["image-transfer-status"] = {
      ...mock["image-transfer-status"],
      Done: true,
      Error: "拉取超时",
    };
    mock["image-pull-retry"] = {
      ID: "pull-3",
      Image: reference,
      Done: false,
      Progress: task("重新连接", "重新连接"),
    };
    await open();
    await click("镜像");
    await click("重新拉取");
    await click("任务日志");
    await transfer.getByText("重新连接", { exact: true }).first().waitFor();
    assert.deepEqual(
      checks.filter((b) => b.Action === "image-pull-retry"),
      [{ Action: "image-pull-retry", Job: "pull-2" }],
    );
    assert.equal(await pullDialog.count(), 0);

    // Completion while this view is unmounted must refresh the image list.
    await click("容器");
    mock["image-transfer-status"].Done = true;
    status.Images = [
      {
        Id: "f".repeat(64),
        Names: ["docker.io/example/another:latest"],
        Containers: 0,
        Size: 128,
      },
      { Id: img, Names: [reference], Containers: 0, Size: 4194304 },
    ];
    status.Networks = [{ Name: "nekopod", Driver: "bridge", Subnets: [] }];
    await click("镜像");
    await localRow(reference).getByTitle("创建容器").click();
    assert.equal(await transfer.count(), 0);
    assert.equal(await p.getByText("拉取完成").count(), 0);
    const create = p.getByRole("dialog", { name: "创建容器" });
    assert.equal(
      await create
        .getByRole("combobox", { name: "镜像", exact: true })
        .inputValue(),
      img,
    );
    await create.getByLabel("名称", { exact: true }).fill("test-service");
    await create.getByRole("button", { name: "8080 → 80/tcp" }).click();
    assert.equal(
      checks.findLast((b) => b.Action === "image-ports").Target,
      img,
    );
    assert.equal(await create.getByLabel("容器端口").inputValue(), "80");
    await create.getByLabel("NAS 端口").fill("38080");
    assert.ok(await create.getByLabel(/仅允许 NAS/).isChecked());
    await noOverflow("main,.resource-form,.resource-form article");
    mock.create = true;
    await create.getByRole("button", { name: "创建容器", exact: true }).click();
    await create.waitFor({ state: "hidden" });
    const created = checks.find((b) => b.Action === "create");
    assert.equal(created.Image, img);
    assert.equal(created.Loopback, true);
    assert.equal(created.HostPort, 38080);
    assert.equal(created.Port, 80);
    console.log("short name, progress, logs, cancel, retry and create OK");

    status.RegistryPush = false;
    status.TaskHistory = false;
    mock["image-pull-status"] = { ID: "old", Image: reference, Done: false };
    await open();
    await click("镜像");
    await transferBar.waitFor();
    assert.equal(await transferBar.getAttribute("value"), null);
    assert.ok(
      await transfer.getByRole("button", { name: "取消拉取" }).isEnabled(),
    );
    assert.equal(await log.count(), 0);
    const historyRequests = () =>
      checks.filter((b) => b.Action === "task-history").length;
    const beforeHistory = historyRequests();
    await click("日志");
    await p.getByText(reference, { exact: true }).waitFor();
    await click("删除项目");
    await p.getByText("清除示例服务").waitFor();
    assert.equal(historyRequests(), beforeHistory);
    assert.deepEqual(errors, []);
    console.log("legacy helper fallback OK");
  } catch (e) {
    console.error(
      e.message,
      errors,
      (await p.locator("body").innerText()).slice(-450),
    );
    process.exitCode = 1;
  } finally {
    await browser.close();
  }
})();
