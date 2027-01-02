import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
if (!process.env.CHROMIUM)
  throw Error("Set CHROMIUM to the Chromium executable");
const path = "/volume1/demo",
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
    Host: { Security: {}, MemTotal: 65536 },
    Store: {},
    Version: { Version: "5.8.11" },
  },
  Compose: true,
  Rebuild: true,
  TransparentProxy: true,
  RuntimeProxy: true,
  ProjectDirectory: true,
  ShareMounts: true,
  ContainerDetails: true,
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
const mock = {
  status,
  activity: Containers,
  "project-list": { Projects: [], Last: null },
  "share-list": [
    { Path: path, Writable: true, ComposeFiles: ["compose.yaml"] },
  ],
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
    Repositories: [{ Name: "example/demo", Stars: 1, Pulls: 2 }],
  },
  "image-pull-status": {},
  "transfer-status": {},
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
      if (a === "registry-search" && !searches++)
        return r.fulfill({ status: 502, json: { error: "test unavailable" } });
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
  try {
    status.ProjectDirectory = false;
    await open();
    await click("项目");
    await click("新建项目");
    assert.equal(await p.locator("#project-directory").isDisabled(), true);
    await p.locator("#project-name").fill("saved");
    status.ProjectDirectory = true;
    await click("重新检测");
    await p
      .locator("#project-directory option")
      .nth(1)
      .waitFor({ state: "attached" });
    assert.equal(await p.locator("#project-name").inputValue(), "saved");
    await p.locator("#project-name").fill("");
    await p.locator("#project-directory").selectOption(path);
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
    await p.locator("details.runtime select").first().selectOption("custom");
    await p
      .locator("details.runtime select")
      .nth(1)
      .selectOption("transparent");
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
    await open();
    await click("镜像");
    await click("1 个容器");
    await p.getByTitle("容器详情").first().waitFor();
    assert.equal(await p.getByTitle("容器详情").count(), 1);
    await p.getByTitle("容器详情").click();
    await p.getByText("unless-stopped").waitFor();
    await p.getByTitle("关闭详情").click();
    console.log("image filter, details OK");
    await click("镜像");
    await click("镜像仓库");
    await p.getByLabel("搜索镜像仓库").fill("demo");
    await click("搜索");
    await click("重试");
    await click("拉取 latest");
    await p.getByLabel("完整镜像地址").waitFor();
    assert.equal(
      await p.getByLabel("完整镜像地址").inputValue(),
      "docker.io/example/demo:latest",
    );
    assert.equal(checks.filter((b) => b.Action === "pull").length, 0);
    assert.deepEqual(errors, []);
    console.log("registry retry, pull confirmation OK");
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
