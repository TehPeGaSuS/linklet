import { useEffect, useState } from "preact/hooks";

const when = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
const number = new Intl.NumberFormat();

function Domains({ title, about, domains, action, call, say, reload }) {
  const [problem, setProblem] = useState("");
  const change = async (domain, act) => {
    const { domain: clean } = await call("/api/admin/blocklists/rules", { domain, action: act });
    say(act === "remove" ? `Removed ${clean}` : `${act === "block" ? "Blocked" : "Allowed"} ${clean}`);
    reload();
  };
  const add = async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    setProblem("");
    try {
      await change(form.domain.value, action);
      form.reset();
    } catch (err) {
      setProblem(err.error);
    }
  };
  const id = `${action}-domain`;
  return (
    <section class="panel">
      <h2 class="stretchy">{title}</h2>
      <p>{about}</p>
      <form class="add-domain" onSubmit={add} noValidate>
        <input id={id} class="box" name="domain" placeholder="example.com" aria-label={`Domain to ${action}`} aria-describedby={`${id}-error`} inputMode="url" autocomplete="off" autocapitalize="off" spellcheck={false} onInput={() => setProblem("")} />
        <button class="main-button" type="submit">{action === "block" ? "Block" : "Allow"}</button>
        <p id={`${id}-error`} class="error" role="alert">{problem}</p>
      </form>
      <ul class="domains">
        {domains.map((d) => (
          <li key={d}>
            <span>{d}</span>
            <button class="quiet-button" type="button" aria-label={`Remove ${d}`} onClick={() => change(d, "remove").catch((err) => say(err.error))}>Remove</button>
          </li>
        ))}
      </ul>
    </section>
  );
}

export default function Blocklists({ call, say, onChange }) {
  const [data, setData] = useState(null);
  const load = async () => {
    try {
      setData(await call("/api/admin/blocklists"));
    } catch (err) {
      say(err.error);
    }
  };
  const reload = () => {
    load();
    // Existing links are compared in the background.
    setTimeout(onChange, 1500);
  };
  useEffect(() => void load(), []);
  useEffect(() => {
    if (!data?.updating) return;
    const timer = setTimeout(reload, 2000);
    return () => clearTimeout(timer);
  }, [data]);
  if (!data) return null;

  const send = async (path, body) => {
    try {
      await call(path, body);
      reload();
    } catch (err) {
      say(err.error);
    }
  };
  const state = (list) => {
    if (!list.enabled) return "Off";
    if (!list.domains) return data.updating ? "Downloading" : "Not downloaded yet";
    return `${number.format(list.domains)} domains, updated ${when.format(list.updated_at * 1000)}`;
  };
  return (
    <div class="blocklists">
      <section class="panel">
        <h2 class="stretchy">Downloaded lists</h2>
        <p>Updated once a day and compared on this server. Your links are not sent anywhere.</p>
        <ul class="lists">
          {data.lists.map((list) => (
            <li key={list.name}>
              <label>
                <input type="checkbox" checked={list.enabled} onChange={(e) => send("/api/admin/blocklists/enable", { name: list.name, enabled: e.target.checked })} />
                <strong>{list.title}</strong>
              </label>
              <p>{list.about}</p>
              <p>{state(list)}</p>
              {list.enabled && list.error && <p class="error">{list.error}{list.domains > 0 && " The last good copy is still in use."}</p>}
            </li>
          ))}
        </ul>
        <button class="quiet-button" type="button" disabled={data.updating} onClick={() => send("/api/admin/blocklists/update", {})}>
          {data.updating ? "Updating" : "Update now"}
        </button>
      </section>
      <Domains title="Blocked by you" about="Includes everything below a domain, such as www.example.com." domains={data.blocked} action="block" call={call} say={say} reload={reload} />
      <Domains title="Always allowed" about="For sites that are on a list by mistake." domains={data.allowed} action="allow" call={call} say={say} reload={reload} />
    </div>
  );
}
