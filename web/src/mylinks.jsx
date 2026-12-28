import { useEffect, useState } from "preact/hooks";
import { copyText } from "./util.js";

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

export function MyLinks() {
  const [links, setLinks] = useState(load);
  const [copied, setCopied] = useState("");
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
      <p>Only this browser remembers them. Removing one from the list doesn't delete the link.</p>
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
              <button class="quiet-button" type="button" aria-label={`Remove ${name(link)} from this list`} onClick={() => forget(link.manage_url)}>Remove</button>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
