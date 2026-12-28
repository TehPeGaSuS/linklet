import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import "./admin.css";
import Blocklists from "./blocklists.jsx";
import Keys from "./keys.jsx";
import { reasons } from "./report.jsx";
import Settings from "./settings.jsx";
import Stats from "./stats.jsx";
import { api, copyText } from "./util.js";

const days = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
const exact = new Intl.DateTimeFormat(undefined, { dateStyle: "full", timeStyle: "short" });
const amount = new Intl.NumberFormat();
const count = (n) => (n === 1 ? "1 link" : `${n} links`);

function Login({ onLogin, notice }) {
  const [problem, setProblem] = useState(notice);
  const [busy, setBusy] = useState(false);
  const submit = async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    setBusy(true);
    setProblem("");
    try {
      const { username } = await api("/api/admin/login", {
        username: form.username.value,
        password: form.password.value,
      });
      onLogin(username);
    } catch (err) {
      setProblem(err.error);
      setBusy(false);
      form.password.select();
    }
  };
  return (
    <main>
      <h1 class="admin-title stretchy">Log in</h1>
      <form class="panel login" onSubmit={submit}>
        <label for="username">Username</label>
        <input id="username" class="box" name="username" autocomplete="username" autocapitalize="off" spellcheck={false} required autofocus />
        <label for="password">Password</label>
        <input id="password" class="box" name="password" type="password" autocomplete="current-password" required />
        <p class="error" role="alert">{problem}</p>
        <button class="main-button" type="submit" disabled={busy}>{busy ? "Logging in" : "Log in"}</button>
      </form>
    </main>
  );
}

function NewLink({ call, onDone, onCancel }) {
  const [problem, setProblem] = useState(null);
  const [busy, setBusy] = useState(false);
  const submit = async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    setBusy(true);
    setProblem(null);
    try {
      onDone(await call("/api/admin/links", { url: form.url.value, slug: form.slug.value }));
    } catch (err) {
      setProblem(err);
      setBusy(false);
      form[err.field || "url"].focus();
    }
  };
  return (
    <form class="new-link" onSubmit={submit} noValidate>
      <div>
        <label for="new-url">Long link</label>
        <input id="new-url" class="box" name="url" inputMode="url" autocomplete="off" autocapitalize="off" spellcheck={false} autofocus />
      </div>
      <div>
        <label for="new-slug">Ending, empty for a random one</label>
        <input id="new-slug" class="box" name="slug" maxLength={64} autocomplete="off" autocapitalize="off" spellcheck={false} />
      </div>
      <button class="main-button" type="submit" disabled={busy}>Shorten</button>
      <button class="quiet-button" type="button" onClick={onCancel}>Cancel</button>
      <p class="error" role="alert">{problem?.error}</p>
    </form>
  );
}

function Edit({ link, call, onDone }) {
  const [problem, setProblem] = useState("");
  const save = async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const permanent = form.permanent.checked;
    const changes = {};
    try {
      if (form.url.value.trim() !== link.url) {
        changes.url = (await call("/api/admin/links/destination", { id: link.id, url: form.url.value })).url;
      }
      if (permanent !== link.permanent) {
        await call(`/api/admin/links/${permanent ? "permanent" : "temporary"}`, { ids: [link.id] });
        Object.assign(changes, { permanent, deletes_at: 0, ends_at: 0 });
      }
      onDone(changes);
    } catch (err) {
      setProblem(err.error);
    }
  };
  return (
    <form class="edit" onSubmit={save} onKeyDown={(e) => e.key === "Escape" && onDone(null)} noValidate>
      <input class="box" name="url" defaultValue={link.url} aria-label={`New destination for ${link.slug}`} inputMode="url" autocomplete="off" autocapitalize="off" spellcheck={false} autofocus />
      <label class="keep-link"><input type="checkbox" name="permanent" defaultChecked={link.permanent} /> Never expires</label>
      <button class="quiet-button" type="submit">Save</button>
      <button class="quiet-button" type="button" onClick={() => onDone(null)}>Cancel</button>
      <p class="error" role="alert">{problem}</p>
    </form>
  );
}

