import test from "node:test";
import assert from "node:assert/strict";
import { packageRequest } from "./src/session.ts";

test("DSM session stays inside same-origin CGI requests", async (t) => {
  const origin = "https://dsm.example.org";
  const session = { SynoToken: "first-test-value" };
  const parent = { location: { origin }, SYNO: { SDS: { Session: session } } };
  globalThis.window = { parent, location: { origin } };
  t.after(() => {
    delete globalThis.window;
  });
  const mock = t.mock.method(globalThis, "fetch", async (url, init) => ({
    url,
    ...init,
  }));
  for (const view of ["engine", "grants", "folders"]) {
    session.SynoToken = view + "-test-value";
    const req = await packageRequest(view, { Action: "status" });
    assert.equal(req.headers["X-SYNO-TOKEN"], session.SynoToken);
    assert.equal(
      req.url,
      view === "engine" ? "./api.cgi" : "./api.cgi?view=" + view,
    );
    assert.equal(req.body, '{"Action":"status"}');
    assert.equal(req.mode, "same-origin");
    assert.equal(req.credentials, "same-origin");
    assert.equal(req.redirect, "error");
    assert.equal(req.headers["X-NekoPod"], "1");
  }
  for (const other of [
    window,
    { ...parent, location: { origin: "https://other.example.org" } },
    {
      get location() {
        throw new Error("cross origin");
      },
    },
    { location: { origin } },
  ]) {
    window.parent = other;
    assert.equal(
      (await packageRequest("engine", {})).headers["X-SYNO-TOKEN"],
      undefined,
    );
  }
  window.parent = parent;
  session.SynoToken = "invalid\nheader";
  assert.equal(
    (await packageRequest("engine", {})).headers["X-SYNO-TOKEN"],
    undefined,
  );
  assert.equal(mock.mock.callCount(), 8);
});

test("HTTP desktop never requests MCP or folder grants", async (t) => {
  globalThis.window = { location: { protocol: "http:" } };
  t.after(() => {
    delete globalThis.window;
  });
  const mock = t.mock.method(globalThis, "fetch", async () => {
    throw new Error("plaintext fetch");
  });
  assert.equal(
    (await packageRequest("grants", { Action: "list" })).status,
    421,
  );
  assert.equal(
    (await packageRequest("folders", { Action: "folder-grant" })).status,
    421,
  );
  assert.equal(mock.mock.callCount(), 0);
});
