import { useEffect, useState } from "preact/hooks";
import { forget, updateMine } from "./mylinks.jsx";
import { useQR } from "./qrbutton.jsx";
import Stats from "./stats.jsx";
import { api, copyText, endTime, span } from "./util.js";

const time = new Intl.DateTimeFormat(undefined, { timeStyle: "short" });
const date = new Intl.DateTimeFormat(undefined, { dateStyle: "long" });

function Own({ link, token, onChange, onDeleted }) {
  const [canEdit, setCanEdit] = useState(link.editable_until * 1000 > Date.now());
  const [url, setURL] = useState(link.url);
  const [problem, setProblem] = useState("");
  const [note, setNote] = useState("");
  const [sure, setSure] = useState(false);
  const [qrButton, qr] = useQR(link.short_url);

  useEffect(() => {
    const left = link.editable_until * 1000 - Date.now();
    if (left <= 0) return;
    const timer = setTimeout(() => setCanEdit(false), left);
    return () => clearTimeout(timer);
  }, []);
  useEffect(() => {
    if (!note) return;
    const timer = setTimeout(() => setNote(""), 4000);
    return () => clearTimeout(timer);
  }, [note]);

  const save = async (e) => {
    e.preventDefault();
    setProblem("");
    try {
      const out = await api("/api/manage/destination", { token, url });
      setURL(out.url);
      onChange({ ...link, url: out.url });
      updateMine(location.href, out.url);
      setNote("Destination saved");
    } catch (err) {
      setProblem(err.error);
    }
  };
  const revive = async () => {
    setProblem("");
    try {
      onChange(await api("/api/manage/revive", { token }));
      setNote("The link works again");
    } catch (err) {
      setProblem(err.error);
    }
  };
  const remove = async () => {
    setProblem("");
    try {
      await api("/api/manage/delete", { token });
      forget(location.href);
      onDeleted();
    } catch (err) {
      setProblem(err.error);
    }
  };
  const copy = () => copyText(link.short_url).then(() => setNote("Copied"), () => setNote("Select the link and copy it by hand"));

  return (
    <div class="panel fields own">
      <div>
        <a class="own-link stretchy" href={link.short_url}>{link.short_url.replace(/^https?:\/\//, "")}</a>
        <p class="soft">
          Made on {date.format(link.created_at * 1000)}.
          {link.ends_at > 0 && !link.deletes_at && ` Stops working on ${endTime(link.ends_at)}.`}
          {link.expires_at > 0 && !(link.ends_at > 0 && link.ends_at < link.expires_at) && !link.disabled && ` Expires on ${date.format(link.expires_at * 1000)} if nobody clicks it before then.`}
        </p>
        {link.deletes_at > 0 && !link.disabled && (
          <div class="expired">
            <p>This link expired{link.ends_at > 0 && link.ends_at * 1000 <= Date.now() ? ` on ${endTime(link.ends_at)}, as chosen when it was made` : link.expire_days > 0 && `, because nobody clicked it for ${span(link.expire_days)}`}. It will be deleted on {date.format(link.deletes_at * 1000)}.</p>
            <button class="main-button" type="button" onClick={revive}>Bring it back</button>
          </div>
        )}
        {link.disabled && <p class="error">This link was turned off by the people who run this site.</p>}
        <div class="own-actions">
          <button class="quiet-button" type="button" onClick={copy}>Copy link</button>
          {qrButton}
          <span class="copied" role="status">{note}</span>
        </div>
        {qr}
      </div>
      {canEdit && !link.disabled ? (
        <form onSubmit={save} noValidate>
          <label for="own-url">Destination, which you can change until {time.format(link.editable_until * 1000)}</label>
          <div class="own-edit">
            <input id="own-url" class="box" value={url} onInput={(e) => setURL(e.target.value)} inputMode="url" autocomplete="off" autocapitalize="off" spellcheck={false} />
            <button class="main-button" type="submit" disabled={url === link.url}>Save</button>
          </div>
        </form>
      ) : (
        <div>
          <p class="soft">Goes to</p>
          <p class="own-to">{link.url}</p>
          <p class="soft">A destination can only be changed in the first 15 minutes, so that nobody can swap a link people already trust.</p>
        </div>
      )}
      <p class="error" role="alert">{problem}</p>
      <div>
        {sure ? (
          <>
            <p>The link stops working for everyone, and nobody can use this ending again. Delete it?</p>
            <div class="own-actions">
              <button class="main-button" type="button" onClick={remove}>Delete link</button>
              <button class="quiet-button" type="button" onClick={() => setSure(false)}>Cancel</button>
            </div>
          </>
        ) : (
          <button class="quiet-button danger" type="button" onClick={() => setSure(true)}>Delete this link</button>
        )}
      </div>
    </div>
  );
}

export default function Manage() {
  const [token, setToken] = useState(location.hash.slice(1));
  const [link, setLink] = useState(null);
  const [problem, setProblem] = useState("");
  const [deleted, setDeleted] = useState(false);

  useEffect(() => {
    const follow = () => setToken(location.hash.slice(1));
    addEventListener("hashchange", follow);
    return () => removeEventListener("hashchange", follow);
  }, []);
  useEffect(() => {
    let current = true;
    setLink(null);
    setProblem("");
    setDeleted(false);
    api("/api/manage", { token }).then((out) => current && setLink(out), (err) => current && setProblem(err.error));
    return () => (current = false);
  }, [token]);

  return (
    <main>
      <h1 class="page-title stretchy">{deleted ? "Deleted" : "Manage your link"}</h1>
      {deleted ? (
        <p class="missing">{link.short_url.replace(/^https?:\/\//, "")} doesn't work any more.</p>
      ) : problem ? (
        <p class="missing">{problem}</p>
      ) : (
        link && <Own key={token} link={link} token={token} onChange={setLink} onDeleted={() => setDeleted(true)} />
      )}
      {link && !deleted && (
        <section class="panel own-stats">
          <Stats key={token} load={(days) => api("/api/manage/stats", { token, days })} />
          <p class="soft">Only people with this manage link and the people who run this site can see these numbers.</p>
        </section>
      )}
      {(deleted || problem) && <a class="main-button" href="/">Make a short link</a>}
    </main>
  );
}