function Row({ link, selected, onSelect, call, act, onEdit, say }) {
  const [editing, setEditing] = useState(false);
  const [stats, setStats] = useState(false);
  const copy = () => copyText(link.short_url).then(
    () => say(`Copied ${link.short_url}`),
    () => say("The browser refused to copy. Right-click the link to copy it."),
  );
  return (
    <li class={link.disabled || link.deletes_at ? "row off" : "row"}>
      <input type="checkbox" checked={selected} onChange={onSelect} aria-label={`Select ${link.slug}`} />
      <div class="row-main">
        <p class="row-top">
          <a class="slug stretchy" href={link.short_url} target="_blank" rel="noreferrer">{link.slug}</a>
          {link.disabled && <span class="state">Disabled</span>}
          {link.deletes_at > 0 && <span class="state">Expired</span>}
          {link.deletes_at > 0 && <span>Will be deleted on {days.format(link.deletes_at * 1000)}</span>}
          {link.ends_at > 0 && !link.deletes_at && <span title={exact.format(link.ends_at * 1000)}>Ends {days.format(link.ends_at * 1000)}</span>}
          {link.permanent && <span>Never expires</span>}
          <span>{link.clicks === 1 ? "1 click" : `${amount.format(link.clicks)} clicks`}</span>
          <time dateTime={new Date(link.created_at * 1000).toISOString()} title={exact.format(link.created_at * 1000)}>
            {days.format(link.created_at * 1000)}
          </time>
        </p>
        <p class="dest" title={link.url}>{link.url}</p>
      </div>
      <div class="row-actions">
        {link.deletes_at > 0 && <button class="quiet-button" type="button" onClick={() => act("revive", [link.id])} aria-label={`Bring back ${link.slug}`}>Bring back</button>}
        <button class="quiet-button" type="button" onClick={copy} aria-label={`Copy ${link.slug}`}>Copy</button>
        <button class="quiet-button" type="button" aria-expanded={stats} onClick={() => setStats(!stats)} aria-label={`Stats of ${link.slug}`}>Stats</button>
        <button class="quiet-button" type="button" aria-expanded={editing} onClick={() => setEditing(!editing)} aria-label={`Edit ${link.slug}`}>Edit</button>
        <button class="quiet-button" type="button" onClick={() => act(link.disabled ? "enable" : "disable", [link.id])} aria-label={`${link.disabled ? "Enable" : "Disable"} ${link.slug}`}>
          {link.disabled ? "Enable" : "Disable"}
        </button>
        <button class="quiet-button danger" type="button" onClick={() => act("delete", [link.id])} aria-label={`Delete ${link.slug}`}>Delete</button>
      </div>
      {editing && (
        <Edit link={link} call={call} onDone={(changes) => {
          if (changes) onEdit(changes);
          setEditing(false);
        }} />
      )}
      {stats && <div class="row-stats"><Stats load={(days) => call(`/api/admin/links/${link.id}/stats?days=${days}`)} /></div>}
    </li>
  );
}

function ConfirmDelete({ links, onYes, onNo }) {
  const box = useRef();
  useEffect(() => box.current.showModal(), []);
  const one = links.length === 1;
  return (
    <dialog ref={box} class="panel" onClose={onNo} aria-labelledby="confirm-title">
      <h2 id="confirm-title" class="stretchy">Delete {one ? links[0].slug : count(links.length)}?</h2>
      <p>
        {one ? "The destination is" : "The destinations are"} lost for good, and nobody can use {one ? "this ending" : "these endings"} again.
        To turn {one ? "it" : "them"} off for now, use Disable instead.
      </p>
      <div class="dialog-buttons">
        <button class="main-button" type="button" onClick={onYes}>Delete {one ? "link" : count(links.length)}</button>
        <button class="quiet-button" type="button" onClick={() => box.current.close()} autofocus>Cancel</button>
      </div>
    </dialog>
  );
}

const done = { disable: "Disabled", enable: "Enabled", delete: "Deleted", revive: "Brought back", dismiss: "Dismissed the reports of" };

