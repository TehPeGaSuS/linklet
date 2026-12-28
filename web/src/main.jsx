import { render } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import "@fontsource-variable/anybody/standard.css";
import "@fontsource-variable/atkinson-hyperlegible-next/wght.css";
import "./style.css";

// The longer the text, the narrower the letters: 150% wide down to 50%.
const widthFor = (text, start, step) => Math.round(Math.max(50, Math.min(150, 150 - (text.length - start) * step)));

const storedTheme = () => {
  try {
    return localStorage.getItem("theme");
  } catch {
    return null;
  }
};

function useTheme() {
  const media = matchMedia("(prefers-color-scheme: dark)");
  const [chosen, setChosen] = useState(storedTheme);
  const [system, setSystem] = useState(media.matches ? "dark" : "light");
  useEffect(() => {
    const change = (e) => setSystem(e.matches ? "dark" : "light");
    media.addEventListener("change", change);
    return () => media.removeEventListener("change", change);
  }, []);
  const theme = chosen || system;
  useLayoutEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);
  const toggle = () => {
    const next = theme === "dark" ? "light" : "dark";
    setChosen(next);
    try {
      localStorage.setItem("theme", next);
    } catch {}
  };
  return [theme, toggle];
}

async function copyText(text) {
  if (navigator.clipboard) return navigator.clipboard.writeText(text);
  // Plain http on another machine has no clipboard API.
  const area = document.createElement("textarea");
  area.value = text;
  area.className = "offscreen";
  document.body.append(area);
  area.select();
  const ok = document.execCommand("copy");
  area.remove();
  if (!ok) throw new Error("copy failed");
}

async function createLink(url, slug) {
  let res, body;
  try {
    res = await fetch("/api/links", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ url, slug }),
    });
    body = await res.json();
  } catch {
    throw { field: "", error: "Linklet can't be reached. Check your connection and try again." };
  }
  if (!res.ok) throw body;
  return body;
}

function Form({ onDone }) {
  const [url, setURL] = useState("");
  const [slug, setSlug] = useState("");
  const [problem, setProblem] = useState(null);
  const [busy, setBusy] = useState(false);
  const urlBox = useRef();
  const slugBox = useRef();
  const formBox = useRef();

  useEffect(() => urlBox.current.focus(), []);
  useLayoutEffect(() => {
    // Only for browsers that can't grow the box by themselves.
    if (CSS.supports("field-sizing", "content")) return;
    const box = urlBox.current;
    const fit = () => {
      box.style.height = "auto";
      box.style.height = `${box.scrollHeight}px`;
    };
    fit();
    document.fonts?.ready.then(fit);
    addEventListener("resize", fit);
    return () => removeEventListener("resize", fit);
  }, [url]);

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setProblem(null);
    try {
      onDone(await createLink(url, slug));
    } catch (err) {
      setProblem(err);
      setBusy(false);
      if (err.field === "slug") slugBox.current.focus();
      else urlBox.current.focus();
    }
  };
  const errorFor = (field) => (problem?.field === field ? problem.error : null);

  return (
    <form class="panel" onSubmit={submit} ref={formBox} noValidate>
      <label class="offscreen" for="url">Long link</label>
      <textarea
        id="url"
        ref={urlBox}
        class="stretchy"
        rows="1"
        value={url}
        style={{ fontStretch: `${widthFor(url, 14, 1.4)}%` }}
        placeholder="Paste your link"
        inputMode="url"
        autocomplete="off"
        autocapitalize="off"
        spellcheck={false}
        aria-invalid={!!errorFor("url")}
        aria-describedby="url-error"
        onInput={(e) => {
          // A link is one line, even when it was copied from wrapped text.
          const value = e.target.value.replace(/[\r\n]+/g, "");
          e.target.value = value;
          setURL(value);
          setProblem(null);
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.isComposing) {
            e.preventDefault();
            formBox.current.requestSubmit();
          }
        }}
      />
      <p id="url-error" class="error" role="alert">{errorFor("url") || errorFor("")}</p>
      <div class="controls">
        <div class="ending">
          <label for="slug">Choose the ending, or leave it empty for a random one</label>
          <div class="ending-box">
            <span>{location.host}/</span>
            <input
              id="slug"
              ref={slugBox}
              value={slug}
              maxLength={64}
              autocomplete="off"
              autocapitalize="off"
              spellcheck={false}
              aria-invalid={!!errorFor("slug")}
              aria-describedby="slug-error"
              onInput={(e) => {
                setSlug(e.target.value);
                setProblem(null);
              }}
            />
          </div>
          <p id="slug-error" class="error" role="alert">{errorFor("slug")}</p>
        </div>
        <button class="main-button" type="submit" disabled={busy}>
          {busy ? "Shortening" : "Shorten"}
        </button>
      </div>
    </form>
  );
}

function Result({ link, onAgain }) {
  const [copied, setCopied] = useState("");
  const heading = useRef();
  const short = link.short_url.replace(/^https?:\/\//, "");
  useEffect(() => heading.current.focus(), []);
  const copy = async () => {
    try {
      await copyText(link.short_url);
      setCopied("Copied");
    } catch {
      setCopied("Select the link and copy it by hand");
    }
  };
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(""), 2500);
    return () => clearTimeout(timer);
  }, [copied]);

  return (
    <section class="panel">
      <h2 class="offscreen" tabIndex={-1} ref={heading}>Your short link</h2>
      <a class="short stretchy" href={link.short_url} style={{ "--fit": `${widthFor(short, 16, 3)}%` }}>{short}</a>
      <p class="goes-to">
        Goes to <span class="long stretchy" title={link.url}>{link.url}</span>
      </p>
      <div class="controls result-controls">
        <button class="main-button" type="button" onClick={copy}>Copy link</button>
        <button class="quiet-button" type="button" onClick={onAgain}>Shorten another</button>
        <span class="copied" role="status">{copied}</span>
      </div>
    </section>
  );
}

function Home() {
  const [link, setLink] = useState(null);
  return (
    <main>
      <h1>
        <span class="stretchy h-long">Long link in,</span>
        <span class="stretchy h-short">short link out.</span>
      </h1>
      {link ? <Result link={link} onAgain={() => setLink(null)} /> : <Form onDone={setLink} />}
      <p class="note">No account needed.</p>
    </main>
  );
}

function Missing() {
  return (
    <main>
      <h1>
        <span class="stretchy h-long">Nothing here.</span>
      </h1>
      <p class="missing">
        No link ends in <strong>{decodeSafely(location.pathname.slice(1))}</strong>. Check it for typos, or ask whoever sent it to you.
      </p>
      <a class="main-button" href="/">Make a short link</a>
    </main>
  );
}

function decodeSafely(text) {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

function App() {
  const [theme, toggle] = useTheme();
  return (
    <>
      <header>
        <a class="wordmark stretchy" href="/">Linklet</a>
        <button class="quiet-button" type="button" onClick={toggle}>
          {theme === "dark" ? "Light theme" : "Dark theme"}
        </button>
      </header>
      {location.pathname === "/" ? <Home /> : <Missing />}
    </>
  );
}

render(<App />, document.getElementById("app"));
