import { useEffect, useState } from "preact/hooks";

function Amount({ name, label, value, min = 1, max, problem }) {
  return (
    <div>
      <label for={name}>{label}</label>
      <input id={name} class="box" name={name} type="number" inputMode="numeric" min={min} max={max} step="1" defaultValue={value} aria-describedby={`${name}-error`} />
      <p id={`${name}-error`} class="error" role="alert">{problem(name)}</p>
    </div>
  );
}

export default function Settings({ call, say, onChange }) {
  const [saved, setSaved] = useState(null);
  const [paused, setPaused] = useState(false);
  const [failed, setFailed] = useState(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    call("/api/admin/settings").then((out) => {
      setSaved(out);
      setPaused(out.paused);
    }, (err) => say(err.error));
  }, []);
  if (!saved) return null;

  // Works at once: in a spam wave nobody should have to look for a button.
  const pause = async (e) => {
    const on = e.target.checked;
    setPaused(on);
    try {
      await call("/api/admin/settings", { paused: on });
      say(on ? "Visitors can't make links now" : "Visitors can make links again");
    } catch (err) {
      setPaused(!on);
      say(err.error);
    }
  };
  const problem = (field) => (failed?.field === field ? failed.error : null);
  const submit = async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const amount = (name) => {
      const n = Number.parseInt(form[name].value, 10);
      return Number.isNaN(n) ? -1 : n; // empty is a mistake, not 0
    };
    setBusy(true);
    setFailed(null);
    try {
      const out = await call("/api/admin/settings", {
        pause_message: form.pause_message.value,
        links_per_hour: amount("links_per_hour"),
        links_per_day: amount("links_per_day"),
        reports_per_hour: amount("reports_per_hour"),
        reports_per_day: amount("reports_per_day"),
        warn_after: amount("warn_after"),
        expire_days: amount("expire_days"),
        api_per_day: amount("api_per_day"),
        cloudflare: form.cloudflare.checked,
        api_total_per_day: amount("api_total_per_day"),
        reserved: form.reserved.value.split(/[\s,]+/),
      });
      form.reserved.value = out.reserved.join("\n");
      say("Settings saved");
      onChange();
    } catch (err) {
      setFailed(err);
      form.elements[err.field]?.focus();
    }
    setBusy(false);
  };

  return (
    <form class="settings" onSubmit={submit} noValidate>
      <section class="panel wide">
        <h2 class="stretchy">New links from visitors</h2>
        <label class="switch">
          <input type="checkbox" checked={paused} onChange={pause} />
          <strong>Pause</strong>
        </label>
        <p>Works as soon as you tick it. Links that already exist keep working, and you can still make links here.</p>
        <div>
          <label for="pause_message">Message on the front page while paused, empty for the standard one</label>
          <textarea id="pause_message" class="box" name="pause_message" rows="2" maxLength={500} defaultValue={saved.pause_message} aria-describedby="pause_message-error" />
          <p id="pause_message-error" class="error" role="alert">{problem("pause_message")}</p>
        </div>
      </section>
      <section class="panel">
        <h2 class="stretchy">Limits for each visitor</h2>
        <p>Links you make here don't count.</p>
        <div class="pairs">
          <Amount name="links_per_hour" label="Links per hour" value={saved.links_per_hour} max="10000" problem={problem} />
          <Amount name="links_per_day" label="Links per day" value={saved.links_per_day} max="10000" problem={problem} />
          <Amount name="reports_per_hour" label="Reports per hour" value={saved.reports_per_hour} max="10000" problem={problem} />
          <Amount name="reports_per_day" label="Reports per day" value={saved.reports_per_day} max="10000" problem={problem} />
        </div>
      </section>
      <section class="panel">
        <h2 class="stretchy">Warning page</h2>
        <p>Visitors see it when a link was reported by this many different people.</p>
        <div class="pairs">
          <Amount name="warn_after" label="Reports" value={saved.warn_after} max="100" problem={problem} />
        </div>
      </section>
      <section class="panel wide">
        <h2 class="stretchy">API without a key</h2>
        <p>Programs can make links without a captcha, so keep these low. Use 0 for each visitor to only take links with a key.</p>
        <div class="pairs">
          <Amount name="api_per_day" label="Links per day, each visitor" value={saved.api_per_day} min="0" max="10000" problem={problem} />
          <Amount name="api_total_per_day" label="Links per day, all together" value={saved.api_total_per_day} max="10000" problem={problem} />
        </div>
      </section>
      <section class="panel wide">
        <h2 class="stretchy">Expiry</h2>
        <p>Links that nobody clicks for this many days stop working. For 90 more days their makers, and you, can bring them back. Then they are deleted. Use 0 to keep all links. To keep a single link, edit it and tick Never expires.</p>
        <div class="pairs">
          <Amount name="expire_days" label="Days without clicks" value={saved.expire_days} min="0" max="3650" problem={problem} />
        </div>
      </section>
      <section class="panel wide">
        <h2 class="stretchy">Reserved endings</h2>
        <p>Only you can use these. Some are always reserved, such as admin and report. Links that already exist are not affected.</p>
        <div>
          <label for="reserved">One on each line</label>
          <textarea id="reserved" class="box" name="reserved" rows="5" autocapitalize="off" spellcheck={false} defaultValue={saved.reserved.join("\n")} aria-describedby="reserved-error" />
          <p id="reserved-error" class="error" role="alert">{problem("reserved")}</p>
        </div>
      </section>
      <section class="panel wide">
        <h2 class="stretchy">Privacy page</h2>
        <label class="switch">
          <input type="checkbox" name="cloudflare" defaultChecked={saved.cloudflare} />
          <strong>This site is behind Cloudflare</strong>
        </label>
        <p>Adds a sentence to the <a class="text-link" href="/privacy" target="_blank">privacy page</a> that says Cloudflare can see visits. Tick it if you use their proxy or a tunnel.</p>
      </section>
      <div class="wide save">
        <button class="main-button" type="submit" disabled={busy}>{busy ? "Saving" : "Save settings"}</button>
        <p class="error" role="alert">{problem("")}</p>
      </div>
    </form>
  );
}
