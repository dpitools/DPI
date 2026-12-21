import test from "node:test";
import assert from "node:assert/strict";
import worker from "./index.js";
const token="test-token-which-is-at-least-32-characters";
function request(body="control",extra={}){return new Request("https://example.test/method01",{method:"POST",body,headers:{Authorization:"Bearer "+token,"X-Medo-Run-ID":"0123456789abcdef01234567","X-Medo-Phase":"baseline",...extra}})}
test("ordinary HTTPS receipt is bound to run, phase and body",async()=>{const r=await worker.fetch(request(),{TEST_TOKEN:token});assert.equal(r.status,200);const b=await r.json();assert.equal(b.runID,"0123456789abcdef01234567");assert.equal(b.phase,"baseline");assert.equal(b.transportVisibility,"HTTP_ONLY");assert.equal(b.bodySHA256.length,64);assert.equal(JSON.stringify(b).includes(token),false);assert.equal(r.headers.get("cache-control"),"no-store")});
test("authentication, identity and size failures",async()=>{assert.equal((await worker.fetch(request(),{})).status,503);assert.equal((await worker.fetch(request("control",{Authorization:"wrong"}),{TEST_TOKEN:token})).status,401);assert.equal((await worker.fetch(request("control",{"X-Medo-Run-ID":"wrong"}),{TEST_TOKEN:token})).status,400);assert.equal((await worker.fetch(request("x".repeat(4097)),{TEST_TOKEN:token})).status,413)});
