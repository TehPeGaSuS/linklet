import { useEffect, useState } from "preact/hooks";
import { api, copyText } from "./util.js";

// Links made in this browser, newest first: { short_url, url, manage_url }.
const KEY = "links";
const MOST = 200;

function load() {
  try {
    const list = JSON.parse(localStorage.getItem(KEY));
    return Array.isArray(list) ? list.filter((l) => l?.short_url && l.url && l.manage_url) : [];
  } catch {
    return [];
  }
}

function change(how) {
  try {
    // Read again each time, another tab may have added links.
    localStorage.setItem(KEY, JSON.stringify(how(load()).slice(0, MOST)));
  } catch {
    // Without storage, the manage link is still shown once.
  }
  dispatchEvent(new Event("mylinks"));
}

export const remember = ({ short_url, url, manage_url }) => change((l) => [{ short_url, url, manage_url }, ...l]);
export const forget = (manage_url) => change((l) => l.filter((x) => x.manage_url !== manage_url));
export const updateMine = (manage_url, url) => change((l) => l.map((x) => (x.manage_url === manage_url ? { ...x, url } : x)));

function Confirm({ link, name, onClose }) {
  const [problem, setProblem] = useState("");
  const remove = async () => {
    try {
      await api("/api/manage/delete", { token: link.manage_url.split("#")[1] });
    } catch (err) {
      // 404: it is already gone, so only the list is left to clean up.
      if (err.status !== 404) return setProblem(err.error);
    }
    forget(link.manage_url);
  };
  return (
    <div class="confirm" role="group" aria-label={`Delete ${name}`}>
      <p>Delete this link? It stops working for everyone, and nobody can use this ending again.</p>
      <button class="quiet-button danger" type="button" onClick={remove} ref={(el) => el?.focus()}>Delete link</button>
      <button class="quiet-button" type="button" onClick={() => forget(link.manage_url)}>Only remove from this list</button>
      <button class="quiet-button" type="button" onClick={onClose}>Cancel</button>
      <p class="error" role="alert">{problem}</p>
    </div>
  );
}

export function MyLinks() {
  const [links, setLinks] = useState(load);
  const [copied, setCopied] = useState("");
  const [deleting, setDeleting] = useState(null); // a manage_url
  useEffect(() => {
    const refresh = () => setLinks(load());
    addEventListener("mylinks", refresh);
    addEventListener("storage", refresh); // changes in other tabs
    return () => {
      removeEventListener("mylinks", refresh);
      removeEventListener("storage", refresh);
    };
  }, []);
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(""), 2500);
    return () => clearTimeout(timer);
  }, [copied]);
  if (!links.length) return null;

  const copy = (link) => copyText(link.short_url).then(() => setCopied(link.short_url), () => {});
  const name = (link) => link.short_url.replace(/^https?:\/\//, "");
  return (
    <section class="mine">
      <h2 class="stretchy">Your links</h2>
      <p>Only this browser remembers them, so save the manage links of the ones that matter.</p>
      <ul>
        {links.map((link) => (
          <li key={link.manage_url}>
            <div>
              <a class="stretchy" href={link.short_url}>{name(link)}</a>
              <p title={link.url}>{link.url}</p>
            </div>
            <span class="mine-actions">
              <button class="quiet-button" type="button" aria-label={`Copy ${name(link)}`} onClick={() => copy(link)}>{copied === link.short_url ? "Copied" : "Copy"}</button>
              <a class="quiet-button" href={link.manage_url} aria-label={`Manage ${name(link)}`}>Manage</a>
              <button class="quiet-button danger" type="button" aria-label={`Delete ${name(link)}`} onClick={() => setDeleting(link.manage_url)}>Delete</button>
            </span>
            {deleting === link.manage_url && <Confirm link={link} name={name(link)} onClose={() => setDeleting(null)} />}
          </li>
        ))}
      </ul>
    </section>
  );
}
