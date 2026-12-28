import { api } from "./util.js";

// A solution is prepared while the visitor is still typing.
let ready = null; // { since, solution: Promise }
const KEEP = 8 * 60 * 1000; // the server accepts it for 10 minutes

function work(challenge) {
  return new Promise((resolve, reject) => {
    const worker = new Worker(new URL("./pow.worker.js", import.meta.url), { type: "module" });
    const fail = () => {
      worker.terminate();
      reject({ status: 0, field: "", error: "Your browser couldn't finish the check that you're not a bot. Reload the page and try again." });
    };
    worker.onerror = fail;
    worker.onmessage = ({ data }) => {
      if (data < 0) return fail();
      worker.terminate();
      resolve({ salt: challenge.salt, number: data, signature: challenge.signature });
    };
    worker.postMessage(challenge);
  });
}

export function prepare() {
  if (!ready || Date.now() - ready.since > KEEP) {
    const mine = { since: Date.now(), solution: api("/api/captcha").then(work) };
    // Try again next time; whoever waits for it still sees the error.
    mine.solution.catch(() => ready === mine && (ready = null));
    ready = mine;
  }
  return ready.solution;
}

// Sends a request together with a solved captcha. onSolved is called when the
// work is done and only the server's answer is missing.
export async function apiWithCaptcha(path, body, onSolved) {
  for (let again = false; ; again = true) {
    const captcha = await prepare();
    onSolved();
    try {
      const out = await api(path, { ...body, captcha });
      ready = null;
      return out;
    } catch (err) {
      // The server looks at the link first, so the solution is still good.
      if (err.status !== 422) ready = null;
      if (err.field !== "captcha" || again) throw err;
    }
  }
}