function Links({ call, change, say }) {
  const [links, setLinks] = useState(null);
  const [more, setMore] = useState(false);
  const [search, setSearch] = useState("");
  const [picked, setPicked] = useState(() => new Set());
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState(null);
  const latest = useRef(0);

  const load = async (q, after) => {
    const turn = ++latest.current;
    try {
      const out = await call(`/api/admin/links?${new URLSearchParams({ q, before: after || 0 })}`);
      // A slow answer to an earlier search must not replace a newer one.
      if (turn !== latest.current) return;
      setLinks((old) => (after ? [...old, ...out.links] : out.links));
      setMore(out.more);
      if (!after) setPicked(new Set());
    } catch (err) {
      if (turn === latest.current) say(err.error);
    }
  };

  useEffect(() => {
    const timer = setTimeout(() => load(search), links ? 250 : 0);
    return () => clearTimeout(timer);
  }, [search]);
  const run = async (action, ids) => {
    setDeleting(null);
    const name = ids.length === 1 ? links.find((l) => l.id === ids[0])?.slug : count(ids.length);
    if (!(await change(action, ids, name))) return;
    const hit = new Set(ids);
    setLinks((old) => action === "delete"
      ? old.filter((l) => !hit.has(l.id))
      : old.map((l) => (hit.has(l.id) ? { ...l, ...(action === "revive" ? { deletes_at: 0, ends_at: 0 } : { disabled: action === "disable" }) } : l)));
    if (action === "delete") setPicked((old) => new Set([...old].filter((id) => !hit.has(id))));
  };
  const act = (action, ids) => (action === "delete" ? setDeleting(links.filter((l) => ids.includes(l.id))) : run(action, ids));

  const toggle = (id) => setPicked((old) => {
    const next = new Set(old);
    if (!next.delete(id)) next.add(id);
    return next;
  });
  const all = links?.length > 0 && picked.size === links.length;

  return (
    <>
      <div class="panel">
        {creating ? (
          <NewLink call={call} onCancel={() => setCreating(false)} onDone={(link) => {
            setCreating(false);
            say(`Created ${link.short_url}`);
            if (search) setSearch("");
            else load("");
          }} />
        ) : (
          <div class="tools">
            <input class="box" type="search" value={search} onInput={(e) => setSearch(e.target.value)} placeholder="Search endings and destinations" aria-label="Search endings and destinations" />
            <button class="main-button" type="button" onClick={() => setCreating(true)}>New link</button>
          </div>
        )}
        {links?.length > 0 && (
          <div class="bulk">
            <label>
              <input type="checkbox" checked={all} ref={(el) => el && (el.indeterminate = picked.size > 0 && !all)} onChange={() => setPicked(new Set(all ? [] : links.map((l) => l.id)))} />
              {picked.size ? `${picked.size} selected` : "Select all shown"}
            </label>
            {picked.size > 0 && ["disable", "enable", "delete"].map((action) => (
              <button key={action} type="button" class={action === "delete" ? "quiet-button danger" : "quiet-button"} aria-label={`${action[0].toUpperCase()}${action.slice(1)} selected`} onClick={() => act(action, [...picked])}>
                {action[0].toUpperCase() + action.slice(1)}
              </button>
            ))}
          </div>
        )}
        <ul class="rows">
          {links?.map((link) => (
            <Row key={link.id} link={link} selected={picked.has(link.id)} onSelect={() => toggle(link.id)} call={call} act={act} say={say}
              onEdit={(changes) => {
                setLinks((old) => old.map((l) => (l.id === link.id ? { ...l, ...changes } : l)));
                if (changes.url) say(`${link.slug} now goes to ${changes.url}`);
                else if ("permanent" in changes) say(changes.permanent ? `${link.slug} never expires now` : `${link.slug} can expire now`);
              }} />
          ))}
        </ul>
        {links?.length === 0 && (
          <p class="empty">{search ? "No links match that search." : "There are no links yet. Make the first one with New link."}</p>
        )}
        {more && <button class="quiet-button" type="button" onClick={() => load(search, links.at(-1).id)}>Show older links</button>}
      </div>
      {deleting && <ConfirmDelete links={deleting} onNo={() => setDeleting(null)} onYes={() => run("delete", deleting.map((l) => l.id))} />}
    </>
  );
}

function Reports({ call, change, say, onTotal }) {
  const [data, setData] = useState(null);
  const [deleting, setDeleting] = useState(null);
  const load = async () => {
    try {
      const out = await call("/api/admin/reports");
      setData(out);
      onTotal(out.total);
    } catch (err) {
      say(err.error);
    }
  };
  useEffect(() => void load(), []);
  const act = async (action, link) => {
    setDeleting(null);
    if (await change(action, [link.id], link.slug)) load();
  };
  if (!data) return null;
  return (
    <div class="panel">
      {data.links.length === 0 && <p class="empty">No open reports.</p>}
      {data.links.map((link) => (
        <article key={link.id} class="reported">
          <p class="row-top">
            {/* Not a link: one wrong click would open the reported page. */}
            <strong class="slug stretchy">{link.slug}</strong>
            {link.reports.length > 0 && <span>{link.reports.length === 1 ? "1 report" : `${link.reports.length} reports`}</span>}
            {link.warning && <span class="state">Visitors see a warning</span>}
          </p>
          <p class="dest">{link.url}</p>
          <ul class="reports">
            {link.listed && <li><strong>Found on a blocklist</strong></li>}
            {link.reports.map((report, i) => (
              <li key={i}>
                <strong>{reasons[report.reason]}</strong>
                <time dateTime={new Date(report.created_at * 1000).toISOString()} title={exact.format(report.created_at * 1000)}>{days.format(report.created_at * 1000)}</time>
                {report.details && <p class="details">{report.details}</p>}
                {report.email && <p><a href={`mailto:${encodeURIComponent(report.email)}`}>{report.email}</a></p>}
              </li>
            ))}
          </ul>
          <div class="row-actions">
            <button class="quiet-button" type="button" onClick={() => act("disable", link)} aria-label={`Disable ${link.slug}`}>Disable link</button>
            <button class="quiet-button danger" type="button" onClick={() => setDeleting(link)} aria-label={`Delete ${link.slug}`}>Delete link</button>
            <button class="quiet-button" type="button" onClick={() => act("dismiss", link)} aria-label={`Dismiss the reports of ${link.slug}`}>Dismiss</button>
          </div>
        </article>
      ))}
      {data.total > data.links.length && <p class="empty">These are the {data.links.length} most reported of {data.total} links.</p>}
      {deleting && <ConfirmDelete links={[deleting]} onNo={() => setDeleting(null)} onYes={() => act("delete", deleting)} />}
    </div>
  );
}

