// HTTP receipt endpoint only. No forwarding, proxy, DNS, or raw TCP API.
export default {
  async fetch(request, env) {
    const headers = {"Content-Type": "application/json", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"};
    const reply = (status, body) => new Response(JSON.stringify(body), {status, headers});
    if (new URL(request.url).pathname !== "/method01") return reply(404, {error: "Not found"});
    if (request.method !== "POST") return reply(405, {error: "Use POST"});
    if (typeof env.TEST_TOKEN !== "string" || env.TEST_TOKEN.length < 32) return reply(503, {error: "Configure TEST_TOKEN"});
    if (request.headers.get("Authorization") !== "Bearer " + env.TEST_TOKEN) return reply(401, {error: "Unauthorized"});
    const runID = request.headers.get("X-Medo-Run-ID") || "";
    const phase = request.headers.get("X-Medo-Phase");
    if (!/^[a-f0-9]{24}$/.test(runID) || !["baseline", "experiment"].includes(phase)) return reply(400, {error: "Invalid run identity"});
    // Stream with a hard bound; Content-Length alone is not trusted.
    const reader = request.body?.getReader();
    const chunks = []; let size = 0;
    if (reader) {
      for (;;) {
        const {done, value} = await reader.read(); if (done) break;
        size += value.length;
        if (size > 4096) { await reader.cancel(); return reply(413, {error: "Body exceeds 4 KiB"}); }
        chunks.push(value);
      }
    }
    const body = new Uint8Array(size); let offset = 0;
    for (const chunk of chunks) { body.set(chunk, offset); offset += chunk.length; }
    const bodySHA256 = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", body)), b => b.toString(16).padStart(2,"0")).join("");
    return reply(200, {
      protocol: "medodpi-method01-v1", runID, phase, bodySHA256,
      receivedAt: new Date().toISOString(), colo: request.cf?.colo || "",
      country: request.cf?.country || "", cfRay: request.headers.get("CF-Ray") || "",
      clientIP: request.headers.get("CF-Connecting-IP") || "",
      transportVisibility: "HTTP_ONLY"
    });
  }
};
