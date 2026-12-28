import { useEffect, useRef, useState } from "preact/hooks";
import { copyText } from "./util.js";

const day = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });

function Key({ item, onDelete }) {
  const [sure, setSure] = useState(false);
  return (
    <li>
      <div>
        <strong>{item.name}</strong>
        <p>Made on {day.format(item.created_at * 1000)}, {item.used_at ? `last used on ${day.format(item.used_at * 1000)}` : "never used"}</p>
        {sure && <p>Programs that use this key can't make links any more. Links they made keep working.</p>}
      </div>
      <div class="row-actions">
        {sure ? (
          <>
            <button class="quiet-button danger" type="button" onClick={onDelete}>Delete key</button>
            <button class="quiet-button" type="button" onClick={() => setSure(false)}>Cancel</button>
          </>
        ) : (
          <button class="quiet-button danger" type="button" aria-label={`Delete ${item.name}`} onClick={() => setSure(true)}>Delete</button>
        )}
      </div>
    </li>
  );
}

export default function Keys({ call, say }) {
  const [data, setData] = useState(null);
  const [made, setMade] = useState(null);
  const [problem, setProblem] = useState("");
  const shown = useRef();
  const load = () => call("/api/admin/keys").then(setData, (err) => say(err.error));
  useEffect(() => void load(), []);
  useEffect(() => shown.current?.focus(), [made]);
  if (!data) return null;

  const add = async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    setProblem("");
    try {
      setMade(await call("/api/admin/keys", { name: form.elements.keyname.value }));
      form.reset();
      load();
    } catch (err) {
      setProblem(err.error);
    }
  };
  const remove = async (item) => {
    try {
      await call("/api/admin/keys/delete", { id: item.id });
      say(`Deleted the key ${item.name}`);
      setMade(null);
      load();
    } catch (err) {
      say(err.error);
    }
  };
  const example = made && `curl -H "Authorization: Bearer ${made.key}" --data-urlencode "url=https://example.com/" ${data.api_url}`;
  const copy = (text, what) => copyText(text).then(() => say(`Copied the ${what}`), () => say("The browser refused to copy. Select the text and copy it by hand."));

  return (
    <div class="panel keys">
      <p>
        A key lets a bot or script make links without the captcha, limits or pauses. Those links never expire, unless the program asks for it. <a class="text-link" href="/api" target="_blank">How to use the API</a>
      </p>
      <form class="add-domain" onSubmit={add} noValidate>
        <input class="box" name="keyname" placeholder="What is it for?" maxLength={60} aria-label="Name of the new key" aria-describedby="key-error" autocomplete="off" onInput={() => setProblem("")} />
        <button class="main-button" type="submit">Make a key</button>
        <p id="key-error" class="error" role="alert">{problem}</p>
      </form>
      {made && (
        <section class="new-key" ref={shown} tabIndex={-1} aria-label="New key">
          <strong>Copy the key for {made.name} now. It is not shown again.</strong>
          <code>{made.key}</code>
          <p>Try it:</p>
          <code>{example}</code>
          <div class="row-actions">
            <button class="quiet-button" type="button" onClick={() => copy(made.key, "key")}>Copy key</button>
            <button class="quiet-button" type="button" onClick={() => copy(example, "command")}>Copy command</button>
            <button class="quiet-button" type="button" onClick={() => setMade(null)}>Done</button>
          </div>
        </section>
      )}
      <ul>{data.keys.map((k) => <Key key={k.id} item={k} onDelete={() => remove(k)} />)}</ul>
      {!data.keys.length && <p class="empty">There are no keys yet.</p>}
    </div>
  );
}
