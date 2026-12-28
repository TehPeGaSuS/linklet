import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import "./admin.css";
import { api, copyText } from "./util.js";

const days = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
const exact = new Intl.DateTimeFormat(undefined, { dateStyle: "full", timeStyle: "short" });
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

function Destination({ link, call, onDone }) {
  const [problem, setProblem] = useState("");
  const save = async (e) => {
    e.preventDefault();
    try {
      const { url } = await call("/api/admin/links/destination", { id: link.id, url: e.currentTarget.url.value });
      onDone(url);
    } catch (err) {
      setProblem(err.error);
    }
  };
  return (
    <form class="edit" onSubmit={save} onKeyDown={(e) => e.key === "Escape" && onDone(null)} noValidate>
      <input class="box" name="url" defaultValue={link.url} aria-label={`New destination for ${link.slug}`} inputMode="url" autocomplete="off" autocapitalize="off" spellcheck={false} autofocus />
      <button class="quiet-button" type="submit">Save</button>
      <button class="quiet-button" type="button" onClick={() => onDone(null)}>Cancel</button>
      <p class="error" role="alert">{problem}</p>
    </form>
  );
}

function Row({ link, selected, onSelect, call, act, onURL, say }) {
  const [editing, setEditing] = useState(false);
  const copy = () => copyText(link.short_url).then(
    () => say(`Copied ${link.short_url}`),
    () => say("The browser refused to copy. Right-click the link to copy it."),
  );
  return (
    <li class={link.disabled ? "row off" : "row"}>
      <input type="checkbox" checked={selected} onChange={onSelect} aria-label={`Select ${link.slug}`} />
      <div class="row-main">
        <p class="row-top">
          <a class="slug stretchy" href={link.short_url} target="_blank" rel="noreferrer">{link.slug}</a>
          {link.disabled && <span class="state">Disabled</span>}
          <time dateTime={new Date(link.created_at * 1000).toISOString()} title={exact.format(link.created_at * 1000)}>
            {days.format(link.created_at * 1000)}
          </time>
        </p>
        {editing ? (
          <Destination link={link} call={call} onDone={(url) => {
            if (url) onURL(url);
            setEditing(false);
          }} />
        ) : (
          <p class="dest" title={link.url}>{link.url}</p>
        )}
      </div>
      <div class="row-actions">
        <button class="quiet-button" type="button" onClick={copy} aria-label={`Copy ${link.slug}`}>Copy</button>
        <button class="quiet-button" type="button" onClick={() => setEditing(!editing)} aria-label={`Edit ${link.slug}`}>Edit</button>
        <button class="quiet-button" type="button" onClick={() => act(link.disabled ? "enable" : "disable", [link.id])} aria-label={`${link.disabled ? "Enable" : "Disable"} ${link.slug}`}>
          {link.disabled ? "Enable" : "Disable"}
        </button>
        <button class="quiet-button danger" type="button" onClick={() => act("delete", [link.id])} aria-label={`Delete ${link.slug}`}>Delete</button>
      </div>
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

const done = { disable: "Disabled", enable: "Enabled", delete: "Deleted" };

function Links({ username, onLogout }) {
  const [links, setLinks] = useState(null);
  const [more, setMore] = useState(false);
  const [search, setSearch] = useState("");
  const [picked, setPicked] = useState(() => new Set());
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState(null);
  const [message, setMessage] = useState("");
  const latest = useRef(0);

  const call = useCallback(async (path, body) => {
    try {
      return await api(path, body);
    } catch (err) {
      if (err.status === 401) onLogout(err.error);
      throw err;
    }
  }, []);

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
      if (turn === latest.current) setMessage(err.error);
    }
  };

  useEffect(() => {
    const timer = setTimeout(() => load(search), links ? 250 : 0);
    return () => clearTimeout(timer);
  }, [search]);
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => setMessage(""), 5000);
    return () => clearTimeout(timer);
  }, [message]);

  const run = async (action, ids) => {
    setDeleting(null);
    try {
      await call(`/api/admin/links/${action}`, { ids });
    } catch (err) {
      setMessage(err.error);
      return;
    }
    const hit = new Set(ids);
    setLinks((old) => action === "delete"
      ? old.filter((l) => !hit.has(l.id))
      : old.map((l) => (hit.has(l.id) ? { ...l, disabled: action === "disable" } : l)));
    if (action === "delete") setPicked((old) => new Set([...old].filter((id) => !hit.has(id))));
    setMessage(`${done[action]} ${ids.length === 1 ? links.find((l) => l.id === ids[0])?.slug : count(ids.length)}`);
  };
  const act = (action, ids) => (action === "delete" ? setDeleting(links.filter((l) => ids.includes(l.id))) : run(action, ids));

  const toggle = (id) => setPicked((old) => {
    const next = new Set(old);
    if (!next.delete(id)) next.add(id);
    return next;
  });
  const logout = async (everywhere) => {
    try {
      await call("/api/admin/logout", { everywhere });
      onLogout("");
    } catch (err) {
      setMessage(err.error);
    }
  };
  const all = links?.length > 0 && picked.size === links.length;

  return (
    <main>
      <div class="admin-head">
        <h1 class="admin-title stretchy">Links</h1>
        <p class="who">
          {username}
          <button class="quiet-button" type="button" onClick={() => logout(false)}>Log out</button>
          <button class="quiet-button" type="button" onClick={() => logout(true)}>Log out everywhere</button>
        </p>
      </div>
      <div class="panel">
        {creating ? (
          <NewLink call={call} onCancel={() => setCreating(false)} onDone={(link) => {
            setCreating(false);
            setMessage(`Created ${link.short_url}`);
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
            <Row key={link.id} link={link} selected={picked.has(link.id)} onSelect={() => toggle(link.id)} call={call} act={act} say={setMessage}
              onURL={(url) => {
                setLinks((old) => old.map((l) => (l.id === link.id ? { ...l, url } : l)));
                setMessage(`${link.slug} now goes to ${url}`);
              }} />
          ))}
        </ul>
        {links?.length === 0 && (
          <p class="empty">{search ? "No links match that search." : "There are no links yet. Make the first one with New link."}</p>
        )}
        {more && <button class="quiet-button" type="button" onClick={() => load(search, links.at(-1).id)}>Show older links</button>}
      </div>
      <p class={message ? "toast" : "offscreen"} role="status">{message}</p>
      {deleting && <ConfirmDelete links={deleting} onNo={() => setDeleting(null)} onYes={() => run("delete", deleting.map((l) => l.id))} />}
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
  if (username === null) return null;
  if (!username) return <Login notice={notice} onLogin={setUsername} />;
  return <Links username={username} onLogout={(why) => {
    setNotice(why);
    setUsername("");
  }} />;
}