const views = { links: "Links", reports: "Reports", blocklists: "Blocklists", settings: "Settings", keys: "API keys" };
const currentView = () => (views[location.hash.slice(1)] ? location.hash.slice(1) : "links");

function Panel({ username, onLogout }) {
  const [view, setView] = useState(currentView);
  const [message, say] = useState("");
  const [total, setTotal] = useState(0);

  const call = useCallback(async (path, body) => {
    try {
      return await api(path, body);
    } catch (err) {
      if (err.status === 401) onLogout(err.error);
      throw err;
    }
  }, []);
  const recount = () => call("/api/admin/reports").then((out) => setTotal(out.total), () => {});
  // Runs an action on links and says how it went. Resolves to true if it worked.
  const change = async (action, ids, name) => {
    try {
      await call(`/api/admin/links/${action}`, { ids });
    } catch (err) {
      say(err.error);
      return false;
    }
    say(`${done[action]} ${name}`);
    recount();
    return true;
  };
  const logout = async (everywhere) => {
    try {
      await call("/api/admin/logout", { everywhere });
      onLogout("");
    } catch (err) {
      say(err.error);
    }
  };

  useEffect(() => {
    recount();
    const follow = () => setView(currentView());
    addEventListener("hashchange", follow);
    return () => removeEventListener("hashchange", follow);
  }, []);
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => say(""), 5000);
    return () => clearTimeout(timer);
  }, [message]);

  return (
    <main>
      <div class="admin-head">
        <h1 class="admin-title stretchy">{views[view]}</h1>
        <div class="who">
          <nav class="views" aria-label="Panel">
            {Object.entries(views).map(([name, title]) => (
              <a key={name} href={`#${name}`} aria-current={view === name ? "page" : undefined}>
                {title}{name === "reports" && total > 0 && ` (${total})`}
              </a>
            ))}
          </nav>
          <button class="quiet-button" type="button" onClick={() => logout(false)}>Log out {username}</button>
          <button class="quiet-button" type="button" onClick={() => logout(true)}>Log out everywhere</button>
        </div>
      </div>
      {view === "links" && <Links call={call} change={change} say={say} />}
      {view === "reports" && <Reports call={call} change={change} say={say} onTotal={setTotal} />}
      {view === "blocklists" && <Blocklists call={call} say={say} onChange={recount} />}
      {view === "keys" && <Keys call={call} say={say} />}
      {view === "settings" && <Settings call={call} say={say} onChange={recount} />}
      <p class={message ? "toast" : "offscreen"} role="status">{message}</p>
    </main>
  );
}

export default function Admin() {
  const [username, setUsername] = useState(null); // null: not known yet
  const [notice, setNotice] = useState("");
  useEffect(() => {
    document.title = "Linklet admin";
    api("/api/admin/session").then(
      (out) => setUsername(out.username),
      (err) => {
        setNotice(err.status === 401 ? "" : err.error);
        setUsername("");
      },
    );
  }, []);
  useEffect(() => {
    if (!username) return;
    try {
      localStorage.setItem("admin", "yes"); // shows the button on the other pages
    } catch {
      // Then there is no button.
    }
  }, [username]);
  if (username === null) return null;
  if (!username) return <Login notice={notice} onLogin={setUsername} />;
  return <Panel username={username} onLogout={(why) => {
    setNotice(why);
    setUsername("");
  }} />;
}
